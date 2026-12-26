package repositories

import (
	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PlanningRepository struct { q *dbgen.Queries }

func NewSQLCPlanningRepository(pool *pgxpool.Pool) *PlanningRepository {
	return &PlanningRepository{q: dbgen.New(pool)}
}

func (r *PlanningRepository) ValidateArea(ctx context.Context, areaID int64) error {
	_, err := r.q.GetPlanningMapArea(ctx, areaID)
	return err
}

func planningJSON(rows []string) ([]json.RawMessage, error) {
	result := make([]json.RawMessage, 0, len(rows))
	for _, row := range rows {
		if !json.Valid([]byte(row)) { return nil, fmt.Errorf("invalid planning JSON") }
		result = append(result, json.RawMessage(row))
	}
	return result, nil
}

func (r *PlanningRepository) Layers(ctx context.Context) ([]json.RawMessage, error) {
	rows, err := r.q.ListPlanningMapLayers(ctx)
	if err != nil { return nil, err }
	return planningJSON(rows)
}

func (r *PlanningRepository) RunLayer(ctx context.Context, runID int64) (int16, error) {
	return r.q.GetPlanningMapRunLayer(ctx, runID)
}

func (r *PlanningRepository) Features(ctx context.Context, f domains.PlanningMapFilter) ([]json.RawMessage, error) {
	rows, err := r.q.ListPlanningMapFeatures(ctx, dbgen.ListPlanningMapFeaturesParams{
		AreaID: f.AreaID, RunID: f.RunID, Tolerance: f.Tolerance, ResultLimit: f.Limit,
		MinLng: f.BBox.MinLongitude, MinLat: f.BBox.MinLatitude,
		MaxLng: f.BBox.MaxLongitude, MaxLat: f.BBox.MaxLatitude,
	})
	if err != nil { return nil, err }
	return planningJSON(rows)
}

func (r *PlanningRepository) Feature(ctx context.Context, areaID, runID, featureID int64) (json.RawMessage, error) {
	row, err := r.q.GetPlanningMapFeature(ctx, dbgen.GetPlanningMapFeatureParams{
		AreaID: areaID, RunID: runID, FeatureID: featureID,
	})
	if err != nil { return nil, err }
	return json.RawMessage(row), nil
}

// Coverage returns SQLc-computed statistics for the whole area and one source run.
func (r *PlanningRepository) Coverage(ctx context.Context, areaID, runID int64) (json.RawMessage, error) {
	row, err := r.q.GetPlanningCoverage(ctx, dbgen.GetPlanningCoverageParams{AreaID: areaID, RunID: runID})
	if err != nil { return nil, err }
	if !json.Valid([]byte(row)) { return nil, fmt.Errorf("invalid planning coverage JSON") }
	return json.RawMessage(row), nil
}
