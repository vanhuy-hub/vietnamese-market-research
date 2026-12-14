package assistant

import (
	"context"
	"strings"
	"testing"

	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"
)

func TestExpandedOperations(t *testing.T){
	tests:=[]struct{q string; want Intent}{
		{"Có bao nhiêu sân bay ở Hà Nội?",IntentOSMFact},
		{"Các sân bay tại Hà Nội",IntentOSMFeatureList},
		{"Các bệnh viện tại phường Võ Cường, tỉnh Bắc Ninh",IntentOSMFeatureList},
		{"Mã xã Phù Lãng",IntentGeographyLookup},
		{"Các phường thuộc tỉnh Bắc Ninh",IntentAdminAreaChildren},
		{"Top 5 tỉnh có dân số cao nhất năm 2024",IntentIndicatorRanking},
		{"Xã/phường có diện tích lớn nhất tỉnh Bắc Ninh",IntentIndicatorRanking},
		{"Lọc tỉnh có dân số trên 1 triệu người năm 2024",IntentAreaScreening},
		{"Điểm mạnh của tỉnh Bắc Ninh",IntentAreaHighlights},
		{"Dân số có dữ liệu năm nào?",IntentIndicatorAvailableYears},
		{"Bao nhiêu xã/phường ở Bắc Ninh có dữ liệu dân số?",IntentIndicatorCoverage},
		{"Điều kiện đất đai tỉnh Bắc Ninh",IntentAreaProfile},
		{"Điều kiện chuyển mục đích sử dụng đất tại Bắc Ninh",IntentLegalLookup},
	}
	for _,test:=range tests{
		r,msg:=routeQuestion(Request{Question:test.q})
		if msg!=""||r.Intent!=test.want{t.Errorf("%q: got %s (%s), want %s",test.q,r.Intent,msg,test.want)}
	}
	if wardLanguage("cơ sở vật chất địa phương")||wardLanguage("mạng lưới phương tiện xã hội"){t.Fatal("ordinary words must not trigger ward lookup")}
}

type fixtureWards struct{}
func(fixtureWards) MatchAssistantWards(_ context.Context,p dbgen.MatchAssistantWardsParams)([]dbgen.MatchAssistantWardsRow,error){
	if !strings.Contains(p.Question,"Võ Cường"){return nil,nil}
	all:=[]dbgen.MatchAssistantWardsRow{
		{ID:10,Name:"Võ Cường",FullName:"Phường Võ Cường",AdminType:"ward",AdminLevel:3,ParentID:1,ParentName:"Bắc Ninh",BoundaryCode:"test"},
		{ID:20,Name:"Võ Cường",FullName:"Phường Võ Cường",AdminType:"ward",AdminLevel:3,ParentID:2,ParentName:"Hà Nội",BoundaryCode:"test"},
	}
	if p.ParentAreaID==1{return all[:1],nil}
	return all,nil
}

func TestWardAmbiguityAndNoFallback(t *testing.T){
	tools:=Toolset{Wards:fixtureWards{},ListProvinces:func(context.Context,string)([]domains.ProvinceSummary,error){
		return []domains.ProvinceSummary{
			{ID:1,Name:"Bắc Ninh",FullName:"Tỉnh Bắc Ninh",AdminLevel:1},
			{ID:2,Name:"Hà Nội",FullName:"Thành phố Hà Nội",AdminLevel:1},
		},nil
	}}
	r,_:=routeQuestion(Request{Question:"Các bệnh viện phường Võ Cường"})
	out,err:=tools.marketAnswer(t.Context(),r)
	if err!=nil||out.Pending==nil||len(out.Areas)!=2||out.Areas[0].ParentName==nil{t.Fatalf("missing parent choices: %+v %v",out,err)}
	r,_=routeQuestion(Request{Question:"Các bệnh viện phường Võ Cường, tỉnh Bắc Ninh"})
	got,err:=tools.findMarketAreas(t.Context(),r)
	if err!=nil||len(got)!=1||got[0].ID!=10||got[0].AdminLevel!=3{t.Fatalf("ward resolution: %+v %v",got,err)}
	r,_=routeQuestion(Request{Question:"Dân số xã Không tồn tại, tỉnh Bắc Ninh"})
	got,err=tools.findMarketAreas(t.Context(),r)
	if err!=nil||len(got)!=0{t.Fatalf("must not use province: %+v %v",got,err)}
}

func TestOSMAndRankingFollowups(t *testing.T){
	s:=Service{tools:Toolset{ListProvinces:func(context.Context,string)([]domains.ProvinceSummary,error){
		return []domains.ProvinceSummary{{ID:1,Name:"Hà Nội",FullName:"Thành phố Hà Nội",AdminLevel:1},
		{ID:2,Name:"Bắc Ninh",FullName:"Tỉnh Bắc Ninh",AdminLevel:1}},nil
	}}}
	previous:=ConversationState{LastIntent:IntentOSMFeatureList,Market:&MarketContext{
		Areas:[]AreaContext{{ID:1,Name:"Hà Nội",AdminLevel:1}},OSMFeatureTypes:[]string{"airport"},FeatureIDs:[]int64{40,50},
	}}
	for _,tt:=range []struct{q,area string;intent Intent;id int64}{
		{"Có những sân bay nào?","Hà Nội",IntentOSMFeatureList,0},
		{"Bắc Ninh","Bắc Ninh",IntentOSMFeatureList,0},
		{"Chi tiết số 2","Hà Nội",IntentOSMFeatureDetail,50},
	}{
		next,err:=s.marketFollowUp(t.Context(),Request{Question:tt.q},previous)
		if err!=nil||next.AreaName!=tt.area||next.MarketHint!=tt.intent||next.FeatureID!=tt.id{t.Fatalf("%s: %+v %v",tt.q,next,err)}
	}
	rank:=ConversationState{LastIntent:IntentIndicatorRanking,Market:&MarketContext{
		IndicatorCode:"population",Year:2024,RankLevel:1,RankLimit:5,RankOrder:"desc",BoundaryCode:"test",
	}}
	next,err:=s.marketFollowUp(t.Context(),Request{Question:"Còn thấp nhất?"},rank)
	if err!=nil||next.RankOrder!="asc"||next.Year!=2024||next.IndicatorCode!="population"||next.RankLimit!=5{
		t.Fatalf("ranking follow-up %+v %v",next,err)
	}
}
