package mcpbridge

import (
	"testing"

	"app/internal/assistant"
	"app/internal/assistant/tools"
)

func TestConditionalRecommendationRequiresComparableSubstantiveSources(t *testing.T) {
	q:="Nên chọn Hải Châu hay Cẩm Lệ để mở siêu thị?"
	text:="Nếu ưu tiên khảo sát tiềm năng nhu cầu dân cư, Hải Châu đáng khảo sát trước; chưa đủ để chốt địa điểm."
	hai:=assistant.Evidence{ID:"E1",Area:&tools.MarketAreaReference{ID:1,Name:"Hải Châu",AdminLevel:3,BoundaryCode:"vn_admin_2025_34"}, Observation:&tools.AreaIndicatorObservation{IndicatorCode:"population",Year:2025,Unit:"người",Value:100}}
	cam:=assistant.Evidence{ID:"E2",Area:&tools.MarketAreaReference{ID:2,Name:"Cẩm Lệ",AdminLevel:3,BoundaryCode:"vn_admin_2025_34"}, Observation:&tools.AreaIndicatorObservation{IndicatorCode:"population",Year:2025,Unit:"người",Value:60}}
	available:=map[string]assistant.Evidence{"E1":hai,"E2":cam}
	provenance:=map[string]string{"E1":"query_indicators","E2":"query_indicators"}
	if !validateConditionalClaim(q,"recommendation",text,[]string{"E1","E2"},available,provenance) {t.Fatal("conditional comparison with both comparable source rows rejected")}
	if validateConditionalClaim(q,"recommendation",text,[]string{"E1"},available,provenance) {t.Fatal("one-sided recommendation accepted")}
	if validateConditionalClaim(q,"recommendation","Hải Châu chắc chắn sinh lời.",[]string{"E1","E2"},available,provenance) {t.Fatal("unconditional recommendation accepted")}
	if validateConditionalClaim(q,"recommendation",text,[]string{"E1","E2"},available,map[string]string{"E1":"resolve_admin_area","E2":"resolve_admin_area"}) {t.Fatal("resolver metadata accepted")}
	cam.Observation.Year=2024;available["E2"]=cam
	if validateConditionalClaim(q,"recommendation",text,[]string{"E1","E2"},available,provenance) {t.Fatal("different observation years accepted as comparison")}
}

func TestConditionalRecommendationWardSnapshotComparison(t *testing.T) {
	q:="Nên chọn Hải Châu hay Cẩm Lệ để mở siêu thị?"
	text:="Nếu ưu tiên khảo sát tiềm năng nhu cầu dân cư, Hải Châu đáng khảo sát trước; chưa đủ để chốt địa điểm."
	hai:=assistant.Evidence{ID:"E1",Kind:"catalog",Area:&tools.MarketAreaReference{ID:1,FullName:"Phường Hải Châu",AdminLevel:3,BoundaryCode:"vn_admin_2025_34"},CatalogText:"Phường Hải Châu: Dân số: 131.427 người (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng)"}
	cam:=assistant.Evidence{ID:"E2",Kind:"catalog",Area:&tools.MarketAreaReference{ID:2,FullName:"Phường Cẩm Lệ",AdminLevel:3,BoundaryCode:"vn_admin_2025_34"},CatalogText:"Phường Cẩm Lệ: Dân số: 78.837 người (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng)"}
	available:=map[string]assistant.Evidence{"E1":hai,"E2":cam}
	provenance:=map[string]string{"E1":"query_indicators","E2":"query_indicators"}
	if !validateConditionalClaim(q,"recommendation",text,[]string{"E1","E2"},available,provenance) {t.Fatal("same-source population snapshots rejected")}
	cam.CatalogText="Phường Cẩm Lệ: Mật độ dân số: 2.500 người/km² (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng)"
	available["E2"]=cam
	if validateConditionalClaim(q,"recommendation",text,[]string{"E1","E2"},available,provenance) {t.Fatal("population and density mismatched as comparable")}
	cam.CatalogText="Phường Cẩm Lệ: Dân số: 78.837 người (Bản chụp 2025, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng)"
	available["E2"]=cam
	if validateConditionalClaim(q,"recommendation",text,[]string{"E1","E2"},available,provenance) {t.Fatal("different snapshot periods accepted")}
	cam.CatalogText="Phường Cẩm Lệ: Dân số: 78.837 người (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng)"
	available["E2"]=cam
	if validateConditionalClaim(q,"recommendation",text,[]string{"E1","E2"},available,map[string]string{"E1":"resolve_admin_area","E2":"query_indicators"}) {t.Fatal("resolver metadata accepted as snapshot")}
}


// Real projector output carries the same unknown-period caveat in both
// the outer observation metadata and the source label.
func TestConditionalRecommendationActualNestedWardSnapshotSources(t *testing.T) {
	q:="Tôi muốn mở siêu thị ở Đà Nẵng, nên chọn Hải Châu hay Cẩm Lệ? Xét dân số, thu nhập, cạnh tranh và quy hoạch thương mại."
	text:="Nếu ưu tiên nhu cầu dân cư, Hải Châu đáng khảo sát trước do dân số và mật độ cao hơn; chưa đủ căn cứ chốt mặt bằng."
	hai:=&tools.MarketAreaReference{ID:2575,Name:"Hải Châu",FullName:"Phường Hải Châu",AdminLevel:3,BoundaryCode:"vn_admin_2025_34"}
	cam:=&tools.MarketAreaReference{ID:2577,Name:"Cẩm Lệ",FullName:"Phường Cẩm Lệ",AdminLevel:3,BoundaryCode:"vn_admin_2025_34"}
	const suffix=" (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng (chưa rõ kỳ thống kê))"
	rows:=map[string]assistant.Evidence{
		"E8":{ID:"E8",Kind:"catalog",Area:hai,CatalogText:"Phường Hải Châu: Dân số: 131.427 người"+suffix},
		"E9":{ID:"E9",Kind:"catalog",Area:cam,CatalogText:"Phường Cẩm Lệ: Dân số: 78.837 người"+suffix},
		"E10":{ID:"E10",Kind:"catalog",Area:hai,CatalogText:"Phường Hải Châu: Mật độ dân số: 17.338,65 người/km²"+suffix},
		"E11":{ID:"E11",Kind:"catalog",Area:cam,CatalogText:"Phường Cẩm Lệ: Mật độ dân số: 5.611,17 người/km²"+suffix},
	}
	ids:=[]string{"E8","E9","E10","E11"}
	provenance:=map[string]string{}
	for _,id:=range ids {
		provenance[id]="query_indicators"
		if keys:=conditionalWardSnapshotKeys(rows[id],provenance[id]);len(keys)!=1 {t.Fatalf("snapshot key missing for %s: %v",id,keys)}
	}
	if reason:=conditionalClaimRejectionReason(q,"recommendation",text,ids,rows,provenance);reason!="" {t.Fatalf("real recommendation rejected: %s",reason)}
	if !validateClaim(text,ids,rows) {t.Fatal("numeric/citation validator unexpectedly rejected real recommendation")}
	if reason:=conditionalClaimRejectionReason(q,"recommendation",text,[]string{"E8","E10"},rows,provenance);reason!="comparable_area_pair_required" {t.Fatalf("one-sided result: %q",reason)}
	bad:=rows["E9"]
	bad.CatalogText="Phường Cẩm Lệ: Dân số: 78.837 người (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng (nguồn khác))"
	if keys:=conditionalWardSnapshotKeys(bad,"query_indicators");len(keys)!=0 {t.Fatalf("unrecognized nested qualifier accepted: %v",keys)}
	bad.CatalogText="Phường Cẩm Lệ: Dân số: 78.837 người (Bản chụp 2025, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng (chưa rõ kỳ thống kê))"
	rows["E9"]=bad
	if validateConditionalClaim(q,"recommendation",text,[]string{"E8","E9"},rows,provenance) {t.Fatal("different snapshot periods accepted")}
	if keys:=conditionalWardSnapshotKeys(rows["E8"],"resolve_admin_area");len(keys)!=0 {t.Fatal("resolver metadata trusted")}
}
