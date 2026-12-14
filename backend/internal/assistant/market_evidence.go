package assistant

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"app/internal/assistant/tools"
)

func addMarketEvidence(result *Result, area tools.MarketAreaReference, row tools.AreaIndicatorObservation) string {
	id := fmt.Sprintf("E%d",len(result.Evidence)+1)
	result.Evidence = append(result.Evidence,Evidence{ID:id,Kind:"economic",Area:&area,Observation:&row,DisplayValue:quantity(row.Value,row.Unit)})
	return id
}

func quantity(value float64, unit string) string {
	return strings.TrimSpace(formatIndicatorValue(value,unit)+" "+strings.TrimSpace(unit))
}

func delta(value float64, unit string) string {
	formatted := formatIndicatorValue(value, unit)
	if value > 0 && formatted != "0" && formatted != "—" {
		return "+" + formatted
	}
	return formatted
}

func seriesAnswer(out tools.GetIndicatorSeriesOutput) Result {
	return seriesAnswerForYears(out,nil)
}

func seriesAnswerForYears(out tools.GetIndicatorSeriesOutput, requested []int16) Result {
	result := Result{Status:"answered"}
	startArea := out.Area.Name
	if startArea == "" { startArea = out.Area.FullName }
	if out.Area.ParentName!="" {startArea+=" · "+out.Area.ParentName}
	for _, group := range out.Series {
		var points []tools.IndicatorSeriesPointOutput
		seenYears:=make(map[int16]bool)
		for _,point:=range group.Points{
			if len(requested)==0 || containsMarketYear(requested,point.Year){
				points=append(points,point)
				seenYears[point.Year]=true
			}
		}
		sort.SliceStable(points,func(i,j int)bool{ return points[i].Year < points[j].Year })
		if len(points) == 0 { continue }
		if len(result.Evidence)+len(points) > 150 {
			return clarification("Chuỗi này có nhiều phân tổ. Hãy thu hẹp khoảng năm để xem đủ số liệu.")
		}
		header := strings.TrimSpace(out.Indicator.Name+" "+startArea)
		if note := formatIndicatorBreakdown(group.Dimensions); note != "" { header += " ("+note+")" }
		lines := []string{header+":"}
		ids := make([]string,0,len(points))
		for _, point := range points {
			row := tools.AreaIndicatorObservation{
				IndicatorID:out.Indicator.ID, IndicatorCode:out.Indicator.Code, IndicatorName:out.Indicator.Name,
				Year:point.Year, Value:point.Value, Unit:group.Unit, Dimensions:group.Dimensions, Source:point.Source,
			}
			ids = append(ids,addMarketEvidence(&result,out.Area,row))
			lines = append(lines,fmt.Sprintf("• %d: %s",point.Year,quantity(point.Value,group.Unit)))
		}
		first,last := points[0],points[len(points)-1]
		if first.Year != last.Year && (len(requested)==0 || seenYears[requested[0]] && seenYears[requested[len(requested)-1]]) {
			diff := last.Value-first.Value
			change := strings.TrimSpace(delta(diff,group.Unit)+" "+group.Unit)
			if first.Value > 0 {
				percent := (diff / first.Value) * 100
				if !math.IsInf(percent,0) && !math.IsNaN(percent) { change += " ("+delta(percent,"%")+"%)" }
			}
			lines = append(lines,fmt.Sprintf("Thay đổi %d–%d: %s.",first.Year,last.Year,change))
		}
		if len(requested)>0 {
			var missing []string
			for _,year:=range requested{if !seenYears[year]{missing=append(missing,fmt.Sprint(year))}}
			if len(missing)>0{lines=append(lines,"Chưa có dữ liệu cho năm "+strings.Join(missing,", ")+".")}
		} else if len(points) < int(out.ToYear-out.FromYear)+1 {
			lines = append(lines,"Chỉ liệt kê những năm có dữ liệu.")
		}
		result.Claims = append(result.Claims,Claim{Text:strings.Join(lines,"\n"),EvidenceIDs:ids})
	}
	if len(result.Claims) == 0 { return noMarketData(startArea) }
	return result
}

func containsMarketYear(years []int16, want int16)bool{
	for _,year:=range years{if year==want{return true}}
	return false
}

func comparisonKey(row tools.AreaIndicatorObservation) (string,bool) {
	unit := strings.TrimSpace(row.Unit)
	var object map[string]json.RawMessage
	raw := strings.TrimSpace(string(row.Dimensions))
	if raw != "" && raw != "null" && json.Unmarshal(row.Dimensions,&object) != nil { return "",false }
	if len(object) == 0 { return unit+"\x00{}",true }
	encoded,err := json.Marshal(object)
	if err != nil { return "",false }
	return unit+"\x00"+string(encoded),true
}

func compareSeveralIndicators(codes []string,year int16,sets []tools.GetAreaIndicatorsOutput)Result{
	result:=Result{Status:"answered"}
	var missing []string
	for _,code:=range codes {
		part:=comparisonAnswer(code,year,sets)
		if part.Status!="answered"{
			name:=code
			search:
			for _,set:=range sets{
				for _,row:=range set.Observations{
					if row.IndicatorCode==code && row.IndicatorName!=""{name=row.IndicatorName;break search}
				}
			}
			missing=append(missing,name)
			continue
		}
		remap:=make(map[string]string,len(part.Evidence))
		for _,item:=range part.Evidence{
			old:=item.ID
			item.ID=fmt.Sprintf("E%d",len(result.Evidence)+1)
			remap[old]=item.ID
			result.Evidence=append(result.Evidence,item)
		}
		for _,claim:=range part.Claims{
			for i,id:=range claim.EvidenceIDs{claim.EvidenceIDs[i]=remap[id]}
			result.Claims=append(result.Claims,claim)
		}
	}
	if len(result.Claims)==0{result.Status="insufficient_evidence"}
	if len(missing)>0 {
		result.Message=fmt.Sprintf("Năm %d chưa có số liệu cùng đơn vị và phân tổ giữa các địa bàn cho: %s.",year,strings.Join(missing,", "))
	}
	return result
}

func comparisonAnswer(code string,year int16,sets []tools.GetAreaIndicatorsOutput) Result {
	if len(sets)<2 { return clarification("Chọn ít nhất hai tỉnh/thành phố để so sánh.") }
	result := Result{Status:"answered"}
	pairs := make([]map[string]tools.AreaIndicatorObservation,len(sets))
	for i, group := range sets {
		pairs[i] = make(map[string]tools.AreaIndicatorObservation)
		duplicate := make(map[string]bool)
		for _, row := range group.Observations {
			key,ok := comparisonKey(row)
			if !ok || row.Year != year || row.IndicatorCode != code || duplicate[key] { continue }
			if _,exists := pairs[i][key]; exists {
				delete(pairs[i],key)
				duplicate[key] = true
				continue
			}
			pairs[i][key]=row
		}
	}
	keys := make([]string,0,len(pairs[0]))
	for key := range pairs[0] { keys=append(keys,key) }
	sort.Strings(keys)
	for _,key := range keys {
		all := true
		for _,pair := range pairs[1:] { if _,ok := pair[key]; !ok { all = false; break } }
		if !all { continue }
		row := pairs[0][key]
		label := row.IndicatorName
		if breakdown := formatIndicatorBreakdown(row.Dimensions); breakdown != "" { label += " ("+breakdown+")" }
		lines := []string{fmt.Sprintf("%s năm %d:",label,year)}
		ids := make([]string,0,len(sets))
		var low,high float64
		var lowName,highName string
		for i,set := range sets {
			item := pairs[i][key]
			name := set.Area.Name
			if name == "" { name = set.Area.FullName }
			if set.Area.ParentName!="" {name+=" · "+set.Area.ParentName}
			lines=append(lines,"• "+name+": "+quantity(item.Value,item.Unit))
			ids=append(ids,addMarketEvidence(&result,set.Area,item))
			if i==0 || item.Value<low { low,lowName = item.Value,name }
			if i==0 || item.Value>high { high,highName = item.Value,name }
		}
		if high==low {
			lines=append(lines,"Các địa bàn có cùng giá trị.")
		} else {
			diff := quantity(high-low,row.Unit)
			lines=append(lines,fmt.Sprintf("%s cao hơn %s: %s.",highName,lowName,diff))
		}
		result.Claims=append(result.Claims,Claim{Text:strings.Join(lines,"\n"),EvidenceIDs:ids})
	}
	if len(result.Claims)==0 {
		return Result{Status:"insufficient_evidence",Message:fmt.Sprintf("Năm %d không có số liệu cùng đơn vị và phân tổ để so sánh trực tiếp.",year)}
	}
	return result
}
