package repositories

import (
	"context"
	"encoding/json"
	"fmt"

	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"

	"github.com/jackc/pgx/v5/pgxpool"
)

// MapSearchRepository reads only approved GIS data, through fixed SQLc queries.
// The service owns the search policy, provider calls and request validation.
type MapSearchRepository struct {
	q *dbgen.Queries
}

func NewSQLCMapSearchRepository(pool *pgxpool.Pool) *MapSearchRepository {
	return &MapSearchRepository{q: dbgen.New(pool)}
}

// Scope validates both the boundary version and the requested area's polygon.
// Keep pgx.ErrNoRows unchanged for the service's not-found handling.
func (r *MapSearchRepository) Scope(ctx context.Context, boundary string, areaID int64) (domains.MapSearchScope, error) {
	var scope domains.MapSearchScope
	row, err := r.q.GetMapSearchScope(ctx, dbgen.GetMapSearchScopeParams{
		BoundaryCode: boundary,
		AreaID: areaID,
	})
	if err != nil {
		return scope, err
	}
	if err := json.Unmarshal([]byte(row), &scope); err != nil {
		return domains.MapSearchScope{}, fmt.Errorf("decode map search scope: %w", err)
	}
	return scope, nil
}

// Suggestions returns small metadata only; geometry is resolved when selected.
func (r *MapSearchRepository) Suggestions(ctx context.Context, boundary string, areaID int64, q string) ([]domains.MapSearchSuggestion, error) {
	rows, err := r.q.ListMapSearchAreas(ctx, dbgen.ListMapSearchAreasParams{
		BoundaryCode: boundary,
		AreaID: areaID,
		SearchText: q,
	})
	if err != nil {
		return nil, err
	}
	items := make([]domains.MapSearchSuggestion, 0, len(rows))
	for _, row := range rows {
		var item domains.MapSearchSuggestion
		if err := json.Unmarshal([]byte(row), &item); err != nil {
			return nil, fmt.Errorf("decode map search suggestion: %w", err)
		}
		items = append(items, item)
	}
	return items, nil
}

// ResolveArea returns geometry only if target belongs to the same boundary
// version and is in the requested scope.
func (r *MapSearchRepository) ResolveArea(ctx context.Context, boundary string, areaID, targetID int64) (domains.MapSearchResult, error) {
	var result domains.MapSearchResult
	row, err := r.q.ResolveMapSearchArea(ctx, dbgen.ResolveMapSearchAreaParams{
		BoundaryCode: boundary,
		AreaID: areaID,
		TargetAreaID: targetID,
	})
	if err != nil {
		return result, err
	}
	if err := json.Unmarshal([]byte(row), &result); err != nil {
		return domains.MapSearchResult{}, fmt.Errorf("decode resolved map area: %w", err)
	}
	return result, nil
}

// CoversPoint executes the authoritative PostGIS boundary check. The provider
// may rank results near a focus, but ranking is not a geographical guarantee.
func (r *MapSearchRepository) CoversPoint(ctx context.Context, boundary string, areaID int64, lon, lat float64) (bool, error) {
	return r.q.MapSearchScopeCoversPoint(ctx, dbgen.MapSearchScopeCoversPointParams{
		BoundaryCode: boundary,
		AreaID: areaID,
		Lon: lon,
		Lat: lat,
	})
}
