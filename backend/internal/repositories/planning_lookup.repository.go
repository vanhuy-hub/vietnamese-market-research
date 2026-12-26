package repositories

import (
	"context"
	"encoding/json"
	"fmt"

	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PlanningLookupRepository struct {
	q *dbgen.Queries
}

func NewSQLCPlanningLookupRepository(pool *pgxpool.Pool) *PlanningLookupRepository {
	return &PlanningLookupRepository{q: dbgen.New(pool)}
}

func (r *PlanningLookupRepository) PointInDanang(ctx context.Context, lon, lat float64) (bool, error) {
	return r.q.PlanningLookupPointInDanang(ctx, dbgen.PlanningLookupPointInDanangParams{
		Lon: lon, Lat: lat,
	})
}

func (r *PlanningLookupRepository) Layers(ctx context.Context) ([]domains.PlanningLookupLayer, error) {
	rows, err := r.q.ListPlanningLookupLayers(ctx)
	if err != nil {
		return nil, err
	}
	return decodePlanningLookupRows[domains.PlanningLookupLayer](rows)
}

func (r *PlanningLookupRepository) PointFeatures(ctx context.Context, runID int64, lon, lat float64, limit int32) ([]domains.PlanningLookupFeature, error) {
	rows, err := r.q.ListPlanningLookupPointFeatures(ctx, dbgen.ListPlanningLookupPointFeaturesParams{
		RunID: runID, Lon: lon, Lat: lat, ResultLimit: limit,
	})
	if err != nil {
		return nil, err
	}
	return decodePlanningLookupRows[domains.PlanningLookupFeature](rows)
}

func decodePlanningLookupRows[T any](rows []string) ([]T, error) {
	items := make([]T, 0, len(rows))
	for _, row := range rows {
		var item T
		if err := json.Unmarshal([]byte(row), &item); err != nil {
			return nil, fmt.Errorf("decode planning lookup record: %w", err)
		}
		items = append(items, item)
	}
	return items, nil
}
