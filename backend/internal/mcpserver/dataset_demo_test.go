package mcpserver

import "testing"

func TestNormalizeDatasetQuery(t *testing.T) {
	valid := datasetQuery{
		Dataset: enterpriseDataset,
		Metrics: []string{"enterprise_count", "mapped_count"},
		GroupBy: []string{"ward", "industry_group"},
		Filters: datasetFilters{WardCode: " 20242 ", Industry: " cơ khí "},
	}
	got, err := normalizeDatasetQuery(valid)
	if err != nil || got.Limit != 10 || got.OrderBy != "enterprise_count" ||
		got.Filters.WardCode != "20242" || got.Filters.Industry != "cơ khí" {
		t.Fatalf("normalize valid query: %+v, %v", got, err)
	}

	cases := []struct {
		name string
		edit func(*datasetQuery)
	}{
		{"dataset outside catalog", func(in *datasetQuery) { in.Dataset = "accounts" }},
		{"unknown dimension", func(in *datasetQuery) { in.GroupBy = []string{"raw_data"} }},
		{"duplicate metric", func(in *datasetQuery) { in.Metrics = []string{"mapped_count", "mapped_count"} }},
		{"unknown order", func(in *datasetQuery) { in.OrderBy = "ward" }},
		{"excessive limit", func(in *datasetQuery) { in.Limit = 31 }},
		{"ward requires code", func(in *datasetQuery) { in.Filters.WardCode = "Hải Châu" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := valid
			tc.edit(&in)
			if _, err := normalizeDatasetQuery(in); err == nil {
				t.Fatal("expected invalid query")
			}
		})
	}
}

func TestWardDatasetValidation(t *testing.T) {
	valid := datasetQuery{
		Dataset: wardDataset,
		Metrics: []string{"population", "population_density", "area_km2"},
		GroupBy: []string{"ward"},
	}

	if _, err := normalizeDatasetQuery(valid); err != nil {
		t.Fatalf("valid ward query rejected: %v", err)
	}

	cases := []struct {
		name  string
		query datasetQuery
	}{
		{
			"cannot sum density",
			datasetQuery{
				Dataset: wardDataset,
				Metrics: []string{"population_density"},
			},
		},
		{
			"wrong filter",
			datasetQuery{
				Dataset: wardDataset,
				Metrics: []string{"population"},
				Filters: datasetFilters{Industry: "Cơ khí"},
			},
		},
		{
			"unknown metric",
			datasetQuery{
				Dataset: wardDataset,
				Metrics: []string{"salary"},
			},
		},
		{
			"unknown dimension",
			datasetQuery{
				Dataset: wardDataset,
				Metrics: []string{"population"},
				GroupBy: []string{"year"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := normalizeDatasetQuery(tc.query); err == nil {
				t.Fatal("expected invalid query")
			}
		})
	}

	// Tổng dân số hợp lệ về schema.
	// SQL sẽ trả NULL nếu dữ liệu của tập chưa đủ.
	if _, err := normalizeDatasetQuery(datasetQuery{
		Dataset: wardDataset,
		Metrics: []string{"population"},
	}); err != nil {
		t.Fatalf("valid population total rejected: %v", err)
	}
}

func TestPlanningDatasetValidation(t *testing.T) {
	layer4, layer7, invalid := 4, 7, 3
	cases := []struct {
		name string
		query datasetQuery
		ok bool
	}{
		{"city land types", datasetQuery{Dataset: planningLandDataset, Metrics: []string{"land_area_km2"}, GroupBy: []string{"land_type"}, Filters: datasetFilters{LayerID: &layer4}}, true},
		{"ward rank exact land type", datasetQuery{Dataset: planningLandDataset, Metrics: []string{"land_share_pct"}, GroupBy: []string{"ward"}, Filters: datasetFilters{LayerID: &layer4, LandTypeCode: "ODT"}}, true},
		{"ward rank type pairs", datasetQuery{Dataset: planningLandDataset, Metrics: []string{"land_area_km2"}, GroupBy: []string{"ward", "land_type"}, Filters: datasetFilters{LayerID: &layer4}}, true},
		{"land missing layer", datasetQuery{Dataset: planningLandDataset, Metrics: []string{"land_area_km2"}, GroupBy: []string{"land_type"}}, false},
		{"land wrong layer", datasetQuery{Dataset: planningLandDataset, Metrics: []string{"land_area_km2"}, GroupBy: []string{"land_type"}, Filters: datasetFilters{LayerID: &layer7}}, false},
		{"unsafe land aggregation", datasetQuery{Dataset: planningLandDataset, Metrics: []string{"land_area_km2"}, GroupBy: []string{"ward"}, Filters: datasetFilters{LayerID: &layer4, LandTypeName: "đất ở"}}, false},
		{"project list", datasetQuery{Dataset: planningProjectsDataset, Metrics: []string{"project_count"}, GroupBy: []string{"project"}, Filters: datasetFilters{LayerID: &layer7, Term: "Hòa Khánh"}}, true},
		{"project counts by ward", datasetQuery{Dataset: planningProjectsDataset, Metrics: []string{"project_count"}, GroupBy: []string{"ward"}, Filters: datasetFilters{LayerID: &layer7}}, true},
		{"projects wrong layer", datasetQuery{Dataset: planningProjectsDataset, Metrics: []string{"project_count"}, Filters: datasetFilters{LayerID: &invalid}}, false},
		{"project unsupported grouping", datasetQuery{Dataset: planningProjectsDataset, Metrics: []string{"project_count"}, GroupBy: []string{"project", "ward"}, Filters: datasetFilters{LayerID: &layer7}}, false},
		{"nonplanning rejects planning filter", datasetQuery{Dataset: wardDataset, Metrics: []string{"population"}, Filters: datasetFilters{LayerID: &layer4}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := normalizeDatasetQuery(tc.query)
			if (err == nil) != tc.ok {
				t.Fatalf("expected valid=%v, got %v", tc.ok, err)
			}
		})
	}
}
