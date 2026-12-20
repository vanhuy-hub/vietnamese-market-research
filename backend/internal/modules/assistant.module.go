package modules

import (
	"os"
	"strings"

	"app/internal/assistant"
	"app/internal/assistant/llm"
	"app/internal/assistant/advisory"
	advisoryplanner "app/internal/assistant/advisory/planner"
	advisorycomposer "app/internal/assistant/advisory/composer"
	"app/internal/assistant/planner"
	"app/internal/assistant/tools"
	"app/internal/handlers"
	"app/internal/legalreader"
	"app/internal/repositories"
 dbgen "app/internal/platform/database/sqlc"
	"app/internal/routes"
	"app/internal/services"

	"github.com/jackc/pgx/v5/pgxpool"
)

type AssistantModule struct {
	handler *handlers.AssistantHandler
	router routes.Router
 service *assistant.Service
}

func NewAssistantModule(pool *pgxpool.Pool, key, model string) (*AssistantModule, error) {
	geography := services.NewGeographyService(repositories.NewSQLCGeographyRepository(pool))
	market := services.NewMarketService(repositories.NewSQLCMarketRepository(pool))

	resolve, err := tools.NewResolveAdminAreaTool(geography)
	if err != nil {
		return nil, err
	}
	indicators, err := tools.NewGetAreaIndicatorsTool(market)
	if err != nil {
		return nil, err
	}
	legal, err := tools.NewSearchLegalEvidenceTool(pool, key)
	if err != nil {
		return nil, err
	}

	series, err := tools.NewGetIndicatorSeriesTool(market)
	if err != nil { return nil, err }
	osm := services.NewOSMService(repositories.NewSQLCOSMRepository(pool))
	queries := dbgen.New(pool)
	catalog, err := tools.NewListAvailableIndicatorsTool(market)
	if err != nil { return nil, err }
	ranking,err:=tools.NewListAreaRankingsTool(market)
	if err!=nil{return nil,err}
	screening,err:=tools.NewScreenAreasTool(market)
	if err!=nil{return nil,err}
	definition,err:=tools.NewGetIndicatorDefinitionTool(market)
	if err!=nil{return nil,err}
	years,err:=tools.NewListAvailableYearsTool(market)
	if err!=nil{return nil,err}
	highlights,err:=tools.NewGetAreaHighlightsTool(market)
	if err!=nil{return nil,err}
	service, err := assistant.NewService(assistant.Toolset{
		HistoricalOSM: geography.HistoricalOSM,
		ProvinceCrosswalk: queries,
		ResolveBoundaryAtDate: geography.ResolveBoundarySetAtDate, GetBoundaryCoverage: geography.GetBoundaryCoverage,
		Wards:queries,ListWards:geography.ListWardsByProvinceCode,GetAdminArea:geography.GetAdminAreaByID,
		OSMFeatures: &tools.ListAreaOSMFeaturesTool{Reader:osm}, OSMSpatial: &tools.OSMSpatialTool{Reader:osm},
		Coverage:queries,Locality:queries,
		Rankings:ranking,Screening:screening,Highlights:highlights,AreaYears:years,Definition:definition,
		ResolveLegalDocument: &tools.ResolveLegalDocumentTool{Reader:dbgen.New(pool)},
		ResolveIndicator: &tools.ResolveIndicatorTool{Catalog:catalog, Aliases:queries},
		IndicatorYears: queries,
		GetIndicatorSeries: series,
		GetAreaOSMSummary: &tools.GetAreaOSMSummaryTool{Reader:osm},
		ListProvinces: geography.ListProvinces,
		ResolveAdminArea: resolve,
		GetAreaIndicators: indicators, SearchLegalEvidence: legal,
	}, llm.NewGemini(key, model))
	if err != nil {
		return nil, err
	}
	plannerModel := strings.TrimSpace(os.Getenv("ASSISTANT_PLANNER_MODEL"))
	if plannerModel=="" {plannerModel=model}
	planningClient:=planner.NewGemini(key,plannerModel)
	plannerFirst:=!strings.EqualFold(strings.TrimSpace(os.Getenv("ASSISTANT_PLANNER_FIRST_ENABLED")),"false")
	if plannerFirst && strings.TrimSpace(key)!="" && strings.TrimSpace(plannerModel)!=""{
		service.SetTurnPlanner(planningClient)
	}
	if plannerFirst || strings.EqualFold(strings.TrimSpace(os.Getenv("ASSISTANT_PLANNER_ENABLED")),"true"){
		service.SetLegalPlanner(planningClient)
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("ASSISTANT_ADVISORY_LLM_ENABLED")),"true") {
		advisoryModel:=strings.TrimSpace(os.Getenv("ASSISTANT_ADVISORY_MODEL"))
		if advisoryModel=="" {advisoryModel=model}
		service.SetAdvisoryService(advisory.Service{
			Planner:advisoryplanner.NewGemini(key,advisoryModel),
			Composer:advisorycomposer.NewGemini(key,advisoryModel),
		})
	}
	reader:=legalreader.New(queries)
	service.SetLegalReader(reader)
	handler := handlers.NewAssistantHandler(service)
	return &AssistantModule{service:service, handler:handler, router:routes.NewAssistantRouter(handler)}, nil
}

func (m *AssistantModule) Service() *assistant.Service { return m.service }

func (m *AssistantModule) Router() routes.Router {
	return m.router
}


func (m *AssistantModule) UseGeneralDevAnswerer(answerer services.ConversationAnswerer) {
	m.handler.SetGeneralAnswerer(answerer)
}
