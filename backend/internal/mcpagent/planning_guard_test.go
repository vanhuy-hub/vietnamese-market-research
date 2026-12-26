package mcpagent

import (
	"encoding/json"
	"testing"
)

func TestPlanningCoordinateProvenance(t *testing.T) {
	for _, tc := range []struct{ question,args string; want bool }{
		{"Quy hoạch ở 16.05, 108.2?",`{"latitude":16.05,"longitude":108.2,"origin":"user_coordinates"}`,true},
		{"Quy hoạch 36 Ông Ích Đường?",`{"latitude":16.05,"longitude":108.2,"origin":"user_coordinates"}`,false},
		{"Tọa độ 16.05, 108.2",`{"latitude":16.05,"longitude":108.25,"origin":"user_coordinates"}`,false},
		{"Quy hoạch ở đây?",`{"point_token":"signed-token"}`,true},
		{"Quy hoạch ở đây?",`{"point_token":"signed-token","longitude":108.2,"latitude":16.05}`,false},
	} {
		if got:=planningCallAllowed(tc.question,&functionCall{Name:"get_planning_at_point",Args:json.RawMessage(tc.args)});got!=tc.want {
			t.Errorf("question %q: got %v want %v",tc.question,got,tc.want)
		}
	}
}
