package mcpbridge

import (
    "app/internal/assistant"
    "app/internal/assistant/tools"
    "app/internal/mcpagent"
    "encoding/json"
    "fmt"
    "math"
    "regexp"
    "strconv"
    "strings"
    "unicode"
    "unicode/utf8"
)

const fallbackMaxClaims=32
const fallbackMaxRunes=16000

// Only the bridge's server-projected evidence may be rendered. Provenance is
// established by the MCP caller, not supplied by the model or user.
func renderEvidenceFallback(question,domain string,evidence []assistant.Evidence,provenance map[string]string)[]assistant.Claim{
    q:=foldText(question);if q==""||len(provenance)==0{return nil}
    var out []assistant.Claim;seen:=map[string]bool{};ids:=map[string]bool{};budget:=0
    rankScope:=verifiedIncomeRankScope(q,evidence,provenance)
    ambiguous:=ambiguousFallbackNames(q,evidence,provenance)
    // Compute ambiguity and rank context over the full verified set first.
    // Decision questions use the same criterion-aware subset as Composer so
    // a fallback cannot drown one candidate's demographics in land rows.
    if domain=="advisory" || hasWords(q,"nen chon","muon mo","nen mo","de mo","co nen","uu tien khao sat","chon dia diem") {
        evidence=compactDecisionFallback(question,evidence,provenance)
    }
    // Request-relevant evidence only. Never infer completeness from array size.
    for _,e:=range evidence{
        tool:=provenance[e.ID];if tool==""||e.ID==""||ids[e.ID]{continue}
        if e.Area!=nil&&ambiguous[foldText(e.Area.Name)]{continue}
        // The legacy annual-rank projector carries parent scope in a separate
        // validated summary rather than each typed row. Bind only one exact,
        // complete batch of income cells to that verified parent.
        if rankScope[e.ID]&&e.Area!=nil{area:=*e.Area;area.ParentName="Đà Nẵng";area.AdminLevel=3;e.Area=&area}
        c,ok:=renderEvidenceRow(q,question,domain,e,tool);if !ok||strings.TrimSpace(c.Text)==""{continue}
        key:=foldText(c.Text);if seen[key]{continue}
        n:=utf8.RuneCountInString(c.Text);if n>2500||budget+n>fallbackMaxRunes{continue}
        c.EvidenceIDs=[]string{e.ID};out=append(out,c);seen[key]=true;ids[e.ID]=true;budget+=n
        if len(out)>=fallbackMaxClaims{break}
    }
    return out
}


// Only reorder/select server-projected evidence IDs. Never render the
// compacted model representation or treat a selected source as a valid fact
// without the existing renderer's relevance and provenance checks.
func compactDecisionFallback(question string, evidence []assistant.Evidence, provenance map[string]string) []assistant.Evidence {
    sources:=make([]mcpagent.Evidence,0,len(evidence))
    available:=make(map[string]assistant.Evidence,len(evidence))
    for _,e:=range evidence {
        if e.ID=="" || provenance[e.ID]=="" {continue}
        data,err:=json.Marshal(e);if err!=nil {continue}
        sources=append(sources,mcpagent.Evidence{ID:e.ID, Tool:provenance[e.ID], Data:data})
        available[e.ID]=e
    }
    chosen:=mcpagent.CompactComposerEvidence(question,sources)
    rows:=make([]assistant.Evidence,0,len(chosen))
    for _,source:=range chosen {
        if e,ok:=available[source.ID];ok && source.Tool==provenance[source.ID] {rows=append(rows,e)}
    }
    return rows
}

var incomeScopeRE=regexp.MustCompile(`^Thu nhập bình quân đầu người năm ([0-9]{4}) · Thành phố Đà Nẵng · [0-9]+ địa bàn có dữ liệu được xếp hạng, hiển thị ([0-9]+)\.`)
func verifiedIncomeRankScope(q string,evidence []assistant.Evidence,provenance map[string]string)map[string]bool{
    if !fallbackRank(q)||!hasWords(q,"thu nhap")||!hasWords(q,"da nang")||!hasWords(q,"xa phuong","cac phuong","cac xa","top 5 xa","top 10 xa"){return nil}
    var summary []string
    for _,e:=range evidence{if provenance[e.ID]!="query_indicators"||e.Kind!="catalog"{continue};if m:=incomeScopeRE.FindStringSubmatch(e.CatalogText);len(m)==3{if summary!=nil{return nil};summary=m}}
    if summary==nil{return nil};yr,_:=strconv.Atoi(summary[1]);count,_:=strconv.Atoi(summary[2]);if count<1||count>20||yr<1800||yr>2200{return nil}
    ids:=map[string]bool{};places:=map[int64]bool{};source:=""
    for _,e:=range evidence{if provenance[e.ID]!="query_indicators"||e.Observation==nil||e.Observation.IndicatorCode!="income_per_capita_annual"||!strings.HasPrefix(e.DisplayValue,"Hạng "){continue};o:=e.Observation;a:=e.Area
        if a==nil||a.ID<=0||places[a.ID]||int(o.Year)!=yr||a.BoundaryCode!="vn_admin_2025_34"||!(strings.HasPrefix(foldText(a.FullName),"phuong ")||strings.HasPrefix(foldText(a.FullName),"xa ")||strings.HasPrefix(foldText(a.FullName),"dac khu "))||o.Source.Name==""|| (source!=""&&source!=o.Source.Name){return nil};source=o.Source.Name;places[a.ID]=true;ids[e.ID]=true
    };if len(ids)!=count{return nil};return ids
}

func safeMetricNumber(v float64)bool{return !math.IsNaN(v)&&!math.IsInf(v,0)}
func fallbackCollection(q string)bool{return hasWords(q,"liet ke","danh sach","xep hang","top","cao nhat","thap nhat","nhieu nhat","it nhat","nhung phuong nao","nhung xa nao","cac phuong","cac xa","loc","tren","duoi","lon hon","nho hon","phan bo","theo nhom")}
func fallbackRank(q string)bool{return hasWords(q,"xep hang","top","cao nhat","thap nhat","nhieu nhat","it nhat","thu may","hang may","lon nhat","nho nhat")}
func fallbackThreshold(q string)bool{return hasWords(q,"loc","tren","duoi","lon hon","nho hon","it nhat","nhieu hon","khong qua","vuot")}
func fallbackAdvisory(q string)bool{return hasWords(q,"dau tu","nen mo","de mo","sang loc","tiem nang","khao sat","phu hop","lua chon","de xuat")}
func fallbackAreaName(a *tools.MarketAreaReference)string{if a==nil{return ""};if a.FullName!=""{return a.FullName};return a.Name}
func fallbackAreaMatch(q string,a *tools.MarketAreaReference,allowList bool)bool{
    if a==nil||a.ID<=0||fallbackAreaName(a)==""{return false}
    n:=foldText(a.Name);full:=foldText(a.FullName)
    if n!=""&& !strings.HasPrefix(n,"phuong ")&&!strings.HasPrefix(n,"xa ") {
        if hasWords(q,"phuong "+n)&&!(a.AdminType=="ward"||strings.HasPrefix(full,"phuong ")){return false}
        if hasWords(q,"xa "+n)&&!(a.AdminType=="commune"||strings.HasPrefix(full,"xa ")){return false}
    }
    if a.AdminLevel==3&&a.ParentName!=""&&hasWords(q,"da nang")&&!hasWords(q,"so sanh","doi chieu")&&!hasWords(foldText(a.ParentName),"da nang"){return false}

    for _,n:=range []string{a.FullName,a.Name}{n=foldText(n);if n!=""&&hasWords(q,n){return true}}
    if allowList&&fallbackCollection(q){
        // A generic ward-list question can use a verified parent from the
        // source. Do not use this shortcut when an explicit place qualifier
        // is present but mismatched, or when the parent is absent.
        if a.AdminLevel==3 && a.BoundaryCode=="vn_admin_2025_34"&&foldText(a.ParentName)=="da nang" && !hasWords(q,"tai","thuoc","o","tren dia ban","trong tinh","trong thanh pho") && ((a.AdminType=="ward" && hasWords(q,"nhung phuong nao co","cac phuong co","phuong nao co"))||(a.AdminType=="commune" && hasWords(q,"nhung xa nao co","cac xa co","xa nao co"))){return true}
        if p:=foldText(a.ParentName);p!=""&&hasWords(q,p){return true}
        // National ranking questions explicitly request the province level.
        if a.AdminLevel==1&&hasWords(q,"tinh thanh","tinh nao","ca nuoc","toan quoc"){return true}
    }
    return false
}
// Multiple exact candidates for the same named locality are not resolved
// merely because one downstream tool returned measurements.
func ambiguousFallbackNames(q string,evidence []assistant.Evidence,p map[string]string)map[string]bool{
    groups:=map[string]map[int64]bool{};out:=map[string]bool{}
    for _,e:=range evidence{if p[e.ID]!="resolve_admin_area"&&p[e.ID]!="resolve_admin_area_at_date"{continue};a:=e.Area;if a==nil||!fallbackAreaMatch(q,a,false){continue};name:=foldText(a.Name);if name==""{continue};if groups[name]==nil{groups[name]=map[int64]bool{}};groups[name][a.ID]=true}
    for n,ids:=range groups{if len(ids)>1{out[n]=true}};return out
}
func metricFamilies(q string)[]string{
    var out []string
    tests:=[]struct{kind string; terms []string}{
        {"density",[]string{"mat do dan so","mat do"}}, {"population",[]string{"dan so","dan cu","dong dan","nguoi dan"}},
        {"area",[]string{"dien tich"}}, {"income",[]string{"thu nhap","suc mua"}}, {"fdi",[]string{"fdi","von dau tu nuoc ngoai"}},
        {"freight",[]string{"hang hoa","van chuyen","logistics"}}, {"enterprise",[]string{"doanh nghiep","cong ty"}},
        {"grdp",[]string{"grdp","tong san pham tren dia ban"}}, {"rain",[]string{"luong mua","mua"}},
        {"retail",[]string{"ban le","thuong mai dich vu","doanh thu"}}, {"labor",[]string{"lao dong","viec lam"}},
        {"soil",[]string{"tho nhuong","dat dai","dat trong","ph","dat set"}},
    }
    for _,t:=range tests{if hasWords(q,t.terms...){out=append(out,t.kind)}};return out
}
func metricKind(code,name string)string{
    n:=foldText(code+" "+name)
    switch{
    case hasWords(n,"population density","mat do dan so"):return "density"
    case hasWords(n,"population","dan so"):return "population"
    case hasWords(n,"income","thu nhap"):return "income"
    case hasWords(n,"fdi"):return "fdi"
    case hasWords(n,"freight","hang hoa van chuyen","khoi luong hang hoa"):return "freight"
    case hasWords(n,"enterprise","enterprises","doanh nghiep"):return "enterprise"
    case hasWords(n,"grdp"):return "grdp"
    case hasWords(n,"precipitation","luong mua"):return "rain"
    case hasWords(n,"retail","ban le"):return "retail"
    case hasWords(n,"labor","lao dong"):return "labor"
    case hasWords(n,"soil","tho nhuong"):return "soil"
    case hasWords(n,"area","dien tich"):return "area"
    };return ""
}
func fallbackMetricMatch(q,code,name string)bool{
    kind:=metricKind(code,name)
    for _,f:=range metricFamilies(q){if kind==f{
        // 'Mật độ dân số' alone is not a request for population headcount.
        if kind=="population"&&hasWords(q,"mat do dan so")&&!hasWords(q,"dan so va","dan so dien tich","dan so lac","dong dan","dan cu","nguoi dan"){continue}
        return true
    }}
    n:=foldText(name);return n!=""&&len(n)>4&&hasWords(q,n)
}
var fallbackYearRE=regexp.MustCompile(`\b(?:nam|year)\s+([12][0-9]{3})\b`)
func fallbackYearMatch(q string,year int16)bool{
    if hasWords(q,"xu huong","chuoi","cac nam","thay doi","qua cac nam","tu nam") {return true}
    yrs:=fallbackYearRE.FindAllStringSubmatch(q,-1);if len(yrs)==0{return true};for _,y:=range yrs{if y[1]==fmt.Sprint(year){return true}};return false
}
func fallbackTextLabel(e assistant.Evidence, section,text string)(assistant.Claim,bool){
    text=strings.TrimSpace(text);if text==""||strings.ContainsRune(text,0)||utf8.RuneCountInString(text)>2500{return assistant.Claim{},false}
    return assistant.Claim{Section:section,Text:text},true
}
func renderEvidenceRow(q,original,domain string,e assistant.Evidence,tool string)(assistant.Claim,bool){
    no:=assistant.Claim{}
    if e.Observation!=nil{
        o:=e.Observation
        switch tool{case "query_indicators","get_area_indicators","get_indicator_series","list_area_rankings","screen_areas","get_area_highlights","get_area_overview":default:return no,false}
        if o.IndicatorCode==""||o.IndicatorName==""||o.Unit==""||o.Year<=0||!safeMetricNumber(o.Value)||(o.Source.Name==""&&o.Source.Table==""){return no,false}
        if !fallbackMetricMatch(q,o.IndicatorCode,o.IndicatorName)&&!(fallbackAdvisory(q)&&hasWords(q,"kinh te","thi truong")){return no,false}
        if !fallbackYearMatch(q,o.Year)||!fallbackAreaMatch(q,e.Area,true){return no,false}
        // Avoid using a breakdown as the total. Expose only recognized empty dimensions.
        var dims map[string]json.RawMessage
        if len(o.Dimensions)>0&&string(o.Dimensions)!="null"&&(json.Unmarshal(o.Dimensions,&dims)!=nil||len(dims)>0){return no,false}
        source:=o.Source.Name;if source==""{source=o.Source.Table}
        digits:=2;if o.Unit=="người"||o.Unit=="doanh nghiệp"||o.Unit=="hồ sơ"{digits=0}
        value:=screenVNNumber(o.Value,digits)+" "+o.Unit
        rank:="";if strings.HasPrefix(e.DisplayValue,"Hạng "){if m:=fallbackRankRE.FindStringSubmatch(e.DisplayValue);len(m)==2{rank="Hạng "+m[1]+"; "}}
        label:=fallbackAreaName(e.Area)+" – "+o.IndicatorName
        text:=fmt.Sprintf("%s: %s%s (năm %d; nguồn %s).",label,rank,value,o.Year,source)
        if o.Source.DataOrigin=="harmonized"{text+=" Số liệu quy đổi theo địa giới nguồn."}
        return fallbackTextLabel(e,"Chỉ tiêu số liệu",text)
    }
    if e.OSM!=nil&&e.Kind=="osm"{return renderFallbackOSM(q,e,tool)}
    if e.Legal!=nil&&e.Kind=="legal"{return renderFallbackLegal(q,original,e,tool)}
    if e.Kind=="planning"{return renderFallbackPlanning(q,e,tool)}
    if e.Kind=="catalog"{
        switch tool{case "query_indicators","screen_areas","query_dataset","rank_enterprise_wards","search_enterprises","get_enterprise_statistics","compare_enterprise_areas","find_enterprises_nearby","get_enterprise_detail":return renderFallbackCatalog(q,e,tool)}
    }
    // GIS resolver candidates, catalogue/schema metadata, unrelated sources and
    // arbitrary tool logs are never rendered as factual answers.
    return no,false
}
var fallbackRankRE=regexp.MustCompile(`^Hạng ([1-9][0-9]*)\b`)
func osmAsk(q,typ string)bool{
    switch typ{
    case "airport":return hasWords(q,"san bay","hang khong")
    case "port":return hasWords(q,"cang","ben tau","ben pha","cang bien")
    case "education","university":return hasWords(q,"truong hoc","truong","giao duc","dai hoc","mam non")
    case "hospital","clinic":return hasWords(q,"benh vien","y te","phong kham")
    case "industrial_area":return hasWords(q,"khu cong nghiep","kcn")
    case "major_road","local_road","alley","local_transport":return hasWords(q,"duong","giao thong","ngo hem","ngo ngach")
    case "railway","railway_station":return hasWords(q,"duong sat","ga tau")
    case "waterway","water_body","spring_waterfall","wetland":return hasWords(q,"song","suoi","ho","ho chua","kenh","dat ngap nuoc","tai nguyen","tu nhien")
    case "mineral_site","protected_area","peak","beach","cave":return hasWords(q,"khoang san","mo","bao ton","dinh nui","bai bien","hang dong","tai nguyen","tu nhien")
    };return false
}
func renderFallbackOSM(q string,e assistant.Evidence,tool string)(assistant.Claim,bool){
    no:=assistant.Claim{};o:=e.OSM
    if o==nil||o.Snapshot==""||o.FeatureType==""{return no,false}
    broad:=hasWords(q,"co so ha tang","ha tang","tai nguyen thien nhien","dieu kien tu nhien")
    if !osmAsk(q,o.FeatureType)&&!broad{return no,false}
    if tool=="analyze_area_accessibility"{
        text:=strings.TrimSpace(e.CatalogText)
        if !hasWords(q,"khoang cach","gan nhat","duong chim bay","tiep can","kha nang ket noi")||!fallbackAreaMatch(q,e.Area,false)||!o.IsFeature||o.FeatureID<=0||!strings.Contains(text,"đường chim bay tới hình học")||!strings.Contains(text,"Không phải khoảng cách đường bộ")||!strings.Contains(text,"trong bán kính"){return no,false}
        return fallbackTextLabel(e,"Khoảng cách OSM tham khảo",text)
    }
    if tool=="get_area_osm_summary"||tool=="get_area_overview"{
        if !fallbackAreaMatch(q,e.Area,false)||o.FeatureCount<=0||o.IsFeature{return no,false}
        label:=o.Label;if label==""{label=o.FeatureType}
        text:=fmt.Sprintf("%s – %s: %s đối tượng OSM",fallbackAreaName(e.Area),label,screenVNNumber(float64(o.FeatureCount),0))
        if o.LengthKM!=nil&&safeMetricNumber(*o.LengthKM)&&*o.LengthKM>=0{text+="; chiều dài khoảng "+screenVNNumber(*o.LengthKM,2)+" km"}
        if o.AreaKM2!=nil&&safeMetricNumber(*o.AreaKM2)&&*o.AreaKM2>=0{if *o.AreaKM2>0&&*o.AreaKM2<0.01{text+="; diện tích khoảng "+screenVNNumber(*o.AreaKM2*1000000,2)+" m²"}else{text+="; diện tích khoảng "+screenVNNumber(*o.AreaKM2,2)+" km²"}}
        return fallbackTextLabel(e,"Dữ liệu bản đồ OSM",text+". Bản chụp "+o.Snapshot+"; không phải thống kê chính thức.")
    }
    // Feature projections lack a verified area reference for list calls. Do not
    // attach them to a locality or confuse a name match with radius/area scope.
    if tool=="list_nearby_osm"&&o.IsFeature&&o.FeatureID>0&&hasWords(q,"ban kinh","gan","xung quanh")&&strings.Contains(e.DisplayValue,"đường chim bay")&&o.Label!=""{
        return fallbackTextLabel(e,"Điểm OSM tham khảo",e.DisplayValue+". Bản chụp "+o.Snapshot+"; chưa xác nhận địa bàn từ dòng này.")
    }
    if (tool=="list_area_osm_features"||tool=="search_named_osm"||tool=="get_area_osm_feature")&&o.IsFeature&&o.FeatureID>0&&o.Label!=""&&fallbackAreaMatch(q,e.Area,false){return fallbackTextLabel(e,"Điểm OSM tham khảo",fallbackAreaName(e.Area)+": "+o.Label+" ("+o.Snapshot+"). Không phải danh mục chính thức.")}
    return no,false
}
var fallbackCitationRE=regexp.MustCompile(`(?i)\b[0-9]+/(?:[0-9]{4}/)?[\p{L}][\p{L}0-9-]*(?:/[\p{L}0-9-]+)?`)
var fallbackArticleRE=regexp.MustCompile(`\bdieu\s+([0-9]+)\b`)
func legalQuestion(q string)bool{return hasWords(q,"luat","nghi dinh","nghi quyet","thong tu","quyet dinh","dieu","khoan","phap ly","chinh sach","uu dai","ho tro","trach nhiem","thue","van ban")}
func renderFallbackLegal(q,original string,e assistant.Evidence,tool string)(assistant.Claim,bool){
    no:=assistant.Claim{};l:=e.Legal
    switch tool{case "search_legal_evidence","search_legal_documents_by_topic","search_investment_policies","get_legal_document_section":default:return no,false}
    if l==nil||!legalQuestion(q)||l.DocumentNumber==""||l.DocumentTitle==""||strings.TrimSpace(l.Content)==""||(l.Article==""&&l.PageFrom<=0){return no,false}
    citations:=fallbackCitationRE.FindAllString(original,-1);if len(citations)>0{matched:=false;for _,c:=range citations{if foldText(c)==foldText(l.DocumentNumber){matched=true}};if !matched{return no,false}}
    title:=foldText(l.DocumentTitle);named:=false
    for _,name:=range []string{"luat dat dai","luat bao ve moi truong","luat dau tu","luat doanh nghiep","luat quan ly thue","luat quy hoach","luat thue thu nhap doanh nghiep"}{if hasWords(q,name){named=true;if !hasWords(title,name){return no,false}}}
    if m:=fallbackArticleRE.FindStringSubmatch(q);len(m)>1&&foldText(l.Article)!=m[1]{return no,false}
    if len(citations)==0&&!named&&!hasWords(q,title){
        content:=foldText(l.Content+" "+l.DocumentTitle); relevant:=false
        for _,phrase:=range []string{"khoi nghiep sang tao","tri tue nhan tao","vi mach ban dan","cong nghiep ho tro","ha tang khoa hoc","chuyen muc dich su dung dat","thu nhap doanh nghiep","bao ve moi truong","thue suat","logistics","kinh te tu nhan","ho tro doanh nghiep"}{if hasWords(q,phrase)&&hasWords(content,phrase){relevant=true}}
        if !relevant{return no,false}
    }
    content:=strings.TrimSpace(l.Content);r:=[]rune(content);clipped:=false;if len(r)>1650{content=string(r[:1650]);clipped=true}
    cite:=l.DocumentNumber+" – "+l.DocumentTitle
    if l.Article!=""{cite+=", Điều "+l.Article};if l.Clause!=""{cite+=", Khoản "+l.Clause};if l.PageFrom>0{cite+=fmt.Sprintf(", trang PDF %d",l.PageFrom);if l.PageTo>l.PageFrom{cite+=fmt.Sprintf("–%d",l.PageTo)}}
    text:=cite+": Trích đoạn nguồn"
    if clipped{text+=" (rút gọn)"};text+=" – "+content
    if clipped{text+="…"}
    text+="\nChỉ dùng để đọc nội dung nguồn; chưa xác nhận hiệu lực hoặc phạm vi áp dụng. Đối chiếu PDF nếu cần nguyên văn, bảng biểu hoặc số liệu chính xác."
    return fallbackTextLabel(e,"Trích đoạn pháp lý",text)
}


func planningLayerMatches(q,text string)bool{
    found:=false;match:=false
    for i:=0;i<=8;i++{if hasWords(q,fmt.Sprintf("lop %d",i)){found=true;if hasWords(text,fmt.Sprintf("lop %d",i)){match=true}}}
    if found{return match}
    if hasWords(q,"do an"){if hasWords(q,"phan khu"){return hasWords(text,"lop 8")};if hasWords(q,"chi tiet"){return hasWords(text,"lop 7")};return true}
    if hasWords(q,"chi tiet","quy hoach chung","phan khu"){
        return (hasWords(q,"chi tiet")&&hasWords(text,"lop 4","lop 0"))||(hasWords(q,"quy hoach chung")&&hasWords(text,"lop 5","lop 1"))||(hasWords(q,"phan khu")&&hasWords(text,"lop 6","lop 2"))
    };return true
}
func renderFallbackPlanning(q string,e assistant.Evidence,tool string)(assistant.Claim,bool){
    no:=assistant.Claim{};text:=strings.TrimSpace(e.CatalogText);t:=foldText(text)
    if !hasWords(q,"quy hoach","phan khu","loai dat","dat cong nghiep","dat o","do an","vung phu")||officialPlanningSource(e.SourceURL)==""||!planningLayerMatches(q,t){return no,false}
    switch tool{
    case "get_planning_coverage":
        // Projector context begins with the verified locality name and code.
        name,_,ok:=strings.Cut(text," (");if !ok||!hasWords(q,foldText(name))||!strings.Contains(text,planningAreaCaveat){return no,false}
        detail:=strings.Contains(text," Nhóm đất ")
        if detail {
            if hasWords(q,"do phu","ty le phu")&&!hasWords(q,"loai dat","nhom dat","co cau"){return no,false}
            for _,land:=range []string{"dat cong nghiep","dat o","dat thuong mai dich vu","dat nong nghiep"}{if hasWords(q,land){idx:=strings.Index(text," Nhóm đất ");if !hasWords(foldText(text[idx:]),land){return no,false}}}
            // The projector rounds areas. If a group reads 0 km², keep the
            // verbatim projected measurement but explicitly avoid inferring
            // exact zero without a precise source value.
            if strings.Contains(text," Diện tích: 0 km²."){text+=" Diện tích nhóm đất hiển thị 0 km² theo độ chính xác của nguồn đã chiếu; chưa xác định được diện tích nhỏ hơn từ dòng này."}
        }
        if !strings.Contains(text,"Diện tích phủ:")&&!strings.Contains(text,"Chiều dài phần tuyến")&&!strings.Contains(text,"Không có đối tượng khớp")&&!detail{return no,false}
    case "search_planning_projects":
        name,_,ok:=strings.Cut(text," (");if !ok||!hasWords(q,foldText(name))||!hasWords(q,"do an")||!strings.Contains(text,"Đồ án:")||!strings.Contains(text,planningAreaCaveat){return no,false}
    case "list_planning_layers":
        if !hasWords(q,"lop ban do","lop quy hoach","cac lop","nhung lop")||!strings.Contains(text,"ngày thu thập"){return no,false}
    case "query_dataset":
        if !strings.HasPrefix(text,"Dataset planning_")||!strings.Contains(text,planningAreaCaveat){return no,false}
        // Safer than printing arbitrary filter JSON. Extract only the
        // row's published names/scope and established metric label values.
        fields:=[]string{};for _,part:=range strings.Split(text,"; "){
            p:=strings.TrimSpace(part)
            if strings.HasPrefix(p,"ward_name: ")||strings.HasPrefix(p,"area_name: ")||strings.HasPrefix(p,"land_type_name: ")||strings.HasPrefix(p,"project_name: ")||strings.HasPrefix(p,"decision_number: ")||strings.HasPrefix(p,"Diện tích nhóm đất (km²): ")||strings.HasPrefix(p,"Số đối tượng: ")||strings.HasPrefix(p,"Số đồ án: ")||strings.HasPrefix(p,"Tỷ lệ diện tích nhóm đất"){
                // Ignore any semicolon tail containing an unparsed object.
                if strings.ContainsAny(p,"{}[]"){continue};fields=append(fields,p)
            }
        }
        if len(fields)<2{return no,false}
        if !fallbackCollection(q){matched:=false;for _,p:=range fields{if strings.HasPrefix(p,"ward_name:")||strings.HasPrefix(p,"area_name:"){name:=strings.Trim(strings.TrimSpace(strings.SplitN(p,":",2)[1]),`"`);if hasWords(q,foldText(name)){matched=true}}};if !matched{return no,false}}
        joined:=strings.Join(fields,"; ")
        for _,land:=range []string{"dat cong nghiep","dat o","dat thuong mai dich vu","dat nong nghiep"}{if hasWords(q,land)&&!hasWords(foldText(joined),land){return no,false}}
        layer:="";for i:=0;i<=8;i++{if hasWords(t,fmt.Sprintf("lop %d",i)){layer=fmt.Sprintf("Lớp %d: ",i);break}}
        text=layer+joined+". "+planningAreaCaveat
    default:return no,false
    }
    if strings.ContainsAny(text,"{}[]"){return no,false}
    return fallbackTextLabel(e,"Bản chụp quy hoạch",text)
}

func renderFallbackCatalog(q string,e assistant.Evidence,tool string)(assistant.Claim,bool){
    no:=assistant.Claim{};text:=strings.TrimSpace(e.CatalogText);t:=foldText(text)
    if text==""{return no,false}
    // A few trusted projectors intentionally use readable catalog facts for
    // snapshot/administrative observations, which have no statistical year.
    if tool=="query_indicators"||tool=="screen_areas"{
        metricMatch:=false;for _,f:=range metricFamilies(q){if fallbackMetricMatch(t,f,f){metricMatch=true}}
        // Also match names in the text rather than relying on code aliases.
        for _,f:=range metricFamilies(q){for _,g:=range metricFamilies(t){if f==g{metricMatch=true}}
            switch f{case "population":if hasWords(t,"danang map ward population"){metricMatch=true};case "density":if hasWords(t,"danang map ward population density"){metricMatch=true};case "income":if hasWords(t,"income per capita annual"){metricMatch=true}}
        }
        if !metricMatch{return no,false}
        if tool=="query_indicators"{
            if strings.HasPrefix(text,"Thu nhập bình quân đầu người năm ")&&strings.Contains(text,"địa bàn có dữ liệu được xếp hạng, hiển thị")&&fallbackRank(q)&&hasWords(q,"da nang")&&hasWords(t,"thanh pho da nang"){return fallbackTextLabel(e,"Phạm vi xếp hạng",text)}
            if strings.HasPrefix(text,"Phạm vi Đà Nẵng hiện tại, loại địa bàn ")&&strings.Contains(text,"địa bàn đủ dữ liệu để xếp hạng")&&fallbackRank(q){return fallbackTextLabel(e,"Phạm vi xếp hạng",text)}
            if e.Area!=nil&&fallbackAreaMatch(q,e.Area,true)&&strings.HasPrefix(text,fallbackAreaName(e.Area)+":")&&(strings.Contains(text,"chưa rõ kỳ thống kê")||strings.Contains(text,"Địa giới hiện tại (không phải kỳ thống kê)"))&&!strings.ContainsAny(text,"{}[]"){
                return fallbackTextLabel(e,"Chỉ tiêu xã/phường",text)
            }
            if fallbackRank(q)&&strings.Contains(text,": hạng ")&&strings.Contains(text,"chưa rõ kỳ thống kê")&&strings.Contains(text,"Phạm vi:")&&strings.Contains(text,"Nguồn:")&&!strings.ContainsAny(text,"{}[]"){
                // Legacy ward rank projection has no Area pointer; the
                // explicit list premise and stated parent scope are needed.
                if hasWords(q,"da nang")&&hasWords(t,"da nang"){return fallbackTextLabel(e,"Xếp hạng bản chụp",text)}
            }
        }else{
            if !fallbackThreshold(q){return no,false}
            if strings.HasPrefix(text,"Đà Nẵng hiện tại, loại địa bàn ")&&strings.Contains(text,"AND toàn bộ điều kiện")&&strings.Contains(text,"đủ dữ liệu")&&strings.Contains(text,"khớp")&&!strings.ContainsAny(text,"{}"){
                return fallbackTextLabel(e,"Phạm vi lọc AND",text)
            }
            if strings.HasPrefix(text,"Đà Nẵng, Bản chụp ")&&strings.Contains(text,"thỏa tất cả điều kiện")&&strings.Contains(text,"Đủ dữ liệu:")&&!strings.ContainsAny(text,"{}[]"){return fallbackTextLabel(e,"Phạm vi lọc",text)}
            if e.Area!=nil&&fallbackAreaMatch(q,e.Area,true)&&strings.Contains(text,"thỏa tất cả điều kiện:")&&strings.Contains(text,"nguồn ")&&!strings.ContainsAny(text,"{}[]"){return fallbackTextLabel(e,"Địa bàn thỏa điều kiện",text)}
            if e.Area!=nil&&strings.HasPrefix(text,fallbackAreaName(e.Area)+":")&&strings.Contains(text,"chưa rõ kỳ thống kê")&&strings.Contains(text,"Nguồn:")&&!strings.ContainsAny(text,"{}[]"){
                // The legacy snapshot-screen projector is itself bound to Da Nang.
                generic:=hasWords(q,"nhung xa phuong nao co","nhung phuong nao co","cac xa phuong co","cac phuong co")&&!hasWords(q,"tai","thuoc","o","tren dia ban","trong tinh","trong thanh pho")&&hasWords(t,"ban do da nang")
                if fallbackAreaMatch(q,e.Area,true)||generic{return fallbackTextLabel(e,"Địa bàn thỏa điều kiện",text)}
            }
        }
        return no,false
    }
    if !hasWords(q,"doanh nghiep","cong ty","ho so","co khi","det may","thuong mai","dich vu","nong nghiep","cong nghiep") {return no,false}
    if !strings.Contains(text,enterpriseCatalogNote){return no,false}
    // Render only the exact rows emitted by the validated enterprise projectors;
    // never expose or concatenate unrestricted raw JSON or rejected tool input.
    if strings.HasPrefix(text,"Địa bàn ")&&strings.Contains(text,"Số hồ sơ doanh nghiệp:")&&(tool=="query_dataset"||tool=="rank_enterprise_wards")&&fallbackCollection(q){
        first,_,_:=strings.Cut(text,". "+enterpriseCatalogNote);if strings.ContainsAny(first,"{}[]"){return no,false}
        if !enterpriseFilterMatches(q,text){return no,false}
        return fallbackTextLabel(e,"Phân bố hồ sơ doanh nghiệp",first+". "+enterpriseCatalogNote)
    }
    if (tool=="get_enterprise_statistics"||tool=="compare_enterprise_areas"||tool=="search_enterprises"||tool=="find_enterprises_nearby")&&strings.HasPrefix(text,enterpriseCatalogNote)&&strings.Contains(text,"; hồ sơ khớp bộ lọc:"){
        if !enterpriseFilterMatches(q,text){return no,false}
        start:=strings.Index(text," Địa bàn: ");if start<0{return no,false};part:=text[start+1:]
        location,_,ok:=strings.Cut(strings.TrimPrefix(part,"Địa bàn: "),"; bộ địa giới:");if !ok{return no,false}
        if location!=""&&!hasWords(q,foldText(location))&&!fallbackCollection(q){return no,false}
        // Summary fields precede group arrays. Preserve scoped 0 as a valid
        // count only from this explicit scope-valid projector, with caveat.
        if n:=strings.Index(part," Tối đa ");n>=0{part=part[:n]}
        if strings.ContainsAny(part,"{}[]"){return no,false}
        filter:="";if p:=strings.Index(text,"Bộ lọc ngành: ");p>=0{v:=text[p:];if end:=strings.Index(v,". ");end>=0{filter=v[:end+1]+" "}}
        return fallbackTextLabel(e,"Hồ sơ doanh nghiệp đã nhập",filter+part+" "+enterpriseCatalogNote)
    }
    if (tool=="search_enterprises"||tool=="get_enterprise_detail"||tool=="find_enterprises_nearby")&&strings.Contains(text," Hồ sơ: ")&&enterpriseFilterMatches(q,text){
        _,raw,ok:=strings.Cut(text," Hồ sơ: ");if !ok{return no,false}
        var row map[string]json.RawMessage;if json.Unmarshal([]byte(raw),&row)!=nil{return no,false}
        get:=func(keys ...string)string{for _,k:=range keys{var value string;if json.Unmarshal(row[k],&value)==nil&&strings.TrimSpace(value)!=""{return strings.TrimSpace(value)}};return ""}
        name:=get("name","enterprise_name","company_name");if name==""{return no,false}
        if !fallbackCollection(q)&&!fallbackWordOverlap(q,foldText(name)){return no,false}
        fields:=[]string{name};if a:=get("registered_address","address","office_address");a!=""{fields=append(fields,"địa chỉ trong hồ sơ: "+a)};if i:=get("industry_name","industry_group");i!=""{fields=append(fields,"ngành: "+i)}
        return fallbackTextLabel(e,"Danh mục doanh nghiệp đã nhập",strings.Join(fields,"; ")+". "+enterpriseCatalogNote)
    }
    return no,false
}
func fallbackWordOverlap(a,b string)bool{
    count:=0;seen:=map[string]bool{};for _,w:=range strings.Fields(a){if utf8.RuneCountInString(w)<4||seen[w]||!strings.ContainsFunc(w,unicode.IsLetter)||hasWords("cong ty doanh nghiep danh muc thong tin liet ke",w){continue};seen[w]=true;if hasWords(b,w){count++}};return count>=2
}
func enterpriseFilterMatches(q,text string)bool{
    filter:=""
    if start:=strings.Index(text,"Bộ lọc ngành: ");start>=0{part:=text[start+len("Bộ lọc ngành: "):];filter,_,_=strings.Cut(part,". ")}
    if start:=strings.Index(text,"bộ lọc: {");start>=0{
        part:=text[start+len("bộ lọc: "):];var values map[string]json.RawMessage
        if json.NewDecoder(strings.NewReader(part)).Decode(&values)==nil{var industry string;if json.Unmarshal(values["industry"],&industry)==nil{filter=industry}}
    }
    t:=foldText(filter)
    for _,phrase:=range []string{"co khi","det may","nong nghiep","thuong mai","dich vu","cong nghiep ho tro","ban dan","cong nghe"}{if hasWords(q,phrase)&&!hasWords(t,phrase){return false}}
    return true
}

// Completeness is deliberately narrow. A source-backed compound, ranking,
// list, snapshot, legal excerpt, or planning observation is still partial.
func isCompleteDirectEvidenceFallback(question,domain string,evidence []assistant.Evidence,claims []assistant.Claim,provenance map[string]string)bool{
    q:=foldText(question)
    if len(claims)!=1||len(claims[0].EvidenceIDs)!=1||domain!="market"||!hasWords(q,"bao nhieu","la bao nhieu")||fallbackCollection(q)||fallbackAdvisory(q)||hasWords(q,"so sanh","va","cung","dong thoi","kem","theo tung","ty le","chenh lech","truoc","sau"){return false}
    if len(fallbackYearRE.FindAllStringSubmatch(q,-1))!=1{return false}
    families:=metricFamilies(q);if len(families)!=1&&!(len(families)==2&&hasWords(q,"mat do dan so")){return false}
    id:=claims[0].EvidenceIDs[0]
    matching:=0;var matchedArea *tools.MarketAreaReference
    for _,e:=range evidence{if e.Observation==nil{continue};if _,ok:=renderEvidenceRow(q,question,domain,e,provenance[e.ID]);ok{matching++;matchedArea=e.Area}}
    if matching!=1||matchedArea==nil{return false}
    for _,e:=range evidence{if provenance[e.ID]=="resolve_admin_area"&&e.Area!=nil&&e.Area.ID!=matchedArea.ID&&fallbackAreaMatch(q,e.Area,false){return false}}
    for _,e:=range evidence{if e.ID!=id{continue};if e.Observation==nil||e.Observation.Year<=0||!fallbackAreaMatch(q,e.Area,false)||!fallbackMetricMatch(q,e.Observation.IndicatorCode,e.Observation.IndicatorName)||!fallbackYearMatch(q,e.Observation.Year){return false};if tool:=provenance[id];tool!="query_indicators"&&tool!="get_area_indicators"{return false};c,ok:=renderEvidenceRow(q,question,domain,e,provenance[id]);return ok&&c.Text==claims[0].Text};return false
}
