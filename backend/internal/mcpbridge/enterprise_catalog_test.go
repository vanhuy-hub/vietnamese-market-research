package mcpbridge

import "testing"

func TestEnterpriseCatalogSelection(t *testing.T) {
	for _,tc:=range []struct{question,want string}{
		{"Liệt kê các doanh nghiệp cơ khí tại Đà Nẵng","enterprise"},
		{"Tìm công ty gần KCN Hòa Khánh trong bán kính 2 km","enterprise"},
		{"Mã số thuế của công ty đó là gì","enterprise"},
		{"Trách nhiệm doanh nghiệp theo luật là gì","legal"},
		{"Số doanh nghiệp đang hoạt động năm 2025 tại Đà Nẵng","market"},
	} {
		if got:=chooseDomain(tc.question,"");got!=tc.want {t.Errorf("%q: %s, want %s",tc.question,got,tc.want)}
	}
	set:=toolsForDomain("enterprise")
	for _,name:=range []string{"resolve_admin_area","search_enterprises","get_enterprise_detail","get_enterprise_statistics","find_enterprises_nearby"} {
		if !set[name] { t.Errorf("missing %s",name) }
	}
}
