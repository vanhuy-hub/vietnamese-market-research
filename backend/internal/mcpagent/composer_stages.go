
package mcpagent

import (
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "log/slog"
    "os"
    "strings"
    "time"
    "unicode"

    "github.com/google/uuid"
    "golang.org/x/text/unicode/norm"
)

const factsStage = "facts"
const analysisStage = "analysis"
const singleStage = "single"

type compositionKey struct{}

// WithCompositionID accepts only a server-created UUID, never a question,
// provider response, or other untrusted log payload.
func WithCompositionID(ctx context.Context, id string) context.Context {
    parsed,err:=uuid.Parse(id)
    if err!=nil {return ctx}
    return context.WithValue(ctx,compositionKey{},parsed.String())
}

func CompositionID(ctx context.Context) string {
    id,_:=ctx.Value(compositionKey{}).(string)
    return id
}

const factStagePrompt = AnswerPrompt + `

CHỈ DẪN RIÊNG CHO GIAI ĐOẠN 1 (ưu tiên hơn yêu cầu phân tích ở trên):
- Chỉ tạo kind=fact: dữ kiện trực tiếp kiểm chứng được từ nguồn. Tối đa 16 nhận định, ưu tiên tiêu chí người dùng yêu cầu và cả hai vế của so sánh; không dồn toàn bộ vào một loại số liệu.
- Không đưa nhận định, khuyến nghị, dự báo hay kết luận lựa chọn địa điểm trong giai đoạn này. Chúng sẽ được tổng hợp ở giai đoạn độc lập tiếp theo.
- Nếu chưa đủ dữ liệu cạnh tranh trực tiếp hoặc quy hoạch đúng loại đất, ghi chính xác dữ liệu thiếu, không đánh đồng hồ sơ doanh nghiệp chung với đối thủ, không đánh đồng vùng phủ quy hoạch chung với đất thương mại.
- Với dân số, mật độ và diện tích địa giới từ các nguồn khác nhau, giữ nguyên căn cứ và kỳ riêng; diện tích dùng để tính tỷ lệ phủ GIS không phải diện tích hành chính dùng tính mật độ dân số.
`

const analysisStagePrompt = AnswerPrompt + `

CHỈ DẪN RIÊNG CHO GIAI ĐOẠN 2 (ưu tiên hơn yêu cầu liệt kê dữ kiện ở trên):
- Chỉ trả kind=interpretation hoặc kind=recommendation, tối đa 4 nhận định ngắn, không lặp danh sách số liệu. Chỉ so sánh định tính các dữ kiện thực sự có trong Evidence; không tự tính số mới.
- Tách một nhận định có căn cứ về ý nghĩa/chênh lệch, rồi một khuyến nghị có điều kiện nếu người dùng hỏi lựa chọn, ưu tiên hoặc ra quyết định. Nêu rõ điều kiện ưu tiên, đối tượng được đề xuất khảo sát trước, vì sao và giới hạn kết luận. Không cần đợi đủ tất cả tiêu chí mới nêu ưu tiên khảo sát trên một tiêu chí có dữ liệu; tiêu chí thiếu phải ghi riêng trong missing.
- Nếu so sánh hai địa bàn, phải dẫn nguồn thực tế của CẢ HAI địa bàn cho từng nhận định so sánh và khuyến nghị, đúng chỉ tiêu, đơn vị, kỳ và bộ địa giới. Chỉ diễn giải ưu/nhược điểm định tính; các số liệu cụ thể thuộc giai đoạn 1. Không lấy tổng hợp dữ liệu chưa kiểm chứng, lời giải thích trong lookup_notes hay metadata làm bằng chứng.
- Ví dụ trả lời câu hỏi lựa chọn nơi mở siêu thị: nếu dân số và mật độ của một địa bàn cùng nguồn/bản chụp cao hơn địa bàn kia, có thể nhận định nơi đó có dấu hiệu tập trung nhu cầu dân cư hơn rồi khuyến nghị có điều kiện: "Nếu ưu tiên nhu cầu dân cư, có thể khảo sát địa bàn này trước; chưa đủ căn cứ chốt địa điểm." Dẫn đúng cặp nguồn. Không suy ra cạnh tranh siêu thị từ tổng doanh nghiệp dịch vụ/thương mại; không suy ra đất thương mại từ tổng diện tích phủ của lớp quy hoạch; không suy ra thu nhập thành doanh thu/sức mua thực tế.
- Nếu không có dữ kiện phù hợp hoặc địa bàn còn mơ hồ, không tạo khuyến nghị; giải thích phần thiếu hoặc hỏi làm rõ nếu thật sự cần. Nếu chỉ hỏi so sánh số liệu chứ không hỏi quyết định, chỉ đưa diễn giải, không tự tư vấn.
`

// This gate affects synthesis only, never tool routing or data retrieval.
// Comparison/analysis gets a separate inference pass; ordinary direct
// lookups keep the existing single-call path.
type analysisIntent struct {
    enabled bool
    decision bool
}

func composerAnalysisIntent(question string) analysisIntent {
    q := strings.ReplaceAll(strings.ToLower(question), "đ", "d")
    var b strings.Builder
    for _, r := range norm.NFD.String(q) {
        if unicode.Is(unicode.Mn, r) { continue }
        if unicode.IsLetter(r) || unicode.IsDigit(r) { b.WriteRune(r) } else { b.WriteByte(' ') }
    }
    folded := " " + strings.Join(strings.Fields(b.String()), " ") + " "
    has := func(terms ...string) bool {
        for _, term := range terms {
            if strings.Contains(folded, " "+term+" ") { return true }
        }
        return false
    }
    decision := has(
        "nen chon","nen mo","nen dau tu","de mo","lua chon dia diem",
        "uu tien dia ban","uu tien khao sat","danh gia phu hop","de xuat dia diem",
        "goi y dia diem","ra quyet dinh","co nen","dau tu o dau",
        "phu hop hon","tot hon","kha thi hon","loi the dau tu",
        "chon noi","chon dia diem","nen dat","dau tu vao","de mo","de dau tu","de xay","danh gia dau tu",
    )
    if has("muon dau tu","muon mo","du dinh dau tu","du dinh mo") || (has("dau tu") && has("co on","co tot","co duoc khong","co phu hop","duoc khong")) { decision = true }
    return analysisIntent{enabled: decision || has(
        "so sanh","phan tich","danh gia","nhan dinh","uu nhuoc diem",
        "loi the","bat loi","danh doi","nhan xet","giai thich y nghia",
    ), decision: decision}
}

func safeClaimKind(kind string) string {
    switch kind {
    case "", "fact", "interpretation", "recommendation":
        if kind == "" { return "unspecified" }
        return kind
    default:
        return "invalid"
    }
}

// Only fixed error categories are logged. Never log question, model content,
// raw claim text, model credentials or provider response bodies.
func composerFailureReason(err error) string {
    if err == nil { return "ok" }
    if errors.Is(err,context.Canceled) { return "cancelled" }
    if errors.Is(err,context.DeadlineExceeded) { return "deadline" }
    var status providerHTTPError
    if errors.As(err,&status) { return fmt.Sprintf("http_%d",int(status)) }
    if composerJSONError(err) { return "invalid_json" }
    if transient(err) { return "timeout" }
    return "invalid_or_unavailable"
}

func composeAnswers(ctx context.Context, model modelClient, question string, turn TurnContext, selected []Evidence, notes []string, trace bool) (Answer,error) {
    payload,err:=json.Marshal(struct {
        Question string `json:"question"`
        Context TurnContext `json:"context"`
        Evidence []Evidence `json:"evidence"`
        Notes []string `json:"lookup_notes,omitempty"`
    }{question,turn,selected,notes})
    if err!=nil {return Answer{},err}
    input,err:=marshalContent("user",part{Text:string(payload)})
    if err!=nil {return Answer{},err}

    intent:=composerAnalysisIntent(question)
    if !intent.enabled || len(selected)==0 {
        if trace {fmt.Fprintln(os.Stderr,"[Gemini] Đang tổng hợp câu trả lời...")}
        return generateComposerStage(ctx,model,input,selected,singleStage,AnswerPrompt,8192,20)
    }

    // Reserve part of the existing request deadline for inference. A failed
    // factual stage never prevents inference over this independently trusted
    // evidence; a failed inference stage never discards valid factual claims.
    factBudget:=18*time.Second
    if deadline,ok:=ctx.Deadline();ok {
        remaining:=time.Until(deadline)
        if remaining<=0 {return Answer{},context.DeadlineExceeded}
        if reserved:=remaining*2/3;reserved<factBudget {factBudget=reserved}
    }
    factCtx,cancelFact:=context.WithTimeout(ctx,factBudget)
    if trace {fmt.Fprintln(os.Stderr,"[Gemini] Đang tổng hợp dữ kiện...")}
    facts,factErr:=generateComposerStage(factCtx,model,input,selected,factsStage,factStagePrompt,6000,16)
    cancelFact()
    if ctx.Err()!=nil {return facts,errors.Join(factErr,ctx.Err())}
    var providerStatus providerHTTPError
    if errors.As(factErr,&providerStatus) && providerStatus==429 {
        // A quota response is not a signal to call the same provider again.
        slog.InfoContext(ctx,"mcp_composer_pipeline","composition_id",CompositionID(ctx),"facts",len(facts.Claims),"analysis",0,
            "recommendation_outcome","skipped_quota","recommendations",0,"fact_reason","http_429","analysis_reason","skipped_quota","evidence_count",len(selected))
        return facts,factErr
    }

    analysisCtx,cancelAnalysis:=context.WithTimeout(ctx,18*time.Second)
    defer cancelAnalysis()
    if trace {fmt.Fprintln(os.Stderr,"[Gemini] Đang tổng hợp nhận định và khuyến nghị...")}
    prompt:=analysisStagePrompt
    if intent.decision {
        prompt+="\nNgười dùng hỏi hỗ trợ ra quyết định: nếu có căn cứ so sánh phù hợp, bắt buộc trả ít nhất một kind=recommendation có điều kiện. Nếu chưa thể khuyến nghị, ghi rõ tại sao."
    } else {
        prompt+="\nNgười dùng chỉ hỏi phân tích/so sánh: không tự thêm khuyến nghị đầu tư hoặc lựa chọn ngoài mục tiêu câu hỏi."
    }
    analysis,analysisErr:=generateComposerStage(analysisCtx,model,input,selected,analysisStage,prompt,3000,4)
    out:=mergeComposerStages(facts,analysis)
    // A stage that merely lists facts or returns no opinion must not be
    // reported as a successful conditional recommendation.
    recCount:=0
    for _, c:=range analysis.Claims {if c.Kind=="recommendation" {recCount++}}
    outcome:="not_requested"
    if intent.decision {
        if recCount>0 {outcome="generated"} else {outcome="missing"}
    }
    if ctx.Err()!=nil {analysisErr=errors.Join(analysisErr,ctx.Err())}
    if len(analysis.Claims)==0 && analysisErr==nil {
        analysisErr=errors.New("composer chưa tạo nhận định")
    }
    if intent.decision && recCount==0 && analysisErr==nil {
        analysisErr=errors.New("composer chưa tạo khuyến nghị có điều kiện")
    }
    slog.InfoContext(ctx,"mcp_composer_pipeline","composition_id",CompositionID(ctx),"facts",len(facts.Claims),"analysis",len(analysis.Claims),
        "recommendation_outcome",outcome,"recommendations",recCount,"fact_reason",composerFailureReason(factErr),
        "analysis_reason",composerFailureReason(analysisErr),"evidence_count",len(selected))
    return out,errors.Join(factErr,analysisErr)
}

func generateComposerStage(ctx context.Context,model modelClient,input json.RawMessage,sources []Evidence,stage,prompt string,maxOutput,maxClaims int)(Answer,error){
    gen:=generation{
        System:content{Parts:[]part{{Text:prompt}}},
        Contents:[]json.RawMessage{input},
        Config:generationConfig{MIME:"application/json",MaxOutput:maxOutput},
    }
    started:=time.Now()
    run:=func()(Answer,error){
        result,err:=model.generate(ctx,gen)
        if err!=nil {return Answer{},err}
        out,parseErr:=parseAnswerForStage(ctx,result.Content,sources,stage)
        return filterStageClaims(ctx,stage,maxClaims,out,parseErr)
    }
    out,err:=run()
    // Preserve the prior strict CLI behavior and bounded retry policy: retry
    // one transient/JSON error only; never retry 429 or exhausted context.
    if (transient(err)||composerJSONError(err)) && ctx.Err()==nil {
        if waitErr:=retryDelay(ctx);waitErr==nil {
            retryOut,retryErr:=run()
            if retryErr==nil || len(retryOut.Claims)>len(out.Claims) {
                out=retryOut
            }
            err=retryErr
        } else {err=errors.Join(err,waitErr)}
    }
    slog.InfoContext(ctx,"mcp_composer_stage","composition_id",CompositionID(ctx),"stage",stage,"accepted_claims",len(out.Claims),"reason",composerFailureReason(err),
        "elapsed_ms",time.Since(started).Milliseconds(),"evidence_count",len(sources))
    return out,err
}

func filterStageClaims(ctx context.Context,stage string,maxClaims int,out Answer,priorErr error)(Answer,error){
    if stage==singleStage {return out,priorErr}
    valid:=make([]claim,0,len(out.Claims))
    var err error
    for i,c:=range out.Claims {
        reason:=""
        switch {
        case stage==factsStage && c.Kind!="" && c.Kind!="fact":
            reason="wrong_stage_kind"
        case stage==analysisStage && c.Kind!="interpretation" && c.Kind!="recommendation":
            reason="wrong_stage_kind"
        case len(valid)>=maxClaims:
            reason="stage_claim_limit"
        }
        if reason!="" {
            slog.WarnContext(ctx,"mcp_composer_claim_rejected","composition_id",CompositionID(ctx),"stage",stage,"claim_index",i+1,"kind",safeClaimKind(c.Kind),"reason",reason,"source_count",len(c.Sources))
            err=errors.New("composer loại nhận định ngoài giai đoạn")
            continue
        }
        if stage==factsStage && c.Kind=="" {c.Kind="fact"}
        valid=append(valid,c)
    }
    out.Claims=valid
    return out,errors.Join(priorErr,err)
}

func mergeComposerStages(facts,analysis Answer) Answer {
    out:=facts
    out.Claims=append(append([]claim(nil),facts.Claims...),analysis.Claims...)
    // Preserve both independently produced missing-data notices, but bound
    // the published field to the existing composer contract.
    pieces:=[]string{}
    for _, text:=range []string{facts.Missing,analysis.Missing} {
        text=strings.TrimSpace(text)
        if text=="" {continue}
        found:=false
        for _, old:=range pieces {if old==text {found=true}}
        if !found {pieces=append(pieces,text)}
    }
    missing:=strings.Join(pieces,"\n")
    if r:=[]rune(missing);len(r)>900 {missing=string(r[:899])+"…"}
    out.Missing=missing
    if strings.TrimSpace(out.Clarification)=="" {out.Clarification=analysis.Clarification}
    return out
}
