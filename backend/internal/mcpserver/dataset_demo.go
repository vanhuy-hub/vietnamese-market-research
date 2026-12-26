package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	dbgen "app/internal/platform/database/sqlc"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type datasetFilters struct {
	WardCode      string   `json:"ward_code,omitempty"`
	Industry      string   `json:"industry,omitempty"`
	Source        string   `json:"source,omitempty"`
	WardType      string   `json:"ward_type,omitempty"`
	MinPopulation *float64 `json:"min_population,omitempty"`
	LayerID       *int     `json:"layer_id,omitempty"`
	LandTypeCode  string   `json:"land_type_code,omitempty"`
	LandTypeName  string   `json:"land_type_name,omitempty"`
	ProjectName   string   `json:"project_name,omitempty"`
	Decision      string   `json:"decision,omitempty"`
	Term          string   `json:"term,omitempty"`
}

type datasetQuery struct {
	Dataset string         `json:"dataset" jsonschema:"Mã dataset từ describe_query_schema"`
	Metrics []string       `json:"metrics" jsonschema:"Các metric được dataset hỗ trợ"`
	GroupBy []string       `json:"group_by,omitempty" jsonschema:"Các chiều nhóm được dataset hỗ trợ"`
	Filters datasetFilters `json:"filters,omitempty"`
	OrderBy string         `json:"order_by,omitempty" jsonschema:"Sắp giảm dần theo metric đã chọn"`
	Limit   int            `json:"limit,omitempty"`
}

func describeQuerySchema(
	_ context.Context,
	_ emptyInput,
) (map[string]any, error) {
	ids := make([]string, 0, len(datasetRegistry))
	for id := range datasetRegistry {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	schemas := make([]datasetDescription, 0, len(ids))
	for _, id := range ids {
		schemas = append(schemas, datasetRegistry[id].Description)
	}

	return map[string]any{
		"kind":     "schema_metadata",
		"datasets": schemas,
	}, nil
}

func normalizeDatasetQuery(in datasetQuery) (datasetQuery, error) {
	in.Dataset = strings.TrimSpace(in.Dataset)
	in.Filters.WardCode = strings.TrimSpace(in.Filters.WardCode)
	in.Filters.Industry = strings.TrimSpace(in.Filters.Industry)
	in.Filters.Source = strings.TrimSpace(in.Filters.Source)
	in.Filters.WardType = strings.ToLower(strings.TrimSpace(in.Filters.WardType))
	in.Filters.LandTypeCode = strings.TrimSpace(in.Filters.LandTypeCode)
	in.Filters.LandTypeName = strings.TrimSpace(in.Filters.LandTypeName)
	in.Filters.ProjectName = strings.TrimSpace(in.Filters.ProjectName)
	in.Filters.Decision = strings.TrimSpace(in.Filters.Decision)
	in.Filters.Term = strings.TrimSpace(in.Filters.Term)

	spec, ok := datasetRegistry[in.Dataset]
	if !ok {
		return in, fmt.Errorf("dataset is not supported")
	}

	if len(in.Metrics) == 0 ||
		len(in.Metrics) > len(spec.Description.Metrics) {
		return in, fmt.Errorf("invalid metrics")
	}

	metrics := make(map[string]bool)
	for _, key := range in.Metrics {
		if _, permitted := spec.Description.Metrics[key]; !permitted ||
			metrics[key] {
			return in, fmt.Errorf("unsupported or duplicate metric")
		}
		metrics[key] = true
	}

	if len(in.GroupBy) > len(spec.Description.Dimensions) {
		return in, fmt.Errorf("too many group dimensions")
	}
	groups := make(map[string]bool)
	for _, key := range in.GroupBy {
		if _, permitted := spec.Description.Dimensions[key]; !permitted ||
			groups[key] {
			return in, fmt.Errorf("unsupported or duplicate dimension")
		}
		groups[key] = true
	}

	// Các filter đã xuất hiện phải thực sự được dataset hỗ trợ.
	provided := map[string]bool{
		"ward_code":      in.Filters.WardCode != "",
		"industry":       in.Filters.Industry != "",
		"source":         in.Filters.Source != "",
		"ward_type":      in.Filters.WardType != "",
		"min_population": in.Filters.MinPopulation != nil,
		"layer_id":       in.Filters.LayerID != nil,
		"land_type_code": in.Filters.LandTypeCode != "",
		"land_type_name": in.Filters.LandTypeName != "",
		"project_name":   in.Filters.ProjectName != "",
		"decision":       in.Filters.Decision != "",
		"term":           in.Filters.Term != "",
	}
	for key, present := range provided {
		if _, permitted := spec.Description.Filters[key]; present && !permitted {
			return in, fmt.Errorf("unsupported filter: %s", key)
		}
	}

	if in.OrderBy == "" {
		in.OrderBy = in.Metrics[0]
	}
	if !metrics[in.OrderBy] {
		return in, fmt.Errorf("order_by must be a requested metric")
	}

	if in.Limit == 0 {
		in.Limit = 10
	}
	if in.Limit < 1 || in.Limit > spec.Description.MaxRows {
		return in, fmt.Errorf("invalid limit")
	}

	ward := in.Filters.WardCode
	if ward != "" && (len(ward) != 5 ||
		strings.ContainsFunc(ward, func(r rune) bool {
			return r < '0' || r > '9'
		})) {
		return in, fmt.Errorf("ward_code must contain five ASCII digits")
	}

	if len(in.Filters.Industry) > 160 ||
		strings.ContainsRune(in.Filters.Industry, 0) {
		return in, fmt.Errorf("invalid industry filter")
	}

	if v := in.Filters.MinPopulation; v != nil &&
		(*v < 0 || math.IsNaN(*v) || math.IsInf(*v, 0)) {
		return in, fmt.Errorf("invalid min_population")
	}


	for _, v := range []string{in.Filters.LandTypeCode, in.Filters.LandTypeName, in.Filters.ProjectName, in.Filters.Decision, in.Filters.Term} {
		if len(v) > 160 || strings.ContainsRune(v, 0) {
			return in, fmt.Errorf("invalid planning text filter")
		}
	}

	// Quy tắc đặc thù thuộc từng entry registry.
	if spec.Validate != nil {
		if err := spec.Validate(in); err != nil {
			return in, err
		}
	}

	return in, nil
}

func RegisterDatasetTools(server *mcp.Server, pool *pgxpool.Pool) {
	queries := dbgen.New(pool)
	registerPlanningAreaTools(server, queries)
	registerEnterpriseRankingTool(server, queries)

	addRead(
		server,
		"describe_query_schema",
		"Mô tả các dataset phân tích được phép. "+
			"Gọi trước query_dataset để biết metric, group_by, filters "+
			"và quy tắc tổng hợp. Đây chỉ là metadata, không phải số liệu.",
		describeQuerySchema,
	)

	addRead(
		server,
		"query_dataset",
		"Truy vấn dữ liệu phân tích từ dataset đã duyệt. "+
			"Phải khám phá schema trước. Không nhận raw SQL. "+
			"Đọc status để phân biệt thành công, rỗng, không hỗ trợ và lỗi truy vấn.",
		func(ctx context.Context, in datasetQuery) (map[string]any, error) {
			_, known := datasetRegistry[strings.TrimSpace(in.Dataset)]
			if !known {
				return map[string]any{
					"status":  "unsupported",
					"message": "Dataset không được hỗ trợ.",
				}, nil
			}

			normalized, err := normalizeDatasetQuery(in)
			if err != nil {
				// Chỉ chứa lỗi validation do server tự sinh.
				return map[string]any{
					"status":  "invalid_request",
					"message": err.Error(),
				}, nil
			}

			payload, err := json.Marshal(normalized)
			if err != nil {
				return nil, err
			}

			spec := datasetRegistry[normalized.Dataset]
			raw, err := spec.Execute(ctx, queries, string(payload))
			if err != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}

				// Không chuyển lỗi SQL, DSN, tên bảng nội bộ lên Gemini.
				return map[string]any{
					"status":  "query_error",
					"dataset": normalized.Dataset,
					"message": "Không thể thực thi truy vấn dataset.",
				}, nil
			}

			var result map[string]any
			if err := json.Unmarshal([]byte(raw), &result); err != nil ||
				result == nil {
				return map[string]any{
					"status":  "query_error",
					"message": "Không đọc được kết quả dataset.",
				}, nil
			}

			rows, ok := result["rows"].([]any)
			if !ok {
				return map[string]any{
					"status":  "query_error",
					"message": "Kết quả dataset không đúng định dạng.",
				}, nil
			}

			// New datasets report preparation/quality status from SQL; never turn
			// partial or missing summaries into a definitive empty result.
			if status, exists := result["status"]; exists {
				switch status, _ := status.(string); status {
				case "ok", "empty", "partial", "missing_data", "invalid_request":
				default:
					return map[string]any{
						"status": "query_error",
						"message": "Trạng thái dataset không hợp lệ.",
					}, nil
				}
			} else if len(rows) == 0 {
				result["status"] = "empty"
			} else {
				result["status"] = "ok"
			}
			return result, nil
		},
	)
}

func NewDatasetDemoServer(pool *pgxpool.Pool) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "market-mcp-dataset-demo",
		Version: "0.2.0",
	}, nil)

	RegisterDatasetTools(server, pool)
	return server
}
