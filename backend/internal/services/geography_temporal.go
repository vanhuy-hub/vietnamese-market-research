package services

import (
	"app/internal/domains"
	"app/internal/utils"
	"context"
	"net/http"
	"strings"
	"time"
)

// ResolveBoundarySetAtDate never silently substitutes the active set.
func (service *GeographyService) ResolveBoundarySetAtDate(ctx context.Context, date string) (domains.BoundarySet, error) {
	date = strings.TrimSpace(date)
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return domains.BoundarySet{}, utils.NewAppError("VALIDATION_ERROR", "Ngày địa giới phải có dạng YYYY-MM-DD", http.StatusUnprocessableEntity, nil)
	}
	sets, err := service.ListBoundarySets(ctx)
	if err != nil {
		return domains.BoundarySet{}, err
	}
	return matchDatedBoundarySet(sets, date)
}

func matchDatedBoundarySet(sets []domains.BoundarySet, date string) (domains.BoundarySet, error) {
	var found domains.BoundarySet
	for _, set := range sets {
		if set.EffectiveFrom == "" && set.EffectiveTo == "" {
			continue
		}
		if (set.EffectiveFrom != "" && date < set.EffectiveFrom) || (set.EffectiveTo != "" && date > set.EffectiveTo) {
			continue
		}
		if found.ID != 0 {
			return domains.BoundarySet{}, utils.NewAppError("AMBIGUOUS_BOUNDARY_DATE", "Có nhiều bộ địa giới vào ngày yêu cầu. Hãy chọn một bộ địa giới.", http.StatusConflict, nil)
		}
		found = set
	}
	if found.ID == 0 {
		return domains.BoundarySet{}, utils.WrapAppError(domains.ErrBoundarySetNotFound, "BOUNDARY_DATE_NOT_FOUND", "Kho chưa có bộ địa giới được xác nhận cho ngày yêu cầu.", http.StatusNotFound, nil)
	}
	return found, nil
}

type temporalGeographyRepository interface {
	ReadBoundaryCoverage(context.Context, int64, int16) (domains.BoundaryCoverage, error)
	ReadOSMProjection(context.Context, int64) (domains.OSMProjection, error)
	ListOSMSnapshots(context.Context) ([]domains.OSMSnapshotInfo, error)
	ReadHistoricalOSM(context.Context, int64, int64, string, int64, []string) (domains.HistoricalOSMList, error)
}

func (service *GeographyService) temporalRepository() (temporalGeographyRepository, error) {
	repo, ok := service.repository.(temporalGeographyRepository)
	if !ok {
		return nil, utils.NewAppError("TEMPORAL_CATALOG_UNAVAILABLE", "Danh mục thời kỳ chưa sẵn sàng.", http.StatusServiceUnavailable, nil)
	}
	return repo, nil
}

func (service *GeographyService) GetBoundaryCoverage(ctx context.Context, code string, level int16) (domains.BoundaryCoverage, error) {
	if level < 1 || level > 3 {
		return domains.BoundaryCoverage{}, utils.NewAppError("VALIDATION_ERROR", "Cấp hành chính phải từ 1 đến 3.", http.StatusUnprocessableEntity, nil)
	}
	id, err := service.resolveBoundarySetID(ctx, code)
	if err != nil {
		return domains.BoundaryCoverage{}, err
	}
	repo, err := service.temporalRepository()
	if err != nil {
		return domains.BoundaryCoverage{}, err
	}
	return repo.ReadBoundaryCoverage(ctx, id, level)
}

func (service *GeographyService) GetOSMProjection(ctx context.Context, code string) (domains.OSMProjection, error) {
	id, err := service.resolveBoundarySetID(ctx, code)
	if err != nil {
		return domains.OSMProjection{}, err
	}
	repo, err := service.temporalRepository()
	if err != nil {
		return domains.OSMProjection{}, err
	}
	return repo.ReadOSMProjection(ctx, id)
}

func (service *GeographyService) ListOSMSnapshots(ctx context.Context, code string) ([]domains.OSMSnapshotInfo, error) {
	if _, err := service.resolveBoundarySetID(ctx, code); err != nil {
		return nil, err
	}
	repo, err := service.temporalRepository()
	if err != nil {
		return nil, err
	}
	return repo.ListOSMSnapshots(ctx)
}

// HistoricalOSM uses an archived observation and a separately chosen polygon.
func (service *GeographyService) HistoricalOSM(ctx context.Context, areaID int64, code, dataAsOf string, snapshotID int64, types []string) (domains.HistoricalOSMList, error) {
	if areaID <= 0 || snapshotID < 0 || len(types) == 0 || len(types) > 20 {
		return domains.HistoricalOSMList{}, utils.NewAppError("VALIDATION_ERROR", "Cần địa bàn và loại đối tượng OSM hợp lệ.", http.StatusUnprocessableEntity, nil)
	}
	if dataAsOf != "" || snapshotID == 0 {
		if _, err := time.Parse(time.DateOnly, dataAsOf); err != nil {
			return domains.HistoricalOSMList{}, utils.NewAppError("VALIDATION_ERROR", "Ngày OSM phải có dạng YYYY-MM-DD.", http.StatusUnprocessableEntity, nil)
		}
	}
	id, err := service.resolveBoundarySetID(ctx, code)
	if err != nil {
		return domains.HistoricalOSMList{}, err
	}
	repo, err := service.temporalRepository()
	if err != nil {
		return domains.HistoricalOSMList{}, err
	}
	return repo.ReadHistoricalOSM(ctx, id, areaID, dataAsOf, snapshotID, types)
}
