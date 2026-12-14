package assistant

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"app/internal/assistant/tools"
	"app/internal/domains"
)

func isOSMIntent(i Intent)bool{return i==IntentOSMFact || i==IntentOSMFeatureList || i==IntentOSMFeatureDetail || isSpatialOSMIntent(i)}

func childAreasQuestion(q string)bool{
	return hasPhrase(q,"cac xa","cac phuong","danh sach xa","danh sach phuong","gom nhung xa","gom nhung phuong","ten cac xa","ten cac phuong") &&
		!hasPhrase(q,"benh vien","san bay","truong hoc","duong sat","dan so","dien tich")
}
func osmListQuestion(q string)bool{
	return !hasPhrase(q,"bao nhieu","so luong","tong chieu dai","tong dien tich") &&
		(strings.HasPrefix(q,"cac ") || hasPhrase(q,"co nhung","gom nhung","danh sach","liet ke","ten cac","nao","ten cu the"))
}
func osmDetailQuestion(q string)bool{
	return hasPhrase(q,"chi tiet","dia chi","thong tin ve","o xa nao","o phuong nao")
}
var namedFeatureHint=regexp.MustCompile(`(?i)\b(?:sân bay|bệnh viện|trường đại học|ga đường sắt|cảng|hồ)\s+(.+?)\s*(?:,| ở | tại | trong |\?|$)`)
var quotedFeatureName = regexp.MustCompile(`["“]([^"”]{2,100})["”]`)

func osmEvidence(area AreaContext,f domains.OSMFeature) Evidence{
	var ref *tools.MarketAreaReference
	if area.ID>0 {ref=&tools.MarketAreaReference{ID:area.ID,Code:area.Code,Name:area.Name,FullName:area.FullName,AdminLevel:area.AdminLevel,BoundaryCode:area.BoundaryCode,ParentName:area.ParentName}}
	label:=strings.TrimSpace(f.Name)
	if label==""{label="Chưa có tên trong OpenStreetMap"}
	link:=""
	switch f.OSMType {
	case "n","node": link=fmt.Sprintf("https://www.openstreetmap.org/node/%d",f.OSMID)
	case "w","way": link=fmt.Sprintf("https://www.openstreetmap.org/way/%d",f.OSMID)
	case "r","relation": link=fmt.Sprintf("https://www.openstreetmap.org/relation/%d",f.OSMID)
	}
	return Evidence{Kind:"osm",Area:ref,OSM:&OSMEvidence{FeatureType:f.FeatureType,Label:label,FeatureCount:1,Snapshot:f.SourceSnapshot,FeatureID:f.ID,FeatureURL:link,IsFeature:true}}
}

func (t Toolset) answerOSMCatalog(ctx context.Context,route Route,area AreaContext,state *MarketContext)(Result,error){
	if route.Year!=0 {return Result{Status:"insufficient_evidence",Message:"Kho OpenStreetMap hiện không hỗ trợ tra theo năm."},nil}
	if t.OSMFeatures==nil{return Result{},errors.New("thiếu tool danh mục OpenStreetMap")}
	search:=route.FeatureSearch
	if search=="" {search=slot(quotedFeatureName,route.Question)}
	if search=="" && route.Intent==IntentOSMFeatureDetail && !hasPhrase(foldQuestion(route.Question),"o xa nao","o phuong nao") {
		search=slot(namedFeatureHint,route.Question)
		if len([]rune(search))>100 {search=""}
	}
	featureID:=route.FeatureID
	if featureID<=0 {
		if len(route.OSMFeatureTypes)==0 {return clarification("Chọn loại đối tượng, ví dụ sân bay, bệnh viện hoặc hồ."),nil}
		if route.Intent==IntentOSMFeatureDetail && search=="" {return clarification("Hãy chọn số thứ tự từ danh sách hoặc ghi tên đối tượng trong dấu ngoặc kép."),nil}
		list,err:=t.OSMFeatures.Execute(ctx,area.BoundaryCode,domains.AreaOSMFeatureFilter{AreaID:area.ID,FeatureTypes:route.OSMFeatureTypes,SearchName:search,Limit:12})
		if err!=nil{return Result{},fmt.Errorf("liệt kê OpenStreetMap: %w",err)}
		if len(list.Features)==0{return Result{Status:"insufficient_evidence",Message:"Chưa tìm thấy đối tượng phù hợp trên OpenStreetMap tại "+areaLabel(area)+"."},nil}
		if route.Intent==IntentOSMFeatureDetail && len(list.Features)==1 {featureID=list.Features[0].ID} else {
			result:=Result{Status:"answered",Message:fmt.Sprintf("%s: %s đối tượng trên OpenStreetMap.",areaLabel(area),formatOSMCount(list.Total))}
			if list.Total>int64(len(list.Features)){result.Message+=fmt.Sprintf(" Hiện %d đối tượng đầu.",len(list.Features))}
			for i,f:=range list.Features {
				e:=osmEvidence(area,f);e.ID=fmt.Sprintf("O%d",i+1)
				label:=e.OSM.Label
				if f.Subtype!="" {label+=" ("+f.Subtype+")"}
				state.FeatureIDs=append(state.FeatureIDs,f.ID)
				result.Evidence=append(result.Evidence,e)
				result.Claims=append(result.Claims,Claim{Text:fmt.Sprintf("%d. %s",i+1,label),EvidenceIDs:[]string{e.ID}})
			}
			if len(state.FeatureIDs)==1 {state.LastFeatureID=state.FeatureIDs[0]}
			result.Message+=" Đây là dữ liệu bản đồ, không phải danh mục chính thức."
			return result,nil
		}
	}
	if t.OSMSpatial!=nil && t.OSMSpatial.Reader!=nil {
		out,err:=t.spatialOSMDetail(ctx,route,area,featureID)
		if err==nil && out.Status=="answered" && len(out.Evidence)>0 && out.Evidence[0].OSM!=nil {
			state.LastFeatureID,state.FeatureIDs,state.OSMFeatureTypes=featureID,[]int64{featureID},[]string{out.Evidence[0].OSM.FeatureType}
		}
		return out,err
	}
	f,err:=t.OSMFeatures.Detail(ctx,area.BoundaryCode,area.ID,featureID)
	if errors.Is(err,domains.ErrOSMFeatureNotFound){return Result{Status:"insufficient_evidence",Message:"Không tìm thấy đối tượng trong địa bàn đã chọn."},nil}
	if err!=nil{return Result{},err}
	state.LastFeatureID,state.FeatureIDs,state.OSMFeatureTypes=f.ID,[]int64{f.ID},[]string{f.FeatureType}
	e:=osmEvidence(area,f.OSMFeature);e.ID="O1"
	label:=e.OSM.Label
	if f.Subtype!=""{label+=" · "+f.Subtype}
	address:=strings.TrimSpace(strings.Join([]string{f.Tags["addr:housenumber"],f.Tags["addr:street"],f.Tags["addr:ward"]}," "))
	if address!=""{label+=". Địa chỉ trên OpenStreetMap: "+address+"."}
	if hasPhrase(foldQuestion(route.Question),"o xa nao","o phuong nao") {
		wards,err:=t.OSMFeatures.Wards(ctx,area.BoundaryCode,area.ID,f.ID)
		if err!=nil{return Result{},err}
		var names []string
		for _,ward:=range wards{names=append(names,ward.FullName)}
		if len(names)>0 {label+=". Giao với địa giới: "+strings.Join(names,", ")+"."}else{label+=". Chưa có liên kết địa giới cấp xã/phường trong kho bản đồ."}
	}
	if operator:=f.Tags["operator"];operator!=""{label+=". Đơn vị vận hành trên bản đồ: "+operator+"."}
	return Result{Status:"answered",Message:areaLabel(area)+" · OpenStreetMap",Evidence:[]Evidence{e},Claims:[]Claim{{Text:label,EvidenceIDs:[]string{e.ID}}}},nil
}
