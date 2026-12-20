package domains

type AdvisoryRunScope struct {
	Areas []string
	Sector string
	BoundaryCode string
	ProfileCode string
	LegalAsOf string
	Year int16
}
