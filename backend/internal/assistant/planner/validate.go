package planner

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

var (
	documentNumberShape = regexp.MustCompile("(?i)\\b[0-9]{1,7}\\s*/\\s*(?:[0-9]{4}\\s*/\\s*[a-zđ][a-zđ0-9-]{0,30}|VBHN-[a-zđ][a-zđ0-9-]{0,30})\\b")
	provisionArticleShape = regexp.MustCompile("^[1-9][0-9]{0,3}[a-zA-Z]?$")
	provisionClauseShape = regexp.MustCompile("^[1-9][0-9]{0,3}$")
	mentionedArticle = regexp.MustCompile("\\b(?:dieu|article) ([1-9][0-9]{0,3}[a-z]?)\\b")
	mentionedClause = regexp.MustCompile("\\b(?:khoan|clause) ([1-9][0-9]{0,3})\\b")
	idShape = regexp.MustCompile("^[a-z][a-z0-9_]{0,31}$")
	dateMention = regexp.MustCompile("\\b(?:[0-9]{4}[-/][0-9]{1,2}[-/][0-9]{1,2}|[0-9]{1,2}[-/][0-9]{1,2}[-/][0-9]{4})\\b")
	codePayload = regexp.MustCompile("(?is)(?:\x60{3}|(?:^|;)\\s*(?:select\\s+.{1,120}\\s+from\\s+|insert\\s+into\\s+|update\\s+\\w+\\s+set\\s+|delete\\s+from\\s+|drop\\s+(?:table|schema|database)\\s+|alter\\s+table\\s+))")
)

var (
	errInput = errors.New("legal planner: input outside supported limits")
	errOperation = errors.New("legal planner: invalid operation or answer policy")
	errEntity = errors.New("legal planner: ungrounded or invalid entity")
	errScope = errors.New("legal planner: ungrounded or invalid context or date")
	errTools = errors.New("legal planner: invalid tool proposal")
	errClarification = errors.New("legal planner: invalid clarification")
)

// ValidateInput protects the prompt budget even before a model responds.
// These strings are untrusted user language, not output constraints.
func ValidateInput(input Input)error{
	if strings.TrimSpace(input.Question)=="" || !boundedInputText(input.Question,MaxInputQuestionRunes) ||
		len(input.RecentUserTurns)>MaxRecentTurns ||
		!boundedInputText(input.DocumentNumber,64) || !boundedInputText(input.DocumentTitle,220) ||
		!boundedInputText(input.ArticleNumber,8) || !boundedInputText(input.ClauseNumber,8) ||
		input.LegalAsOf!="" && !validDate(input.LegalAsOf) {
		return errInput
	}
	for _,turn:=range input.RecentUserTurns{if !boundedInputText(turn,MaxInputQuestionRunes){return errInput}}
	return nil
}

func boundedInputText(text string,limit int)bool{
	return utf8.ValidString(text) && utf8.RuneCountInString(text)<=limit && !strings.ContainsRune(text,0)
}

func plainText(text string,limit int)bool{
	if !boundedInputText(text,limit) || codePayload.MatchString(text){return false}
	for _,r:=range text{
		if unicode.IsControl(r) || unicode.In(r,unicode.Cf) || r==utf8.RuneError{return false}
	}
	return true
}

// Validate checks operation semantics against this turn. Call it on every
// plan, including outputs from a fake Client that did not use Decode. A
// successful validation still does not authorize the proposed tool arguments.
func Validate(out Output,input Input)error{
	if err:=ValidateInput(input);err!=nil{return err}
	if out.SchemaVersion!=SchemaVersion{return errOperation}
	if out.Status!=StatusReady{return validateNonReady(out)}
	if out.Intent!=IntentLegal || !validReadyPolicy(out,input.RequireApplicability){return errOperation}
	if out.Clarification!=nil{return errClarification}
	ref:=out.ContextRefs.Document
	if ref!="" && (ref!=RefCurrentDocument || !hasCurrentDocument(input)){return errScope}
	if out.TemporalScope.LegalAsOf!="" && !groundedDate(out.TemporalScope.LegalAsOf,input){return errScope}
	if err:=validateEntities(out,input);err!=nil{return err}
	if len(out.ToolCalls)!=1{return errTools}
	call:=out.ToolCalls[0]
	if !idShape.MatchString(call.ID) || call.Arguments.DocumentRef!=ref ||
		len(call.DependsOn)!=0 || !plainText(call.Arguments.Query,600){
		return errTools
	}
	wants:=ToolSearchLegalEvidence
	if out.Operation==OperationResolveDocument{wants=ToolResolveLegalDocument}
	if call.Tool!=wants{return errTools}
	return nil
}

func validReadyPolicy(out Output,requireApplicability bool)bool{
	if out.AnswerPolicy!=PolicyDirect && out.AnswerPolicy!=PolicyCompose{return false}
	switch out.Operation{
	case OperationResolveDocument,OperationDocumentOverview,OperationReadExactProvision,OperationSearchWithinDocument:
		return !requireApplicability
	case OperationLegalMetadata:
		return true
	case OperationLegalApplicability,OperationLegalComparison,OperationLegalTopicSearch:
		return out.AnswerPolicy==PolicyCompose
	default:
		return false
	}
}

func validateNonReady(out Output)error{
	if out.Operation!="" || out.AnswerPolicy!=PolicyNone || len(out.ToolCalls)!=0 ||
		out.ContextRefs!=(ContextRefs{}) || out.Entities!=(Entities{}) || out.TemporalScope!=(TemporalScope{}){
		return errOperation
	}
	switch out.Status{
	case StatusNeedsClarification:
		if out.Intent!=IntentLegal || out.Clarification==nil{return errClarification}
	case StatusUnsupported:
		if out.Intent!=IntentUnsupported && out.Intent!=IntentLegal{return errOperation}
		if out.Clarification==nil{return nil}
	default:
		return errOperation
	}
	clarify:=out.Clarification
	if strings.TrimSpace(clarify.Message)=="" || !plainText(clarify.Message,360) || len(clarify.Options)>4{return errClarification}
	seen:=make(map[string]bool,len(clarify.Options))
	for _,option:=range clarify.Options{
		key:=fold(option)
		if key=="" || seen[key] || !plainText(option,160){return errClarification}
		seen[key]=true
	}
	return nil
}

func hasCurrentDocument(input Input)bool{
	return strings.TrimSpace(input.DocumentNumber)!="" || strings.TrimSpace(input.DocumentTitle)!=""
}

func validateEntities(out Output,input Input)error{
	e:=out.Entities
	if !plainText(e.DocumentNumber,64) || !plainText(e.DocumentTitle,220) || !plainText(e.LegalTopic,320) ||
		!plainText(e.ArticleNumber,8) || !plainText(e.ClauseNumber,8){
		return errEntity
	}
	useCurrent:=out.ContextRefs.Document==RefCurrentDocument
	if e.DocumentNumber!="" {
		number:=canonicalNumber(e.DocumentNumber)
		if number==""{return errEntity}
		if useCurrent {
			if number != canonicalNumber(input.DocumentNumber) &&
				!(out.Operation == OperationLegalComparison && mentionsNumber(input.Question, number)) {return errScope}
		}else if !mentionsNumber(input.Question,number){return errEntity}
	}
	question:=fold(input.Question)
	if e.DocumentTitle!=""{
		title:=fold(e.DocumentTitle)
		if title==""{return errEntity}
		if useCurrent {
			if title != fold(input.DocumentTitle) &&
				!(out.Operation == OperationLegalComparison && containsPhrase(question, title)) {return errScope}
		}else if !containsPhrase(question,title){return errEntity}
	}
	document:=useCurrent || input.NamedDocument || e.DocumentNumber!="" || e.DocumentTitle!=""
	articleMentioned:=mentionedArticle.MatchString(question)
	clauseMentioned:=mentionedClause.MatchString(question)
	if e.ArticleNumber!="" {
		if !provisionArticleShape.MatchString(e.ArticleNumber){return errEntity}
		actual:=strings.ToLower(e.ArticleNumber)
		if !mentionsProvision(mentionedArticle,question,actual) &&
			!(useCurrent && clauseMentioned && !articleMentioned && actual==strings.ToLower(input.ArticleNumber)){
			return errEntity
		}
	}
	if e.ClauseNumber!="" && (!provisionClauseShape.MatchString(e.ClauseNumber) ||
		!mentionsProvision(mentionedClause,question,e.ClauseNumber)){return errEntity}
	if e.ClauseNumber!="" && e.ArticleNumber=="" && !articleMentioned &&
		!(useCurrent && provisionArticleShape.MatchString(input.ArticleNumber)){return errEntity}
	switch out.Operation{
	case OperationDocumentOverview,OperationSearchWithinDocument:
		if !document || e.ArticleNumber!="" || e.ClauseNumber!="" {
			return errEntity
		}
	case OperationResolveDocument,OperationLegalMetadata:
		if !document{return errEntity}
	case OperationReadExactProvision:
		if !document || !articleMentioned && e.ArticleNumber=="" &&
			!(useCurrent && clauseMentioned && provisionArticleShape.MatchString(input.ArticleNumber)){
			return errEntity
		}
	}
	return nil
}

func canonicalNumber(text string)string{
	text=strings.TrimSpace(text)
	if text=="" || documentNumberShape.FindString(text)!=text{return ""}
	return strings.ToUpper(strings.Join(strings.Fields(text),""))
}

func mentionsNumber(question,number string)bool{
	for _,match:=range documentNumberShape.FindAllString(question,-1){
		if number==canonicalNumber(match){return true}
	}
	return false
}

func mentionsProvision(pattern *regexp.Regexp,question,want string)bool{
	for _,match:=range pattern.FindAllStringSubmatch(question,-1){if match[1]==want{return true}}
	return false
}

func validDate(value string)bool{
	day,err:=time.Parse(time.DateOnly,value)
	return err==nil && day.Year()>=1800 && day.Year()<=2200
}

func groundedDate(date string,input Input)bool{
	if !validDate(date){return false}
	if date==input.LegalAsOf{return true}
	for _,candidate:=range dateMention.FindAllString(input.Question,-1){
		parts:=strings.FieldsFunc(candidate,func(r rune)bool{return r=='-' || r=='/'})
		if len(parts)!=3{continue}
		if len(parts[0])!=4{parts[0],parts[2]=parts[2],parts[0]}
		y,e1:=strconv.Atoi(parts[0])
		m,e2:=strconv.Atoi(parts[1])
		d,e3:=strconv.Atoi(parts[2])
		if e1!=nil || e2!=nil || e3!=nil || m<1 || m>12 || d<1 || d>31{continue}
		t:=time.Date(y,time.Month(m),d,0,0,0,0,time.UTC)
		if t.Day()==d && t.Format(time.DateOnly)==date{return true}
	}
	return false
}

func containsPhrase(text,phrase string)bool{
	return strings.Contains(" "+text+" "," "+phrase+" ")
}

func fold(text string)string{
	var b strings.Builder
	for _,r:=range norm.NFD.String(strings.ToLower(text)){
		switch{
		case unicode.Is(unicode.Mn,r):
		case r=='đ':b.WriteByte('d')
		case unicode.IsLetter(r)||unicode.IsDigit(r):b.WriteRune(r)
		default:b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String())," ")
}
