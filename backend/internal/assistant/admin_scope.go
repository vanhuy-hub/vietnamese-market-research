package assistant

import (
	"context"
	"fmt"
	"strings"

	"app/internal/assistant/tools"
	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"
)

type wardReader interface {
	MatchAssistantWards(context.Context,dbgen.MatchAssistantWardsParams)([]dbgen.MatchAssistantWardsRow,error)
}

func isAdminIntent(i Intent)bool { return i==IntentGeographyLookup || i==IntentAdminAreaChildren }

func wardLanguage(q string)bool{
	n:=" "+foldQuestion(q)+" "
	for _,phrase:=range []string{"dia phuong","phuong tien","phuong phap","xa hoi"}{n=strings.ReplaceAll(n," "+phrase+" "," ")}
	return hasPhrase(strings.TrimSpace(n),"xa","phuong","thi tran","dac khu")
}

func (t Toolset) findMarketAreas(ctx context.Context,route Route)([]AreaContext,error){
	names:=route.AreaNames
	if len(names)==0 && route.AreaName!="" {names=[]string{route.AreaName}}
	if len(names)==0 {names=[]string{route.Question}}
	var result []AreaContext
	seen:=map[int64]bool{}
	for _,q:=range names {
		probe:=route
		probe.AreaNames=nil
		probe.Question=q
		if route.AreaName!="" || len(route.AreaNames)>0 {probe.AreaName=q}
		var matches []AreaContext
		var err error
		if wardLanguage(q) {
			matches,err=t.findWards(ctx,probe,q,false)
		} else {
			matches,err=t.findProvinces(ctx,probe)
			// Bare ward names are searched exactly only in a location slot.
			if err==nil && len(matches)==0 && probe.AreaName!="" {
				matches,err=t.findWards(ctx,probe,q,true)
			}
		}
		if err!=nil{return nil,err}
		if len(matches)==0{return nil,nil}
		for _,area:=range matches {
			if !seen[area.ID] {seen[area.ID]=true;result=append(result,area)}
		}
	}
	return result,nil
}

func (t Toolset) findWards(ctx context.Context,probe Route,q string,bare bool)([]AreaContext,error){
	if t.Wards==nil{return nil,nil}
	wardName,parentText,hasParent:=strings.Cut(q,",")
	parentProbe:=Route{Request:Request{Question:q,BoundaryCode:probe.BoundaryCode}}
	if hasParent {
		parentProbe.Question=parentText
	}
	parents,err:=t.findProvinces(ctx,parentProbe)
	if err!=nil{return nil,err}
	var parentID int64
	if len(parents)==1 {
		parent:=parents[0]
		parentID=parent.ID
		if bare && !hasParent {
			// "Quế Võ Bắc Ninh" is also a valid location-only reply.
			for _,label:=range []string{areaText(parent.FullName),areaText(parent.Name)}{
				if label==""{continue}
				if before,ok:=strings.CutSuffix(areaText(wardName)," "+label);ok{
					wardName,hasParent=before,true
					break
				}
			}
			if !hasParent {parentID=0}
		}
	} else if hasParent && bare {
		return nil,nil
	}
	question:=q
	if bare {
		wardName=strings.TrimSpace(wardName)
		if wardName=="" || len([]rune(wardName))>100 {return nil,nil}
		// SQL matches prefixed names. Probe supported types and keep exact
		// short names, not prefixes such as "Phù" in "Phù Lãng".
		question="xã "+wardName+", phường "+wardName+", thị trấn "+wardName+", đặc khu "+wardName
	}
	rows,err:=t.Wards.MatchAssistantWards(ctx,dbgen.MatchAssistantWardsParams{
		BoundaryCode:probe.BoundaryCode,Question:question,ParentAreaID:parentID,
	})
	if err!=nil{return nil,fmt.Errorf("tìm xã/phường: %w",err)}
	var matches []AreaContext
	for _,row:=range rows {
		if bare && areaText(row.Name)!=areaText(wardName) {continue}
		if !bare && probe.AreaName!="" && areaText(wardName)!=areaText(row.FullName) {
			a:=AreaContext{Name:row.Name,FullName:row.FullName,AdminLevel:3,AdminType:row.AdminType}
			if areaText(wardName)!=areaText(areaQuery(a)) {continue}
		}
		matches=append(matches,AreaContext{ID:row.ID,Code:row.Code,Name:row.Name,FullName:row.FullName,
			AdminLevel:row.AdminLevel,AdminType:row.AdminType,BoundaryCode:row.BoundaryCode,ParentID:row.ParentID,ParentName:row.ParentName})
	}
	return matches,nil
}

func areaLabel(a AreaContext) string {
	name:=a.FullName
	if name=="" {name=a.Name}
	if a.AdminLevel==3 && a.ParentName!="" {return name+" · "+a.ParentName}
	return name
}

func areaQuery(a AreaContext)string{
	if a.AdminLevel!=3 {return a.Name}
	name:=a.FullName
	if !wardLanguage(name) {
		prefix:="xã "
		switch a.AdminType{case "ward":prefix="phường ";case "township":prefix="thị trấn ";case "special_zone":prefix="đặc khu "}
		name=prefix+a.Name
	}
	if a.ParentName!="" {name+=", "+a.ParentName}
	return name
}

func candidateAreas(areas []AreaContext)[]tools.AdminAreaCandidate{
	out:=make([]tools.AdminAreaCandidate,0,min(10,len(areas)))
	for _,a:=range areas[:min(10,len(areas))] {
		item:=tools.AdminAreaCandidate{ID:a.ID,Code:a.Code,Name:a.Name,FullName:a.FullName,AdminLevel:a.AdminLevel}
		if a.ParentID>0 {id:=a.ParentID;parent:=a.ParentName;item.ParentID=&id;item.ParentName=&parent}
		out=append(out,item)
	}
	return out
}

func (t Toolset) adminLookup(ctx context.Context,route Route)(Result,error){
	if route.Intent==IntentAdminAreaChildren {
		probe:=route
		if route.AreaName!="" && wardLanguage(route.AreaName){return clarification("Hãy chọn tỉnh/thành phố cha."),nil}
		areas,err:=t.findProvinces(ctx,probe)
		if err!=nil{return Result{},err}
		if len(areas)!=1 {return pendingMarket(route,"area","Bạn muốn liệt kê xã/phường của tỉnh nào?",nil),nil}
		area:=areas[0]
		if adminChildCountQuestion(foldQuestion(route.Question)) {
			return t.adminCountAnswer(ctx, route, area)
		}
		if t.ListWards == nil {
			return clarification("Chưa bật danh mục xã/phường."), nil
		}
		items,err:=t.ListWards(ctx,route.BoundaryCode,area.Code)
		if err!=nil{return Result{},err}
		n:=foldQuestion(route.Question)
		wardOnly:=hasPhrase(n,"cac phuong","danh sach phuong","gom nhung phuong","ten cac phuong")&&!hasPhrase(n,"xa phuong","xa va phuong")
		communeOnly:=hasPhrase(n,"cac xa","danh sach xa","gom nhung xa","ten cac xa")&&!hasPhrase(n,"xa phuong","xa va phuong","cac phuong")
		if wardOnly || communeOnly {
			filtered:=items[:0]
			for _,item:=range items{if wardOnly && item.AdminType=="ward" || communeOnly && item.AdminType=="commune"{filtered=append(filtered,item)}}
			items=filtered
		}
		out:=Result{Status:"answered",Message:fmt.Sprintf("%s: %d đơn vị phù hợp trong bộ địa giới đang dùng.",area.Name,len(items)),
			Market:&MarketContext{Areas:areas}}
		if len(items)==0{return noMarketData(area.Name),nil}
		if len(items)>20 {out.Message+=" Hiện 20 đơn vị đầu."}
		for i,item:=range items[:min(20,len(items))] {
			ref:=tools.MarketAreaReference{ID:item.ID,Code:item.Code,Name:item.Name,FullName:item.FullName,
				AdminLevel:item.AdminLevel,AdminType:item.AdminType,BoundaryCode:route.BoundaryCode,ParentName:area.Name}
			id:=fmt.Sprintf("G%d",i+1)
			out.Evidence=append(out.Evidence,Evidence{ID:id,Kind:"geography",Area:&ref})
			out.Claims=append(out.Claims,Claim{Text:ref.FullName+": "+ref.Code+".",EvidenceIDs:[]string{id}})
		}
		return out,nil
	}
	areas,err:=t.findMarketAreas(ctx,route)
	if err!=nil{return Result{},err}
	if len(areas)!=1 {
		out:=pendingMarket(route,"area","Hãy ghi rõ tên và tỉnh/thành phố cha của xã/phường.",nil)
		if len(areas)>1 {out.Areas=candidateAreas(areas);out.Pending.AreaChoices=areas[:min(10,len(areas))]}
		return out,nil
	}
	a:=areas[0]
	if adminExtraQuestion(foldQuestion(route.Question)) {
		return t.adminExtraAnswer(ctx, route, a)
	}
	ref:=tools.MarketAreaReference{ID:a.ID,Code:a.Code,Name:a.Name,FullName:a.FullName,AdminLevel:a.AdminLevel,BoundaryCode:a.BoundaryCode,ParentName:a.ParentName}
	n:=foldQuestion(route.Question)
	if t.GetAdminArea!=nil && hasPhrase(n,"thong tin hanh chinh","dia gioi xa","dia gioi phuong","thuoc tinh nao") {
		detail,err:=t.GetAdminArea(ctx,a.BoundaryCode,a.ID)
		if err!=nil{return Result{},err}
		ref.BoundaryCode,ref.BoundaryName=detail.BoundaryCode,detail.BoundaryName
		if detail.ParentName!=nil{a.ParentName=*detail.ParentName;ref.ParentName=a.ParentName}
		a.BoundaryCode=ref.BoundaryCode
		areas[0]=a
	}
	if a.Code==""{return Result{Status:"insufficient_evidence",Message:"Danh mục địa giới chưa có mã hành chính của địa bàn này."},nil}
	claim:=areaLabel(a)+": mã hành chính "+a.Code+"."
	if ref.BoundaryName!=""{claim+=" Bộ địa giới: "+ref.BoundaryName+"."}
	return Result{Status:"answered",Market:&MarketContext{Areas:areas},
		Evidence:[]Evidence{{ID:"G1",Kind:"geography",Area:&ref}},
		Claims:[]Claim{{Text:claim,EvidenceIDs:[]string{"G1"}}}},nil
}

type wardLister func(context.Context,string,string)([]domains.WardSummary,error)

func duplicateWardNames(areas []AreaContext)bool{
	seen:=map[string]bool{}
	for _,a:=range areas {
		key:=foldQuestion(a.Name)
		if a.AdminLevel==3 && seen[key]{return true}
		seen[key]=true
	}
	return false
}

func explicitBoundariesMatch(areas []AreaContext)bool{
	if len(areas)<2{return true}
	for _,a:=range areas[1:] {
		if a.AdminLevel!=areas[0].AdminLevel || (strings.TrimSpace(a.BoundaryCode)!="" && strings.TrimSpace(areas[0].BoundaryCode)!="" && a.BoundaryCode!=areas[0].BoundaryCode){return false}
	}
	return true
}
