package mcpagent

import (
	"encoding/json"
	"reflect"
	"testing"
)

func compactionFixture(t *testing.T, id, tool, kind string, fields map[string]any) Evidence {
	t.Helper()
	data := map[string]any{"id": id, "kind": kind}
	for k, v := range fields {
		data[k] = v
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return Evidence{ID: id, Tool: tool, Data: raw}
}

func compactionIDs(rows []Evidence) []string {
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	return ids
}

func TestCompactComposerEvidenceSupermarketComparison(t *testing.T) {
	q := "Tôi muốn mở siêu thị ở Đà Nẵng, nên chọn Hải Châu hay Cẩm Lệ? Xét dân số, thu nhập, cạnh tranh và quy hoạch thương mại."
	haichau := map[string]any{"id": 2575, "name": "Hải Châu", "full_name": "Phường Hải Châu", "admin_level": 3, "boundary_code": "vn_admin_2025_34"}
	camle := map[string]any{"id": 2577, "name": "Cẩm Lệ", "full_name": "Phường Cẩm Lệ", "admin_level": 3, "boundary_code": "vn_admin_2025_34"}
	const note = " (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng (chưa rõ kỳ thống kê))"
	const planningNote = " Chỉ dựa trên bản chụp dữ liệu quy hoạch đã nhập; không xác nhận hiện trạng sử dụng đất, hiệu lực pháp lý hoặc khả năng cấp phép/đầu tư."
	snapshot := func(id string, area map[string]any, metric string) Evidence {
		return compactionFixture(t, id, "query_indicators", "catalog", map[string]any{"area": area, "catalog_text": area["full_name"].(string) + ": " + metric + note})
	}
	income := func(id string, area map[string]any, value float64) Evidence {
		return compactionFixture(t, id, "query_indicators", "indicator", map[string]any{"area": area, "observation": map[string]any{
			"indicator_code": "income_per_capita_annual", "indicator_name": "Thu nhập bình quân đầu người", "year": 2026, "unit": "triệu đồng/người/năm", "value": value, "source": map[string]any{"name": "UBND thành phố Đà Nẵng"},
		}})
	}
	planning := func(id, text string) Evidence {
		return compactionFixture(t, id, "get_planning_coverage", "planning", map[string]any{"catalog_text": text + planningNote, "source_url": "https://thongtinquyhoachxaydung.danang.gov.vn"})
	}
	const hc = "Hải Châu (20242), bộ địa giới vn_admin_2025_34; lớp 4. Diện tích địa giới: 6,73 km². Diện tích phủ: 3,18 km²."
	const cl = "Cẩm Lệ (20260), bộ địa giới vn_admin_2025_34; lớp 4. Diện tích địa giới: 13,83 km². Diện tích phủ: 7,57 km²."
	// The relevant demographic rows deliberately follow numerous planning
	// rows in the input. The compact answer must not lose Cẩm Lệ or income
	// merely because Hải Châu's layer contains more land groups.
	sources := []Evidence{
		compactionFixture(t, "E1", "resolve_admin_area", "geography", map[string]any{"area": haichau, "catalog_text": "Ứng viên từ danh mục địa giới"}),
		planning("E2", hc),
		planning("E3", hc+" Nhóm đất Đất ở hỗn hợp (QHOHH). Diện tích: 2,34 km²."),
		planning("E4", hc+" Nhóm đất Mặt nước (QHMN). Diện tích: 0,05 km²."),
		planning("E5", hc+" Nhóm đất Đất thương mại, dịch vụ (TMD). Diện tích: 0,12 km²."),
		planning("E6", cl),
		planning("E7", cl+" Nhóm đất Đất công nghiệp (QHCN). Diện tích: 1,91 km²."),
		planning("E8", cl+" Nhóm đất Đất thương mại, dịch vụ (TMD). Diện tích: 0,20 km²."),
		snapshot("E9", haichau, "Dân số: 131.427 người"),
		snapshot("E10", camle, "Dân số: 78.837 người"),
		snapshot("E11", haichau, "Mật độ dân số: 17.338,65 người/km²"),
		snapshot("E12", camle, "Mật độ dân số: 5.611,17 người/km²"),
		income("E13", haichau, 94.407),
		income("E14", camle, 80.677),
		compactionFixture(t, "E15", "compare_enterprise_areas", "catalog", map[string]any{"catalog_text": "Địa bàn: Phường Hải Châu; hồ sơ khớp bộ lọc: 72. Điểm ứng viên chưa xác minh; không phải tổng doanh nghiệp ngoài thực tế."}),
		compactionFixture(t, "E16", "compare_enterprise_areas", "catalog", map[string]any{"catalog_text": "Địa bàn: Phường Cẩm Lệ; hồ sơ khớp bộ lọc: 42. Điểm ứng viên chưa xác minh; không phải tổng doanh nghiệp ngoài thực tế."}),
		compactionFixture(t, "E17", "search_legal_documents_by_topic", "legal", map[string]any{"legal": map[string]any{"document_number": "X", "date_rank": -1, "content": "Chỉ đọc nội dung nguồn, không xác nhận đủ điều kiện."}}),
		compactionFixture(t, "E18", "resolve_admin_area", "geography", map[string]any{"area": camle, "catalog_text": "Ứng viên từ danh mục địa giới"}),
		compactionFixture(t, "E19", "search_data_catalog", "catalog", map[string]any{"catalog_text": "Định nghĩa chỉ tiêu"}),
	}
	selected := CompactComposerEvidence(q, sources)
	want := []string{"E11","E12","E13","E14","E9","E10","E15","E16","E5","E8","E17","E2","E6","E1","E18"}
	if got := compactionIDs(selected); !reflect.DeepEqual(got,want) {
		t.Fatalf("compact selection: got %v, want %v", got, want)
	}
	byID := map[string]Evidence{}
	for _, e := range sources {
		byID[e.ID] = e
	}
	for _, e := range selected {
		if !reflect.DeepEqual(e, byID[e.ID]) {
			t.Fatalf("selected row was rewritten: %s", e.ID)
		}
	}
	// Input order remains unchanged for fallback/audit.
	if sources[0].ID != "E1" || sources[len(sources)-1].ID != "E19" {
		t.Fatal("original source slice mutated")
	}
}

func TestCompactComposerEvidenceCommercialLandNotCoverage(t *testing.T) {
	var rows []Evidence
	for _, tc := range []struct{id, text string}{
		{"E1", "Khu vực A · lớp 4. Diện tích phủ 3,18 km²."},
		{"E2", "Khu vực A · lớp 4. Nhóm đất Đất ở hỗn hợp (QHOHH). Diện tích 2,34 km²."},
		{"E3", "Khu vực B · lớp 4. Diện tích phủ 7,57 km²."},
		{"E4", "Khu vực B · lớp 4. Nhóm đất Đất công nghiệp (QHCN). Diện tích 1,91 km²."},
	} {
		rows = append(rows, compactionFixture(t, tc.id, "get_planning_coverage", "planning", map[string]any{"catalog_text": tc.text + " Không xác nhận hiện trạng hoặc cấp phép."}))
	}
	got := CompactComposerEvidence("So sánh quy hoạch đất thương mại của khu vực A với B", rows)
	if !reflect.DeepEqual(compactionIDs(got), []string{"E1", "E3"}) {
		t.Fatalf("unrelated land selected: %v", compactionIDs(got))
	}
	// A summary row has no explicit commercial group. No new group, zero,
	// or proxy value is manufactured in the absence of target land evidence.
	if !reflect.DeepEqual(got[0], rows[0]) || !reflect.DeepEqual(got[1],rows[2]) {
		t.Fatal("coverage rows changed")
	}
}

func TestCompactComposerEvidencePreservesDirectAndRaw(t *testing.T) {
	rows := []Evidence{
		compactionFixture(t, "E1", "get_planning_coverage", "planning", map[string]any{"catalog_text": "Khu vực A · Nhóm đất Đất ở hỗn hợp."}),
		compactionFixture(t, "E2", "get_planning_coverage", "planning", map[string]any{"catalog_text": "Khu vực A · Nhóm đất Đất công nghiệp."}),
	}
	for _, q := range []string{
		"Liệt kê tất cả loại đất quy hoạch tại Liên Chiểu",
		"Phường Liên Chiểu có bao nhiêu diện tích phủ và loại đất trong quy hoạch chi tiết (lớp 4)?",
		"Các chính sách hỗ trợ doanh nghiệp tại Đà Nẵng là gì?",
		"Giới thiệu tổng quan về thành phố Đà Nẵng",
	} {
		if got := CompactComposerEvidence(q, rows); !reflect.DeepEqual(got, rows) {
			t.Fatalf("direct/broad question changed: %s", q)
		}
	}
	raw := []Evidence{{ID:"E10", Tool:"query_indicators",Data:json.RawMessage(`{"status":"ok","observations":[{"year":2026}]}`)}}
	if got := CompactComposerEvidence("Nên chọn A hay B xét dân số và thu nhập?",raw);!reflect.DeepEqual(got,raw) {
		t.Fatal("raw tool envelope altered")
	}
}

func TestCompactComposerEvidenceDistinctCriteriaNoMismatchedLand(t *testing.T) {
	rows := []Evidence{
		compactionFixture(t,"E1","get_planning_coverage","planning",map[string]any{"catalog_text":"A · Nhóm đất Đất thương mại, dịch vụ (TMD)."}),
		compactionFixture(t,"E2","get_planning_coverage","planning",map[string]any{"catalog_text":"B · Nhóm đất Đất công nghiệp (QHCN)."}),
	}
	// Explicitly combining commercial and industrial land goals must not
	// collapse them into one metric or drop one of the two categories.
	got := CompactComposerEvidence("So sánh quy hoạch đất thương mại và đất công nghiệp để đầu tư", rows)
	if !reflect.DeepEqual(got,rows) {
		t.Fatalf("distinct requested land goals must be preserved: %v",compactionIDs(got))
	}
}



func TestCompactComposerEvidenceNoMatchingLandOrSummary(t *testing.T) {
	rows:=[]Evidence{compactionFixture(t,"E1","get_planning_coverage","planning",map[string]any{"catalog_text":"Khu vực A · lớp 4. Nhóm đất Đất công nghiệp (QHCN). Diện tích: 1,91 km²."})}
	if got:=CompactComposerEvidence("Quy hoạch đất thương mại khu vực A",rows);len(got)!=0 {
		t.Fatalf("unrelated land returned as fallback: %v",compactionIDs(got))
	}
}
