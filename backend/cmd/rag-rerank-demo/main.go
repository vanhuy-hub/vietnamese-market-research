package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"app/internal/rag/search"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func main() {
	q := flag.String("q", "", "Câu hỏi")
	terms := flag.String("keywords", "", "Cụm từ tìm trong nhánh keyword; mặc định dùng câu hỏi")
	areaID := flag.Int64("area-id", 0, "ID trong gis.admin_areas; 0 nếu chưa biết")
	asOf := flag.String("as-of", time.Now().In(time.FixedZone("ICT", 7*3600)).Format("2006-01-02"), "Ngày tra cứu YYYY-MM-DD")
	keywordOnly := flag.Bool("keyword-only", false, "Bỏ qua embedding câu hỏi")
	model := flag.String("answer-model", "", "Model Gemini sinh câu trả lời; bỏ trống để chỉ xem căn cứ")
	flag.Parse()
	_ = godotenv.Load()

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
	)
	defer stop()
	opt := search.Options{Question: *q, Keywords: *terms, AsOf: *asOf, AreaID: *areaID,
		KeywordOnly: *keywordOnly, GoogleAPIKey: os.Getenv("GOOGLE_API_KEY")}
	if err := run(ctx, opt, *model); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, opt search.Options, model string) error {
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn == "" {
		return errors.New("thiếu DATABASE_URL")
	}
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer db.Close()

	retrieveCtx, cancelRetrieve := context.WithTimeout(
		ctx,
		60*time.Second,
	)

	result, err := search.Retrieve(
		retrieveCtx,
		db,
		opt,
	)

	cancelRetrieve()

	if err != nil {
		var clarification *search.ClarificationError

		if errors.As(err, &clarification) {
			fmt.Println("Cần làm rõ:", clarification.Message)
			return nil
		}

		return err
	}
	fmt.Printf("Nhánh: %s | ngày: %s | địa bàn ID: %d\n", result.Mode, opt.AsOf, opt.AreaID)
	if len(result.Evidence) == 0 {
		fmt.Println("Không tìm thấy chunk trong phạm vi tra cứu.")
		return nil
	}
	sources := make(map[string]search.Evidence, len(result.Evidence))
	for _, e := range result.Evidence {
		sources[e.ID] = e
		fmt.Printf("\n%s | keyword #%d, vector #%d (0 = không có), RRF %.5f\n", e.ID, e.KeywordRank, e.VectorRank, e.Score)
		fmt.Printf("Ngày: %s | Địa bàn: %s\n",
			[]string{"xác nhận trong demo", "chưa đủ dữ liệu", "ngoài khoảng hiệu lực"}[e.DateRank],
			[]string{"khớp ID", "phạm vi cấp trên", "toàn quốc", "chưa đủ dữ liệu", "ngoài phạm vi"}[e.AreaRank])
		printCitation(e)
		fmt.Println(e.Content)
	}
	if result.Ambiguous {
		fmt.Println("\nCó nhiều bản khớp số hiệu. Xem riêng từng bản; demo không sinh kết luận chung.")
	}
	if strings.TrimSpace(model) == "" {
		return nil
	}

	answerCtx, cancelAnswer := context.WithTimeout(
		ctx,
		2*time.Minute,
	)
	defer cancelAnswer()

	if result.AnswerMode == search.AnswerTemplate ||
		result.AnswerMode == search.AnswerExtract {
		answer, err := search.BuildDirectAnswer(
			opt.Question,
			result,
		)
		if err != nil {
			return err
		}

		printAnswer(answer, sources)
		return nil
	}

	answer, err := search.Generate(
		answerCtx,
		opt.Question,
		opt.AsOf,
		opt.GoogleAPIKey,
		model,
		result,
	)
	if err != nil {
		return err
	}

	printAnswer(answer, sources)
	return nil
}

func printCitation(e search.Evidence) {
	refs := []string{}
	if e.Clause != "" {
		refs = append(refs, "Khoản "+e.Clause)
	}
	if e.Article != "" {
		label := e.Article
		if !strings.HasPrefix(strings.ToLower(label), "điều ") {
			label = "Điều " + label
		}
		refs = append(refs, label)
	}
	fmt.Printf("[%s] %s | %s (%s) | loại: %s | trạng thái DB: %s\n",
		e.ID, strings.Join(refs, " "), e.Title, e.Number, e.Kind, e.Status)
	fmt.Printf("Hiệu lực văn bản từ: %s | Trang nguồn: %s | PDF: %s\n",
		orMissing(e.EffectiveFrom), orMissing(e.SourceURL), orMissing(e.PDFURL))
}

func orMissing(value string) string {
	if value == "" {
		return "chưa có dữ liệu"
	}
	return value
}

func printAnswer(
	answer search.Answer,
	sources map[string]search.Evidence,
) {
	fmt.Println("\nTrạng thái:", answer.Status)

	for _, claim := range answer.Claims {
		fmt.Println("\n" + claim.Text)

		for _, citationID := range claim.CitationIDs {
			evidence, exists := sources[citationID]
			if !exists {
				continue
			}

			printCitation(evidence)
		}
	}
}
