package assistant

import (
	"regexp"
	"strconv"
	"strings"

	"app/internal/domains"
)

type namedOSMQuery struct {
	kind domains.OSMFeatureType
	full, tail string
}

var osmRadiusValue = regexp.MustCompile("(?i)\\b([0-9]{1,5}(?:[.,][0-9]{1,4})?)\\s*(km|m)\\b")
var osmRankSize = regexp.MustCompile("\\b(?:top ([0-9]{1,3})|([0-9]{1,3}) (?:ho|dinh|nui))\\b")
var osmDistanceArgs = regexp.MustCompile("\\btu (.+?) (?:den|toi) (.+)$")

var osmNamedPrefixes = []struct {
	kind domains.OSMFeatureType
	prefix string
}{
	{domains.OSMIndustrialArea,"khu cong nghiep"}, {domains.OSMIndustrialArea,"kcn"},
	{domains.OSMRailwayStation,"ga duong sat"}, {domains.OSMRailwayStation,"ga tau"}, {domains.OSMRailwayStation,"ga"},
	{domains.OSMHospital,"benh vien"}, {domains.OSMAirport,"san bay"},
	{domains.OSMUniversity,"truong dai hoc"}, {domains.OSMEducation,"truong hoc"},
	{domains.OSMPort,"cang"}, {domains.OSMWaterBody,"ho chua"}, {domains.OSMWaterBody,"ho"},
	{domains.OSMPeak,"dinh nui"}, {domains.OSMPeak,"dinh"},
}

func osmAdvancedIntent(question string) Intent {
	n:=foldQuestion(question)
	switch {
	case osmDistanceArgs.MatchString(n) && hasPhrase(n,"bao nhieu km","bao nhieu met","khoang cach","cach bao xa","duong bo","duong di","lai xe"):
		return IntentOSMDistance
	case hasPhrase(n,"ho lon nhat","ho nao lon nhat","ho chua lon nhat","dinh cao nhat","dinh nui cao nhat","nui nao cao nhat","nui cao nhat","dinh nao cao nhat") ||
		(hasPhrase(n,"xep hang","lon nhat","cao nhat","nho nhat","thap nhat") &&
			(hasPhrase(n,"cac ho","nhung ho","ho chua","dinh nui","cac dinh","chieu cao nui") || osmRankSize.MatchString(n) && hasPhrase(n,"ho","dinh","nui"))):
		return IntentOSMRanking
	case hasPhrase(n,"ban kinh") || len(osmNearbyTargetTypes(n))>0 && (hasPhrase(n,"gan nhat","gan day","xung quanh") ||
		(hasPhrase(n,"gan","quanh") && osmRadiusValue.MatchString(question))):
		return IntentOSMNearby
	default:
		return ""
	}
}

func isSpatialOSMIntent(i Intent) bool {
	return i==IntentOSMNearby || i==IntentOSMDistance || i==IntentOSMRanking
}

func namedOSMDetailQuestion(question string) bool {
	n:=foldQuestion(question)
	return hasPhrase(n,"chi tiet","dia chi","toa do","o dau","rong bao nhieu","dien tich bao nhieu",
		"co dien tich","thong tin ve","o xa nao","o phuong nao","thuoc xa nao","thuoc phuong nao") &&
		parseNamedOSM(question).full!="" && !hasPhrase(n,"nao gan nhat","xa nhat","gan nhat","ban kinh")
}

func firstOSMTerm(n string, terms ...string) int {
	end:=len(n)
	for _,term:=range terms {
		if i:=strings.Index(" "+n+" "," "+term+" "); i>=0 && i<end {end=i}
	}
	return end
}

func parseNamedOSM(raw string) namedOSMQuery {
	n:=foldQuestion(raw)
	start,selected:=len(n),-1
	for i,p:=range osmNamedPrefixes {
		j:=strings.Index(" "+n+" "," "+p.prefix+" ")
		if j>=0 && (j<start || j==start && selected>=0 && len(p.prefix)>len(osmNamedPrefixes[selected].prefix)){
			start,selected=j,i
		}
	}
	if selected<0{return namedOSMQuery{}}
	p:=osmNamedPrefixes[selected]
	tail:=strings.TrimSpace(strings.TrimPrefix(n[start:],p.prefix))
	if quote:=slot(quotedFeatureName,raw);quote!=""{tail=foldQuestion(quote)}
	end:=firstOSMTerm(tail,"rong bao nhieu","dien tich","o dau","toa do","dia chi","bao nhieu","thuoc","nam o",
		"o","tai","trong","gan","quanh","ban kinh","cao bao nhieu","va","cho toi","cach bao xa","theo duong bo")
	tail=strings.TrimSpace(tail[:end])
	if len([]rune(tail))<2 || len([]rune(tail))>100 || hasPhrase(tail,"nao","lon nhat","nho nhat","cao nhat","danh sach","chi tiet") ||
		(p.kind==domains.OSMWaterBody && strings.HasPrefix(tail,"chi minh")) {
		return namedOSMQuery{}
	}
	return namedOSMQuery{kind:p.kind, full:p.prefix+" "+tail, tail:tail}
}

func osmNearbyTargetTypes(n string) []string {
	// Ignore anchor kinds and the radius qualifier when selecting result types.
	end:=firstOSMTerm(n,"gan nhat","gan","xung quanh","quanh")
	head:=strings.TrimSpace(n[:end])
	if types:=osmTypes(head);len(types)>0{return types}
	if end<len(n) {
		// Also handle "xung quanh <anchor> có bệnh viện nào".
		after:=n[end:]
		if idx:=strings.Index(after," co ");idx>=0{return osmTypes(after[idx+len(" co "):])}
	}
	return nil
}

func osmNearbyRadius(question string) (float64,bool) {
	m:=osmRadiusValue.FindStringSubmatch(question)
	if len(m)==0{return 0,false}
	number,err:=strconv.ParseFloat(strings.ReplaceAll(m[1],",","."),64)
	if err!=nil{return 0,false}
	if strings.EqualFold(m[2],"m"){number/=1000}
	return number,true
}

func osmRankLimit(n string) int32 {
	m:=osmRankSize.FindStringSubmatch(n)
	if len(m)>0 {
		v,_:=strconv.Atoi(m[1]+m[2])
		return int32(v)
	}
	if hasPhrase(n,"nao cao nhat","nui cao nhat","dinh cao nhat","ho nao lon nhat"){return 1}
	return 5
}