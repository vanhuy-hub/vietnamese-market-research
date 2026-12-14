package planner

import "testing"

func TestV2KeepsRecoverablePlanAndRejectsUnknownExecution(t *testing.T) {
	out,err:=decodeTurn([]byte(`{"schema_version":2,"status":"ready","intent":"investment_advisory","operation":"assess_project","locations":["Hà Nội"],"sector":"high_tech_new","criteria":[{"key":"not_in_catalog","priority":"preferred"}],"data_needs":["economy","labor","infrastructure"]}`))
	if err!=nil{t.Fatal(err)}
	out=RepairTurn(out)
	if err:=ValidateTurn(out);err!=nil || out.Sector!="unknown" || out.SectorText!="high_tech_new" || len(out.Criteria)!=0 || len(out.Warnings)!=2 || len(out.DataNeeds)!=3{
		t.Fatalf("plan=%+v err=%v",out,err)
	}
	for _,raw:=range []string{
		`{"schema_version":2,"operation":"assess_project","sql":"SELECT *"}`,
		`{"schema_version":2,"operation":"assess_project","url":"https://example.com"}`,
		`{"schema_version":2,"operation":"assess_project","date":"2025-07-01"}`,
		`{"schema_version":2,"operation":"assess_project","document_id":"123"}`,
		`{"schema_version":2,"operation":"assess_project","data_needs":["delete_data"]}`,
	}{
		p,err:=decodeTurn([]byte(raw))
		if err==nil && ValidateTurn(RepairTurn(p))==nil{t.Fatalf("accepted %s",raw)}
	}
}
