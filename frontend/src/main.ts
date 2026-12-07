import './style.css';
import { RemoveLastPages, RemoveSpecificPages, RemoveWatermarks, ScanWatermarks, SelectPDF } from '../wailsjs/go/main/App';

type PDFInfo = { path: string; name: string; pageCount: number; size: number; cancelled: boolean };
type WatermarkScan = { inputPath: string; pageCount: number; watermarkCount: number; affectedPages: number };
type Mode = 'pages' | 'watermark';
type DeleteMode = 'last' | 'specific';

let selected: PDFInfo | null = null;
let mode: Mode = 'pages';
let latestScan: WatermarkScan | null = null;
let deleteMode: DeleteMode = 'last';

document.querySelector<HTMLDivElement>('#app')!.innerHTML = `
  <div class="shell">
    <aside class="sidebar">
      <div class="brand"><span class="brand-mark">P</span><span>PDF 工作台</span></div>
      <nav>
        <button id="pagesNav" class="nav-item active"><span>▦</span> 删除页面</button>
        <button id="watermarkNav" class="nav-item"><span>◇</span> 去除水印 <em>新</em></button>
      </nav>
      <div class="privacy"><span>●</span><div><strong>完全本地处理</strong><small>文件不会上传到网络</small></div></div>
    </aside>
    <main>
      <header>
        <div><p class="eyebrow">PDF TOOLS</p><h1 id="pageTitle">删除 PDF 页面</h1><p id="pageSubtitle">选择末尾页数或指定具体页码，然后导出一个新副本。</p></div>
        <span class="version">MVP 0.3</span>
      </header>
      <section class="workspace">
        <div id="emptyState" class="empty-state">
          <div class="file-icon"><span>PDF</span></div>
          <h2>选择一个 PDF 开始</h2>
          <p id="emptyHint">当前支持删除文档最后 N 页，原文件不会被覆盖。</p>
          <button id="selectButton" class="primary">选择 PDF 文件</button>
        </div>
        <div id="fileState" class="file-state hidden">
          <div class="file-card">
            <div class="file-badge">PDF</div>
            <div class="file-copy"><strong id="fileName"></strong><span id="fileMeta"></span><small id="filePath"></small></div>
            <button id="changeButton" class="ghost">更换文件</button>
          </div>

          <div id="pagesOperation">
            <div class="delete-mode-switch">
              <button id="lastModeButton" class="active">删除末尾页</button>
              <button id="specificModeButton">删除指定页</button>
            </div>
            <div class="operation-card">
              <div><span class="step">01</span><h2 id="deleteTitle">设置删除页数</h2><p id="deleteHint">页面将从文档末尾开始删除。</p></div>
              <div class="delete-controls">
                <div id="lastPageControls" class="counter">
                  <button id="minusButton" aria-label="减少">−</button>
                  <input id="countInput" type="number" min="1" value="4" />
                  <button id="plusButton" aria-label="增加">+</button><span>页</span>
                </div>
                <div id="specificPageControls" class="specific-pages hidden">
                  <input id="pageSelectionInput" type="text" placeholder="例如 2,5,8-12" spellcheck="false" />
                  <small id="selectionFeedback">使用逗号分隔，范围用短横线表示</small>
                </div>
              </div>
            </div>
            <div class="summary">
              <div><span>原始页数</span><strong id="originalPages">—</strong></div>
              <span class="arrow">→</span>
              <div><span>处理后</span><strong id="remainingPages">—</strong></div>
            </div>
            <button id="processButton" class="primary wide">删除并另存为新文件</button>
          </div>

          <div id="watermarkOperation" class="hidden">
            <div class="operation-card watermark-card">
              <div><span class="step">01</span><h2>检测结构化水印</h2><p>仅删除 PDF 中明确标记为 Watermark 的内容，不使用白块覆盖。</p></div>
              <button id="scanButton" class="ghost">重新检测</button>
            </div>
            <div id="scanPending" class="scan-state"><span class="spinner"></span>正在检测水印结构…</div>
            <div id="scanResult" class="summary hidden">
              <div><span>检测到水印</span><strong id="watermarkCount">—</strong></div>
              <span class="arrow">·</span>
              <div><span>涉及页面</span><strong id="affectedPages">—</strong></div>
            </div>
            <div id="unsupportedHint" class="notice hidden">未检测到可安全删除的结构化水印。若水印已合并进扫描图片，当前版本不会修改它。</div>
            <button id="watermarkButton" class="primary wide hidden">去除水印并另存为新文件</button>
          </div>
        </div>
      </section>
      <div id="toast" class="toast hidden"></div>
    </main>
  </div>`;

const $ = <T extends HTMLElement>(selector: string) => document.querySelector<T>(selector)!;
const emptyState = $('#emptyState');
const fileState = $('#fileState');
const countInput = $('#countInput') as HTMLInputElement;
const pageSelectionInput = $('#pageSelectionInput') as HTMLInputElement;
const processButton = $('#processButton') as HTMLButtonElement;
const watermarkButton = $('#watermarkButton') as HTMLButtonElement;
const scanButton = $('#scanButton') as HTMLButtonElement;

function formatBytes(bytes: number): string {
  return bytes < 1024 * 1024 ? `${(bytes / 1024).toFixed(1)} KB` : `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}

function showToast(message: string, kind: 'success' | 'error' = 'success') {
  const toast = $('#toast');
  toast.textContent = message.replace(/^Error:\s*/, '');
  toast.className = `toast ${kind}`;
  window.setTimeout(() => toast.classList.add('hidden'), 4800);
}

function updateSummary() {
  if (!selected) return;
  let count: number | null;
  if (deleteMode === 'last') {
    const max = Math.max(1, selected.pageCount - 1);
    count = Math.min(Math.max(1, Number(countInput.value) || 1), max);
    countInput.value = String(count);
    countInput.max = String(max);
  } else {
    count = specificPageCount(pageSelectionInput.value, selected.pageCount);
    const feedback = $('#selectionFeedback');
    feedback.textContent = count === null ? '请输入有效页码，且至少保留 1 页' : `将删除 ${count} 页`;
    feedback.classList.toggle('error-text', count === null && pageSelectionInput.value.trim() !== '');
  }
  $('#originalPages').textContent = String(selected.pageCount);
  $('#remainingPages').textContent = count === null ? '—' : String(selected.pageCount - count);
  processButton.disabled = count === null;
}

function specificPageCount(input: string, pageCount: number): number | null {
  const normalized = input.trim().replace(/[，、；;]/g, ',').replace(/[–—]/g, '-');
  if (!normalized) return null;
  const values = new Set<number>();
  const parts = normalized.split(/[\s,]+/).filter(Boolean);
  for (const part of parts) {
    if (!/^\d+(?:-\d+)?$/.test(part)) return null;
    const [start, rawEnd] = part.split('-').map(Number);
    const end = rawEnd ?? start;
    if (start < 1 || end < start || end > pageCount) return null;
    for (let page = start; page <= end; page++) values.add(page);
  }
  return values.size > 0 && values.size < pageCount ? values.size : null;
}

function renderDeleteMode() {
  const specific = deleteMode === 'specific';
  $('#lastModeButton').classList.toggle('active', !specific);
  $('#specificModeButton').classList.toggle('active', specific);
  $('#lastPageControls').classList.toggle('hidden', specific);
  $('#specificPageControls').classList.toggle('hidden', !specific);
  $('#deleteTitle').textContent = specific ? '输入要删除的页码' : '设置删除页数';
  $('#deleteHint').textContent = specific ? '支持单页和范围，可组合输入。' : '页面将从文档末尾开始删除。';
  processButton.textContent = specific ? '删除指定页并另存为新文件' : '删除并另存为新文件';
  updateSummary();
}

function renderMode() {
  const watermark = mode === 'watermark';
  $('#pagesNav').classList.toggle('active', !watermark);
  $('#watermarkNav').classList.toggle('active', watermark);
  $('#pagesOperation').classList.toggle('hidden', watermark);
  $('#watermarkOperation').classList.toggle('hidden', !watermark);
  $('#pageTitle').textContent = watermark ? '去除 PDF 水印' : '删除 PDF 页面';
  $('#pageSubtitle').textContent = watermark ? '检测可独立移除的水印层，并导出一个新副本。' : '选择末尾页数或指定具体页码，然后导出一个新副本。';
  $('#emptyHint').textContent = watermark
    ? '当前支持带 Watermark 标记的独立水印层，不会覆盖或重绘正文。'
    : '支持删除末尾 N 页或指定页码，原文件不会被覆盖。';
  if (selected && watermark) scanWatermarks();
}

async function choosePDF() {
  try {
    const result = await SelectPDF() as PDFInfo;
    if (result.cancelled) return;
    selected = result;
    latestScan = null;
    $('#fileName').textContent = result.name;
    $('#fileMeta').textContent = `${result.pageCount} 页 · ${formatBytes(result.size)}`;
    $('#filePath').textContent = result.path;
    countInput.value = String(Math.min(4, Math.max(1, result.pageCount - 1)));
    emptyState.classList.add('hidden');
    fileState.classList.remove('hidden');
    updateSummary();
    if (mode === 'watermark') await scanWatermarks();
  } catch (error) { showToast(String(error), 'error'); }
}

async function processPDF() {
  if (!selected) return;
  processButton.disabled = true;
  processButton.textContent = '正在处理…';
  try {
    const result = deleteMode === 'specific'
      ? await RemoveSpecificPages(selected.path, pageSelectionInput.value)
      : await RemoveLastPages(selected.path, Number(countInput.value));
    if (!result.cancelled) showToast(`处理完成：已删除 ${result.removedPages} 页，保留 ${result.remainingPages} 页`);
  } catch (error) { showToast(String(error), 'error'); }
  finally {
    processButton.disabled = false;
    processButton.textContent = deleteMode === 'specific' ? '删除指定页并另存为新文件' : '删除并另存为新文件';
    updateSummary();
  }
}

async function scanWatermarks() {
  if (!selected) return;
  scanButton.disabled = true;
  $('#scanPending').classList.remove('hidden');
  $('#scanResult').classList.add('hidden');
  $('#unsupportedHint').classList.add('hidden');
  watermarkButton.classList.add('hidden');
  try {
    latestScan = await ScanWatermarks(selected.path) as WatermarkScan;
    $('#scanPending').classList.add('hidden');
    if (latestScan.watermarkCount > 0) {
      $('#watermarkCount').textContent = String(latestScan.watermarkCount);
      $('#affectedPages').textContent = `${latestScan.affectedPages} / ${latestScan.pageCount}`;
      $('#scanResult').classList.remove('hidden');
      watermarkButton.classList.remove('hidden');
    } else {
      $('#unsupportedHint').classList.remove('hidden');
    }
  } catch (error) {
    $('#scanPending').classList.add('hidden');
    showToast(String(error), 'error');
  } finally { scanButton.disabled = false; }
}

async function removeWatermarks() {
  if (!selected || !latestScan?.watermarkCount) return;
  watermarkButton.disabled = true;
  watermarkButton.textContent = '正在安全移除…';
  try {
    const result = await RemoveWatermarks(selected.path);
    if (!result.cancelled) showToast(`处理完成：已从 ${result.affectedPages} 页移除 ${result.removedCount} 个水印`);
  } catch (error) { showToast(String(error), 'error'); }
  finally { watermarkButton.disabled = false; watermarkButton.textContent = '去除水印并另存为新文件'; }
}

$('#pagesNav').addEventListener('click', () => { mode = 'pages'; renderMode(); });
$('#watermarkNav').addEventListener('click', () => { mode = 'watermark'; renderMode(); });
$('#selectButton').addEventListener('click', choosePDF);
$('#changeButton').addEventListener('click', choosePDF);
$('#lastModeButton').addEventListener('click', () => { deleteMode = 'last'; renderDeleteMode(); });
$('#specificModeButton').addEventListener('click', () => { deleteMode = 'specific'; renderDeleteMode(); });
$('#minusButton').addEventListener('click', () => { countInput.stepDown(); updateSummary(); });
$('#plusButton').addEventListener('click', () => { countInput.stepUp(); updateSummary(); });
countInput.addEventListener('input', updateSummary);
pageSelectionInput.addEventListener('input', updateSummary);
processButton.addEventListener('click', processPDF);
scanButton.addEventListener('click', scanWatermarks);
watermarkButton.addEventListener('click', removeWatermarks);
