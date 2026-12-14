package rag_embed

import (
	"slices"
	"strings"
	"testing"
)

func TestLegalDocumentAliasesKeepFullTitleAndPreciseReference(t *testing.T) {
	names:=legalDocumentAliasNames(" Luật   Đất đai ","31/2024/QH15","law")
	for _,title:=range []string{"Luật Đất đai","Luật Đất đai 2024","Luật Đất đai năm 2024","Luật Đất đai — 31/2024/QH15"} {
		if !slices.Contains(names,title){t.Errorf("missing alias %q: %v",title,names)}
	}
	for _,name:=range names {
		if name=="Đất đai" || name=="Luật" || name=="Luật 31" {t.Errorf("generic alias %q",name)}
	}
	amendment:=legalDocumentAliasNames("Luật sửa đổi, bổ sung một số điều của Luật Đất đai","43/2024/QH15","law")
	if slices.Contains(amendment,"Luật Đất đai") {
		t.Fatalf("amending law must not alias the underlying law: %v",amendment)
	}
}

func TestConsolidatedAndGenericNamesDoNotBecomeShortAliases(t *testing.T) {
	names:=legalDocumentAliasNames("Quy định chi tiết thi hành một số điều của Luật Đất đai","41/2026/VBHN-BNNMT","consolidated_text")
	for _,name:=range names{
		if !strings.HasPrefix(name,"Văn bản hợp nhất") || strings.Contains(name,"41/VBHN-BNNMT") {
			t.Errorf("alias stripped type or year %q",name)
		}
	}
	generic:=legalDocumentAliasNames("Quy định chi tiết","53/2024/NĐ-CP","decree")
	if slices.Contains(generic,"Quy định chi tiết") || slices.Contains(generic,"Nghị định Quy định chi tiết") || len(generic)==0 {
		t.Errorf("boilerplate should only appear with the reference: %v",generic)
	}
}

func TestAliasNormalizationAndUntrustedSuffix(t *testing.T) {
	if key:=legalAliasFold("  LuẬt Đất-đai (2024) ");key!="luat dat dai 2024" {t.Errorf("normalized %q",key)}
	ref,year:=legalAliasDocumentRef("112 / 2025 / QH15 TS")
	if ref!="112/2025/QH15" || year!="2025" {t.Errorf("reference %q, year %q",ref,year)}
	ref,year=legalAliasDocumentRef("18/VBHN-BXD")
	if ref!="18/VBHN-BXD" || year!="" {t.Errorf("invented year %q, %q",ref,year)}
}
