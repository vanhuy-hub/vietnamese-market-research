package services

import (
	"app/internal/domains"
	"strings"
	"testing"
)

func TestMapSearchProviderScope(t *testing.T) {
	scope := domains.MapSearchScope{AreaID:2, AdminLevel:3, ProvinceName:"Đà Nẵng", WardName:"Hải Châu"}
	bounds := []vietmapBoundary{{Type:0, FullName:"Thành phố Đà Nẵng"},{Type:2, FullName:"Phường Hải Châu"}}
	if !providerScopeMatches(scope,bounds) { t.Fatal("expected exact normalized boundaries") }
	bounds[1].FullName="Phường Hải Châu 1"
	if providerScopeMatches(scope,bounds) { t.Fatal("substring must not match") }
	bounds[1].FullName="Phường Hải Châu"
	bounds[0].FullName="Thành phố Hà Nội"
	if providerScopeMatches(scope,bounds) { t.Fatal("wrong province must not match") }
	if providerScopeMatches(scope,nil) { t.Fatal("missing boundaries must not match") }
}

func TestMapSearchTokenScope(t *testing.T) {
	s := &MapSearchService{signingKey: []byte(strings.Repeat("a",32))}
	scope := domains.MapSearchScope{AreaID:9, BoundaryCode:"vn_admin_2025_34"}
	token, err := s.signRef("auto:mock",scope)
	if err != nil { t.Fatal(err) }
	ref, err := s.verifyRef(token,scope.BoundaryCode,scope.AreaID)
	if err != nil || ref != "auto:mock" { t.Fatal("valid token was rejected") }
	if _, err := s.verifyRef(token,scope.BoundaryCode,10); err == nil { t.Fatal("wrong scope accepted") }
	if _, err := s.verifyRef(token,"vn_admin_pre_2025_63",scope.AreaID); err == nil { t.Fatal("wrong boundary accepted") }
	if _, err := s.verifyRef("invalid."+token,scope.BoundaryCode,scope.AreaID); err == nil { t.Fatal("tampered token accepted") }
}
