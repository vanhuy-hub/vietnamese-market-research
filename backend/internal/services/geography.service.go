package services

import (
	"app/internal/domains"
	"app/internal/utils"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"
)

const (
	defaultAreaSearchLimit int32 = 10
	maxAreaSearchLimit     int32 = 20
	maxBoundaryCodeLength        = 100
)

type GeographyRepository interface {
	ResolveBoundarySet(
		ctx context.Context,
		boundaryCode string,
	) (domains.BoundarySet, error)

	ListBoundarySets(
		ctx context.Context,
	) ([]domains.BoundarySet, error)

	SearchAdminAreas(
		ctx context.Context,
		filter domains.AdminAreaSearchFilter,
	) ([]domains.AdminAreaSearchResult, error)

	GetAdminAreaByID(
		ctx context.Context,
		boundarySetID int64,
		id int64,
	) (domains.AdminAreaDetail, error)

	GetGeographySummary(
		ctx context.Context,
		boundarySetID int64,
	) (domains.GeographySummary, error)

	GetProvinceBoundaryMap(
		ctx context.Context,
		boundarySetID int64,
	) (string, error)

	ListProvinces(
		ctx context.Context,
		boundarySetID int64,
	) ([]domains.ProvinceSummary, error)

	GetProvinceByCode(
		ctx context.Context,
		boundarySetID int64,
		provinceCode string,
	) (domains.ProvinceDetail, error)

	ProvinceExists(
		ctx context.Context,
		boundarySetID int64,
		provinceCode string,
	) (bool, error)

	ListWardsByProvinceCode(
		ctx context.Context,
		boundarySetID int64,
		provinceCode string,
	) ([]domains.WardSummary, error)

	ListWardBoundariesByProvinceCode(
		ctx context.Context,
		boundarySetID int64,
		provinceCode string,
	) ([]domains.WardBoundary, error)

	GetWardByProvinceAndCode(
		ctx context.Context,
		boundarySetID int64,
		provinceCode string,
		wardCode string,
	) (domains.WardDetail, error)
}

type GeographyService struct {
	repository GeographyRepository
}

func NewGeographyService(
	repository GeographyRepository,
) *GeographyService {
	return &GeographyService{
		repository: repository,
	}
}

func (service *GeographyService) SearchAdminAreas(
	ctx context.Context,
	boundaryCode string,
	filter domains.AdminAreaSearchFilter,
) ([]domains.AdminAreaSearchResult, error) {
	boundarySetID, err := service.resolveBoundarySetID(
		ctx,
		boundaryCode,
	)
	if err != nil {
		return nil, err
	}
	filter.BoundarySetID = boundarySetID
	filter.Name = strings.TrimSpace(filter.Name)

	nameLength := utf8.RuneCountInString(filter.Name)

	if nameLength < 2 {
		return nil, utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid search data",
			http.StatusUnprocessableEntity,
			map[string][]string{
				"name": {
					"Từ khóa phải có ít nhất 2 ký tự",
				},
			},
		)
	}

	if nameLength > 100 {
		return nil, utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid search data",
			http.StatusUnprocessableEntity,
			map[string][]string{
				"name": {
					"Từ khóa không được vượt quá 100 ký tự",
				},
			},
		)
	}

	if filter.Limit == 0 {
		filter.Limit = defaultAreaSearchLimit
	}

	if filter.Limit < 1 ||
		filter.Limit > maxAreaSearchLimit {
		return nil, utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid search data",
			http.StatusUnprocessableEntity,
			map[string][]string{
				"limit": {
					"Limit phải nằm trong khoảng từ 1 đến 20",
				},
			},
		)
	}
	if filter.Offset < 0 {
		return nil, utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid search data",
			http.StatusUnprocessableEntity,
			map[string][]string{
				"offset": {
					"Offset không được nhỏ hơn 0",
				},
			},
		)
	}
	results, err := service.repository.SearchAdminAreas(
		ctx,
		filter,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"search admin areas: %w",
			err,
		)
	}

	return results, nil
}

func (service *GeographyService) GetAdminAreaByID(
	ctx context.Context,
	boundaryCode string,
	id int64,
) (domains.AdminAreaDetail, error) {
	if id <= 0 {
		return domains.AdminAreaDetail{},
			utils.NewAppError(
				"VALIDATION_ERROR",
				"Invalid admin area ID",
				http.StatusUnprocessableEntity,
				map[string][]string{
					"id": {
						"ID địa phương phải là số nguyên dương",
					},
				},
			)
	}

	boundarySetID, err := service.resolveBoundarySetID(
		ctx,
		boundaryCode,
	)
	if err != nil {
		return domains.AdminAreaDetail{}, err
	}

	result, err := service.repository.GetAdminAreaByID(
		ctx,
		boundarySetID,
		id,
	)
	if errors.Is(err, domains.ErrAdminAreaNotFound) {
		return domains.AdminAreaDetail{},
			utils.NewAppError(
				"ADMIN_AREA_NOT_FOUND",
				"Admin area not found",
				http.StatusNotFound,
				nil,
			)
	}
	if err != nil {
		return domains.AdminAreaDetail{}, fmt.Errorf(
			"get admin area by ID: %w",
			err,
		)
	}

	return result, nil
}

// GetGeographySummary là use case đọc thống kê địa giới hiện hành.
func (service *GeographyService) GetGeographySummary(
	ctx context.Context,
	boundaryCode string,
) (domains.GeographySummary, error) {
	boundarySetID, err := service.resolveBoundarySetID(
		ctx,
		boundaryCode,
	)
	if err != nil {
		return domains.GeographySummary{}, err
	}

	result, err := service.repository.GetGeographySummary(
		ctx,
		boundarySetID,
	)
	if err != nil {
		return domains.GeographySummary{}, fmt.Errorf(
			"get geography summary: %w",
			err,
		)
	}

	return result, nil
}

func (service *GeographyService) ListProvinces(
	ctx context.Context,
	boundaryCode string,
) ([]domains.ProvinceSummary, error) {
	boundarySetID, err := service.resolveBoundarySetID(
		ctx,
		boundaryCode,
	)
	if err != nil {
		return nil, err
	}

	results, err := service.repository.ListProvinces(
		ctx,
		boundarySetID,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"list active provinces: %w",
			err,
		)
	}

	return results, nil
}

func (service *GeographyService) GetProvinceByCode(
	ctx context.Context,
	boundaryCode string,
	provinceCode string,
) (domains.ProvinceDetail, error) {
	provinceCode, err := validateAdminCode(
		provinceCode,
		2,
		"province_code",
		"Mã tỉnh/thành phố phải gồm đúng 2 chữ số",
	)
	if err != nil {
		return domains.ProvinceDetail{}, err
	}

	boundarySetID, err := service.resolveBoundarySetID(
		ctx,
		boundaryCode,
	)
	if err != nil {
		return domains.ProvinceDetail{}, err
	}

	result, err := service.repository.GetProvinceByCode(
		ctx,
		boundarySetID,
		provinceCode,
	)
	if errors.Is(err, domains.ErrAdminAreaNotFound) {
		return domains.ProvinceDetail{}, provinceNotFoundError()
	}
	if err != nil {
		return domains.ProvinceDetail{}, fmt.Errorf(
			"get active province by code: %w",
			err,
		)
	}

	return result, nil
}

func (service *GeographyService) ListWardsByProvinceCode(
	ctx context.Context,
	boundaryCode string,
	provinceCode string,
) ([]domains.WardSummary, error) {
	provinceCode, err := validateAdminCode(
		provinceCode,
		2,
		"province_code",
		"Mã tỉnh/thành phố phải gồm đúng 2 chữ số",
	)
	if err != nil {
		return nil, err
	}

	boundarySetID, err := service.resolveBoundarySetID(
		ctx,
		boundaryCode,
	)
	if err != nil {
		return nil, err
	}

	// Phân biệt:
	// - tỉnh tồn tại nhưng chưa có xã/phường => trả [].
	// - tỉnh không tồn tại => trả 404.
	exists, err := service.repository.ProvinceExists(
		ctx,
		boundarySetID,
		provinceCode,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"check active province: %w",
			err,
		)
	}
	if !exists {
		return nil, provinceNotFoundError()
	}

	results, err := service.repository.ListWardsByProvinceCode(
		ctx,
		boundarySetID,
		provinceCode,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"list active wards by province code: %w",
			err,
		)
	}

	return results, nil
}

// ListWardBoundariesByProvinceCode trả một lớp GeoJSON cấp xã/phường cho bản
// đồ hành chính. Tỉnh tồn tại nhưng chưa có geometry cấp xã sẽ trả mảng rỗng.
func (service *GeographyService) ListWardBoundariesByProvinceCode(
	ctx context.Context,
	boundaryCode string,
	provinceCode string,
) ([]domains.WardBoundary, error) {
	provinceCode, err := validateAdminCode(
		provinceCode,
		2,
		"province_code",
		"Mã tỉnh/thành phố phải gồm đúng 2 chữ số",
	)
	if err != nil {
		return nil, err
	}

	boundarySetID, err := service.resolveBoundarySetID(ctx, boundaryCode)
	if err != nil {
		return nil, err
	}

	exists, err := service.repository.ProvinceExists(
		ctx,
		boundarySetID,
		provinceCode,
	)
	if err != nil {
		return nil, fmt.Errorf("check province for ward boundaries: %w", err)
	}
	if !exists {
		return nil, provinceNotFoundError()
	}

	results, err := service.repository.ListWardBoundariesByProvinceCode(
		ctx,
		boundarySetID,
		provinceCode,
	)
	if err != nil {
		return nil, fmt.Errorf("list ward boundaries by province code: %w", err)
	}

	return results, nil
}

func (service *GeographyService) GetWardByProvinceAndCode(
	ctx context.Context,
	boundaryCode string,
	provinceCode string,
	wardCode string,
) (domains.WardDetail, error) {
	provinceCode, err := validateAdminCode(
		provinceCode,
		2,
		"province_code",
		"Mã tỉnh/thành phố phải gồm đúng 2 chữ số",
	)
	if err != nil {
		return domains.WardDetail{}, err
	}

	wardCode, err = validateAdminCode(
		wardCode,
		5,
		"ward_code",
		"Mã xã/phường phải gồm đúng 5 chữ số",
	)
	if err != nil {
		return domains.WardDetail{}, err
	}

	boundarySetID, err := service.resolveBoundarySetID(
		ctx,
		boundaryCode,
	)
	if err != nil {
		return domains.WardDetail{}, err
	}

	result, err := service.repository.GetWardByProvinceAndCode(
		ctx,
		boundarySetID,
		provinceCode,
		wardCode,
	)
	if errors.Is(err, domains.ErrAdminAreaNotFound) {
		return domains.WardDetail{}, utils.NewAppError(
			"WARD_NOT_FOUND",
			"Ward not found in the requested province",
			http.StatusNotFound,
			nil,
		)
	}
	if err != nil {
		return domains.WardDetail{}, fmt.Errorf(
			"get active ward by province and code: %w",
			err,
		)
	}

	return result, nil
}

// ListBoundarySets trả các phiên bản địa giới mà frontend có thể lựa chọn.
func (service *GeographyService) ListBoundarySets(
	ctx context.Context,
) ([]domains.BoundarySet, error) {
	results, err := service.repository.ListBoundarySets(ctx)
	if err != nil {
		return nil, fmt.Errorf("list boundary sets: %w", err)
	}

	return results, nil
}

// resolveBoundarySetID giữ chính sách chọn địa giới tại service:
// boundary_code rỗng dùng bộ mặc định active; code có giá trị dùng đúng bộ
// người dùng chọn. Repository và SQL phía sau chỉ nhận ID nội bộ.
func (service *GeographyService) resolveBoundarySetID(
	ctx context.Context,
	boundaryCode string,
) (int64, error) {
	boundaryCode = strings.TrimSpace(boundaryCode)

	if utf8.RuneCountInString(boundaryCode) > maxBoundaryCodeLength {
		return 0, utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid boundary code",
			http.StatusUnprocessableEntity,
			map[string][]string{
				"boundary_code": {
					"Boundary code không được vượt quá 100 ký tự",
				},
			},
		)
	}

	boundarySet, err := service.repository.ResolveBoundarySet(
		ctx,
		boundaryCode,
	)
	if errors.Is(err, domains.ErrBoundarySetNotFound) {
		return 0, utils.NewAppError(
			"BOUNDARY_SET_NOT_FOUND",
			"Boundary set not found",
			http.StatusNotFound,
			map[string][]string{
				"boundary_code": {
					"Phiên bản địa giới không tồn tại",
				},
			},
		)
	}
	if err != nil {
		return 0, fmt.Errorf("resolve boundary set: %w", err)
	}

	return boundarySet.ID, nil
}

// validateAdminCode giữ code dưới dạng string để không làm mất số 0 đầu.
// Ví dụ: Hà Nội là "01", không phải số nguyên 1.
func validateAdminCode(
	value string,
	expectedLength int,
	field string,
	message string,
) (string, error) {
	value = strings.TrimSpace(value)

	if utf8.RuneCountInString(value) != expectedLength ||
		!isASCIIDigits(value) {
		return "", utils.NewAppError(
			"VALIDATION_ERROR",
			"Invalid administrative code",
			http.StatusUnprocessableEntity,
			map[string][]string{
				field: {message},
			},
		)
	}

	return value, nil
}

func isASCIIDigits(value string) bool {
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}

	return value != ""
}

func provinceNotFoundError() error {
	return utils.NewAppError(
		"PROVINCE_NOT_FOUND",
		"Province not found",
		http.StatusNotFound,
		nil,
	)
}

func (service *GeographyService) GetProvinceBoundaryMap(
	ctx context.Context,
	boundaryCode string,
) (string, error) {
	boundarySetID, err := service.resolveBoundarySetID(ctx, boundaryCode)
	if err != nil {
		return "", err
	}

	layer, err := service.repository.GetProvinceBoundaryMap(ctx, boundarySetID)
	if err != nil {
		return "", fmt.Errorf("get province boundary map: %w", err)
	}
	return layer, nil
}
