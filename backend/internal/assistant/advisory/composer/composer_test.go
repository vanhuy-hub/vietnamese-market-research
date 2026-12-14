package composer

import "testing"

func TestDecodeOnlyKnownFindingIDs(t *testing.T) {
	in := Input{Findings: []Finding{{ID:"impact",Text:"Một nhận xét đã xác minh", EvidenceIDs: []string{"E1"}}}}
	if out, err := decode(in, "{\"finding_ids\":[\"impact\"]}"); err != nil || len(out.FindingIDs) != 1 {
		t.Fatalf("valid report selection rejected: %+v, %v", out, err)
	}
	for _, input := range []string{
		"{\"finding_ids\":[\"new\"]}",
		"{\"finding_ids\":[\"impact\",\"impact\"]}",
		"{\"finding_ids\":[\"impact\"],\"recommendation\":\"buy\"}",
		"{\"finding_ids\":[\"impact\"],\"finding_ids\":[\"impact\"]}",
		"{\"finding_ids\":[\"impact\"]} {}",
		"{\"finding_ids\":null}",
	} {
		if _, err := decode(in,input); err == nil { t.Errorf("accepted malformed or unsupported output: %s", input) }
	}
}

func TestValidateRequiresOriginalCitations(t *testing.T) {
	in := Input{Findings: []Finding{{ID:"a", Text:"Finding without a citation"}}}
	if Validate(in,Output{FindingIDs: []string{"a"}}) == nil { t.Fatal("uncited finding accepted") }
}
