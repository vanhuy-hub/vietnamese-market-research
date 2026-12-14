package assistant

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Formatting is for display only: evidence and calculations retain the original values.
func formatIndicatorNumber(value float64) string {
	return formatVietnameseNumber(value, 2)
}

func formatVietnameseNumber(value float64, precision int) string {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return "—"
	}
	integer, fraction, _ := strings.Cut(strconv.FormatFloat(value, 'f', precision, 64), ".")
	fraction = strings.TrimRight(fraction, "0")
	if (integer == "-0" || integer == "0") && fraction == "" {
		return "0"
	}
	sign := ""
	if strings.HasPrefix(integer, "-") {
		sign, integer = "-", integer[1:]
	}

	var out strings.Builder
	out.WriteString(sign)
	for i := range integer {
		if i > 0 && (len(integer)-i)%3 == 0 {
			out.WriteByte('.')
		}
		out.WriteByte(integer[i])
	}
	if fraction != "" {
		out.WriteByte(',')
		out.WriteString(fraction)
	}
	return out.String()
}

// Only exact units are counts. Rates and scaled counts (người/km², nghìn người) keep decimals.
func countUnit(unit string) bool {
	if strings.ContainsAny(unit, "/%‰") {
		return false
	}
	switch foldQuestion(unit) {
	case "nguoi", "cai", "doanh nghiep", "ho", "ho dan", "ho gia dinh",
		"doi tuong", "dia diem", "don vi", "co so", "du an", "tinh", "thanh pho",
		"xa", "phuong", "truong", "truong hoc", "benh vien", "cum", "khu",
		"chiec", "toa nha", "can", "can ho", "giay phep":
		return true
	default:
		return false
	}
}

func formatIndicatorValue(value float64, unit string) string {
	if countUnit(unit) {
		return formatVietnameseNumber(math.Round(value), 0)
	}
	return formatIndicatorNumber(value)
}

func formatIndicatorBreakdown(raw json.RawMessage) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) == 0 {
		return ""
	}

	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		label := strings.TrimSpace(strings.ReplaceAll(key, "_", " "))
		value := strings.TrimSpace(string(fields[key]))
		if label == "" || value == "null" {
			continue
		}
		var text string
		if json.Unmarshal(fields[key], &text) == nil {
			value = strings.TrimSpace(text)
		} else {
			var item struct { Label string `json:"label"`; Code string `json:"code"` }
			if json.Unmarshal(fields[key], &item) == nil {
				if item.Label != "" { value = item.Label } else if item.Code != "" { value = item.Code }
			}
		}
		if value != "" {
			parts = append(parts, label+": "+value)
		}
	}
	return strings.Join(parts, "; ")
}
