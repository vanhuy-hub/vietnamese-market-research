package planner

import "testing"

func TestTurnPlannerRejectsUntrustedExecutionFields(t *testing.T){
	for _,fixture:=range []string{
		`{"operation":"assess_project","area_id":100}`,
		`{"operation":"assess_project","operation":"legal"}`,
		`{"Operation":"legal"}`,
		`{"operation":"assess_project","score":100}`,
		`{"operation":"revise_investment_analysis","criteria":[{"key":"port_access","priority":"required","weight":90}]}`,
		`{"operation":"legal"} {"operation":"legal"}`,
	}{
		if _,err:=decodeTurn([]byte(fixture));err==nil{t.Fatalf("accepted %s",fixture)}
	}
}

func TestTurnPlannerValidatesRevisionContract(t *testing.T){
	p,err:=decodeTurn([]byte(`{"operation":"revise_investment_analysis","add":["Quảng Ninh"],"criteria":[{"key":"land_cost","priority":"preferred"}]}`))
	if err!=nil{t.Fatal(err)}
	if err:=ValidateTurn(p);err!=nil{t.Fatal(err)}
	p.Operation="assess_project"
	if ValidateTurn(p)==nil{t.Fatal("add allowed outside revision")}
}
