package extractor

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// Dòng có tối đa 2 ký tự thường là dấu hiệu text PDF bị vỡ:
	// "s", "ố", "1", ".", "a", ")"...
	shortLineMaxRunes = 2

	// Tránh đánh dấu nhầm những trang chỉ có vài dòng.
	minNonEmptyLinesForFragmentation = 15

	// Không kết luận fragmented chỉ vì một vài số trang hoặc ký hiệu.
	minShortLinesForFragmentation = 8

	// Giá trị khởi đầu, có thể điều chỉnh sau khi xem manifest.
	fragmentationRatioThreshold = 0.15
)

type TextQuality struct {
	CharacterCount     int
	PrintableRatio     float64
	ReplacementRatio   float64
	NonEmptyLineCount  int
	ShortLineCount     int
	FragmentationRatio float64
	IsFragmented       bool
	NeedsOCR           bool
}

func EvaluateText(text string, minChars int) TextQuality {
	trimmed := strings.TrimSpace(text)
	runes := []rune(trimmed)

	quality := TextQuality{
		CharacterCount: len(runes),
	}

	if len(runes) == 0 {
		quality.NeedsOCR = true
		return quality
	}

	printableCount := 0
	replacementCount := 0
	letterCount := 0

	for _, value := range runes {
		if unicode.IsPrint(value) ||
			value == '\n' ||
			value == '\t' {
			printableCount++
		}

		if value == '\uFFFD' {
			replacementCount++
		}

		if unicode.IsLetter(value) {
			letterCount++
		}
	}

	quality.PrintableRatio =
		float64(printableCount) / float64(len(runes))

	quality.ReplacementRatio =
		float64(replacementCount) / float64(len(runes))

	evaluateFragmentation(trimmed, &quality)

	quality.NeedsOCR =
		quality.CharacterCount < minChars ||
			letterCount < minChars/3 ||
			quality.PrintableRatio < 0.95 ||
			quality.ReplacementRatio > 0.02 ||
			quality.IsFragmented

	return quality
}

func evaluateFragmentation(text string, quality *TextQuality) {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		quality.NonEmptyLineCount++

		if utf8.RuneCountInString(line) <= shortLineMaxRunes {
			quality.ShortLineCount++
		}
	}

	if quality.NonEmptyLineCount == 0 {
		return
	}

	quality.FragmentationRatio =
		float64(quality.ShortLineCount) /
			float64(quality.NonEmptyLineCount)

	quality.IsFragmented =
		quality.NonEmptyLineCount >= minNonEmptyLinesForFragmentation &&
			quality.ShortLineCount >= minShortLinesForFragmentation &&
			quality.FragmentationRatio >= fragmentationRatioThreshold
}
