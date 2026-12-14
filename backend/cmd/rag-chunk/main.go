package main

import (
	"app/internal/rag/chunker"
	"app/internal/rag/legal"
	"app/internal/rag/tokenizer"
	"app/internal/utils"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type output struct {
	Source     string          `json:"source"`
	Document   string          `json:"document_id"`
	ChunkCount int             `json:"chunk_count"`
	Chunks     []chunker.Chunk `json:"chunks"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "err: %v\n", err)
		os.Exit(1)
	}
}
func run() error {
	inputPath := flag.String(
		"input",
		"",
		"File text",
	)
	outputPath := flag.String(
		"output",
		"./data/rag-output/chunks.json",
		"File JSON kết quả",
	)
	documentID := flag.String(
		"document-id",
		"",
		"ID ổn định của văn bản",
	)

	documentNumber := flag.String(
		"document-number",
		"",
		"Số hiệu văn bản",
	)

	documentTitle := flag.String(
		"document-title",
		"",
		"Tên văn bản",
	)

	maxTokens := flag.Int(
		"max-tokens",
		1000,
		"Số token tối đa trong một chunk",
	)
	flag.Parse()

	if *inputPath == "" {
		return errors.New("input is required")
	}

	if *documentID == "" {
		return errors.New("document-id is required")
	}

	input, err := readTextInput(*inputPath)
	if err != nil {
		return fmt.Errorf("read input: %w", err)
	}

	document, err := legal.ParseDocument(legal.Document{
		ID:     *documentID,
		Number: *documentNumber,
		Title:  *documentTitle,
		Text:   input.Text,
		Pages:  input.Pages,
	})

	if err != nil {
		return fmt.Errorf("parse legal document: %w", err)
	}

	counter, err := tokenizer.NewCounter()
	if err != nil {
		return err
	}

	legalChunker, err := chunker.NewLegalChunker(
		counter, *maxTokens,
	)
	if err != nil {
		return err
	}

	chunks, err := legalChunker.ChunkDocument(document)

	if err != nil {
		return fmt.Errorf("chunk legal document: %w", err)
	}

	outputDir := filepath.Dir(*outputPath)

	if err := os.MkdirAll(outputDir, 0o775); err != nil {
		return fmt.Errorf("create output dir :%w", err)
	}
	res := output{
		Source:     *inputPath,
		Document:   document.ID,
		ChunkCount: len(chunks),
		Chunks:     chunks,
	}

	if err := utils.WriteJSON(*outputPath, res); err != nil {
		return fmt.Errorf("write ouput:%w", err)
	}

	fmt.Printf("created %d chunks: %s\n", len(chunks), *outputPath)

	return nil
}

type textInput struct {
	Text  string
	Pages []legal.PageSpan
}

func readTextInput(path string) (textInput, error) {
	info, err := os.Stat(path)
	if err != nil {
		return textInput{}, err
	}

	if !info.IsDir() {
		data, err := os.ReadFile(path)
		if err != nil {
			return textInput{}, err
		}

		return textInput{
			Text: legal.NormalizeText(string(data)),
		}, nil
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return textInput{}, err
	}

	var files []string

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		if !strings.EqualFold(
			filepath.Ext(entry.Name()),
			".txt",
		) {
			continue
		}

		files = append(
			files,
			filepath.Join(path, entry.Name()),
		)
	}

	if len(files) == 0 {
		return textInput{}, errors.New(
			"input directory contains no text files",
		)
	}

	sort.Strings(files)

	var builder strings.Builder
	pages := make([]legal.PageSpan, 0, len(files))

	for index, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return textInput{}, fmt.Errorf(
				"read %s: %w",
				file,
				err,
			)
		}

		pageText := legal.NormalizeText(string(data))

		if index > 0 {
			builder.WriteString("\n\n")
		}

		start := builder.Len()
		builder.WriteString(pageText)
		end := builder.Len()

		pages = append(pages, legal.PageSpan{
			Number:      index + 1,
			StartOffset: start,
			EndOffset:   end,
		})
	}

	return textInput{
		Text:  builder.String(),
		Pages: pages,
	}, nil
}
