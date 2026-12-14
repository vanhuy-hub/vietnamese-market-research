package planner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

type Client interface { Plan(context.Context, Input) (Output, error) }

type Input struct {
	Question string
	AreaNames []string
}

type Output struct {
	Mode string `json:"mode"`
	Sector string `json:"sector"`
	Criteria []string `json:"criteria"`
}

const MaxJSONBytes = 4096
var errPlan = errors.New("invalid advisory plan")

// Decode accepts only the three documented fields, once each, with exact
// casing. This reads proposals only; it never dispatches a tool.
func Decode(raw []byte) (Output, error) {
	var out Output
	if len(raw) > MaxJSONBytes || !utf8.Valid(raw) { return out,errPlan }
	d := json.NewDecoder(bytes.NewReader(raw))
	if t,e:=d.Token();e!=nil || t!=json.Delim('{'){return out,errPlan}
	seen:=map[string]bool{}
	for d.More(){
		t,e:=d.Token()
		k,ok:=t.(string)
		if e!=nil || !ok || seen[k]{return Output{},errPlan}
		seen[k]=true
		switch k {
		case "mode","sector":
			t,e:=d.Token()
			v,ok:=t.(string)
			if e!=nil || !ok || len(v)>40{return Output{},errPlan}
			if k=="mode"{out.Mode=v}else{out.Sector=v}
		case "criteria":
			if t,e:=d.Token();e!=nil || t!=json.Delim('['){return Output{},errPlan}
			for d.More(){
				t,e:=d.Token()
				v,ok:=t.(string)
				if e!=nil || !ok || len(v)>40 || len(out.Criteria)>=5{return Output{},errPlan}
				out.Criteria=append(out.Criteria,v)
			}
			if t,e:=d.Token();e!=nil || t!=json.Delim(']'){return Output{},errPlan}
		default:return Output{},errPlan
		}
	}
	if t,e:=d.Token();e!=nil || t!=json.Delim('}') || len(seen)!=3{return Output{},errPlan}
	if _,e:=d.Token();!errors.Is(e,io.EOF){return Output{},errPlan}
	return out,nil
}

func Validate(out Output, input Input) error {
	if strings.TrimSpace(input.Question)=="" || utf8.RuneCountInString(input.Question)>2000 ||
		!utf8.ValidString(input.Question) || len(input.AreaNames)<1 || len(input.AreaNames)>4{return errPlan}
	areas:=map[string]bool{}
	for _,name:=range input.AreaNames{
		key:=fold(name)
		if key=="" || len(name)>512 || areas[key]{return errPlan}
		areas[key]=true
	}
	want:="area_snapshot"
	if len(areas)>1{want="area_comparison"}
	if out.Mode!=want || out.Sector!="unknown" && (out.Sector!="logistics" || !MentionsLogistics(input.Question)){return errPlan}
	if len(out.Criteria)==0 || len(out.Criteria)>5{return errPlan}
	seen:=map[string]bool{}
	for _,key:=range out.Criteria{
		if seen[key]{return errPlan}
		seen[key]=true
		switch key{
		case "locality_population","active_enterprises","freight_volume","major_road_presence","port_presence":
		default:return errPlan
		}
	}
	return nil
}

// MentionsLogistics requires a meaningful sector/project term, not a generic
// reference to investment, industry, an administrative area, or infrastructure.
func MentionsLogistics(question string) bool {
	q:=" "+fold(question)+" "
	for _,p:=range []string{"logistics","logistic","logictic","hau can","kho bai","kho van","van tai hang hoa","van chuyen hang hoa","trung tam phan phoi","trung tam giao nhan","chuoi cung ung","freight","warehouse"}{
		if strings.Contains(q," "+p+" "){return true}
	}
	return false
}

func fold(s string) string {
	var b strings.Builder
	for _,r:=range norm.NFD.String(strings.ToLower(s)){
		switch{
		case unicode.Is(unicode.Mn,r):
		case r=='đ':b.WriteByte('d')
		case unicode.IsLetter(r)||unicode.IsDigit(r):b.WriteRune(r)
		default:b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String())," ")
}
