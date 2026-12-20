package mcpbridge

import (
	"encoding/json"
	"strings"

	"app/internal/assistant"
	"app/internal/assistant/tools"
	"app/internal/mcpagent"
)

func projectAdvisory(item mcpagent.Evidence, add func(string,assistant.Evidence), note func(string)) {
	var out assistant.Result
	if json.Unmarshal(item.Data,&out)!=nil { return }
	note(out.Message)
	for _, row:=range out.Evidence {
		if row.Observation!=nil {
			source:=row.Observation.Source
			if source.Name=="" && source.Table=="" { continue }
		}
		if row.Legal==nil && row.OSM==nil && row.Observation==nil { continue }
		add(item.Tool,row)
	}
	report:=out.Investment
	if report==nil || len(out.Evidence)==0 || out.Status!="answered" { return }
	summary:=assistant.Evidence{
		Kind:"mcp_advisory_run",
		CatalogText:"Sàng lọc cấp tỉnh. Trọng số do server quản lý; điểm tạm không phải xếp hạng cuối. Chưa xác minh điều kiện của dự án tại khu đất.",
		AdvisoryReport:report, AdvisoryAsOf:out.AsOf,
	}
	add(item.Tool,summary)
	for _, candidate:=range report.Candidates {
		a:=candidate.Assessment
		if a==nil { continue }
		area:=&tools.MarketAreaReference{Name:candidate.Name,FullName:candidate.Name,AdminLevel:1,BoundaryCode:report.BoundaryCode}
		metric:=func(code,label,unit string,value float64){
			add(item.Tool,assistant.Evidence{Kind:"mcp_score",Area:area,Observation:&tools.AreaIndicatorObservation{
				IndicatorCode:code,IndicatorName:label,Year:report.Year,Unit:unit,Value:value,
				Source:tools.IndicatorSourceReference{Name:"Go Scoring Engine · "+report.ProfileCode+"-"+report.ProfileVersion},
			}})
		}
		metric("mcp_coverage","Độ phủ trọng số","%",100*a.Coverage)
		if a.ProvisionalScore!=nil {
			metric("mcp_provisional_score","Điểm sàng lọc tạm (không xếp hạng cuối)","điểm",*a.ProvisionalScore)
		}
		if a.Score!=nil {
			metric("mcp_score","Điểm sàng lọc đã qua ràng buộc","điểm",*a.Score)
		}
		for _, constraint:=range a.Constraints {
			if constraint.Status=="unknown" && strings.TrimSpace(constraint.Reason)!="" {
				note(candidate.Name+": "+constraint.Reason)
			}
		}
	}
}
