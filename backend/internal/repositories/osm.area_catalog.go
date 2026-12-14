package repositories

import (
	"context"

	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"
)

func (repository *OSMRepository) ListAreaOSMFeatures(ctx context.Context, input domains.AreaOSMFeatureFilter) (domains.AreaOSMFeatureList,error) {
	rows,err:=repository.querier.ListAssistantOSMFeaturesByArea(ctx,dbgen.ListAssistantOSMFeaturesByAreaParams{
		BoundarySetID:input.BoundarySetID, AreaID:input.AreaID, FeatureTypes:input.FeatureTypes,
		OsmTypeRules:domains.OSMTypeRulesJSON(), SearchName:input.SearchName, NamedOnly:input.NamedOnly, PageSize:input.Limit, PageOffset:input.Offset,
	})
	if err!=nil {return domains.AreaOSMFeatureList{},err}
	out:=domains.AreaOSMFeatureList{Features:make([]domains.OSMFeature,0,len(rows))}
	for _,row:=range rows {
		out.Total=row.TotalCount
		out.Features=append(out.Features,domains.OSMFeature{
			ID:row.ID, OSMType:row.OsmType, OSMID:row.OsmID, FeatureType:row.FeatureType,
			Subtype:row.Subtype, Name:row.Name, SourceSnapshot:row.SourceSnapshot,
		})
	}
	return out,nil
}

func (repository *OSMRepository) ListOSMFeatureWards(ctx context.Context,boundaryID,areaID,featureID int64)([]domains.AreaOSMWard,error){
	rows,err:=repository.querier.ListAssistantOSMFeatureWards(ctx,dbgen.ListAssistantOSMFeatureWardsParams{BoundarySetID:boundaryID,AreaID:areaID,FeatureID:featureID})
	if err!=nil{return nil,err}
	out:=make([]domains.AreaOSMWard,0,len(rows))
	for _,row:=range rows{out=append(out,domains.AreaOSMWard{ID:row.ID,FullName:row.FullName})}
	return out,nil
}

func (repository *OSMRepository) ContainsOSMFeature(ctx context.Context,boundaryID,areaID,featureID int64)(bool,error){
	return repository.querier.AssistantOSMFeatureInArea(ctx,dbgen.AssistantOSMFeatureInAreaParams{
		BoundarySetID:boundaryID,AreaID:areaID,FeatureID:featureID,
	})
}
