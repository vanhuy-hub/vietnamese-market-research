package planner

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type plannerRoundTripFunc func(*http.Request)(*http.Response,error)

func (f plannerRoundTripFunc) RoundTrip(r *http.Request)(*http.Response,error){return f(r)}

func plannerTestResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode:status, Header:make(http.Header), Body:io.NopCloser(strings.NewReader(body))}
}

func plannerTestBody(reason string, value string) string {
	envelope:=map[string]any{"candidates":[]any{
		map[string]any{"finishReason":reason,"content":map[string]any{"parts":[]any{
			map[string]any{"text":value},
		}}},
	}}
	body,_:=json.Marshal(envelope)
	return string(body)
}

const plannerTestValidJSON = `{"schema_version":1,"status":"unsupported","intent":"unsupported","answer_policy":"none","tool_calls":[]}`

func TestGeminiPlannerRetriesWithNoHistory(t *testing.T) {
	for _,failure:=range []string{"truncated","invalid_json","timeout"}{
		t.Run(failure,func(t *testing.T){
			client:=NewGemini("test-value","models/gemini-3.5-flash")
			count:=0
			client.httpClient.Transport=plannerRoundTripFunc(func(r *http.Request)(*http.Response,error){
				count++
				if r.Method!="POST" || r.URL.String()!="https://generativelanguage.googleapis.com/v1beta/models/gemini-3.5-flash:generateContent" ||
					r.Header.Get("x-goog-api-key")!="test-value" {
					t.Fatal("Gemini request did not use the expected endpoint or API key header")
				}
				var request plannerGeminiRequest
				if err:=json.NewDecoder(r.Body).Decode(&request);err!=nil{t.Fatal(err)}
				if request.GenerationConfig.ResponseMIMEType!="application/json" || request.GenerationConfig.ResponseJSONSchema["type"]!="object" {
					t.Fatal("missing structured JSON generation schema")
				}
				contextJSON:=request.Contents[0].Parts[0].Text
				if strings.Contains(contextJSON,"private previous turn")!=(count==1) {
					t.Fatal("retry must not send previous-turn data")
				}
				if !strings.Contains(contextJSON,"Thời tiết ngày mai?"){t.Fatal("retry lost the new question")}
				if count==1 {
					switch failure{
					case "truncated":return plannerTestResponse(200,plannerTestBody("MAX_TOKENS","{")),nil
					case "invalid_json":return plannerTestResponse(200,plannerTestBody("STOP","{")),nil
					default:return nil,context.DeadlineExceeded
					}
				}
				return plannerTestResponse(200,plannerTestBody("STOP",plannerTestValidJSON)),nil
			})
			out,err:=client.Plan(t.Context(),Input{Question:"Thời tiết ngày mai?",RecentUserTurns:[]string{"private previous turn"}})
			if err!=nil || out.Status!=StatusUnsupported || count!=2 {t.Fatalf("status=%q count=%d err=%v",out.Status,count,err)}
		})
	}
}

func TestGeminiPlannerDoesNotRetryQuotaOrExposeRawBody(t *testing.T) {
	client:=NewGemini("test-value","gemini-3.5-flash")
	count:=0
	client.httpClient.Transport=plannerRoundTripFunc(func(*http.Request)(*http.Response,error){
		count++
		return plannerTestResponse(429,`{"error":"private previous turn test-value"}`),nil
	})
	_,err:=client.Plan(t.Context(),Input{Question:"Luật Đất đai"})
	if count!=1 || !errors.Is(err,ErrProviderRateLimited) || FailureCode(err)!="rate_limited" {
		t.Fatalf("expected one call and safe rate limit classification, count=%d code=%q",count,FailureCode(err))
	}
	if strings.Contains(err.Error(),"test-value") || strings.Contains(err.Error(),"private previous turn") {
		t.Fatal("provider data leaked")
	}
}

func TestGeminiPlannerStopsBeforeRequestOnCancelledContextOrInvalidModel(t *testing.T) {
	for _, model:=range []string{"gemini-3.5-flash","../unsafe","https://invalid.example", "models/models/gemini-3.5-flash"}{
		client:=NewGemini("test-value",model)
		client.httpClient.Transport=plannerRoundTripFunc(func(*http.Request)(*http.Response,error){
			t.Fatal("cancelled/unconfigured planner called provider")
			return nil,errors.New("unexpected call")
		})
		ctx,cancel:=context.WithCancel(t.Context())
		cancel()
		_,err:=client.Plan(ctx,Input{Question:"Luật Đất đai"})
		if model=="gemini-3.5-flash" && !errors.Is(err,context.Canceled) || model!="gemini-3.5-flash" && !errors.Is(err,ErrNotConfigured){
			t.Fatalf("unexpected code %s for model %q",FailureCode(err),model)
		}
	}
}

func TestReadGeminiPlanIgnoresThoughtText(t *testing.T) {
	const body=`{"candidates":[{"finishReason":"STOP","content":{"parts":[{"thought":true,"text":"not a plan"},{"text":"{\"schema_version\":1}"}]}}]}`
	out,err:=readGeminiPlan([]byte(body))
	if err!=nil || out!=`{"schema_version":1}` {t.Fatalf("unexpected candidate %q: %v",out,err)}
}
func TestGeminiPlannerRejectsOversizeInputBeforeContactingGemini(t *testing.T) {
	client:=NewGemini("test-value","gemini-3.5-flash")
	client.httpClient.Transport=plannerRoundTripFunc(func(*http.Request)(*http.Response,error){
		t.Fatal("oversized input reached provider")
		return nil,errors.New("unexpected call")
	})
	_,err:=client.Plan(t.Context(),Input{Question:strings.Repeat("đ",MaxInputQuestionRunes+1)})
	if !errors.Is(err,ErrProviderInvalidPlan){t.Fatalf("unexpected error: %v",err)}
}