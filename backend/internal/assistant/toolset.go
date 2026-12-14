package assistant

import (
	"context"

	"app/internal/assistant/tools"
	"app/internal/domains"
)

type legalEvidenceLookup interface {
	Execute(context.Context,tools.SearchLegalEvidenceInput)(tools.SearchLegalEvidenceOutput,error)
}

type Toolset struct {
	ProvinceCrosswalk provinceCrosswalkReader
	Locality localityReader
	Wards wardReader
	ListWards wardLister
	HistoricalOSM func(context.Context, int64, string, string, int64, []string) (domains.HistoricalOSMList, error)
	ResolveBoundaryAtDate func(context.Context, string) (domains.BoundarySet, error)
	GetBoundaryCoverage func(context.Context, string, int16) (domains.BoundaryCoverage, error)
	GetAdminArea func(context.Context,string,int64)(domains.AdminAreaDetail,error)
	OSMFeatures *tools.ListAreaOSMFeaturesTool
	OSMSpatial *tools.OSMSpatialTool
	Coverage coverageReader
	Rankings *tools.ListAreaRankingsTool
	Screening *tools.ScreenAreasTool
	Highlights *tools.GetAreaHighlightsTool
	AreaYears *tools.ListAvailableYearsTool
	Definition *tools.GetIndicatorDefinitionTool
	IndicatorYears indicatorYearReader
	GetIndicatorSeries *tools.GetIndicatorSeriesTool
	GetAreaOSMSummary *tools.GetAreaOSMSummaryTool
	ResolveLegalDocument *tools.ResolveLegalDocumentTool
	ResolveIndicator *tools.ResolveIndicatorTool
	ListProvinces func(context.Context, string) ([]domains.ProvinceSummary, error)
	ResolveAdminArea    *tools.ResolveAdminAreaTool
	GetAreaIndicators   *tools.GetAreaIndicatorsTool
	SearchLegalEvidence legalEvidenceLookup
}
