package planner

import "testing"

func TestAdvisoryPlanner(t *testing.T){
	input:=Input{Question:"So sánh dự án kho bãi",AreaNames:[]string{"Hà Nội","Bắc Ninh"}}
	ok:=[]byte("{\"mode\":\"area_comparison\",\"sector\":\"logistics\",\"criteria\":[\"freight_volume\"]}")
	out,err:=Decode(ok)
	if err!=nil || Validate(out,input)!=nil{t.Fatalf("valid plan rejected: %+v %v",out,err)}
	input.Question="Có nên đầu tư vào khu vực này?"
	if Validate(out,input)==nil{t.Fatal("invented sector accepted")}
	input.Question="Dự án logistics"
	input.AreaNames=[]string{"Hà Nội"}
	if Validate(out,input)==nil{t.Fatal("comparison without distinct areas accepted")}
	for _,raw:=range []string{
		"{\"mode\":\"area_comparison\",\"mode\":\"area_snapshot\",\"sector\":\"unknown\",\"criteria\":[]}",
		"{\"mode\":\"area_snapshot\",\"sector\":\"unknown\",\"criteria\":[],\"score\":100}",
		"{\"mode\":\"area_snapshot\",\"sector\":null,\"criteria\":[]}",
		string(ok)+" {}",
	}{
		if _,err:=Decode([]byte(raw));err==nil{t.Fatalf("invalid JSON accepted: %s",raw)}
	}
}
