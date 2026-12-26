package domains

import "encoding/json"

// PlanningMapFilter giới hạn một lần đọc bởi địa bàn, phiên bản nguồn và viewport.
type PlanningMapFilter struct {
	AreaID, RunID int64
	BBox OSMBBox
	Tolerance float64
	Limit int32
}

type PlanningMapCollection struct {
	Type string `json:"type"`
	Features []json.RawMessage `json:"features"`
	Count int `json:"count"`
	Truncated bool `json:"truncated"`
	RunID int64 `json:"run_id"`
}
