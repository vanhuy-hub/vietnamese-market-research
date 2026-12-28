package search

import (
    "context"
    "errors"
    "fmt"
    "sort"
    "strings"
    "time"
    "unicode"
    "unicode/utf8"

    dbgen "app/internal/platform/database/sqlc"
    "github.com/jackc/pgx/v5/pgxpool"
    "golang.org/x/text/unicode/norm"
)

// DiscoveryOptions is source navigation only. It never determines whether a
// provision is in force or applies to a project. The province code is obtained
// from the geography resolver; an empty code selects nationwide sources only.
type DiscoveryOptions struct {
    Topic, ProvinceCode, BoundaryCode, Scope, GoogleAPIKey string
    KeywordOnly bool
    PolicyFocus bool // Source discovery for support and incentives, not eligibility.
    Limit int
}

type DiscoveryResult struct {
    Status, Scope, Message, RetrievalMode string
    CatalogCount, ScannedCount, MatchedCount, ReturnedCount int
    Evidence []Evidence
}

func discoveryFold(value string) string {
    var b strings.Builder
    for _, r := range norm.NFD.String(strings.ReplaceAll(strings.ToLower(value), "đ", "d")) {
        if unicode.Is(unicode.Mn,r) { continue }
        if unicode.IsLetter(r) || unicode.IsDigit(r) { b.WriteRune(r) } else { b.WriteByte(' ') }
    }
    return strings.Join(strings.Fields(b.String())," ")
}

func discoveryTerms(topic string) []string {
    stop:=map[string]bool{"cac":true,"nhung":true,"nao":true,"gi":true,"cua":true,"tai":true,"tren":true,"dia":true,"ban":true,"cho":true,"voi":true,"ve":true,"trong":true,"theo":true,"thanh":true,"pho":true,"tinh":true,"da":true,"nang":true,"luat":true,"van":true,"dieu":true,"khoan":true}
    seen:=map[string]bool{}
    var out []string
    for _, term:=range strings.Fields(discoveryFold(topic)) {
        if len(term)<2 || stop[term] || seen[term] {continue}
        seen[term]=true;out=append(out,term)
    }
    return out
}

func discoveryMatch(value string, terms []string) int {
    words:=" "+discoveryFold(value)+" "
    score:=0
    for _, term:=range terms {if strings.Contains(words," "+term+" "){score++}}
    return score
}

// Policy terms boost concrete passages, rather than merely matching a
// document title containing the words "enterprise" or "investment".
var discoveryPolicyPhrases = []string{
    "ưu đãi", "hỗ trợ", "mức hỗ trợ", "đối tượng hỗ trợ", "điều kiện hỗ trợ",
    "miễn thuế", "giảm thuế", "miễn tiền thuê", "giảm tiền thuê",
    "kinh phí", "không hoàn lại", "chi phí thuê mặt bằng",
}

func discoveryPhraseScore(value string, phrases []string) int {
    text := " " + discoveryFold(value) + " "
    score := 0
    for _, phrase := range phrases {
        folded := discoveryFold(phrase)
        if folded != "" && strings.Contains(text, " "+folded+" ") { score++ }
    }
    return score
}

func policyPassageStrong(title, heading, content string, subjectTerms []string) bool {
    policyHit := discoveryPhraseScore(heading+" "+content,discoveryPolicyPhrases)>0
    subjectHit := len(subjectTerms)==0 || discoveryMatch(title+" "+heading+" "+content,subjectTerms)>0
    return policyHit && subjectHit
}

func policySubjectTerms(terms []string) []string {
    generic := map[string]bool{"chinh":true,"sach":true,"uu":true,"dai":true,"ho":true,"tro":true,"doanh":true,"nghiep":true,"dau":true,"tu":true,"doi":true,"tuong":true,"muc":true,"dieu":true,"kien":true}
    var out []string
    for _, term := range terms { if !generic[term] {out=append(out,term)} }
    return out
}

// DiscoverDocuments uses existing parameterized sqlc read queries.
// Catalogue membership supplies the verified document IDs and geographic scope;
// the topic query cannot widen scope or let the model select arbitrary SQL.
// Reuse a single vector for all candidate sources; keyword retrieval survives a
// provider error. Results are diversified before the final evidence limit.
func DiscoverDocuments(ctx context.Context, db *pgxpool.Pool, options DiscoveryOptions) (DiscoveryResult,error) {
    out:=DiscoveryResult{Status:"no_match",Evidence:[]Evidence{},RetrievalMode:"keyword"}
    topic:=strings.TrimSpace(options.Topic)
    if db==nil || topic=="" || utf8.RuneCountInString(topic)>500 || strings.ContainsRune(topic,0) {return out,errors.New("topic must contain 1–500 characters")}
    province:=strings.TrimSpace(options.ProvinceCode)
    boundary:=strings.TrimSpace(options.BoundaryCode)
    if boundary=="" {boundary="vn_admin_2025_34"}
    if boundary!="vn_admin_2025_34" && boundary!="vn_admin_pre_2025_63" {return out,errors.New("invalid boundary_code")}
    if province!="" && (len(province)!=2 || province[0]<'0' || province[0]>'9' || province[1]<'0' || province[1]>'9') {return out,errors.New("province_code must be a resolved two-digit code")}
    scope:=strings.ToLower(strings.TrimSpace(options.Scope))
    if scope=="" {scope="national";if province!="" {scope="local"}}
    if scope!="local" && scope!="national" && scope!="both" {return out,errors.New("scope must be local, national or both")}
    if scope!="national" && province=="" {return out,errors.New("resolve province_code before local discovery")}
    out.Scope=scope
    limit:=options.Limit
    if limit==0 {limit=6}
    if limit<1 || limit>8 {return out,errors.New("limit must be between 1 and 8 documents")}
    terms:=discoveryTerms(topic)
    if len(terms)==0 {return out,errors.New("topic must contain meaningful subject terms")}
    searchTopic:=topic
    priorityPhrases:=[]string{}
    subjectTerms:=terms
    if options.PolicyFocus {
        searchTopic+=" ưu đãi hỗ trợ doanh nghiệp đầu tư"
        priorityPhrases=append(priorityPhrases,discoveryPolicyPhrases...)
        subjectTerms=policySubjectTerms(terms)
    } else if len(strings.Fields(topic))<=8 {
        // Existing SQL uses these as heading ranking hints, not hard filters.
        priorityPhrases=append(priorityPhrases,topic)
    }
    queries:=dbgen.New(db)
    readCtx,cancel:=context.WithTimeout(ctx,3*time.Second)
    if scope!="national" {
        selected,lookupErr:=queries.ResolveBoundarySet(readCtx,boundary)
        if lookupErr!=nil {cancel();return out,fmt.Errorf("resolve boundary: %w",lookupErr)}
        exists,lookupErr:=queries.ProvinceExistsInBoundarySet(readCtx,dbgen.ProvinceExistsInBoundarySetParams{BoundarySetID:selected.ID,ProvinceCode:province})
        if lookupErr!=nil {cancel();return out,fmt.Errorf("verify province: %w",lookupErr)}
        if !exists {cancel();return out,errors.New("province_code not found in requested boundary")}
    }
    rows,err:=queries.ListProvinceReaderDocuments(readCtx,dbgen.ListProvinceReaderDocumentsParams{ProvinceCode:province,BoundaryCode:boundary})
    cancel()
    if err!=nil {return out,fmt.Errorf("list legal source catalog: %w",err)}
    // Prefer local membership if a document appears in both buckets.
    byID:=map[string]dbgen.ListProvinceReaderDocumentsRow{}
    for _, row:=range rows {
        if scope!="both" && row.Bucket!=scope {continue}
        if old,found:=byID[row.ID];!found || (scope!="national" && old.Bucket!="local" && row.Bucket=="local") {byID[row.ID]=row}
    }
    docs:=make([]dbgen.ListProvinceReaderDocumentsRow,0,len(byID))
    for _, row:=range byID {docs=append(docs,row)}
    sort.Slice(docs,func(i,j int)bool{
        a,b:=docs[i],docs[j]
        sa,sb:=discoveryMatch(a.Title,terms),discoveryMatch(b.Title,terms)
        if options.PolicyFocus {
            sa+=2*discoveryPhraseScore(a.Title,discoveryPolicyPhrases)
            sb+=2*discoveryPhraseScore(b.Title,discoveryPolicyPhrases)
        }
        if sa!=sb {return sa>sb};if a.Bucket!=b.Bucket {return a.Bucket=="local"};if a.IssuedAt!=b.IssuedAt{return a.IssuedAt>b.IssuedAt};return a.ID<b.ID
    })
    out.CatalogCount=len(docs)
    localCount:=0
    for _, doc:=range docs {if doc.Bucket=="local" {localCount++}}
    if len(docs)==0 {out.Message="Danh mục văn bản đã nhập không có nguồn trong phạm vi đã chọn; không có nghĩa địa phương không có quy định.";return out,nil}
    vector:=""
    if !options.KeywordOnly && strings.TrimSpace(options.GoogleAPIKey)!="" {
        embedCtx,stop:=context.WithTimeout(ctx,4*time.Second)
        vector,err=embedQuery(embedCtx,searchTopic,options.GoogleAPIKey)
        stop()
        if ctx.Err()!=nil {return out,ctx.Err()}
        if err==nil {out.RetrievalMode="hybrid"} else {vector="";out.RetrievalMode="keyword_fallback"}
    }
    const maxSources=48
    scanLimit:=min(maxSources,len(docs))
    queryCtx,stop:=context.WithTimeout(ctx,10*time.Second)
    defer stop()
    type match struct {doc dbgen.ListProvinceReaderDocumentsRow; rows []dbgen.SearchLegalDocumentSourceTopicRow; score int; weak bool}
    matches:=[]match{}
    for _, doc:=range docs[:scanLimit] {
        if queryCtx.Err()!=nil {break}
        hits,lookupErr:=queries.SearchLegalDocumentSourceTopic(queryCtx,dbgen.SearchLegalDocumentSourceTopicParams{
            DocumentID:doc.ID,Question:searchTopic,PriorityPhrases:priorityPhrases,QueryVector:vector,EmbeddingModel:embeddingModel,
        })
        if lookupErr!=nil {
            if queryCtx.Err()!=nil {break}
            return out,fmt.Errorf("search legal source topic: %w",lookupErr)
        }
        out.ScannedCount++
        if len(hits)==0 {continue}
        titleScore:=discoveryMatch(doc.Title,terms)
        passageScore:=func(hit dbgen.SearchLegalDocumentSourceTopicRow) int {
            score:=2*discoveryMatch(hit.ArticleTitle,terms)+discoveryMatch(hit.Content,terms)
            if options.PolicyFocus {
                score+=4*discoveryPhraseScore(hit.ArticleTitle,discoveryPolicyPhrases)+2*discoveryPhraseScore(hit.Content,discoveryPolicyPhrases)
                score+=3*discoveryMatch(hit.ArticleTitle+" "+hit.Content,subjectTerms)
            }
            return score
        }
        // Reorder only for the dedicated policy tool; retain existing generic
        // hybrid ranking, with its original lexical/semantic retrieval.
        if options.PolicyFocus {
            sort.SliceStable(hits,func(i,j int)bool{
                a,b:=hits[i],hits[j]
                sa:=policyPassageStrong(doc.Title,a.ArticleTitle,a.Content,subjectTerms)
                sb:=policyPassageStrong(doc.Title,b.ArticleTitle,b.Content,subjectTerms)
                if sa!=sb {return sa}
                return passageScore(a)>passageScore(b)
            })
            titleScore+=2*discoveryPhraseScore(doc.Title,discoveryPolicyPhrases)
        }
        best:=0
        for _, hit:=range hits {if s:=passageScore(hit);s>best {best=s}}
        // Existing SQLc returns keyword matches or vector matches within its
        // similarity threshold; do not require exact surface spelling.
        // Avoid one-word OR matches dominating keyword-only discovery. Retain
        // semantic candidates when a vector was available, but rank them below
        // sources with several topic words and require the composer to use
        // only what the actual excerpt supports.
        strong:=false
        for _, hit:=range hits {
            if options.PolicyFocus {
                if policyPassageStrong(doc.Title,hit.ArticleTitle,hit.Content,subjectTerms) {strong=true;break}
            } else if discoveryMatch(doc.Title+" "+hit.ArticleTitle+" "+hit.Content,terms)>=min(2,len(terms)) {strong=true;break}
        }
        if !strong && vector=="" {continue}
        matches=append(matches,match{doc:doc,rows:hits,score:4*titleScore+best,weak:!strong})
    }
    if ctx.Err()!=nil {return out,ctx.Err()}
    out.MatchedCount=len(matches)
    sort.SliceStable(matches,func(i,j int)bool{
        if matches[i].weak!=matches[j].weak {return !matches[i].weak}
        if matches[i].score!=matches[j].score {return matches[i].score>matches[j].score}
        a,b:=matches[i].doc,matches[j].doc
        if a.Bucket!=b.Bucket {return a.Bucket=="local"};if a.IssuedAt!=b.IssuedAt {return a.IssuedAt>b.IssuedAt};return a.ID<b.ID
    })
    selected:=matches[:min(len(matches),limit)]
    out.ReturnedCount=len(selected)
    warning:="Chỉ đọc nội dung các nguồn trong kho, không xác nhận còn hiệu lực hoặc áp dụng; kiểm tra ngày và điều kiện riêng trước khi kết luận."
    // One excerpt per document first; a second pass can add additional context.
    for pass:=0;pass<2;pass++ {
        for _, m:=range selected {
            if pass>=len(m.rows) {continue};h:=m.rows[pass]
            heading:="";if h.ArticleNumber!="" {heading="Điều "+h.ArticleNumber;if h.ClauseNumber!="" {heading+=", khoản "+h.ClauseNumber};if h.ArticleTitle!="" {heading+=" · "+h.ArticleTitle}}
            if heading=="" {heading=fmt.Sprintf("Trang PDF %d",h.PageFrom)}
            kind:="Nguồn địa phương (mã tỉnh "+province+", bộ địa giới "+boundary+")";if m.doc.Bucket=="national" {kind="Nguồn toàn quốc"}
            source,pdf:=webURL(h.SourceUrl),webURL(h.SourceFile)
            if source=="" {source=webURL(m.doc.SourceUrl)}
            if pdf=="" {pdf=webURL(m.doc.PdfUrl)}
            if pdf=="" && strings.HasSuffix(strings.ToLower(strings.Split(source,"?")[0]),".pdf") {pdf=source}
            statusNote:="Trạng thái metadata: "+h.ValidityStatus+"; không xác nhận đang áp dụng."
            if h.EffectiveFrom!="" {statusNote+=" Ngày hiệu lực theo nguồn: "+h.EffectiveFrom+"."}
            if h.ValidityStatus=="unknown" {statusNote+=" Chưa xác minh hiện còn hiệu lực."}
            if h.ValidityStatus!="effective" && h.ValidityStatus!="unknown" {
                statusNote+=" Có thể đã hết hiệu lực, còn hiệu lực một phần hoặc chưa đến ngày áp dụng; chỉ đọc nội dung nguồn, đối chiếu từng quy định."
            }
            if h.EffectiveFrom!="" && h.EffectiveFrom>time.Now().In(time.FixedZone("ICT",7*3600)).Format(time.DateOnly) {statusNote+=" Mốc hiệu lực của phiên bản này ở tương lai; không sử dụng làm quy định đang áp dụng."}
            content:=kind+" · "+heading+"\n"+h.Content+"\n"+statusNote+" "+warning
            if m.weak || (options.PolicyFocus && !policyPassageStrong(m.doc.Title,h.ArticleTitle,h.Content,subjectTerms)) {content+=" Đây là ứng viên ngữ nghĩa/khớp từ yếu; chỉ sử dụng nếu đoạn trích trực tiếp trả lời chủ đề."}
            out.Evidence=append(out.Evidence,Evidence{ChunkID:h.ChunkID,DocumentID:h.DocumentID,Number:h.DocumentNumber,Title:h.DocumentTitle,Kind:h.DocumentType,IssuerName:h.IssuerName,Article:h.ArticleNumber,Clause:h.ClauseNumber,Content:content,PageFrom:int(h.PageFrom),PageTo:int(h.PageTo),Status:h.ValidityStatus,IssuedAt:m.doc.IssuedAt,EffectiveFrom:h.EffectiveFrom,SourceURL:source,PDFURL:pdf,DateRank:-1,AreaRank:-1})
        }
    }
    assignCitationIDs(out.Evidence)
    out.Message=warning
    switch {
    case out.ScannedCount<out.CatalogCount:
        out.Status="partial";out.Message+=" Chưa tra hết danh mục do giới hạn thời gian/số nguồn; không coi phần chưa tra là không khớp."
    case len(out.Evidence)>0:
        out.Status="ok"
    default:
        out.Message="Không tìm được đoạn khớp chủ đề trong những nguồn đã tra. Không suy ra không có chính sách."
    }
    if scope=="both" && localCount==0 {out.Message+=" Không có văn bản địa phương đã nhập cho tỉnh được chọn; kết quả chỉ từ nguồn toàn quốc.";if len(out.Evidence)>0 {out.Status="partial"}}
    return out,nil
}
