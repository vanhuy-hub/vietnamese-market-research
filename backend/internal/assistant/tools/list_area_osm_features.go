package tools

import (
	"context"

	"app/internal/domains"
)

type AreaOSMFeatureReader interface {
	ListAreaOSMFeatures(context.Context,string,domains.AreaOSMFeatureFilter)(domains.AreaOSMFeatureList,error)
	GetAreaOSMFeature(context.Context,string,int64,int64)(domains.OSMFeatureDetail,error)
	ListOSMFeatureWards(context.Context,string,int64,int64)([]domains.AreaOSMWard,error)
}

type ListAreaOSMFeaturesTool struct { Reader AreaOSMFeatureReader }

func (t ListAreaOSMFeaturesTool) Execute(ctx context.Context,boundary string,input domains.AreaOSMFeatureFilter)(domains.AreaOSMFeatureList,error){
	return t.Reader.ListAreaOSMFeatures(ctx,boundary,input)
}

func(t ListAreaOSMFeaturesTool) Wards(ctx context.Context,boundary string,areaID,featureID int64)([]domains.AreaOSMWard,error){
	return t.Reader.ListOSMFeatureWards(ctx,boundary,areaID,featureID)
}

func (t ListAreaOSMFeaturesTool) Detail(ctx context.Context,boundary string,areaID,featureID int64)(domains.OSMFeatureDetail,error){
	return t.Reader.GetAreaOSMFeature(ctx,boundary,areaID,featureID)
}
