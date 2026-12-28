package mcpserver

import (
    "context"
    "encoding/json"

    "app/internal/assistant/tools"
    ragsearch "app/internal/rag/search"

    "github.com/jackc/pgx/v5/pgxpool"
    "github.com/modelcontextprotocol/go-sdk/mcp"
)

type legalDiscoveryInput struct {
    Topic string `json:"topic" jsonschema:"Chủ đề pháp lý cần tìm, cụm từ chuẩn hóa; không gộp tên địa bàn hoặc cả câu hỏi dài"`
    ProvinceCode string `json:"province_code,omitempty" jsonschema:"Mã tỉnh hai chữ số từ resolve_admin_area; bỏ trống nếu chỉ tra văn bản toàn quốc"`
    BoundaryCode string `json:"boundary_code,omitempty" jsonschema:"Bộ địa giới đã xác minh, mặc định vn_admin_2025_34"`
    Scope string `json:"scope,omitempty" jsonschema:"local là văn bản địa phương, national là toàn quốc, both là cả hai; mặc định local khi có province_code"`
    KeywordOnly bool `json:"keyword_only,omitempty" jsonschema:"Chỉ dùng tìm kiếm văn bản local, không tạo query embedding"`
    Limit int `json:"limit,omitempty" jsonschema:"Số văn bản tối đa 1–8, mặc định 6; tối đa 2 đoạn mỗi văn bản"`
}

type legalDiscoveryOutput struct {
    Status string `json:"status"`
    Scope string `json:"scope"`
    Message string `json:"message"`
    RetrievalMode string `json:"retrieval_mode"`
    CatalogCount int `json:"catalog_count"`
    ScannedCount int `json:"scanned_count"`
    MatchedCount int `json:"matched_document_count"`
    ReturnedCount int `json:"returned_document_count"`
    Evidence []tools.LegalEvidenceOutput `json:"evidence"`
}

func registerLegalDiscovery(server *mcp.Server,pool *pgxpool.Pool,googleKey string) {
    execute := func(policyFocus bool) func(context.Context,legalDiscoveryInput)(legalDiscoveryOutput,error) {
        return func(ctx context.Context,in legalDiscoveryInput)(legalDiscoveryOutput,error){
            result,err:=ragsearch.DiscoverDocuments(ctx,pool,ragsearch.DiscoveryOptions{Topic:in.Topic,ProvinceCode:in.ProvinceCode,BoundaryCode:in.BoundaryCode,Scope:in.Scope,GoogleAPIKey:googleKey,KeywordOnly:in.KeywordOnly,Limit:in.Limit,PolicyFocus:policyFocus})
            if err!=nil{return legalDiscoveryOutput{},err}
            out:=legalDiscoveryOutput{Status:result.Status,Scope:result.Scope,Message:result.Message,RetrievalMode:result.RetrievalMode,CatalogCount:result.CatalogCount,ScannedCount:result.ScannedCount,MatchedCount:result.MatchedCount,ReturnedCount:result.ReturnedCount,Evidence:[]tools.LegalEvidenceOutput{}}
            seen:=map[string]bool{}
            for _, item:=range result.Evidence {
                out.Evidence=append(out.Evidence,tools.LegalEvidenceOutput{CitationID:item.ID,ChunkID:item.ChunkID,DocumentID:item.DocumentID,DocumentNumber:item.Number,DocumentTitle:item.Title,DocumentType:item.Kind,IssuerName:item.IssuerName,Article:item.Article,Clause:item.Clause,Content:item.Content,ValidityStatus:item.Status,IssuedAt:item.IssuedAt,EffectiveFrom:item.EffectiveFrom,SourceURL:item.SourceURL,PDFURL:item.PDFURL,PageFrom:item.PageFrom,PageTo:item.PageTo,DateRank:-1,AreaRank:-1})
                encoded,marshalErr:=json.Marshal(out)
                if marshalErr!=nil{return legalDiscoveryOutput{},marshalErr}
                if len(encoded)>44*1024 { out.Evidence=out.Evidence[:len(out.Evidence)-1];out.Status="partial";out.Message+=" Giới hạn dung lượng đoạn trích; có thể đọc thêm từng văn bản.";break }
                seen[item.DocumentID]=true
            }
            out.ReturnedCount=len(seen)
            return out,nil
        }
    }
    addRead(server,"search_legal_documents_by_topic", "Khám phá nhiều văn bản về một chủ đề (chính sách hỗ trợ doanh nghiệp, thuế, khởi nghiệp, ưu đãi, thủ tục, trách nhiệm…). Với địa phương, resolve tỉnh/thành trước rồi dùng province_code và boundary_code thực tế; scope=local nếu hỏi chính sách địa phương, national nếu hỏi cả nước, both nếu yêu cầu cả hai. Topic là cụm từ trọng tâm đã chuẩn hóa. Trả đoạn trích đa văn bản, Điều/Khoản/trang, số hiệu, ngày và nguồn. Bao gồm tài liệu chưa xác minh hiệu lực hoặc có sửa đổi tương lai, chỉ đọc nguồn, không kết luận đang áp dụng hoặc đủ điều kiện; muốn kiểm tra áp dụng phải gọi search_legal_evidence riêng. no_match chỉ là không khớp trong kho; partial là chưa tra hết, tool lỗi không phải không có chính sách.",execute(false))
    addRead(server,"search_investment_policies","Tìm chính sách ưu đãi, hỗ trợ nhà đầu tư và doanh nghiệp (thuế, mặt bằng, kinh phí, khởi nghiệp, đổi mới sáng tạo, khoa học công nghệ). Topic nêu đối tượng/ngành hoặc hình thức hỗ trợ cần tìm; resolve tỉnh trước nếu hỏi địa phương, dùng scope=local; dùng both khi yêu cầu cả luật quốc gia và chính sách địa phương. Ưu tiên đoạn quy định nội dung, mức hỗ trợ, đối tượng và điều kiện. Chỉ đọc nguồn đã nhập, không xác nhận doanh nghiệp đủ điều kiện, quyền lợi đang áp dụng hay mọi chính sách hiện hành. Chính sách cụ thể thuộc một văn bản đã biết thì đọc văn bản đó bằng search_legal_evidence. no_match không đồng nghĩa không có chính sách.",execute(true))
}
