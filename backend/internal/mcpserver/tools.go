package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"app/internal/assistant"
	"app/internal/assistant/mcpquery"
	"app/internal/assistant/tools"
	"app/internal/domains"
	"app/internal/legalreader"
	dbgen "app/internal/platform/database/sqlc"
	"app/internal/repositories"
	"app/internal/services"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func NewServer(pool *pgxpool.Pool, googleKey string, mapSearch ...*services.MapSearchService) (*mcp.Server, error) {
	geography := services.NewGeographyService(repositories.NewSQLCGeographyRepository(pool))
	market := services.NewMarketService(repositories.NewSQLCMarketRepository(pool))
	osm := services.NewOSMService(repositories.NewSQLCOSMRepository(pool))
	queries := dbgen.New(pool)
	server := mcp.NewServer(&mcp.Implementation{Name: "market-research", Version: "0.2.0"}, nil)

	admin, err := tools.NewResolveAdminAreaTool(geography)
	if err != nil {
		return nil, err
	}
	indicators, err := tools.NewGetAreaIndicatorsTool(market)
	if err != nil {
		return nil, err
	}
	definition, err := tools.NewGetIndicatorDefinitionTool(market)
	if err != nil {
		return nil, err
	}
	catalog, err := tools.NewListAvailableIndicatorsTool(market)
	if err != nil {
		return nil, err
	}
	series, err := tools.NewGetIndicatorSeriesTool(market)
	if err != nil {
		return nil, err
	}
	years, err := tools.NewListAvailableYearsTool(market)
	if err != nil {
		return nil, err
	}
	ranks, err := tools.NewListAreaRankingsTool(market)
	if err != nil {
		return nil, err
	}
	screening, err := tools.NewScreenAreasTool(market)
	if err != nil {
		return nil, err
	}
	screening.ListWards = geography.ListWardsByProvinceCode
	highlights, err := tools.NewGetAreaHighlightsTool(market)
	if err != nil {
		return nil, err
	}
	legal, err := tools.NewSearchLegalEvidenceTool(pool, googleKey)
	if err != nil {
		return nil, err
	}

	addRead(server, "resolve_admin_area", "Tìm ID địa bàn thật từ tên tỉnh/xã/phường trong một bộ địa giới. Gọi riêng cho từng vế so sánh; nhiều địa bàn khác nhau không phải là trùng tên. ID trả về dùng cho các tool tiếp theo.", admin.Execute)
	addRead(server, "get_area_indicators", "Lấy số liệu thực đo cho một area_id, một năm và các mã indicator_codes. Mỗi dòng gồm chỉ tiêu, năm, giá trị, đơn vị và nguồn/bảng nếu có. So sánh thì gọi cho từng địa bàn cùng năm và cùng bộ địa giới. Không bỏ trống danh sách mã trừ khi thật sự cần toàn bộ.", indicators.Execute)
	overviewTools := assistant.Toolset{
		GetAdminArea: geography.GetAdminAreaByID,
		Locality: queries, IndicatorYears: queries, GetAreaIndicators: indicators,
		GetAreaOSMSummary: &tools.GetAreaOSMSummaryTool{Reader:osm},
	}
	addRead(server, "get_area_overview", "Giới thiệu/tổng quan một tỉnh hoặc xã/phường: hành chính, dân số và diện tích, cơ sở hạ tầng, tài nguyên thiên nhiên, chỉ số kinh tế nổi bật. Resolve địa bàn trước; không lấy số liệu tỉnh thay cho xã. Dùng các claim kèm evidence, giữ đúng nguồn/kỳ thống kê, không suy diễn phần thiếu và không dùng làm kết luận đầu tư.", func(ctx context.Context, in assistant.MCPLocalityOverviewInput)(assistant.Result,error){
		return overviewTools.MCPLocalityOverview(ctx,in,geography.GetWardByProvinceAndCode)
	})
	registerLegacyIndicator(server, definition)
	addRead(server, "get_indicator_definition", "Đọc định nghĩa, đơn vị và nguồn gốc của mã chỉ tiêu; không trả giá trị thực đo của địa bàn.", definition.Execute)
	addRead(server, "list_available_indicators", "Liệt kê mã, tên và đơn vị chỉ tiêu có dữ liệu ở chính area_id. Dùng để khám phá dữ liệu; không phải giá trị thực đo.", catalog.Execute)
	addRead(server, "get_indicator_series", "Lấy chuỗi số liệu theo năm cho một chỉ tiêu và một địa bàn. Dùng khi hỏi xu hướng. Mốc năm thiếu không được suy diễn.", series.Execute)
	addRead(server, "list_available_years", "Liệt kê các năm có dữ liệu của địa bàn, không khẳng định mọi chỉ tiêu có mặt trong mỗi năm.", years.Execute)
	addRead(server, "list_area_rankings", "Xếp hạng theo một mã chỉ tiêu, năm và bộ địa giới. target_area_id dùng khi hỏi thứ hạng riêng một địa bàn. Không dùng một bảng xếp hạng chỉ tiêu làm kết luận đầu tư.", ranks.Execute)
	addRead(
		server,
		"screen_areas",
		"Lọc địa bàn theo một hoặc nhiều điều kiện số liệu AND. "+
			"Cấp tỉnh: admin_level=1, year là năm thống kê. "+
			"Lọc xã/phường phải resolve tỉnh trước, truyền admin_level=3 "+
			"và parent_area_id từ resolver. "+
			"Đà Nẵng sau sáp nhập dùng boundary_code=vn_admin_2025_34. "+
			"Dân số bản chụp dùng danang_map_ward_population; "+
			"mật độ bản chụp dùng danang_map_ward_population_density. "+
			"Với truy vấn chỉ gồm bản chụp, bỏ year, không tự chọn năm thống kê. "+
			"Mặc định không trộn chỉ tiêu theo năm và bản chụp; nếu yêu cầu kết hợp dân số/mật độ bản chụp và thu nhập theo năm của Đà Nẵng, dùng allow_mixed_periods=true và year riêng cho thu nhập. Kỳ dữ liệu phải ghi riêng. ward_type=ward nếu chỉ phường, commune nếu chỉ xã, all nếu cả hai. "+
			"gt là lớn hơn, gte là lớn hơn hoặc bằng. "+
			"sort_indicator_code có thể khác chỉ tiêu dùng để lọc. "+
			"Lọc toàn bộ tập trước khi sort và phân trang, limit tối đa 30 với bản chụp. "+
			"Nếu có năm thống kê cụ thể mà bản chụp không đáp ứng được, báo thiếu dữ liệu.",
		screening.Execute,
	)
	addRead(server, "get_area_highlights", "Lấy chỉ tiêu nổi bật và thứ hạng của một địa bàn trong một năm, theo dữ liệu và mẫu so sánh của kho.", highlights.Execute)

	resolver := tools.ResolveIndicatorTool{Catalog: catalog, Aliases: queries}
	addRead(server, "resolve_indicator", "Tìm mã chỉ tiêu từ cụm tiếng Việt trong catalog của đúng địa bàn. Kết quả là ứng viên, chưa phải số liệu.", func(ctx context.Context, in areaQuery) ([]tools.IndicatorDefinitionOutput, error) {
		return resolver.Execute(ctx, in.AreaID, in.Query)
	})
	documents := tools.ResolveLegalDocumentTool{Reader: queries}
	exactDocument := func(ctx context.Context, number, asOf string) (tools.DocumentCandidate, bool, error) {
		number = strings.TrimSpace(number)
		rows, err := documents.Execute(ctx, number, lookupDate(asOf))
		if err != nil {
			return tools.DocumentCandidate{}, false, err
		}
		var picked tools.DocumentCandidate
		for _, row := range rows {
			if !strings.EqualFold(row.Number, number) {
				continue
			}
			if picked.ID != "" && picked.ID != row.ID {
				return tools.DocumentCandidate{}, false, nil
			}
			picked = row
		}
		return picked, picked.ID != "", nil
	}
	addRead(server, "resolve_legal_document", "Tìm tên, số hiệu và metadata văn bản từ tên hoặc số hiệu. query chỉ là tên/số hiệu, không gửi cả câu hỏi. Không kết luận áp dụng từ việc tìm thấy tên văn bản.", func(ctx context.Context, in legalDocumentInput) ([]tools.DocumentCandidate, error) {
		if strings.TrimSpace(in.Query) == "" {
			return nil, errors.New("query is required")
		}
		return documents.Execute(ctx, in.Query, lookupDate(in.AsOf))
	})
	addRead(server, "search_legal_evidence", "Tìm căn cứ pháp lý từ kho RAG. Với yêu cầu đọc một luật theo chủ đề, resolve tên luật trước, truyền document_number đã xác minh, read_document=true và keywords là chủ đề đã chuẩn hóa. read_document=true chỉ đọc nội dung nguồn, không kết luận hiệu lực. Với câu hỏi áp dụng, giữ false, truyền ngày và địa bàn nếu được nêu; chỉ kết luận khi căn cứ đủ. Trích điều/khoản, số hiệu, ngày, URL trang nguồn hoặc PDF nếu dữ liệu có.", func(ctx context.Context, in legalInput) (tools.SearchLegalEvidenceOutput, error) {
		readMode := ""
		if in.ReadDocument {
			switch {
			case in.Article != "":
				readMode = "extract"
			case in.Keywords != "":
				readMode = "topic"
			default:
				readMode = "overview"
			}
		}
		var documentID string
		if in.ReadDocument {
			doc, ok, err := exactDocument(ctx, in.DocumentNumber, in.AsOf)
			if err != nil {
				return tools.SearchLegalEvidenceOutput{}, err
			}
			if !ok {
				return tools.SearchLegalEvidenceOutput{
					Status:        "needs_clarification",
					Clarification: "Tra số hiệu duy nhất bằng resolve_legal_document trước.",
				}, nil
			}
			documentID, in.DocumentNumber = doc.ID, doc.Number
		}
		return legal.Execute(ctx, tools.SearchLegalEvidenceInput{

			DocumentID: documentID,
			Question:   in.Question, Keywords: in.Keywords, AreaID: in.AreaID, AsOf: in.AsOf,
			DocumentNumber: in.DocumentNumber, ArticleNumber: in.Article, ClauseNumber: in.Clause,
			KeywordOnly: in.KeywordOnly, Limit: in.Limit, ReadMode: readMode,
		})
	})

	registerLegalDiscovery(server, pool, googleKey)
	reader := legalreader.New(queries)
	addRead(server, "list_local_legal_documents", "Liệt kê văn bản trong hồ sơ địa phương theo mã tỉnh và bộ địa giới. Danh mục không chứng minh từng văn bản đang áp dụng.", func(ctx context.Context, in struct {
		ProvinceCode string `json:"province_code"`
		Boundary     string `json:"boundary_code,omitempty"`
	}) (legalreader.Directory, error) {
		return reader.List(ctx, in.ProvinceCode, in.Boundary)
	})
	addRead(server, "get_legal_document", "Lấy metadata, mục lục, liên kết trang nguồn/PDF của văn bản. key là số hiệu hoặc khóa đã tìm thấy, không phải cả câu hỏi.", func(ctx context.Context, in struct {
		Key string `json:"key"`
	}) (legalreader.Detail, error) {
		key := strings.TrimSpace(in.Key)
		if strings.Contains(key, "/") {
			doc, ok, err := exactDocument(ctx, key, "")
			if err != nil {
				return legalreader.Detail{}, err
			}
			if !ok {
				return legalreader.Detail{}, errors.New("số hiệu không khớp duy nhất")
			}
			key = base64.RawURLEncoding.EncodeToString([]byte(doc.ID))
		}
		return reader.Detail(ctx, key)
	})
	addRead(server, "get_legal_document_section", "Đọc một mục/Điều theo section_key từ mục lục văn bản; đây là đọc nguồn, không chứng minh hiệu lực áp dụng.", func(ctx context.Context, in struct {
		Key        string `json:"key"`
		SectionKey string `json:"section_key"`
	}) (legalSectionToolOutput, error) {
		_, doc, err := reader.Resolve(ctx, strings.TrimSpace(in.Key))
		if err != nil {
			return legalSectionToolOutput{}, err
		}
		section, err := reader.Section(ctx, strings.TrimSpace(in.Key), in.SectionKey)
		return legalSectionToolOutput{Document: doc, SectionDetail: section}, err
	})

	query := mcpquery.Service{
		DB: queries, ResolveArea: admin.Execute, Snapshot: indicators.Execute,
		Series: series.Execute, Rank: ranks.Execute, Definition: definition.Execute,
		ListWards: geography.ListWardsByProvinceCode,
	}
	addRead(server, "search_data_catalog", "Tìm mã chỉ tiêu thật từ tên/từ đồng nghĩa tiếng Việt. Có thể gửi tên địa bàn để nhận các năm có dữ liệu cho từng chỉ tiêu. Trả metadata, không trả số đo. Khi chưa biết mã, tra trước khi gọi query_indicators.", query.Search)
	addRead(server, "query_indicators", "Tra chỉ tiêu: lookup, compare, series hoặc rank. Với rank xã/phường, truyền rank_parent là tên tỉnh/thành, không truyền areas. Nếu hỏi xếp hạng dân số hoặc mật độ xã/phường Đà Nẵng mà không yêu cầu năm thống kê, dùng danang_map_ward_population hoặc danang_map_ward_population_density với rank_parent=Thành phố Đà Nẵng và bỏ year. Đây là bản chụp, không phải số liệu thống kê theo năm. Lookup/compare xã phường dùng cùng mã bản chụp, area cho diện tích hành chính nếu không hỏi năm; allow_mixed_periods=true khi phối hợp với thu nhập năm (year chỉ cho dữ liệu annual). Rank ward_type=ward/commune/all, rank_target là tên chính xác xã/phường nếu hỏi thứ hạng riêng; không lọc sau top N. Các chỉ tiêu theo năm dùng mã từ catalog; không tự bịa hoặc đổi năm.", query.Query)
	registerGeography(server, geography, queries)
	registerOSM(server, osm, geography)
	registerEnterpriseTools(server, queries)
	registerConstraintCoverage(server)
 var search *services.MapSearchService
 if len(mapSearch)>0 { search=mapSearch[0] }
 registerPlanningTools(server,pool,geography,search)
	return server, nil
}

func addRead[I, O any](server *mcp.Server, name, description string, execute func(context.Context, I) (O, error)) {
	mcp.AddTool(server, &mcp.Tool{
		Name: name, Description: description,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in I) (*mcp.CallToolResult, any, error) {
		timeout := 15*time.Second
		if name == "search_legal_documents_by_topic" || name == "search_investment_policies" { timeout = 20*time.Second }
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		result, err := execute(ctx, in)
		if err != nil {
			// Do not send underlying database/provider diagnostics or credentials to the model.
			return nil, nil, errors.New("tra cứu thất bại; kiểm tra tham số, dữ liệu và dịch vụ phụ thuộc")
		}
		payload, err := json.Marshal(result)
		if err != nil || len(payload) > 48*1024 {
			return nil, nil, errors.New("kết quả không thể chuyển tiếp; thu hẹp bộ lọc hoặc giảm limit")
		}
		return nil, map[string]any{"data": json.RawMessage(payload)}, nil
	})
}

type areaQuery struct {
	AreaID int64  `json:"area_id" jsonschema:"ID lấy từ resolve_admin_area"`
	Query  string `json:"query" jsonschema:"Tên chỉ tiêu bằng tiếng Việt hoặc mã chỉ tiêu"`
}

type legalDocumentInput struct {
	Query string `json:"query"`
	AsOf  string `json:"as_of,omitempty" jsonschema:"Ngày YYYY-MM-DD"`
}

type legalInput struct {
	Question       string `json:"question"`
	Keywords       string `json:"keywords,omitempty"`
	DocumentNumber string `json:"document_number,omitempty"`
	Article        string `json:"article,omitempty"`
	Clause         string `json:"clause,omitempty"`
	ReadDocument   bool   `json:"read_document,omitempty"`
	AreaID         int64  `json:"area_id,omitempty"`
	AsOf           string `json:"as_of,omitempty"`
	KeywordOnly    bool   `json:"keyword_only,omitempty"`
	Limit          int    `json:"limit,omitempty"`
}

func lookupDate(date string) string {
	if strings.TrimSpace(date) != "" {
		return strings.TrimSpace(date)
	}
	return time.Now().In(time.FixedZone("ICT", 7*3600)).Format(time.DateOnly)
}

type emptyInput struct{}
type areaInput struct {
	AreaID   int64  `json:"area_id" jsonschema:"ID đã xác minh bằng resolve_admin_area"`
	Boundary string `json:"boundary_code,omitempty" jsonschema:"Bộ địa giới đúng với ID; bỏ trống nếu dùng bộ hiện hành"`
}
type boundaryInput struct {
	Boundary string `json:"boundary_code,omitempty"`
}

func registerGeography(s *mcp.Server, geo *services.GeographyService, q *dbgen.Queries) {
	addRead(s, "list_indicator_coverage", "Kiểm tra năm và số địa bàn có số liệu cho một mã chỉ tiêu, theo bộ địa giới và cấp hành chính. Không phải bảng quan sát.", func(ctx context.Context, in struct {
		Code      string `json:"indicator_code"`
		Boundary  string `json:"boundary_code,omitempty"`
		ParentID  int64  `json:"parent_area_id,omitempty"`
		TotalOnly bool   `json:"total_only,omitempty"`
	}) ([]dbgen.ListAssistantIndicatorCoverageRow, error) {
		return q.ListAssistantIndicatorCoverage(ctx, dbgen.ListAssistantIndicatorCoverageParams{IndicatorCode: in.Code, BoundaryCode: in.Boundary, ParentAreaID: in.ParentID, TotalOnly: in.TotalOnly})
	})
	addRead(s, "list_boundary_sets", "Liệt kê các bộ địa giới hành chính đã nạp.", func(ctx context.Context, _ emptyInput) ([]domains.BoundarySet, error) {
		return geo.ListBoundarySets(ctx)
	})
	addRead(s, "resolve_admin_area_at_date", "Tìm địa bàn thuộc bộ địa giới tại ngày được nêu, không dùng ngày hiệu lực luật hay năm thống kê thay cho ngày địa giới.", func(ctx context.Context, in struct {
		Query        string `json:"query"`
		BoundaryAsOf string `json:"boundary_as_of" jsonschema:"Ngày địa giới YYYY-MM-DD"`
	}) (tools.ResolveAdminAreaOutput, error) {
		set, err := geo.ResolveBoundarySetAtDate(ctx, in.BoundaryAsOf)
		if err != nil {
			return tools.ResolveAdminAreaOutput{}, err
		}
		resolver, err := tools.NewResolveAdminAreaTool(geo)
		if err != nil {
			return tools.ResolveAdminAreaOutput{}, err
		}
		return resolver.Execute(ctx, tools.ResolveAdminAreaInput{Query: in.Query, BoundaryCode: set.Code})
	})
	addRead(s, "list_provinces", "Liệt kê tỉnh/thành theo một bộ địa giới. Dùng vn_admin_pre_2025_63 cho trước sáp nhập, vn_admin_2025_34 cho sau sáp nhập.", func(ctx context.Context, in boundaryInput) ([]domains.ProvinceSummary, error) {
		return geo.ListProvinces(ctx, in.Boundary)
	})
	addRead(s, "list_wards", "Liệt kê xã/phường/thị trấn trong tỉnh theo mã hành chính province_code và bộ địa giới. Không dùng ID nội bộ làm mã tỉnh.", func(ctx context.Context, in struct {
		ProvinceCode string `json:"province_code"`
		Boundary     string `json:"boundary_code,omitempty"`
	}) ([]domains.WardSummary, error) {
		return geo.ListWardsByProvinceCode(ctx, in.Boundary, in.ProvinceCode)
	})
	addRead(s, "get_admin_area", "Đọc thông tin hành chính của một địa bàn đã xác minh, theo đúng bộ địa giới.", func(ctx context.Context, in areaInput) (domains.AdminAreaDetail, error) {
		return geo.GetAdminAreaByID(ctx, in.Boundary, in.AreaID)
	})
	addRead(s, "get_locality_boundary", "Lấy diện tích ranh giới và nguồn của một địa bàn; không diễn giải diện tích tính từ polygon thành thống kê chính thức hoặc diện tích đất có thể đầu tư.", func(ctx context.Context, in areaInput) (dbgen.GetAssistantLocalityBoundaryRow, error) {
		return q.GetAssistantLocalityBoundary(ctx, dbgen.GetAssistantLocalityBoundaryParams{AreaID: in.AreaID, BoundaryCode: in.Boundary})
	})
	addRead(s, "list_locality_neighbors", "Tìm các địa phương cùng cấp có đoạn ranh giới chung. Không tính địa phương chỉ chạm góc.", func(ctx context.Context, in areaInput) ([]dbgen.ListAssistantLocalityNeighborsRow, error) {
		return q.ListAssistantLocalityNeighbors(ctx, dbgen.ListAssistantLocalityNeighborsParams{AreaID: in.AreaID, BoundaryCode: in.Boundary})
	})
	addRead(s, "list_province_lineage", "Đọc bảng đối chiếu tỉnh trước và sau sáp nhập. Dùng khi hỏi tỉnh nào được gộp với nhau. Không suy ra văn bản cũ áp dụng cho toàn tỉnh mới.", func(ctx context.Context, _ emptyInput) ([]dbgen.ListAssistantProvinceCrosswalkRow, error) {
		return q.ListAssistantProvinceCrosswalk(ctx)
	})
	addRead(s, "get_boundary_coverage", "Kiểm tra số đơn vị có polygon/OSM link trong một bộ địa giới và cấp hành chính. Dữ liệu thiếu không có nghĩa không tồn tại địa bàn.", func(ctx context.Context, in struct {
		Boundary string `json:"boundary_code"`
		Level    int16  `json:"admin_level" jsonschema:"1 là tỉnh/thành; cấp dưới theo catalog GIS"`
	}) (domains.BoundaryCoverage, error) {
		return geo.GetBoundaryCoverage(ctx, in.Boundary, in.Level)
	})
	addRead(s, "list_indicator_years", "Tìm các năm có dữ liệu của đúng một hoặc nhiều chỉ tiêu ở các ID địa bàn đã phân giải; giao các tập năm để chọn năm so sánh chung.", func(ctx context.Context, in struct {
		AreaIDs     []int64  `json:"area_ids"`
		Codes       []string `json:"indicator_codes"`
		ThroughYear int16    `json:"not_after_year,omitempty"`
	}) ([]dbgen.ListAssistantIndicatorYearsRow, error) {
		if len(in.AreaIDs) == 0 || len(in.AreaIDs) > 8 || len(in.Codes) == 0 || len(in.Codes) > 12 {
			return nil, errors.New("invalid area or indicator count")
		}
		if in.ThroughYear == 0 {
			in.ThroughYear = 9999
		}
		return q.ListAssistantIndicatorYears(ctx, dbgen.ListAssistantIndicatorYearsParams{AreaIds: in.AreaIDs, IndicatorCodes: in.Codes, NotAfterYear: in.ThroughYear})
	})
}

type legalSectionToolOutput struct {
	Document legalreader.Document `json:"document"`
	legalreader.SectionDetail
}

