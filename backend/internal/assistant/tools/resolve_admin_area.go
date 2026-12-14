package tools

import (
	"app/internal/domains"
	"context"
	"errors"
	"fmt"
	"strings"
)

const defaultResolveAdminAreaLimit int32 = 10

// AdminAreaSearcher là capability nhỏ nhất mà tool cần.
//
// GeographyService hiện tại đã có method tương ứng nên tự động
// implement interface này mà không phải sửa GeographyService.
type AdminAreaSearcher interface {
	SearchAdminAreas(
		ctx context.Context,
		boundaryCode string,
		filter domains.AdminAreaSearchFilter,
	) ([]domains.AdminAreaSearchResult, error)
}

// ResolveAdminAreaTool giữ dependency cần thiết để tìm địa bàn.
//
// Tool không truy cập PostgreSQL trực tiếp. Nó gọi GeographyService
// để tái sử dụng validation và nghiệp vụ địa giới hiện có.
type ResolveAdminAreaTool struct {
	geography AdminAreaSearcher
}

func NewResolveAdminAreaTool(
	geography AdminAreaSearcher,
) (*ResolveAdminAreaTool, error) {
	if geography == nil {
		return nil, errors.New(
			"geography search service is required",
		)
	}

	return &ResolveAdminAreaTool{
		geography: geography,
	}, nil
}

// ResolveAdminAreaInput là dữ liệu LLM hoặc chatbot truyền vào tool.
//
// BoundaryCode có thể bỏ trống. GeographyService sẽ dùng boundary set
// active khi boundary_code rỗng.
type ResolveAdminAreaInput struct {
	Query string `json:"query" jsonschema:"Tên tỉnh, xã, phường hoặc địa danh cần tìm"`

	BoundaryCode string `json:"boundary_code,omitempty" jsonschema:"Mã phiên bản địa giới; bỏ trống để dùng phiên bản active"`

	Limit int32 `json:"limit,omitempty" jsonschema:"Số ứng viên tối đa, từ 1 đến 20"`
}

// AdminAreaCandidate là read model gọn dành cho chatbot.
//
// Không trả geometry vì tool này chỉ có nhiệm vụ phân giải tên địa bàn.
// Khi cần bản đồ sẽ dùng tool GIS riêng.
type AdminAreaCandidate struct {
	ID         int64  `json:"id"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	FullName   string `json:"full_name"`
	AdminLevel int16  `json:"admin_level"`
	AdminType  string `json:"admin_type"`

	ParentID   *int64  `json:"parent_id,omitempty"`
	ParentCode *string `json:"parent_code,omitempty"`
	ParentName *string `json:"parent_name,omitempty"`
}

type ResolveAdminAreaOutput struct {
	Query        string               `json:"query"`
	BoundaryCode string               `json:"boundary_code,omitempty"`
	Candidates   []AdminAreaCandidate `json:"candidates"`
}

// Execute thực thi tool.
//
// Tool trả danh sách candidates thay vì tự chọn một địa bàn,
// vì nhiều xã/phường ở các tỉnh khác nhau có thể trùng tên.
func (tool *ResolveAdminAreaTool) Execute(
	ctx context.Context,
	input ResolveAdminAreaInput,
) (ResolveAdminAreaOutput, error) {
	query := strings.TrimSpace(input.Query)
	boundaryCode := strings.TrimSpace(input.BoundaryCode)

	limit := input.Limit

	if limit == 0 {
		limit = defaultResolveAdminAreaLimit
	}

	results, err := tool.geography.SearchAdminAreas(
		ctx,
		boundaryCode,
		domains.AdminAreaSearchFilter{
			Name:   query,
			Limit:  limit,
			Offset: 0,
		},
	)
	if err != nil {
		return ResolveAdminAreaOutput{},
			fmt.Errorf(
				"resolve admin area %q: %w",
				query,
				err,
			)
	}

	candidates := make(
		[]AdminAreaCandidate,
		0,
		len(results),
	)

	for _, result := range results {
		candidates = append(
			candidates,
			AdminAreaCandidate{
				ID:         result.ID,
				Code:       result.Code,
				Name:       result.Name,
				FullName:   result.FullName,
				AdminLevel: result.AdminLevel,
				AdminType:  result.AdminType,
				ParentID:   result.ParentID,
				ParentCode: result.ParentCode,
				ParentName: result.ParentName,
			},
		)
	}

	return ResolveAdminAreaOutput{
		Query:        query,
		BoundaryCode: boundaryCode,
		Candidates:   candidates,
	}, nil
}
