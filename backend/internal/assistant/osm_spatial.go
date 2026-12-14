package assistant

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"app/internal/domains"
)

func (t Toolset) resolveNamedOSM(ctx context.Context, boundary string, areaID int64, query namedOSMQuery) ([]domains.OSMFeature,error) {
	types:=[]string{string(query.kind)}
	if t.OSMSpatial==nil || t.OSMSpatial.Reader==nil {return nil,errors.New("thiếu công cụ OpenStreetMap")}
	for _,name:=range []string{query.full,query.tail}{
		if name==""{continue}
		rows,err:=t.OSMSpatial.Reader.SearchNamedOSM(ctx,boundary,areaID,name,types)
		if err!=nil||len(rows)>0{return rows,err}
	}
	return nil,nil
}

func osmNamedChoice(area AreaContext, rows []domains.OSMFeature, purpose string) Result {
	if len(rows)==0 {
		return Result{Status:"insufficient_evidence",Message:"Không tìm thấy "+purpose+" theo tên trong dữ liệu OpenStreetMap đang có."}
	}
	out:=Result{Status:"needs_clarification",Message:"Có nhiều đối tượng khớp "+purpose+". Hãy ghi thêm địa bàn hoặc tên đầy đủ; chưa chọn thay bạn."}
	for i,row:=range rows{
		e:=osmEvidence(area,row)
		e.ID=fmt.Sprintf("O%d",i+1)
		out.Evidence=append(out.Evidence,e)
		out.Claims=append(out.Claims,Claim{Text:e.OSM.Label+" · "+row.OSMType+" "+strconv.FormatInt(row.OSMID,10),EvidenceIDs:[]string{e.ID}})
	}
	return out
}

func (t Toolset) osmExplicitArea(ctx context.Context, route Route, question string) (AreaContext,*Result,error) {
	probe:=route
	probe.Question=question
	areas,err:=t.findMarketAreas(ctx,probe)
	if err!=nil{return AreaContext{},nil,err}
	if len(areas)==1 {
		a:=areas[0]
		if a.BoundaryCode==""{a.BoundaryCode=route.BoundaryCode}
		return a,nil,nil
	}
	result:=pendingMarket(route,"area","Hãy ghi rõ một tỉnh, xã hoặc phường làm địa bàn tra cứu.",nil)
	if len(areas)>1{
		result.Areas=candidateAreas(areas)
		result.Pending.AreaChoices=areas[:min(10,len(areas))]
	}
	return AreaContext{},&result,nil
}

func (t Toolset) answerNamedOSMRequest(ctx context.Context,route Route)(Result,error){
	if route.Year!=0{return Result{Status:"insufficient_evidence",Message:"Kho OpenStreetMap hiện không hỗ trợ tra theo năm."},nil}
	query:=parseNamedOSM(route.Question)
	if query.full==""{return clarification("Hãy nêu tên đầy đủ của đối tượng OpenStreetMap."),nil}
	area:=AreaContext{BoundaryCode:route.BoundaryCode}
	n:=foldQuestion(route.Question)
	scope:=""
	// A province-like part of a POI name is not a geographic filter.
	for _, marker:=range []string{" tai phuong "," o phuong "," tai xa "," o xa "," tai tinh "," o tinh "," tai thanh pho "," o thanh pho "} {
		if i:=strings.LastIndex(n,marker);i>=0 {
			candidate:=strings.TrimSpace(n[i+len(" tai "):])
			if strings.HasPrefix(marker," o ") {candidate=strings.TrimSpace(n[i+len(" o "):])}
			if !hasPhrase(candidate,"nao"){scope=candidate;break}
		}
	}
	if route.AreaName!=""||len(route.AreaNames)>0||scope!=""{
		var stop *Result
		var err error
		area,stop,err=t.osmExplicitArea(ctx,route,scope)
		if err!=nil{return Result{},err}
		if stop!=nil{return *stop,nil}
	}
	rows,err:=t.resolveNamedOSM(ctx,area.BoundaryCode,area.ID,query)
	if err!=nil{return Result{},err}
	if len(rows)!=1{return osmNamedChoice(area,rows,"đối tượng được hỏi"),nil}
	out,err:=t.spatialOSMDetail(ctx,route,area,rows[0].ID)
	out.Market=&MarketContext{BoundaryCode:area.BoundaryCode,LastFeatureID:rows[0].ID,FeatureIDs:[]int64{rows[0].ID},
		OSMFeatureTypes:[]string{rows[0].FeatureType}}
	if area.ID>0 {out.Market.Areas=[]AreaContext{area}}
	return out,err
}

func osmCoordinate(value float64) string {
	// Coordinates use five places for a useful map point, not metric display precision.
	return strings.ReplaceAll(strconv.FormatFloat(math.Abs(value),'f',5,64),".",",")
}

func (t Toolset) spatialOSMDetail(ctx context.Context,route Route,area AreaContext,id int64)(Result,error){
	if t.OSMSpatial==nil||t.OSMSpatial.Reader==nil{return Result{},errors.New("thiếu công cụ OpenStreetMap")}
	geometry,err:=t.OSMSpatial.Reader.OSMGeometry(ctx,area.BoundaryCode,area.ID,id)
	if errors.Is(err,domains.ErrOSMFeatureNotFound){return Result{Status:"insufficient_evidence",Message:"Đối tượng không có trong phạm vi OpenStreetMap đã chọn."},nil}
	if err!=nil{return Result{},err}
	f,err:=t.OSMSpatial.Reader.GetFeatureByID(ctx,id)
	if err!=nil{return Result{},err}
	e:=osmEvidence(area,f.OSMFeature)
	e.ID="O1"
	out:=Result{Status:"answered",Message:e.OSM.Label+" · OpenStreetMap",Evidence:[]Evidence{e}}
	lonDir,latDir:="Đ","B"
	if geometry.Longitude<0{lonDir="T"}
	if geometry.Latitude<0{latDir="N"}
	coords:=fmt.Sprintf("%s° %s, %s° %s",osmCoordinate(geometry.Longitude),lonDir,osmCoordinate(geometry.Latitude),latDir)
	out.Claims=append(out.Claims,sectionClaim("Vị trí","Tọa độ điểm đại diện",coords,"O1"))
	n:=foldQuestion(route.Question)
	var address []string
	for _,key:=range []string{"addr:housenumber","addr:street","addr:ward","addr:district","addr:city"}{
		if v:=strings.TrimSpace(f.Tags[key]);v!=""{address=append(address,v)}
	}
	if len(address)>0 {
		label:="Địa chỉ ghi trên OpenStreetMap"
		if f.Tags["addr:street"]=="" || f.Tags["addr:housenumber"]==""{label="Thông tin địa chỉ ghi trên OpenStreetMap (không đầy đủ)"}
		out.Claims=append(out.Claims,sectionClaim("Vị trí",label,strings.Join(address,", "),"O1"))
	} else if hasPhrase(n,"dia chi") {
		out.Message+=" · Chưa có địa chỉ được ghi trong bản đồ."
	}
	if geometry.AreaKM2>0 {
		out.Claims=append(out.Claims,sectionClaim("Quy mô","Toàn bộ polygon OSM",approximateMeasure(geometry.AreaKM2,"km²"),"O1"))
		if geometry.HasMembership && geometry.IntersectionAreaKM2>0{
			out.Claims=append(out.Claims,sectionClaim("Quy mô","Phần nằm trong "+areaLabel(area),approximateMeasure(geometry.IntersectionAreaKM2,"km²"),"O1"))
		}
		out.Message+=" · Diện tích đo từ bản đồ, không phải diện tích pháp lý."
	} else if hasPhrase(n,"rong bao nhieu","dien tich","rong") {
		out.Message+=" · Đối tượng chưa có polygon OSM để đo diện tích."
	}
	if t.OSMFeatures!=nil && hasPhrase(n,"o xa nao","o phuong nao","thuoc xa nao","thuoc phuong nao") {
		wards,err:=t.OSMFeatures.Wards(ctx,area.BoundaryCode,area.ID,id)
		if err!=nil{return Result{},err}
		var names []string
		for _,w:=range wards {names=append(names,w.FullName)}
		if len(names)>0{out.Claims=append(out.Claims,sectionClaim("Vị trí","Giao với địa giới xã/phường",strings.Join(names,", "),"O1"))
		}else{out.Message+=" · Chưa có liên kết địa giới cấp xã/phường."}
	}
	if operator:=strings.TrimSpace(f.Tags["operator"]);operator!=""{out.Claims=append(out.Claims,sectionClaim("Thông tin","Đơn vị vận hành ghi trên bản đồ",operator,"O1"))}
	return out,nil
}

func (t Toolset) answerSpatialOSM(ctx context.Context,route Route)(Result,error){
	if route.Year!=0 || hasPhrase(foldQuestion(route.Question),"truoc sap nhap","nam truoc") {
		return Result{Status:"insufficient_evidence",Message:"Kho chỉ có bản OpenStreetMap đang nạp, không hỗ trợ truy vấn OSM tại thời điểm quá khứ."},nil
	}
	if t.OSMSpatial==nil||t.OSMSpatial.Reader==nil{return Result{},errors.New("thiếu công cụ OpenStreetMap")}
	n := foldQuestion(route.Question)
	if hasPhrase(n,"theo duong bo","di duong bo","duong di","lai xe","di bo","phut di xe","mat bao lau") ||
		(route.Intent == IntentOSMDistance && hasPhrase(n,"duong bo")) {
		return Result{Status:"insufficient_evidence",Message:"Chưa có nguồn định tuyến để tính đường đi hoặc thời gian di chuyển. Có thể hỏi khoảng cách đường thẳng."},nil
	}
	switch route.Intent {
	case IntentOSMNearby:return t.answerNearbyOSM(ctx,route)
	case IntentOSMDistance:return t.answerDistanceOSM(ctx,route)
	case IntentOSMRanking:return t.answerRankOSM(ctx,route)
	default:return Result{},errors.New("nhánh không gian OpenStreetMap không được hỗ trợ")
	}
}

func (t Toolset) spatialAnchor(ctx context.Context,route Route,phrase string)(domains.OSMSpatialAnchor,AreaContext,string,*Result,error){
	if route.OSMAnchorFeatureID>0{
		return domains.OSMSpatialAnchor{FeatureID:route.OSMAnchorFeatureID},AreaContext{BoundaryCode:route.BoundaryCode},
			route.OSMAnchorLabel,nil,nil
	}
	if q:=parseNamedOSM(phrase);q.full!=""{
		rows,err:=t.resolveNamedOSM(ctx,route.BoundaryCode,0,q)
		if err!=nil{return domains.OSMSpatialAnchor{},AreaContext{},"",nil,err}
		if len(rows)!=1{
			stop:=osmNamedChoice(AreaContext{},rows,"mốc đo")
			return domains.OSMSpatialAnchor{},AreaContext{},"",&stop,nil
		}
		return domains.OSMSpatialAnchor{FeatureID:rows[0].ID},AreaContext{BoundaryCode:route.BoundaryCode},rows[0].Name,nil,nil
	}
	area,stop,err:=t.osmExplicitArea(ctx,route,phrase)
	return domains.OSMSpatialAnchor{AreaID:area.ID},area,areaLabel(area),stop,err
}

func (t Toolset) answerNearbyOSM(ctx context.Context,route Route)(Result,error){
	n:=foldQuestion(route.Question)
	types:=osmNearbyTargetTypes(n)
	if len(types)==0{types=route.OSMFeatureTypes}
	if len(types)==0{return clarification("Bạn muốn tìm loại đối tượng nào trong bán kính này?"),nil}
	radius,found:=osmNearbyRadius(route.Question)
	if route.OSMRadiusKM>0{radius,found=route.OSMRadiusKM,true}
	nearest:=hasPhrase(n,"gan nhat")
	if !found && !nearest{return clarification("Bạn muốn tìm trong bán kính bao nhiêu km?"),nil}
	if !found && nearest{radius=100}
	if radius<0.001||radius>100{return clarification("Hãy chọn bán kính từ 1 m đến 100 km."),nil}
	if len(osmRadiusValue.FindAllString(route.Question,2))>1{
		return clarification("Hãy chọn một bán kính cho mỗi lượt tra cứu."),nil
	}
	phrase:=n
	if i:=firstOSMTerm(n,"gan","xung quanh","quanh");i<len(n) {
		phrase=strings.TrimSpace(n[i:])
		if co:=strings.Index(phrase," co ");co>0{phrase=phrase[:co]}
	} else if nearest {
		if i:=firstOSMTerm(n,"gan nhat");i<len(n){phrase=n[i:]}
	} else if i:=firstOSMTerm(n,"tu");i<len(n){
		phrase=strings.TrimSpace(n[i+len("tu"):])
		if co:=strings.Index(phrase," co ");co>=0{phrase=phrase[:co]}
	}
	anchor,area,label,stop,err:=t.spatialAnchor(ctx,route,phrase)
	if err!=nil{return Result{},err}
	if stop!=nil{return *stop,nil}
	if label==""{label="mốc đã chọn"}
	limit:=int32(12)
	if nearest{limit=1}
	rows,err:=t.OSMSpatial.Reader.NearbyOSM(ctx,area.BoundaryCode,anchor,types,radius*1000,limit)
	if err!=nil{return Result{},err}
	state:=&MarketContext{BoundaryCode:area.BoundaryCode,OSMFeatureTypes:types,OSMAnchorFeatureID:anchor.FeatureID,OSMAnchorLabel:label}
	if area.ID>0{state.Areas=[]AreaContext{area}}
	scope:="Trong bán kính "+distanceLabel(radius*1000)+" từ điểm đại diện "+label
	out:=Result{Status:"answered",Message:scope+" · Đường thẳng tới phần gần nhất của hình học OSM, không phải đường đi.",Market:state}
	if len(rows.Items)>0 {
		if !nearest{
			out.Message+= " Tìm thấy "+formatOSMCount(rows.Total)+" đối tượng trên bản đồ."
			if rows.Total>int64(len(rows.Items)){out.Message+=" Hiển thị "+formatOSMCount(int64(len(rows.Items)))+" đối tượng gần nhất."}
		}
		for i,row:=range rows.Items{
			e:=osmEvidence(AreaContext{BoundaryCode:area.BoundaryCode},row.OSMFeature)
			e.ID=fmt.Sprintf("N%d",i+1)
			e.DisplayValue=distanceLabel(row.Measure)
			out.Evidence=append(out.Evidence,e)
			out.Claims=append(out.Claims,sectionClaim("Trong bán kính",e.OSM.Label,e.DisplayValue,e.ID))
		}
	} else {
		out.Status="insufficient_evidence"
		out.Message+=" Chưa tìm thấy đối tượng OSM phù hợp trong bán kính này."
	}
	// A mixture of a municipal count and a radius search is two different scopes.
	if i:=firstOSMTerm(n,"va");i<len(n) && hasPhrase(n[:i],"bao nhieu","so luong"){
		part:=strings.TrimSpace(n[:i])
		countArea,countStop,err:=t.osmExplicitArea(ctx,route,part)
		if err!=nil{return Result{},err}
		countTypes:=osmTypes(part)
		if countStop!=nil || len(countTypes)==0 {out.Message+=" Chưa xác định được phạm vi riêng cho phần đếm.";return out,nil}
		count,err:=t.osmFacts(ctx,countArea,countTypes,0)
		if err!=nil{return Result{},err}
		if len(count.Claims)>0 {
			for j:=range count.Claims {count.Claims[j].Section="Số đối tượng trong "+areaLabel(countArea)}
			out.Claims=append(count.Claims,out.Claims...)
			out.Evidence=append(count.Evidence,out.Evidence...)
			out.Status="answered"
			out.Message+=" Số đối tượng OSM không phải danh mục chính thức; nhóm bệnh viện có thể gồm trạm y tế được gắn thẻ tương tự."
		}else{out.Message+=" Chưa có kết quả cho phần đếm trong địa bàn."}
	}
	return out,nil
}

func distanceLabel(metres float64)string{
	if metres==0{return "0 m (điểm mốc nằm trên hình học OSM)"}
	if metres<1000{return quantity(metres,"m")}
	return quantity(metres/1000,"km")
}

func (t Toolset) answerDistanceOSM(ctx context.Context,route Route)(Result,error){
	parts:=osmDistanceArgs.FindStringSubmatch(foldQuestion(route.Question))
	if len(parts)!=3{return clarification("Hãy ghi rõ điểm đi và tên địa điểm OSM đích, ví dụ sân bay Nội Bài."),nil}
	q:=parseNamedOSM(parts[2])
	if q.full==""{return clarification("Hãy ghi rõ tên đối tượng OSM nơi đến."),nil}
	anchor,area,label,stop,err:=t.spatialAnchor(ctx,route,parts[1])
	if err!=nil{return Result{},err}
	if stop!=nil{return *stop,nil}
	targets,err:=t.resolveNamedOSM(ctx,area.BoundaryCode,0,q)
	if err!=nil{return Result{},err}
	if len(targets)!=1{return osmNamedChoice(area,targets,"địa điểm đến"),nil}
	if targets[0].ID==anchor.FeatureID{return clarification("Chọn hai địa điểm khác nhau."),nil}
	d,err:=t.OSMSpatial.Reader.DistanceToOSM(ctx,area.BoundaryCode,anchor,targets[0].ID)
	if errors.Is(err,domains.ErrOSMFeatureNotFound){return Result{Status:"insufficient_evidence",Message:"Thiếu hình học điểm đi hoặc đích để đo."},nil}
	if err!=nil{return Result{},err}
	e:=osmEvidence(AreaContext{BoundaryCode:area.BoundaryCode},targets[0]);e.ID="D1"
	e.DisplayValue=distanceLabel(d.RepresentativeMetres)
	out:=Result{Status:"answered",Message:label+" → "+e.OSM.Label+" · Đường thẳng theo dữ liệu bản đồ, không phải khoảng cách đường bộ.",
		Evidence:[]Evidence{e},Claims:[]Claim{sectionClaim("Khoảng cách đường thẳng","Giữa hai điểm đại diện",distanceLabel(d.RepresentativeMetres),"D1")}}
	if math.Abs(d.RepresentativeMetres-d.NearestMetres) > 1{
		out.Claims=append(out.Claims,sectionClaim("Khoảng cách đường thẳng","Tới phần gần nhất của hình học đích",distanceLabel(d.NearestMetres),"D1"))
	}
	out.Market=&MarketContext{BoundaryCode:area.BoundaryCode}
	if area.ID>0{out.Market.Areas=[]AreaContext{area}}
	return out,nil
}

func (t Toolset) answerRankOSM(ctx context.Context,route Route)(Result,error){
	n:=foldQuestion(route.Question)
	if hasPhrase(n,"nho nhat","thap nhat","tang dan"){return clarification("Công cụ hiện xếp từ lớn/cao đến nhỏ/thấp; chưa hỗ trợ tìm nhỏ/thấp nhất."),nil}
	area,stop,err:=t.osmExplicitArea(ctx,route,route.Question)
	if err!=nil{return Result{},err}
	if stop!=nil{return *stop,nil}
	metric,unit,title:="area","km²","Hồ và hồ chứa theo diện tích phần nằm trong địa bàn"
	if hasPhrase(n,"nui","dinh","do cao","chieu cao"){
		metric,unit,title="elevation","m","Đỉnh theo độ cao gắn thẻ trên OpenStreetMap"
	}
	limit:=osmRankLimit(n)
	if limit<1||limit>20{return clarification("Chọn tối đa 20 đối tượng."),nil}
	rows,err:=t.OSMSpatial.Reader.RankOSM(ctx,area.BoundaryCode,area.ID,metric,limit)
	if err!=nil{return Result{},err}
	state:=&MarketContext{Areas:[]AreaContext{area},BoundaryCode:area.BoundaryCode}
	if len(rows.Items)==0{return Result{Status:"insufficient_evidence",Message:"Chưa có số đo OpenStreetMap phù hợp để xếp hạng tại "+areaLabel(area)+".",Market:state},nil}
	out:=Result{Status:"answered",Message:title+" · "+areaLabel(area)+". Có số đo cho "+formatOSMCount(rows.Measured)+"/"+formatOSMCount(rows.Total)+" đối tượng trong dữ liệu OSM, không phải xếp hạng đầy đủ ngoài thực tế.",Market:state}
	for i,row:=range rows.Items{
		e:=osmEvidence(area,row.OSMFeature);e.ID=fmt.Sprintf("R%d",i+1)
		e.DisplayValue=quantity(row.Measure,unit)
		out.Evidence=append(out.Evidence,e)
		out.Claims=append(out.Claims,sectionClaim("Xếp hạng OpenStreetMap",fmt.Sprintf("%d. %s",i+1,e.OSM.Label),e.DisplayValue,e.ID))
	}
	return out,nil
}