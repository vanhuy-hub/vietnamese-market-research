package mcpbridge

import (
    "encoding/json"
    "testing"

    "app/internal/assistant"
    "app/internal/assistant/tools"
    "app/internal/mcpagent"
)

func TestDiscoveryProjectionPreservesReadOnlySources(t *testing.T) {
    payload:=struct{Status string;Message string;Evidence []tools.LegalEvidenceOutput}{
        Status:"ok", Message:"Chỉ đọc nguồn, không xác nhận áp dụng",
        Evidence:[]tools.LegalEvidenceOutput{
            {DocumentNumber:"19/2026/NQ-HĐND",DocumentTitle:"Hỗ trợ khởi nghiệp",Content:"Mức hỗ trợ 2 tỷ đồng",DateRank:-1,AreaRank:-1,EffectiveFrom:"2026-06-10",ValidityStatus:"unknown",PageFrom:5,PageTo:5},
            {DocumentNumber:"162/2026/VBHN-LQ-VPQH",Content:"Phiên bản tương lai",DateRank:-1,AreaRank:-1,EffectiveFrom:"2027-03-01",ValidityStatus:"unknown",PageFrom:1,PageTo:1},
            {DocumentNumber:"fake",Content:"Không phải bằng chứng đọc nguồn",DateRank:0,AreaRank:0},
        },
    }
    rows,notes:=projectSources([]mcpagent.Evidence{rawTool(t,"search_legal_documents_by_topic",payload)})
    if len(rows)!=2 || len(notes)==0 {t.Fatalf("rows=%d notes=%v",len(rows),notes)}
    var first,second assistant.Evidence
    if json.Unmarshal(rows[0].Data,&first)!=nil || json.Unmarshal(rows[1].Data,&second)!=nil {t.Fatal("decode source")}
    if first.Legal==nil || second.Legal==nil || first.Legal.DateRank!=-1 || second.Legal.DateRank!=-1 || first.Legal.EffectiveFrom!="2026-06-10" || second.Legal.EffectiveFrom!="2027-03-01" || first.Legal.ValidityStatus!="unknown" {t.Fatalf("metadata lost: %+v %+v",first,second)}
    if validateClaim("Dự án đủ điều kiện",[]string{first.ID},map[string]assistant.Evidence{first.ID:first}) {t.Fatal("source discovery must not answer eligibility")}
}
