package assistant

import (
	"testing"
)

func TestFormatIndicatorNumber(t *testing.T) {
	tests := []struct {
		value float64
		want  string
	}{
		{0, "0"},
		{1000, "1.000"},
		{8857526, "8.857.526"},
		{-1234.567, "-1.234,57"},
		{0.000001, "0"},
		{-0.000001, "0"},
		{1999.998, "2.000"},
	}
	for _, tt := range tests {
		if got := formatIndicatorNumber(tt.value); got != tt.want {
			t.Errorf("formatIndicatorNumber(%v) = %q, want %q", tt.value, got, tt.want)
		}
	}
}
