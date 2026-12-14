package assistant

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const ambiguousIntentPrompt = "Bạn muốn tra chỉ tiêu, hạ tầng, địa giới hay pháp luật?"

const (
	boundaryBefore2025 = "vn_admin_pre_2025_63"
	boundaryAfter2025  = "vn_admin_2025_34"
)

var (
	yearPattern        = regexp.MustCompile(`\b(?:18|19|20|21|22)[0-9]{2}\b`)
)

func foldQuestion(text string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(text)) {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue
		case r == 'đ':
			b.WriteByte('d')
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func hasPhrase(text string, phrases ...string) bool {
	padded := " " + text + " "
	for _, phrase := range phrases {
		if phrase != "" && strings.Contains(padded, " "+phrase+" ") {
			return true
		}
	}
	return false
}

// Chỉ nhận diện các chỉ tiêu có mã xác định. Các cụm cụ thể đi trước cụm chung.
func indicatorFromQuestion(text string) (string, bool) {
	aliases := []struct {
		phrase string
		code   string
	}{
		{"phu nu lam viec trong doanh nghiep", "female_enterprise_employees"},
		{"nu lam viec trong doanh nghiep", "female_enterprise_employees"},
		{"lao dong nu trong doanh nghiep", "female_enterprise_employees"},
		{"lao dong nu cua doanh nghiep", "female_enterprise_employees"},
		{"du an fdi", "annual_fdi_project_count"},
		{"du an co von dau tu nuoc ngoai", "annual_fdi_project_count"},
		{"mat do dan so", "population_density"},
		{"dan so trung binh", "population"},
		{"ty le lao dong qua dao tao", "trained_labor_rate"},
		{"lao dong qua dao tao", "trained_labor_rate"},
		{"dan so", "population"},
	}
	codes := map[string]bool{}
	rest := " " + text + " "
	for _, item := range aliases {
		needle := " " + item.phrase + " "
		if strings.Contains(rest, needle) {
			codes[item.code] = true
			rest = strings.ReplaceAll(rest, needle, " ")
		}
	}
	for code := range codes {
		return code, len(codes) > 1
	}
	return "", false
}

func routeQuestion(req Request) (Route, string) {
	req.Intent = Intent(strings.ToLower(strings.TrimSpace(string(req.Intent))))
	req.Question = strings.TrimSpace(req.Question)
	req.AreaName = strings.TrimSpace(req.AreaName)
	req.BoundaryCode = strings.TrimSpace(req.BoundaryCode)
	req.IndicatorCode = strings.ToLower(strings.TrimSpace(req.IndicatorCode))
	req.AsOf = strings.TrimSpace(req.AsOf)

	if n := utf8.RuneCountInString(req.Question); n == 0 || n > 2000 {
		return Route{}, "Hãy nhập câu hỏi từ 1 đến 2.000 ký tự."
	}
	auto := req.Intent == "" || req.Intent == "auto"
	rawText:=foldQuestion(req.Question)
	if req.Intent==IntentLegalLookup || auto && questionIsLegal(req.Question,rawText) {
		req=detachMapFromLegalRequest(req,rawText)
	}
	temporal,problem:=inputTemporalScope(req)
	if problem!=""{return Route{},problem}
	req.BoundaryCode=temporal.BoundaryCode
	if req.boundaryDateFromContext && boundaryDatePattern.MatchString(foldQuestion(req.Question)){temporal.BoundaryAsOf=""}
	text,problem:=questionWithBoundaryDate(req.Question,&temporal)
	if problem!=""{return Route{},problem}
	if auto {
		indicator, multipleIndicators := indicatorFromQuestion(text)
		if multipleIndicators { indicator = "" }
		years:=distinctMarketYears(text)
		if req.FromYear == 0 && req.ToYear == 0 {
			if text==foldQuestion(req.Question){req.FromYear,req.ToYear=parseMarketRange(req.Question)}else{req.FromYear,req.ToYear=parseMarketRange(text)}
		}
		if len(req.ProfileSections) == 0 { req.ProfileSections = marketProfile(text) }
		if len(req.OSMFeatureTypes) == 0 { req.OSMFeatureTypes = osmTypes(text) }
		gis := hasPhrase(text, "ma tinh", "ma thanh pho", "ma hanh chinh", "ma dia gioi", "ma don vi hanh chinh", "ma xa", "ma phuong", "ma dac khu", "thuoc tinh nao", "thong tin hanh chinh", "dia gioi xa", "dia gioi phuong")
		legal := questionIsLegal(req.Question,text)
		if legal && (gis || indicator != "" || req.IndicatorCode != "") {
			return Route{}, "Câu hỏi có cả dữ liệu và quy định pháp luật. Hãy tách thành từng câu để mình tra đúng nguồn."
		}
		spatial := osmAdvancedIntent(req.Question)
		switch {
		case req.plannedMarketIntent!="" && !legal && !gis:
			req.Intent=req.plannedMarketIntent
		case gis:
			req.Intent = IntentGeographyLookup
		case legal:
			req.Intent = IntentLegalLookup
		case temporalVersionsQuestion(text):
			req.Intent = IntentAreaVersionsComparison
		case temporalBoundaryCoverageQuestion(text):
			req.Intent = IntentBoundaryCoverage
		case spatial != "":
			req.Intent = spatial
		case namedOSMDetailQuestion(req.Question):
			req.Intent = IntentOSMFeatureDetail
		case adminChildCountQuestion(text):
			req.Intent = IntentAdminAreaChildren
		case adminExtraQuestion(text) || temporal.BoundaryAsOf!="" && indicator=="" && len(req.OSMFeatureTypes)==0 &&
			len(req.ProfileSections)==0 && hasPhrase(text,"dia gioi","ranh gioi") &&
			!hasPhrase(text,"dien tich","grdp","luong mua","that nghiep","doanh thu","chi tieu"):
			req.Intent = IntentGeographyLookup
		case adminAdjacentAreaRankQuestion(text):
			req.Intent = IntentLocalityNeighbors
		case isMarketIntent(req.MarketHint) || isAdminIntent(req.MarketHint) || isSpatialOSMIntent(req.MarketHint):
			req.Intent = req.MarketHint
		case rankingQuestion(text):
			req.Intent=IntentIndicatorRanking
		case screeningQuestion(req.Question):
			req.Intent=IntentAreaScreening
		case hasPhrase(text,"diem manh","diem yeu","chi tieu noi bat","diem noi bat"):
			req.Intent=IntentAreaHighlights
		case hasPhrase(text,"tiep giap","giap ranh","giap voi","giap nhung","lien ke","ke ben","dia phuong lan can","xa lan can","phuong lan can","tinh lan can"):
			req.Intent=IntentLocalityNeighbors
		case localityOverviewQuestion(text):
			req.Intent=IntentLocalityOverview
		case hasPhrase(text,"do phu","co du lieu cap nao","dia ban co du lieu","bao nhieu xa","bao nhieu phuong","bao nhieu tinh") &&
			(hasPhrase(text,"du lieu","chi tieu","do phu") || req.IndicatorCode!=""):
			req.Intent=IntentIndicatorCoverage
		case hasPhrase(text,"co du lieu nam nao","co du lieu nhung nam nao","nhung nam nao co du lieu","du lieu co tu nam nao","nam du lieu","cac nam co du lieu","co so lieu nam nao","so lieu nhung nam nao"):
			req.Intent=IntentIndicatorAvailableYears
		case hasPhrase(text,"nhung chi tieu nao","co chi tieu gi","danh sach chi tieu","cac chi tieu co san","chi tieu nao co du lieu"):
			req.Intent=IntentIndicatorCatalog
		case hasPhrase(text,"nghia la gi","y nghia chi tieu","dinh nghia chi tieu","nguon cua chi tieu"):
			req.Intent=IntentIndicatorDefinition
		case childAreasQuestion(text):
			req.Intent=IntentAdminAreaChildren
		case len(req.ProfileSections) > 0:
			req.Intent = IntentAreaProfile
		case len(req.OSMFeatureTypes) == 0 && hasPhrase(text,"osm","openstreetmap"):
			req.Intent=IntentOSMFeatureList
		case len(req.OSMFeatureTypes) > 0:
			switch {
			case osmDetailQuestion(text): req.Intent=IntentOSMFeatureDetail
			case osmListQuestion(text): req.Intent=IntentOSMFeatureList
			default: req.Intent=IntentOSMFact
			}
		case indicator != "" || multipleIndicators || req.IndicatorCode != "" || req.IndicatorQuery != "" ||
			hasPhrase(text,"chi tieu","bao nhieu","grdp","luong mua","dien tich","thu nhap","gia tri","ty le","doanh thu","logistics","hang hoa van chuyen","hang hoa van tai","so sanh","so voi","xu huong","chuoi thoi gian"):
			switch {
			case req.FromYear!=0 && !hasPhrase(text,"so sanh","so voi") ||
				len(years)>=2 && (yearComparisonQuestion(text) || !hasPhrase(text,"so sanh","so voi")):
				req.Intent = IntentIndicatorSeries
			case hasPhrase(text,"so sanh","so voi"):
				req.Intent = IntentIndicatorComparison
			case hasPhrase(text,"xu huong","chuoi thoi gian","qua cac nam"):
				req.Intent = IntentIndicatorSeries
			default:
				req.Intent = IntentAreaSnapshot
			}
			if req.IndicatorCode == "" && req.IndicatorQuery == "" {
				req.IndicatorCode = indicator
				if req.Intent==IntentAreaSnapshot && indicator=="" && !multipleIndicators &&
					hasPhrase(text,"dien tich") && !hasPhrase(text,"va","cung voi","kem theo","dong thoi"){
					req.IndicatorCode="area"
				}
			}
		default:
			return Route{}, ambiguousIntentPrompt
		}

		if req.IndicatorCode=="" && req.IndicatorQuery=="" && (req.Intent==IntentIndicatorRanking || req.Intent==IntentIndicatorCoverage ||
			req.Intent==IntentIndicatorAvailableYears || req.Intent==IntentIndicatorDefinition) {req.IndicatorCode=indicator}
	}
	if req.Intent!=IntentAreaVersionsComparison && (isAdminIntent(req.Intent) || isMarketIntent(req.Intent) ||
		isSpatialOSMIntent(req.Intent) || req.Intent==IntentBoundaryCoverage) &&
		!(req.Intent==IntentGeographyLookup && adminCrosswalkQuestion(text)) {
		boundary,mixed:=questionBoundary(text)
		if mixed{return Route{},"Hãy chọn địa giới trước hoặc sau sáp nhập để tra từng bộ dữ liệu."}
		if boundary!="" {
			req.BoundaryCode,temporal.BoundaryCode=boundary,boundary
			if req.boundaryDateFromContext {temporal.BoundaryAsOf=""}
		}
	}
	if temporal.BoundaryAsOf=="" && (req.Intent==IntentGeographyLookup && !adminCrosswalkQuestion(text) ||
		req.Intent==IntentBoundaryCoverage || req.Intent==IntentAdminAreaChildren || req.Intent==IntentLocalityNeighbors) {
		if years:=distinctMarketYears(text);len(years)==1{temporal.BoundaryAsOf=yearEnd(years[0])}
	}
	if wantsDatedOSM(req.Intent) {
		if len(distinctMarketYears(text))>1{return Route{},"Hãy chọn một mốc dữ liệu bản đồ để tra. Chưa hỗ trợ so sánh hai ảnh chụp theo ngày."}
		if date,problem:=osmDateFromQuestion(text);problem!=""{
			return Route{},problem
		}else if date!=""{
			temporal.DataAsOf,temporal.SnapshotID=date,0
		}else if req.Year!=0 && temporal.DataAsOf=="" && temporal.SnapshotID==0{
			temporal.DataAsOf=yearEnd(req.Year)
		}
		req.Year=0
	} else if req.Intent==IntentAreaProfile && profileHasOSM(req.ProfileSections) || req.Intent==IntentLocalityOverview {
		if len(distinctMarketYears(text))>1{return Route{},"Hãy chọn một mốc dữ liệu bản đồ để tra."}
		date,problem:=osmDateFromQuestion(text)
		if problem!=""{return Route{},problem}
		if date!=""{temporal.DataAsOf,temporal.SnapshotID=date,0}
	}
	if req.Intent==IntentLegalLookup{
		if req.LegalReadMode=="" && req.legalPlannedOperation=="" {
			entity,_:=documentEntity(req.Question,rawText)
			article:=slot(articleSlot,rawText)
			if req.Legal!=nil {
				if entity==""{entity=req.Legal.DocumentNumber}
				if article==""{article=req.Legal.ArticleNumber}
			}
			req.LegalReadMode=legalReadingMode(req.Question,entity,article)
		}
		if strictLegalApplicability(rawText){req.LegalReadMode=""}
		if req.AsOf==""{
			date,err:=explicitLegalQuestionDate(text)
			if err!=nil{return Route{},"Ngày xét hiệu lực trong câu hỏi không hợp lệ."}
			req.AsOf=date
		}
		boundary,mixed:=questionBoundary(text)
		if mixed{return Route{},"Hãy chọn một bộ địa giới và ngày cần xét hiệu lực."}
		if boundary!=""{
			temporal.BoundaryCode,req.BoundaryCode=boundary,boundary
			if req.boundaryDateFromContext{temporal.BoundaryAsOf=""}
		}
	}
	req.TemporalScope=nonemptyTemporalScope(temporal)
	if isMarketIntent(req.Intent) && !wantsDatedOSM(req.Intent) {
		years:=distinctMarketYears(text)
		if req.Intent==IntentIndicatorSeries && req.FromYear==0 && req.ToYear==0 {
			if text==foldQuestion(req.Question){req.FromYear,req.ToYear=parseMarketRange(req.Question)}else{req.FromYear,req.ToYear=parseMarketRange(text)}
			if req.FromYear==0 && len(years)>=2 {req.FromYear,req.ToYear=years[0],years[len(years)-1]}
		} else if req.Intent!=IntentIndicatorSeries {
			switch len(years){
			case 0:
			case 1:req.Year=years[0]
			default:
				if req.Intent!=IntentIndicatorComparison || req.FromYear==0 {
					return Route{}, "Bạn muốn tra chỉ tiêu cho năm nào? Hãy chọn một năm."
				}
				req.Year=0
			}
		}
	}

	switch req.Intent {
	case IntentLegalLookup:
		if req.AsOf != "" {
			if _, err := time.Parse(time.DateOnly, req.AsOf); err != nil {
				return Route{}, "Ngày xét hiệu lực phải theo dạng YYYY-MM-DD."
			}
		}
	case IntentAreaSnapshot:
		if !auto && (req.IndicatorCode == "" || req.AreaName == "") {
			return Route{}, "Hãy chọn tỉnh và mã chỉ tiêu."
		}
		if req.Year != 0 && (req.Year < 1800 || req.Year > 2200) {
			return Route{}, "Năm dữ liệu phải nằm trong khoảng 1800–2200."
		}
	case IntentAreaProfile, IntentIndicatorComparison, IntentOSMFact, IntentOSMFeatureList, IntentOSMFeatureDetail,
		IntentIndicatorRanking, IntentIndicatorCoverage, IntentIndicatorAvailableYears, IntentIndicatorCatalog,
		IntentIndicatorDefinition, IntentAreaScreening, IntentAreaHighlights, IntentLocalityNeighbors, IntentLocalityOverview:
		if req.Year != 0 && (req.Year < 1800 || req.Year > 2200) { return Route{}, "Năm dữ liệu không hợp lệ." }
	case IntentIndicatorSeries:
		if req.FromYear != 0 && (req.FromYear < 1800 || req.ToYear > 2200 || req.FromYear > req.ToYear || req.ToYear-req.FromYear >= 50) {
			return Route{}, "Hãy chọn khoảng năm theo thứ tự tăng dần, tối đa 50 năm."
		}
	case IntentOSMNearby, IntentOSMDistance, IntentOSMRanking:
		// OpenStreetMap snapshot queries cannot honor a historical year.
		if req.Year == 0 {
			if years := distinctMarketYears(text); len(years) != 0 {
				req.Year = years[0]
			}
		}
	case IntentGeographyLookup,IntentAdminAreaChildren,IntentAreaVersionsComparison,IntentBoundaryCoverage:
		// Tên tỉnh được đối chiếu với danh mục GIS trong executor.
	default:
		return Route{}, "Hãy chọn tra địa giới, chỉ tiêu thị trường hoặc pháp luật."
	}
	if !auto && req.Intent != IntentGeographyLookup && req.AreaName != "" && req.BoundaryCode == "" && temporal.BoundaryAsOf=="" {
		return Route{}, "Hãy chọn phiên bản địa giới cho địa bàn này."
	}
	return Route{Request: req, Auto: auto}, ""
}
