package search

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ComparisonDocument is bound from fresh document-catalog lookups, not model IDs.
type ComparisonDocument struct {
	ID     string
	Number string
}

type Options struct {
	ComparisonDocuments []ComparisonDocument
	SearchQuery string // Validated retrieval wording; never used as the user's question.
	Operation string // Validated, internal planner operations only.
	ReadMode string // Internal document reading intent; never an API bypass flag.
	DocumentID string
	DocumentNumber string
	ArticleNumber string
	ClauseNumber string
	Question     string
	Keywords     string
	AsOf         string
	GoogleAPIKey string

	AreaID      int64
	KeywordOnly bool
}

type Evidence struct {
	PageFrom int
	PageTo int
	ID         string
	ChunkID    string
	DocumentID string

	Number     string
	Title      string
	Kind       string
	IssuerName string

	Article string
	Clause  string
	Content string

	Status        string
	IssuedAt      string
	EffectiveFrom string

	SourceURL string
	PDFURL    string

	DateRank    int
	AreaRank    int
	KeywordRank int
	VectorRank  int

	Score float64
}

type Result struct {
	Mode       string
	AnswerMode AnswerMode
	Evidence   []Evidence
	Ambiguous  bool
}

func Retrieve(
	ctx context.Context,
	db *pgxpool.Pool,
	options Options,
) (Result, error) {
	if err := validateRetrieveOptions(
		ctx,
		db,
		options,
	); err != nil {
		return Result{}, err
	}

	if sourceReadMode(options.ReadMode) {
		return retrieveDocumentSource(ctx, db, options)
	}
	plan := RouteQuestion(options)

	if plan.NeedsClarification {
		return Result{
				Mode:       string(RouteClarification),
				AnswerMode: AnswerNone,
			}, &ClarificationError{
				Message: plan.Clarification,
			}
	}

	switch plan.Route {
	case RouteDocumentMetadata:
		return retrieveMetadataRoute(
			ctx,
			db,
			plan,
		)

	case RouteExactProvision:
		return retrieveExactRoute(
			ctx,
			db,
			plan,
		)

	case RouteDocumentSearch,
		RouteScopedSearch:
		return retrieveHybridRoute(
			ctx,
			db,
			options,
			plan,
		)

	case RouteComparison:
		return retrieveComparisonRoute(
			ctx,
			db,
			options,
			plan,
		)

	case RouteUnsupported:
		return Result{
			Mode:       string(RouteUnsupported),
			AnswerMode: AnswerNone,
		}, nil

	default:
		return Result{}, fmt.Errorf(
			"unsupported question route %q",
			plan.Route,
		)
	}
}

func validateRetrieveOptions(
	ctx context.Context,
	db *pgxpool.Pool,
	options Options,
) error {
	if strings.TrimSpace(options.Question) == "" {
		return errors.New("cần truyền -q")
	}

	if options.AreaID < 0 {
		return errors.New("-area-id không được âm")
	}

	if _, err := time.Parse(
		"2006-01-02",
		options.AsOf,
	); err != nil {
		return fmt.Errorf(
			"-as-of phải có dạng YYYY-MM-DD: %w",
			err,
		)
	}

	if options.AreaID == 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var exists bool

	if err := db.QueryRow(
		ctx,
		`
			SELECT EXISTS (
				SELECT 1
				FROM gis.admin_areas
				WHERE id = $1
			)
		`,
		options.AreaID,
	).Scan(&exists); err != nil {
		return fmt.Errorf(
			"kiểm tra địa bàn: %w",
			err,
		)
	}

	if !exists {
		return fmt.Errorf(
			"không thấy địa bàn id=%d",
			options.AreaID,
		)
	}

	return nil
}
