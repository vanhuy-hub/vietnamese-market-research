package rag_embed

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ImportOptions describes the input file and document metadata.
type ImportOptions struct {
	InputPath           string
	DocumentNumber      string
	DocumentTitle       string
	DocumentType        string
	IssuerName          string
	ValidityStatus      string
	IssuedAt            string
	EffectiveFrom       string
	EffectiveTo         string
	SourceURL           string
	SourceSHA256        string
	ScopeAdminAreaID    int64
	ScopeLabel          string
	AppliesToDescendant bool
	BatchSize           int
	NationalScope       bool
	AliasBackfill       bool
}

func validateOptions(opts ImportOptions) error {
	if strings.TrimSpace(opts.InputPath) == "" {
		return errors.New("-input is required")
	}

	if strings.TrimSpace(opts.DocumentTitle) == "" {
		return errors.New("-document-title is required")
	}

	if strings.TrimSpace(opts.DocumentType) == "" {
		return errors.New("-document-type is required")
	}

	if opts.NationalScope && opts.ScopeAdminAreaID > 0 {
		return errors.New(
			"-scope-national và -scope-admin-area-id không được dùng cùng nhau",
		)
	}

	validStatuses := map[string]struct{}{
		"not_yet_effective":   {},
		"effective":           {},
		"partially_effective": {},
		"expired":             {},
		"repealed":            {},
		"unknown":             {},
	}

	if opts.ValidityStatus != "" {
		if _, ok := validStatuses[opts.ValidityStatus]; !ok {
			return fmt.Errorf(
				"unsupported validity status %q",
				opts.ValidityStatus,
			)
		}
	}

	if opts.BatchSize <= 0 || opts.BatchSize > 2048 {
		return errors.New("-batch-size must be between 1 and 2048")
	}

	for name, value := range map[string]string{
		"issued-at":      opts.IssuedAt,
		"effective-from": opts.EffectiveFrom,
		"effective-to":   opts.EffectiveTo,
	} {
		if err := validateOptionalDate(name, value); err != nil {
			return err
		}
	}

	if opts.EffectiveFrom != "" && opts.EffectiveTo != "" {
		from, _ := time.Parse("2006-01-02", opts.EffectiveFrom)
		to, _ := time.Parse("2006-01-02", opts.EffectiveTo)

		if to.Before(from) {
			return errors.New(
				"-effective-to cannot be before -effective-from",
			)
		}
	}

	if opts.SourceSHA256 != "" &&
		len(opts.SourceSHA256) != 64 {
		return errors.New("-source-sha256 must contain 64 characters")
	}

	return nil
}

func validateOptionalDate(name string, value string) error {
	if strings.TrimSpace(value) == "" {
		return nil
	}

	if _, err := time.Parse("2006-01-02", value); err != nil {
		return fmt.Errorf(
			"-%s must use YYYY-MM-DD: %w",
			name,
			err,
		)
	}

	return nil
}
