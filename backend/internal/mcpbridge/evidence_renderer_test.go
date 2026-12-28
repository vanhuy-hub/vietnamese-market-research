package mcpbridge

import (
    "app/internal/assistant"
    "app/internal/assistant/tools"
    "strings"
    "testing"
)
func fallbackFixtureArea(id int64,name string)*tools.MarketAreaReference{return &tools.MarketAreaReference{ID:id,Name:name,FullName:"Phường "+name,AdminLevel:3,AdminType:"ward",ParentName:"Đà Nẵng",BoundaryCode:"vn_admin_2025_34"}}
func TestEvidenceFallbackAnnualDirectAndRejectMetadata(t *testing.T){
    a:=fallbackFixtureArea(1,"Cẩm Lệ")
    rows:=[]assistant.Evidence{
        {ID:"E1",Kind:"geography",Area:a,CatalogText:`Ứng viên từ danh mục địa giới: {"id":1,"name":"Cẩm Lệ"}`},
        {ID:"E2",Kind:"indicator",Area:a,Observation:&tools.AreaIndicatorObservation{IndicatorCode:"income_per_capita_annual",IndicatorName:"Thu nhập bình quân đầu người",Year:2026,Value:80.677,Unit:"triệu đồng/người/năm",Source:tools.IndicatorSourceReference{Name:"QĐ6019"}}},
        {ID:"E3",Kind:"catalog",CatalogText:"Định nghĩa và nguồn chỉ tiêu, không phải số đo địa bàn: {\"value\":999}"},
        {ID:"E4",Kind:"indicator",Area:fallbackFixtureArea(9,"Thanh Khê"),Observation:&tools.AreaIndicatorObservation{IndicatorCode:"income_per_capita_annual",IndicatorName:"Thu nhập bình quân đầu người",Year:2026,Value:84.84,Unit:"triệu đồng/người/năm",Source:tools.IndicatorSourceReference{Name:"QĐ6019"}}},
    };p:=map[string]string{"E1":"resolve_admin_area","E2":"query_indicators","E3":"search_data_catalog","E4":"query_indicators"}
    q:="Thu nhập bình quân đầu người phường Cẩm Lệ năm 2026 là bao nhiêu?"
    got:=renderEvidenceFallback(q,"market",rows,p);if len(got)!=1||got[0].EvidenceIDs[0]!="E2"||!strings.Contains(got[0].Text,"80,68")||!strings.Contains(got[0].Text,"năm 2026"){t.Fatalf("wrong grounded rows: %+v",got)}
    if !isCompleteDirectEvidenceFallback(q,"market",rows,got,p){t.Fatal("direct sourced annual value not recognized")}
    if g:=renderEvidenceFallback("Bạn có thể làm gì?","general",rows,p);len(g)!=0{t.Fatalf("unrelated data leaked: %+v",g)}
    if g:=renderEvidenceFallback(q,"market",rows,map[string]string{"E2":"search_data_catalog"});len(g)!=0{t.Fatal("catalog provenance treated as observation")}
}
func TestEvidenceFallbackAccessibilityPreservesFourCellsAndRadius(t *testing.T){
    var rows []assistant.Evidence;p:=map[string]string{};for i,x:=range []struct{area,typ,dist string}{{"Cẩm Lệ","airport","1.506,74"},{"Cẩm Lệ","port","6.091,01"},{"Hoà Khánh","airport","6.224,48"},{"Hoà Khánh","port","9.934,31"},{"Thanh Khê","airport","100"}}{
        id:=[]string{"E4","E5","E6","E7","E8"}[i];a:=fallbackFixtureArea(int64(i+1),x.area);text:=a.FullName+" · "+x.typ+": 1 đối tượng OSM trong bán kính 25.000 m; gần nhất ghi nhận đối tượng cách điểm đại diện "+x.dist+" m đường chim bay tới hình học. Snapshot của đối tượng gần nhất: vietnam-261201. Không phải khoảng cách đường bộ, thời gian di chuyển hoặc xác nhận lối vào."
        rows=append(rows,assistant.Evidence{ID:id,Kind:"osm",Area:a,CatalogText:text,OSM:&assistant.OSMEvidence{IsFeature:true,FeatureID:int64(i+1),FeatureType:x.typ,Snapshot:"vietnam-261201"}});p[id]="analyze_area_accessibility"
    }
    q:="So sánh khoảng cách từ phường Cẩm Lệ và phường Hòa Khánh đến sân bay và cảng gần nhất theo OSM."
    got:=renderEvidenceFallback(q,"osm",rows,p);if len(got)!=4{t.Fatalf("expected 4 relevant cells: %+v",got)};for _,c:=range got{if !strings.Contains(c.Text,"25.000 m")||!strings.Contains(c.Text,"Không phải khoảng cách đường bộ"){t.Fatal("lost actual radius/method")}}
    if isCompleteDirectEvidenceFallback(q,"osm",rows,got,p){t.Fatal("comparison was treated as complete")}
}
func TestEvidenceFallbackLegalExcerptNoApplicability(t *testing.T){
    rows:=[]assistant.Evidence{{ID:"E1",Kind:"legal",Legal:&tools.LegalEvidenceOutput{DocumentNumber:"72/2020/QH14",DocumentTitle:"Luật Bảo vệ môi trường",Article:"53",Content:"Cơ sở sản xuất phải xử lý nước thải.",PageFrom:15,PageTo:15,DateRank:-1,AreaRank:-1}},{ID:"E2",Kind:"legal",Legal:&tools.LegalEvidenceOutput{DocumentNumber:"31/2024/QH15",DocumentTitle:"Luật Đất đai",Article:"53",Content:"Nguồn khác.",PageFrom:9}}};p:=map[string]string{"E1":"search_legal_evidence","E2":"search_legal_evidence"}
    got:=renderEvidenceFallback("Đọc Điều 53 Luật Bảo vệ môi trường 72/2020/QH14.","legal",rows,p);if len(got)!=1||got[0].EvidenceIDs[0]!="E1"||!strings.Contains(got[0].Text,"trang PDF 15")||!strings.Contains(got[0].Text,"chưa xác nhận hiệu lực"){t.Fatalf("wrong legal projection: %+v",got)}
    if isCompleteDirectEvidenceFallback("Đọc Điều 53 Luật Bảo vệ môi trường 72/2020/QH14.","legal",rows,got,p){t.Fatal("partial legal excerpt treated as complete")}
}
func TestEvidenceFallbackMixedWardScreenAndNoUnrelatedScope(t *testing.T){
    a:=fallbackFixtureArea(1,"Cẩm Lệ");b:=fallbackFixtureArea(2,"Hải Châu")
    rows:=[]assistant.Evidence{{ID:"E1",Kind:"catalog",Area:a,CatalogText:"Phường Cẩm Lệ thỏa tất cả điều kiện: Dân số: 78.837 người (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng); Thu nhập bình quân đầu người: 80,68 triệu đồng/người/năm (Năm 2026; nguồn QĐ6019)."},{ID:"E2",Kind:"catalog",Area:b,CatalogText:"Phường Hải Châu thỏa tất cả điều kiện: Dân số: 131.427 người (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng); Thu nhập bình quân đầu người: 94,41 triệu đồng/người/năm (Năm 2026; nguồn QĐ6019)."}}
    p:=map[string]string{"E1":"screen_areas","E2":"screen_areas"};q:="Tìm các phường có dân số trên 50.000 và thu nhập trên 70 triệu đồng/người/năm."
    got:=renderEvidenceFallback(q,"market",rows,p);if len(got)!=2{t.Fatalf("lost AND rows: %+v",got)}
    for _,c:=range got{if !strings.Contains(c.Text,"chưa rõ kỳ thống kê")||!strings.Contains(c.Text,"Năm 2026"){t.Fatal("lost distinct periods")}}
    if len(renderEvidenceFallback("Địa bàn nào tiếp giáp với Cẩm Lệ?","geography",rows,p))!=0{t.Fatal("wrong topic")}
}

// User's acceptance example: a failed Composer must not overwhelm the
// requested population and income comparison with unrelated land categories.
func TestDecisionFallbackKeepsRelevantCriteria(t *testing.T) {
	hai:=fallbackFixtureArea(2575,"Hải Châu")
	cam:=fallbackFixtureArea(2577,"Cẩm Lệ")
	income:=func(id string,a *tools.MarketAreaReference,v float64) assistant.Evidence {
		return assistant.Evidence{ID:id,Kind:"indicator",Area:a,Observation:&tools.AreaIndicatorObservation{
			IndicatorCode:"income_per_capita_annual",IndicatorName:"Thu nhập bình quân đầu người",Year:2026,Value:v,Unit:"triệu đồng/người/năm",Source:tools.IndicatorSourceReference{Name:"QĐ6019"},
		}}
	}
	plan:=func(id,name,code,detail string) assistant.Evidence {
		return assistant.Evidence{ID:id,Kind:"planning",SourceURL:"https://thongtinquyhoachxaydung.danang.gov.vn/arcgis/rest/services/SoXayDung/QuyHoachDoThi/MapServer/4",CatalogText:name+" ("+code+"), bộ địa giới vn_admin_2025_34; lớp 4 · Diện tích địa giới: 6,73 km². Diện tích phủ: 3,18 km². "+detail+" "+planningAreaCaveat}
	}
	rows:=[]assistant.Evidence{
		{ID:"E1",Kind:"catalog",Area:hai,CatalogText:"Phường Hải Châu: Dân số: 131.427 người (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng)"},
		{ID:"E2",Kind:"catalog",Area:cam,CatalogText:"Phường Cẩm Lệ: Dân số: 78.837 người (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng)"},
		plan("E3","Hải Châu","20242","Nhóm đất Đất cây xanh đô thị (QHCXDT). Diện tích: 0,11 km²."),
		plan("E4","Cẩm Lệ","20260","Nhóm đất Đất công nghiệp (QHCN). Diện tích: 1,91 km²."),
		plan("E5","Hải Châu","20242",""),
		income("E6",hai,94.407),income("E7",cam,80.677),
	}
	provenance:=map[string]string{"E1":"query_indicators","E2":"query_indicators","E3":"get_planning_coverage","E4":"get_planning_coverage","E5":"get_planning_coverage","E6":"query_indicators","E7":"query_indicators"}
	q:="Tôi muốn mở siêu thị ở Đà Nẵng, nên chọn Hải Châu hay Cẩm Lệ? Xét dân số, thu nhập, cạnh tranh và quy hoạch thương mại."
	got:=renderEvidenceFallback(q,"advisory",rows,provenance)
	seen:=map[string]bool{}
	for _,c:=range got {for _,id:=range c.EvidenceIDs{seen[id]=true}}
	for _,id:=range []string{"E1","E2","E6","E7"} {if !seen[id]{t.Fatalf("lost comparable criterion %s: %+v",id,got)}}
	if seen["E3"]||seen["E4"]{t.Fatalf("irrelevant planning groups rendered: %+v",got)}
}
