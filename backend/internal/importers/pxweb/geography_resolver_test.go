package pxweb

import "testing"

func TestGeographyResolutionBlockingErrorAllowsCleanReport(
	t *testing.T,
) {
	t.Parallel()

	report := GeographyResolutionReport{
		UnclassifiedDatasets:  0,
		AmbiguousObservations: 0,
		UnmappedObservations:  0,
	}

	if err := geographyResolutionBlockingError(report); err != nil {
		t.Fatalf("expected clean report, got error: %v", err)
	}
}

func TestGeographyResolutionBlockingErrorRejectsUnmappedRows(
	t *testing.T,
) {
	t.Parallel()

	report := GeographyResolutionReport{
		UnmappedObservations: 12,
	}

	if err := geographyResolutionBlockingError(report); err == nil {
		t.Fatal("expected unmapped observations to block apply")
	}
}

func TestGeographyResolutionBlockingErrorRejectsAmbiguity(
	t *testing.T,
) {
	t.Parallel()

	report := GeographyResolutionReport{
		AmbiguousObservations: 3,
	}

	if err := geographyResolutionBlockingError(report); err == nil {
		t.Fatal("expected ambiguous observations to block apply")
	}
}
