package main

import (
	"flag"

	rag_embed "app/internal/rag/embed"
)

func parseOptions() rag_embed.ImportOptions {
	var opts rag_embed.ImportOptions

	flag.StringVar(
		&opts.InputPath,
		"input",
		"",
		"path to chunks.json",
	)

	flag.StringVar(
		&opts.DocumentNumber,
		"document-number",
		"",
		"legal document number",
	)

	flag.StringVar(
		&opts.DocumentTitle,
		"document-title",
		"",
		"legal document title",
	)
	flag.StringVar(
		&opts.ValidityStatus,
		"validity-status",
		"",
		"document validity status; bỏ trống để giữ metadata hiện tại",
	)
	flag.StringVar(
		&opts.DocumentType,
		"document-type",
		"consolidated_text",
		"legal document type",
	)

	flag.StringVar(
		&opts.IssuerName,
		"issuer-name",
		"",
		"issuing authority",
	)

	flag.StringVar(
		&opts.IssuedAt,
		"issued-at",
		"",
		"issue date in YYYY-MM-DD",
	)

	flag.StringVar(
		&opts.EffectiveFrom,
		"effective-from",
		"",
		"effective start date in YYYY-MM-DD",
	)

	flag.StringVar(
		&opts.EffectiveTo,
		"effective-to",
		"",
		"effective end date in YYYY-MM-DD",
	)

	flag.StringVar(
		&opts.SourceURL,
		"source-url",
		"",
		"official source URL",
	)

	flag.StringVar(
		&opts.SourceSHA256,
		"source-sha256",
		"",
		"SHA-256 of the source PDF",
	)

	flag.Int64Var(
		&opts.ScopeAdminAreaID,
		"scope-admin-area-id",
		0,
		"gis.admin_areas.id; zero means scope is not inserted",
	)

	flag.StringVar(
		&opts.ScopeLabel,
		"scope-label",
		"",
		"original geographic scope label",
	)

	flag.BoolVar(
		&opts.AppliesToDescendant,
		"applies-to-descendants",
		true,
		"whether the scope applies to descendant areas",
	)

	flag.BoolVar(
		&opts.NationalScope,
		"scope-national",
		false,
		"document applies nationwide",
	)

	flag.IntVar(
		&opts.BatchSize,
		"batch-size",
		50,
		"number of chunks per embedding request",
	)

	flag.BoolVar(&opts.AliasBackfill, "backfill-aliases", false, "add missing exact-name aliases for ready documents without embedding")

	flag.Parse()

	return opts
}
