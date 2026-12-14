package planner

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"unicode/utf8"
)

type planField struct {
	name string
	shape planShape
	required bool
}

type planShape struct {
	kind byte
	properties []planField
	elements *planShape
	maxItems int
	maxChars int
	enum []string
	nullable bool
}

func planString(limit int, enum ...string)planShape{return planShape{kind:'s',maxChars:limit,enum:enum}}
func planObject(fields ...planField)planShape{return planShape{kind:'{',properties:fields}}
func planArray(elem planShape,max int)planShape{return planShape{kind:'[',elements:&elem,maxItems:max}}
func optional(name string,shape planShape)planField{return planField{name,shape,false}}
func required(name string,shape planShape)planField{return planField{name,shape,true}}

var legalPlanShape = planObject(
	required("schema_version",planShape{kind:'i'}),
	required("status",planString(32,StatusReady,StatusNeedsClarification,StatusUnsupported)),
	required("intent",planString(32,IntentLegal,IntentUnsupported)),
	optional("operation",planString(40,"",OperationResolveDocument,OperationDocumentOverview,OperationReadExactProvision,
		OperationSearchWithinDocument,OperationLegalMetadata,OperationLegalApplicability,OperationLegalComparison,OperationLegalTopicSearch)),
	required("answer_policy",planString(16,PolicyDirect,PolicyCompose,PolicyNone)),
	optional("context_refs",planObject(optional("document",planString(24,"",RefCurrentDocument)))),
	optional("entities",planObject(
		optional("document_number",planString(64)),optional("document_title",planString(220)),
		optional("legal_topic",planString(320)),optional("article_number",planString(8)),optional("clause_number",planString(8)),
	)),
	optional("temporal_scope",planObject(optional("legal_as_of",planString(10)))),
	required("tool_calls",planArray(planObject(
		required("id",planString(32)),
		required("tool",planString(32,ToolResolveLegalDocument,ToolSearchLegalEvidence)),
		required("arguments",planObject(optional("document_ref",planString(24,"",RefCurrentDocument)),optional("query",planString(600)))),
		required("depends_on",planArray(planString(32),0)),
	),1)),
	optional("clarification",planShape{kind:'{',nullable:true,properties:[]planField{
		required("message",planString(360)),optional("options",planArray(planString(160),4)),
	}}),
)

var errInvalidJSON = errors.New("legal planner: invalid or unexpected JSON")
var errDuplicateJSONKey = errors.New("legal planner: duplicate JSON field")

// JSONSchema returns a fresh transport-friendly projection of the shape.
// Local Decode and Validate, not provider enforcement, are the trust boundary.
func JSONSchema() map[string]any { return legalPlanShape.schema() }

func (s planShape) schema()map[string]any{
	switch s.kind {
	case '{':
		properties:=make(map[string]any,len(s.properties))
		var requiredFields []string
		for _,field:=range s.properties{
			properties[field.name]=field.shape.schema()
			if field.required{requiredFields=append(requiredFields,field.name)}
		}
		out:=map[string]any{"type":"object","properties":properties}
		if len(requiredFields)>0{out["required"]=requiredFields}
		return out
	case '[':
		return map[string]any{"type":"array","items":s.elements.schema(),"maxItems":s.maxItems}
	case 'i':
		return map[string]any{"type":"integer"}
	default:
		out:=map[string]any{"type":"string"}
		if len(s.enum)>0{out["enum"]=append([]string(nil),s.enum...)}
		return out
	}
}

// Decode accepts exactly one small UTF-8 JSON object. A token-level pass is
// necessary: encoding/json otherwise accepts duplicate and case-folded keys.
func Decode(raw []byte)(Output,error){
	var out Output
	if len(raw)==0 || len(raw)>MaxJSONBytes || !utf8.Valid(raw){return out,errInvalidJSON}
	scanner:=json.NewDecoder(bytes.NewReader(raw))
	scanner.UseNumber()
	if err:=legalPlanShape.check(scanner);err!=nil{return out,err}
	if _,err:=scanner.Token();!errors.Is(err,io.EOF){return out,errInvalidJSON}
	typed:=json.NewDecoder(bytes.NewReader(raw))
	typed.DisallowUnknownFields()
	if err:=typed.Decode(&out);err!=nil{return Output{},errInvalidJSON}
	return out,nil
}

func (s planShape) check(dec *json.Decoder)error{
	token,err:=dec.Token()
	if err!=nil{return errInvalidJSON}
	if token==nil {
		if s.nullable{return nil}
		return errInvalidJSON
	}
	switch s.kind{
	case '{':
		if token!=json.Delim('{'){return errInvalidJSON}
		keys:=make(map[string]bool,len(s.properties))
		for dec.More(){
			keyToken,err:=dec.Token()
			key,ok:=keyToken.(string)
			if err!=nil || !ok{return errInvalidJSON}
			if keys[key]{return errDuplicateJSONKey}
			keys[key]=true
			found:=false
			for _,field:=range s.properties{
				if field.name!=key{continue}
				found=true
				if err:=field.shape.check(dec);err!=nil{return err}
				break
			}
			if !found{return errInvalidJSON}
		}
		end,err:=dec.Token()
		if err!=nil || end!=json.Delim('}'){return errInvalidJSON}
		for _,field:=range s.properties{if field.required && !keys[field.name]{return errInvalidJSON}}
	case '[':
		if token!=json.Delim('['){return errInvalidJSON}
		for size:=0;dec.More();size++{
			if size>=s.maxItems{return errInvalidJSON}
			if err:=s.elements.check(dec);err!=nil{return err}
		}
		end,err:=dec.Token()
		if err!=nil || end!=json.Delim(']'){return errInvalidJSON}
	case 's':
		value,ok:=token.(string)
		if !ok || s.maxChars>0 && utf8.RuneCountInString(value)>s.maxChars{return errInvalidJSON}
		if len(s.enum)>0{
			found:=false
			for _,allowed:=range s.enum{if value==allowed{found=true;break}}
			if !found{return errInvalidJSON}
		}
	case 'i':
		value,ok:=token.(json.Number)
		if !ok{return errInvalidJSON}
		if _,err:=strconv.Atoi(string(value));err!=nil{return errInvalidJSON}
	default:
		return errInvalidJSON
	}
	return nil
}
