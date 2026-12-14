package planner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var (
	ErrNotConfigured       = errors.New("legal planner not configured")
	ErrProviderTimeout     = errors.New("legal planner provider timed out")
	ErrProviderRateLimited = errors.New("legal planner provider rate limited")
	ErrProviderTruncated   = errors.New("legal planner provider truncated output")
	ErrProviderInvalidJSON = errors.New("legal planner provider returned invalid JSON")
	ErrProviderInvalidPlan = errors.New("legal planner provider returned an invalid plan")
	ErrProviderRejected    = errors.New("legal planner provider rejected request or blocked output")
	ErrProviderUnavailable = errors.New("legal planner provider unavailable")
)

const (
	geminiPlannerBaseURL = "https://generativelanguage.googleapis.com/v1beta/models/"
	plannerAttemptLimit = 5 * time.Second
	plannerResponseLimit = 64 << 10
	plannerOutputLimit = 2048
)

// A configured ID is a name, never a caller-provided URL or path segment.
var plannerGeminiModelPattern = regexp.MustCompile(`^gemini-[a-z0-9][a-z0-9.-]{0,94}$`)

var _ Client = (*Gemini)(nil)

type Gemini struct {
	key            string
	model          string
	httpClient     *http.Client
	attemptTimeout time.Duration
}

func NewGemini(key, model string) *Gemini {
	model = strings.TrimPrefix(strings.TrimSpace(model), "models/")
	if !plannerGeminiModelPattern.MatchString(model) || strings.Contains(model, "..") {
		model = ""
	}
	return &Gemini{
		key:strings.TrimSpace(key),
		model:model,
		httpClient:&http.Client{
			CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse},
		},
		attemptTimeout:plannerAttemptLimit,
	}
}

type plannerGeminiPart struct {
	Text string `json:"text"`
	Thought bool `json:"thought,omitempty"`
}

type plannerGeminiContent struct {
	Role string `json:"role,omitempty"`
	Parts []plannerGeminiPart `json:"parts"`
}

type plannerGeminiRequest struct {
	SystemInstruction plannerGeminiContent `json:"systemInstruction"`
	Contents []plannerGeminiContent `json:"contents"`
	GenerationConfig struct {
		ResponseMIMEType string `json:"responseMimeType"`
		ResponseJSONSchema map[string]any `json:"responseJsonSchema"`
		CandidateCount int `json:"candidateCount"`
		MaxOutputTokens int `json:"maxOutputTokens"`
	} `json:"generationConfig"`
}

type plannerGeminiResponse struct {
	PromptFeedback struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	Candidates []struct {
		FinishReason string `json:"finishReason"`
		Content      plannerGeminiContent `json:"content"`
	} `json:"candidates"`
}

func (g *Gemini) Plan(ctx context.Context, input Input) (Output,error) {
	if g==nil || g.key=="" || g.model=="" || g.httpClient==nil {
		return Output{},ErrNotConfigured
	}
	if err:=ctx.Err();err!=nil {return Output{},err}
	if err:=ValidateInput(input);err!=nil {return Output{},ErrProviderInvalidPlan}
	for attempt:=0;attempt<2;attempt++ {
		out,err:=g.call(ctx,input,attempt>0)
		if err==nil {return out,nil}
		if ctx.Err()!=nil {return Output{},ctx.Err()}
		if attempt==1 || !plannerRetryable(err) {
			return Output{},err
		}
	}
	return Output{},ErrProviderUnavailable
}

func plannerRetryable(err error) bool {
	return errors.Is(err,ErrProviderTimeout) || errors.Is(err,ErrProviderTruncated) || errors.Is(err,ErrProviderInvalidJSON)
}

func (g *Gemini) call(parent context.Context, input Input, reduced bool) (Output,error) {
	ctx,cancel:=context.WithTimeout(parent,g.attemptTimeout)
	defer cancel()
	payload,err:=json.Marshal(plannerPromptInput(input,reduced))
	if err!=nil {return Output{},ErrProviderInvalidPlan}
	reqBody:=plannerGeminiRequest{
		SystemInstruction:plannerGeminiContent{Parts:[]plannerGeminiPart{{Text:plannerSystemPrompt}}},
		Contents:[]plannerGeminiContent{{Role:"user",Parts:[]plannerGeminiPart{{Text:string(payload)}}}},
	}
	reqBody.GenerationConfig.ResponseMIMEType="application/json"
	reqBody.GenerationConfig.ResponseJSONSchema=JSONSchema()
	reqBody.GenerationConfig.CandidateCount=1
	reqBody.GenerationConfig.MaxOutputTokens=plannerOutputLimit
	body,err:=json.Marshal(reqBody)
	if err!=nil{return Output{},ErrProviderInvalidPlan}
	req,err:=http.NewRequestWithContext(ctx,http.MethodPost,geminiPlannerBaseURL+g.model+":generateContent",bytes.NewReader(body))
	if err!=nil{return Output{},ErrNotConfigured}
	req.Header.Set("Content-Type","application/json")
	req.Header.Set("x-goog-api-key",g.key)
	resp,err:=g.httpClient.Do(req)
	if err!=nil {return Output{},plannerTransportError(ctx,err)}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode==http.StatusTooManyRequests:
		return Output{},ErrProviderRateLimited
	case resp.StatusCode==http.StatusRequestTimeout || resp.StatusCode==http.StatusGatewayTimeout:
		return Output{},ErrProviderTimeout
	case resp.StatusCode>=500:
		return Output{},ErrProviderUnavailable
	case resp.StatusCode!=http.StatusOK:
		return Output{},ErrProviderRejected
	}
	data,err:=io.ReadAll(io.LimitReader(resp.Body,plannerResponseLimit+1))
	if err!=nil{return Output{},plannerTransportError(ctx,err)}
	if len(data)>plannerResponseLimit{return Output{},ErrProviderTruncated}
	text,err:=readGeminiPlan(data)
	if err!=nil{return Output{},err}
	out,err:=Decode([]byte(text))
	if err!=nil{return Output{},ErrProviderInvalidJSON}
	if err:=Validate(out,input);err!=nil{return Output{},ErrProviderInvalidPlan}
	return out,nil
}

func plannerTransportError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(),context.DeadlineExceeded) || errors.Is(err,context.DeadlineExceeded) {
		return ErrProviderTimeout
	}
	var ne net.Error
	if errors.As(err,&ne) && ne.Timeout(){return ErrProviderTimeout}
	return ErrProviderUnavailable
}

func readGeminiPlan(body []byte)(string,error){
	var decoded plannerGeminiResponse
	if err:=json.Unmarshal(body,&decoded);err!=nil{return "",ErrProviderInvalidJSON}
	if blocked:=decoded.PromptFeedback.BlockReason;blocked!="" && blocked!="BLOCK_REASON_UNSPECIFIED"{
		return "",ErrProviderRejected
	}
	if len(decoded.Candidates)!=1{return "",ErrProviderInvalidJSON}
	candidate:=decoded.Candidates[0]
	switch candidate.FinishReason{
	case "STOP":
	case "MAX_TOKENS":return "",ErrProviderTruncated
	case "","FINISH_REASON_UNSPECIFIED":return "",ErrProviderInvalidJSON
	default:return "",ErrProviderRejected
	}
	var text strings.Builder
	for _,part:=range candidate.Content.Parts{
		if !part.Thought{text.WriteString(part.Text)}
	}
	if strings.TrimSpace(text.String())=="" {return "",ErrProviderInvalidJSON}
	return text.String(),nil
}
// FailureCode is intentionally independent from raw provider messages, URLs,
// responses or prompts; use it for fallback metrics and logs only.
func FailureCode(err error) string {
	switch {
	case err==nil: return ""
	case errors.Is(err,ErrNotConfigured):return "not_configured"
	case errors.Is(err,context.Canceled):return "cancelled"
	case errors.Is(err,context.DeadlineExceeded),errors.Is(err,ErrProviderTimeout):return "timeout"
	case errors.Is(err,ErrProviderRateLimited):return "rate_limited"
	case errors.Is(err,ErrProviderTruncated):return "truncated"
	case errors.Is(err,ErrProviderInvalidJSON):return "invalid_json"
	case errors.Is(err,ErrProviderInvalidPlan):return "schema_invalid"
	case errors.Is(err,ErrProviderRejected):return "rejected"
	default:return "unavailable"
	}
}