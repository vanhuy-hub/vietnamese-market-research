package extractor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
)

type PageReport struct {
	Page           int      `json:"page"`
	Method         string   `json:"method"`
	NativeChars    int      `json:"native_chars"`
	FinalChars     int      `json:"final_chars"`
	NativeNeedsOCR bool     `json:"native_needs_ocr"`
	Warnings       []string `json:"warnings,omitempty"`
}

func ProcessPage(
	ctx context.Context,
	reader *pdf.Reader,
	inputPath string,
	nativeDir string,
	finalDir string,
	tempDir string,
	pageNumber int,
	minChars int,
	enableOCR bool,
) (PageReport, error) {
	report := PageReport{
		Page:   pageNumber,
		Method: "native",
	}

	page := reader.Page(pageNumber)

	nativeText, nativeErr := page.GetPlainText(nil)
	if nativeErr != nil {
		report.Warnings = append(
			report.Warnings,
			"native extraction failed: "+nativeErr.Error(),
		)
		nativeText = ""
	}

	nativeText = normalizeText(nativeText)
	nativeQuality := EvaluateText(nativeText, minChars)

	report.NativeChars = nativeQuality.CharacterCount
	report.NativeNeedsOCR = nativeQuality.NeedsOCR

	nativePath := filepath.Join(
		nativeDir,
		fmt.Sprintf("page-%04d.txt", pageNumber),
	)

	if err := os.WriteFile(nativePath, []byte(nativeText), 0o644); err != nil {
		return report, fmt.Errorf("ghi native text: %w", err)
	}

	finalText := nativeText

	if nativeQuality.NeedsOCR {
		if !enableOCR {
			report.Method = "needs_ocr"
			report.Warnings = append(
				report.Warnings,
				"trang thiếu text; hãy chạy lại với -ocr=true",
			)
		} else {
			ocrText, err := performOCR(
				ctx,
				inputPath,
				tempDir,
				pageNumber,
			)
			if err != nil {
				report.Method = "ocr_failed"
				report.Warnings = append(
					report.Warnings,
					"OCR failed: "+err.Error(),
				)
			} else {
				finalText = normalizeText(ocrText)
				report.Method = "ocr"
			}
		}
	}

	finalQuality := EvaluateText(finalText, minChars)
	report.FinalChars = finalQuality.CharacterCount

	if finalQuality.NeedsOCR && report.Method == "ocr" {
		report.Warnings = append(
			report.Warnings,
			"OCR đã chạy nhưng chất lượng text vẫn thấp",
		)
	}

	finalPath := filepath.Join(
		finalDir,
		fmt.Sprintf("page-%04d.txt", pageNumber),
	)

	if err := os.WriteFile(finalPath, []byte(finalText), 0o644); err != nil {
		return report, fmt.Errorf("ghi final text: %w", err)
	}

	return report, nil
}

func performOCR(
	parent context.Context,
	inputPath string,
	tempRoot string,
	pageNumber int,
) (string, error) {
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()

	pageDir := filepath.Join(
		tempRoot,
		fmt.Sprintf("page-%04d", pageNumber),
	)

	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return "", fmt.Errorf("tạo thư mục trang OCR: %w", err)
	}

	imagePrefix := filepath.Join(pageDir, "page")
	imagePath := imagePrefix + ".png"

	renderCommand := exec.CommandContext(
		ctx,
		"pdftoppm",
		"-f", strconv.Itoa(pageNumber),
		"-l", strconv.Itoa(pageNumber),
		"-singlefile",
		"-r", "300",
		"-png",
		inputPath,
		imagePrefix,
	)

	if _, stderr, err := executeCommand(renderCommand); err != nil {
		return "", fmt.Errorf(
			"pdftoppm: %w: %s",
			err,
			strings.TrimSpace(stderr),
		)
	}

	if _, err := os.Stat(imagePath); err != nil {
		return "", fmt.Errorf(
			"không tìm thấy ảnh được render %s: %w",
			imagePath,
			err,
		)
	}

	ocrCommand := exec.CommandContext(
		ctx,
		"tesseract",
		imagePath,
		"stdout",
		"-l", "vie+eng",
		"--oem", "1",
		"--psm", "6",
	)

	stdout, stderr, err := executeCommand(ocrCommand)
	if err != nil {
		return "", fmt.Errorf(
			"tesseract: %w: %s",
			err,
			strings.TrimSpace(stderr),
		)
	}

	if strings.TrimSpace(stdout) == "" {
		return "", errors.New("Tesseract trả về text rỗng")
	}

	return stdout, nil
}

func executeCommand(command *exec.Cmd) (
	stdout string,
	stderr string,
	err error,
) {
	var stdoutBuffer bytes.Buffer
	var stderrBuffer bytes.Buffer

	command.Stdout = &stdoutBuffer
	command.Stderr = &stderrBuffer

	err = command.Run()

	return stdoutBuffer.String(), stderrBuffer.String(), err
}

func normalizeText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	lines := strings.Split(text, "\n")

	for index, line := range lines {
		lines[index] = strings.Join(strings.Fields(line), " ")
	}

	normalized := strings.TrimSpace(strings.Join(lines, "\n"))

	for strings.Contains(normalized, "\n\n\n") {
		normalized = strings.ReplaceAll(
			normalized,
			"\n\n\n",
			"\n\n",
		)
	}

	if normalized == "" {
		return ""
	}

	return normalized + "\n"
}

func CalculateSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hash := sha256.New()

	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

func CheckOCRDependencies() error {
	requiredCommands := []string{
		"pdftoppm",
		"tesseract",
	}

	for _, command := range requiredCommands {
		if _, err := exec.LookPath(command); err != nil {
			return fmt.Errorf(
				"không tìm thấy command %q trong PATH",
				command,
			)
		}
	}

	return nil
}
