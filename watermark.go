package main

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// WatermarkScan describes removable, explicitly tagged PDF watermark artifacts.
type WatermarkScan struct {
	InputPath      string `json:"inputPath"`
	PageCount      int    `json:"pageCount"`
	WatermarkCount int    `json:"watermarkCount"`
	AffectedPages  int    `json:"affectedPages"`
}

type WatermarkResult struct {
	InputPath     string `json:"inputPath"`
	OutputPath    string `json:"outputPath"`
	PageCount     int    `json:"pageCount"`
	RemovedCount  int    `json:"removedCount"`
	AffectedPages int    `json:"affectedPages"`
	Cancelled     bool   `json:"cancelled"`
}

type contentToken struct {
	value      string
	start, end int
}

type byteRange struct{ start, end int }

func (a *App) ScanWatermarks(inputPath string) (WatermarkScan, error) {
	if _, err := inspectPDF(inputPath); err != nil {
		return WatermarkScan{}, err
	}
	return scanWatermarkFile(inputPath)
}

func (a *App) RemoveWatermarks(inputPath string) (WatermarkResult, error) {
	info, err := inspectPDF(inputPath)
	if err != nil {
		return WatermarkResult{}, err
	}

	scan, err := scanWatermarkFile(inputPath)
	if err != nil {
		return WatermarkResult{}, err
	}
	if scan.WatermarkCount == 0 {
		return WatermarkResult{}, errors.New("未检测到可安全删除的结构化水印")
	}

	base := strings.TrimSuffix(info.Name, filepath.Ext(info.Name))
	outputPath, err := runtimeSaveWatermarkFile(a, filepath.Dir(inputPath), base+"_已去水印.pdf")
	if err != nil {
		return WatermarkResult{}, err
	}
	if outputPath == "" {
		return WatermarkResult{Cancelled: true}, nil
	}
	if filepath.Ext(outputPath) == "" {
		outputPath += ".pdf"
	}
	inputAbs, _ := filepath.Abs(inputPath)
	outputAbs, _ := filepath.Abs(outputPath)
	if inputAbs == outputAbs {
		return WatermarkResult{}, errors.New("为保护原文件，请选择一个新的输出文件名")
	}

	removed, affected, err := removeWatermarkFile(inputPath, outputPath)
	if err != nil {
		return WatermarkResult{}, err
	}
	check, err := scanWatermarkFile(outputPath)
	if err != nil {
		return WatermarkResult{}, fmt.Errorf("输出文件校验失败: %w", err)
	}
	if check.PageCount != info.PageCount || check.WatermarkCount != 0 {
		return WatermarkResult{}, errors.New("输出文件校验失败，请勿使用生成的文件")
	}
	return WatermarkResult{
		InputPath: inputPath, OutputPath: outputPath, PageCount: info.PageCount,
		RemovedCount: removed, AffectedPages: affected,
	}, nil
}

// Kept behind a small wrapper so the PDF engine remains testable without a UI.
func runtimeSaveWatermarkFile(a *App, directory, filename string) (string, error) {
	return savePDFDialog(a.ctx, "保存去水印后的 PDF", directory, filename)
}

func scanWatermarkFile(path string) (WatermarkScan, error) {
	ctx, err := api.ReadContextFile(path)
	if err != nil {
		return WatermarkScan{}, fmt.Errorf("无法解析 PDF: %w", err)
	}
	result := WatermarkScan{InputPath: path, PageCount: ctx.PageCount}
	for page := 1; page <= ctx.PageCount; page++ {
		d, _, _, err := ctx.PageDict(page, false)
		if err != nil {
			return WatermarkScan{}, fmt.Errorf("读取第 %d 页失败: %w", page, err)
		}
		content, err := ctx.PageContent(d, page)
		if errors.Is(err, model.ErrNoContent) {
			continue
		}
		if err != nil {
			return WatermarkScan{}, fmt.Errorf("读取第 %d 页内容失败: %w", page, err)
		}
		_, count := removeWatermarkArtifacts(content)
		if count > 0 {
			result.WatermarkCount += count
			result.AffectedPages++
		}
	}
	return result, nil
}

func removeWatermarkFile(inputPath, outputPath string) (int, int, error) {
	ctx, err := api.ReadContextFile(inputPath)
	if err != nil {
		return 0, 0, fmt.Errorf("无法解析 PDF: %w", err)
	}
	removed, affected := 0, 0
	for page := 1; page <= ctx.PageCount; page++ {
		d, _, _, err := ctx.PageDict(page, false)
		if err != nil {
			return 0, 0, fmt.Errorf("读取第 %d 页失败: %w", page, err)
		}
		content, err := ctx.PageContent(d, page)
		if errors.Is(err, model.ErrNoContent) {
			continue
		}
		if err != nil {
			return 0, 0, fmt.Errorf("读取第 %d 页内容失败: %w", page, err)
		}
		cleaned, count := removeWatermarkArtifacts(content)
		if count == 0 {
			continue
		}
		sd, err := ctx.NewStreamDictForBuf(cleaned)
		if err != nil {
			return 0, 0, fmt.Errorf("重建第 %d 页内容失败: %w", page, err)
		}
		if err := sd.Encode(); err != nil {
			return 0, 0, fmt.Errorf("压缩第 %d 页内容失败: %w", page, err)
		}
		ref, err := ctx.IndRefForNewObject(*sd)
		if err != nil {
			return 0, 0, fmt.Errorf("写入第 %d 页内容失败: %w", page, err)
		}
		d["Contents"] = *ref
		removed += count
		affected++
	}
	if removed == 0 {
		return 0, 0, errors.New("未检测到可安全删除的结构化水印")
	}
	if err := api.WriteContextFile(ctx, outputPath); err != nil {
		return 0, 0, fmt.Errorf("保存 PDF 失败: %w", err)
	}
	return removed, affected, nil
}

// removeWatermarkArtifacts removes only marked-content sections shaped like:
// /Artifact << ... /Subtype /Watermark ... >> BDC ... EMC
// Tokens inside strings, comments and hex strings are ignored by the scanner.
func removeWatermarkArtifacts(content []byte) ([]byte, int) {
	tokens := tokenizePDFContent(content)
	ranges := make([]byteRange, 0)
	for i := 0; i < len(tokens); i++ {
		if tokens[i].value != "/Artifact" || i+1 >= len(tokens) || tokens[i+1].value != "<<" {
			continue
		}
		dictEnd, depth := -1, 0
		for j := i + 1; j < len(tokens); j++ {
			switch tokens[j].value {
			case "<<":
				depth++
			case ">>":
				depth--
				if depth == 0 {
					dictEnd = j
				}
			}
			if dictEnd >= 0 {
				break
			}
		}
		if dictEnd < 0 || dictEnd+1 >= len(tokens) || tokens[dictEnd+1].value != "BDC" {
			continue
		}
		isWatermark := false
		for j := i + 2; j+1 < dictEnd; j++ {
			if tokens[j].value == "/Subtype" && tokens[j+1].value == "/Watermark" {
				isWatermark = true
				break
			}
		}
		if !isWatermark {
			continue
		}

		markedDepth, end, endToken := 1, -1, -1
		for j := dictEnd + 2; j < len(tokens); j++ {
			switch tokens[j].value {
			case "BDC", "BMC":
				markedDepth++
			case "EMC":
				markedDepth--
				if markedDepth == 0 {
					end = tokens[j].end
					endToken = j
				}
			}
			if end >= 0 {
				break
			}
		}
		if end >= 0 {
			ranges = append(ranges, byteRange{tokens[i].start, end})
			i = endToken
		}
	}
	if len(ranges) == 0 {
		return append([]byte(nil), content...), 0
	}

	var out bytes.Buffer
	last := 0
	for _, r := range ranges {
		if r.start < last {
			continue
		}
		out.Write(content[last:r.start])
		last = r.end
	}
	out.Write(content[last:])
	return out.Bytes(), len(ranges)
}

func tokenizePDFContent(b []byte) []contentToken {
	tokens := make([]contentToken, 0, len(b)/4)
	for i := 0; i < len(b); {
		if isPDFSpace(b[i]) {
			i++
			continue
		}
		if b[i] == '%' {
			for i < len(b) && b[i] != '\n' && b[i] != '\r' {
				i++
			}
			continue
		}
		start := i
		if b[i] == '(' {
			depth := 1
			i++
			for i < len(b) && depth > 0 {
				if b[i] == '\\' {
					i += 2
					continue
				}
				if b[i] == '(' {
					depth++
				}
				if b[i] == ')' {
					depth--
				}
				i++
			}
			tokens = append(tokens, contentToken{"(string)", start, min(i, len(b))})
			continue
		}
		if b[i] == '<' && (i+1 >= len(b) || b[i+1] != '<') {
			i++
			for i < len(b) && b[i] != '>' {
				i++
			}
			if i < len(b) {
				i++
			}
			tokens = append(tokens, contentToken{"<hex>", start, i})
			continue
		}
		if i+1 < len(b) && ((b[i] == '<' && b[i+1] == '<') || (b[i] == '>' && b[i+1] == '>')) {
			i += 2
			tokens = append(tokens, contentToken{string(b[start:i]), start, i})
			continue
		}
		if isPDFDelimiter(b[i]) && b[i] != '/' {
			i++
			tokens = append(tokens, contentToken{string(b[start:i]), start, i})
			continue
		}
		i++
		for i < len(b) && !isPDFSpace(b[i]) && !isPDFDelimiter(b[i]) {
			i++
		}
		tokens = append(tokens, contentToken{string(b[start:i]), start, i})
	}
	return tokens
}

func isPDFSpace(b byte) bool     { return b == 0 || b == 9 || b == 10 || b == 12 || b == 13 || b == 32 }
func isPDFDelimiter(b byte) bool { return strings.ContainsRune("()<>[]{}/%", rune(b)) }
