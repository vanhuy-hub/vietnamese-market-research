package search

import "testing"

func TestPolicyDiscoveryPassageRelevance(t *testing.T) {
	subject := policySubjectTerms(discoveryTerms("chính sách hỗ trợ doanh nghiệp AI"))
	if len(subject)!=1 || subject[0]!="ai" {t.Fatalf("subject terms = %v",subject)}
	if !policyPassageStrong("Hỗ trợ doanh nghiệp AI","Mức hỗ trợ","Chi phí thuê mặt bằng được hỗ trợ 25%.",subject) {
		t.Fatal("concrete support passage with subject in verified document title should rank strongly")
	}
	if policyPassageStrong("Hỗ trợ doanh nghiệp AI","Điều khoản thi hành","Có hiệu lực kể từ ngày ký.",subject) {
		t.Fatal("document title alone is not substantive support evidence")
	}
	if policyPassageStrong("Luật Thuế","Ưu đãi","Mức ưu đãi dành cho ngành khác.",subject) {
		t.Fatal("generic incentive without requested subject should not rank strongly")
	}
	if !policyPassageStrong("Quy định hỗ trợ","Mức hỗ trợ","Hỗ trợ kinh phí không hoàn lại.",nil) {
		t.Fatal("broad policy search remains supported without a narrow subject")
	}
}
