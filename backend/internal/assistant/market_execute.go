package assistant

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"app/internal/assistant/tools"
	dbgen "app/internal/platform/database/sqlc"

	"golang.org/x/sync/errgroup"
)

type indicatorYearReader interface {
	ListAssistantIndicatorYears(context.Context, dbgen.ListAssistantIndicatorYearsParams) ([]dbgen.ListAssistantIndicatorYearsRow, error)
}

type indicatorYears map[int64]map[string][]int16

func (t Toolset) getIndicatorYears(ctx context.Context, areas []AreaContext, codes []string, through int16) (indicatorYears, error) {
	if t.IndicatorYears == nil {
		return nil, errors.New("thiếu tool năm dữ liệu chỉ tiêu")
	}
	ids := make([]int64, 0, len(areas))
	for _, area := range areas { ids = append(ids, area.ID) }
	if through == 0 { through = 2200 }
	rows, err := t.IndicatorYears.ListAssistantIndicatorYears(ctx, dbgen.ListAssistantIndicatorYearsParams{
		AreaIds: ids, IndicatorCodes: codes, NotAfterYear: through,
	})
	if err != nil { return nil, fmt.Errorf("tra năm của chỉ tiêu: %w",err) }
	years := make(indicatorYears, len(areas))
	for _, row := range rows {
		if years[row.AreaID] == nil { years[row.AreaID] = make(map[string][]int16) }
		years[row.AreaID][row.Code] = append(years[row.AreaID][row.Code], row.PeriodYear)
	}
	return years, nil
}

func latestCommonYear(areas []AreaContext, years indicatorYears, code string) int16 {
	if len(areas) == 0 { return 0 }
	counts := make(map[int16]int)
	for _, area := range areas {
		for _, year := range years[area.ID][code] { counts[year]++ }
	}
	var latest int16
	for y, count := range counts {
		if count == len(areas) && y > latest { latest = y }
	}
	return latest
}

func (t Toolset) findProvinces(ctx context.Context, route Route) ([]AreaContext, error) {
	if t.ListProvinces == nil { return nil,errors.New("thiếu danh mục tỉnh của assistant") }
	provinces, err := t.ListProvinces(ctx, route.BoundaryCode)
	if err != nil { return nil, fmt.Errorf("tra danh mục tỉnh: %w", err) }
	targets := route.AreaNames
	if len(targets) == 0 && route.AreaName != "" { targets = []string{route.AreaName} }
	if len(targets) == 0 { targets = []string{route.Question} }
	explicit := len(route.AreaNames) > 0 || route.AreaName != ""
	seen := make(map[int64]bool)
	var out []AreaContext
	for _, name := range targets {
		input := areaText(name)
		type hit struct { start, end int; area AreaContext }
		var hits []hit
		for _, p := range provinces {
			if p.ID <= 0 || p.AdminLevel != 1 { continue }
			for _, label := range []string{areaText(p.FullName), areaText(p.Name)} {
				if label == "" { continue }
				i := strings.Index(" "+input+" ", " "+label+" ")
				if i < 0 || (explicit && input != label) { continue }
				hits = append(hits,hit{i,i+len(label),AreaContext{
					ID:p.ID, Code:p.Code, Name:p.Name, FullName:p.FullName,
					AdminLevel:p.AdminLevel, AdminType:p.AdminType, BoundaryCode:route.BoundaryCode,
				}})
			}
		}
		// Prefer the longest name that starts at a given token; keep mention order.
		sort.SliceStable(hits,func(i,j int)bool{
			if hits[i].start == hits[j].start { return hits[i].end > hits[j].end }
			return hits[i].start < hits[j].start
		})
		end := -1
		var matched bool
		for _, h := range hits {
			if h.start < end { continue }
			end,matched=h.end,true
			if seen[h.area.ID] { continue }
			out = append(out,h.area)
			seen[h.area.ID] = true
		}
		if explicit && !matched { return nil,nil }
	}
	return out,nil
}

func pendingMarket(route Route, kind, prompt string, areas []AreaContext) Result {
	out := clarification(prompt)
	names := make([]string,0,len(areas))
	for _, area := range areas { names = append(names,areaQuery(area)) }
	out.Pending = &PendingClarification{
		Kind: kind, OriginalQuestion: route.Question,
		AreaName: route.AreaName, BoundaryCode: route.BoundaryCode,
		IndicatorCode: route.IndicatorCode, IndicatorQuery: route.IndicatorQuery,
		Year:route.Year, FromYear:route.FromYear, ToYear:route.ToYear,
		MarketIntent:route.Intent, AreaNames:names,
	}
	if out.Pending.IndicatorQuery == "" { out.Pending.IndicatorQuery = route.Question }
	if len(names)==1 { out.Pending.AreaName = names[0] }
	return out
}

func (t Toolset) marketAnswer(ctx context.Context, route Route) (Result, error) {
	areas, err := t.findMarketAreas(ctx,route)
	if err != nil { return Result{},err }
	switch {
	case len(areas) == 0:
		prompt:="Bạn muốn tra tỉnh, xã hay phường nào?"
		if wardLanguage(route.Question+" "+route.AreaName) {prompt="Chưa xác định được xã/phường trong bộ địa giới đang dùng. Hãy ghi rõ tên và tỉnh/thành phố cha."}
		return pendingMarket(route,"area",prompt,nil),nil
	case duplicateWardNames(areas) || (len(areas)>1 && route.Intent!=IntentIndicatorComparison):
		out:=pendingMarket(route,"area","Có nhiều địa bàn khớp. Hãy chọn theo số thứ tự hoặc nhập tên kèm tỉnh/thành phố.",nil)
		out.Areas=candidateAreas(areas)
		out.Pending.AreaChoices=areas[:min(10,len(areas))]
		return out,nil
	case !explicitBoundariesMatch(areas):
		return clarification("Chỉ so sánh các địa bàn cùng cấp và cùng bộ địa giới."),nil
	case route.Intent == IntentIndicatorComparison && len(areas) < 2:
		return pendingMarket(route,"comparison_area","Bạn muốn so sánh với tỉnh hoặc thành phố nào?",areas),nil
	case route.Intent == IntentIndicatorComparison && len(areas) > 4:
		return clarification("Chọn tối đa 4 tỉnh/thành phố để so sánh một lần."),nil
	}
	state := &MarketContext{Areas:areas, Year:route.Year, FromYear:route.FromYear, ToYear:route.ToYear,
		ProfileSections:route.ProfileSections, OSMFeatureTypes:route.OSMFeatureTypes}
	var result Result
	switch route.Intent {
	case IntentOSMFact:
		result,err = t.osmFacts(ctx,areas[0],route.OSMFeatureTypes,route.Year)
	case IntentOSMFeatureList,IntentOSMFeatureDetail:
		result,err=t.answerOSMCatalog(ctx,route,areas[0],state)
	case IntentIndicatorCatalog, IntentIndicatorAvailableYears:
		result, err = t.answerAreaCatalog(ctx, route, areas[0], state)
	case IntentAreaHighlights:
		result,err=t.answerHighlights(ctx,route,areas[0],state)
	case IntentAreaProfile:
		result,err = t.marketProfile(ctx,route,areas[0])
	default:
		result,err = t.marketIndicators(ctx,route,areas,state)
	}
	result.Market = state
	return result,err
}

func (t Toolset) marketIndicators(ctx context.Context, route Route, areas []AreaContext, state *MarketContext) (Result,error) {
	if t.GetAreaIndicators == nil { return Result{},errors.New("thiếu tool giá trị chỉ tiêu") }
	if t.ResolveIndicator == nil { return Result{},errors.New("thiếu tool nhận diện chỉ tiêu") }
	query := route.IndicatorQuery
	if query == "" { query = route.Question }
	var requested []string
	if route.IndicatorCode != "" { requested = append(requested,route.IndicatorCode) }
	requested = append(requested,route.IndicatorCodes...)
	// Split explicit lists before scoring aliases, without counting aliases
	// nested in a longer phrase (e.g. dân số in mật độ dân số).
	if route.Auto && (route.IndicatorQuery == "" || route.IndicatorQuery == route.Question) && (strings.Contains(query,",") || hasPhrase(foldQuestion(query),"va")) {
		terms,err:=t.ResolveIndicator.Terms(ctx)
		if err!=nil { return Result{},err }
		list:=explicitMarketIndicators(terms,query)
		if len(list)>1 { requested=list }
	}
	if len(requested) == 0 {
		terms, err := t.ResolveIndicator.Terms(ctx)
		if err != nil { return Result{},err }
		// Identify first, then check data coverage, so an unknown province never
		// changes a known indicator into an unrelated shorter match.
		requested = tools.MatchTerms(terms,query)
		if len(requested) == 0 {
			matches,err := t.ResolveIndicator.Execute(ctx,areas[0].ID,query)
			if err != nil { return Result{},err }
			for _, item := range matches { requested = append(requested,item.Code) }
		}
	}
	if len(requested)>1 && route.Intent==IntentAreaSnapshot {
		if len(requested)>6 { return clarification("Hãy chọn tối đa sáu chỉ tiêu trong một lượt."),nil }
		state.IndicatorCodes=requested
		return t.profileIndicators(ctx,areas[0],[]profileGroup{{title:areas[0].Name,codes:requested}},route.Year)
	}
	if route.Intent==IntentIndicatorComparison && len(requested)>1 {
		if len(requested)>6{return clarification("Hãy chọn tối đa sáu chỉ tiêu để so sánh."),nil}
		state.IndicatorCodes=append([]string(nil),requested...)
		return t.compareIndicatorSet(ctx,route,areas,state,requested)
	}
	if len(requested) != 1 {
		return pendingMarket(route,"indicator","Bạn muốn tra chỉ tiêu nào? Hãy ghi rõ tên một chỉ tiêu.",areas),nil
	}
	code := requested[0]
	state.IndicatorCode,state.IndicatorCodes = code,[]string{code}

	years,err := t.getIndicatorYears(ctx,areas,requested,0)
	if err != nil { return Result{},err }
	year := route.Year
	if route.Intent == IntentIndicatorSeries {
		available := years[areas[0].ID][code]
		if len(available) == 0 { return noIndicatorAtArea(areas[0]),nil }
		if route.FromYear == 0 {
			last := available[0]
			route.FromYear,route.ToYear = max(int16(1800),last-4),last
		}
		state.FromYear,state.ToYear = route.FromYear,route.ToYear
		if t.GetIndicatorSeries == nil { return Result{},errors.New("thiếu tool chuỗi chỉ tiêu") }
		out,err := t.GetIndicatorSeries.Execute(ctx,tools.GetIndicatorSeriesInput{
			AreaID:areas[0].ID, IndicatorCode:code, FromYear:route.FromYear, ToYear:route.ToYear,
		})
		if err != nil { return Result{},err }
		out.Area.ParentName=areas[0].ParentName
		if !out.HasData { return noIndicatorAtArea(areas[0]),nil }
		if out.Area.BoundaryCode!="" {state.Areas[0].BoundaryCode=out.Area.BoundaryCode}
		var requestedYears []int16
		if from,_:=parseMarketRange(route.Question);from==0 {
			if years:=distinctMarketYears(foldQuestion(route.Question));len(years)>=2{requestedYears=years}
		}
		for _, pointGroup := range out.Series {
			for _, point := range pointGroup.Points {
				if len(requestedYears)==0 || containsMarketYear(requestedYears,point.Year){state.Year=max(state.Year,point.Year)}
			}
		}
		return seriesAnswerForYears(out,requestedYears),nil
	}
	if year==0 && route.Intent==IntentIndicatorComparison && route.FromYear>0 && route.ToYear>=route.FromYear {
		for y:=route.ToYear;y>=route.FromYear;y-- {
			valid:=true
			for _,area:=range areas{found:=false;for _,available:=range years[area.ID][code]{if available==y{found=true;break}};if !found{valid=false;break}}
			if valid{year=y;break}
		}
	} else if year==0 {year=latestCommonYear(areas,years,code)}
	if year == 0 {
		if len(areas) > 1 {
			var labels []string
			for _, area := range areas {
				available := years[area.ID][code]
				label := area.Name+": chưa có dữ liệu"
				if len(available) > 0 { label = fmt.Sprintf("%s: mới nhất %d",area.Name,available[0]) }
				labels = append(labels,label)
			}
			return Result{Status:"insufficient_evidence",Message:"Không có năm chung để so sánh. "+strings.Join(labels,"; ")+".",},nil
		}
		if route.Intent == IntentAreaSnapshot && code == "area" && areas[0].AdminLevel == 3 && t.Locality != nil {
			return t.wardAreaFallback(ctx, route, areas[0])
		}
		return noIndicatorAtArea(areas[0]),nil
	}
	for _, area := range areas {
		available := years[area.ID][code]
		found := false
		for _, y := range available { if y==year { found=true; break } }
		if !found {
			return Result{Status:"insufficient_evidence", Message:fmt.Sprintf("%s chưa có chỉ tiêu này năm %d.",area.Name,year),Years:available},nil
		}
	}
	sets,err:=t.readAreaIndicatorSets(ctx,areas,state,year,requested)
	if err!=nil{return Result{},err}
	if route.Intent == IntentIndicatorComparison { return comparisonAnswer(code,year,sets),nil }
	answerRoute := route
	answerRoute.Year,answerRoute.IndicatorCode = year,code
	result := indicatorResult(answerRoute,sets[0])
	if result.Status == "insufficient_evidence" && route.Intent == IntentAreaSnapshot && code == "area" && areas[0].AdminLevel == 3 && t.Locality != nil {
		return t.wardAreaFallback(ctx, route, areas[0])
	}
	return result,nil
}

func (t Toolset) readAreaIndicatorSets(ctx context.Context,areas []AreaContext,state *MarketContext,year int16,codes []string)([]tools.GetAreaIndicatorsOutput,error){
	sets:=make([]tools.GetAreaIndicatorsOutput,len(areas))
	group,gctx:=errgroup.WithContext(ctx)
	group.SetLimit(4)
	for i,area:=range areas{
		group.Go(func()error{
			value,err:=t.GetAreaIndicators.Execute(gctx,tools.GetAreaIndicatorsInput{AreaID:area.ID,Year:year,IndicatorCodes:codes})
			sets[i]=value
			return err
		})
	}
	if err:=group.Wait();err!=nil{return nil,fmt.Errorf("tra giá trị chỉ tiêu: %w",err)}
	state.Year=year
	for i:=range sets{
		sets[i].Area.ParentName=areas[i].ParentName
		if code:=sets[i].Area.BoundaryCode;code!=""{
			if areas[i].BoundaryCode!="" && areas[i].BoundaryCode!=code{
				return nil,fmt.Errorf("bộ địa giới không khớp cho địa bàn %d",areas[i].ID)
			}
			state.Areas[i].BoundaryCode=code
		}
	}
	return sets,nil
}

func (t Toolset) compareIndicatorSet(ctx context.Context,route Route,areas []AreaContext,state *MarketContext,codes []string)(Result,error){
	year:=route.Year
	if year==0{
		available,err:=t.getIndicatorYears(ctx,areas,codes,0)
		if err!=nil{return Result{},err}
		year=bestIndicatorComparisonYear(areas,available,codes,route.FromYear,route.ToYear)
	}
	if year==0{return Result{Status:"insufficient_evidence",Message:"Không có năm chung để so sánh các chỉ tiêu đã chọn."},nil}
	sets,err:=t.readAreaIndicatorSets(ctx,areas,state,year,codes)
	if err!=nil{return Result{},err}
	return compareSeveralIndicators(codes,year,sets),nil
}

// Keep every claim in one comparison year. Prefer maximum indicator coverage
// over a newer year that would present only a subset of the request.
func bestIndicatorComparisonYear(areas []AreaContext,available indicatorYears,codes []string,from,to int16)int16{
	if len(areas)<2{return 0}
	counts:=map[int16]int{}
	for _,code:=range codes{
		for _,year:=range available[areas[0].ID][code]{
			if from>0 && year<from || to>0 && year>to{continue}
			common:=true
			for _,area:=range areas[1:]{
				if !containsMarketYear(available[area.ID][code],year){common=false;break}
			}
			if common{counts[year]++}
		}
	}
	var best int16
	for year,count:=range counts{
		if count>counts[best] || count==counts[best] && year>best{best=year}
	}
	return best
}

func explicitMarketIndicators(terms map[string][]string, question string) []string {
	parts:=strings.Split(" "+foldQuestion(strings.ReplaceAll(question,","," và "))+" "," va ")
	seen:=make(map[string]bool)
	var codes []string
	for _,part:=range parts {
		part=strings.TrimSpace(part)
		found:=tools.MatchTerms(terms,part)
		if len(found)==0{
			if code,ambiguous:=indicatorFromQuestion(part);code!="" && !ambiguous{found=[]string{code}}else if hasPhrase(part,"dien tich"){found=[]string{"area"}}
		}
		if len(found)!=1 || seen[found[0]] { continue }
		seen[found[0]]=true
		codes=append(codes,found[0])
	}
	return codes
}

func noMarketData(area string) Result {
	return Result{Status:"insufficient_evidence", Message:"Chưa có số liệu phù hợp cho "+area+"."}
}
