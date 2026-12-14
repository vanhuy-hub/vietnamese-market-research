package assistant

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	subannualQuestion=regexp.MustCompile("\\b(?:thang (?:0?[1-9]|1[0-2])|quy (?:[1-4]|i|ii|iii|iv))\\b")
	yearComparison=regexp.MustCompile("\\b(?:so voi|voi|va) (?:nam )?(?:18|19|20|21|22)[0-9]{2}\\b")
	malePopulation=regexp.MustCompile(`(?i)\bdân số nam\b`)
)

func distinctMarketYears(text string)[]int16{
	seen:=map[int16]bool{}
	var years []int16
	for _,raw:=range yearPattern.FindAllString(text,-1){
		y,_:=strconv.Atoi(raw)
		if y<1800 || y>2200 || seen[int16(y)]{continue}
		seen[int16(y)]=true
		years=append(years,int16(y))
	}
	sort.Slice(years,func(i,j int)bool{return years[i]<years[j]})
	return years
}

func yearComparisonQuestion(text string)bool{
	return yearComparison.MatchString(text) && hasPhrase(text,"so voi","so sanh") ||
		hasPhrase(text,"thay doi","chenh lech","tang bao nhieu","giam bao nhieu","bien dong")
}

func questionBoundary(text string)(string,bool){
	before:=hasPhrase(text,"truoc sap nhap","truoc khi sap nhap","truoc sat nhap","truoc khi sat nhap",
		"truoc sap xep","truoc khi sap xep","dia gioi cu","dia gioi 63 tinh","bo 63","63 tinh thanh")
	after:=hasPhrase(text,"sau sap nhap","sau khi sap nhap","sau sat nhap","sau khi sat nhap",
		"sau sap xep","sau khi sap xep","dia gioi moi","dia gioi 34 tinh","bo 34","34 tinh thanh")
	switch {
	case before&&after:return "",true
	case before:return boundaryBefore2025,false
	case after:return boundaryAfter2025,false
	default:return "",false
	}
}

func isBoundaryOnlyFollowUp(text string)bool{
	text=strings.TrimPrefix(text,"con ")
	text=strings.TrimPrefix(text,"neu tinh ")
	text=strings.TrimPrefix(text,"tinh ")
	text=strings.TrimPrefix(text,"theo ")
	text=strings.TrimSuffix(text," thi sao")
	switch text {
	case "dia gioi truoc sap nhap","dia gioi truoc khi sap nhap","dia gioi truoc sat nhap","dia gioi cu","dia gioi 63 tinh","bo dia gioi 63 tinh","bo 63 tinh",
		"dia gioi sau sap nhap","dia gioi sau khi sap nhap","dia gioi sau sat nhap","dia gioi moi","dia gioi 34 tinh","bo dia gioi 34 tinh","bo 34 tinh":
		return true
	}
	return false
}

// Annual, total observations are not a proxy for the requested time period or
// demographic slice. Until there is an exact-dimension reader, abstain.
func unsupportedMarketScope(route Route)string{
	switch route.Intent{
	case IntentAreaSnapshot,IntentAreaProfile,IntentIndicatorSeries,IntentIndicatorComparison,
		IntentIndicatorRanking,IntentAreaScreening,IntentIndicatorCoverage,IntentIndicatorAvailableYears:
	default:return ""
	}
	text:=foldQuestion(route.Question)
	if subannualQuestion.MatchString(text) || hasPhrase(text,"theo thang","theo quy","hang thang","hang quy","tung thang","tung quy"){
		return "Chưa có dữ liệu đã xác minh cho kỳ tháng/quý được hỏi. Không dùng số cả năm thay thế."
	}
	if (hasPhrase(text,"dan so") || route.IndicatorCode=="population" || route.IndicatorCode=="population_density") &&
		(hasPhrase(text,"dan so nu","dan so nam gioi","dan so theo gioi tinh","ty le nam nu","dan so thanh thi",
			"dan so nong thon","phan theo gioi tinh","phan theo do tuoi","dan so theo do tuoi","dan so theo nhom tuoi",
			"dan so tre em","dan so trong do tuoi","thanh thi","nong thon","gioi tinh","nhom tuoi") || malePopulation.MatchString(route.Question)) {
		return "Chưa có dữ liệu đã xác minh cho phân tổ dân số được hỏi. Không dùng tổng dân số thay thế."
	}
	if hasPhrase(text,"grdp") && hasPhrase(text,"phan theo khu vuc","khu vuc kinh te","co cau nganh","phan theo nganh"){
		return "Chưa có dữ liệu đã xác minh cho GRDP theo khu vực kinh tế được hỏi. Không dùng GRDP bình quân hoặc tăng trưởng thay thế."
	}
	if route.Intent==IntentAreaSnapshot && hasPhrase(text,"tat ca cac phuong","tat ca cac xa","tung xa","tung phuong"){
		return "Chưa có truy vấn xác minh được số liệu của toàn bộ các xã/phường được hỏi. Số cấp tỉnh không thay cho số cấp xã/phường."
	}
	return ""
}
