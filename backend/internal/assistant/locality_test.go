package assistant

import (
	"context"
	"strings"
	"testing"

	dbgen "app/internal/platform/database/sqlc"
)

type stubLocality struct {
	boundary   dbgen.GetAssistantLocalityBoundaryRow
	neighbors  []dbgen.ListAssistantLocalityNeighborsRow
	lookupArgs dbgen.GetAssistantLocalityBoundaryParams
}

func (s *stubLocality) GetAssistantLocalityBoundary(_ context.Context, p dbgen.GetAssistantLocalityBoundaryParams) (dbgen.GetAssistantLocalityBoundaryRow, error) {
	s.lookupArgs = p
	return s.boundary, nil
}

func (s *stubLocality) ListAssistantLocalityNeighbors(_ context.Context, _ dbgen.ListAssistantLocalityNeighborsParams) ([]dbgen.ListAssistantLocalityNeighborsRow, error) {
	return s.neighbors, nil
}

func TestWardAreaFallbackDoesNotBorrowProvinceOrAssignYear(t *testing.T) {
	reader := &stubLocality{boundary: dbgen.GetAssistantLocalityBoundaryRow{
		BoundaryCode: "vn_admin_2025_34", BoundaryName: "Địa giới 34 tỉnh", AreaKm2: 23.452, AreaMethod: "postgis_geography",
	}}
	toolset := Toolset{Locality: reader}
	ward := AreaContext{ID: 3, FullName: "Phường Quế Võ", AdminLevel: 3, ParentID: 1, ParentName: "Bắc Ninh", BoundaryCode: "vn_admin_2025_34"}
	out, err := toolset.wardAreaFallback(context.Background(), Route{}, ward)
	if err != nil || out.Status != "answered" || len(out.Claims) != 1 || len(out.Evidence) != 1 {
		t.Fatalf("fallback should cite the ward boundary: %+v, %v", out, err)
	}
	if reader.lookupArgs.AreaID != ward.ID || reader.lookupArgs.BoundaryCode != ward.BoundaryCode {
		t.Fatalf("lookup escaped ward scope: %+v", reader.lookupArgs)
	}
	if !strings.Contains(out.Claims[0].Text, "ước tính") || !strings.Contains(out.Claims[0].Text, "23,45 km²") ||
		!strings.Contains(out.Evidence[0].CatalogText, "Địa giới 34 tỉnh") {
		t.Fatalf("fallback should distinguish area estimate from statistics: %+v", out)
	}
	reader.lookupArgs = dbgen.GetAssistantLocalityBoundaryParams{}
	out, err = toolset.wardAreaFallback(context.Background(), Route{Request: Request{Year: 2024}}, ward)
	if err != nil || out.Status != "insufficient_evidence" || reader.lookupArgs.AreaID != 0 {
		t.Fatalf("fallback must not assign an observation year: %+v, %v", out, err)
	}
}

func TestLocalityNeighborsPreserveParentAndBoundaryCitation(t *testing.T) {
	data := dbgen.GetAssistantLocalityBoundaryRow{BoundarySetID: 2, BoundaryCode: "vn_admin_2025_34", BoundaryName: "Địa giới 34 tỉnh"}
	reader := &stubLocality{neighbors: []dbgen.ListAssistantLocalityNeighborsRow{{
		ID: 12, Name: "Tên trùng", FullName: "Xã Tên trùng", Code: "00012", AdminLevel: 3, ParentName: "Hải Phòng",
	}}}
	toolset := Toolset{Locality: reader}
	out, err := toolset.localityNeighbors(context.Background(), AreaContext{ID: 3, Name: "Quế Võ"}, data)
	if err != nil || out.Status != "answered" || len(out.Claims) != 1 || len(out.Evidence) != 1 {
		t.Fatalf("expected a neighboring locality citation: %+v, %v", out, err)
	}
	if !strings.Contains(out.Claims[0].Text, "Hải Phòng") || out.Evidence[0].Area.BoundarySetID != data.BoundarySetID {
		t.Fatalf("neighbor should carry parent and boundary: %+v", out)
	}
	if err := validateCitations(out.Claims, out.Evidence); err != nil {
		t.Fatalf("invalid adjacency citations: %v", err)
	}
}