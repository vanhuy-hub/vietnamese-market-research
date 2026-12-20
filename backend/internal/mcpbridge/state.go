package mcpbridge

import (
	"fmt"
	"slices"
	"strings"

	"app/internal/assistant"
)

// Store observed scope, not text guessed by a model. Multiple years or
// documents are deliberately left unset rather than silently choosing one.
func verifiedScope(rows []assistant.Evidence) assistant.MCPScope {
	var out assistant.MCPScope
	boundaries, docs, years := map[string]bool{}, map[string]bool{}, map[int16]bool{}
	for _, row := range rows {
		if row.Area!=nil {
			name:=strings.TrimSpace(row.Area.FullName)
			if name=="" { name=strings.TrimSpace(row.Area.Name) }
			if row.Area.ParentName!="" { name += ", " + row.Area.ParentName }
			if name!="" && len(out.Areas)<4 && !slices.Contains(out.Areas,name) { out.Areas=append(out.Areas,name) }
			if row.Area.BoundaryCode!="" { boundaries[row.Area.BoundaryCode]=true }
		}
		if o:=row.Observation;o!=nil {
			if o.IndicatorCode!="" && len(out.Indicators)<6 && !slices.Contains(out.Indicators,o.IndicatorCode) {
				out.Indicators=append(out.Indicators,o.IndicatorCode)
			}
			if o.Year!=0 { years[o.Year]=true }
		}
		if l:=row.Legal;l!=nil && l.DocumentNumber!="" { docs[l.DocumentNumber]=true }
	}
	if len(boundaries)==1 { for k:=range boundaries { out.BoundaryCode=k } }
	if len(docs)==1 { for k:=range docs { out.DocumentNumber=k } }
	if len(years)==1 { for k:=range years { out.Year=k } }
	return out
}

func contextLabels(s assistant.MCPScope) []string {
	var out []string
	if len(s.Areas)>0 {
		names:=make([]string,0,4)
		for i,name:=range s.Areas { if i==4 { break }; names=append(names,boundText(name,120)) }
		out=append(out,"Địa bàn: "+strings.Join(names,"; "))
	}
	if len(s.Indicators)>0 {
		codes:=make([]string,0,6)
		for i,code:=range s.Indicators { if i==6 { break }; codes=append(codes,boundText(code,80)) }
		out=append(out,"Chỉ tiêu: "+strings.Join(codes,", "))
	}
	if s.BoundaryCode!="" { out=append(out,"Bộ địa giới: "+boundText(s.BoundaryCode,100)) }
	if s.Year>=1800 && s.Year<=2200 { out=append(out,fmt.Sprintf("Năm chỉ tiêu: %d",s.Year)) }
	if s.DocumentNumber!="" { out=append(out,"Số hiệu văn bản: "+boundText(s.DocumentNumber,100)) }
	if s.Sector!="" { out=append(out,"Ngành đầu tư: "+boundText(s.Sector,100)) }
	if s.ProfileCode!="" { out=append(out,"Hồ sơ chấm điểm: "+boundText(s.ProfileCode,100)) }
	if s.LegalAsOf!="" { out=append(out,"Mốc pháp lý đã tra: "+boundText(s.LegalAsOf,10)) }
	if s.ProjectArea!="" { out=append(out,"Diện tích do người dùng nêu: "+boundText(s.ProjectArea,64)) }
	if s.Budget!="" { out=append(out,"Ngân sách do người dùng nêu: "+boundText(s.Budget,64)) }
	if s.Workers!="" { out=append(out,"Nhu cầu lao động do người dùng nêu: "+boundText(s.Workers,64)) }
	return out
}
