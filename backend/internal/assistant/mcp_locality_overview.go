package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"app/internal/domains"
	"app/internal/assistant/tools"
	dbgen "app/internal/platform/database/sqlc"
)

const (
	overviewAdmin = "Hành chính"
	overviewPeople = "Dân số và diện tích"
	overviewEconomy = "Chỉ số kinh tế nổi bật"
)

// MCPLocalityOverviewInput only accepts a resolved area ID, never a model-supplied
// name, indicator value, or SQL expression.
type MCPLocalityOverviewInput struct {
	AreaID int64 `json:"area_id" jsonschema:"ID đã xác minh bằng resolve_admin_area"`
	BoundaryCode string `json:"boundary_code,omitempty" jsonschema:"Bộ địa giới đúng với ID; mặc định hiện hành"`
}

type OverviewWardReader func(context.Context, string, string, string) (domains.WardDetail, error)

// MCPLocalityOverview returns grounded claims, with per-source failures isolated.
// It does not call Gemini and never falls back from a ward to provincial facts.
func (t Toolset) MCPLocalityOverview(ctx context.Context, in MCPLocalityOverviewInput, getWard OverviewWardReader) (Result, error) {
	if in.AreaID <= 0 || t.GetAdminArea == nil || t.Locality == nil {
		return Result{}, errors.New("invalid locality overview input")
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	boundary := strings.TrimSpace(in.BoundaryCode)
	if boundary == "" {
		boundary = "vn_admin_2025_34"
	}
	a, err := t.GetAdminArea(ctx, boundary, in.AreaID)
	if err != nil {
		return Result{}, err
	}
	if a.ID != in.AreaID || a.BoundaryCode != boundary || (a.AdminLevel != 1 && a.AdminLevel != 3) {
		return Result{}, errors.New("locality does not match boundary")
	}
	area := AreaContext{ID:a.ID, Code:a.Code, Name:a.Name, FullName:a.FullName, AdminLevel:a.AdminLevel, AdminType:a.AdminType, BoundaryCode:a.BoundaryCode}
	if a.ParentID != nil { area.ParentID = *a.ParentID }
	if a.ParentName != nil { area.ParentName = *a.ParentName }
	data, err := t.localityBoundary(ctx, area)
	if err != nil {
		return Result{}, err
	}
	ref := localityReference(area, data)
	out := Result{Status:"answered", Intent:IntentLocalityOverview, Message:"Tổng quan "+areaLabel(area)+" · Dữ liệu đúng địa bàn và bộ địa giới "+data.BoundaryCode+". Các chỉ tiêu theo năm có thể khác kỳ; OSM là bản đồ, không phải thống kê chính thức."}
	out.Evidence = append(out.Evidence, Evidence{ID:"G1", Kind:"geography", Area:&ref, CatalogText:localitySource(data), SourceURL:data.SourceUrl})
	out.Claims = append(out.Claims, sectionClaim(overviewAdmin,"Địa bàn",areaLabel(area)+" · mã "+area.Code,"G1"))
	if area.ParentName != "" {
		out.Claims = append(out.Claims, sectionClaim(overviewAdmin,"Đơn vị cấp trên",area.ParentName,"G1"))
	}

	// At most four independent source jobs; profileIndicators itself groups
	// requested indicators by their actual available year, never invents a year.
	var administrative, people, spatial, natural, economic Result
	var adminErr, peopleErr, spatialErr, naturalErr, economicErr error
	var wg sync.WaitGroup
	wardSnapshot := a.AdminLevel==3 && a.ParentCode!=nil && *a.ParentCode=="48" && data.BoundaryCode=="vn_admin_2025_34"
	wg.Add(4)
	go func(){
		defer wg.Done()
		if area.AdminLevel==1 {
			if reader, ok := t.Locality.(localityExtraReader); ok {
				var counts dbgen.GetAssistantLocalityChildCountsRow
				counts,adminErr=reader.GetAssistantLocalityChildCounts(ctx,dbgen.GetAssistantLocalityChildCountsParams{AreaID:area.ID,BoundaryCode:data.BoundaryCode})
				if adminErr==nil && counts.Total>0 {
					value:=fmt.Sprintf("%s đơn vị: %s xã, %s phường, %s thị trấn, %s đặc khu",formatOSMCount(counts.Total),formatOSMCount(counts.Communes),formatOSMCount(counts.Wards),formatOSMCount(counts.Townships),formatOSMCount(counts.SpecialZones))
					administrative.Evidence=[]Evidence{{ID:"A1",Kind:"geography",Area:&ref,CatalogText:localitySource(data)+" · Danh mục đơn vị hành chính.",SourceURL:data.SourceUrl}}
					administrative.Claims=[]Claim{sectionClaim(overviewAdmin,"Đơn vị cấp xã trong danh mục",value,"A1")}
				}
			}
		}
		if wardSnapshot {
			if getWard == nil { peopleErr=errors.New("ward snapshot reader unavailable"); return }
			var ward domains.WardDetail
			ward,peopleErr=getWard(ctx,data.BoundaryCode,*a.ParentCode,a.Code)
			if peopleErr==nil && ward.ID==area.ID {
				people=overviewWardPopulation(ward,ref)
			}
		} else {
			people,peopleErr=t.profileIndicators(ctx,area,[]profileGroup{{overviewPeople,[]string{"population","population_density","area"}}},0)
		}
	}()
	go func(){
		defer wg.Done()
		types:=[]string{string(domains.OSMMajorRoad),string(domains.OSMRailway),string(domains.OSMRailwayStation),string(domains.OSMAirport),string(domains.OSMPort),string(domains.OSMIndustrialArea),string(domains.OSMHospital),string(domains.OSMEducation),string(domains.OSMUniversity),string(domains.OSMWaterway),string(domains.OSMWaterBody),string(domains.OSMWetland),string(domains.OSMProtectedArea),string(domains.OSMMineralSite)}
		if t.GetAreaOSMSummary == nil { spatialErr=errors.New("osm reader unavailable"); return }
		summary, err := t.GetAreaOSMSummary.Execute(ctx,area.BoundaryCode,area.ID)
		spatialErr=err
		if err!=nil { return }
		if summary.AreaID!=area.ID { spatialErr=errors.New("OSM locality mismatch"); return }
		spatial=formatOSMFacts(area,types,summary)
		for _,item:=range summary.Items {
			if item.FeatureCount<=0 { continue }
			label:=""
			switch item.FeatureType {
			case string(domains.OSMLocalRoad): label="Đường địa phương"
			case string(domains.OSMAlley): label="Ngõ/hẻm"
			case string(domains.OSMServiceRoad): label="Đường phục vụ"
			case string(domains.OSMPath): label="Lối đi"
			}
			if label=="" { continue }
			id:=fmt.Sprintf("O%d",len(spatial.Evidence)+1)
			value:=formatOSMCount(item.FeatureCount)+" đối tượng"
			if item.LengthKM!=nil && *item.LengthKM>0 { value+=", "+approximateMeasure(*item.LengthKM,"km") }
			spatial.Claims=append(spatial.Claims,sectionClaim(claimSectionInfrastructure,label,value,id))
			spatial.Evidence=append(spatial.Evidence,Evidence{ID:id,Kind:"osm",Area:&ref,DisplayValue:value,OSM:&OSMEvidence{FeatureType:item.FeatureType,Label:label,FeatureCount:item.FeatureCount,LengthKM:item.LengthKM,Snapshot:item.SourceSnapshot}})
		}
	}()
	go func(){
		defer wg.Done()
		natural,naturalErr=t.profileIndicators(ctx,area,[]profileGroup{{claimSectionNatural,[]string{"annual_precipitation","soil_ph_h2o_0_5cm","soil_organic_carbon_0_5cm"}}},0)
	}()
	go func(){
		defer wg.Done()
		economic,economicErr=t.profileIndicators(ctx,area,[]profileGroup{{overviewEconomy,[]string{"income_per_capita_annual","grdp_growth_index","grdp_per_capita","active_enterprises","annual_fdi_registered_capital","retail_and_service_revenue","freight_volume"}}},0)
	}()
	wg.Wait()

	// Re-key evidence for each source. Preserve only referenced items and keep
	// the response bounded for the MCP transport and model context.
	appendSection:=func(section string, part Result, limit int) {
		for _, claim:=range part.Claims {
			if claim.Section != section || limit<=0 { continue }
			if len(claim.EvidenceIDs)!=1 { continue }
			for _, e:=range part.Evidence {
				if e.ID!=claim.EvidenceIDs[0] { continue }
				e.ID=fmt.Sprintf("E%d",len(out.Evidence)+1)
				claim.EvidenceIDs=[]string{e.ID}
				payload,marshalErr:=json.Marshal(e)
				if marshalErr!=nil || len(payload)>2200 { break }
				out.Evidence=append(out.Evidence,e)
				out.Claims=append(out.Claims,claim)
				limit--
				break
			}
		}
	}
	appendSection(overviewAdmin,administrative,1)
	appendSection(overviewPeople,people,3)
	hasArea:=false
	for _,e:=range out.Evidence {
		if e.Observation!=nil && e.Observation.IndicatorCode=="area" { hasArea=true }
	}
	if !hasArea {
		if claim, ok := localityAreaClaim(data,"G2"); ok {
			claim.Section=overviewPeople
			out.Claims=append(out.Claims,claim)
			out.Evidence=append(out.Evidence,Evidence{ID:"G2", Kind:"geography", Area:&ref, CatalogText:localityAreaSource(data), SourceURL:data.SourceUrl, DisplayValue:claim.Value})
		}
	}
	appendSection(claimSectionInfrastructure,spatial,13)
	appendSection(claimSectionNatural,natural,3)
	appendSection(claimSectionNatural,spatial,5)
	appendSection(overviewEconomy,economic,6)
	var missing []string
	for _, section:=range []string{overviewPeople,claimSectionInfrastructure,claimSectionNatural,overviewEconomy}{
		found:=false
		for _,claim:=range out.Claims { if claim.Section==section {found=true; break} }
		if !found { missing=append(missing,section) }
	}
	if len(missing)>0 { out.Message+=" Chưa có căn cứ để tổng hợp: "+strings.Join(missing,", ")+". Không đồng nghĩa với giá trị bằng 0." }
	if peopleErr!=nil || len(people.Claims)<2 { out.Message+=" Dân số/mật độ có thể chưa có đầy đủ dữ liệu." }
	if adminErr!=nil || spatialErr!=nil || naturalErr!=nil || economicErr!=nil || peopleErr!=nil { out.Message+=" Một số nguồn tạm thời không tra được; chỉ hiển thị căn cứ đã lấy thành công." }
	// Respect the 48 KiB MCP limit even with unusually long source descriptions.
	trimmed:=false
	for len(out.Claims)>1 {
		encoded,err:=json.Marshal(out)
		if err==nil && len(encoded)<44*1024 { break }
		trimmed=true
		last:=out.Claims[len(out.Claims)-1]
		out.Claims=out.Claims[:len(out.Claims)-1]
		for _,id:=range last.EvidenceIDs {
			for i,e:=range out.Evidence { if e.ID==id {out.Evidence=append(out.Evidence[:i],out.Evidence[i+1:]...);break} }
		}
	}
	if trimmed { out.Message+=" Một số chỉ tiêu đã được rút gọn theo giới hạn kết quả." }
	return out,nil
}

func overviewWardPopulation(ward domains.WardDetail, ref tools.MarketAreaReference) Result {
	var snapshot struct {
		Population *float64 `json:"population"`
		Density *float64 `json:"density_per_km2"`
		Year int `json:"snapshot_year"`
	}
	if json.Unmarshal(ward.PopulationSnapshot,&snapshot)!=nil { return Result{} }
	result:=Result{}
	period:="Bản chụp, chưa rõ kỳ thống kê"
	if snapshot.Year>0 { period=fmt.Sprintf("Bản chụp %d, chưa rõ kỳ thống kê",snapshot.Year) }
	for _,item:=range []struct{label,unit string; value *float64}{
		{"Dân số","người",snapshot.Population},
		{"Mật độ dân số","người/km²",snapshot.Density},
	} {
		if item.value==nil || math.IsNaN(*item.value) || math.IsInf(*item.value,0) || *item.value<0 {continue}
		id:=fmt.Sprintf("S%d",len(result.Evidence)+1)
		value:=quantity(*item.value,item.unit)+" · "+period
		result.Claims=append(result.Claims,sectionClaim(overviewPeople,item.label,value,id))
		result.Evidence=append(result.Evidence,Evidence{ID:id,Kind:"geography",Area:&ref,CatalogText:"Bản đồ Đà Nẵng · "+period,SourceURL:"https://bando.danang.gov.vn/",DisplayValue:value})
	}
	return result
}


