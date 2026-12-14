package assistant

import (
	"reflect"
	"testing"

	"app/internal/domains"
)

func TestOSMSpatialQARouting(t *testing.T) {
	cases:=[]struct{question string;intent Intent}{
		{"Bệnh viện gần nhất với trung tâm phường Quế Võ, Bắc Ninh là bệnh viện nào?",IntentOSMNearby},
		{"Trong bán kính 5 km từ trung tâm phường Quế Võ, Bắc Ninh có những trường học nào?",IntentOSMNearby},
		{"Hà Nội có bao nhiêu bệnh viện, và những bệnh viện nào gần sân bay Nội Bài trong 5 km?",IntentOSMNearby},
		{"Từ phường Quế Võ, Bắc Ninh đến sân bay Nội Bài bao nhiêu km?",IntentOSMDistance},
		{"Diện tích các hồ lớn nhất ở Hà Nội, liệt kê 5 hồ.",IntentOSMRanking},
		{"Núi nào cao nhất ở Hà Nội và cao bao nhiêu mét?",IntentOSMRanking},
		{"Xếp hạng diện tích tỉnh Bắc Ninh năm 2025",""},
	}
	for _,c:=range cases {
		if got:=osmAdvancedIntent(c.question);got!=c.intent{t.Errorf("%q: got %q, want %q",c.question,got,c.intent)}
	}
	q:=foldQuestion(cases[2].question)
	if types:=osmNearbyTargetTypes(q);!reflect.DeepEqual(types,[]string{string(domains.OSMHospital)}){
		t.Fatalf("nearby targets should exclude the airport anchor: %v",types)
	}
}

func TestNamedOSMPlainTextQualifiers(t *testing.T) {
	for _,c:=range []struct{question,name string;kind domains.OSMFeatureType}{
		{"Ga Hà Nội ở đâu? Cho tôi tọa độ.","ga ha noi",domains.OSMRailwayStation},
		{"Khu công nghiệp Quế Võ III rộng bao nhiêu, địa chỉ ở đâu?","khu cong nghiep que vo iii",domains.OSMIndustrialArea},
	}{
		got:=parseNamedOSM(c.question)
		if !namedOSMDetailQuestion(c.question)||got.full!=c.name||got.kind!=c.kind{
			t.Errorf("wrong detail lookup for %q: %+v",c.question,got)
		}
	}
	if km,ok:=osmNearbyRadius("trong 2,5 km");!ok||km!=2.5{t.Errorf("wrong decimal radius %v %v",km,ok)}
	if km,ok:=osmNearbyRadius("cách 500 m");!ok||km!=0.5{t.Errorf("wrong metre radius %v %v",km,ok)}
}

func TestOSMSubtypeNormalization(t *testing.T) {
	for _,c:=range []struct{stored,subtype,want string}{
		{"education","university",string(domains.OSMUniversity)},
		{"railway","station",string(domains.OSMRailwayStation)},
		{"education","school",string(domains.OSMEducation)},
		{"railway","halt",string(domains.OSMRailway)},
	}{
		if got:=domains.CanonicalOSMType(c.stored,c.subtype);got!=c.want{t.Errorf("%s/%s: got %s, want %s",c.stored,c.subtype,got,c.want)}
	}
}