package tools

import (
	"app/internal/domains"
	"context"
	"errors"
	"fmt"
	"strings"
)

const defaultRankingLimit int32 = 10

type AreaRankingReader interface {
	ListRankings(
		ctx context.Context,
		indicatorCode string,
		year int16,
		boundaryCode string,
		order string,
		limit int32,
		offset int32,
	) (domains.MarketRankingResult, error)
}

type ListAreaRankingsTool struct {
	market AreaRankingReader
}

func NewListAreaRankingsTool(
	market AreaRankingReader,
) (*ListAreaRankingsTool, error) {
	if market == nil {
		return nil, errors.New("area ranking service is required")
	}

	return &ListAreaRankingsTool{market: market}, nil
}

type ListAreaRankingsInput struct {
	AdminLevel int16 `json:"admin_level,omitempty"`
	ParentAreaID int64 `json:"parent_area_id,omitempty"`
	TargetAreaID int64 `json:"target_area_id,omitempty"`
	IndicatorCode string `json:"indicator_code" jsonschema:"Mã chỉ tiêu dùng để xếp hạng"`
	Year          int16  `json:"year" jsonschema:"Năm xếp hạng"`
	BoundaryCode  string `json:"boundary_code,omitempty" jsonschema:"Phiên bản địa giới"`
	Order         string `json:"order,omitempty" jsonschema:"desc cho cao nhất, asc cho thấp nhất"`
	Limit         int32  `json:"limit,omitempty" jsonschema:"Số kết quả, tối đa 50"`
	Offset        int32  `json:"offset,omitempty"`
}

type MarketBoundaryOutput struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type AreaRankingItemOutput struct {
	Rank     int64  `json:"rank"`
	AreaID   int64  `json:"area_id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	FullName string `json:"full_name"`

	Value float64 `json:"value"`
	Unit  string  `json:"unit"`

	Source IndicatorSourceReference `json:"source"`
}

type ListAreaRankingsOutput struct {
	Indicator IndicatorDefinitionOutput `json:"indicator"`
	Year      int16                     `json:"year"`
	Boundary  MarketBoundaryOutput      `json:"boundary"`

	Order  string `json:"order"`
	Limit  int32  `json:"limit"`
	Offset int32  `json:"offset"`
	Total  int64  `json:"total"`

	Items []AreaRankingItemOutput `json:"items"`
}

func (tool *ListAreaRankingsTool) Execute(
	ctx context.Context,
	input ListAreaRankingsInput,
) (ListAreaRankingsOutput, error) {
	limit := input.Limit
	if limit == 0 {
		limit = defaultRankingLimit
	}
	if limit < 1 || limit > 50 {
		return ListAreaRankingsOutput{},
			errors.New("limit must be between 1 and 50")
	}

	run := tool.market.ListRankings
	if input.AdminLevel==3 || input.ParentAreaID!=0 || input.TargetAreaID!=0 {
		scoped,ok:=tool.market.(interface { ListRankingsScoped(context.Context,string,int16,string,string,int32,int32,int16,int64,int64)(domains.MarketRankingResult,error) })
		if !ok {return ListAreaRankingsOutput{},errors.New("scoped ranking unavailable")}
		run = func(ctx context.Context, code string, year int16, boundary, order string, limit, offset int32)(domains.MarketRankingResult,error){
			level:=input.AdminLevel; if level==0 {level=1}
			return scoped.ListRankingsScoped(ctx,code,year,boundary,order,limit,offset,level,input.ParentAreaID,input.TargetAreaID)
		}
	}
	result, err := run(
		ctx,
		strings.ToLower(strings.TrimSpace(input.IndicatorCode)),
		input.Year,
		strings.TrimSpace(input.BoundaryCode),
		strings.ToLower(strings.TrimSpace(input.Order)),
		limit,
		input.Offset,
	)
	if err != nil {
		return ListAreaRankingsOutput{}, fmt.Errorf(
			"list area rankings: %w",
			err,
		)
	}

	items := make(
		[]AreaRankingItemOutput,
		0,
		len(result.Items),
	)

	for _, item := range result.Items {
		items = append(items, AreaRankingItemOutput{
			Rank:     item.Rank,
			AreaID:   item.AreaID,
			Code:     item.Code,
			Name:     item.Name,
			FullName: item.FullName,
			Value:    item.Value,
			Unit:     item.Unit,
			Source:   toIndicatorSourceReference(item.Source),
		})
	}

	return ListAreaRankingsOutput{
		Indicator: IndicatorDefinitionOutput{
			ID:             result.Indicator.ID,
			Code:           result.Indicator.Code,
			Name:           result.Indicator.Name,
			Domain:         result.Indicator.Domain,
			Description:    result.Indicator.Description,
			DefaultUnit:    result.Indicator.DefaultUnit,
			HigherIsBetter: result.Indicator.HigherIsBetter,
		},
		Year: result.Year,
		Boundary: MarketBoundaryOutput{
			ID:   result.Boundary.ID,
			Code: result.Boundary.Code,
			Name: result.Boundary.Name,
		},
		Order:  result.Order,
		Limit:  result.Limit,
		Offset: result.Offset,
		Total:  result.Total,
		Items:  items,
	}, nil
}
