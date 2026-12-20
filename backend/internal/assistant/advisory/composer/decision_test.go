package composer

import "testing"

func TestDecisionSchemaCannotSupplyUnverifiedFacts(t *testing.T){
	in:=DecisionInput{Lead:[]Block{{ID:"L",Text:"Lead"}},Tradeoff:[]Block{{ID:"T",Text:"Tradeoff"}},Next:[]Block{{ID:"N",Text:"Next"}}}
	if _,err:=decodeDecision(in,`{"lead":"L","tradeoff":"T","next_step":"N"}`);err!=nil{t.Fatal(err)}
	for _,s:=range []string{
		`{"lead":"L","tradeoff":"T","next_step":"N","text":"Invest immediately"}`,
		`{"lead":"L","lead":"L","tradeoff":"T","next_step":"N"}`,
		`{"lead":"T","tradeoff":"L","next_step":"N"}`,
		`{"lead":"L","tradeoff":"fake","next_step":"N"}`,
		`{"lead":"L","tradeoff":"T","next_step":"N"} {}`,
	}{
		if _,err:=decodeDecision(in,s);err==nil{t.Fatalf("accepted %s",s)}
	}
}
