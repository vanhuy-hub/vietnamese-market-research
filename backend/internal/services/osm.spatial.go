package services

import (
	"context"
	"errors"
	"math"
	"strings"

	"app/internal/domains"
)

type osmSpatialRepository interface {
	SearchNamedOSM(context.Context,int64,int64,string,[]string)([]domains.OSMFeature,error)
	OSMGeometry(context.Context,int64,int64,int64)(domains.OSMSpatialGeometry,error)
	NearbyOSM(context.Context,int64,domains.OSMSpatialAnchor,[]string,float64,int32)(domains.OSMSpatialResults,error)
	DistanceToOSM(context.Context,int64,domains.OSMSpatialAnchor,int64)(domains.OSMSpatialDistance,error)
	RankOSM(context.Context,int64,int64,string,int32)(domains.OSMSpatialResults,error)
}

func (s *OSMService) spatialScope(ctx context.Context, boundary string, areaID int64) (osmSpatialRepository,int64,error) {
	repo,ok:=s.repository.(osmSpatialRepository)
	if !ok {return nil,0,errors.New("spatial OSM reader unavailable")}
	boundaryID,err:=s.resolveBoundarySet(ctx,boundary)
	if err!=nil{return nil,0,err}
	if areaID!=0 {
		if _,err=s.resolveAdminArea(ctx,boundaryID,areaID,true);err!=nil{return nil,0,err}
	}
	return repo,boundaryID,nil
}

func spatialTypesValid(types []string) bool { return len(types)>0 && len(types)<=18 }
func spatialAnchorValid(a domains.OSMSpatialAnchor) bool { return a.AreaID>0 && a.FeatureID==0 || a.FeatureID>0 && a.AreaID==0 }

func (s *OSMService) SearchNamedOSM(ctx context.Context, boundary string, areaID int64, name string, types []string) ([]domains.OSMFeature,error) {
	name=strings.TrimSpace(name)
	if n:=len([]rune(name));n<2 || n>120 || !spatialTypesValid(types) {
		return nil,osmValidationError("feature_name","Cần tên OSM cụ thể và loại đối tượng hợp lệ")
	}
	repo,id,err:=s.spatialScope(ctx,boundary,areaID)
	if err!=nil{return nil,err}
	return repo.SearchNamedOSM(ctx,id,areaID,name,types)
}

func (s *OSMService) OSMGeometry(ctx context.Context, boundary string, areaID, featureID int64) (domains.OSMSpatialGeometry,error) {
	if featureID<=0{return domains.OSMSpatialGeometry{},domains.ErrOSMFeatureNotFound}
	repo,id,err:=s.spatialScope(ctx,boundary,areaID)
	if err!=nil{return domains.OSMSpatialGeometry{},err}
	return repo.OSMGeometry(ctx,id,areaID,featureID)
}

func (s *OSMService) NearbyOSM(ctx context.Context,boundary string,anchor domains.OSMSpatialAnchor,types []string,metres float64,limit int32)(domains.OSMSpatialResults,error){
	if !spatialAnchorValid(anchor)||!spatialTypesValid(types)||math.IsNaN(metres)||metres<1||metres>100000||limit<1||limit>20{
		return domains.OSMSpatialResults{},osmValidationError("nearby","Bán kính phải từ 1 m đến 100 km; tối đa 20 kết quả")
	}
	repo,id,err:=s.spatialScope(ctx,boundary,anchor.AreaID)
	if err!=nil{return domains.OSMSpatialResults{},err}
	return repo.NearbyOSM(ctx,id,anchor,types,metres,limit)
}

func (s *OSMService) DistanceToOSM(ctx context.Context,boundary string,anchor domains.OSMSpatialAnchor,targetID int64)(domains.OSMSpatialDistance,error){
	if !spatialAnchorValid(anchor)||targetID<=0||targetID==anchor.FeatureID {
		return domains.OSMSpatialDistance{},osmValidationError("distance","Chọn hai địa điểm khác nhau")
	}
	repo,id,err:=s.spatialScope(ctx,boundary,anchor.AreaID)
	if err!=nil{return domains.OSMSpatialDistance{},err}
	return repo.DistanceToOSM(ctx,id,anchor,targetID)
}

func (s *OSMService) RankOSM(ctx context.Context,boundary string,areaID int64,metric string,limit int32)(domains.OSMSpatialResults,error){
	if areaID<=0||(metric!="elevation"&&metric!="area")||limit<1||limit>20{
		return domains.OSMSpatialResults{},osmValidationError("spatial_rank","Chọn địa bàn, thước đo và tối đa 20 kết quả")
	}
	repo,id,err:=s.spatialScope(ctx,boundary,areaID)
	if err!=nil{return domains.OSMSpatialResults{},err}
	return repo.RankOSM(ctx,id,areaID,metric,limit)
}
