package domains

import "encoding/json"

// PlanningLookupResult describes planning snapshots covering an exact WGS84
// point. It is not a cadastral determination or a permit assessment.
type PlanningLookupResult struct {
	Longitude float64               `json:"longitude"`
	Latitude float64                `json:"latitude"`
	BoundaryCode string             `json:"boundary_code"`
	Layers []PlanningLookupLayer    `json:"layers"`
	Caveats []string                `json:"caveats"`
}

type PlanningLookupLayer struct {
	LayerID int16                       `json:"layer_id"`
	Kind string                         `json:"kind"`
	Name string                         `json:"name"`
	RunID *int64                        `json:"run_id"`
	CapturedAt *string                  `json:"captured_at"`
	SourceURL *string                   `json:"source_url"`
	ExpectedCount *int64                `json:"expected_count"`
	Status string                       `json:"status"`
	Truncated bool                      `json:"truncated"`
	Features []PlanningLookupFeature   `json:"features"`
}

type PlanningLookupFeature struct {
	FeatureID int64             `json:"feature_id"`
	ObjectID int64              `json:"object_id"`
	LayerID int16               `json:"layer_id"`
	RunID int64                 `json:"run_id"`
	CategoryCode string         `json:"category_code"`
	RendererLabel string        `json:"renderer_label"`
	Properties json.RawMessage  `json:"properties"`
	OnBoundary bool             `json:"on_boundary"`
}
