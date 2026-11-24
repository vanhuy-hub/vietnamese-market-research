package pxweb

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ImportAll discover, validate và import toàn bộ manifest.
//
// Mỗi dataset được import bằng transaction riêng trong
// importValidatedDataset. Một dataset lỗi không rollback các dataset
// đã hoàn thành trước đó.
func ImportAll(
	ctx context.Context,
	pool *pgxpool.Pool,
	dataDir string,
) (FullImportReport, error) {
	manifestPaths, err := DiscoverManifestPaths(dataDir)
	if err != nil {
		return FullImportReport{}, err
	}

	report := FullImportReport{
		TablesDiscovered: len(manifestPaths),
		Failures:         make([]ImportFailure, 0),
	}

	for _, manifestPath := range manifestPaths {
		if err := ctx.Err(); err != nil {
			return report, fmt.Errorf(
				"full import interrupted: %w",
				err,
			)
		}

		dataset := validateDataset(manifestPath)

		if dataset.Err != nil {
			report.Failed++
			report.Failures = append(
				report.Failures,
				ImportFailure{
					ManifestPath: manifestPath,
					Database:     dataset.Manifest.Database,
					Table:        dataset.Manifest.Table,
					Err:          dataset.Err,
				},
			)
			continue
		}

		report.ObservationsExpected += dataset.ActualRows

		if dataset.HasGeography {
			report.GeographyTables++
		} else {
			report.NonGeographyTables++
		}

		result, err := importValidatedDataset(
			ctx,
			pool,
			dataset,
		)
		if err != nil {
			report.Failed++
			report.Failures = append(
				report.Failures,
				ImportFailure{
					ManifestPath: manifestPath,
					Database:     dataset.Manifest.Database,
					Table:        dataset.Manifest.Table,
					Err:          err,
				},
			)
			continue
		}

		if result.Skipped {
			report.Skipped++
			continue
		}

		report.Imported++
		report.ObservationsInserted += result.InsertedRows
	}

	return report, nil
}
