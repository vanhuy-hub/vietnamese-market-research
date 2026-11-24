package gold

// TransformDatasetOptions xác định dataset Silver cần đưa sang Gold.
type TransformDatasetOptions struct {
	SourceCode string
	Database   string
	Table      string
}

// TransformReport là báo cáo của một lần transform.
//
// UpsertedRows bao gồm cả dòng mới insert và dòng cũ được update.
type TransformReport struct {
	DatasetID           int64
	SourceCode          string
	Database            string
	Table               string
	TotalObservations   int64
	MatchedExactlyOne   int64
	Unmatched           int64
	MatchedMultiple     int64
	UpsertedRows        int64
	ResolvedGeography   int64
	UnresolvedGeography int64
	NotApplicable       int64
}
