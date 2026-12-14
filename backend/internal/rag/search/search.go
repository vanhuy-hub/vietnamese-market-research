package search

import (
	"regexp"
	"strings"
)

type Route string

const (
	RouteDocumentMetadata Route = "document_metadata"
	RouteExactProvision   Route = "exact_provision"
	RouteDocumentSearch   Route = "document_search"
	RouteScopedSearch     Route = "scoped_search"
	RouteComparison       Route = "comparison"
	RouteClarification    Route = "clarification"
	RouteUnsupported      Route = "unsupported"
)

type AnswerMode string

const (
	AnswerNone     AnswerMode = "none"
	AnswerTemplate AnswerMode = "template"
	AnswerExtract  AnswerMode = "extract"
	AnswerGenerate AnswerMode = "generate"
)

type QuestionPlan struct {
	ComparisonDocuments []ComparisonDocument
	DocumentID string
	Route      Route
	AnswerMode AnswerMode

	Question string
	SearchQuery string
	Keywords string
	AsOf     string
	AreaID   int64

	DocumentNumber  string
	DocumentNumbers []string
	ArticleNumber   string
	ClauseNumber    string
	PointLabel      string

	NeedsClarification bool
	Clarification      string
}

var (
	docRE = regexp.MustCompile(
		`(?i)\b[0-9]+/[0-9]{4}/[A-ZĐ][A-ZĐ0-9-]*\b`,
	)

	articleRE = regexp.MustCompile(
		`(?i)(?:^|[^\p{L}\p{N}_])điều\s+([0-9]+[a-z]?)\b`,
	)

	clauseRE = regexp.MustCompile(
		`(?i)(?:^|[^\p{L}\p{N}_])khoản\s+([0-9]+)\b`,
	)

	pointRE = regexp.MustCompile(
		`(?i)(?:^|[^\p{L}\p{N}_])điểm\s+([a-zđ])\b`,
	)
)

var metadataTerms = []string{
	"do ai ban hành",
	"cơ quan ban hành",
	"người ban hành",
	"ngày ban hành",
	"ban hành ngày nào",
	"có hiệu lực",
	"hiệu lực từ",
	"ngày hiệu lực",
	"hết hiệu lực",
	"tình trạng hiệu lực",
	"số hiệu",
	"loại văn bản",
	"nguồn văn bản",
	"văn bản gốc",
}

var comparisonTerms = []string{
	"so sánh",
	"khác nhau",
	"khác gì",
	"thay đổi gì",
	"trước và sau",
	"luật cũ",
	"luật mới",
	"văn bản cũ",
	"văn bản mới",
}

var extractTerms = []string{
	"nguyên văn",
	"toàn văn",
	"nội dung điều",
	"nội dung khoản",
	"trích điều",
	"trích khoản",
	"đọc điều",
	"đọc khoản",
}

var legalTerms = []string{
	"luật",
	"nghị định",
	"nghị quyết",
	"quyết định",
	"thông tư",
	"quy hoạch",
	"đầu tư",
	"đất đai",
	"môi trường",
	"điều",
	"khoản",
	"văn bản",
	"hiệu lực",
	"thẩm quyền",
	"được phép",
	"bị cấm",
	"thu hồi đất",
	"bồi thường",
	"giấy phép",
}

func RouteQuestion(options Options) QuestionPlan {
	question := normalizeQuestion(options.Question)

	plan := QuestionPlan{
		Question: question,
		SearchQuery: retrievalQuestion(options),
		Keywords: strings.TrimSpace(options.Keywords),
		AreaID:   options.AreaID,
		AsOf:     options.AsOf,
	}

	plan.DocumentID = strings.TrimSpace(options.DocumentID)
	plan.DocumentNumbers = extractDocumentNumbers(question)
	if number := strings.ToUpper(strings.TrimSpace(options.DocumentNumber)); number != "" {
		plan.DocumentNumbers = []string{number}
	}

	if options.Operation == "legal_comparison" && len(options.ComparisonDocuments) != 0 {
		plan.ComparisonDocuments = append([]ComparisonDocument(nil), options.ComparisonDocuments...)
		plan.DocumentID = ""
		plan.DocumentNumbers = nil
		for _, doc := range plan.ComparisonDocuments {
			plan.DocumentNumbers = append(plan.DocumentNumbers, doc.Number)
		}
	}

	if len(plan.DocumentNumbers) > 0 {
		plan.DocumentNumber = plan.DocumentNumbers[0]
	}

	if match := articleRE.FindStringSubmatch(question); len(match) > 0 {
		plan.ArticleNumber = strings.ToLower(match[1])
	}

	if match := clauseRE.FindStringSubmatch(question); len(match) > 0 {
		plan.ClauseNumber = strings.ToLower(match[1])
	}

	if article := strings.TrimSpace(options.ArticleNumber); article != "" {
		plan.ArticleNumber = strings.ToLower(article)
	}
	if clause := strings.TrimSpace(options.ClauseNumber); clause != "" {
		plan.ClauseNumber = clause
	}
	if match := pointRE.FindStringSubmatch(question); len(match) > 0 {
		plan.PointLabel = strings.ToLower(match[1])
	}

	switch {
	case options.Operation == "legal_metadata" && plan.DocumentNumber != "":
		plan.Route = RouteDocumentMetadata
		plan.AnswerMode = AnswerTemplate
	case options.Operation == "legal_comparison":
		routeComparison(&plan)
	case options.Operation == "search_within_document" && plan.DocumentID != "":
		plan.Route = RouteDocumentSearch
		plan.AnswerMode = AnswerGenerate
	case options.Operation == "legal_applicability" || options.Operation == "legal_topic_search":
		plan.AnswerMode = AnswerGenerate
		switch {
		case plan.DocumentID != "" && plan.ArticleNumber != "":
			plan.Route = RouteExactProvision
		case plan.DocumentID != "":
			plan.Route = RouteDocumentSearch
		default:
			plan.Route = RouteScopedSearch
		}
	case plan.DocumentID == "" && containsAny(question, comparisonTerms):
		routeComparison(&plan)

	case plan.ArticleNumber != "" &&
		plan.DocumentNumber == "":
		plan.Route = RouteClarification
		plan.AnswerMode = AnswerNone
		plan.NeedsClarification = true
		plan.Clarification = "Bạn đang hỏi Điều " +
			plan.ArticleNumber +
			" của văn bản nào?"

	case plan.ClauseNumber != "" &&
		plan.ArticleNumber == "":
		plan.Route = RouteClarification
		plan.AnswerMode = AnswerNone
		plan.NeedsClarification = true
		plan.Clarification = "Khoản " +
			plan.ClauseNumber +
			" thuộc Điều nào và văn bản nào?"

	case plan.DocumentNumber != "" &&
		containsAny(question, metadataTerms):
		plan.Route = RouteDocumentMetadata
		plan.AnswerMode = AnswerTemplate

	case plan.DocumentNumber != "" &&
		plan.ArticleNumber != "":
		plan.Route = RouteExactProvision

		if containsAny(question, extractTerms) {
			plan.AnswerMode = AnswerExtract
		} else {
			plan.AnswerMode = AnswerGenerate
		}

	case plan.DocumentNumber != "":
		plan.Route = RouteDocumentSearch
		plan.AnswerMode = AnswerGenerate

	case options.AreaID > 0:
		plan.Route = RouteScopedSearch
		plan.AnswerMode = AnswerGenerate

	case containsAny(question, legalTerms):
		plan.Route = RouteScopedSearch
		plan.AnswerMode = AnswerGenerate

	default:
		plan.Route = RouteUnsupported
		plan.AnswerMode = AnswerNone
	}

	if strings.TrimSpace(options.SearchQuery) != "" || plan.Keywords == "" {
		plan.Keywords = deriveKeywords(plan.SearchQuery, plan.DocumentNumbers)
	}
	if plan.Keywords == "" {
		plan.Keywords = plan.SearchQuery
	}

	return plan
}

func routeComparison(plan *QuestionPlan) {
	plan.Route = RouteComparison
	plan.AnswerMode = AnswerGenerate

	if docs := plan.ComparisonDocuments; len(docs) != 0 {
		if len(docs) != 2 || docs[0].ID == docs[1].ID || docs[0].ID == "" || docs[1].ID == "" ||
			strings.TrimSpace(docs[0].Number) == "" || strings.TrimSpace(docs[1].Number) == "" {
			plan.NeedsClarification = true
			plan.Clarification = "Hãy cung cấp hai văn bản khác nhau đã xác minh."
		}
		return
	}

	switch len(plan.DocumentNumbers) {
	case 0:
		plan.NeedsClarification = true
		plan.Clarification =
			"Bạn muốn so sánh hai văn bản nào? Hãy cung cấp hai số hiệu."

	case 1:
		plan.NeedsClarification = true
		plan.Clarification =
			"Bạn mới cung cấp một số hiệu. Hãy bổ sung văn bản thứ hai."

	case 2:
		return

	default:
		plan.NeedsClarification = true
		plan.Clarification =
			"Phiên bản MVP chỉ so sánh hai văn bản trong một câu hỏi."
	}
}

func extractDocumentNumbers(question string) []string {
	matches := docRE.FindAllString(question, -1)
	result := make([]string, 0, len(matches))
	seen := make(map[string]struct{}, len(matches))

	for _, match := range matches {
		number := strings.ToUpper(
			strings.TrimSpace(match),
		)

		if _, exists := seen[number]; exists {
			continue
		}

		seen[number] = struct{}{}
		result = append(result, number)
	}

	return result
}

func deriveKeywords(
	question string,
	documentNumbers []string,
) string {
	result := question

	for _, number := range documentNumbers {
		result = strings.ReplaceAll(
			strings.ToUpper(result),
			number,
			" ",
		)
	}

	for _, term := range comparisonTerms {
		result = strings.ReplaceAll(
			strings.ToLower(result),
			term,
			" ",
		)
	}

	return normalizeQuestion(result)
}

func normalizeQuestion(value string) string {
	return strings.Join(
		strings.Fields(
			strings.TrimSpace(value),
		),
		" ",
	)
}

func containsAny(value string, terms []string) bool {
	value = strings.ToLower(value)

	for _, term := range terms {
		if strings.Contains(value, term) {
			return true
		}
	}

	return false
}


func retrievalQuestion(options Options) string {
	if clean := normalizeQuestion(options.SearchQuery); clean != "" {
		return clean
	}
	return normalizeQuestion(options.Question)
}
