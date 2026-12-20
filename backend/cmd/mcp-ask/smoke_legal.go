package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"app/internal/assistant/tools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func toolData[T any](ctx context.Context, session *mcp.ClientSession, name string, args map[string]any) (T, error) {
	var out T
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name:name, Arguments:args})
	if err != nil || res == nil || res.IsError {
		return out, fmt.Errorf("%s: tool không chạy được", name)
	}
	body, err := json.Marshal(res.StructuredContent)
	if err != nil { return out, err }
	var wrapped struct { Data json.RawMessage `json:"data"` }
	if json.Unmarshal(body,&wrapped)!=nil || len(wrapped.Data)==0 || string(wrapped.Data)=="null" {
		return out, fmt.Errorf("%s: thiếu dữ liệu",name)
	}
	if err := json.Unmarshal(wrapped.Data,&out); err!=nil { return out,err }
	return out,nil
}

func smokeLegalEvidence(ctx context.Context, session *mcp.ClientSession) error {
	const number = "72/2020/QH14"
	const topic = "trách nhiệm của doanh nghiệp"
	rows, err := toolData[[]tools.DocumentCandidate](ctx,session,"resolve_legal_document",
		map[string]any{"query":number})
	if err!=nil { return err }
	matching := map[string]bool{}
	for _, row := range rows {
		if row.ID!="" && strings.EqualFold(row.Number,number) { matching[row.ID]=true }
	}
	if len(matching)!=1 { return errors.New("không xác minh được số hiệu duy nhất 72/2020/QH14") }
	hit, err := toolData[tools.SearchLegalEvidenceOutput](ctx,session,"search_legal_evidence",map[string]any{
		"question":"Những điều quy định trách nghiệm của doanh nghiệp trong Luật Bảo vệ môi trường",
		"document_number":number, "read_document":true, "keywords":topic, "keyword_only":true, "limit":5,
	})
	if err!=nil { return err }
	if hit.Status!="ok" { return fmt.Errorf("RAG trả %s, không có bằng chứng được xác minh",hit.Status) }
	found := 0
	fmt.Printf("%s · %s\n", number, hit.Route)
	for _, row := range hit.Evidence {
		numbers := strings.Fields(row.DocumentNumber)
		if len(numbers)==0 || !strings.EqualFold(numbers[0],number) || !matching[row.DocumentID] {
			return errors.New("RAG trả đoạn từ sai văn bản")
		}
		if row.DateRank!=-1 || row.AreaRank!=-1 {
			return errors.New("trả sai chế độ đọc nội dung văn bản")
		}
		if strings.TrimSpace(row.Content)=="" || row.Article=="" || row.PageFrom<1 { continue }
		source := ""
		for _, raw := range []string{row.SourceURL,row.PDFURL} {
			u, err := url.Parse(raw)
			if err==nil && (u.Scheme=="https" || u.Scheme=="http") && u.Host!="" {
				source = raw
				break
			}
		}
		if source=="" { continue }
		found++
		excerpt := []rune(strings.Join(strings.Fields(row.Content)," "))
		if len(excerpt)>260 { excerpt=append(excerpt[:260],'…') }
		fmt.Printf("- Điều %s · trang %d · %s\n  %s\n",row.Article,row.PageFrom,source,string(excerpt))
	}
	if found==0 { return errors.New("không có đoạn luật cùng văn bản đủ Điều, trang và URL nguồn") }
	fmt.Printf("Đã tìm được %d đoạn có nguồn. Chế độ đọc văn bản, không xác nhận hiệu lực.\n",found)
	return nil
}
