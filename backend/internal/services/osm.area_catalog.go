package services

import (
	"context"
	"errors"
	"strings"

	"app/internal/domains"
)

type areaOSMCatalogRepository interface {
	ListAreaOSMFeatures(context.Context,domains.AreaOSMFeatureFilter)(domains.AreaOSMFeatureList,error)
	ContainsOSMFeature(context.Context,int64,int64,int64)(bool,error)
	ListOSMFeatureWards(context.Context,int64,int64,int64)([]domains.AreaOSMWard,error)
}

func (service *OSMService) ListAreaOSMFeatures(ctx context.Context,boundary string,input domains.AreaOSMFeatureFilter)(domains.AreaOSMFeatureList,error){
	if input.Limit<1 || input.Limit>20 || input.Offset<0 || len(input.FeatureTypes)==0 ||
		len(input.FeatureTypes)>20 || len([]rune(input.SearchName))>120 {
		return domains.AreaOSMFeatureList{},osmValidationError("features","Điều kiện liệt kê bản đồ không hợp lệ")
	}
	id,err:=service.resolveBoundarySet(ctx,boundary)
	if err!=nil {return domains.AreaOSMFeatureList{},err}
	if _,err=service.resolveAdminArea(ctx,id,input.AreaID,true);err!=nil{return domains.AreaOSMFeatureList{},err}
	repo,ok:=service.repository.(areaOSMCatalogRepository)
	if !ok{return domains.AreaOSMFeatureList{},errors.New("area OSM catalog unavailable")}
	input.BoundarySetID=id
	input.SearchName=strings.TrimSpace(input.SearchName)
	return repo.ListAreaOSMFeatures(ctx,input)
}

func (service *OSMService) ListOSMFeatureWards(ctx context.Context,boundary string,areaID,featureID int64)([]domains.AreaOSMWard,error){
	id,err:=service.resolveBoundarySet(ctx,boundary)
	if err!=nil{return nil,err}
	repo,ok:=service.repository.(areaOSMCatalogRepository)
	if !ok{return nil,errors.New("area OSM catalog unavailable")}
	return repo.ListOSMFeatureWards(ctx,id,areaID,featureID)
}

func (service *OSMService) GetAreaOSMFeature(ctx context.Context,boundary string,areaID,featureID int64)(domains.OSMFeatureDetail,error){
	id,err:=service.resolveBoundarySet(ctx,boundary)
	if err!=nil {return domains.OSMFeatureDetail{},err}
	repo,ok:=service.repository.(areaOSMCatalogRepository)
	if !ok{return domains.OSMFeatureDetail{},errors.New("area OSM catalog unavailable")}
	found,err:=repo.ContainsOSMFeature(ctx,id,areaID,featureID)
	if err!=nil {return domains.OSMFeatureDetail{},err}
	if !found{return domains.OSMFeatureDetail{},domains.ErrOSMFeatureNotFound}
	return service.GetFeatureByID(ctx,featureID)
}
