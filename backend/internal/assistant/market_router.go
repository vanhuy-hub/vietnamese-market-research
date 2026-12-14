package assistant

import (
	"regexp"
	"strconv"
	"strings"

	"app/internal/domains"
)

type ProfileSection string

const (
	profileNatural ProfileSection = "natural"
	profileLand ProfileSection = "land_conditions"
	profileWater ProfileSection = "water_resources"
	profileUtilities ProfileSection = "public_utilities"
	profileLogistics ProfileSection = "logistics"
	profileInvestment ProfileSection = "investment"
	profileEnvironment ProfileSection = "environment"
	profileEconomic ProfileSection = "economic"
	profileInfrastructure ProfileSection = "infrastructure"
)

var dashedRange = regexp.MustCompile(`\b((?:18|19|20|21|22)[0-9]{2})\s*[–—-]\s*((?:18|19|20|21|22)[0-9]{2})\b`)
var yearRange = regexp.MustCompile(`\b((?:18|19|20|21|22)[0-9]{2}) (?:den|toi) (?:nam )?((?:18|19|20|21|22)[0-9]{2})\b`)

func parseMarketRange(question string) (int16, int16) {
	s := yearRange.FindStringSubmatch(foldQuestion(question))
	if len(s)==0{s=dashedRange.FindStringSubmatch(question)}
	if len(s)==0{return 0,0}
	from, _ := strconv.Atoi(s[1])
	to, _ := strconv.Atoi(s[2])
	return int16(from), int16(to)
}

func marketProfile(text string) []ProfileSection {
	var out []ProfileSection
	if hasPhrase(text,"dieu kien dat dai","dac diem dat","tho nhuong","tinh chat dat","chat luong dat","tai nguyen dat") { out=append(out,profileLand) }
	if hasPhrase(text,"tong quan tai nguyen nuoc","dieu kien thuy van") {out=append(out,profileWater)}
	if hasPhrase(text,"tien ich cong cong") && !hasPhrase(text,"mang luoi ket noi","ha tang") {out=append(out,profileUtilities)}
	if hasPhrase(text,"tong quan logistics","ho so logistics") {out=append(out,profileLogistics)}
	if hasPhrase(text,"tong quan dau tu","ho so dau tu") {out=append(out,profileInvestment)}
	if hasPhrase(text,"dieu kien moi truong","tong quan moi truong") {out=append(out,profileEnvironment)}
	if len(out)==0 && hasPhrase(text,"dieu kien tu nhien","dac diem tu nhien","tai nguyen thien nhien","tai nguyen","dia hinh","khi hau","thuy van") {
		out = append(out, profileNatural)
	}
	if hasPhrase(text,"mang luoi ket noi","ha tang","co so vat chat") {
		out = append(out, profileInfrastructure)
	}
	if hasPhrase(text,"dac diem kinh te","hoat dong thi truong","tong quan kinh te","ho so kinh te") {
		out = append(out, profileEconomic)
	}
	if len(out) == 0 && hasPhrase(text,"tong quan dia phuong","tong quan tinh","ho so tinh") {
		out = append(out, profileNatural, profileInfrastructure, profileEconomic)
	}
	return out
}

type osmConcept struct {
	code domains.OSMFeatureType
	label string
	aliases []string
}

var osmConcepts = []osmConcept{
	{domains.OSMMajorRoad, "Đường chính", []string{"duong bo","duong chinh","cao toc"}},
	{domains.OSMRailwayStation, "Ga đường sắt", []string{"ga duong sat","nha ga"}},
	{domains.OSMRailway, "Đường sắt", []string{"duong sat","mang luoi duong sat"}},
	{domains.OSMAirport, "Sân bay", []string{"san bay"}},
	{domains.OSMPort, "Cảng và bến", []string{"cang","cang bien","cang song"}},
	{domains.OSMIndustrialArea, "Khu công nghiệp", []string{"khu cong nghiep","kcn"}},
	{domains.OSMHospital, "Bệnh viện", []string{"benh vien"}},
	{domains.OSMUniversity, "Trường đại học", []string{"truong dai hoc","dai hoc"}},
	{domains.OSMEducation, "Trường học", []string{"truong hoc"}},
	{domains.OSMWaterway, "Sông, suối và kênh", []string{"song","suoi","kenh","song ho"}},
	{domains.OSMWaterBody, "Hồ và hồ chứa", []string{"ho nuoc","ho chua","song ho","bao nhieu ho","cac ho","co ho"}},
	{domains.OSMWetland, "Đất ngập nước", []string{"dat ngap nuoc"}},
	{domains.OSMSpringWaterfall, "Suối nguồn và thác", []string{"suoi nguon","thac nuoc"}},
	{domains.OSMCave, "Hang động", []string{"hang dong"}},
	{domains.OSMPeak, "Đỉnh núi", []string{"dinh nui"}},
	{domains.OSMBeach, "Bãi biển", []string{"bai bien"}},
	{domains.OSMProtectedArea, "Khu bảo tồn", []string{"khu bao ton"}},
	{domains.OSMMineralSite, "Mỏ và điểm khoáng sản", []string{"khoang san","mo khoang san"}},
}

func osmTypes(text string) []string {
	var out []string
	for _, item := range osmConcepts {
		if item.code == domains.OSMRailway && hasPhrase(text,"ga duong sat","nha ga") && !hasPhrase(text,"mang luoi duong sat") {
			continue
		}
		if hasPhrase(text,item.aliases...) {
			out = append(out,string(item.code))
		}
	}
	return out
}

func areaText(text string) string {
	text = foldQuestion(text)
	// Normalize frequent city abbreviations before matching the actual catalog.
	for _, short := range []string{"tp hcm","tphcm","hcm","sai gon","tp ho chi minh"} {
		text = strings.TrimSpace(strings.ReplaceAll(" "+text+" ", " "+short+" ", " thanh pho ho chi minh "))
	}
	return text
}

func localityOverviewQuestion(text string) bool {
	return hasPhrase(text,"tong quan dia phuong","tong quan dia ban","tong quan tinh","tong quan thanh pho",
		"tong quan phuong","tong quan xa","tong quan dac khu","tong quan thi tran",
		"gioi thieu ve tinh","gioi thieu ve thanh pho","gioi thieu ve phuong","gioi thieu ve xa","ho so dia phuong") ||
		text=="tong quan" || strings.HasPrefix(text,"thong tin tong quan ") ||
		(strings.HasPrefix(text,"tong quan ") && len(marketProfile(text))==0)
}

func isMarketIntent(intent Intent) bool {
	switch intent {
	case IntentAreaSnapshot, IntentAreaProfile, IntentIndicatorSeries, IntentIndicatorComparison, IntentOSMFact,
		IntentOSMFeatureList, IntentOSMFeatureDetail, IntentIndicatorRanking, IntentIndicatorCoverage, IntentIndicatorDefinition,
		IntentAreaScreening, IntentAreaHighlights, IntentIndicatorAvailableYears, IntentIndicatorCatalog, IntentLocalityNeighbors, IntentLocalityOverview:
		return true
	}
	return false
}
