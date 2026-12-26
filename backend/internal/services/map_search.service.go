package services

import (
	"app/internal/domains"
	"app/internal/utils"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"golang.org/x/text/unicode/norm"
)

type MapSearchRepository interface {
	Scope(context.Context, string, int64) (domains.MapSearchScope, error)
	Suggestions(context.Context, string, int64, string) ([]domains.MapSearchSuggestion, error)
	ResolveArea(context.Context, string, int64, int64) (domains.MapSearchResult, error)
	CoversPoint(context.Context, string, int64, float64, float64) (bool, error)
}

type MapSearchService struct {
	repo MapSearchRepository
	provider *vietmapClient
	signingKey []byte
}

func NewMapSearchService(repo MapSearchRepository, apiKey string, placeDailyLimit ...int) *MapSearchService {
	limit := 50 // reserve most trial Place quota for batch geocoding
	if len(placeDailyLimit) > 0 && placeDailyLimit[0] > 0 && placeDailyLimit[0] <= 500 {
		limit = placeDailyLimit[0]
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		// Fail closed on external lookup, retaining local polygon search.
		return &MapSearchService{repo: repo}
	}
	return &MapSearchService{repo: repo, provider: newVietmapClient(apiKey, limit), signingKey: key}
}

func mapSearchError(code, message string, status int) error {
	return utils.NewAppError(code, message, status, nil)
}

func (s *MapSearchService) scope(ctx context.Context, boundary string, areaID int64) (domains.MapSearchScope, error) {
	if areaID < 0 || (boundary != "vn_admin_2025_34" && boundary != "vn_admin_pre_2025_63") {
		return domains.MapSearchScope{}, mapSearchError("VALIDATION_ERROR", "Phạm vi bản đồ không hợp lệ", 422)
	}
	scope, err := s.repo.Scope(ctx, boundary, areaID)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, domains.ErrAdminAreaNotFound) || errors.Is(err, domains.ErrBoundarySetNotFound) {
		return domains.MapSearchScope{}, mapSearchError("NOT_FOUND", "Không tìm thấy địa bàn phù hợp", 404)
	}
	return scope, err
}

func validMapSearchText(q string) bool {
	n := utf8.RuneCountInString(q)
	if n < 3 || n > 120 || len(q) > 512 || !utf8.ValidString(q) { return false }
	for _, r := range q { if unicode.IsControl(r) { return false } }
	return true
}

func validMapSearchCoordinate(lon, lat float64) bool {
	return !math.IsNaN(lon) && !math.IsNaN(lat) && !math.IsInf(lon, 0) && !math.IsInf(lat, 0) &&
		lon >= -180 && lon <= 180 && lat >= -90 && lat <= 90
}

// normalizeMapArea strips diacritics and administrative prefixes. The
// resulting name is compared for exact equality, not a substring.
func normalizeMapArea(name string) string {
	name = strings.ToLower(norm.NFD.String(strings.TrimSpace(name)))
	var b strings.Builder
	for _, r := range name {
		switch {
		case unicode.Is(unicode.Mn, r):
		case r == 'đ':
			b.WriteRune('d')
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	name = strings.Join(strings.Fields(b.String()), " ")
	for _, prefix := range []string{"thanh pho ", "thi tran ", "thi xa ", "dac khu ", "tinh ", "phuong ", "quan ", "huyen ", "xa ", "tp "} {
		if strings.HasPrefix(name, prefix) { return strings.TrimPrefix(name, prefix) }
	}
	return name
}

func scopeNames(scope domains.MapSearchScope) (province, child string) {
	province = scope.ProvinceName
	if scope.AdminLevel == 1 && province == "" { province = scope.FullName; if province == "" { province = scope.Name } }
	if scope.AdminLevel > 1 {
		child = scope.WardName
		if child == "" { child = scope.FullName; if child == "" { child = scope.Name } }
	}
	return
}

func providerScopedQuery(q string, scope domains.MapSearchScope) string {
	province, child := scopeNames(scope)
	// Append context, only when it is not already present. Filtering below
	// remains exact because the query is merely input to the provider.
	for _, part := range []string{child, province} {
		if part != "" && !strings.Contains(normalizeMapArea(q), normalizeMapArea(part)) { q += ", " + part }
	}
	return q
}

func providerScopeMatches(scope domains.MapSearchScope, boundaries []vietmapBoundary) bool {
	province, child := scopeNames(scope)
	// Require a structured province boundary even in nationwide mode.
	provinceOK, childOK := false, child == ""
	if scope.AreaID > 0 && province == "" { return false }
	for _, b := range boundaries {
		name := b.FullName
		if name == "" { name = b.Name }
		n := normalizeMapArea(name)
		if n == "" { continue }
		if b.Type == 0 && (scope.AreaID == 0 || n == normalizeMapArea(province)) { provinceOK = true }
		wantType := 2
		if scope.AdminLevel == 2 { wantType = 1 }
		if child != "" && b.Type == wantType && n == normalizeMapArea(child) { childOK = true }
	}
	return provinceOK && childOK
}

type mapSearchRef struct {
	Ref string `json:"ref"`
	Boundary string `json:"boundary"`
	AreaID int64 `json:"area_id"`
	Expires int64 `json:"exp"`
}

func validProviderRef(ref string) bool {
	return len(ref) <= 2048 && (strings.HasPrefix(ref, "auto:") || strings.HasPrefix(ref, "geocode:")) && !strings.HasSuffix(ref, ":")
}

func (s *MapSearchService) signRef(ref string, scope domains.MapSearchScope) (string, error) {
	payload, err := json.Marshal(mapSearchRef{Ref:ref, Boundary:scope.BoundaryCode, AreaID:scope.AreaID, Expires:time.Now().Add(5*time.Minute).Unix()})
	if err != nil { return "", err }
	body := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, s.signingKey)
	_, _ = mac.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func (s *MapSearchService) verifyRef(token string, boundary string, areaID int64) (string, error) {
	invalid := mapSearchError("INVALID_PLACE_TOKEN", "Gợi ý đã hết hạn hoặc không hợp lệ. Hãy tìm lại.", 422)
	if len(token) == 0 || len(token) > 4096 || len(s.signingKey) != 32 { return "", invalid }
	body, sig, ok := strings.Cut(token, ".")
	if !ok { return "", invalid }
	actual, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil { return "", invalid }
	mac := hmac.New(sha256.New, s.signingKey)
	_, _ = mac.Write([]byte(body))
	if !hmac.Equal(actual, mac.Sum(nil)) { return "", invalid }
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil { return "", invalid }
	var ref mapSearchRef
	if json.Unmarshal(raw, &ref) != nil || ref.Boundary != boundary || ref.AreaID != areaID ||
		ref.Expires <= time.Now().Unix() || !validProviderRef(ref.Ref) { return "", invalid }
	return ref.Ref, nil
}

func (s *MapSearchService) Suggestions(ctx context.Context, boundary string, areaID int64, q string, focusLat, focusLon *float64, clientIP string) (domains.MapSearchSuggestions, error) {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	out := domains.MapSearchSuggestions{Items: []domains.MapSearchSuggestion{}}
	q = strings.TrimSpace(q)
	if !validMapSearchText(q) || ((focusLat == nil) != (focusLon == nil)) ||
		(focusLat != nil && !validMapSearchCoordinate(*focusLon, *focusLat)) {
		return out, mapSearchError("VALIDATION_ERROR", "Nhập từ 3 đến 120 ký tự và tâm bản đồ hợp lệ", 422)
	}
	scope, err := s.scope(ctx, boundary, areaID)
	if err != nil { return out, err }
	// Fill from validated request for consistency, including national scope.
	scope.BoundaryCode, scope.AreaID = boundary, areaID
	areas, err := s.repo.Suggestions(ctx, boundary, areaID, q)
	if err != nil { return out, err }
	out.Items = append(out.Items, areas...)
	if s.provider == nil || !s.provider.available() { return out, nil }
	displayType := 5 // new main structure and optional old variant
	if boundary == "vn_admin_pre_2025_63" { displayType = 6 }
	items, err := s.provider.autocomplete(ctx, providerScopedQuery(q, scope), displayType, focusLat, focusLon, clientIP)
	if err != nil {
		// A provider failure never removes working local administrative results.
		return out, nil
	}
	out.PlaceAvailable = true
	seen := make(map[string]bool)
	for _, item := range items {
		if !validProviderRef(item.RefID) || !providerScopeMatches(scope, item.Boundaries) || seen[item.RefID] { continue }
		label := strings.TrimSpace(item.Name)
		if label == "" { label = strings.TrimSpace(item.Display) }
		if label == "" { continue }
		// Administrative units are owned by PostGIS, not represented as
		// provider centroid pins. Names of ordinary POIs remain independent.
		isArea := false
		if len(item.Categories) == 0 {
			for _, b := range item.Boundaries {
				if normalizeMapArea(label) == normalizeMapArea(b.Name) || normalizeMapArea(label) == normalizeMapArea(b.FullName) {
					isArea = true; break
				}
			}
		}
		if isArea { continue }
		token, err := s.signRef(item.RefID, scope)
		if err != nil { continue }
		subtitle := strings.TrimSpace(item.Display)
		if subtitle == label { subtitle = strings.TrimSpace(item.Address) }
		out.Items = append(out.Items, domains.MapSearchSuggestion{Kind:"place", Label:label, Subtitle:subtitle, Token:token, ProviderAdminAddress:item.Address, ProviderPOI:len(item.Categories)>0, ProviderEntryPoints:len(item.EntryPoints)})
		seen[item.RefID] = true
	}
	return out, nil
}

func (s *MapSearchService) Resolve(ctx context.Context, boundary string, areaID, targetID int64, token, clientIP string) (domains.MapSearchResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	out := domains.MapSearchResult{}
	if targetID < 0 || (targetID > 0) == (token != "") {
		return out, mapSearchError("VALIDATION_ERROR", "Chọn một khu vực hoặc một địa điểm", 422)
	}
	if _, err := s.scope(ctx, boundary, areaID); err != nil { return out, err }
	if targetID > 0 {
		result, err := s.repo.ResolveArea(ctx, boundary, areaID, targetID)
		if errors.Is(err, pgx.ErrNoRows) { return out, mapSearchError("NOT_FOUND", "Không tìm thấy khu vực trong phạm vi bản đồ", 404) }
		return result, err
	}
	if s.provider == nil || !s.provider.available() {
		return out, mapSearchError("PLACE_UNAVAILABLE", "Tìm địa điểm đang tạm ngưng", http.StatusServiceUnavailable)
	}
	ref, err := s.verifyRef(token, boundary, areaID)
	if err != nil { return out, err }
	point, err := s.provider.place(ctx, ref, clientIP)
	if errors.Is(err, errMapProviderRate) {
		return out, mapSearchError("PLACE_RATE_LIMIT", "Đã đạt giới hạn tìm địa điểm. Vui lòng thử lại sau.", 429)
	}
	if err != nil {
		return out, mapSearchError("PLACE_UNAVAILABLE", "Chưa lấy được tọa độ địa điểm", 503)
	}
	if point.Lat == nil || point.Lng == nil || !validMapSearchCoordinate(*point.Lng, *point.Lat) {
		return out, mapSearchError("PLACE_UNAVAILABLE", "Nguồn địa điểm không có tọa độ hợp lệ", 503)
	}
	covers, err := s.repo.CoversPoint(ctx, boundary, areaID, *point.Lng, *point.Lat)
	if err != nil { return out, err }
	if !covers {
		return out, mapSearchError("PLACE_OUTSIDE_SCOPE", "Địa điểm nằm ngoài khu vực bản đồ", 422)
	}
	label := strings.TrimSpace(point.Name)
	if label == "" { label = strings.TrimSpace(point.Display) }
	if label == "" { return out, mapSearchError("PLACE_UNAVAILABLE", "Nguồn không cung cấp tên địa điểm", 503) }
	geometry, err := json.Marshal(struct {
		Type string `json:"type"`
		Coordinates [2]float64 `json:"coordinates"`
	}{"Point", [2]float64{*point.Lng, *point.Lat}})
	if err != nil { return out, err }
	return domains.MapSearchResult{Kind:"place", Label:label, Subtitle:strings.TrimSpace(point.Display), Geometry:geometry}, nil
}
