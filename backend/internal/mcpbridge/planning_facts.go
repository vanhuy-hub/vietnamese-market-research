// Planning evidence is a projection of imported polygon snapshots, never
// a determination of actual land use or whether a project is permitted.
package mcpbridge

import (
    "encoding/json"
    "fmt"
    "net/url"
    "strings"

    "app/internal/assistant"
    "app/internal/domains"
    "app/internal/mcpagent"
)

func projectPlanning(item mcpagent.Evidence, add func(string, assistant.Evidence), note func(string)) {
    if item.Tool != "get_planning_at_point" {
        // Search candidates and signed tokens are planner metadata, not land
        // classification evidence. Never copy reference tokens into citations.
        var result struct { Status string; Message string }
        if json.Unmarshal(item.Data, &result) == nil {
            note(result.Message)
        }
        return
    }

    var result struct {
        domains.PlanningLookupResult
        Origin string `json:"origin"`
        Status string `json:"status"`
        Message string `json:"message"`
    }
    if json.Unmarshal(item.Data, &result) != nil {
        note("Không đọc được kết quả tra cứu quy hoạch theo điểm.")
        return
    }
    if result.Status!="" && result.Status!="ok" {
        note(result.Message)
        return
    }
    if result.BoundaryCode != "vn_admin_2025_34" {
        note("Không đọc được kết quả tra cứu quy hoạch theo điểm.")
        return
    }
    location := "Điểm đã giải quyết địa chỉ qua VIETMAP (ứng viên địa chỉ, không phải tọa độ thửa đất đã xác minh)"
    if result.Origin == "user_coordinates" {
        location = fmt.Sprintf("Điểm WGS84 do người dùng cung cấp (%g, %g)",result.Longitude,result.Latitude)
    } else if result.Origin == "vietmap_poi" {
        location = "Điểm đại diện POI do VIETMAP cung cấp (chỉ tra cứu tại điểm, không phải toàn bộ khuôn viên hoặc thửa đất)"
    } else if result.Origin != "vietmap_address" {
        note("Chưa xác minh nguồn tọa độ, không dùng kết quả quy hoạch.")
        return
    }
    note("Kết quả tra cứu bản chụp polygon, không phải xác nhận hiện trạng sử dụng đất, hiệu lực pháp lý hoặc khả năng cấp phép.")
    for _, caveat := range result.Caveats { note(caveat) }

    for _, layer := range result.Layers {
        if layer.LayerID < 3 || layer.LayerID > 8 { continue }
        name := strings.TrimSpace(layer.Name)
        if name == "" { name = layer.Kind }
        if name == "" { name = fmt.Sprintf("Lớp %d", layer.LayerID) }
        if layer.Status == "not_imported" || layer.RunID == nil {
            note(fmt.Sprintf("Lớp %d · %s: chưa nhập dữ liệu, không thể xác định quy hoạch tại điểm.", layer.LayerID, name))
            continue
        }
        source := ""
        if layer.SourceURL != nil {
            raw := strings.TrimSpace(*layer.SourceURL)
            if parsed, err := url.Parse(raw); err == nil && strings.EqualFold(parsed.Hostname(), "thongtinquyhoachxaydung.danang.gov.vn") && parsed.User == nil &&
                parsed.Scheme == "https" && (parsed.Port() == "" || parsed.Port() == "443") {
                source = parsed.String()
            }
        }
        date := ""
        if layer.CapturedAt != nil { date = strings.TrimSpace(*layer.CapturedAt) }
        if source == "" || date == "" || *layer.RunID <= 0 {
            note(fmt.Sprintf("Lớp %d thiếu nguồn hoặc ngày thu thập, không dùng để khẳng định quy hoạch.", layer.LayerID))
            continue
        }
        context := fmt.Sprintf("%s; bộ địa giới %s. Lớp %d · %s, run_id=%d; ngày thu thập %s (không phải ngày hiệu lực). Nguồn: %s.",
            location, result.BoundaryCode, layer.LayerID, name, *layer.RunID, date, source)
        if layer.Status == "no_match" {
            // Distinguish absent imported polygon from missing layers or an
            // affirmative finding about planning outside the dataset.
            add(item.Tool, assistant.Evidence{Kind:"planning", SourceURL:source, DisplayValue:name+" · không khớp polygon trong bản chụp",
                CatalogText:context+" Không có polygon hợp lệ khớp điểm trong bản chụp này; không chứng minh khu đất không có quy hoạch."})
            continue
        }
        if layer.Status == "query_error" {
            note(fmt.Sprintf("Lớp %d · %s: truy vấn thất bại, không thể kết luận có hay không có polygon khớp.", layer.LayerID, name))
            continue
        }
        if layer.Status != "matched" {
            note(fmt.Sprintf("Lớp %d trả trạng thái chưa hỗ trợ.", layer.LayerID))
            continue
        }
        if layer.Truncated {
            note(fmt.Sprintf("Lớp %d có nhiều hơn số kết quả trả về; không coi danh sách đầy đủ.", layer.LayerID))
        }
        if len(layer.Features)>1 {
            note(fmt.Sprintf("Lớp %d có nhiều polygon khớp; cần giữ riêng từng đối tượng, không tự suy ra loại đất duy nhất.", layer.LayerID))
        }
        for _, feature := range layer.Features {
            if feature.LayerID != layer.LayerID || feature.RunID != *layer.RunID || feature.FeatureID <= 0 || feature.ObjectID < 0 {
                note("Có polygon không khớp định danh lớp/bản nhập; bỏ qua.")
                continue
            }
            extra := fmt.Sprintf(" feature_id=%d; OBJECTID=%d.", feature.FeatureID, feature.ObjectID)
            if feature.CategoryCode != "" { extra += " Mã renderer gốc: " + boundText(feature.CategoryCode, 150) + "." }
            if feature.RendererLabel != "" { extra += " Nhãn chú giải nguồn: "+boundText(feature.RendererLabel, 250)+"." }
            if len(feature.Properties)>0 {
                // SQL only selects allowlisted source fields; do not include
                // raw geometry or arbitrary properties in evidence.
                var fields map[string]json.RawMessage
                if json.Unmarshal(feature.Properties,&fields)==nil && len(fields)>0 {
                    if data,err:=json.Marshal(fields);err==nil && len(data)<=4096 { extra += " Thuộc tính gốc: "+string(data)+"." }
                }
            }
            if feature.OnBoundary {
                extra += " Điểm nằm trên biên polygon (ST_Covers, không ST_Contains); cần kiểm tra vị trí, không tự chọn kết quả."
                note(fmt.Sprintf("Lớp %d: điểm trên biên polygon.", layer.LayerID))
            }
            if layer.Truncated || len(layer.Features)>1 { extra += " Có thể có polygon chồng lấn; không tự chọn một kết quả duy nhất." }
            extra += " Chỉ mô tả dữ liệu quy hoạch đã nhập, không suy ra hiện trạng hoặc tình trạng pháp lý của thửa đất."
            add(item.Tool, assistant.Evidence{Kind:"planning", SourceURL:source, DisplayValue:name, CatalogText:context+extra})
        }
    }
}
