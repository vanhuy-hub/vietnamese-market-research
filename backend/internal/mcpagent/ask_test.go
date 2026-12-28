package mcpagent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type fakeModel func(context.Context, generation) (candidate, error)

func (f fakeModel) generate(ctx context.Context, request generation) (candidate, error) {
	return f(ctx, request)
}

type fakeMCP func(context.Context, *mcp.CallToolParams) (*mcp.CallToolResult, error)

func (f fakeMCP) CallTool(ctx context.Context, p *mcp.CallToolParams) (*mcp.CallToolResult, error) {
	return f(ctx, p)
}

func TestSelectThenCompose(t *testing.T) {
	modelTurn := json.RawMessage(`{"role":"model","parts":[{"thoughtSignature":"opaque","functionCall":{"id":"call-1","name":"get_area_indicators","args":{}}}]}`)
	n := 0
	model := fakeModel(func(_ context.Context, req generation) (candidate, error) {
		n++
		switch n {
		case 1:
			if len(req.Tools) != 1 {
				t.Fatal("model did not see the tool catalog")
			}
			return candidate{Content: modelTurn}, nil
		case 2:
			if string(req.Contents[1]) != string(modelTurn) {
				t.Fatal("tool-selection turn not preserved verbatim")
			}
			if !strings.Contains(string(req.Contents[2]), "call-1") {
				t.Fatal("missing function call ID")
			}
			return candidate{Content: json.RawMessage(`{"role":"model","parts":[{"text":"ready"}]}`)}, nil
		default:
			if len(req.Tools) != 0 || !strings.Contains(string(req.Contents[0]), "E1") {
				t.Fatal("composer did not receive only question/evidence")
			}
			raw, err := marshalContent("model", part{Text: `{"claims":[{"text":"Giá trị là 42 người.","sources":["E1"]}],"missing":""}`})
			return candidate{Content: raw}, err
		}
	})
	session := fakeMCP(func(_ context.Context, p *mcp.CallToolParams) (*mcp.CallToolResult, error) {
		if p.Name != "get_area_indicators" {
			t.Fatal("wrong MCP tool selected")
		}
		return &mcp.CallToolResult{StructuredContent: map[string]any{"data": map[string]any{"value": 42, "unit": "người"}}}, nil
	})
	out, refs, err := ask(context.Background(), model, session, []declaration{{Name: "get_area_indicators"}}, "Dân số?", false)
	if err != nil || len(out.Claims) != 1 || len(refs) != 1 {
		t.Fatalf("out=%+v evidence=%+v err=%v", out, refs, err)
	}
}

func TestRejectInventedCitationAndLinks(t *testing.T) {
	for _, text := range []string{
		`{"claims":[{"text":"Một số liệu.","sources":["E999"]}],"missing":""}`,
		`{"claims":[{"text":"Xem https://example.invalid","sources":["E1"]}],"missing":""}`,
		`{"claims":[{"text":"Không có nguồn.","sources":[]}],"missing":""}`,
	} {
		raw, err := marshalContent("model", part{Text: text})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parseAnswer(raw, []Evidence{{ID: "E1"}}); err == nil {
			t.Fatalf("accepted unsafe citation: %s", text)
		}
	}
}


func TestAskWithContextAndProjectedSources(t *testing.T) {
	calls := 0
	model := fakeModel(func(_ context.Context, req generation) (candidate, error) {
		calls++
		switch calls {
		case 1:
			if !strings.Contains(string(req.Contents[0]),"Bắc Ninh") || !strings.Contains(string(req.Contents[0]),"2024") {
				t.Fatal("missing previous question or current turn")
			}
			return candidate{Content:json.RawMessage(`{"role":"model","parts":[{"functionCall":{"id":"call-1","name":"query_indicators","args":{}}}]}`)},nil
		case 2:
			return candidate{Content:json.RawMessage(`{"role":"model","parts":[{"text":"ready"}]}`)},nil
		default:
			if len(req.Tools)!=0 || !strings.Contains(string(req.Contents[0]),"projected") {
				t.Fatal("composer must be isolated and use projected sources")
			}
			data, err := marshalContent("model", part{Text:`{"claims":[{"text":"Có nguồn.","sources":["E2"]}]}`})
			return candidate{Content:data},err
		}
	})
	mcpConn := fakeMCP(func(context.Context,*mcp.CallToolParams)(*mcp.CallToolResult,error){
		return &mcp.CallToolResult{StructuredContent:map[string]any{"data":map[string]int{"value":42}}},nil
	})
	out, sources, err := askWithContext(context.Background(),model,mcpConn,[]declaration{{Name:"query_indicators"}},
		"Còn 2024?",TurnContext{PriorQuestions:[]string{"Dân số Bắc Ninh?"}},false,
		func(in []Evidence)([]Evidence,[]string){
			if len(in)!=1 { t.Fatal("expected one raw result") }
			return []Evidence{{ID:"E2",Tool:in[0].Tool,Data:json.RawMessage(`{"value":"projected"}`)}},nil
		})
	if err!=nil || len(out.Claims)!=1 || len(sources)!=1 || sources[0].ID!="E2" { t.Fatalf("out=%+v sources=%+v err=%v",out,sources,err) }
}

// Claim-level parser rejection must not discard the independently valid
// claims. Strict callers still see an error; the bridge validates survivors.
func TestParseAnswerPreservesValidClaimOnInvalidCitation(t *testing.T) {
	raw,err:=marshalContent("model",part{Text:`{"claims":[{"text":"Có nguồn.","sources":["E1"]},{"text":"Sai nguồn.","sources":["E999"]}],"missing":""}`})
	if err!=nil {t.Fatal(err)}
	out,err:=parseAnswer(raw,[]Evidence{{ID:"E1"}})
	if err==nil || len(out.Claims)!=1 || out.Claims[0].Sources[0]!="E1" {t.Fatalf("out=%+v err=%v",out,err)}
}

func TestComposerClaimKinds(t *testing.T) {
	raw,err:=marshalContent("model",part{Text:`{"claims":[{"kind":"fact","text":"Dân số có nguồn.","sources":["E1"]},{"kind":"recommendation","text":"Nếu ưu tiên khảo sát nhu cầu, có thể khảo sát địa bàn.","sources":["E1"]}],"missing":""}`})
	if err!=nil {t.Fatal(err)}
	out,err:=parseAnswer(raw,[]Evidence{{ID:"E1"}})
	if err!=nil || len(out.Claims)!=2 || out.Claims[1].Kind!="recommendation" {t.Fatalf("out=%+v err=%v",out,err)}
	raw,err=marshalContent("model",part{Text:`{"claims":[{"kind":"unknown","text":"Không phải loại được phép.","sources":["E1"]}],"missing":""}`})
	if err!=nil {t.Fatal(err)}
	out,err=parseAnswer(raw,[]Evidence{{ID:"E1"}})
	if err==nil || len(out.Claims)!=0 {t.Fatalf("accepted invalid claim kind: %+v %v",out,err)}
}
