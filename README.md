# PDF 工作台

完全本地运行的桌面 PDF 工具。当前 MVP 支持删除末尾 N 页、按 `2,5,8-12` 格式删除指定页，以及检测并去除带 `/Artifact`、`/Subtype /Watermark` 标记的独立水印层。所有操作都会另存为新文件并校验输出。

去水印功能不会用白块覆盖页面，也不会修改已经合并进扫描图片的水印。扫描不到可安全删除的结构化水印时，应用会保持文件不变并给出提示。

## 技术栈

- Go + Wails v2
- Vanilla TypeScript + Vite
- pdfcpu

## 运行与构建

先安装 Wails CLI，然后运行开发模式：

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@latest
wails dev -compiler ./scripts/go-local
```

构建 macOS 应用：

```bash
./scripts/build-mac
```

网络受限时可为下载命令配置本地代理：

```bash
HTTP_PROXY=http://127.0.0.1:7890 HTTPS_PROXY=http://127.0.0.1:7890 ./scripts/build-mac
```

生成物位于 `build/bin/`。后续可继续增加 PDF 缩略图、更多水印类型和处理前后差异预览。
