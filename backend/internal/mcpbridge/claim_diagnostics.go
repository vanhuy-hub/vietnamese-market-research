package mcpbridge

import (
	"log/slog"
	"regexp"
	"strings"

	"app/internal/assistant"
	"github.com/google/uuid"
)

// Only server-style evidence identifiers are allowed in diagnostic logs.
// Never include claim text, question, source content, model responses or errors.
var diagnosticEvidenceID = regexp.MustCompile(`^E[1-9][0-9]{0,5}$`)

func diagnosticEvidenceIDs(ids []string) []string {
	result := make([]string, 0, 8)
	seen := map[string]bool{}
	for _, id := range ids {
		if len(result) == 16 { break }
		if !diagnosticEvidenceID.MatchString(id) || seen[id] { continue }
		seen[id] = true
		result = append(result, id)
	}
	return result
}

func diagnosticClaimKind(kind string) string {
	switch kind {
	case "", "fact": return "fact"
	case "interpretation", "recommendation": return kind
	default: return "unknown"
	}
}

type claimAudit struct {
	id string
	generated, accepted, rejected map[string]int
	recommendationExpected bool
	composerFailed, clarified bool
}

func newClaimAudit(question, domain string, composerFailed, clarified bool, compositionIDs ...string) *claimAudit {
	id:=uuid.NewString()
	if len(compositionIDs)>0 {
		if parsed,err:=uuid.Parse(compositionIDs[0]);err==nil {id=parsed.String()}
	}
	return &claimAudit{
		id: id,
		generated: make(map[string]int),
		accepted: make(map[string]int),
		rejected: make(map[string]int),
		recommendationExpected: domain == "advisory" || hasWords(foldText(question), "nen chon", "nen mo", "nen dau tu", "khuyen nghi", "goi y", "de xuat", "lua chon dia diem"),
		composerFailed: composerFailed,
		clarified: clarified,
	}
}

func (a *claimAudit) reject(index int, kind, reason string, ids []string) {
	kind = diagnosticClaimKind(kind)
	a.rejected[kind]++
	slog.Info("assistant composer claim rejected",
		"composition_id", a.id,
		"claim_index", index,
		"claim_kind", kind,
		"reason", reason,
		"evidence_ids", diagnosticEvidenceIDs(ids),
		"citation_count", len(ids))
}

// A rendered recommendation is an accepted model claim present in the
// bridge's response, not merely a parsed claim or evidence fallback item.
func recommendationOutcome(expected bool, generated, rejected, rendered int) string {
	switch {
	case rendered > 0: return "rendered"
	case generated > 0 && rejected > 0: return "rejected"
	case generated > 0: return "not_rendered"
	case expected: return "missing"
	default: return "not_requested"
	}
}

func (a *claimAudit) finish(result *assistant.Result) {
	renderedRecommendation := 0
	renderedInterpretation := 0
	for _, claim := range result.Claims {
		switch strings.TrimSpace(claim.Section) {
		case "Khuyến nghị có điều kiện": renderedRecommendation++
		case "Nhận định": renderedInterpretation++
		}
	}
	slog.Info("assistant composer validation summary",
		"composition_id", a.id,
		"result_status", result.Status,
		"composer_failed", a.composerFailed,
		"clarification_requested", a.clarified,
		"generated_facts", a.generated["fact"],
		"generated_interpretations", a.generated["interpretation"],
		"generated_recommendations", a.generated["recommendation"],
		"accepted_facts", a.accepted["fact"],
		"accepted_interpretations", a.accepted["interpretation"],
		"accepted_recommendations", a.accepted["recommendation"],
		"rejected_facts", a.rejected["fact"],
		"rejected_interpretations", a.rejected["interpretation"],
		"rejected_recommendations", a.rejected["recommendation"],
		"rejected_unknown", a.rejected["unknown"],
		"recommendation_expected", a.recommendationExpected,
		"recommendation_outcome", recommendationOutcome(a.recommendationExpected, a.generated["recommendation"], a.rejected["recommendation"], renderedRecommendation),
		"rendered_recommendations", renderedRecommendation,
		"rendered_interpretations", renderedInterpretation,
		"rendered_claim_count", len(result.Claims),
		"rendered_evidence_count", len(result.Evidence))
}
