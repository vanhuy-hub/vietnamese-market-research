package assistant

import (
	"context"
	"errors"
	"fmt"
	"strings"

	dbgen "app/internal/platform/database/sqlc"

	"github.com/jackc/pgx/v5"
)

// Keep the added queries behind the injected sqlc read model.
type localityExtraReader interface {
	GetAssistantLocalityAdminFields(context.Context, dbgen.GetAssistantLocalityAdminFieldsParams) (dbgen.GetAssistantLocalityAdminFieldsRow, error)
	GetAssistantLocalityChildCounts(context.Context, dbgen.GetAssistantLocalityChildCountsParams) (dbgen.GetAssistantLocalityChildCountsRow, error)
	ListAssistantLocalityCrosswalk(context.Context, int64) ([]dbgen.ListAssistantLocalityCrosswalkRow, error)
	GetAssistantAdjacentAreaRank(context.Context, dbgen.GetAssistantAdjacentAreaRankParams) (dbgen.GetAssistantAdjacentAreaRankRow, error)
}

func adminChildCountQuestion(q string) bool {
	if hasPhrase(q, "chi tieu", "du lieu", "dien tich", "xep hang", "tiep giap", "giap ranh", "trong ban kinh") {
		return false
	}
	for _, prefix := range []string{"bao nhieu ", "may ", "so luong ", "tong so "} {
		for _, kind := range []string{"xa", "phuong", "thi tran", "dac khu", "don vi cap xa"} {
			if hasPhrase(q, prefix+kind) {
				return true
			}
		}
	}
	return false
}

func adminPostalQuestion(q string) bool {
	return hasPhrase(q, "ma buu chinh", "ma buu dien", "zip code", "postal code")
}

func adminCoordinateQuestion(q string) bool {
	return hasPhrase(q, "toa do", "kinh do", "vi do") &&
		!hasPhrase(q, "san bay", "benh vien", "ga", "khu cong nghiep", "cang", "truong", "ho")
}

func adminCrosswalkQuestion(q string) bool {
	return hasPhrase(q, "sap nhap", "sat nhap", "sap xep", "hop nhat") &&
		hasPhrase(q, "nhap voi", "gop voi", "gom nhung", "gop tu", "hop nhat tu", "doi chieu dia gioi",
			"truoc va sau", "hinh thanh tu", "tu nhung tinh", "tu nhung dia phuong")
}

func adminExtraQuestion(q string) bool {
	return adminPostalQuestion(q) || adminCoordinateQuestion(q) || adminCrosswalkQuestion(q)
}

func adminAdjacentAreaRankQuestion(q string) bool {
	return hasPhrase(q, "dien tich") && hasPhrase(q, "dung thu may", "hang may", "xep hang", "thu hang") &&
		hasPhrase(q, "giap ranh", "tiep giap", "lan can", "lien ke")
}

func requestedChildTypes(q string) (commune, ward, township, special bool) {
	all := hasPhrase(q, "don vi cap xa", "cap xa")
	return all || hasPhrase(q, "xa"), all || hasPhrase(q, "phuong"),
		all || hasPhrase(q, "thi tran"), all || hasPhrase(q, "dac khu")
}

func (t Toolset) adminCountAnswer(ctx context.Context, route Route, area AreaContext) (Result, error) {
	reader, ok := t.Locality.(localityExtraReader)
	if !ok {
		return Result{}, errors.New("thiếu bộ tra số lượng đơn vị hành chính")
	}
	scope, err := t.localityBoundary(ctx, area)
	if err != nil {
		return Result{}, err
	}
	area.BoundaryCode = scope.BoundaryCode
	row, err := reader.GetAssistantLocalityChildCounts(ctx, dbgen.GetAssistantLocalityChildCountsParams{
		AreaID: area.ID, BoundaryCode: scope.BoundaryCode,
	})
	if err != nil {
		return Result{}, fmt.Errorf("đếm đơn vị cấp xã: %w", err)
	}
	if row.Total == 0 {
		return Result{Status: "insufficient_evidence", Message: "Kho địa giới chưa ghi nhận danh mục cấp xã cho " + areaLabel(area) + "."}, nil
	}
	ref := localityReference(area, scope)
	out := Result{
		Status:   "answered",
		Message:  areaLabel(area) + " · Số đơn vị trong bộ địa giới được chọn, không phải chuỗi thống kê theo năm.",
		Market:   &MarketContext{Areas: []AreaContext{area}, BoundaryCode: scope.BoundaryCode},
		Evidence: []Evidence{{ID: "G1", Kind: "geography", Area: &ref, CatalogText: localitySource(scope)}},
	}
	communes, wards, townships, special := requestedChildTypes(foldQuestion(route.Question))
	var total int64
	for _, item := range []struct {
		include bool
		label   string
		value   int64
	}{
		{communes, "Xã", row.Communes}, {wards, "Phường", row.Wards},
		{townships, "Thị trấn", row.Townships}, {special, "Đặc khu", row.SpecialZones},
	} {
		if item.include {
			out.Claims = append(out.Claims, sectionClaim("Đơn vị hành chính", item.label, formatOSMCount(item.value), "G1"))
			total += item.value
		}
	}
	if len(out.Claims) > 1 {
		label := "Tổng các loại được hỏi"
		if communes && wards && townships && special {
			label, total = "Tổng đơn vị cấp xã", row.Total
		}
		out.Claims = append(out.Claims, sectionClaim("Đơn vị hành chính", label, formatOSMCount(total), "G1"))
	}
	return out, nil
}

func (t Toolset) adminExtraAnswer(ctx context.Context, route Route, area AreaContext) (Result, error) {
	reader, ok := t.Locality.(localityExtraReader)
	if !ok {
		return Result{}, errors.New("thiếu bộ tra thông tin hành chính")
	}
	scope, err := t.localityBoundary(ctx, area)
	if err != nil {
		return Result{}, err
	}
	area.BoundaryCode = scope.BoundaryCode
	ref := localityReference(area, scope)
	out := Result{Status: "answered", Message: areaLabel(area),
		Market:   &MarketContext{Areas: []AreaContext{area}, BoundaryCode: area.BoundaryCode},
		Evidence: []Evidence{{ID: "G1", Kind: "geography", Area: &ref, CatalogText: localitySource(scope)}},
	}
	q := foldQuestion(route.Question)
	if adminCrosswalkQuestion(q) {
		rows, err := reader.ListAssistantLocalityCrosswalk(ctx, area.ID)
		if err != nil {
			return Result{}, fmt.Errorf("đối chiếu địa giới: %w", err)
		}
		if len(rows) == 0 {
			out.Status = "insufficient_evidence"
			out.Message = "Chưa có bản ghi đối chiếu trước/sau sắp xếp cho " + areaLabel(area) + "."
			return out, nil
		}
		out.Message = "Đối chiếu bộ 63 tỉnh/thành trước sắp xếp với bộ 34 tỉnh/thành sau sắp xếp. Đây là quan hệ trong kho địa giới, không phải trích dẫn văn bản pháp luật."
		out.Evidence[0].CatalogText = "Cơ sở dữ liệu địa giới · " + rows[0].SourceBoundary + " → " + rows[0].TargetBoundary
		if rows[0].BasisNumber != "" {
			basis := strings.TrimSpace(rows[0].BasisNumber + " " + rows[0].BasisTitle)
			if rows[0].ConversionEffectiveFrom != "" {
				basis += " · mốc đối chiếu " + rows[0].ConversionEffectiveFrom
			}
			out.Claims = append(out.Claims, sectionClaim("Căn cứ đối chiếu trong kho", "Văn bản", basis, "G1"))
		}
		for _, row := range rows[:min(50, len(rows))] {
			relation := ""
			if row.RelationType == "whole_merge" {
				relation = " (sáp nhập toàn bộ)"
			}
			out.Claims = append(out.Claims, sectionClaim("Đối chiếu địa giới",
				row.SourceName+" ("+row.SourceCode+")", row.TargetName+" ("+row.TargetCode+")"+relation, "G1"))
		}
		if len(rows) > 50 {
			out.Message += " Hiển thị tối đa 50 bản ghi."
		}
		return out, nil
	}
	data, err := reader.GetAssistantLocalityAdminFields(ctx, dbgen.GetAssistantLocalityAdminFieldsParams{
		AreaID: area.ID, BoundaryCode: area.BoundaryCode,
	})
	if err != nil {
		return Result{}, fmt.Errorf("tra trường hành chính: %w", err)
	}
	var missing []string
	if adminPostalQuestion(q) {
		if area.AdminLevel == 3 && data.PostalCode != "" {
			out.Claims = append(out.Claims, sectionClaim("Hành chính", "Mã bưu chính trong hồ sơ địa giới", data.PostalCode, "G1"))
		} else if area.AdminLevel == 1 && data.PostalPrefix != "" {
			out.Claims = append(out.Claims, sectionClaim("Hành chính", "Tiền tố bưu chính (không phải mã đầy đủ)", data.PostalPrefix, "G1"))
		} else {
			missing = append(missing, "mã bưu chính")
		}
	}
	if adminCoordinateQuestion(q) {
		if data.HasPoint {
			point := strings.ReplaceAll(fmt.Sprintf("%.5f", data.Latitude), ".", ",") + "° vĩ độ; " +
				strings.ReplaceAll(fmt.Sprintf("%.5f", data.Longitude), ".", ",") + "° kinh độ"
			out.Claims = append(out.Claims, sectionClaim("Hành chính", "Điểm đại diện bên trong ranh giới (WGS84)", point, "G1"))
			out.Message += " · Không phải tọa độ trụ sở hay tâm hình học."
		} else {
			missing = append(missing, "tọa độ")
		}
	}
	if len(missing) > 0 {
		out.Message += " · Hồ sơ chưa có " + strings.Join(missing, ", ") + "."
	}
	if len(out.Claims) == 0 {
		out.Status = "insufficient_evidence"
	}
	return out, nil
}

func (t Toolset) adminAdjacentAreaRank(ctx context.Context, route Route, area AreaContext, scope dbgen.GetAssistantLocalityBoundaryRow) (Result, error) {
	if route.Year != 0 || yearPattern.MatchString(route.Question) {
		return Result{Status: "insufficient_evidence", Message: "Chưa có xếp hạng địa phương giáp ranh theo năm. Có thể hỏi diện tích theo hồ sơ bộ địa giới."}, nil
	}
	reader, ok := t.Locality.(localityExtraReader)
	if !ok {
		return Result{}, errors.New("thiếu bộ xếp hạng diện tích địa bàn giáp ranh")
	}
	row, err := reader.GetAssistantAdjacentAreaRank(ctx, dbgen.GetAssistantAdjacentAreaRankParams{
		AreaID: area.ID, BoundaryCode: scope.BoundaryCode,
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.Measured < 2) {
		return Result{Status: "insufficient_evidence", Message: "Chưa có đủ diện tích trong hồ sơ để xếp hạng các địa bàn tiếp giáp."}, nil
	}
	if err != nil {
		return Result{}, fmt.Errorf("xếp hạng diện tích địa bàn tiếp giáp: %w", err)
	}
	ref := localityReference(area, scope)
	message := "Diện tích theo hồ sơ bộ địa giới, xếp từ lớn đến nhỏ. Tính địa bàn đang hỏi và các địa bàn cùng cấp chung một đoạn ranh giới."
	if row.Measured < row.CohortSize {
		message += fmt.Sprintf(" Có số liệu cho %d/%d địa bàn.", row.Measured, row.CohortSize)
	}
	return Result{Status: "answered", Message: message,
		Claims:   []Claim{sectionClaim("Diện tích", areaLabel(area), fmt.Sprintf("Hạng %d/%d · %s", row.Position, row.Measured, quantity(row.RAreaKm2, "km²")), "G1")},
		Evidence: []Evidence{{ID: "G1", Kind: "geography", Area: &ref, CatalogText: localitySource(scope)}},
	}, nil
}
