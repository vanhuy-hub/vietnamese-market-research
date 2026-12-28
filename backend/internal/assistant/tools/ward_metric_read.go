package tools

import (
    "app/internal/domains"
    "encoding/json"
    "fmt"
    "math"
    "strconv"
    "strings"
)

const WardMetricBoundary = "vn_admin_2025_34"
const WardIncomeCode = "income_per_capita_annual"

// WardMetricFact retains the actual period and provenance of every value.
// A snapshot is not an annual observation; Year == 0 is intentional.
type WardMetricFact struct {
    Area MarketAreaReference `json:"area"`
    IndicatorCode string `json:"indicator_code"`
    MetricName string `json:"metric_name"`
    Value float64 `json:"value"`
    Unit string `json:"unit"`
    PeriodKey string `json:"period_key"`
    PeriodLabel string `json:"period_label"`
    Source string `json:"source"`
    Year int16 `json:"year,omitempty"`
    Rank int `json:"rank,omitempty"`
}

type WardMetricCoverage struct {
    Total int `json:"total"`
    WithData int `json:"with_data"`
    WardType string `json:"ward_type"`
    IndicatorCode string `json:"indicator_code,omitempty"`
}

func IsWardSnapshotCode(code string) bool { return isWardScreenMetric(code) }
func IsWardPeerMetric(code string) bool { return IsWardSnapshotCode(code) || code==WardIncomeCode || code=="area" }

func ValidWardType(t string) bool {
    switch t {case "", "all", "ward", "commune", "township", "special_zone":return true};return false
}
func WardTypeMatches(t, actual string) bool {return t=="" || t=="all" || t==actual}

// ReadWardMetricFacts reads the same validated read model as the ward map.
// Annual income is selected for one shared year, one dataset/unit across all
// wards. Snapshot values carry the snapshot run key. Missing values are absent.
func ReadWardMetricFacts(wards []domains.WardSummary, code string, annualYear int16) ([]WardMetricFact,error) {
    if !IsWardPeerMetric(code) { return nil,fmt.Errorf("unsupported ward metric: %s",code) }
    if annualYear!=0 && (annualYear<1800 || annualYear>2200) {return nil,fmt.Errorf("invalid annual year")}
    type candidate struct { fact WardMetricFact; key string }
    var rows []candidate
    seenWard:=map[int64]bool{}
    latest:=int16(0)
    for _, w:=range wards {
        if w.ID<=0 || w.ParentCode!="48" || w.AdminLevel!=3 || seenWard[w.ID] {return nil,fmt.Errorf("invalid or duplicate current Da Nang ward")}
        seenWard[w.ID]=true
        name:=w.FullName; if name=="" {name=w.Name}
        a:=MarketAreaReference{ID:w.ID,Code:w.Code,Name:w.Name,FullName:name,AdminLevel:3,AdminType:w.AdminType,BoundaryCode:WardMetricBoundary,ParentName:w.ParentName}
        if code=="area" {
            if w.AreaSquareKM!=nil && *w.AreaSquareKM>0 && !math.IsInf(*w.AreaSquareKM,0) && !math.IsNaN(*w.AreaSquareKM) {
                rows=append(rows,candidate{WardMetricFact{Area:a,IndicatorCode:code,MetricName:"Diện tích địa giới",Value:*w.AreaSquareKM,Unit:"km²",PeriodKey:"boundary:"+WardMetricBoundary,PeriodLabel:"Địa giới hiện tại (không phải kỳ thống kê)",Source:"Hồ sơ địa giới hành chính"},"boundary:"+WardMetricBoundary})
            }
            continue
        }
        var metrics []wardScreenMetric
        if len(w.ComparisonMetrics)>0 && json.Unmarshal(w.ComparisonMetrics,&metrics)!=nil {return nil,fmt.Errorf("invalid ward comparison metrics")}
        for _,m:=range metrics {
            year:=int16(0)
            if IsWardSnapshotCode(code) {
                if m.Key!="snapshot:"+code {continue}
                if !strings.HasPrefix(m.PeriodKey,"snapshot:"){return nil,fmt.Errorf("invalid snapshot period")}
            } else {
                if !strings.HasPrefix(m.Key,"annual:"+code+":"){continue}
                y,e:=strconv.ParseInt(m.PeriodKey,10,16); if e!=nil || y<1800 || y>2200 {return nil,fmt.Errorf("invalid annual period")}; year=int16(y)
                if annualYear!=0 && year!=annualYear {continue}
            }
            if m.Value==nil {continue}
            if math.IsNaN(*m.Value)||math.IsInf(*m.Value,0)||m.Name==""||m.Unit==""||m.Source==""||m.PeriodLabel=="" {return nil,fmt.Errorf("invalid ward metric value or provenance")}
            if code==WardIncomeCode && m.Unit!="triệu đồng/người/năm" {return nil,fmt.Errorf("incompatible ward income unit")}
            if year>latest {latest=year}
            rows=append(rows,candidate{WardMetricFact{Area:a,IndicatorCode:code,MetricName:m.Name,Value:*m.Value,Unit:m.Unit,PeriodKey:m.PeriodKey,PeriodLabel:m.PeriodLabel,Source:m.Source,Year:year},m.Key})
        }
    }
    out:=[]WardMetricFact{}
    seen:=map[int64]bool{}
    var key string
    for _,r:=range rows {
        f:=r.fact
        if f.Year>0 && annualYear==0 && f.Year!=latest {continue}
        if seen[f.Area.ID] {return nil,fmt.Errorf("multiple ward values for same metric and period")};seen[f.Area.ID]=true
        if len(out)>0 && (key!=r.key || out[0].PeriodKey!=f.PeriodKey || out[0].Source!=f.Source || out[0].Unit!=f.Unit || out[0].PeriodLabel!=f.PeriodLabel) {return nil,fmt.Errorf("incompatible ward metric periods or sources")}
        key=r.key;out=append(out,f)
    }
    return out,nil
}
