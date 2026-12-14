package assistant

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"app/internal/assistant/tools"
)

const conversationSchemaVersion = 5

func CanUseMarketHistory(question string) bool {
	n:=foldQuestion(question)
	return slot(yearFollow,n)!="" || strings.HasPrefix(n,"so voi ") ||
		strings.HasPrefix(n,"con ") || strings.HasPrefix(n,"chuyen sang ") ||
		hasPhrase(n,"tinh do","thanh pho do","dia ban do")
}

func (s *Service) marketFromRecentQuestions(ctx context.Context, req Request)(*MarketContext,error) {
	if !CanUseMarketHistory(req.Question) || s.tools.ListProvinces==nil || s.tools.ResolveIndicator==nil {
		return nil,nil
	}
	for _, question:=range req.RecentQuestions[:min(4,len(req.RecentQuestions))] {
		route,prompt:=routeQuestion(Request{Question:question,BoundaryCode:req.BoundaryCode})
		if prompt==ambiguousIntentPrompt {
			route,prompt=routeQuestion(Request{Question:question,BoundaryCode:req.BoundaryCode,IndicatorQuery:question})
		}
		if prompt!="" || (route.Intent!=IntentAreaSnapshot && route.Intent!=IntentIndicatorComparison) { continue }
		areas,err:=s.tools.findMarketAreas(ctx,route)
		if err!=nil { return nil,err }
		if len(areas)==0 || len(areas)>4 { continue }
		code:=route.IndicatorCode
		if code=="" {
			terms,err:=s.tools.ResolveIndicator.Terms(ctx)
			if err!=nil { return nil,err }
			codes:=tools.MatchTerms(terms,question)
			if len(codes)!=1 { continue }
			code=codes[0]
		}
		return &MarketContext{Areas:areas,IndicatorCode:code,IndicatorCodes:[]string{code},Year:route.Year},nil
	}
	return nil,nil
}

func versionState(state ConversationState) ConversationState {
	state.SchemaVersion = conversationSchemaVersion
	if state.LastOperation==""{state.LastOperation=state.LastIntent}
	if state.Market != nil {
		m := *state.Market
		if len(m.Areas)==0 && state.Area!=nil { m.Areas=[]AreaContext{*state.Area} }
		if len(m.IndicatorCodes)==0 && m.IndicatorCode!="" { m.IndicatorCodes=[]string{m.IndicatorCode} }
		state.Market=&m
	}
	return state
}

func (s *Service) standaloneTurn(ctx context.Context, req Request) bool {
	n := foldQuestion(req.Question)
	if strings.HasPrefix(n,"van ban ") { return false }
	if questionIsLegal(req.Question,n) {
		return legalOverviewPrompt(n) || strictLegalApplicability(n) || hasPhrase(n,"nhu the nao","dieu chinh") || articleSlot.MatchString(n)
	}
	route,prompt:=routeQuestion(req)
	if prompt=="" && (route.Intent==IntentLegalLookup || route.Intent==IntentGeographyLookup) { return true }
	if s.tools.ListProvinces==nil { return false }
	if prompt!="" && s.tools.ResolveIndicator!=nil {
		terms,err:=s.tools.ResolveIndicator.Terms(ctx)
		if err==nil && len(tools.MatchTerms(terms,req.Question))>0 {
			req.IndicatorQuery=req.Question
			route,prompt=routeQuestion(req)
		}
	}
	if prompt=="" && isMarketIntent(route.Intent) {
		areas,err:=s.tools.findMarketAreas(ctx,route)
		return err==nil && len(areas)>0
	}
	return false
}

func (s *Service) completeMarketPending(ctx context.Context, req Request,p *PendingClarification) (Request,bool,error) {
	if strings.TrimSpace(p.OriginalQuestion)=="" || len([]rune(p.OriginalQuestion))>2000 { return req,false,nil }
	q:=req.Question
	switch p.Kind {
	case "area","comparison_area":
		if s.tools.ListProvinces==nil || len([]rune(q))>100 { return req,false,nil }
		// A fresh question must not be treated as a reply to an old place prompt.
		if _,prompt:=routeQuestion(req);prompt=="" {return req,false,nil}
		boundary:=req.BoundaryCode
		if p.BoundaryCode!="" { boundary=p.BoundaryCode }
		if p.TemporalScope!=nil{req.TemporalScope=p.TemporalScope}
		if index,e:=strconv.Atoi(strings.TrimSpace(q));e==nil && index>0 && index<=len(p.AreaChoices) {q=areaQuery(p.AreaChoices[index-1])}
		var parents []AreaContext
		for _,choice:=range p.AreaChoices {
			if choice.ParentName!="" && foldQuestion(choice.ParentName)==foldQuestion(q) {parents=append(parents,choice)}
		}
		if len(parents)==1{q=areaQuery(parents[0])}
		probe:=Route{Request:Request{AreaName:q,BoundaryCode:boundary}}
		var areas []AreaContext
		var err error
		if p.MarketIntent==IntentAdminAreaChildren { areas,err=s.tools.findProvinces(ctx,probe) }else{areas,err=s.tools.findMarketAreas(ctx,probe)}
		if err!=nil || len(areas)==0 || p.Kind=="comparison_area" && len(areas)!=1 { return req,false,err }
		if len(areas)>1 {
			req.Question,req.BoundaryCode=p.OriginalQuestion,boundary
			req.AreaName,req.AreaNames=q,nil
			req.IndicatorCode,req.IndicatorQuery=p.IndicatorCode,p.IndicatorQuery
			req.Year,req.FromYear,req.ToYear,req.MarketHint=p.Year,p.FromYear,p.ToYear,p.MarketIntent
			return req,true,nil
		}
		req.AreaName=""
		req.AreaNames=[]string{areaQuery(areas[0])}
		if p.MarketIntent==IntentAdminAreaChildren {req.AreaName=areas[0].Name;req.AreaNames=nil}
		if p.Kind=="comparison_area" { req.AreaNames=append(append([]string(nil),p.AreaNames...),areaQuery(areas[0])) }
		req.Question,req.BoundaryCode=p.OriginalQuestion,boundary
		req.IndicatorCode,req.IndicatorQuery=p.IndicatorCode,p.IndicatorQuery
	case "indicator":
		if len([]rune(q))>100 || hasLegalQuestion(foldQuestion(q)) || s.standaloneTurn(ctx,req) { return req,false,nil }
		req.Question=p.OriginalQuestion
		req.AreaName,req.AreaNames,req.BoundaryCode=p.AreaName,p.AreaNames,p.BoundaryCode
		req.IndicatorCode,req.IndicatorQuery="",q
		if p.TemporalScope!=nil{req.TemporalScope=p.TemporalScope}
	default:
		return req,false,nil
	}
	req.Year,req.FromYear,req.ToYear,req.MarketHint=p.Year,p.FromYear,p.ToYear,p.MarketIntent
	return req,true,nil
}

func (s *Service) marketFollowUp(ctx context.Context, req Request,state ConversationState)(Request,error) {
	m:=state.Market
	if m==nil || state.LastIntent==IntentLegalLookup { return req,nil }
	if state.LastIntent == IntentOSMNearby {
		if carried, ok := carryOSMRadius(req, m); ok {
			return carried, nil
		}
	}
	if isSpatialOSMIntent(osmAdvancedIntent(req.Question)) || namedOSMDetailQuestion(req.Question) {
		return req, nil
	}
	n:=foldQuestion(req.Question)
	explicitBoundary,mixedBoundary:=questionBoundary(n)
	if mixedBoundary{return req,nil}
	if yearText:=slot(yearFollow,n);yearText!="" && isOSMIntent(state.LastIntent) &&
	    len(m.Areas)==1 && len(m.OSMFeatureTypes)>0 {
		year,_:=strconv.Atoi(yearText)
		if year<1800 || year>2200{return req,nil}
		scope,problem:=inputTemporalScope(req)
		if problem!=""{return req,nil}
		scope.DataAsOf,scope.SnapshotID=yearEnd(int16(year)),0
		if scope.BoundaryCode==""{scope.BoundaryCode=m.Areas[0].BoundaryCode}
		req.BoundaryCode,req.TemporalScope=scope.BoundaryCode,&scope
		req.AreaName,req.Year=areaQuery(m.Areas[0]),0
		req.OSMFeatureTypes=append([]string(nil),m.OSMFeatureTypes...)
		req.MarketHint=state.LastIntent
		if state.LastIntent==IntentOSMFeatureDetail {req.MarketHint=IntentOSMFeatureList}
		return req,nil
	}
	if state.LastIntent==IntentIndicatorRanking && m.IndicatorCode!="" {
		rankFollow:=strings.TrimPrefix(n,"con ")
		if rankFollow=="thap nhat" || rankFollow=="nho nhat" || rankFollow=="cao nhat" || rankFollow=="lon nhat" ||
			rankFollow=="dung thu may" || rankFollow=="xep thu may" {
			target:=hasPhrase(n,"dung thu may","xep thu may")
			if target && len(m.Areas)!=1 {return req,nil}
			req.IndicatorCode,req.Year,req.BoundaryCode=m.IndicatorCode,m.Year,m.BoundaryCode
			req.MarketHint,req.RankLevel,req.RankLimit=IntentIndicatorRanking,m.RankLevel,m.RankLimit
			req.RankOrder=m.RankOrder
			if hasPhrase(n,"thap nhat","nho nhat"){req.RankOrder="asc"}
			if hasPhrase(n,"cao nhat","lon nhat","dung thu may","xep thu may"){req.RankOrder="desc"}
			req.RankTarget=target
			if len(m.Areas)==1 {req.AreaName=areaQuery(m.Areas[0])}
			return req,nil
		}
	}
	if len(m.Areas)==0 {
		if isOSMIntent(state.LastIntent) && requestsDatedOSM(req.TemporalScope) && len(m.OSMFeatureTypes)>0 &&
			strings.HasPrefix(n,"con ") && s.tools.ListProvinces!=nil {
			name:=strings.TrimSuffix(strings.TrimPrefix(n,"con ")," thi sao")
			areas,err:=s.tools.findMarketAreas(ctx,Route{Request:Request{AreaName:name,BoundaryCode:req.BoundaryCode}})
			if err!=nil{return req,err}
			if len(areas)==1{
				req.AreaName,req.OSMFeatureTypes=areaQuery(areas[0]),append([]string(nil),m.OSMFeatureTypes...)
				req.MarketHint=state.LastIntent
			}
		}
		return req,nil
	}
	base:=m.Areas[0]
	boundary:=base.BoundaryCode
	if boundary=="" { boundary=req.BoundaryCode }
	if explicitBoundary!="" && len(m.Areas)==1 && state.LastIntent==IntentAreaSnapshot &&
		m.IndicatorCode!="" && isBoundaryOnlyFollowUp(n) {
		req.BoundaryCode,req.MarketHint=explicitBoundary,IntentAreaSnapshot
		req.IndicatorCode,req.Year=m.IndicatorCode,m.Year
		// Resolve again by name in the requested dataset. A ward's old name
		// is not a reliable crosswalk, so ask for it rather than assume.
		if base.AdminLevel==1 && req.AreaName=="" && len(req.AreaNames)==0{req.AreaName=areaQuery(base)}
		return req,nil
	}
	pick:=func(area AreaContext){
		req.AreaName,req.BoundaryCode=areaQuery(area),boundary
		req.IndicatorCode,req.Year=m.IndicatorCode,m.Year
	}
	// A new topic may reuse the locality, never stale OSM types or metrics.
	fresh,prompt:=routeQuestion(req)
	if prompt==ambiguousIntentPrompt && s.tools.ResolveIndicator!=nil && !CanUseMarketHistory(req.Question) && !osmDetailQuestion(n) {
		terms,err:=s.tools.ResolveIndicator.Terms(ctx)
		if err!=nil{return req,err}
		if len(tools.MatchTerms(terms,req.Question))>0 {
			req.IndicatorQuery=req.Question
			fresh,prompt=routeQuestion(req)
		}
	}
	if prompt=="" && !isOSMIntent(fresh.Intent) && !bareComparisonFollowUp(n,req) {
		newBoundary:=explicitBoundary!="" && explicitBoundary!=boundary
		sameBoundary:=fresh.BoundaryCode=="" || boundary=="" || fresh.BoundaryCode==boundary
		if len(m.Areas)==1 && usesLocalityContext(fresh.Intent) && req.AreaName=="" && len(req.AreaNames)==0 &&
			s.tools.ListProvinces!=nil && (sameBoundary || newBoundary && base.AdminLevel==1) {
			var areas []AreaContext
			var err error
			if fresh.Intent == IntentAdminAreaChildren {
				areas,err=s.tools.findProvinces(ctx,fresh)
			} else {
				areas,err=s.tools.findMarketAreas(ctx,fresh)
			}
			if err!=nil{return req,err}
			if len(areas)==0 && (!namedWardMention(n) || fresh.Intent == IntentAdminAreaChildren) {
				req.AreaName,req.BoundaryCode=areaQuery(base),boundary
				if explicitBoundary!=""{req.BoundaryCode=explicitBoundary}
			}
		}
		return req,nil
	}
	if explicitBoundary!="" && explicitBoundary!=boundary{return req,nil}
	if len(m.Areas)==1 && (isOSMIntent(state.LastIntent) || state.LastIntent==IntentAreaProfile ||
		state.LastIntent==IntentLocalityOverview || state.LastIntent==IntentLocalityNeighbors || isAdminIntent(state.LastIntent)) {
		types:=osmTypes(n)
		list,detail:=osmListQuestion(n),osmDetailQuestion(n)
		ordinal,_:=strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(n,"chi tiet "),"so ")))
		if ordinal>0 && ordinal<=min(12,len(m.FeatureIDs)) {
			pick(base);req.Year=0;req.MarketHint=IntentOSMFeatureDetail;req.FeatureID=m.FeatureIDs[ordinal-1]
			req.OSMFeatureTypes=m.OSMFeatureTypes
			return req,nil
		}
		if len(types)>0 || (detail && isOSMIntent(state.LastIntent)) ||
			(list && isOSMIntent(state.LastIntent) && hasPhrase(n,"liet ke","danh sach","co nhung gi","nhung cai nao")) {
			probe:=Route{Request:Request{Question:req.Question,BoundaryCode:req.BoundaryCode}}
			explicit,err:=s.tools.findMarketAreas(ctx,probe)
			if err!=nil{return req,err}
			if len(explicit)>0 || wardLanguage(n) && !hasPhrase(n,"o xa nao","o phuong nao","xa do","phuong do") {return req,nil}
			pick(base);req.Year=0
			if len(types)==0{types=m.OSMFeatureTypes}
			req.OSMFeatureTypes=types
			switch {
			case detail:
				req.MarketHint=IntentOSMFeatureDetail
				if slot(quotedFeatureName,req.Question)=="" && slot(namedFeatureHint,req.Question)==""{req.FeatureID=m.LastFeatureID}
			case list:req.MarketHint=IntentOSMFeatureList
			default:req.MarketHint=IntentOSMFact
			}
			return req,nil
		}
		if prompt!="" && (isOSMIntent(state.LastIntent) || state.LastIntent==IntentAreaProfile ||
			state.LastIntent==IntentLocalityOverview || state.LastIntent==IntentLocalityNeighbors) &&
			len(strings.Fields(n))<=8 && !hasPhrase(n,"con","chuyen sang") {
			areas,err:=s.tools.findMarketAreas(ctx,Route{Request:Request{AreaName:req.Question,BoundaryCode:boundary}})
			if err!=nil{return req,err}
			if len(areas)==1 {
				pick(areas[0]); req.Year=0; req.OSMFeatureTypes=m.OSMFeatureTypes;req.MarketHint=state.LastIntent
				if req.MarketHint==IntentOSMFeatureDetail{req.MarketHint=IntentOSMFeatureList}
				if req.MarketHint==IntentAreaProfile{req.ProfileSections=m.ProfileSections}
				return req,nil
			}
		}
	}
	if from,to:=parseMarketRange(req.Question); from>0 && m.IndicatorCode!="" &&
		(hasPhrase(n,"tu","giai doan") && (strings.HasPrefix(n,"tu ")||strings.HasPrefix(n,"giai doan "))) {
		pick(base)
		req.FromYear,req.ToYear,req.MarketHint=from,to,IntentIndicatorSeries
		return req,nil
	}
	switch {
	case slot(yearFollow,n)!="":
		y,_:=strconv.Atoi(slot(yearFollow,n))
		if y<1800 || y>2200 || m.IndicatorCode=="" { return req,nil }
		pick(base)
		req.Year,req.MarketHint=int16(y),IntentAreaSnapshot
		if state.LastIntent==IntentIndicatorComparison {
			req.MarketHint=IntentIndicatorComparison
			for _,area:=range m.Areas { req.AreaNames=append(req.AreaNames,areaQuery(area)) }
		}
	case n=="so voi nam truoc":
		if m.IndicatorCode=="" || m.Year<=1800 || len(m.Areas)!=1 { return req,nil }
		pick(base)
		req.MarketHint,req.FromYear,req.ToYear=IntentIndicatorSeries,m.Year-1,m.Year
	case n=="con ben kia thi sao" || n=="con ben kia" || n=="con tinh kia":
		if len(m.Areas)!=2 || m.IndicatorCode=="" { return req,nil }
		pick(m.Areas[1])
		req.MarketHint=IntentAreaSnapshot
	case len(m.Areas)==1 && hasPhrase(n,"tinh do","thanh pho do","xa do","phuong do","dia ban do","noi do"):
		req.AreaName,req.BoundaryCode=areaQuery(base),boundary
	case strings.HasPrefix(n,"so voi ") || strings.HasPrefix(n,"chuyen sang ") || strings.HasPrefix(n,"con "):
		if s.tools.ListProvinces==nil { return req,nil }
		name:=strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(n,"so voi "),"chuyen sang "),"con ")," thi sao")
		areas,err:=s.tools.findMarketAreas(ctx,Route{Request:Request{AreaName:name,BoundaryCode:boundary}})
		if err!=nil || len(areas)!=1 { return req,err }
		pick(areas[0])
		switch {
		case strings.HasPrefix(n,"so voi ") && m.IndicatorCode!="":
			req.AreaNames=[]string{areaQuery(base),areaQuery(areas[0])}
			if state.LastIntent==IntentIndicatorSeries {req.FromYear,req.ToYear=m.FromYear,m.ToYear}
			req.Year,req.MarketHint=0,IntentIndicatorComparison
		case state.LastIntent==IntentAreaProfile:
			req.MarketHint,req.ProfileSections=IntentAreaProfile,m.ProfileSections
		case isOSMIntent(state.LastIntent):
			req.MarketHint,req.OSMFeatureTypes,req.Year=state.LastIntent,m.OSMFeatureTypes,0
			if req.MarketHint==IntentOSMFeatureDetail{req.MarketHint=IntentOSMFeatureList}
		case state.LastIntent==IntentIndicatorSeries:
			req.MarketHint,req.FromYear,req.ToYear=IntentIndicatorSeries,m.FromYear,m.ToYear
		default:
			req.MarketHint=IntentAreaSnapshot
		}
	}
	return req,nil
}

func bareComparisonFollowUp(n string,req Request)bool{
	if !strings.HasPrefix(n,"so voi ") || req.IndicatorCode!="" || req.IndicatorQuery!="" {return false}
	code,multiple:=indicatorFromQuestion(n)
	return code=="" && !multiple && !hasPhrase(n,"dien tich","chi tieu","grdp","doanh thu","ty le")
}

func usesLocalityContext(intent Intent)bool{
	switch intent{
	case IntentAreaSnapshot,IntentAreaProfile,IntentIndicatorSeries,IntentIndicatorComparison,
		IntentAreaHighlights,IntentIndicatorAvailableYears,IntentIndicatorCatalog,IntentLocalityNeighbors,IntentLocalityOverview,IntentGeographyLookup,IntentAdminAreaChildren:
		return true
	}
	return false
}

func namedWardMention(n string)bool{
	n=" "+n+" "
	for _,generic:=range []string{"xa phuong","xa va phuong","cac xa","cac phuong","nhung xa","nhung phuong",
		"xa nao","phuong nao","xa do","phuong do","xa nay","phuong nay"}{
		n=strings.ReplaceAll(n," "+generic+" "," ")
	}
	return wardLanguage(n)
}

var osmRadiusFollowPattern = regexp.MustCompile(`(?i)^\s*(?:(?:còn|con|trong bán kính|trong ban kinh|bán kính|ban kinh)\s+)?([0-9]{1,3}(?:[,.][0-9]{1,3})?)\s*(km|m)\s*[?.!]*\s*$`)

func carryOSMRadius(req Request, previous *MarketContext) (Request, bool) {
	if previous == nil || len(previous.OSMFeatureTypes) == 0 ||
		(previous.OSMAnchorFeatureID <= 0 && len(previous.Areas) != 1) ||
		req.AreaName != "" || len(req.AreaNames) != 0 ||
		(req.BoundaryCode != "" && previous.BoundaryCode != "" && req.BoundaryCode != previous.BoundaryCode) {
		return req, false
	}
	parts := osmRadiusFollowPattern.FindStringSubmatch(req.Question)
	if len(parts) != 3 {
		return req, false
	}
	radius, err := strconv.ParseFloat(strings.ReplaceAll(parts[1], ",", "."), 64)
	if err != nil || radius <= 0 {
		return req, false
	}
	if strings.EqualFold(parts[2], "m") {
		radius /= 1000
	}
	req.MarketHint, req.OSMRadiusKM = IntentOSMNearby, radius
	req.OSMFeatureTypes = append([]string(nil), previous.OSMFeatureTypes...)
	req.OSMAnchorFeatureID, req.OSMAnchorLabel = previous.OSMAnchorFeatureID, previous.OSMAnchorLabel
	if previous.BoundaryCode != "" {
		req.BoundaryCode = previous.BoundaryCode
	}
	if len(previous.Areas) == 1 {
		req.AreaName = areaQuery(previous.Areas[0])
	}
	return req, true
}
