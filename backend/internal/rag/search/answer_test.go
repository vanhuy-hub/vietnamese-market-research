package search

import(
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)
type composerRT func(*http.Request)(*http.Response,error)
func(f composerRT)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func composerResponse(code int,text string)*http.Response{
	return &http.Response{StatusCode:code,Header:make(http.Header),Body:io.NopCloser(strings.NewReader(text))}
}
func composerEnvelope(reason,value string)string{
	raw,_:=json.Marshal(map[string]any{"candidates":[]any{
		map[string]any{"finishReason":reason,"content":map[string]any{"parts":[]any{
			map[string]any{"text":"noise","thought":true},map[string]any{"text":value},
		}}},
	}})
	return string(raw)
}
const composerGood=`{"status":"answered","claims":[{"text":"Một nội dung có nguồn.","citation_ids":["L1"]}]}`

func TestComposerRetriesMalformedOrTruncatedOnce(t *testing.T){
	cases:=[]struct{name,first string}{
		{"truncated",composerEnvelope("MAX_TOKENS",composerGood)},
		{"invalid",composerEnvelope("STOP","{")},
		{"oversized",strings.Repeat("x",composerResponseBytes+2)},
	}
	for _,tt:=range cases{t.Run(tt.name,func(t *testing.T){
		calls:=0
		var payload string
		client:=&http.Client{Transport:composerRT(func(req *http.Request)(*http.Response,error){
			calls++
			if req.URL.Host!="generativelanguage.googleapis.com"||req.URL.RawQuery!=""||req.Header.Get("x-goog-api-key")!="test-key"{t.Fatal("unexpected transport")}
			var body struct {
				Contents json.RawMessage
				GenerationConfig struct {MaxOutputTokens int `json:"maxOutputTokens"`}
			}
			if err:=json.NewDecoder(req.Body).Decode(&body);err!=nil{t.Fatal(err)}
			if body.GenerationConfig.MaxOutputTokens!=composerOutputTokens{t.Fatal("output cap missing")}
			if calls==1 {payload=string(body.Contents);return composerResponse(200,tt.first),nil}
			if string(body.Contents)!=payload{t.Fatal("retry changed the source evidence")}
			return composerResponse(200,composerEnvelope("STOP",composerGood)),nil
		})}
		out,err:=generateWithComposer(context.Background(),client,"q","2026-12-13","test-key","gemini-test",Result{Evidence:[]Evidence{{ID:"L1",Content:"evidence body"}}})
		if err!=nil||calls!=2||len(out.Claims)!=1{t.Fatalf("calls=%d claims=%d err=%v",calls,len(out.Claims),err)}
	})}
}

func TestComposerDoesNotRetryLimitSafetyTimeoutOrUnknownCitation(t *testing.T){
	cases:=[]struct{name string;code int;body,want string}{
		{"rate",429,"private-text and secret-key",string(ComposerRateLimited)},
		{"safety",200,composerEnvelope("SAFETY","private-text"),string(ComposerRejected)},
		{"timeout",504,"private-text",string(ComposerTimeout)},
		{"citation",200,composerEnvelope("STOP",strings.ReplaceAll(composerGood,"L1","private-text")),string(ComposerInvalidAnswer)},
	}
	for _,tt:=range cases{t.Run(tt.name,func(t *testing.T){
		calls:=0
		client:=&http.Client{Transport:composerRT(func(*http.Request)(*http.Response,error){
			calls++;return composerResponse(tt.code,tt.body),nil
		})}
		_,err:=generateWithComposer(context.Background(),client,"q","2026-12-13","secret-key","gemini-test",Result{Evidence:[]Evidence{{ID:"L1",Content:"evidence body"}}})
		var typed *ComposerError
		if calls!=1||!errors.As(err,&typed)||ComposerFailureCode(err)!=tt.want{t.Fatalf("calls=%d classification=%q",calls,ComposerFailureCode(err))}
		if strings.Contains(err.Error(),"private-text")||strings.Contains(err.Error(),"secret-key"){t.Fatal("provider content leaked")}
	})}
}

func TestComposerRejectsTrailingAndDuplicateJSON(t *testing.T){
	for _,raw:=range []string{composerGood+`{}`,`{"status":"answered","status":"insufficient_evidence","claims":[]}`,`{"status":"needs_clarification","claims":null}`}{
		if _,err:=validateComposerAnswer([]byte(raw),map[string]bool{"L1":true});ComposerFailureCode(err)!=string(ComposerInvalidJSON){t.Errorf("accepted malformed shape: %v",err)}
	}
}

func TestComposerStopsAfterTwoInvalidCandidates(t *testing.T){
	calls:=0
	client:=&http.Client{Transport:composerRT(func(*http.Request)(*http.Response,error){calls++;return composerResponse(200,composerEnvelope("STOP","{")),nil})}
	_,err:=generateWithComposer(context.Background(),client,"q","2026-12-13","test-key","gemini-test",Result{Evidence:[]Evidence{{ID:"L1",Content:"evidence body"}}})
	if calls!=2||ComposerFailureCode(err)!=string(ComposerInvalidJSON){t.Fatalf("calls=%d code=%s",calls,ComposerFailureCode(err))}
}

