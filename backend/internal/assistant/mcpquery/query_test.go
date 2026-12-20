package mcpquery

import (
	"context"
	"reflect"
	"testing"

	"app/internal/assistant/tools"
	dbgen "app/internal/platform/database/sqlc"
)

type queryFixture struct{ CatalogReader }

func (queryFixture) ListMarketIndicatorsByCodes(_ context.Context, codes []string) ([]dbgen.ListMarketIndicatorsByCodesRow,error) {
	if !reflect.DeepEqual(codes,[]string{"freight_volume","active_enterprises"}) {
		panic("unexpected codes")
	}
	return []dbgen.ListMarketIndicatorsByCodesRow{{Code:"freight_volume"},{Code:"active_enterprises"}},nil
}

func (queryFixture) GetMarketAreaByID(_ context.Context,id int64)(dbgen.GetMarketAreaByIDRow,error){
	name:=map[int64]string{1:"Bắc Ninh",2:"Hải Phòng"}[id]
	return dbgen.GetMarketAreaByIDRow{ID:id,Name:name,FullName:name,AdminLevel:1,BoundaryCode:"vn_admin_2025_34"},nil
}

func TestCompareKeepsExplicitYearAndPartialObservations(t *testing.T){
	var calls []int64
	s:=Service{
		DB:queryFixture{},
		ResolveArea:func(_ context.Context,in tools.ResolveAdminAreaInput)(tools.ResolveAdminAreaOutput,error){
			id:=map[string]int64{"Bắc Ninh":1,"Hải Phòng":2}[in.Query]
			return tools.ResolveAdminAreaOutput{Candidates:[]tools.AdminAreaCandidate{{ID:id,Name:in.Query,AdminLevel:1}}},nil
		},
		Snapshot:func(_ context.Context,in tools.GetAreaIndicatorsInput)(tools.GetAreaIndicatorsOutput,error){
			if in.Year!=2025 || len(in.IndicatorCodes)!=2 {t.Fatalf("wrong snapshot parameters: %+v", in)}
			calls=append(calls,in.AreaID)
			return tools.GetAreaIndicatorsOutput{
				Year:2025, Observations:[]tools.AreaIndicatorObservation{
					{IndicatorCode:"freight_volume",Year:2025,Value:42,Unit:"tấn",
						Source:tools.IndicatorSourceReference{Name:"PXWeb",Table:"PL.V12.05.px"}},
				},
			},nil
		},
	}
	got,err:=s.Query(context.Background(),IndicatorQuery{Operation:"compare",
		Indicators:[]string{"freight_volume","active_enterprises"},Areas:[]string{"Bắc Ninh","Hải Phòng"},Year:2025})
	if err!=nil {t.Fatal(err)}
	if got.Status!="partial"||got.Year!=2025||len(got.Issues)!=2||len(got.Snapshots)!=2||!reflect.DeepEqual(calls,[]int64{1,2}){
		t.Fatalf("lost compared areas or missing cells: %+v",got)
	}
	for _,gap:=range got.Issues{
		if gap.Code!="missing_observation"||gap.Indicator!="active_enterprises"||gap.Year!=2025 {t.Fatalf("wrong gap: %+v",gap)}
	}
	if got.Snapshots[0].Observations[0].Source.Table!="PL.V12.05.px"{t.Fatal("lost citation source")}
}

func TestLatestCommonYearAcrossEveryCell(t *testing.T){
	rows:=[]Coverage{
		{Years:[]int16{2025,2024,2024}},
		{Years:[]int16{2024,2023}},
		{Years:[]int16{2026,2024}},
	}
	if got:=latestCommonYear(rows);got!=2024{t.Fatalf("year=%d",got)}
	rows=append(rows,Coverage{})
	if got:=latestCommonYear(rows);got!=0{t.Fatalf("should have no common year: %d",got)}
}

func TestPlaceMatchRequiresExactNameAndPreservesAmbiguity(t *testing.T){
	p1,p2:="Bắc Ninh","Hà Nội"
	items:=[]tools.AdminAreaCandidate{
		{ID:1,Name:"An Bình",FullName:"Phường An Bình",ParentName:&p1},
		{ID:2,Name:"An Bình",FullName:"Xã An Bình",ParentName:&p2},
		{ID:3,Name:"An Bình Đông"},
	}
	if got:=exactAreas(items,"An Bình","");len(got)!=2{t.Fatalf("ambiguity lost: %+v",got)}
	if got:=exactAreas(items,"An Binh","Bac Ninh");len(got)!=1||got[0].ID!=1{t.Fatalf("parent not honored: %+v",got)}
}

func TestCatalogCodeBeatsPartialTerms(t *testing.T){
	matches:=matchTerms([]dbgen.ListAssistantIndicatorAliasesRow{
		{Code:"freight_volume",NormalizedAlias:"freight_volume"},
		{Code:"freight_volume_per_capita",NormalizedAlias:"freight_volume_per_capita"},
	},"freight volume")
	if len(matches)!=2||matches[0].Code!="freight_volume"{t.Fatalf("wrong catalog ranking: %+v",matches)}
}

func TestRejectNonStructuredOperationsBeforeReadingDB(t *testing.T){
	s:=Service{}
	result,err:=s.Query(context.Background(),IndicatorQuery{Operation:"select",Indicators:[]string{"population"},Areas:[]string{"Hà Nội"}})
	if err!=nil||result.Status!="invalid_request"{t.Fatalf("result=%+v err=%v",result,err)}
}
