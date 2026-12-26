package services

import (
	"app/internal/domains"
	"app/internal/utils"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

type PlanningRepository interface {
	ValidateArea(context.Context, int64) error
	Layers(context.Context) ([]json.RawMessage, error)
	RunLayer(context.Context, int64) (int16, error)
	Features(context.Context, domains.PlanningMapFilter) ([]json.RawMessage, error)
	Feature(context.Context, int64, int64, int64) (json.RawMessage, error)
	Coverage(context.Context, int64, int64) (json.RawMessage, error)
}

type planningCoverageKey struct { areaID, runID int64 }
type planningCoverageCacheEntry struct { payload json.RawMessage; expires time.Time }

type PlanningService struct {
	repo PlanningRepository
	coverageSlots chan struct{}
	coverageMu sync.Mutex
	coverageCache map[planningCoverageKey]planningCoverageCacheEntry
}

func NewPlanningService(repo PlanningRepository) *PlanningService {
	return &PlanningService{repo: repo, coverageSlots: make(chan struct{}, 2),
		coverageCache: make(map[planningCoverageKey]planningCoverageCacheEntry)}
}

func planningError(code, message string, status int) error {
	return utils.NewAppError(code, message, status, nil)
}

func (s *PlanningService) validateArea(ctx context.Context, areaID int64, boundary string) error {
	if areaID <= 0 || boundary != "vn_admin_2025_34" {
		return planningError("VALIDATION_ERROR", "Chỉ hỗ trợ địa giới Đà Nẵng sau sáp nhập", http.StatusUnprocessableEntity)
	}
	err := s.repo.ValidateArea(ctx, areaID)
	if errors.Is(err, pgx.ErrNoRows) {
		return planningError("NOT_FOUND", "Không có địa bàn quy hoạch phù hợp", http.StatusNotFound)
	}
	return err
}

// Một lần chỉ đọc một lớp, cùng run đã chọn từ catalog.
func (s *PlanningService) Layers(ctx context.Context, areaID int64, boundary string) ([]json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := s.validateArea(ctx,areaID,boundary); err != nil { return nil, err }
	return s.repo.Layers(ctx)
}

func planningMinimumZoom(layer int16) int {
	switch layer {
	case 0,3,4: return 14
	case 2,6: return 11
	case 1,7: return 10
	default: return 6
	}
}

func (s *PlanningService) Features(ctx context.Context, areaID, runID int64, boundary, bboxText string, zoom int) (domains.PlanningMapCollection, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	result := domains.PlanningMapCollection{Type:"FeatureCollection", Features: []json.RawMessage{}, RunID:runID}
	if err := s.validateArea(ctx,areaID,boundary); err != nil { return result,err }
	if runID <= 0 || zoom < 3 || zoom > 18 || len(bboxText) > 160 { return result,planningError("VALIDATION_ERROR","Tham số bản đồ không hợp lệ",422) }
	bbox, err := parseOSMBBox(bboxText)
	if err != nil { return result,planningError("VALIDATION_ERROR","BBox không hợp lệ",422) }
	if !bboxFitsZoom(bbox,zoom) { return result,planningError("VALIDATION_ERROR","Vùng bản đồ quá rộng",422) }
	layer, err := s.repo.RunLayer(ctx,runID)
	if errors.Is(err,pgx.ErrNoRows) { return result,planningError("NOT_FOUND","Không tìm thấy bản chụp",404) }
	if err != nil { return result,err }
	if zoom < planningMinimumZoom(layer) { return result,planningError("ZOOM_REQUIRED","Hãy phóng to để xem lớp quy hoạch này",422) }
	const limit = 1000
	rows, err := s.repo.Features(ctx,domains.PlanningMapFilter{
		AreaID:areaID, RunID:runID, BBox:bbox, Limit:limit+1,
		Tolerance: math.Max(0.0000001, 360 / math.Pow(2,float64(zoom)) / 512),
	})
	if err != nil { return result,err }
	if len(rows)>limit { rows=rows[:limit]; result.Truncated=true }
	result.Features=rows; result.Count=len(rows)
	return result,nil
}

func (s *PlanningService) Feature(ctx context.Context, areaID, runID, featureID int64, boundary string) (json.RawMessage, error) {
	ctx,cancel:=context.WithTimeout(ctx,8*time.Second)
	defer cancel()
	if err:=s.validateArea(ctx,areaID,boundary);err!=nil {return nil,err}
	if runID<=0 || featureID<=0 {return nil,planningError("VALIDATION_ERROR","ID không hợp lệ",422)}
	data,err:=s.repo.Feature(ctx,areaID,runID,featureID)
	if errors.Is(err,pgx.ErrNoRows) {return nil,planningError("NOT_FOUND","Không tìm thấy đối tượng trong địa bàn",404)}
	return data,err
}

// Coverage deliberately does not accept zoom or a BBox: the denominator is the
// administrative polygon and the numerator comes from one explicit source run.
func (s *PlanningService) Coverage(ctx context.Context, areaID, runID int64, boundary string) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if runID <= 0 { return nil, planningError("VALIDATION_ERROR", "ID bản chụp không hợp lệ", 422) }
	if err := s.validateArea(ctx, areaID, boundary); err != nil { return nil, err }
	if _, err := s.repo.RunLayer(ctx, runID); errors.Is(err, pgx.ErrNoRows) {
		return nil, planningError("NOT_FOUND", "Không tìm thấy bản chụp", 404)
	} else if err != nil { return nil, err }
	key := planningCoverageKey{areaID: areaID, runID: runID}
	if payload, ok := s.cachedCoverage(key); ok { return payload, nil }

	// Polygon union can be expensive on the entire city. Bound concurrent work
	// rather than allowing this optional summary to exhaust the shared DB pool.
	select {
	case s.coverageSlots <- struct{}{}:
		defer func() { <-s.coverageSlots }()
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, planningError("COVERAGE_TIMEOUT", "Thống kê quy hoạch quá thời gian xử lý, vui lòng thử lại", http.StatusGatewayTimeout)
		}
		return nil, ctx.Err()
	}
	if payload, ok := s.cachedCoverage(key); ok { return payload, nil }
	payload, err := s.repo.Coverage(ctx, areaID, runID)
	if errors.Is(err, pgx.ErrNoRows) { return nil, planningError("NOT_FOUND", "Không tìm thấy địa bàn hoặc bản chụp", 404) }
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, planningError("COVERAGE_TIMEOUT", "Thống kê quy hoạch quá thời gian xử lý, vui lòng thử lại", http.StatusGatewayTimeout)
	}
	if err != nil { return nil, err }
	s.storeCoverage(key, payload)
	return payload, nil
}

func (s *PlanningService) cachedCoverage(key planningCoverageKey) (json.RawMessage, bool) {
	s.coverageMu.Lock()
	defer s.coverageMu.Unlock()
	entry, ok := s.coverageCache[key]
	if ok && time.Now().Before(entry.expires) { return entry.payload, true }
	delete(s.coverageCache, key)
	return nil, false
}

func (s *PlanningService) storeCoverage(key planningCoverageKey, payload json.RawMessage) {
	s.coverageMu.Lock()
	defer s.coverageMu.Unlock()
	now := time.Now()
	for k, entry := range s.coverageCache {
		if !now.Before(entry.expires) { delete(s.coverageCache, k) }
	}
	if len(s.coverageCache) >= 64 {
		// Bounded cache, evict one entry with the earliest expiration.
		var oldest planningCoverageKey
		var earliest time.Time
		for k, entry := range s.coverageCache {
			if earliest.IsZero() || entry.expires.Before(earliest) { oldest, earliest = k, entry.expires }
		}
		delete(s.coverageCache, oldest)
	}
	s.coverageCache[key] = planningCoverageCacheEntry{payload: payload, expires: now.Add(60*time.Second)}
}
