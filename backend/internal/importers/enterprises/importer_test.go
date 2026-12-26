package enterprises

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func ptr(n float64) *float64 { return &n }

func TestChooseCandidate(t *testing.T) {
	a := candidate{Latitude: ptr(16), Longitude: ptr(108), Rank: 2, Accuracy: "street_approximate"}
	b := candidate{Latitude: ptr(16.1), Longitude: ptr(108), Rank: 2, Accuracy: "street_approximate"}
	t.Run("single approximate", func(t *testing.T) {
		got, err := chooseCandidate(record{
			Candidates: []candidate{a}, SuggestedLat: ptr(16), SuggestedLon: ptr(108), Accuracy: a.Accuracy,
		})
		if err != nil || got == nil || got.Accuracy != a.Accuracy {
			t.Fatalf("candidate=%+v err=%v", got, err)
		}
	})
	t.Run("ambiguous leaves location empty", func(t *testing.T) {
		got, err := chooseCandidate(record{Candidates: []candidate{a, b}})
		if err != nil || got != nil {
			t.Fatalf("candidate=%+v err=%v", got, err)
		}
	})
	t.Run("rejects fabricated suggestion", func(t *testing.T) {
		_, err := chooseCandidate(record{
			Candidates: []candidate{a}, SuggestedLat: ptr(15), SuggestedLon: ptr(108), Accuracy: a.Accuracy,
		})
		if err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("rejects invalid rank", func(t *testing.T) {
		invalid := a
		invalid.Rank = 3
		_, err := chooseCandidate(record{Candidates: []candidate{invalid}})
		if err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestSourceKey(t *testing.T) {
	if got := keyFor(record{TaxCode: "0400100489"}); got != "tax:0400100489" {
		t.Fatalf("unexpected tax key %q", got)
	}
	if keyFor(record{Name: "ABC", Address: "A", Row: 2}) !=
		keyFor(record{Name: "abc", Address: "A", Row: 99}) {
		t.Fatal("identity should not depend on source row")
	}
	if keyFor(record{Name: "ABC", Address: "A"}) ==
		keyFor(record{Name: "ABC", Address: "B"}) {
		t.Fatal("distinct addresses should not share a no-tax identity")
	}
}

func TestValidateSourceManifest(t *testing.T) {
	registry, err := LoadCatalogRegistry(filepath.Join("..", "..", "..", "config", "enterprise_catalogs.json"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		source, file, expected string
	}{
		{"supporting", "danh_sach_doanh_nghiep_cong_nghiep_ho_tro_tren_dia.xls", "danang_supporting_industries"},
		{"industrial", "doanh_nghiep_cong_nghiep.xlsx", "danang_industrial_enterprises"},
		{"supporting", "doanh_nghiep_cong_nghiep.xlsx", ""},
		{"industrial", "danh_sach_doanh_nghiep_cong_nghiep_ho_tro_tren_dia.xls", ""},
		{"other", "doanh_nghiep_cong_nghiep.xlsx", ""},
	}
	for _, tt := range tests {
		spec, exists := registry[tt.source]
		if !exists {
			if tt.expected != "" {
				t.Errorf("missing catalog %q", tt.source)
			}
			continue
		}
		err := spec.validateManifest(tt.file)
		if tt.expected == "" {
			if err == nil {
				t.Errorf("expected source mismatch error for %+v", tt)
			}
		} else if err != nil || spec.Source != tt.expected {
			t.Errorf("got %q, %v; want %q", spec.Source, err, tt.expected)
		}
	}
}

func TestCatalogRegistryExtensibleAndRejectsInvalidEntries(t *testing.T) {
	spec := CatalogSpec{Alias: "retail", Source: "danang_retail", Label: "Retail", Description: "Retail directory",
		AllowedManifestFilenames: []string{"retail.xlsx"}, DefaultInputDir: "data/danang-retail-staging"}
	decode := func(items ...CatalogSpec) (map[string]CatalogSpec, error) {
		raw, err := json.Marshal(catalogFile{Catalogs: items})
		if err != nil {
			t.Fatal(err)
		}
		return decodeCatalogRegistry(strings.NewReader(string(raw)))
	}
	reg, err := decode(spec)
	if err != nil || reg["retail"].Source != "danang_retail" {
		t.Fatalf("future catalog: %+v, %v", reg, err)
	}
	if _, err := decode(spec, spec); err == nil {
		t.Fatal("duplicate catalog accepted")
	}
	other := spec
	other.Alias = "retail-two"
	if _, err := decode(spec, other); err == nil {
		t.Fatal("duplicate source code accepted")
	}
	for _, source := range []string{"invalid;sql", "all", "supporting", "industrial"} {
		other = spec
		other.Source = source
		if _, err := decode(other); err == nil {
			t.Errorf("unsafe or reserved source %q accepted", source)
		}
	}
	other = spec
	other.DefaultInputDir = "../outside"
	if _, err := decode(other); err == nil {
		t.Fatal("unsafe default input path accepted")
	}
	other = spec
	other.AllowedManifestFilenames = []string{"../private.xlsx"}
	if _, err := decode(other); err == nil {
		t.Fatal("unsafe manifest filename accepted")
	}
}

func TestCandidateKeepsProviderEvidence(t *testing.T) {
	var c candidate
	input := []byte("{\"latitude\":16,\"longitude\":108,\"precision_rank\":3,\"location_accuracy\":\"address_match_candidate\",\"refid\":\"abc-123\",\"raw_data\":{\"house\":\"12\"}}")
	if err := json.Unmarshal(input, &c); err != nil {
		t.Fatal(err)
	}
	selected, err := chooseCandidate(record{Candidates: []candidate{c}, SuggestedLat: ptr(16), SuggestedLon: ptr(108), Accuracy: c.Accuracy})
	if err != nil || selected == nil {
		t.Fatalf("candidate=%+v err=%v", selected, err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(selected.Raw, &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["refid"]) != "\"abc-123\"" || raw["raw_data"] == nil {
		t.Fatalf("provider evidence missing: %s", selected.Raw)
	}
}

func TestCanonicalIdentityDoesNotGuessBranch(t *testing.T) {
	if keyFor(record{TaxCode: "0400100489-001"}) == keyFor(record{TaxCode: "0400100489"}) {
		t.Fatal("branch tax code must not be collapsed into the parent code")
	}
}

func TestFallbackCandidatesPreferValidRankKeepProviderOrder(t *testing.T) {
	first := candidate{Latitude: ptr(16), Longitude: ptr(108), Rank: 0, Accuracy: "unconfirmed_match"}
	better := candidate{Latitude: ptr(16.1), Longitude: ptr(108), Rank: 3, Accuracy: "address_match_candidate"}
	second := candidate{Latitude: ptr(16.2), Longitude: ptr(108), Rank: 3, Accuracy: "unconfirmed_match"}
	invalid := candidate{Latitude: ptr(math.NaN()), Longitude: ptr(108), Rank: 3, Accuracy: better.Accuracy}
	got := fallbackCandidates(record{Candidates: []candidate{first, invalid, better, second}})
	if len(got) != 3 || *got[0].Latitude != 16.1 || *got[1].Latitude != 16 || *got[2].Latitude != 16.2 {
		t.Fatalf("unexpected fallback ordering: %+v", got)
	}
}

func TestFallbackTimestampRecordsBasis(t *testing.T) {
	m := manifest{Generated: "2026-12-25T09:00:00Z"}
	r := record{GeocodedAt: "2026-12-25T08:00:00Z"}
	c := candidate{FetchedAt: "2026-12-25T07:00:00Z"}
	if got, basis := fallbackTimestamp(c, r, m); got != c.FetchedAt || basis != "candidate_fetched_at" {
		t.Fatalf("candidate time: %q, %q", got, basis)
	}
	c.FetchedAt = "2026-12-25T10:00:00Z"
	if got, basis := fallbackTimestamp(c, r, m); got != r.GeocodedAt || basis != "record_geocoded_at" {
		t.Fatalf("record time: %q, %q", got, basis)
	}
	r.GeocodedAt = ""
	if got, basis := fallbackTimestamp(c, r, m); got != m.Generated || basis != "import_snapshot_at_not_geocode_time" {
		t.Fatalf("snapshot time: %q, %q", got, basis)
	}
}

func TestMVPModeKeepsCandidateOnlyRowsAndQuarantinesDuplicateKeys(t *testing.T) {
	dir := t.TempDir()
	endpoint := "https://example.invalid/api/search"
	m := manifest{SourceFile: "test.xlsx", SourceHash: strings.Repeat("a", 64), Endpoint: endpoint,
		Generated: "2026-12-25T09:00:00Z", Total: 4}
	spec := CatalogSpec{Alias: "test", Source: "danang_test", Label: "Test", Description: "Test",
		AllowedManifestFilenames: []string{m.SourceFile}, DefaultInputDir: "data/test"}
	rows := []record{
		{Row: 2, Name: "Unique", Address: "A", TaxCode: "001", Status: "unmatched", Source: endpoint,
			Candidates: []candidate{{Latitude: ptr(16), Longitude: ptr(108), Accuracy: "unconfirmed_match"}}},
		{Row: 3, Name: "Dup", Address: "A", TaxCode: "002", Status: "pending", Source: endpoint,
			Candidates: []candidate{{Latitude: ptr(16), Longitude: ptr(108)}}},
		{Row: 4, Name: "Dup", Address: "B", TaxCode: "002", Status: "unmatched", Source: endpoint,
			Candidates: []candidate{{Latitude: ptr(16), Longitude: ptr(108)}}},
		{Row: 5, Name: "Wrong provider", Address: "A", TaxCode: "003", Status: "pending", Source: "wrong",
			Candidates: []candidate{{Latitude: ptr(16), Longitude: ptr(108)}}},
	}
	write := func(name string, value any) {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil { t.Fatal(err) }
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0600); err != nil { t.Fatal(err) }
	}
	write("manifest.json", m)
	write("enterprises_geocoded.json", rows)
	_, strict, _, err := load(dir, spec, false)
	if err != nil || len(strict) != 0 { t.Fatalf("strict: %+v %v", strict, err) }
	_, mvp, stats, err := load(dir, spec, true)
	if err != nil || len(mvp) != 1 || mvp[0].data.TaxCode != "001" || mvp[0].point != nil ||
		stats.duplicateRows != 2 || stats.invalidRows != 1 {
		t.Fatalf("MVP: %+v stats=%+v err=%v", mvp, stats, err)
	}
}
