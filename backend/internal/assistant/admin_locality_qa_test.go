package assistant

import "testing"

func TestLocalityQARouteOverrides(t *testing.T) {
	tests := []struct {
		question string
		want Intent
	}{
		{"Ở Hà Nội có bao nhiêu xã, phường?", IntentAdminAreaChildren},
		{"Có bao nhiêu xã ở Hà Nội?", IntentAdminAreaChildren},
		{"Mã bưu chính phường Quế Võ, Bắc Ninh là gì?", IntentGeographyLookup},
		{"Tọa độ trung tâm phường Quế Võ, Bắc Ninh?", IntentGeographyLookup},
		{"Bắc Ninh trước và sau sáp nhập gồm những đơn vị nào?", IntentGeographyLookup},
		{"So với các phường giáp ranh, diện tích phường Quế Võ, Bắc Ninh đứng thứ mấy?", IntentLocalityNeighbors},
		{"Phường Quế Võ có bao nhiêu khu công nghiệp?", IntentOSMFact},
		{"Ga Hà Nội ở đâu? Cho tôi tọa độ.", IntentOSMFeatureDetail},
		{"Diện tích các hồ lớn nhất ở Hà Nội, liệt kê 5 hồ.", IntentOSMRanking},
		{"Trong bán kính 5 km từ trung tâm phường Quế Võ, Bắc Ninh có những trường học nào?", IntentOSMNearby},
	}
	for _, tt := range tests {
		t.Run(tt.question, func(t *testing.T) {
			route, prompt := routeQuestion(Request{Question: tt.question, BoundaryCode: "vn_admin_2025_34"})
			if prompt != "" || route.Intent != tt.want {
				t.Fatalf("intent = %q, prompt = %q, want %q", route.Intent, prompt, tt.want)
			}
		})
	}
}

func TestLocalityQARetainsRadiusAnchorAndCategory(t *testing.T) {
	previous := &MarketContext{BoundaryCode: "vn_admin_2025_34", OSMAnchorFeatureID: 321,
		OSMAnchorLabel: "Điểm thử", OSMFeatureTypes: []string{"hospital"}}
	req, ok := carryOSMRadius(Request{Question: "Còn 2 km?"}, previous)
	if !ok || req.OSMRadiusKM != 2 || req.OSMAnchorFeatureID != 321 || req.OSMAnchorLabel != "Điểm thử" ||
		req.MarketHint != IntentOSMNearby || req.BoundaryCode != previous.BoundaryCode || len(req.OSMFeatureTypes) != 1 ||
		req.OSMFeatureTypes[0] != "hospital" {
		t.Fatalf("invalid follow-up: %#v, ok=%v", req, ok)
	}
	if _, ok := carryOSMRadius(Request{Question: "Còn 2 km?", BoundaryCode: "vn_admin_pre_2025_63"}, previous); ok {
		t.Fatal("must not carry spatial context across boundary sets")
	}
	if _, ok := carryOSMRadius(Request{Question: "Còn 2 km từ sân bay khác?"}, previous); ok {
		t.Fatal("must resolve explicit location rather than carry the old anchor")
	}
}

func TestRequestedAdminChildTypes(t *testing.T) {
	commune, ward, township, special := requestedChildTypes(foldQuestion("Hà Nội có bao nhiêu xã, phường?"))
	if !commune || !ward || township || special {
		t.Fatal("xã, phường must not implicitly include all level-3 types")
	}
	commune, ward, township, special = requestedChildTypes(foldQuestion("Bao nhiêu đơn vị cấp xã?"))
	if !commune || !ward || !township || !special {
		t.Fatal("đơn vị cấp xã includes all level-3 types")
	}
}
