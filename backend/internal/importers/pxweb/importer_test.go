// File này kiểm thử các quy tắc import PXWeb không cần database:
// chuẩn hóa năm chính thức/sơ bộ và ánh xạ tên database sang domain Catalog.
package pxweb

import "testing"

// TestParsePeriodYear bảo vệ quy tắc thời gian của Silver importer:
// năm chính thức và năm sơ bộ cùng có period_year để API lọc/sắp xếp,
// còn nhãn không phải năm vẫn giữ nil thay vì bị suy đoán sai.
func TestParsePeriodYear(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  any
	}{
		{name: "official year", input: "2024", want: int16(2024)},
		{name: "preliminary year", input: "Sơ bộ 2025", want: int16(2025)},
		{name: "trimmed preliminary", input: "  Sơ  bộ  2025  ", want: int16(2025)},
		{name: "estimated year", input: "Ước tính 2025", want: int16(2025)},
		{name: "non yearly period", input: "Quý I 2025", want: nil},
		{name: "blank", input: " ", want: nil},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := parsePeriodYear(test.input)
			if err != nil {
				t.Fatalf("parsePeriodYear() error = %v", err)
			}
			if got != test.want {
				t.Fatalf("parsePeriodYear() = %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestParsePeriodYearRejectsOutOfRangeYear(t *testing.T) {
	t.Parallel()

	if _, err := parsePeriodYear("Sơ bộ 2201"); err == nil {
		t.Fatal("parsePeriodYear() expected an out-of-range error")
	}
}

func TestDomainForDatabaseSupportsTrade(t *testing.T) {
	t.Parallel()

	domain, err := domainForDatabase(" Thương mại ")
	if err != nil {
		t.Fatalf("domainForDatabase() error = %v", err)
	}
	if domain != "trade" {
		t.Fatalf("domainForDatabase() = %q, want %q", domain, "trade")
	}
}

func TestDomainForDatabaseSupportsNationalAccounts(t *testing.T) {
	t.Parallel()

	domain, err := domainForDatabase(" Tài khoản quốc gia ")
	if err != nil {
		t.Fatalf("domainForDatabase() error = %v", err)
	}
	if domain != "economy" {
		t.Fatalf("domainForDatabase() = %q, want %q", domain, "economy")
	}
}

func TestDomainForDatabaseSupportsInvestmentConstruction(t *testing.T) {
	t.Parallel()

	for _, database := range []string{"Đầu tư", "Đầu tư và xây dựng"} {
		domain, err := domainForDatabase(database)
		if err != nil {
			t.Fatalf("domainForDatabase(%q) error = %v", database, err)
		}
		if domain != "investment_construction" {
			t.Fatalf(
				"domainForDatabase(%q) = %q, want %q",
				database,
				domain,
				"investment_construction",
			)
		}
	}
}

func TestDomainForDatabaseSupportsTourism(t *testing.T) {
	t.Parallel()

	domain, err := domainForDatabase(" Du lịch ")
	if err != nil {
		t.Fatalf("domainForDatabase() error = %v", err)
	}
	if domain != "tourism" {
		t.Fatalf("domainForDatabase() = %q, want %q", domain, "tourism")
	}
}

func TestDomainForDatabaseSupportsTransportLogistics(t *testing.T) {
	t.Parallel()

	domain, err := domainForDatabase(" PLV12Vận tải và BCVT ")
	if err != nil {
		t.Fatalf("domainForDatabase() error = %v", err)
	}
	if domain != "transport_logistics" {
		t.Fatalf(
			"domainForDatabase() = %q, want %q",
			domain,
			"transport_logistics",
		)
	}
}
