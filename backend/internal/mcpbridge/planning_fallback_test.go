package mcpbridge

import ("testing"; "app/internal/mcpagent")

func TestSimpleLandUseFallback(t *testing.T) {
	raw := rawTool(t,"get_planning_coverage",map[string]any{
		"status":"ok","area_id":2572,"area_name":"Liên Chiểu","boundary_code":"vn_admin_2025_34","layer_id":4,
		"run_id":1,"captured_at":"2026-12-23","source_url":"https://thongtinquyhoachxaydung.danang.gov.vn/arcgis/rest/services/SoXayDung/QuyHoachDoThi/MapServer/4",
		"items":[]map[string]any{{"area_id":2572,"area_name":"Liên Chiểu","area_code":"20197","layer_id":4,
			"status":"ok","area_km2":40.83,"coverage_area_km2":22.77,"coverage_pct":55.75,
			"land_types":[]map[string]any{{"code":"CN","label":"Đất công nghiệp","area_km2":3.67,"share_of_area_pct":9.0}}}},
	})
	if got:=trustedLandUseFallback("Quy hoạch chi tiết đất tại phường Liên Chiểu TP Đà Nẵng",[]mcpagent.Evidence{raw});got==nil || len(got.Claims)!=2 || len(got.Evidence)!=2 {
		t.Fatalf("want two sourced claims, got %+v",got)
	}
	for _, q := range []string{"Quy hoạch chung đất tại phường Liên Chiểu", "So sánh quy hoạch chi tiết đất tại phường Liên Chiểu và Cẩm Lệ","Quy hoạch chi tiết đất tại phường Liên Chiểu có được xây dựng không?"} {
		if got:=trustedLandUseFallback(q,[]mcpagent.Evidence{raw});got!=nil {t.Fatalf("must not override %q",q)}
	}
}
