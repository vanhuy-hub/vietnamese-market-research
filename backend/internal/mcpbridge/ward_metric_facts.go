package mcpbridge

import (
    "app/internal/assistant"
    "app/internal/assistant/tools"
    "fmt"
    "strings"
)

func wardMetricText(f tools.WardMetricFact) string {
    digits:=2;if f.IndicatorCode=="danang_map_ward_population"{digits=0}
    label:=f.PeriodLabel
    if tools.IsWardSnapshotCode(f.IndicatorCode){label += ", chưa rõ kỳ thống kê"}
    return fmt.Sprintf("%s: %s %s (%s; nguồn %s)",f.MetricName,screenVNNumber(f.Value,digits),f.Unit,label,f.Source)
}

// The bridge keeps administrative/snapshot values as contextual evidence,
// never as annual statistical rows. Annual income retains typed observation.
func projectWardMetricFacts(tool string, facts []tools.WardMetricFact, coverage *tools.WardMetricCoverage, add func(string,assistant.Evidence), note func(string)) {
    if coverage!=nil&&coverage.Total>0 {
        add(tool,assistant.Evidence{Kind:"catalog",CatalogText:fmt.Sprintf("Phạm vi Đà Nẵng hiện tại, loại địa bàn %s; có %d/%d địa bàn đủ dữ liệu để xếp hạng %s. Không coi địa bàn thiếu dữ liệu bằng 0.",coverage.WardType,coverage.WithData,coverage.Total,coverage.IndicatorCode)})
    }
    for _, f:=range facts {
        if f.Area.ID<=0||f.Unit==""||f.Source==""||f.PeriodLabel==""{continue}
        area:=f.Area
        display:="";if f.Rank>0{display=fmt.Sprintf("Hạng %d · %s %s",f.Rank,screenVNNumber(f.Value,2),f.Unit)}
        if f.Year>0 {
            o:=tools.AreaIndicatorObservation{IndicatorCode:f.IndicatorCode,IndicatorName:f.MetricName,Year:f.Year,Value:f.Value,Unit:f.Unit,Source:tools.IndicatorSourceReference{Name:f.Source}}
            add(tool,assistant.Evidence{Kind:"indicator",Area:&area,Observation:&o,DisplayValue:display})
        }else{
            text:=area.FullName+": "+wardMetricText(f)
            if f.Rank>0{text=area.FullName+": hạng "+fmt.Sprint(f.Rank)+", "+wardMetricText(f)}
            add(tool,assistant.Evidence{Kind:"catalog",Area:&area,CatalogText:text,DisplayValue:display})
        }
    }
    if len(facts)==0{note("Không có giá trị đúng kỳ và phạm vi đã chọn; không coi là 0.")}
}

func projectWardMetricScreen(tool string,screen *tools.WardMetricScreen,add func(string,assistant.Evidence),note func(string)){
    if screen==nil{return}
    criteria:=[]string{};for _,c:=range screen.Criteria{criteria=append(criteria,fmt.Sprintf("%s %s %s",c.IndicatorCode,c.Operator,screenVNNumber(c.Threshold,2)))}
    msg:=fmt.Sprintf("Đà Nẵng hiện tại, loại địa bàn %s. AND toàn bộ điều kiện [%s]: đủ dữ liệu %d/%d, thiếu %d, khớp %d, trang %d dòng. Không tính thiếu dữ liệu là 0.",screen.WardType,strings.Join(criteria,"; "),screen.Evaluated,screen.Total,screen.Missing,screen.Matched,len(screen.Rows))
    if screen.MixedPeriods{msg+=" Dùng kỳ riêng từng chỉ tiêu; dân số/mật độ bản chụp chưa rõ kỳ thống kê, thu nhập theo năm. Không gọi là cùng năm."}
    add(tool,assistant.Evidence{Kind:"catalog",CatalogText:msg})
    if screen.Matched>len(screen.Rows){note("Kết quả đã phân trang sau khi lọc toàn bộ tập.")}
    for _,row:=range screen.Rows{var parts []string;for _,f:=range row.Facts{parts=append(parts,wardMetricText(f))};if len(parts)==0{continue};area:=row.Area;add(tool,assistant.Evidence{Kind:"catalog",Area:&area,CatalogText:fmt.Sprintf("%s thỏa tất cả điều kiện: %s.",area.FullName,strings.Join(parts,"; "))})}
}
