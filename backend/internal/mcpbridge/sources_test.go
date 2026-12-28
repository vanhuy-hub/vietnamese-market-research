package mcpbridge

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"app/internal/assistant"
	"app/internal/assistant/mcpquery"
	"app/internal/assistant/tools"
	"app/internal/mcpagent"
)

func rawTool(t *testing.T, tool string, data any) mcpagent.Evidence {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil { t.Fatal(err) }
	return mcpagent.Evidence{ID:"tool-1",Tool:tool,Data:raw}
}

func TestProjectSourcesKeepsBothAreasAndDistinctIDs(t *testing.T) {
	observation := tools.AreaIndicatorObservation{
		IndicatorCode:"population", IndicatorName:"Dân số", Year:2025, Value:4000, Unit:"người",
		Source:tools.IndicatorSourceReference{Name:"Nguồn kiểm thử"},
	}
	query := mcpquery.QueryResult{Status:"ok",Operation:"compare", Snapshots:[]tools.GetAreaIndicatorsOutput{
		{Area:tools.MarketAreaReference{Name:"Hà Nội"}, Observations:[]tools.AreaIndicatorObservation{observation}},
		{Area:tools.MarketAreaReference{Name:"Bắc Ninh"}, Observations:[]tools.AreaIndicatorObservation{observation}},
	}}
	rows, _ := projectSources([]mcpagent.Evidence{rawTool(t,"query_indicators",query)})
	if len(rows)!=2 { t.Fatalf("got %d rows",len(rows)) }
	for i, name := range []string{"Hà Nội","Bắc Ninh"} {
		var view assistant.Evidence
		if err := json.Unmarshal(rows[i].Data,&view); err != nil { t.Fatal(err) }
		if view.Area==nil || view.Area.Name!=name || view.Observation==nil || view.Observation.Year!=2025 ||
			view.Observation.Source.Name=="" || view.ID!=rows[i].ID || rows[0].ID==rows[1].ID {
			t.Fatalf("incorrect source at %d: %+v",i,view)
		}
	}
}

func TestProjectSourcesDistinguishesReadAndMissing(t *testing.T) {
	doc := tools.SearchLegalEvidenceOutput{Status:"ok",Evidence:[]tools.LegalEvidenceOutput{{
		DocumentNumber:"72/2020/QH14",Article:"54",Content:"Đoạn fixture",
		DateRank:-1,AreaRank:-1,EffectiveFrom:"2022-01-01",
	}}}
	miss := tools.SearchLegalEvidenceOutput{Status:"insufficient_evidence"}
	rows, notes := projectSources([]mcpagent.Evidence{
		rawTool(t,"resolve_legal_document",[]string{"metadata is not a passage"}),
		rawTool(t,"search_legal_evidence",miss),rawTool(t,"search_legal_evidence",doc),
	})
	if len(rows)!=1 || len(notes)==0 { t.Fatalf("rows=%d notes=%v",len(rows),notes) }
	var view assistant.Evidence
	if err := json.Unmarshal(rows[0].Data,&view); err!=nil { t.Fatal(err) }
	if view.Legal==nil || view.Legal.EffectiveFrom!="2022-01-01" || view.Legal.DateRank!=-1 { t.Fatalf("incorrect legal source: %+v",view) }
}

// Regression: a large response must not starve the metrics from subsequent
// calls, especially both wards in the user's supermarket comparison.
func TestProjectionBudgetPreservesLaterCriteria(t *testing.T) {
	catalogs := make([]map[string]string, 90)
	for i := range catalogs {
		catalogs[i] = map[string]string{"source": fmt.Sprintf("source_%d", i), "label": fmt.Sprintf("Danh mục %d", i), "description": "Dữ liệu tham khảo"}
	}
	income := tools.AreaIndicatorObservation{
		IndicatorCode: "income_per_capita_annual", IndicatorName: "Thu nhập bình quân đầu người",
		Year: 2026, Value: 94.407, Unit: "triệu đồng/người/năm",
		Source: tools.IndicatorSourceReference{Name: "UBND thành phố Đà Nẵng"},
	}
	other := income
	other.Value = 80.677
	query := mcpquery.QueryResult{Status: "ok", Operation: "compare", Snapshots: []tools.GetAreaIndicatorsOutput{
		{Area: tools.MarketAreaReference{ID: 2575, FullName: "Phường Hải Châu"}, Observations: []tools.AreaIndicatorObservation{income}},
		{Area: tools.MarketAreaReference{ID: 2577, FullName: "Phường Cẩm Lệ"}, Observations: []tools.AreaIndicatorObservation{other}},
	}}
	rows, notes := projectSources([]mcpagent.Evidence{
		rawTool(t, "list_enterprise_catalogs", catalogs),
		rawTool(t, "query_indicators", query),
	})
	if len(rows) != 80 {
		t.Fatalf("expected 80 rows, got %d", len(rows))
	}
	if !strings.Contains(strings.Join(notes, " "), "giới hạn") {
		t.Fatal("missing truncation note")
	}
	areas := map[int64]bool{}
	for i, row := range rows {
		var view assistant.Evidence
		if err := json.Unmarshal(row.Data, &view); err != nil {
			t.Fatal(err)
		}
		if view.ID != row.ID || row.ID != fmt.Sprintf("E%d", i+1) {
			t.Fatalf("invalid rekey: %+v", row)
		}
		if row.Tool == "query_indicators" && view.Area != nil && view.Observation != nil {
			areas[view.Area.ID] = true
		}
	}
	if !areas[2575] || !areas[2577] {
		t.Fatal("later comparable income pair was lost")
	}
}
