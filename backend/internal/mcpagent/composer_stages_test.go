
package mcpagent

import (
    "context"
    "encoding/json"
    "errors"
    "strings"
    "testing"
)

const supermarketQuestion = "Tôi muốn mở siêu thị ở Đà Nẵng, nên chọn Hải Châu hay Cẩm Lệ? Xét dân số, thu nhập, cạnh tranh và quy hoạch thương mại."

// Frozen evidence fixture: these are the prior QA observations, not another
// live provider request. Coverage area denominators are intentionally different
// from the underlying administrative population-density areas.
func supermarketComposerFixture() []Evidence {
    return []Evidence{
        {ID:"E17",Tool:"query_indicators",Data:json.RawMessage(`{"kind":"catalog","catalog_text":"Phường Hải Châu: Dân số: 131.427 người (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng)","area":{"id":2575,"name":"Hải Châu","admin_level":3,"boundary_code":"vn_admin_2025_34"}}`)},
        {ID:"E18",Tool:"query_indicators",Data:json.RawMessage(`{"kind":"catalog","catalog_text":"Phường Cẩm Lệ: Dân số: 78.837 người (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng)","area":{"id":2577,"name":"Cẩm Lệ","admin_level":3,"boundary_code":"vn_admin_2025_34"}}`)},
        {ID:"E19",Tool:"query_indicators",Data:json.RawMessage(`{"kind":"catalog","catalog_text":"Phường Hải Châu: Mật độ dân số: 17.338,65 người/km² (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng)","area":{"id":2575,"name":"Hải Châu","admin_level":3,"boundary_code":"vn_admin_2025_34"}}`)},
        {ID:"E20",Tool:"query_indicators",Data:json.RawMessage(`{"kind":"catalog","catalog_text":"Phường Cẩm Lệ: Mật độ dân số: 5.611,17 người/km² (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng)","area":{"id":2577,"name":"Cẩm Lệ","admin_level":3,"boundary_code":"vn_admin_2025_34"}}`)},
        {ID:"E21",Tool:"query_indicators",Data:json.RawMessage(`{"kind":"indicator","metric":"Thu nhập bình quân đầu người","year":2026,"value":94.407,"unit":"triệu đồng/người/năm","area":{"id":2575,"name":"Hải Châu"}}`)},
        {ID:"E22",Tool:"query_indicators",Data:json.RawMessage(`{"kind":"indicator","metric":"Thu nhập bình quân đầu người","year":2026,"value":80.677,"unit":"triệu đồng/người/năm","area":{"id":2577,"name":"Cẩm Lệ"}}`)},
        {ID:"E23",Tool:"get_planning_coverage",Data:json.RawMessage(`{"kind":"planning","area_km2":6.73,"coverage_km2":3.18,"layer_id":4,"area":{"id":2575,"name":"Hải Châu"}}`)},
        {ID:"E39",Tool:"get_planning_coverage",Data:json.RawMessage(`{"kind":"planning","area_km2":13.83,"coverage_km2":7.57,"layer_id":4,"area":{"id":2577,"name":"Cẩm Lệ"}}`)},
        {ID:"E45",Tool:"compare_enterprise_areas",Data:json.RawMessage(`{"kind":"catalog","catalog_text":"Hải Châu: 72 hồ sơ dịch vụ và thương mại, điểm tham khảo chưa xác minh."}`)},
        {ID:"E46",Tool:"compare_enterprise_areas",Data:json.RawMessage(`{"kind":"catalog","catalog_text":"Cẩm Lệ: 42 hồ sơ dịch vụ và thương mại, điểm tham khảo chưa xác minh."}`)},
    }
}
func composeFixtureResponse(t *testing.T, answer string)(candidate,error) {
    t.Helper()
    raw,err:=marshalContent("model",part{Text:answer})
    if err!=nil {t.Fatal(err)}
    return candidate{Content:raw},nil
}

func TestSupermarketComposerTwoIndependentStages(t *testing.T) {
    fixture:=supermarketComposerFixture()
    calls:=0
    var initial string
    model:=fakeModel(func(_ context.Context,req generation)(candidate,error){
        calls++
        if len(req.Tools)!=0 || len(req.Contents)!=1 {
            t.Fatal("synthesis stages must not receive tools or planner history")
        }
        sys:=req.System.Parts[0].Text
        if calls==1 {
            if !strings.Contains(sys,"GIAI ĐOẠN 1") {t.Fatal("fact prompt missing")}
            initial=string(req.Contents[0])
            return composeFixtureResponse(t,`{"claims":[{"kind":"fact","text":"Hải Châu: dân số 131.427 người; bản chụp 2026, chưa rõ kỳ thống kê.","sources":["E17"]},{"kind":"fact","text":"Cẩm Lệ: dân số 78.837 người; bản chụp 2026, chưa rõ kỳ thống kê.","sources":["E18"]}],"missing":"Chưa có danh mục đối thủ siêu thị."}`)
        }
        if calls==2 {
            if !strings.Contains(sys,"GIAI ĐOẠN 2") || !strings.Contains(sys,"bắt buộc trả ít nhất một kind=recommendation") {t.Fatal("recommendation stage missing")}
            if initial!=string(req.Contents[0]) || !strings.Contains(initial,"E20") {t.Fatal("second stage must use same evidence, not first-stage prose")}
            return composeFixtureResponse(t,`{"claims":[{"kind":"interpretation","text":"Xét riêng dân số và mật độ, Hải Châu có dấu hiệu nhu cầu dân cư tập trung hơn Cẩm Lệ.","sources":["E17","E18","E19","E20"]},{"kind":"recommendation","text":"Nếu ưu tiên nhu cầu dân cư, khảo sát Hải Châu trước; chưa đủ căn cứ chốt mặt bằng.","sources":["E17","E18","E19","E20"]}],"missing":"Chưa có diện tích quy hoạch thương mại được xác minh."}`)
        }
        t.Fatalf("unexpected stage %d",calls)
        return candidate{},nil
    })
    out,err:=composeAnswers(context.Background(),model,supermarketQuestion,TurnContext{},fixture,nil,false)
    if err!=nil || calls!=2 || len(out.Claims)!=4 || out.Claims[0].Kind!="fact" || out.Claims[2].Kind!="interpretation" || out.Claims[3].Kind!="recommendation" {
        t.Fatalf("answer=%+v calls=%d err=%v",out,calls,err)
    }
    if !strings.Contains(out.Missing,"đối thủ") || !strings.Contains(out.Missing,"thương mại") {
        t.Fatalf("lost stage missing criteria: %q",out.Missing)
    }
}

func TestComposerAnalysisFailurePreservesFacts(t *testing.T) {
    calls:=0
    model:=fakeModel(func(_ context.Context,req generation)(candidate,error){
        calls++
        if calls==1 {
            return composeFixtureResponse(t,`{"claims":[{"kind":"fact","text":"Hải Châu: dân số 131.427 người.","sources":["E17"]}]}`)
        }
        return candidate{},providerHTTPError(429)
    })
    out,err:=composeAnswers(context.Background(),model,supermarketQuestion,TurnContext{},supermarketComposerFixture(),nil,false)
    var code providerHTTPError
    if !errors.As(err,&code) || code!=429 || calls!=2 || len(out.Claims)!=1 || out.Claims[0].Sources[0]!="E17"{
        t.Fatalf("lost facts or retried quota: %+v calls=%d err=%v",out,calls,err)
    }
}

func TestComposerStagesRejectWrongStageAndInventedCitationIndependently(t *testing.T) {
    calls:=0
    model:=fakeModel(func(_ context.Context,req generation)(candidate,error){
        calls++
        if calls==1 {
            return composeFixtureResponse(t,`{"claims":[{"kind":"fact","text":"Hải Châu: dân số 131.427 người.","sources":["E17"]},{"kind":"recommendation","text":"Không thuộc giai đoạn dữ kiện.","sources":["E17"]}]}`)
        }
        return composeFixtureResponse(t,`{"claims":[{"kind":"fact","text":"Không thuộc giai đoạn nhận định.","sources":["E18"]},{"kind":"recommendation","text":"Sai nguồn.","sources":["E999"]},{"kind":"recommendation","text":"Nếu ưu tiên dân cư, khảo sát Hải Châu trước.","sources":["E17","E18"]}]}`)
    })
    out,err:=composeAnswers(context.Background(),model,supermarketQuestion,TurnContext{},supermarketComposerFixture(),nil,false)
    if err==nil || len(out.Claims)!=2 || out.Claims[0].Kind!="fact" || out.Claims[1].Kind!="recommendation" {
        t.Fatalf("wrong stage or citation survived, or valid claims lost: %+v %v",out,err)
    }
}

func TestComposerMissingRecommendationIsPartial(t *testing.T) {
    calls:=0
    model:=fakeModel(func(_ context.Context,req generation)(candidate,error){
        calls++
        if calls==1 {return composeFixtureResponse(t,`{"claims":[{"kind":"fact","text":"Có số liệu dân số.","sources":["E17"]}]}`)}
        return composeFixtureResponse(t,`{"claims":[{"kind":"interpretation","text":"Có khác biệt về dân số.","sources":["E17","E18"]}],"missing":"Chưa thể đề xuất."}`)
    })
    out,err:=composeAnswers(context.Background(),model,supermarketQuestion,TurnContext{},supermarketComposerFixture(),nil,false)
    if err==nil || calls!=2 || len(out.Claims)!=2 {t.Fatalf("decision without recommendation not partial: %+v %v",out,err)}
}

func TestComposerDirectLookupKeepsSingleStage(t *testing.T) {
    calls:=0
    model:=fakeModel(func(_ context.Context,req generation)(candidate,error){
        calls++
        if strings.Contains(req.System.Parts[0].Text,"CHỈ DẪN RIÊNG CHO GIAI ĐOẠN") {
            t.Fatal("direct lookup must not add an analytical stage")
        }
        return composeFixtureResponse(t,`{"claims":[{"kind":"fact","text":"Hải Châu: dân số 131.427 người.","sources":["E17"]}]}`)
    })
    out,err:=composeAnswers(context.Background(),model,"Dân số Hải Châu là bao nhiêu?",TurnContext{},supermarketComposerFixture(),nil,false)
    if err!=nil || calls!=1 || len(out.Claims)!=1 {t.Fatalf("%+v calls=%d err=%v",out,calls,err)}
}
