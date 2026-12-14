package tools

import (
	"context"

	"app/internal/domains"
)

// OSMSpatialTool provides local, straight-line and named-feature operations
// separately from the administrative membership catalog.
type OSMSpatialReader interface {
	SearchNamedOSM(context.Context,string,int64,string,[]string)([]domains.OSMFeature,error)
	GetFeatureByID(context.Context,int64)(domains.OSMFeatureDetail,error)
	OSMGeometry(context.Context,string,int64,int64)(domains.OSMSpatialGeometry,error)
	NearbyOSM(context.Context,string,domains.OSMSpatialAnchor,[]string,float64,int32)(domains.OSMSpatialResults,error)
	DistanceToOSM(context.Context,string,domains.OSMSpatialAnchor,int64)(domains.OSMSpatialDistance,error)
	RankOSM(context.Context,string,int64,string,int32)(domains.OSMSpatialResults,error)
}

type OSMSpatialTool struct { Reader OSMSpatialReader }
