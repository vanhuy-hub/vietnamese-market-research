package tools

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"app/internal/domains"
)

func TestAreaAccessibilityScopedCells(t *testing.T) {
	reader:=AreaAccessibilityTool{
		GetArea:func(_ context.Context,boundary string,id int64)(domains.AdminAreaDetail,error){
			area:=domains.AdminAreaDetail{ID:id,Code:"20209",FullName:"Phường thử",AdminLevel:3,BoundaryCode:boundary,
				Geometry:json.RawMessage(`{"type":"Polygon","coordinates":[[[108,16],[109,16],[109,17],[108,16]]]}`)}
			if id==3 {area.Geometry=nil}
			return area,nil
		},
		Nearby:func(_ context.Context,boundary string,anchor domains.OSMSpatialAnchor,types []string,radius float64,limit int32)(domains.OSMSpatialResults,error){
			if boundary!="vn_admin_2025_34" || radius!=5000 || limit!=1 || len(types)!=1 {
				return domains.OSMSpatialResults{},errors.New("wrong query")
			}
			if anchor.AreaID==2 {return domains.OSMSpatialResults{},nil}
			if types[0]=="hospital" {return domains.OSMSpatialResults{},errors.New("query failed")}
			return domains.OSMSpatialResults{Total:4,Items:[]domains.OSMSpatialItem{
				{Measure:123.45,OSMFeature:domains.OSMFeature{ID:7,OSMID:88,OSMType:"n",FeatureType:types[0],SourceSnapshot:"vietnam-261201"}},
			}},nil
		},
	}
	out,err:=reader.Execute(context.Background(),AreaAccessibilityInput{AreaIDs:[]int64{1,2,3},FeatureTypes:[]string{"port","hospital"}})
	if err!=nil || out.Status!="partial" || !out.RadiusDefaulted || len(out.Cells)!=6 {t.Fatalf("%+v %v",out,err)}
	for i,want:=range []string{"found","query_error","no_match_in_radius","no_match_in_radius","no_geometry","no_geometry"} {
		if out.Cells[i].Status!=want {t.Errorf("cell %d: %+v",i,out.Cells[i])}
		if want!="found" && (out.Cells[i].Nearest!=nil || out.Cells[i].MatchCount!=nil) {t.Errorf("unknown cell emitted count/nearest")}
	}
	if out.Cells[0].Nearest==nil || out.Cells[0].Nearest.Measure!=123.45 || out.Cells[0].MatchCount==nil || *out.Cells[0].MatchCount!=4 {t.Fatal("missing distance/count")}
}

func TestAreaAccessibilityBounds(t *testing.T) {
	tool:=AreaAccessibilityTool{}
	for _,in:=range []AreaAccessibilityInput{
		{AreaIDs:[]int64{1,1},FeatureTypes:[]string{"port"}},
		{AreaIDs:[]int64{1},FeatureTypes:[]string{"port","port"}},
		{AreaIDs:[]int64{1},FeatureTypes:[]string{"fake"}},
		{AreaIDs:[]int64{1},FeatureTypes:[]string{"port"},RadiusM:25001},
		{AreaIDs:[]int64{1,2,3,4},FeatureTypes:[]string{"port","airport","hospital"}},
		{AreaIDs:[]int64{1},FeatureTypes:[]string{"port"},BoundaryCode:"vn_admin_pre_2025_63"},
	} {
		if _,err:=tool.Execute(context.Background(),in);err==nil {t.Fatalf("invalid input accepted: %+v",in)}
	}
}
