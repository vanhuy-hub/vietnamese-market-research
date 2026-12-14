package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"slices"
)

type Chunk struct {
	ID, Area, Level                  string
	From, To                         string // Khoảng hiệu lực [From, To); To trống = chưa có ngày kết thúc
	Ref, Title, Number, PageURL, PDF string
	Text                             string
	KeywordRank, VectorRank          int
}

type Answer struct {
	Text        string   `json:"text"`
	CitationIDs []string `json:"citation_ids"`
}

func main() {
	badID := flag.Bool("bad-citation", false, "Thử trích dẫn không có trong nguồn")
	flag.Parse()

	question := "Điều chỉnh cục bộ ở tỉnh A cần gì?"
	area, date := "Tỉnh A", "2026-12-12"
	fmt.Println("Câu hỏi:", question)

	// Giả lập kết quả keyword + vector đã gộp, mỗi dòng là một chunk.
	hits := []Chunk{
		{ID: "old", Area: "Tỉnh A", From: "2024-01-01", To: "2025-01-01",
			KeywordRank: 1, VectorRank: 4},
		{ID: "other", Area: "Tỉnh B", From: "2026-01-01",
			KeywordRank: 2, VectorRank: 1},
		{ID: "general", Area: "Toàn quốc", Level: "trung_ương", From: "2026-01-01",
			Ref: "Điều 4", Title: "Quy định chung (giả)", Number: "DEMO-01",
			PageURL: "https://example.invalid/demo-01", Text: "Hồ sơ phải nêu lý do điều chỉnh.",
			KeywordRank: 4, VectorRank: 3},
		{ID: "local", Area: "Tỉnh A", Level: "địa_phương", From: "2026-06-01",
			Ref: "Khoản 2 Điều 8", Title: "Quy định tỉnh A (giả)", Number: "DEMO-02",
			PageURL: "https://example.invalid/demo-02", PDF: "https://example.invalid/demo-02.pdf",
			Text: "Hồ sơ phải kèm bản đồ khu vực điều chỉnh.", KeywordRank: 3, VectorRank: 2},
	}

	fmt.Println("\n1. Lọc theo hiệu lực và địa bàn")
	var candidates []Chunk
	for _, h := range hits {
		// So sánh chuỗi chỉ vì ngày mẫu đều có dạng YYYY-MM-DD.
		if h.From == "" || date < h.From || (h.To != "" && date >= h.To) {
			fmt.Println("Loại", h.ID, ": không phù hợp ngày tra cứu")
		} else if h.Area != area && h.Area != "Toàn quốc" {
			fmt.Println("Loại", h.ID, ": ngoài địa bàn")
		} else {
			candidates = append(candidates, h)
		}
	}
	if len(candidates) == 0 {
		fmt.Println("Không đủ căn cứ để trả lời.")
		return
	}

	fmt.Println("\n2. Rerank theo mức liên quan. Khi hòa, ưu tiên khớp địa bàn.")
	slices.SortStableFunc(candidates, func(a, b Chunk) int {
		if d := rrf(b) - rrf(a); d > 0 {
			return 1
		} else if d < 0 {
			return -1
		}
		if a.Area == area && b.Area != area {
			return -1
		}
		if b.Area == area && a.Area != area {
			return 1
		}
		return 0
	})

	sources := map[string]Chunk{}
	for i, c := range candidates {
		id := fmt.Sprintf("C%d", i+1)
		sources[id] = c
		fmt.Printf("%s: %s | %s | %s | điểm %.5f\n", id, c.Ref, c.Area, c.Level, rrf(c))
	}

	fmt.Println("\n3. LLM giả trả lời từ đoạn nguồn và chỉ trả ID")
	// Khi nối Gemini, gửi question và danh sách ID + Text.
	// Ở đây cố ý lấy nguyên văn C1 để minh họa, không gọi API.
	id := "C1"
	if *badID {
		id = "C99"
	}
	raw, err := json.Marshal(Answer{Text: sources["C1"].Text, CitationIDs: []string{id}})
	if err != nil {
		fmt.Println("Không tạo được JSON:", err)
		return
	}
	fmt.Println(string(raw))

	fmt.Println("\n4. Backend kiểm tra ID rồi gắn metadata từ nguồn")
	var answer Answer
	if err := json.Unmarshal(raw, &answer); err != nil || len(answer.CitationIDs) == 0 {
		fmt.Println("Từ chối câu trả lời không có trích dẫn hợp lệ.")
		return
	}
	for _, id := range answer.CitationIDs {
		if _, ok := sources[id]; !ok {
			fmt.Println("Từ chối câu trả lời: không có nguồn", id)
			return
		}
	}
	fmt.Println(answer.Text)
	for _, id := range answer.CitationIDs {
		s := sources[id]
		fmt.Printf("[%s] %s | %s (%s)\n", id, s.Ref, s.Title, s.Number)
		fmt.Printf("Hiệu lực từ: %s\nTrang nguồn: %s\n", s.From, s.PageURL)
		if s.PDF == "" {
			fmt.Println("PDF: chưa có link")
		} else {
			fmt.Println("PDF:", s.PDF)
		}
	}
}

func rrf(c Chunk) float64 {
	// Rank 0 nghĩa là chunk không xuất hiện trong nhánh đó.
	var score float64
	for _, rank := range []int{c.KeywordRank, c.VectorRank} {
		if rank > 0 {
			score += 1 / (60 + float64(rank))
		}
	}
	return score
}
