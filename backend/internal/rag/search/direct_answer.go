package search

import (
	"errors"
	"fmt"
	"strings"
)

func BuildDirectAnswer(
	question string,
	result Result,
) (Answer, error) {
	if len(result.Evidence) == 0 {
		return Answer{
			Status: "insufficient_evidence",
		}, nil
	}

	switch result.AnswerMode {
	case AnswerTemplate:
		return buildMetadataAnswer(
			question,
			result.Evidence[0],
		), nil

	case AnswerExtract, AnswerSourceOverview, AnswerSourceDigest, AnswerSourceTopic:
		return buildExtractAnswer(
			result.Evidence,
		), nil

	default:
		return Answer{}, errors.New(
			"result requires generated answer",
		)
	}
}

func buildMetadataAnswer(
	question string,
	evidence Evidence,
) Answer {
	normalized := strings.ToLower(question)
	text := ""

	switch {
	case containsAny(normalized, []string{
		"do ai ban hành",
		"cơ quan ban hành",
		"người ban hành",
	}):
		text = fmt.Sprintf(
			"%s (%s) do %s ban hành.",
			evidence.Title,
			evidence.Number,
			orUnknown(evidence.IssuerName),
		)

	case containsAny(normalized, []string{
		"ngày ban hành",
		"ban hành ngày nào",
	}):
		text = fmt.Sprintf(
			"%s (%s) được ban hành ngày %s.",
			evidence.Title,
			evidence.Number,
			orUnknown(evidence.IssuedAt),
		)

	case containsAny(normalized, []string{
		"có hiệu lực",
		"hiệu lực từ",
		"ngày hiệu lực",
		"hết hiệu lực",
		"tình trạng hiệu lực",
	}):
		text = fmt.Sprintf(
			"%s (%s) có trạng thái %s, hiệu lực từ %s.",
			evidence.Title,
			evidence.Number,
			orUnknown(evidence.Status),
			orUnknown(evidence.EffectiveFrom),
		)

	case containsAny(normalized, []string{
		"loại văn bản",
	}):
		text = fmt.Sprintf(
			"%s (%s) có loại văn bản là %s.",
			evidence.Title,
			evidence.Number,
			orUnknown(evidence.Kind),
		)

	case containsAny(normalized, []string{
		"nguồn văn bản",
		"văn bản gốc",
	}):
		source := evidence.SourceURL
		if source == "" {
			source = evidence.PDFURL
		}

		text = fmt.Sprintf(
			"Nguồn của %s (%s): %s.",
			evidence.Title,
			evidence.Number,
			orUnknown(source),
		)

	default:
		text = strings.TrimSpace(evidence.Content)
		if text == "" {
			text = fmt.Sprintf("%s (%s). Cơ quan ban hành: %s. Ngày ban hành: %s. Hiệu lực từ: %s.",
				evidence.Title, evidence.Number, orUnknown(evidence.IssuerName), orUnknown(evidence.IssuedAt), orUnknown(evidence.EffectiveFrom))
		}
	}

	return Answer{
		Status: "answered",
		Claims: []Claim{
			{
				Text:        text,
				CitationIDs: []string{evidence.ID},
			},
		},
	}
}

func buildExtractAnswer(
	evidence []Evidence,
) Answer {
	claims := make(
		[]Claim,
		0,
		len(evidence),
	)

	for _, item := range evidence {
		content := strings.TrimSpace(item.Content)
		if content == "" {
			continue
		}

		claims = append(
			claims,
			Claim{
				Text:        content,
				CitationIDs: []string{item.ID},
			},
		)
	}

	if len(claims) == 0 {
		return Answer{
			Status: "insufficient_evidence",
		}
	}

	return Answer{
		Status: "answered",
		Claims: claims,
	}
}

func orUnknown(value string) string {
	if strings.TrimSpace(value) == "" {
		return "chưa có dữ liệu"
	}

	return value
}
