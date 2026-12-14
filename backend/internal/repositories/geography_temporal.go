package repositories

import (
	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (repository *GeographyRepository) ReadBoundaryCoverage(ctx context.Context, id int64, level int16) (domains.BoundaryCoverage, error) {
	row, err := repository.querier.GetGeographyBoundaryCoverage(ctx, dbgen.GetGeographyBoundaryCoverageParams{BoundarySetID: id, AdminLevel: level})
	if err != nil {
		return domains.BoundaryCoverage{}, err
	}
	code, err := repository.querier.GetTemporalBoundaryCode(ctx, id)
	if err != nil {
		return domains.BoundaryCoverage{}, err
	}
	return domains.BoundaryCoverage{BoundaryCode: code, AdminLevel: level, AreaCount: row.AreaCount, PolygonCount: row.PolygonCount, OSMLinkedAreaCount: row.OsmLinkedAreaCount}, nil
}

func (repository *GeographyRepository) ReadOSMProjection(ctx context.Context, id int64) (domains.OSMProjection, error) {
	code, err := repository.querier.GetTemporalBoundaryCode(ctx, id)
	if err != nil {
		return domains.OSMProjection{}, err
	}
	out := domains.OSMProjection{BoundaryCode: code}
	row, err := repository.querier.GetOSMCurrentBoundaryProjection(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return domains.OSMProjection{}, err
	}
	out.Available = true
	out.LinkedAdminLevels = row.LinkedAdminLevels
	out.ProvinceLinkCount = row.ProvinceLinkCount
	out.WardLinkCount = row.WardLinkCount
	out.SourceSnapshot = row.SourceSnapshot
	if row.ObservedOn.Valid {
		out.ObservedAt = row.ObservedOn.Time.Format(time.DateOnly)
	}
	return out, nil
}

func (repository *GeographyRepository) ListOSMSnapshots(ctx context.Context) ([]domains.OSMSnapshotInfo, error) {
	rows, err := repository.querier.ListOSMArchiveSnapshots(ctx, 30)
	if err != nil {
		return nil, err
	}
	result := make([]domains.OSMSnapshotInfo, 0, len(rows))
	for _, row := range rows {
		if row.ObservedOn.Valid {
			result = append(result, domains.OSMSnapshotInfo{ID: row.ID, ObservedAt: row.ObservedOn.Time.Format(time.DateOnly), SourceName: row.SourceSnapshot})
		}
	}
	return result, nil
}

func (repository *GeographyRepository) ReadHistoricalOSM(ctx context.Context, boundaryID, areaID int64, dataAsOf string, snapshotID int64, types []string) (domains.HistoricalOSMList, error) {
	var checkedDate time.Time
	if dataAsOf != "" {
		parsed, err := time.Parse(time.DateOnly, dataAsOf)
		if err != nil {
			return domains.HistoricalOSMList{}, err
		}
		checkedDate = parsed
	}
	var out domains.HistoricalOSMList
	var err error
	out.HasPolygon, err = repository.querier.HistoricalOSMAreaHasPolygon(ctx, dbgen.HistoricalOSMAreaHasPolygonParams{AreaID: areaID, BoundarySetID: boundaryID})
	if err != nil || !out.HasPolygon {
		return out, err
	}

	if snapshotID > 0 {
		row, getErr := repository.querier.GetOSMArchiveSnapshot(ctx, snapshotID)
		if errors.Is(getErr, pgx.ErrNoRows) {
			return out, nil
		}
		if getErr != nil {
			return out, getErr
		}
		if !row.ObservedOn.Valid || (!checkedDate.IsZero() && row.ObservedOn.Time.After(checkedDate)) {
			return out, nil
		}
		out.SnapshotID, out.SourceName, out.ObservedAt = row.ID, row.SourceSnapshot, row.ObservedOn.Time.Format(time.DateOnly)
	} else {
		row, getErr := repository.querier.ResolveOSMArchiveSnapshot(ctx, pgtype.Date{Time: checkedDate, Valid: true})
		if errors.Is(getErr, pgx.ErrNoRows) {
			return out, nil
		}
		if getErr != nil {
			return out, getErr
		}
		out.SnapshotID, out.SourceName, out.ObservedAt = row.ID, row.SourceSnapshot, row.ObservedOn.Time.Format(time.DateOnly)
	}
	out.Available = true
	const limit = 12
	rows, err := repository.querier.ListOSMArchiveFeaturesInArea(ctx, dbgen.ListOSMArchiveFeaturesInAreaParams{
		BoundarySetID: boundaryID, AreaID: areaID, SnapshotID: out.SnapshotID, FeatureTypes: types,
		OsmTypeRules: domains.OSMTypeRulesJSON(), ResultLimit: limit + 1,
	})
	if err != nil {
		return domains.HistoricalOSMList{}, err
	}
	if len(rows) > limit {
		rows, out.Truncated = rows[:limit], true
	}
	out.Features = make([]domains.HistoricalOSMFeature, 0, len(rows))
	for _, row := range rows {
		out.Features = append(out.Features, domains.HistoricalOSMFeature{OSMType: row.OsmType, OSMID: row.OsmID, FeatureType: row.FeatureType, Subtype: row.Subtype, Name: row.Name})
	}
	return out, nil
}
