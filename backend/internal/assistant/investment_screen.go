package assistant

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"app/internal/assistant/tools"
)

// This is a freight shortlist, not a national ranking of investment suitability.
func (s *Service) screenNationalLogistics(ctx context.Context,req Request,p investmentDirective)(Result,error){
	out:=Result{Intent:IntentInvestmentAdvisory,Status:"insufficient_evidence",TemporalScope:&TemporalScope{BoundaryCode:boundaryAfter2025}}
	if s.tools.Rankings==nil{
		out.Message="Chưa kết nối được dữ liệu vận tải để lập danh sách khảo sát."
		return out,nil
	}
	const indicator="freight_volume"
	year:=req.Year
	if year==0{
		years:=distinctMarketYears(foldQuestion(req.Question))
		if len(years)>1{out.Status,out.Message="needs_clarification","Bạn muốn lập danh sách theo năm nào?";return out,nil}
		if len(years)==1{year=years[0]}
	}
	call,cancel:=context.WithTimeout(ctx,8*time.Second)
	defer cancel()
	if year==0{
		if s.tools.ListProvinces!=nil{
			provinces,err:=s.tools.ListProvinces(call,boundaryAfter2025)
			if err==nil{
				var areas []AreaContext
				for _,province:=range provinces{if province.ID>0 && province.AdminLevel==1{areas=append(areas,AreaContext{ID:province.ID})}}
				if len(areas)>0{year=s.tools.investmentYear(call,areas,[]investmentMetric{{indicator,indicator}})}
			}
		}
	}
	if year==0 || year<1900 || int(year)>time.Now().Year(){
		out.Message="Chưa xác định được một năm dữ liệu vận tải phù hợp. Bạn có thể ghi rõ năm cần tra."
		return out,nil
	}
	ranks,err:=s.tools.Rankings.Execute(call,tools.ListAreaRankingsInput{IndicatorCode:indicator,BoundaryCode:boundaryAfter2025,Year:year,AdminLevel:1,Order:"desc",Limit:50})
	if ctx.Err()!=nil{return Result{},ctx.Err()}
	if err!=nil || ranks.Boundary.Code!=boundaryAfter2025 || ranks.Year!=year || ranks.Indicator.Code!=indicator ||
		ranks.Total!=int64(len(ranks.Items)) || len(ranks.Items)==0{
		out.Message="Chưa có bộ số liệu vận tải đủ đồng nhất để lập danh sách toàn quốc."
		return out,nil
	}
	rows:=make([]tools.AreaRankingItemOutput,0,len(ranks.Items))
	unit:=strings.TrimSpace(ranks.Items[0].Unit)
	for _,row:=range ranks.Items{
		if unit=="" || strings.TrimSpace(row.Unit)!=unit || row.AreaID<=0 || row.Value<0 ||
			math.IsNaN(row.Value) || math.IsInf(row.Value,0) || !fullInvestmentCoverage(row.Source){continue}
		rows=append(rows,row)
	}
	if len(rows)==0{
		out.Message="Không có số liệu đủ nguồn và độ phủ để lập danh sách khảo sát."
		return out,nil
	}
	out.Status="lookup_only"
	out.Message=fmt.Sprintf("Gợi ý tối đa 5 địa phương để khảo sát, dựa riêng trên khối lượng hàng hóa vận chuyển năm %d (%d tỉnh/thành có số liệu phù hợp). Đây không phải xếp hạng độ phù hợp dự án; chưa xét địa điểm, chi phí đất, đường vào hoặc điều kiện pháp lý.",year,len(rows))
	out.Claims=append(out.Claims,investmentCriteriaClaims(p)...)
	for _,row:=range rows[:min(5,len(rows))]{
		area:=tools.MarketAreaReference{ID:row.AreaID,Name:row.Name,FullName:row.FullName,Code:row.Code,AdminLevel:1,BoundaryCode:boundaryAfter2025}
		observation:=tools.AreaIndicatorObservation{IndicatorCode:indicator,IndicatorName:"Khối lượng hàng hóa vận chuyển",Year:year,Value:row.Value,Unit:row.Unit,Source:row.Source}
		id:=addMarketEvidence(&out,area,observation)
		out.Claims=append(out.Claims,sectionClaim("Gợi ý khảo sát",row.Name,quantity(row.Value,row.Unit),id))
	}
	s.composeInvestmentDecision(ctx,req,"screen_locations","logistics",nil,&out)
	if ctx.Err()!=nil{return Result{},ctx.Err()}
	return out,nil
}
