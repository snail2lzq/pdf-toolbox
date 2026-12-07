package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct{ ctx context.Context }

func init() {
	// Keep pdfcpu self-contained and avoid writing a global user configuration.
	api.DisableConfigDir()
}

type PDFInfo struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	PageCount int    `json:"pageCount"`
	Size      int64  `json:"size"`
	Cancelled bool   `json:"cancelled"`
}

type ProcessResult struct {
	InputPath      string `json:"inputPath"`
	OutputPath     string `json:"outputPath"`
	OriginalPages  int    `json:"originalPages"`
	RemainingPages int    `json:"remainingPages"`
	RemovedPages   int    `json:"removedPages"`
	Cancelled      bool   `json:"cancelled"`
}

func NewApp() *App                         { return &App{} }
func (a *App) startup(ctx context.Context) { a.ctx = ctx }

func (a *App) SelectPDF() (PDFInfo, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "选择 PDF 文件",
		Filters: []runtime.FileFilter{{DisplayName: "PDF 文件 (*.pdf)", Pattern: "*.pdf"}},
	})
	if err != nil {
		return PDFInfo{}, err
	}
	if path == "" {
		return PDFInfo{Cancelled: true}, nil
	}
	return inspectPDF(path)
}

func savePDFDialog(ctx context.Context, title, directory, filename string) (string, error) {
	return runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{
		Title: title, DefaultDirectory: directory, DefaultFilename: filename,
		Filters: []runtime.FileFilter{{DisplayName: "PDF 文件 (*.pdf)", Pattern: "*.pdf"}},
	})
}

func (a *App) RemoveLastPages(inputPath string, count int) (ProcessResult, error) {
	info, err := inspectPDF(inputPath)
	if err != nil {
		return ProcessResult{}, err
	}
	if count < 1 {
		return ProcessResult{}, errors.New("删除页数必须大于 0")
	}
	if info.PageCount <= count {
		return ProcessResult{}, fmt.Errorf("文件共 %d 页，至少需要保留 1 页", info.PageCount)
	}

	base := strings.TrimSuffix(info.Name, filepath.Ext(info.Name))
	outputPath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            "保存处理后的 PDF",
		DefaultDirectory: filepath.Dir(inputPath),
		DefaultFilename:  base + "_已删除末页.pdf",
		Filters:          []runtime.FileFilter{{DisplayName: "PDF 文件 (*.pdf)", Pattern: "*.pdf"}},
	})
	if err != nil {
		return ProcessResult{}, err
	}
	if outputPath == "" {
		return ProcessResult{Cancelled: true}, nil
	}
	if filepath.Ext(outputPath) == "" {
		outputPath += ".pdf"
	}
	inputAbs, _ := filepath.Abs(inputPath)
	outputAbs, _ := filepath.Abs(outputPath)
	if inputAbs == outputAbs {
		return ProcessResult{}, errors.New("为保护原文件，请选择一个新的输出文件名")
	}

	selection := lastPageSelection(info.PageCount, count)
	if err := api.RemovePagesFile(inputPath, outputPath, []string{selection}, nil); err != nil {
		return ProcessResult{}, fmt.Errorf("删除页面失败: %w", err)
	}
	remaining, err := api.PageCountFile(outputPath)
	if err != nil {
		return ProcessResult{}, fmt.Errorf("输出文件校验失败: %w", err)
	}
	if remaining != info.PageCount-count {
		return ProcessResult{}, fmt.Errorf("输出页数异常：期望 %d 页，实际 %d 页", info.PageCount-count, remaining)
	}
	return ProcessResult{InputPath: inputPath, OutputPath: outputPath, OriginalPages: info.PageCount, RemainingPages: remaining, RemovedPages: count}, nil
}

func (a *App) RemoveSpecificPages(inputPath, pages string) (ProcessResult, error) {
	info, err := inspectPDF(inputPath)
	if err != nil {
		return ProcessResult{}, err
	}
	selection, count, err := parsePageSelection(pages, info.PageCount)
	if err != nil {
		return ProcessResult{}, err
	}

	base := strings.TrimSuffix(info.Name, filepath.Ext(info.Name))
	outputPath, err := savePDFDialog(a.ctx, "保存处理后的 PDF", filepath.Dir(inputPath), base+"_已删除指定页.pdf")
	if err != nil {
		return ProcessResult{}, err
	}
	if outputPath == "" {
		return ProcessResult{Cancelled: true}, nil
	}
	if filepath.Ext(outputPath) == "" {
		outputPath += ".pdf"
	}
	inputAbs, _ := filepath.Abs(inputPath)
	outputAbs, _ := filepath.Abs(outputPath)
	if inputAbs == outputAbs {
		return ProcessResult{}, errors.New("为保护原文件，请选择一个新的输出文件名")
	}

	remaining, err := removeSelectedPagesFile(inputPath, outputPath, selection, info.PageCount, count)
	if err != nil {
		return ProcessResult{}, err
	}
	return ProcessResult{
		InputPath: inputPath, OutputPath: outputPath, OriginalPages: info.PageCount,
		RemainingPages: remaining, RemovedPages: count,
	}, nil
}

func removeSelectedPagesFile(inputPath, outputPath, selection string, pageCount, removedCount int) (int, error) {
	if err := api.RemovePagesFile(inputPath, outputPath, strings.Split(selection, ","), nil); err != nil {
		return 0, fmt.Errorf("删除页面失败: %w", err)
	}
	remaining, err := api.PageCountFile(outputPath)
	if err != nil {
		return 0, fmt.Errorf("输出文件校验失败: %w", err)
	}
	expected := pageCount - removedCount
	if remaining != expected {
		return 0, fmt.Errorf("输出页数异常：期望 %d 页，实际 %d 页", expected, remaining)
	}
	return remaining, nil
}

func parsePageSelection(input string, pageCount int) (string, int, error) {
	normalized := strings.NewReplacer("，", ",", "、", ",", "；", ",", ";", ",", "–", "-", "—", "-").Replace(strings.TrimSpace(input))
	if normalized == "" {
		return "", 0, errors.New("请输入要删除的页码，例如 2,5,8-12")
	}
	parts := strings.FieldsFunc(normalized, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' })
	pages := map[int]struct{}{}
	for _, part := range parts {
		bounds := strings.Split(part, "-")
		if len(bounds) > 2 || bounds[0] == "" || (len(bounds) == 2 && bounds[1] == "") {
			return "", 0, fmt.Errorf("页码格式无效：%s", part)
		}
		start, err := strconv.Atoi(bounds[0])
		if err != nil {
			return "", 0, fmt.Errorf("页码格式无效：%s", part)
		}
		end := start
		if len(bounds) == 2 {
			end, err = strconv.Atoi(bounds[1])
			if err != nil || start > end {
				return "", 0, fmt.Errorf("页码范围无效：%s", part)
			}
		}
		if start < 1 || end > pageCount {
			return "", 0, fmt.Errorf("页码 %s 超出范围，当前文件共 %d 页", part, pageCount)
		}
		for page := start; page <= end; page++ {
			pages[page] = struct{}{}
		}
	}
	if len(pages) == 0 {
		return "", 0, errors.New("请输入要删除的页码")
	}
	if len(pages) >= pageCount {
		return "", 0, fmt.Errorf("不能删除全部 %d 页，至少需要保留 1 页", pageCount)
	}

	sorted := make([]int, 0, len(pages))
	for page := range pages {
		sorted = append(sorted, page)
	}
	sort.Ints(sorted)
	ranges := make([]string, 0)
	for i := 0; i < len(sorted); {
		start, end := sorted[i], sorted[i]
		for i+1 < len(sorted) && sorted[i+1] == end+1 {
			i++
			end = sorted[i]
		}
		if start == end {
			ranges = append(ranges, strconv.Itoa(start))
		} else {
			ranges = append(ranges, fmt.Sprintf("%d-%d", start, end))
		}
		i++
	}
	return strings.Join(ranges, ","), len(sorted), nil
}

func inspectPDF(path string) (PDFInfo, error) {
	if !strings.EqualFold(filepath.Ext(path), ".pdf") {
		return PDFInfo{}, errors.New("请选择 PDF 文件")
	}
	stat, err := os.Stat(path)
	if err != nil {
		return PDFInfo{}, fmt.Errorf("无法读取文件: %w", err)
	}
	pageCount, err := api.PageCountFile(path)
	if err != nil {
		return PDFInfo{}, fmt.Errorf("无法解析 PDF: %w", err)
	}
	return PDFInfo{Path: path, Name: filepath.Base(path), PageCount: pageCount, Size: stat.Size()}, nil
}

func lastPageSelection(pageCount, count int) string {
	return fmt.Sprintf("%d-%d", pageCount-count+1, pageCount)
}
