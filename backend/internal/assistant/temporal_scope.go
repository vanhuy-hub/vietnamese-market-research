package assistant

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/internal/domains"
)

const foldedYearToken = "(?:18|19|20|21|22)[0-9]{2}"
const foldedDateToken = "(?:"+foldedYearToken+"(?: [0-9]{1,2} [0-9]{1,2})?|[0-9]{1,2} [0-9]{1,2} "+foldedYearToken+")"

var (
	boundaryDatePattern = regexp.MustCompile("\\b(?:dia gioi|ranh gioi)(?: hanh chinh)?(?: tai| vao| den| tinh den)?(?: ngay| nam| thoi diem)? ("+foldedDateToken+")\\b")
	osmDatePattern = regexp.MustCompile("\\b(?:ngay|vao|tai|den|luc|nam|moc) ("+foldedDateToken+")\\b")
	osmBareDatePattern = regexp.MustCompile("\\b("+foldedYearToken+" [0-9]{1,2} [0-9]{1,2}|[0-9]{1,2} [0-9]{1,2} "+foldedYearToken+")\\b")
)

func nonemptyTemporalScope(scope TemporalScope)*TemporalScope{
	if scope==(TemporalScope{}){return nil}
	return &scope
}

func inputTemporalScope(req Request)(TemporalScope,string){
	scope:=TemporalScope{BoundaryCode:strings.TrimSpace(req.BoundaryCode)}
	if req.TemporalScope!=nil{
		supplied:=*req.TemporalScope
		supplied.BoundaryCode=strings.TrimSpace(supplied.BoundaryCode)
		supplied.BoundaryAsOf=strings.TrimSpace(supplied.BoundaryAsOf)
		supplied.DataAsOf=strings.TrimSpace(supplied.DataAsOf)
		if supplied.BoundaryCode==""{supplied.BoundaryCode=scope.BoundaryCode}
		scope=supplied
	}
	if len(scope.BoundaryCode)>100 || scope.SnapshotID<0{return TemporalScope{},"Phạm vi địa giới hoặc mã ảnh chụp không hợp lệ."}
	for _,field:=range []struct{name,value string}{{"Ngày địa giới",scope.BoundaryAsOf},{"Ngày dữ liệu",scope.DataAsOf}}{
		if field.value!=""{
			date,err:=time.Parse(time.DateOnly,field.value)
			if err!=nil || date.Year()<1800 || date.Year()>2200{return TemporalScope{},field.name+" phải có dạng YYYY-MM-DD và nằm trong khoảng 1800–2200."}
		}
	}
	return scope,""
}

func yearEnd(year int16)string{
	return fmt.Sprintf("%04d-12-31",year)
}

func dateFromFolded(value string)(string,error){
	parts:=strings.Fields(value)
	switch len(parts){
	case 1:
		y,err:=strconv.Atoi(parts[0])
		if err!=nil || y<1800 || y>2200{return "",fmt.Errorf("invalid year")}
		return yearEnd(int16(y)),nil
	case 3:
		if len(parts[0])!=4{parts[0],parts[2]=parts[2],parts[0]}
		y,e1:=strconv.Atoi(parts[0])
		m,e2:=strconv.Atoi(parts[1])
		d,e3:=strconv.Atoi(parts[2])
		if e1!=nil || e2!=nil || e3!=nil || y<1800 || y>2200 {return "",fmt.Errorf("invalid date")}
		date:=fmt.Sprintf("%04d-%02d-%02d",y,m,d)
		if _,err:=time.Parse(time.DateOnly,date);err!=nil{return "",err}
		return date,nil
	default:
		return "",fmt.Errorf("invalid date")
	}
}

func questionWithBoundaryDate(question string,scope *TemporalScope)(string,string){
	text:=foldQuestion(question)
	matches:=boundaryDatePattern.FindAllStringSubmatchIndex(text,-1)
	for _,m:=range matches{
		date,err:=dateFromFolded(text[m[2]:m[3]])
		if err!=nil{return "","Ngày địa giới không hợp lệ."}
		if scope.BoundaryAsOf!="" && date!=scope.BoundaryAsOf{return "","Câu hỏi có nhiều mốc địa giới khác nhau. Hãy chọn một mốc."}
		scope.BoundaryAsOf=date
	}
	for i:=len(matches)-1;i>=0;i--{
		m:=matches[i]
		text=text[:m[2]]+text[m[3]:]
	}
	return strings.Join(strings.Fields(text)," "),""
}

func wantsDatedOSM(i Intent)bool{return isOSMIntent(i) || i==IntentAreaVersionsComparison}

func osmDateFromQuestion(text string)(string,string){
	if len(distinctMarketYears(text))==0{
		if subannualQuestion.MatchString(text) || hasPhrase(text,"nam nay","nam ngoai","nam truoc","thang truoc","tuan truoc","hom qua","cach day","luc do","hoi do","truoc day","anh chup cu","du lieu lich su"){
			return "","Hãy ghi rõ ngày hoặc năm dữ liệu OpenStreetMap để không nhầm với bản đồ đang có."
		}
		return "",""
	}
	if hasPhrase(text,"tu nam","giai doan","giua nam","truoc nam","sau nam"){
		return "","Chưa hỗ trợ khoảng thời gian của lớp OpenStreetMap. Hãy chọn một ngày hoặc năm quan sát."
	}
	value:=slot(osmDatePattern,text)
	if m:=slot(osmBareDatePattern,text);m!=""{value=m}
	if value=="" {
		years:=distinctMarketYears(text)
		if len(years)==1{return yearEnd(years[0]),""}
	}
	date,err:=dateFromFolded(value)
	if err!=nil{return "","Ngày dữ liệu OpenStreetMap không hợp lệ."}
	return date,""
}

func (t Toolset) selectTemporalBoundary(ctx context.Context,route Route)(Route,*Result,error){
	scope:=route.TemporalScope
	if scope==nil || scope.BoundaryAsOf==""{return route,nil,nil}
	if t.ResolveBoundaryAtDate==nil {
		return route,&Result{Status:"insufficient_evidence",Message:"Chưa có danh mục bộ địa giới theo mốc ngày."},nil
	}
	boundary,err:=t.ResolveBoundaryAtDate(ctx,scope.BoundaryAsOf)
	if errors.Is(err,domains.ErrBoundarySetNotFound) || err==nil && boundary.Code==""{
		return route,&Result{Status:"insufficient_evidence",Message:"Kho không có bộ địa giới đã xác minh có hiệu lực ngày "+scope.BoundaryAsOf+"."},nil
	}
	if err!=nil{return route,nil,fmt.Errorf("tra bộ địa giới theo ngày: %w",err)}
	if explicit,_:=questionBoundary(foldQuestion(route.Question));explicit!="" && explicit!=boundary.Code{
		result:=clarification("Ngày địa giới không khớp yêu cầu trước/sau sáp nhập. Hãy chọn một mốc.")
		return route,&result,nil
	}
	selected:=*scope
	selected.BoundaryCode=boundary.Code
	route.BoundaryCode,route.TemporalScope=boundary.Code,&selected
	return route,nil,nil
}

func requestIsCurrentAgain(question string)bool{
	switch foldQuestion(question){
	case "hien nay thi sao","con hien nay","con hien nay thi sao","bay gio thi sao","con bay gio thi sao","hien tai thi sao","dung du lieu hien tai","chuyen ve hien tai","ve hien tai","tra hien nay":
		return true
	}
	return false
}

func temporalVersionsQuestion(text string)bool{
	before,after:=questionBoundary(text)
	pair:=hasPhrase(text,"truoc va sau sap nhap","truoc va sau sat nhap","truoc va sau sap xep")
	return (pair || hasPhrase(text,"so sanh","doi chieu","khac nhau")) &&
		(hasPhrase(text,"ha tang","ket noi","tien ich","co so vat chat","osm","openstreetmap") || len(osmTypes(text))>0) &&
		(after || before!="" && hasPhrase(text,"truoc","sau") || pair)
}

func temporalBoundaryCoverageQuestion(text string)bool{
	return hasPhrase(text,"do phu dia gioi","do phu bo dia gioi","do phu ranh gioi","dia gioi co day du","bao nhieu dia ban co ranh gioi")
}
