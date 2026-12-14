package tools

import (
	"context"

	"app/internal/domains"
)

type AreaOSMSummaryReader interface {
	GetSummary(context.Context, string, int64) (domains.OSMSummary, error)
}

type GetAreaOSMSummaryTool struct {
	Reader AreaOSMSummaryReader
}

func (t GetAreaOSMSummaryTool) Execute(ctx context.Context, boundary string, areaID int64) (domains.OSMSummary, error) {
	return t.Reader.GetSummary(ctx, boundary, areaID)
}
