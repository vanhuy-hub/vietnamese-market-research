package assistant

import (
	"context"
	"strings"
	"fmt"
	"sort"

	"app/internal/assistant/tools"
	"app/internal/domains"

	"golang.org/x/sync/errgroup"
)

type profileGroup struct {
	title string
	codes []string
}

var naturalProfile = []profileGroup{
	{"Diện tích và lượng mưa", []string{"area","annual_precipitation"}},
	{"Đất tầng 0–5 cm", []string{"soil_ph_h2o_0_5cm","soil_cec_0_5cm","soil_sand_0_5cm","soil_silt_0_5cm","soil_organic_carbon_0_5cm"}},
}
var economicProfile = []profileGroup{
	{"Tăng trưởng và công nghiệp", []string{"grdp_growth_index","grdp_per_capita","industrial_production_index"}},
	{"Doanh nghiệp", []string{"active_enterprises","newly_registered_enterprises"}},
	{"Sức mua và bán lẻ", []string{"income_per_capita_annual","retail_and_service_revenue","market_count","supermarket_count","shopping_center_count"}},
	{"Đầu tư", []string{"annual_fdi_registered_capital","fdi_active_project_stock"}},
	{"Logistics", []string{"freight_volume","logistics_activity_score"}},
	{"Lao động", []string{"trained_labor_rate","unemployment_rate"}},
}

func (t Toolset) marketProfile(ctx context.Context, route Route, area AreaContext) (Result,error) {
	sections := route.ProfileSections
	if len(sections)==0 { sections = []ProfileSection{profileNatural} }
	include := make(map[ProfileSection]bool)
	for _, section := range sections { include[section]=true }
	var groups []profileGroup
	var types []string
	if include[profileNatural] {
		groups=append(groups,naturalProfile...)
		types=append(types,string(domains.OSMWaterway),string(domains.OSMWaterBody),string(domains.OSMWetland),
			string(domains.OSMSpringWaterfall),string(domains.OSMCave),string(domains.OSMPeak),string(domains.OSMBeach),
			string(domains.OSMProtectedArea),string(domains.OSMMineralSite))
	}
	if include[profileLand] && !include[profileNatural] {
		groups=append(groups,profileGroup{"Diện tích",[]string{"area"}},naturalProfile[1])
		types=append(types,string(domains.OSMWetland),string(domains.OSMWaterBody),string(domains.OSMWaterway),string(domains.OSMProtectedArea),string(domains.OSMMineralSite))
	}
	if include[profileWater] && !include[profileNatural] {
		groups=append(groups,profileGroup{"Lượng mưa",[]string{"annual_precipitation"}})
		types=append(types,string(domains.OSMWaterway),string(domains.OSMWaterBody),string(domains.OSMWetland),string(domains.OSMSpringWaterfall))
	}
	if include[profileEnvironment] && !include[profileNatural] {
		types=append(types,string(domains.OSMWetland),string(domains.OSMProtectedArea))
	}
	if include[profileEconomic] { groups=append(groups,economicProfile...) } else {
		if include[profileInvestment] {groups=append(groups,economicProfile[3])}
		if include[profileLogistics] {groups=append(groups,economicProfile[4])}
	}
	if include[profileUtilities]&&!include[profileInfrastructure] {
		types=append(types,string(domains.OSMHospital),string(domains.OSMEducation),string(domains.OSMUniversity))
	}
	if include[profileInfrastructure] {
		types=append(types,string(domains.OSMMajorRoad),string(domains.OSMRailway),string(domains.OSMRailwayStation),
			string(domains.OSMAirport),string(domains.OSMPort),string(domains.OSMIndustrialArea),string(domains.OSMHospital),
			string(domains.OSMEducation),string(domains.OSMUniversity))
	}

	var countResult, osmResult Result
	g,gctx := errgroup.WithContext(ctx)
	if len(groups)>0 {
		g.Go(func()error{
			var err error
			countResult,err = t.profileIndicators(gctx,area,groups,route.Year)
			return err
		})
	}
	if len(types)>0 && requestsDatedOSM(route.TemporalScope) {
		osmResult=Result{Status:"insufficient_evidence",Message:historicalOSMMessage(route.TemporalScope)}
	} else if len(types)>0 {
		g.Go(func()error{
			var err error
			osmResult,err=t.osmFacts(gctx,area,types,route.Year)
			return err
		})
	}
	if err:=g.Wait();err!=nil { return Result{},err }
	result := Result{Status:"answered",Message:areaLabel(area)}
	var boundaryArea Result
	if area.AdminLevel == 3 && route.Year == 0 && t.Locality != nil && (include[profileNatural] || include[profileLand]) {
		hasArea := false
		for _, evidence := range countResult.Evidence {
			if evidence.Observation != nil && evidence.Observation.IndicatorCode == "area" { hasArea = true; break }
		}
		if !hasArea {
			var err error
			boundaryArea, err = t.wardAreaFallback(ctx, route, area)
			if err != nil { return Result{},err }
		}
	}
	for _, part := range []Result{countResult,boundaryArea,osmResult} {
		result.Claims=append(result.Claims,part.Claims...)
		result.Evidence=append(result.Evidence,part.Evidence...)
	}
	if len(result.Claims)==0 {
		if len(groups)==0 && osmResult.Message!="" { return osmResult,nil }
		return noMarketData(areaLabel(area)),nil
	}
	if len(osmResult.Claims)>0 {
		result.Message += " · Số đối tượng bản đồ từ OpenStreetMap, không phải thống kê chính thức."
	} else if len(types)>0 {
		if requestsDatedOSM(route.TemporalScope) { result.Message += " · "+historicalOSMMessage(route.TemporalScope)
		} else if route.Year!=0 { result.Message += " · OpenStreetMap không hỗ trợ tra theo năm." } else {
			result.Message += " · Chưa có bản ghi OpenStreetMap phù hợp."
		}
	}

	question := foldQuestion(route.Question)
	var unavailable []string
	if hasPhrase(question, "dia hinh", "do doc", "do cao trung binh") {
		unavailable = append(unavailable, "địa hình được yêu cầu")
	}
	if hasPhrase(question, "loai dat", "phan loai dat") {
		unavailable = append(unavailable, "phân loại đất")
	}
	if hasPhrase(question, "ngap", "ngap lut", "rui ro lu lut") {
		unavailable = append(unavailable, "nguy cơ ngập lụt")
	}
	if len(unavailable) > 0 {
		result.Message += " Chưa có căn cứ trong kết quả để trả lời về " + strings.Join(unavailable, ", ") + "."
	}
	return result,nil
}

func (t Toolset) profileIndicators(ctx context.Context, area AreaContext, groups []profileGroup, year int16) (Result,error) {
	var codes []string
	for _,group:=range groups { codes=append(codes,group.codes...) }
	available,err := t.getIndicatorYears(ctx,[]AreaContext{area},codes,year)
	if err!=nil { return Result{},err }
	work:=make(map[int16][]string)
	for _,code:=range codes {
		if values:=available[area.ID][code]; len(values)>0 && (year==0 || values[0]==year) {
			work[values[0]]=append(work[values[0]],code)
		}
	}
	years:=make([]int16,0,len(work))
	for y:=range work { years=append(years,y) }
	sort.Slice(years,func(i,j int)bool{return years[i]>years[j]})
	rows:=make([]tools.GetAreaIndicatorsOutput,len(years))
	g,gctx:=errgroup.WithContext(ctx)
	g.SetLimit(4)
	for i,y:=range years {
		g.Go(func()error{
			var err error
			rows[i],err=t.GetAreaIndicators.Execute(gctx,tools.GetAreaIndicatorsInput{
				AreaID:area.ID,Year:y,IndicatorCodes:work[y],
			})
			return err
		})
	}
	if err:=g.Wait();err!=nil { return Result{},fmt.Errorf("tra chỉ tiêu hồ sơ: %w",err) }
	type rowWithArea struct{
		area tools.MarketAreaReference
		row tools.AreaIndicatorObservation
	}
	byCode:=make(map[string][]rowWithArea)
	for _, data := range rows {
		for _, row := range data.Observations {
			if v:=available[area.ID][row.IndicatorCode]; len(v)>0 && row.Year==v[0] {
				byCode[row.IndicatorCode]=append(byCode[row.IndicatorCode],rowWithArea{data.Area,row})
			}
		}
	}
	result:=Result{Status:"answered"}
	for _,group:=range groups{
		for _,code:=range group.codes{
			for _, item:=range byCode[code] {
				row:=item.row
				item.area.ParentName=area.ParentName
				id:=addMarketEvidence(&result,item.area,row)
				label:=row.IndicatorName
				if dims:=formatIndicatorBreakdown(row.Dimensions); dims!="" && len(byCode[code])>1 { label+=" ("+dims+")" }
				label=fmt.Sprintf("%s (%d)",label,row.Year)
				result.Claims=append(result.Claims,sectionClaim(group.title,label,quantity(row.Value,row.Unit),id))
			}
		}
	}
	if len(result.Claims)==0 { return noMarketData(area.Name),nil }
	return result,nil
}
