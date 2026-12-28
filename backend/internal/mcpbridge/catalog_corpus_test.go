package mcpbridge

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestMCP100QuestionCatalogRegression(t *testing.T) {
	raw,err:=os.ReadFile("testdata/investment_questions.tsv")
	if err!=nil { t.Fatal(err) }
	rows:=strings.Split(strings.TrimSpace(string(raw)),"\n")
	if len(rows)!=100 { t.Fatalf("want 100 questions, got %d",len(rows)) }
	prior:=""
	for i,row:=range rows {
		parts:=strings.SplitN(row,"\t",2)
		if len(parts)!=2 || parts[0]!=strconv.Itoa(i+1) { t.Fatalf("bad row %d",i+1) }
		if i<51 || i>=60 { prior="" }
		got:=chooseDomain(parts[1],prior)
		tools:=toolsForDomain(got)
		if len(tools)<3 || len(tools)>catalogTestLimit(got) || tools["execute_sql"] || tools["delete_data"] {
			t.Errorf("case %d: invalid catalog %s %v",i+1,got,tools)
		}
		if i>=50 && i<60 {
			if got!="advisory" { t.Errorf("case %d lost investment context, got %s",i+1,got) }
			prior=got
		}
	}
}
