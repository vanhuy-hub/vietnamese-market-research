package tools

import (
	"context"
	"sort"
	"strings"
	"unicode"

	dbgen "app/internal/platform/database/sqlc"

	"golang.org/x/text/unicode/norm"
)

type IndicatorAliasReader interface {
	ListAssistantIndicatorAliases(context.Context) ([]dbgen.ListAssistantIndicatorAliasesRow, error)
}

type ResolveIndicatorTool struct {
	Catalog *ListAvailableIndicatorsTool
	Aliases IndicatorAliasReader
}

func (t ResolveIndicatorTool) Terms(ctx context.Context) (map[string][]string, error) {
	terms := make(map[string][]string)
	if t.Aliases == nil {
		return terms, nil
	}
	rows, err := t.Aliases.ListAssistantIndicatorAliases(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		terms[row.Code] = append(terms[row.Code], row.NormalizedAlias)
	}
	return terms, nil
}

// MatchTerms uses whole words and prefers the longest matched phrase.
func MatchTerms(terms map[string][]string, query string) []string {
	text := indicatorText(query)
	best := 0
	var matches []string
	for code, names := range terms {
		score := 0
		for _, name := range names {
			name = indicatorText(name)
			if name == "" {
				continue
			}
			if text == name {
				score = max(score, 10000+len(name))
			} else if strings.Contains(" "+text+" ", " "+name+" ") {
				score = max(score, len(name))
			}
		}
		if score == 0 || score < best {
			continue
		}
		if score > best {
			matches, best = nil, score
		}
		matches = append(matches, code)
	}
	sort.Strings(matches)
	return matches
}

func indicatorText(value string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(value)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case r == 'đ': b.WriteByte('d')
		case unicode.IsLetter(r) || unicode.IsDigit(r): b.WriteRune(r)
		default: b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func (t ResolveIndicatorTool) Execute(ctx context.Context, areaID int64, query string) ([]IndicatorDefinitionOutput, error) {
	catalog, err := t.Catalog.Execute(ctx, ListAvailableIndicatorsInput{AreaID:areaID})
	if err != nil { return nil, err }
	return t.ResolveCatalog(ctx, catalog.Indicators, query)
}

func (t ResolveIndicatorTool) ResolveCatalog(ctx context.Context, items []IndicatorDefinitionOutput, query string) ([]IndicatorDefinitionOutput, error) {
	aliases, err := t.Terms(ctx)
	if err != nil {
		return nil, err
	}
	byCode := make(map[string]IndicatorDefinitionOutput, len(items))
	names := make(map[string][]string, len(items))
	for _, item := range items {
		byCode[item.Code] = item
		names[item.Code] = append([]string{item.Code, item.Name}, aliases[item.Code]...)
	}
	codes := MatchTerms(names, query)
	result := make([]IndicatorDefinitionOutput, 0, len(codes))
	for _, code := range codes {
		result = append(result, byCode[code])
	}
	return result, nil
}

