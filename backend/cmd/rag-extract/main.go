package main

import (
	extractor "app/internal/rag/extractor"
	"app/internal/utils"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
)

type manifest struct {
	SourceFile   string                 `json:"source_file"`
	SourceSHA256 string                 `json:"source_sha256"`
	PageCount    int                    `json:"page_count"`
	GeneratedAt  string                 `json:"generated_at"`
	Pages        []extractor.PageReport `json:"pages"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	inputPath := flag.String(
		"input",
		"",
		"Đường dẫn tới file PDF",
	)

	outputDir := flag.String(
		"output",
		"./data/rag-output",
		"Thư mục lưu kết quả",
	)

	enableOCR := flag.Bool(
		"ocr",
		false,
		"Bật OCR bằng pdftoppm và tesseract",
	)

	minChars := flag.Int(
		"min-chars",
		120,
		"Số ký tự tối thiểu để coi trang có lớp text",
	)

	flag.Parse()

	if *inputPath == "" {
		return errors.New("thiếu tham số -input")
	}

	if !strings.EqualFold(filepath.Ext(*inputPath), ".pdf") {
		return fmt.Errorf("file không phải PDF: %s", *inputPath)
	}

	info, err := os.Stat(*inputPath)
	if err != nil {
		return fmt.Errorf("đọc file đầu vào: %w", err)
	}

	if info.IsDir() {
		return fmt.Errorf("đường dẫn đầu vào là thư mục: %s", *inputPath)
	}

	if *enableOCR {
		if err := extractor.CheckOCRDependencies(); err != nil {
			return err
		}
	}

	nativeDir := filepath.Join(*outputDir, "native")
	finalDir := filepath.Join(*outputDir, "final")

	if err := os.MkdirAll(nativeDir, 0o755); err != nil {
		return fmt.Errorf("tạo thư mục native: %w", err)
	}

	if err := os.MkdirAll(finalDir, 0o755); err != nil {
		return fmt.Errorf("tạo thư mục final: %w", err)
	}

	sourceHash, err := extractor.CalculateSHA256(*inputPath)
	if err != nil {
		return fmt.Errorf("tính SHA-256: %w", err)
	}

	pdfFile, reader, err := pdf.Open(*inputPath)
	if err != nil {
		return fmt.Errorf("mở PDF: %w", err)
	}
	defer pdfFile.Close()

	pageCount := reader.NumPage()
	if pageCount <= 0 {
		return errors.New("Go PDF reader found zero pages; use scripts/extract_rag_native.py for PDFs that have native text")
	}

	result := manifest{
		SourceFile:   filepath.Base(*inputPath),
		SourceSHA256: sourceHash,
		PageCount:    pageCount,
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
		Pages:        make([]extractor.PageReport, 0, pageCount),
	}

	tempDir, err := os.MkdirTemp("", "rag-ocr-*")
	if err != nil {
		return fmt.Errorf("tạo thư mục OCR tạm: %w", err)
	}
	defer os.RemoveAll(tempDir)

	ctx := context.Background()

	for pageNumber := 1; pageNumber <= pageCount; pageNumber++ {
		report, err := extractor.ProcessPage(
			ctx,
			reader,
			*inputPath,
			nativeDir,
			finalDir,
			tempDir,
			pageNumber,
			*minChars,
			*enableOCR,
		)
		if err != nil {
			return fmt.Errorf("xử lý trang %d: %w", pageNumber, err)
		}

		result.Pages = append(result.Pages, report)

		fmt.Printf(
			"page=%d/%d method=%s native_chars=%d final_chars=%d\n",
			pageNumber,
			pageCount,
			report.Method,
			report.NativeChars,
			report.FinalChars,
		)
	}

	manifestPath := filepath.Join(*outputDir, "manifest.json")

	if err := utils.WriteJSON(manifestPath, result); err != nil {
		return fmt.Errorf("ghi manifest: %w", err)
	}

	fmt.Printf("\nHoàn tất: %s\n", *outputDir)
	return nil
}
