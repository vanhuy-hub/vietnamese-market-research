package repositories

import (
    "app/internal/domains"
    dbgen "app/internal/platform/database/sqlc"
    "context"
    "errors"
    "fmt"
    "time"

    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgxpool"
)

type EnterpriseRepository struct {
    queries *dbgen.Queries
}

func NewSQLCEnterpriseRepository(pool *pgxpool.Pool) *EnterpriseRepository {
    return &EnterpriseRepository{queries: dbgen.New(pool)}
}

func (r *EnterpriseRepository) ValidateArea(ctx context.Context, areaID int64, boundaryCode string) error {
    _, err := r.queries.GetEnterpriseDirectoryArea(ctx, dbgen.GetEnterpriseDirectoryAreaParams{
        AreaID: areaID, BoundaryCode: boundaryCode,
    })
    if errors.Is(err, pgx.ErrNoRows) {
        return domains.ErrEnterpriseAreaNotFound
    }
    return err
}

func (r *EnterpriseRepository) ListLocations(ctx context.Context, areaID int64, boundaryCode string, limit int32) ([]domains.EnterpriseLocation, error) {
    rows, err := r.queries.ListEnterpriseDirectoryLocations(ctx, dbgen.ListEnterpriseDirectoryLocationsParams{
        AreaID: areaID, BoundaryCode: boundaryCode, ResultLimit: limit,
    })
    if err != nil {
        return nil, fmt.Errorf("list enterprise locations: %w", err)
    }
    items := make([]domains.EnterpriseLocation, 0, len(rows))
    for _, row := range rows {
        items = append(items, domains.EnterpriseLocation{
			EnterpriseID: row.EnterpriseID,
			LocationID: row.LocationID,
			Name: row.Name,
			TaxCode: row.TaxCode,
			IndustryCode: row.IndustryCode,
			IndustryName: row.IndustryName,
			IndustryGroup: row.IndustryGroup,
			EnterpriseStatus: row.EnterpriseStatus,
			Address: row.Address,
			LocationType: row.LocationType,
			WardID: row.WardID,
			WardCode: row.WardCode,
			WardName: row.WardName,
			Longitude: row.Longitude,
			Latitude: row.Latitude,
			LocationAccuracy: row.LocationAccuracy,
			VerificationStatus: row.VerificationStatus,
			LocationSource: row.LocationSource,
			Source: row.Source,
			Sources: row.Sources,
			SourceLabels: row.SourceLabels,
			GeocodedAt: row.GeocodedAt.Time.Format(time.RFC3339),
			ProductionStartYear: row.ProductionStartYear,
			EmployeesRaw: row.EmployeesRaw,
			SiteAreaRaw: row.SiteAreaRaw,
			Website: row.Website,
        })
    }
    return items, nil
}
