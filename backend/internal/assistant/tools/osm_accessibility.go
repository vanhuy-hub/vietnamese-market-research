package tools

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"time"

	"app/internal/domains"
)

type AreaAccessibilityInput struct {
	AreaIDs []int64 `json:"area_ids" jsonschema:"Một đến bốn ID địa bàn cùng cấp từ resolve_admin_area; không tự đoán."`
	FeatureTypes []string `json:"feature_types" jsonschema:"Một đến ba mã OSM: port, airport, railway_station, industrial_area, hospital, university, education, major_road, local_road."`
	BoundaryCode string `json:"boundary_code,omitempty" jsonschema:"Chỉ bộ địa giới hiện tại vn_admin_2025_34."`
	RadiusM float64 `json:"radius_m,omitempty" jsonschema:"Bán kính đường chim bay từ điểm đại diện, 1–25000m; bỏ trống mặc định 5000m."`
}

type AreaAccessibilityCell struct {
	AreaID int64 `json:"area_id"`
	AreaCode string `json:"area_code,omitempty"`
	AreaName string `json:"area_name,omitempty"`
	AdminLevel int16 `json:"admin_level,omitempty"`
	FeatureType string `json:"feature_type"`
	Status string `json:"status"`
	MatchCount *int64 `json:"match_count,omitempty"`
	Nearest *domains.OSMSpatialItem `json:"nearest,omitempty"`
}

type AreaAccessibilityOutput struct {
	Status string `json:"status"`
	BoundaryCode string `json:"boundary_code"`
	RadiusM float64 `json:"radius_m"`
	RadiusDefaulted bool `json:"radius_defaulted"`
	Method string `json:"method"`
	Message string `json:"message"`
	Cells []AreaAccessibilityCell `json:"cells"`
}

type AreaAccessibilityTool struct {
	GetArea func(context.Context,string,int64)(domains.AdminAreaDetail,error)
	Nearby func(context.Context,string,domains.OSMSpatialAnchor,[]string,float64,int32)(domains.OSMSpatialResults,error)
}

func validAccessType(kind string) bool {
	switch domains.OSMFeatureType(kind) {
	case domains.OSMPort, domains.OSMAirport, domains.OSMRailwayStation, domains.OSMIndustrialArea,
		domains.OSMHospital, domains.OSMUniversity, domains.OSMEducation, domains.OSMMajorRoad, domains.OSMLocalRoad:
		return true
	}
	return false
}

func usableAccessGeometry(raw json.RawMessage) bool {
	var geom struct {
		Type string `json:"type"`
		Coordinates json.RawMessage `json:"coordinates"`
	}
	if json.Unmarshal(raw,&geom)!=nil || (geom.Type!="Polygon" && geom.Type!="MultiPolygon") {
		return false
	}
	var coords []json.RawMessage
	return json.Unmarshal(geom.Coordinates,&coords)==nil && len(coords)>0
}

// Compare the same infrastructure types and radius around each area's
// ST_PointOnSurface. The existing NearbyOSM query finds the shortest geodesic
// distance from that point to a feature's geometry (not its entrance).
// Counts refer to mapped objects after the existing limited dedup rules.
func (t AreaAccessibilityTool) Execute(ctx context.Context,in AreaAccessibilityInput)(AreaAccessibilityOutput,error) {
	out:=AreaAccessibilityOutput{Status:"partial", BoundaryCode:strings.TrimSpace(in.BoundaryCode),
		Method:"straight_line_from_area_point_on_surface_to_osm_geometry",
		Message:"Dữ liệu OSM hiện có, theo khoảng cách đường chim bay từ điểm đại diện địa bàn tới hình học đối tượng; không phải địa chỉ thực tế, lối vào, tuyến đường hoặc thời gian di chuyển. Bán kính có thể vượt ranh giới địa bàn. No_match chỉ là không tìm được đối tượng trong bán kính đã tra, không kết luận hạ tầng thực tế không tồn tại.",
		Cells:[]AreaAccessibilityCell{}}
	if out.BoundaryCode=="" {out.BoundaryCode="vn_admin_2025_34"}
	if out.BoundaryCode!="vn_admin_2025_34" || len(in.AreaIDs)<1 || len(in.AreaIDs)>4 ||
		len(in.FeatureTypes)<1 || len(in.FeatureTypes)>3 || len(in.AreaIDs)*len(in.FeatureTypes)>8 {
		return out,errors.New("scope exceeds accessibility query bounds")
	}
	out.RadiusM=in.RadiusM
	if out.RadiusM==0 {out.RadiusM=5000;out.RadiusDefaulted=true}
	if math.IsNaN(out.RadiusM) || math.IsInf(out.RadiusM,0) || out.RadiusM<1 || out.RadiusM>25000 {
		return out,errors.New("invalid accessibility radius")
	}
	seenAreas,seenTypes:=map[int64]bool{},map[string]bool{}
	for _, id:=range in.AreaIDs {
		if id<=0 || seenAreas[id] {return out,errors.New("invalid area IDs")}
		seenAreas[id]=true
	}
	for _, kind:=range in.FeatureTypes {
		if !validAccessType(kind) || seenTypes[kind] {return out,errors.New("invalid feature types")}
		seenTypes[kind]=true
	}
	if t.GetArea==nil || t.Nearby==nil {return out,errors.New("accessibility reader unavailable")}
	var level int16
	for _, id:=range in.AreaIDs {
		area,err:=t.GetArea(ctx,out.BoundaryCode,id)
		status:="ready"
		if err!=nil || area.ID!=id || area.BoundaryCode!=out.BoundaryCode ||
			(area.AdminLevel!=1 && area.AdminLevel!=3) {
			status="invalid_or_unavailable_area"
		} else if !usableAccessGeometry(area.Geometry) {
			status="no_geometry"
		} else if level!=0 && area.AdminLevel!=level {
			return out,errors.New("compare areas of the same administrative level")
		} else {
			level=area.AdminLevel
		}
		for _, kind:=range in.FeatureTypes {
			out.Cells=append(out.Cells,AreaAccessibilityCell{AreaID:id,AreaCode:area.Code,AreaName:area.FullName,
				AdminLevel:area.AdminLevel,FeatureType:kind,Status:status})
		}
	}
	// Bound parallel reads, preserving stable row order. Distinct goroutines
	// own distinct preallocated result cells; only read shared input.
	jobs:=make(chan int,len(out.Cells))
	for i:=range out.Cells {if out.Cells[i].Status=="ready" {jobs<-i}}
	close(jobs)
	var wg sync.WaitGroup
	for w:=0; w<3; w++ {
		wg.Add(1)
		go func(){
			defer wg.Done()
			for i:=range jobs {
				cell:=&out.Cells[i]
				callCtx,cancel:=context.WithTimeout(ctx,4*time.Second)
				got,err:=t.Nearby(callCtx,out.BoundaryCode,domains.OSMSpatialAnchor{AreaID:cell.AreaID},[]string{cell.FeatureType},out.RadiusM,1)
				cancel()
				if err!=nil {cell.Status="query_error";continue}
				if len(got.Items)==0 && got.Total==0 {cell.Status="no_match_in_radius";continue}
				if len(got.Items)!=1 || got.Total<1 {cell.Status="query_error";continue}
				nearest:=got.Items[0]
				if nearest.OSMID<=0 || nearest.FeatureType!=cell.FeatureType || nearest.SourceSnapshot=="" ||
					math.IsNaN(nearest.Measure) || math.IsInf(nearest.Measure,0) || nearest.Measure<0 || nearest.Measure>out.RadiusM {
					cell.Status="unverified";continue
				}
				cell.Status="found"
				count:=got.Total
				cell.MatchCount=&count
				nearest.Geometry=nil
				cell.Nearest=&nearest
			}
		}()
	}
	wg.Wait()
	allComplete,found:=true,false
	for _, cell:=range out.Cells {
		if cell.Status=="found" {found=true}
		if cell.Status!="found" && cell.Status!="no_match_in_radius" {allComplete=false}
	}
	if allComplete {if found {out.Status="ok"} else {out.Status="no_match"}}
	return out,nil
}
