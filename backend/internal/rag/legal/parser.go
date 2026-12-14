package legal

import (
	"errors"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var ErrNoArticles = errors.New("legal document contains no recognizable articles")

var (
	articleStartPattern = regexp.MustCompile(
		`(?mi)^[ \t]*(?:Điều|Ðiều|Điêu|Diều|Dieu)[ \t]+(\d+[A-Za-z]?)[ \t]*\.[ \t]*([^\r\n]*?)[ \t]*$`,
	)

	clauseStartPattern = regexp.MustCompile(
		`(?m)^[ \t]*\|?[ \t]*(\d+)[ \t]*\.(?:[ \t]+|$)`,
	)

	pointStartPattern = regexp.MustCompile(
		`(?m)^[ \t]*([a-zA-ZđĐ])[ \t]*\)[ \t]*`,
	)
)

func ParseDocument(document Document) (Document, error) {
	text := NormalizeText(document.Text)

	locations := articleStartPattern.FindAllStringSubmatchIndex(text, -1)
	if len(locations) == 0 {
		return Document{}, ErrNoArticles
	}

	document.PreambleStart = 0
	document.PreambleEnd = locations[0][0]

	document.Text = text
	document.Preamble = strings.TrimSpace(text[:locations[0][0]])
	document.Articles = make([]Article, 0, len(locations))

	for index, location := range locations {
		start := location[0]
		end := nextBlockStart(locations, index, len(text))
		headingEnd := location[1]

		number := captureGroup(text, location, 1)
		title := captureGroup(text, location, 2)

		rawBody := text[headingEnd:end]
		body, bodyOffset := trimWithOffset(rawBody, headingEnd)
		clauses, intro := parseClauses(body, bodyOffset)

		document.Articles = append(document.Articles, Article{
			Number:      number,
			Title:       title,
			RawText:     strings.TrimSpace(text[start:end]),
			Body:        body,
			Intro:       intro,
			Clauses:     clauses,
			SourceStart: start,
			SourceEnd:   end,
		})
	}

	return document, nil
}

func parseClauses(
	text string,
	baseOffset int,
) ([]Clause, string) {
	locations := clauseStartPattern.FindAllStringSubmatchIndex(text, -1)
	if len(locations) == 0 {
		return nil, strings.TrimSpace(text)
	}

	intro := strings.TrimSpace(text[:locations[0][0]])
	clauses := make([]Clause, 0, len(locations))

	for index, location := range locations {
		start := location[0]
		end := nextBlockStart(locations, index, len(text))
		markerEnd := location[1]

		number := captureGroup(text, location, 1)
		body, bodyOffset := trimWithOffset(text[markerEnd:end], baseOffset+markerEnd)
		points, clauseIntro := parsePoints(body, bodyOffset)

		clauses = append(clauses, Clause{
			Number:      number,
			RawText:     strings.TrimSpace(text[start:end]),
			Body:        body,
			Intro:       clauseIntro,
			Points:      points,
			SourceStart: baseOffset + start,
			SourceEnd:   baseOffset + end,
		})
	}

	return clauses, intro
}

func parsePoints(
	text string,
	baseOffset int,
) ([]Point, string) {
	locations := pointStartPattern.FindAllStringSubmatchIndex(text, -1)
	if len(locations) == 0 {
		return nil, strings.TrimSpace(text)
	}

	intro := strings.TrimSpace(text[:locations[0][0]])
	points := make([]Point, 0, len(locations))

	for index, location := range locations {
		start := location[0]
		end := nextBlockStart(locations, index, len(text))

		points = append(points, Point{
			Label:       captureGroup(text, location, 1),
			RawText:     strings.TrimSpace(text[start:end]),
			SourceStart: baseOffset + start,
			SourceEnd:   baseOffset + end,
		})
	}

	return points, intro
}

func nextBlockStart(
	locations [][]int,
	index int,
	defaultEnd int,
) int {
	if index+1 < len(locations) {
		return locations[index+1][0]
	}

	return defaultEnd
}

func captureGroup(
	text string,
	location []int,
	group int,
) string {
	startIndex := group * 2
	endIndex := startIndex + 1

	if endIndex >= len(location) {
		return ""
	}

	start := location[startIndex]
	end := location[endIndex]

	if start < 0 || end < 0 {
		return ""
	}

	return strings.TrimSpace(text[start:end])
}

func NormalizeText(text string) string {
	text = norm.NFC.String(text)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	return strings.TrimSpace(text)
}

// Offsets are byte positions in the original normalized input, not in a trimmed substring.
func trimWithOffset(text string, offset int) (string, int) {
	leftTrimmed := strings.TrimLeftFunc(text, unicode.IsSpace)
	return strings.TrimRightFunc(leftTrimmed, unicode.IsSpace), offset + len(text) - len(leftTrimmed)
}
