package services

import (
 "context"
 "crypto/hmac"
 "crypto/sha256"
 "encoding/base64"
 "encoding/json"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"

 "golang.org/x/text/unicode/norm"
)

const planningBoundaryCode = "vn_admin_2025_34"

type PlanningLocationChoice struct {
 Label string `json:"label"`
 Subtitle string `json:"subtitle"`
}

type PlanningLocationSearch struct {
 Status string `json:"status"`
 Message string `json:"message"`
 Candidates []PlanningLocationChoice `json:"candidates"`
 ExactToken string `json:"exact_token,omitempty"`
}

type PlanningLocationResolution struct {
 Status string `json:"status"`
 Message string `json:"message"`
 PointToken string `json:"point_token,omitempty"`
 Label string `json:"label,omitempty"`
 Source string `json:"source,omitempty"`
}

type planningLocationToken struct {
 Type string `json:"type"`
 AreaID int64 `json:"area_id"`
 RefToken string `json:"ref_token,omitempty"`
 Query string `json:"query,omitempty"`
 Label string `json:"label,omitempty"`
 Mode string `json:"mode,omitempty"`
 Lon float64 `json:"lon,omitempty"`
 Lat float64 `json:"lat,omitempty"`
 Expires int64 `json:"exp"`
}

func (s *MapSearchService) signPlanningLocation(v planningLocationToken) string {
 if len(s.signingKey)!=32 {return ""}
 raw,err:=json.Marshal(v);if err!=nil{return ""}
 body:=base64.RawURLEncoding.EncodeToString(raw)
 mac:=hmac.New(sha256.New,s.signingKey);_,_=mac.Write([]byte("planning-location/v1:"+body))
 return body+"."+base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func (s *MapSearchService) readPlanningLocation(token,kind string,areaID int64)(planningLocationToken,bool){
 var out planningLocationToken
 if len(token)==0||len(token)>8192||len(s.signingKey)!=32{return out,false}
 body,sig,ok:=strings.Cut(token,".");if !ok{return out,false}
 b,err:=base64.RawURLEncoding.DecodeString(sig);if err!=nil{return out,false}
 mac:=hmac.New(sha256.New,s.signingKey);_,_=mac.Write([]byte("planning-location/v1:"+body))
 if !hmac.Equal(b,mac.Sum(nil)){return out,false}
 raw,err:=base64.RawURLEncoding.DecodeString(body)
 if err!=nil||json.Unmarshal(raw,&out)!=nil||out.Type!=kind||out.AreaID!=areaID||out.Expires<=time.Now().Unix(){return out,false}
 return out,true
}

// Preserve house-number punctuation (12/3 != 123) while folding accents.
func planningAddressText(s string)string{
 var b strings.Builder
 for _,r:=range norm.NFD.String(strings.ToLower(strings.TrimSpace(s))){
  switch{
  case unicode.Is(unicode.Mn,r):
  case r=='đ':b.WriteRune('d')
  case unicode.IsLetter(r)||unicode.IsDigit(r)||r=='/'||r=='-'||r=='.':b.WriteRune(r)
  default:b.WriteRune(' ')
  }
 }
 fields:=strings.Fields(b.String())
 if len(fields)>2&&fields[1]=="duong" { fields=append(fields[:1],fields[2:]...) }
 return strings.Join(fields," ")
}

func planningAddressHead(q string)(string,bool){
 head,_,_:=strings.Cut(q,",")
 head=planningAddressText(head)
 fields:=strings.Fields(head)
 if len(fields)<2||len(fields[0])>24{return "",false}
 r,_:=utf8.DecodeRuneInString(fields[0])
 if !unicode.IsDigit(r){return "",false}
 return head,true
}

// Exact numbered address only. POI names, ward and road centroids are
// never eligible. Additional comma-separated locality terms must match
// complete segments of provider description, not arbitrary substrings.
func planningAddressMatches(q,label,subtitle string)bool{
 head,ok:=planningAddressHead(q);if !ok{return false}
 if head!=planningAddressText(label){return false}
 return planningLocalityMatches(q,subtitle)
}

func planningLocalityMatches(q,subtitle string)bool{
 parts:=strings.Split(q,",")
 display:=strings.Split(subtitle,",")
 for _,term:=range parts[1:]{
  expected:=normalizeMapArea(term)
  if expected==""{continue}
  found:=false
  for _,seg:=range display{
   if normalizeMapArea(seg)==expected{found=true;break}
  }
  if !found{return false}
 }
 return true
}

func planningPOIMatches(q,label,admin string,hasPOICategory bool,entryPoints int)bool{
 if !hasPOICategory||entryPoints>1{return false}
 head,_,_:=strings.Cut(q,",")
 name:=planningAddressText(head)
 if name==""||name!=planningAddressText(label){return false}
 // Do not turn whole industrial parks, islands, routes or public
 // administrative areas into purported parcel-level points.
 for _,prefix:=range []string{"khu cong nghiep","cum cong nghiep","khu kinh te","khu do thi","khu dan cu","san bay","cang bien","duong","pho","quoc lo","cao toc","song","bai bien","dao","phuong","xa","quan","huyen","tinh","thanh pho"}{
  if name==prefix||strings.HasPrefix(name,prefix+" "){return false}
 }
 return planningLocalityMatches(q,admin)
}
func (s *MapSearchService) SearchPlanningLocation(ctx context.Context,cityID int64,q string)(PlanningLocationSearch,error){
 out:=PlanningLocationSearch{Status:"needs_clarification",Message:"Hãy cung cấp số nhà và tên đường hoặc tọa độ cụ thể tại Đà Nẵng.",Candidates:[]PlanningLocationChoice{}}
 if s==nil{return out,nil}
 found,err:=s.Suggestions(ctx,planningBoundaryCode,cityID,q,nil,nil,"planning-mcp")
 if err!=nil{return out,err}
 if !found.PlaceAvailable{out.Status="unavailable";out.Message="Tìm địa chỉ VIETMAP tạm ngưng. Có thể cung cấp tọa độ cụ thể.";return out,nil}
 var exact []planningLocationToken
 for _,item:=range found.Items{
  if item.Kind!="place"{continue}
  out.Candidates=append(out.Candidates,PlanningLocationChoice{item.Label,item.Subtitle})
  mode:=""
  if !item.ProviderPOI && planningAddressMatches(q,item.Label,item.ProviderAdminAddress){mode="address"}
  if planningPOIMatches(q,item.Label,item.ProviderAdminAddress,item.ProviderPOI,item.ProviderEntryPoints){mode="poi"}
  if mode!=""{exact=append(exact,planningLocationToken{Type:"address",Mode:mode,AreaID:cityID,RefToken:item.Token,Query:q,Expires:time.Now().Add(4*time.Minute).Unix()})}
 }
 if len(exact)==1{
  out.ExactToken=s.signPlanningLocation(exact[0])
  if out.ExactToken!=""{out.Status="exact_candidate";out.Message="Một ứng viên địa chỉ hoặc tên POI khớp; vẫn cần xác minh Place trước khi tra quy hoạch."}
 }else if len(out.Candidates)>0{
  out.Message="Chưa xác định duy nhất địa chỉ chính xác. Hãy hỏi lại số nhà, đường, phường hoặc tọa độ; không tự chọn một ứng viên."
 }
 return out,nil
}
func (s *MapSearchService) ResolvePlanningLocation(ctx context.Context,cityID int64,token string)(PlanningLocationResolution,error){
 out:=PlanningLocationResolution{Status:"needs_clarification",Message:"Ứng viên không hợp lệ hoặc đã hết hạn. Hãy tìm lại địa chỉ."}
 if s==nil{return out,nil}
 v,ok:=s.readPlanningLocation(token,"address",cityID);if !ok{return out,nil}
 if s.provider==nil||!s.provider.available(){out.Status="unavailable";out.Message="Tìm địa chỉ tạm ngưng; hãy cung cấp tọa độ.";return out,nil}
 ref,err:=s.verifyRef(v.RefToken,planningBoundaryCode,cityID);if err!=nil{return out,nil}
 p,err:=s.provider.place(ctx,ref,"planning-mcp")
 if err!=nil{out.Status="unavailable";out.Message="Không lấy được điểm địa chỉ, có thể đã đạt giới hạn VIETMAP.";return out,nil}
 admin:=strings.Join([]string{p.Ward,p.District,p.City},",")
 if normalizeMapArea(p.City)!="da nang"{return out,nil}
 var house string
 if v.Mode=="poi" {
  if !planningPOIMatches(v.Query,p.Name,admin,true,0){out.Message="Tên POI không khớp dữ liệu Place; hãy cung cấp địa chỉ chi tiết.";return out,nil}
 }else if v.Mode!="address"||json.Unmarshal(p.HouseNumber,&house)!=nil||house==""||p.Street==""||
  !planningAddressMatches(v.Query,house+" "+p.Street,admin){
  out.Message="Nguồn tọa độ không xác minh được đúng số nhà và đường. Vui lòng cung cấp tọa độ.";return out,nil
 }
 if p.Lat==nil||p.Lng==nil||!validMapSearchCoordinate(*p.Lng,*p.Lat){return out,nil}
 covers,err:=s.repo.CoversPoint(ctx,planningBoundaryCode,cityID,*p.Lng,*p.Lat);if err!=nil{return out,err};if !covers{return out,nil}
 out.PointToken=s.signPlanningLocation(planningLocationToken{Type:"point",Mode:v.Mode,AreaID:cityID,Lon:*p.Lng,Lat:*p.Lat,Label:p.Display,Expires:time.Now().Add(4*time.Minute).Unix()})
 if out.PointToken==""{return out,nil}
 out.Status="resolved";out.Message="Điểm từ VIETMAP đã đối chiếu số nhà/đường và phạm vi; không phải xác nhận ranh thửa.";out.Label=p.Display;out.Source="VIETMAP"
 if v.Mode=="poi"{out.Message="Điểm đại diện POI từ VIETMAP, không phải ranh giới cơ sở hay ranh thửa; kết quả chỉ áp dụng cho điểm này."}
 return out,nil
}
func (s *MapSearchService) PlanningPointFromToken(cityID int64,token string)(lon,lat float64,label,origin string,ok bool){
 if s==nil{return 0,0,"","",false}
 v,ok:=s.readPlanningLocation(token,"point",cityID)
 if !ok||!validMapSearchCoordinate(v.Lon,v.Lat){return 0,0,"","",false}
 origin="vietmap_address";if v.Mode=="poi"{origin="vietmap_poi"}
 return v.Lon,v.Lat,v.Label,origin,true
}
