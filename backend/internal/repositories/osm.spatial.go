package repositories

import (
	"context"
	"errors"
	
	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"

	"github.com/jackc/pgx/v5"
)

func osmSpatialFeature(id, osmID int64, osmType, kind, subtype, name, snapshot string) domains.OSMFeature {
	return domains.OSMFeature{ID:id, OSMID:osmID, OSMType:osmType, FeatureType:kind, Subtype:subtype, Name:name, SourceSnapshot:snapshot}
}

func (r *OSMRepository) SearchNamedOSM(ctx context.Context, boundaryID, areaID int64, name string, types []string) ([]domains.OSMFeature, error) {
	rows, err := r.querier.SearchAssistantNamedOSM(ctx, dbgen.SearchAssistantNamedOSMParams{
		BoundarySetID:boundaryID, AreaID:areaID, SearchName:name, FeatureTypes:types, OsmTypeRules:domains.OSMTypeRulesJSON(),
	})
	if err != nil { return nil, err }
	features := make([]domains.OSMFeature, 0, len(rows))
	for _, row := range rows {
		features = append(features, osmSpatialFeature(row.ID, row.OsmID, row.OsmType, row.FeatureType, row.Subtype, row.Name, row.SourceSnapshot))
	}
	return features, nil
}

func (r *OSMRepository) OSMGeometry(ctx context.Context, boundaryID, areaID, featureID int64) (domains.OSMSpatialGeometry, error) {
	row, err := r.querier.GetAssistantOSMGeometry(ctx, dbgen.GetAssistantOSMGeometryParams{
		BoundarySetID:boundaryID, AreaID:areaID, FeatureID:featureID,
	})
	if errors.Is(err, pgx.ErrNoRows) { return domains.OSMSpatialGeometry{}, domains.ErrOSMFeatureNotFound }
	return domains.OSMSpatialGeometry{Longitude:row.Longitude, Latitude:row.Latitude, AreaKM2:row.AreaKm2,
		IntersectionAreaKM2:row.IntersectionAreaKm2, HasMembership:row.HasMembership}, err
}

func (r *OSMRepository) NearbyOSM(ctx context.Context, boundaryID int64, anchor domains.OSMSpatialAnchor, types []string, metres float64, limit int32) (domains.OSMSpatialResults, error) {
	rows, err := r.querier.ListAssistantNearbyOSM(ctx, dbgen.ListAssistantNearbyOSMParams{
		BoundarySetID:boundaryID, AnchorAreaID:anchor.AreaID, AnchorFeatureID:anchor.FeatureID, FeatureTypes:types,
		OsmTypeRules:domains.OSMTypeRulesJSON(), RadiusMetres:metres, ResultLimit:limit,
	})
	if err != nil { return domains.OSMSpatialResults{},err }
	out:=domains.OSMSpatialResults{}
	for _,row:=range rows {
		out.Total=row.TotalCount
		out.Items=append(out.Items,domains.OSMSpatialItem{OSMFeature:osmSpatialFeature(row.ID,row.OsmID,row.OsmType,row.FeatureType,row.Subtype,row.Name,row.SourceSnapshot),Measure:row.Metres})
	}
	return out,nil
}

func (r *OSMRepository) DistanceToOSM(ctx context.Context, boundaryID int64, anchor domains.OSMSpatialAnchor, targetID int64) (domains.OSMSpatialDistance, error) {
	row, err := r.querier.GetAssistantOSMDistance(ctx,dbgen.GetAssistantOSMDistanceParams{
		BoundarySetID:boundaryID,AnchorAreaID:anchor.AreaID,AnchorFeatureID:anchor.FeatureID,TargetFeatureID:targetID,
	})
	if errors.Is(err,pgx.ErrNoRows) { return domains.OSMSpatialDistance{},domains.ErrOSMFeatureNotFound }
	return domains.OSMSpatialDistance{NearestMetres:row.NearestMetres,RepresentativeMetres:row.RepresentativeMetres},err
}

func (r *OSMRepository) RankOSM(ctx context.Context, boundaryID, areaID int64, metric string, limit int32) (domains.OSMSpatialResults, error) {
	rows, err:=r.querier.ListAssistantOSMSpatialRank(ctx,dbgen.ListAssistantOSMSpatialRankParams{
		BoundarySetID:boundaryID, AreaID:areaID, Metric:metric, ResultLimit:limit,
	})
	if err!=nil {return domains.OSMSpatialResults{},err}
	out:=domains.OSMSpatialResults{}
	for _,row:=range rows {
		out.Total,out.Measured=row.TotalCount,row.MeasuredCount
		out.Items=append(out.Items,domains.OSMSpatialItem{OSMFeature:osmSpatialFeature(row.ID,row.OsmID,row.OsmType,row.FeatureType,row.Subtype,row.Name,row.SourceSnapshot),Measure:row.Measure})
	}
	return out,nil
}
