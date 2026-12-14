package search

import (
 "strings"
 "testing"
)

func TestPlannerReviewSeparatesRetrievalQueryFromOriginalQuestion(t *testing.T) {
 original:="Điều nào quy định trắc nghiệm của doanh nghiệp?"
 query:="trách nhiệm của doanh nghiệp"
 p:=RouteQuestion(Options{Question:original,SearchQuery:query,Operation:"legal_topic_search"})
 if p.Question!=original || p.SearchQuery!=query || !strings.Contains(p.Keywords,"trách nhiệm") || strings.Contains(p.Keywords,"trắc nghiệm"){
  t.Fatalf("original and retrieval query not separated: %+v",p)
 }
}


func TestSourceTopicEnvironmentHeadingPriority(t *testing.T) {
 original := "Điều nào quy định trắc nghiệm của doanh nghiệp trong Luật Môi trường?"
 params := Options{Question:original, DocumentID:"verified", DocumentNumber:"72/2020/QH14"}
 query, phrases := sourceTopicQuery(params)
 if !strings.Contains(query,"trách nhiệm của doanh nghiệp") || len(phrases)!=3 || params.Question!=original {
  t.Fatalf("bad source topic rewrite: %q, %+v", query, phrases)
 }
 params.Question = "Trách nhiệm của doanh nghiệp về giấy phép môi trường?"
 if _, phrases := sourceTopicQuery(params); len(phrases)!=0 {
  t.Fatalf("specific question incorrectly took broad expansion: %+v",phrases)
 }
 params.Question, params.DocumentID = original,""
 if _, phrases := sourceTopicQuery(params); len(phrases)!=0 {
  t.Fatalf("unresolved source received a document-specific expansion: %+v",phrases)
 }
}

func TestOriginalQueryFusionDedupesAndKeepsEligibilityOrder(t *testing.T) {
 normal := []Evidence{
  {ChunkID:"in-scope", DateRank:0, AreaRank:2, Score:1.0/61},
  {ChunkID:"unverified", DateRank:1, AreaRank:2, Score:1.0/61},
 }
 raw := []Evidence{
  {ChunkID:"unverified", DateRank:1, AreaRank:2},
  {ChunkID:"in-scope", DateRank:0, AreaRank:2},
  {ChunkID:"raw-only", DateRank:0, AreaRank:2},
  {ChunkID:"raw-only", DateRank:0, AreaRank:2},
 }
 hits := addOriginalKeywordRanks(normal,raw)
 sortEvidence(hits)
 if len(hits)!=3 || hits[0].ChunkID!="in-scope" || hits[1].ChunkID!="raw-only" || hits[2].ChunkID!="unverified" {
  t.Fatalf("query fusion lost evidence or changed eligibility order: %+v",hits)
 }
}
