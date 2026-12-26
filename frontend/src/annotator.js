import { t } from './i18n/index.js';

const PRESET_COLORS = [
  '#ef4444', // Default Red
  '#f97316',
  '#eab308',
  '#22c55e',
  '#3b82f6',
  '#ffffff',
  '#111827',
];

const STROKE_WIDTHS = [2, 4, 7];
const TEXT_FONT_FAMILY = '"Microsoft YaHei", "PingFang SC", "Segoe UI", sans-serif';

/**
 * Mounts the fullscreen region selection & screenshot annotation overlay.
 * mode: 'screenshot' | 'record' | 'long-edit'
 */
export function mountOverlay({
  container,
  mode,
  snapshotUrl,
  snapshotInfo,
  onCancel,
  onSaveImage,
  onCopyImage,
  onCopyAndSaveImage,
  onStartLongCapture,
  onConfirmRecord,
  onToast,
}) {
  container.innerHTML = '';

  const isLongEdit = mode === 'long-edit';
  const isAnnotatable = mode === 'screenshot' || isLongEdit;

  const root = document.createElement('div');
  root.className = isLongEdit ? 'overlay-root long-edit-mode' : 'overlay-root';

  const canvas = document.createElement('canvas');
  canvas.className = isLongEdit ? 'overlay-canvas long-edit-canvas' : 'overlay-canvas';
  root.appendChild(canvas);

  const hint = document.createElement('div');
  hint.className = isLongEdit ? 'overlay-hint hidden' : 'overlay-hint';
  hint.textContent = mode === 'screenshot' ? t('overlay.hintScreenshot') : t('overlay.hintRecord');
  root.appendChild(hint);

  const toolbar = document.createElement('div');
  toolbar.className = isLongEdit
    ? 'overlay-toolbar pinned-bottom'
    : 'overlay-toolbar hidden';
  root.appendChild(toolbar);

  container.appendChild(root);

  const ctx = canvas.getContext('2d');
  const img = new Image();
  img.crossOrigin = 'anonymous';

  let dpr = window.devicePixelRatio || 1;
  let viewW = window.innerWidth;
  let viewH = window.innerHeight;

  function toCanvasPoint(clientX, clientY) {
    const r = canvas.getBoundingClientRect();
    return {
      x: clientX - r.left,
      y: clientY - r.top,
    };
  }

  // Selection rectangle in CSS coordinates
  let selection = null; // { x, y, w, h }
  let isSelecting = false;
  let dragStarted = false;
  let selectStart = null;
  let hoveredWindow = null; // { x, y, w, h } in CSS coordinates
  let snapCandidate = null;

  // Magnifier state (shown while hovering before selection or dragging selection)
  let pointerPos = null; // { x, y } in CSS coordinates
  let lastHexColor = '#FFFFFF';
  let srcCanvas = null;
  let srcCtx = null;

  function sampleHexAt(physX, physY) {
    if (!srcCtx || !img.naturalWidth) return '#000000';
    const px = Math.max(0, Math.min(img.naturalWidth - 1, Math.floor(physX)));
    const py = Math.max(0, Math.min(img.naturalHeight - 1, Math.floor(physY)));
    const d = srcCtx.getImageData(px, py, 1, 1).data;
    const toHex = (n) => n.toString(16).padStart(2, '0').toUpperCase();
    return `#${toHex(d[0])}${toHex(d[1])}${toHex(d[2])}`;
  }

  function drawMagnifier(c) {
    if (isLongEdit || !pointerPos || !img.complete || !img.naturalWidth) return;
    // Show magnifier when choosing a region (before selection is locked, or while actively dragging)
    if (selection && !isSelecting) return;

    const zoom = 5;
    const magW = 136;
    const magH = 96;
    const infoH = 60;
    const totalW = magW;
    const totalH = magH + infoH;

    // Position near cursor; flip automatically if near right/bottom screen edge
    let bx = pointerPos.x + 18;
    let by = pointerPos.y + 18;
    if (bx + totalW > viewW - 8) {
      bx = pointerPos.x - totalW - 18;
    }
    if (by + totalH > viewH - 8) {
      by = pointerPos.y - totalH - 18;
    }
    bx = Math.max(8, Math.min(viewW - totalW - 8, Math.round(bx)));
    by = Math.max(8, Math.min(viewH - totalH - 8, Math.round(by)));

    const scaleX = img.naturalWidth / viewW;
    const scaleY = img.naturalHeight / viewH;
    const physX = Math.round(pointerPos.x * scaleX);
    const physY = Math.round(pointerPos.y * scaleY);
    const screenX = physX + (snapshotInfo?.offsetX || 0);
    const screenY = physY + (snapshotInfo?.offsetY || 0);
    lastHexColor = sampleHexAt(physX, physY);

    const isDark = document.documentElement.getAttribute('data-theme') === 'dark';
    const panelBg = isDark ? 'rgba(15, 23, 42, 0.94)' : 'rgba(255, 255, 255, 0.96)';
    const panelBorder = isDark ? 'rgba(148, 163, 184, 0.5)' : 'rgba(148, 163, 184, 0.7)';
    const textMain = isDark ? '#f8fafc' : '#0f172a';
    const textMuted = isDark ? '#94a3b8' : '#64748b';

    c.save();

    // Soft drop shadow
    c.shadowColor = 'rgba(0, 0, 0, 0.28)';
    c.shadowBlur = 12;
    c.shadowOffsetY = 4;
    c.fillStyle = panelBg;
    c.fillRect(bx, by, totalW, totalH);
    c.shadowColor = 'transparent';

    // Zoomed pixel area
    const srcW = magW / zoom;
    const srcH = magH / zoom;
    const sx = physX - srcW / 2;
    const sy = physY - srcH / 2;

    c.save();
    c.beginPath();
    c.rect(bx, by, magW, magH);
    c.clip();
    c.fillStyle = isDark ? '#020617' : '#e2e8f0';
    c.fillRect(bx, by, magW, magH);
    c.imageSmoothingEnabled = false;
    c.drawImage(img, sx, sy, srcW, srcH, bx, by, magW, magH);

    // Subtle pixel grid + crisp green crosshair intersecting at center pixel
    const cx = bx + Math.floor(magW / 2) + 0.5;
    const cy = by + Math.floor(magH / 2) + 0.5;
    c.strokeStyle = '#22c55e';
    c.lineWidth = 1.5;
    c.beginPath();
    c.moveTo(bx, cy);
    c.lineTo(bx + magW, cy);
    c.moveTo(cx, by);
    c.lineTo(cx, by + magH);
    c.stroke();

    // Tiny center pixel box
    c.strokeStyle = '#16a34a';
    c.lineWidth = 1;
    c.strokeRect(cx - zoom / 2, cy - zoom / 2, zoom, zoom);
    c.restore();

    // Divider between magnifier and info
    c.strokeStyle = panelBorder;
    c.lineWidth = 1;
    c.beginPath();
    c.moveTo(bx, by + magH + 0.5);
    c.lineTo(bx + totalW, by + magH + 0.5);
    c.stroke();

    // Info text: Coordinates, HEX Color + swatch, Copy hint
    const infoTop = by + magH;
    c.font = '11px ui-monospace, Consolas, "Microsoft YaHei", sans-serif';
    c.textBaseline = 'top';

    c.fillStyle = textMuted;
    c.fillText(t('overlay.magPos'), bx + 8, infoTop + 7);
    c.fillStyle = textMain;
    c.fillText(`${screenX}, ${screenY}`, bx + 44, infoTop + 7);

    c.fillStyle = textMuted;
    c.fillText(t('overlay.magColor'), bx + 8, infoTop + 24);
    // Color swatch square
    c.fillStyle = lastHexColor;
    c.fillRect(bx + 44, infoTop + 25, 10, 10);
    c.strokeStyle = panelBorder;
    c.strokeRect(bx + 44, infoTop + 25, 10, 10);
    c.fillStyle = textMain;
    c.fillText(lastHexColor, bx + 58, infoTop + 24);

    c.fillStyle = textMuted;
    c.font = '10px "Microsoft YaHei", sans-serif';
    c.fillText(t('overlay.magCopyHint'), bx + 8, infoTop + 42);

    // Outer border
    c.strokeStyle = panelBorder;
    c.lineWidth = 1;
    c.strokeRect(bx + 0.5, by + 0.5, totalW - 1, totalH - 1);

    c.restore();
  }

  function findSnappedWindowAt(cssX, cssY) {
    const wins = snapshotInfo?.windows;
    if (!wins || wins.length === 0 || !img.naturalWidth || !viewW || !viewH) {
      return null;
    }
    const scaleX = img.naturalWidth / viewW;
    const scaleY = img.naturalHeight / viewH;
    const ox = snapshotInfo.offsetX || 0;
    const oy = snapshotInfo.offsetY || 0;
    const physX = cssX * scaleX + ox;
    const physY = cssY * scaleY + oy;

    for (const w of wins) {
      if (physX >= w.x && physX <= w.x + w.w && physY >= w.y && physY <= w.y + w.h) {
        return {
          x: (w.x - ox) / scaleX,
          y: (w.y - oy) / scaleY,
          w: w.w / scaleX,
          h: w.h / scaleY,
        };
      }
    }
    return null;
  }

  // Annotation state (screenshot mode)
  let activeTool = 'rect'; // 'rect' | 'arrow' | 'text'
  let activeColor = '#ef4444'; // Default Red
  let rectWidth = 4;
  let arrowWidth = 7;
  let activeFontSize = 24;

  function getActiveWidth() {
    return activeTool === 'arrow' ? arrowWidth : rectWidth;
  }

  function setActiveWidth(w) {
    if (activeTool === 'arrow') arrowWidth = w;
    else rectWidth = w;
  }

  // Shapes:
  // { type: 'rect'|'arrow', x1, y1, x2, y2, color, width }
  // { type: 'text', x, y, text, color, fontSize }
  let shapes = [];
  let draftShape = null;

  // Text selection / move / resize state
  let selectedTextIndex = -1;
  let draggingText = null; // { index, offsetX, offsetY }
  let resizingText = null; // { index, startX, startY, startFontSize }
  let activeTextEditor = null; // { textarea, x, y, editIndex }

  function resizeCanvas() {
    dpr = window.devicePixelRatio || 1;
    if (isLongEdit && img.naturalWidth > 0) {
      const maxCssW = Math.max(240, window.innerWidth - 64);
      const naturalCssW = img.naturalWidth / dpr;
      viewW = Math.round(Math.min(maxCssW, naturalCssW));
      viewH = Math.round((img.naturalHeight / img.naturalWidth) * viewW);
      // Cap backing store height to browser canvas limit (~16384px)
      const safeDpr = Math.min(dpr, 16000 / Math.max(1, viewH));
      dpr = Math.max(1, safeDpr);
      canvas.width = Math.round(viewW * dpr);
      canvas.height = Math.round(viewH * dpr);
      canvas.style.width = `${viewW}px`;
      canvas.style.height = `${viewH}px`;
      selection = { x: 0, y: 0, w: viewW, h: viewH };
      buildToolbar();
      render();
      return;
    }

    viewW = window.innerWidth;
    viewH = window.innerHeight;
    canvas.width = Math.round(viewW * dpr);
    canvas.height = Math.round(viewH * dpr);
    canvas.style.width = `${viewW}px`;
    canvas.style.height = `${viewH}px`;
    render();
  }

  // Tapered arrow: narrow tail -> wider shaft near arrowhead -> crisp triangular head
  function drawTaperedArrow(c, x1, y1, x2, y2, color, width) {
    const dx = x2 - x1;
    const dy = y2 - y1;
    const len = Math.hypot(dx, dy);
    if (len < 3) return;

    const ux = dx / len;
    const uy = dy / len;
    const px = -uy; // perpendicular unit vector
    const py = ux;

    const headLen = Math.min(len * 0.55, Math.max(14, width * 4.4));
    const headHalf = Math.max(8, width * 2.5);
    const neckHalf = Math.max(3.2, width * 1.15);
    const tailHalf = Math.max(0.8, width * 0.22);

    const neckX = x2 - ux * headLen;
    const neckY = y2 - uy * headLen;

    c.save();
    c.fillStyle = color;
    c.beginPath();
    // Tail left -> Neck left -> Head left wing -> Tip -> Head right wing -> Neck right -> Tail right
    c.moveTo(x1 + px * tailHalf, y1 + py * tailHalf);
    c.lineTo(neckX + px * neckHalf, neckY + py * neckHalf);
    c.lineTo(neckX + px * headHalf, neckY + py * headHalf);
    c.lineTo(x2, y2);
    c.lineTo(neckX - px * headHalf, neckY - py * headHalf);
    c.lineTo(neckX - px * neckHalf, neckY - py * neckHalf);
    c.lineTo(x1 - px * tailHalf, y1 - py * tailHalf);
    c.closePath();
    c.fill();
    c.restore();
  }

  function drawRectShape(c, x1, y1, x2, y2, color, width) {
    const rx = Math.min(x1, x2);
    const ry = Math.min(y1, y2);
    const rw = Math.abs(x2 - x1);
    const rh = Math.abs(y2 - y1);
    c.save();
    c.strokeStyle = color;
    c.lineWidth = width;
    c.lineJoin = 'miter';
    c.strokeRect(rx, ry, rw, rh);
    c.restore();
  }

  function measureTextBox(c, s) {
    c.save();
    c.font = `600 ${s.fontSize}px ${TEXT_FONT_FAMILY}`;
    const lines = (s.text || '').split('\n');
    const lineHeight = Math.round(s.fontSize * 1.28);
    let maxW = 24;
    for (const line of lines) {
      const m = c.measureText(line);
      if (m.width > maxW) maxW = m.width;
    }
    const totalH = Math.max(lineHeight, lines.length * lineHeight);
    c.restore();
    return {
      x: s.x,
      y: s.y,
      w: Math.ceil(maxW) + 8,
      h: Math.ceil(totalH) + 6,
      lineHeight,
      lines,
    };
  }

  function drawTextShape(c, s, isSelected) {
    const box = measureTextBox(c, s);
    c.save();
    c.font = `600 ${s.fontSize}px ${TEXT_FONT_FAMILY}`;
    c.fillStyle = s.color;
    c.textBaseline = 'top';
    c.shadowColor = 'rgba(0, 0, 0, 0.35)';
    c.shadowBlur = 2;
    for (let i = 0; i < box.lines.length; i++) {
      c.fillText(box.lines[i], s.x + 4, s.y + 3 + i * box.lineHeight);
    }
    c.restore();

    if (isSelected) {
      c.save();
      c.strokeStyle = '#60a5fa';
      c.lineWidth = 1.5;
      c.setLineDash([4, 3]);
      c.strokeRect(box.x, box.y, box.w, box.h);
      c.setLineDash([]);

      // Bottom-right resize handle
      const hs = 9;
      c.fillStyle = '#3b82f6';
      c.strokeStyle = '#ffffff';
      c.lineWidth = 1.5;
      c.fillRect(box.x + box.w - hs / 2, box.y + box.h - hs / 2, hs, hs);
      c.strokeRect(box.x + box.w - hs / 2, box.y + box.h - hs / 2, hs, hs);
      c.restore();
    }
  }

  function drawShape(c, s, idx, showSelection) {
    if (s.type === 'arrow') {
      drawTaperedArrow(c, s.x1, s.y1, s.x2, s.y2, s.color, s.width);
    } else if (s.type === 'text') {
      drawTextShape(c, s, showSelection && idx === selectedTextIndex);
    } else {
      drawRectShape(c, s.x1, s.y1, s.x2, s.y2, s.color, s.width);
    }
  }

  function hitTestText(px, py) {
    for (let i = shapes.length - 1; i >= 0; i--) {
      const s = shapes[i];
      if (s.type !== 'text') continue;
      const box = measureTextBox(ctx, s);
      // Check resize handle first
      const hx = box.x + box.w;
      const hy = box.y + box.h;
      if (Math.abs(px - hx) <= 9 && Math.abs(py - hy) <= 9) {
        return { index: i, part: 'resize', box };
      }
      if (px >= box.x && px <= box.x + box.w && py >= box.y && py <= box.y + box.h) {
        return { index: i, part: 'move', box };
      }
    }
    return null;
  }

  function commitActiveTextEditor() {
    if (!activeTextEditor) return;
    const { textarea, x, y, editIndex } = activeTextEditor;
    const val = textarea.value.trim();
    textarea.remove();
    activeTextEditor = null;

    if (val) {
      if (editIndex >= 0 && shapes[editIndex]) {
        shapes[editIndex].text = val;
        shapes[editIndex].color = activeColor;
        shapes[editIndex].fontSize = activeFontSize;
        selectedTextIndex = editIndex;
      } else {
        shapes.push({
          type: 'text',
          x,
          y,
          text: val,
          color: activeColor,
          fontSize: activeFontSize,
        });
        selectedTextIndex = shapes.length - 1;
      }
    } else if (editIndex >= 0 && shapes[editIndex]) {
      shapes.splice(editIndex, 1);
      selectedTextIndex = -1;
    }
    buildToolbar();
    positionToolbar();
    render();
  }

  function openTextEditor(x, y, editIndex = -1) {
    commitActiveTextEditor();

    let initText = '';
    if (editIndex >= 0 && shapes[editIndex]) {
      initText = shapes[editIndex].text;
      activeColor = shapes[editIndex].color;
      activeFontSize = shapes[editIndex].fontSize;
      x = shapes[editIndex].x;
      y = shapes[editIndex].y;
    }

    const ta = document.createElement('textarea');
    ta.className = 'overlay-text-input';
    ta.placeholder = t('overlay.textPlaceholder');
    ta.value = initText;
    const cRect = canvas.getBoundingClientRect();
    ta.style.left = `${Math.round(cRect.left + x)}px`;
    ta.style.top = `${Math.round(cRect.top + y)}px`;
    ta.style.color = activeColor;
    ta.style.fontSize = `${activeFontSize}px`;
    ta.style.fontFamily = TEXT_FONT_FAMILY;

    const autoSize = () => {
      ta.style.width = 'auto';
      ta.style.height = 'auto';
      ta.style.width = `${Math.max(120, Math.min(viewW - x - 16, ta.scrollWidth + 16))}px`;
      ta.style.height = `${Math.max(activeFontSize * 1.5, ta.scrollHeight + 4)}px`;
    };

    const openedAt = performance.now();
    ta.addEventListener('mousedown', (e) => e.stopPropagation());
    ta.addEventListener('input', autoSize);
    ta.addEventListener('keydown', (e) => {
      e.stopPropagation();
      if (e.key === 'Escape') {
        ta.remove();
        activeTextEditor = null;
        render();
      } else if (e.key === 'Enter' && !e.shiftKey) {
        e.preventDefault();
        commitActiveTextEditor();
      }
    });
    ta.addEventListener('blur', () => {
      // Ignore immediate blur caused by the originating canvas mousedown/mouseup cycle
      if (performance.now() - openedAt < 250) {
        requestAnimationFrame(() => {
          if (activeTextEditor && activeTextEditor.textarea === ta) {
            ta.focus();
          }
        });
        return;
      }
      setTimeout(() => {
        if (activeTextEditor && activeTextEditor.textarea === ta) {
          if (toolbar.contains(document.activeElement)) return;
          commitActiveTextEditor();
        }
      }, 120);
    });

    root.appendChild(ta);
    activeTextEditor = { textarea: ta, x, y, editIndex };
    autoSize();
    requestAnimationFrame(() => {
      ta.focus();
      if (initText) {
        ta.selectionStart = ta.selectionEnd = ta.value.length;
      }
    });
    render();
  }

  function render() {
    ctx.save();
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, viewW, viewH);

    if (img.complete && img.naturalWidth > 0) {
      ctx.drawImage(img, 0, 0, viewW, viewH);
    }

    ctx.fillStyle = 'rgba(0, 0, 0, 0.45)';
    const activeRect = selection || hoveredWindow;
    if (!activeRect) {
      ctx.fillRect(0, 0, viewW, viewH);
    } else {
      const { x, y, w, h } = activeRect;
      ctx.fillRect(0, 0, viewW, y);
      ctx.fillRect(0, y + h, viewW, viewH - (y + h));
      ctx.fillRect(0, y, x, h);
      ctx.fillRect(x + w, y, viewW - (x + w), h);

      if (selection) {
        ctx.save();
        ctx.beginPath();
        ctx.rect(x, y, w, h);
        ctx.clip();
        for (let i = 0; i < shapes.length; i++) {
          if (activeTextEditor && activeTextEditor.editIndex === i) continue;
          drawShape(ctx, shapes[i], i, true);
        }
        if (draftShape) {
          drawShape(ctx, draftShape, -1, false);
        }
        ctx.restore();
      }

      ctx.strokeStyle = selection
        ? (mode === 'record' ? '#ef4444' : '#3b82f6')
        : (mode === 'record' ? '#f87171' : '#38bdf8');
      ctx.lineWidth = selection ? 2 : 2.5;
      ctx.strokeRect(x, y, w, h);

      const phys = getPhysicalRect(activeRect);
      const label = `${phys.w} × ${phys.h}`;
      ctx.font = '12px ui-monospace, Consolas, monospace';
      const tw = ctx.measureText(label).width + 12;
      const bx = x;
      const by = y >= 28 ? y - 24 : y + 6;
      ctx.fillStyle = 'rgba(15, 23, 42, 0.88)';
      ctx.fillRect(bx, by, tw, 20);
      ctx.fillStyle = '#f8fafc';
      ctx.fillText(label, bx + 6, by + 14);
    }

    drawMagnifier(ctx);

    ctx.restore();
  }

  function getPhysicalRect(r) {
    if (!r || !img.naturalWidth) {
      return { x: 0, y: 0, w: 0, h: 0 };
    }
    const scaleX = img.naturalWidth / viewW;
    const scaleY = img.naturalHeight / viewH;
    const physX = Math.round(r.x * scaleX) + (snapshotInfo.offsetX || 0);
    const physY = Math.round(r.y * scaleY) + (snapshotInfo.offsetY || 0);
    const physW = Math.max(16, Math.round(r.w * scaleX));
    const physH = Math.max(16, Math.round(r.h * scaleY));
    return { x: physX, y: physY, w: physW, h: physH };
  }

  function getPhysicalSelection() {
    return getPhysicalRect(selection);
  }

  function positionToolbar() {
    if (isLongEdit) {
      toolbar.classList.remove('hidden');
      return;
    }
    if (!selection) {
      toolbar.classList.add('hidden');
      return;
    }
    toolbar.classList.remove('hidden');
    const tbRect = toolbar.getBoundingClientRect();
    let left = selection.x + selection.w - tbRect.width;
    if (left < 10) left = 10;
    if (left + tbRect.width > viewW - 10) left = viewW - tbRect.width - 10;

    let top = selection.y + selection.h + 10;
    if (top + tbRect.height > viewH - 10) {
      top = selection.y - tbRect.height - 10;
    }
    if (top < 10) {
      top = 10;
    }

    toolbar.style.left = `${Math.round(left)}px`;
    toolbar.style.top = `${Math.round(top)}px`;
  }

  function renderExportBlob() {
    commitActiveTextEditor();
    return new Promise((resolve, reject) => {
      if (!selection || !img.naturalWidth) {
        reject(new Error('No selection'));
        return;
      }
      const scaleX = img.naturalWidth / viewW;
      const scaleY = img.naturalHeight / viewH;
      const avgScale = (scaleX + scaleY) / 2;
      const sx = Math.round(selection.x * scaleX);
      const sy = Math.round(selection.y * scaleY);
      const sw = Math.max(1, Math.round(selection.w * scaleX));
      const sh = Math.max(1, Math.round(selection.h * scaleY));

      const out = document.createElement('canvas');
      out.width = sw;
      out.height = sh;
      const octx = out.getContext('2d');
      octx.drawImage(img, sx, sy, sw, sh, 0, 0, sw, sh);

      for (const s of shapes) {
        if (s.type === 'text') {
          const scaledText = {
            type: 'text',
            x: (s.x - selection.x) * scaleX,
            y: (s.y - selection.y) * scaleY,
            text: s.text,
            color: s.color,
            fontSize: s.fontSize * avgScale,
          };
          drawTextShape(octx, scaledText, false);
        } else {
          const scaled = {
            type: s.type,
            x1: (s.x1 - selection.x) * scaleX,
            y1: (s.y1 - selection.y) * scaleY,
            x2: (s.x2 - selection.x) * scaleX,
            y2: (s.y2 - selection.y) * scaleY,
            color: s.color,
            width: s.width * avgScale,
          };
          drawShape(octx, scaled, -1, false);
        }
      }

      out.toBlob((blob) => {
        if (blob) resolve(blob);
        else reject(new Error('Failed to export PNG'));
      }, 'image/png');
    });
  }

  function applyColorChange(newColor) {
    activeColor = newColor;
    if (activeTextEditor) {
      activeTextEditor.textarea.style.color = newColor;
      activeTextEditor.textarea.focus();
    } else if (selectedTextIndex >= 0 && shapes[selectedTextIndex]?.type === 'text') {
      shapes[selectedTextIndex].color = newColor;
      render();
    }
  }

  function applyFontSizeChange(delta) {
    activeFontSize = Math.max(12, Math.min(96, activeFontSize + delta));
    if (activeTextEditor) {
      activeTextEditor.textarea.style.fontSize = `${activeFontSize}px`;
      activeTextEditor.textarea.focus();
    } else if (selectedTextIndex >= 0 && shapes[selectedTextIndex]?.type === 'text') {
      shapes[selectedTextIndex].fontSize = activeFontSize;
      render();
    }
    buildToolbar();
    positionToolbar();
  }

  function buildToolbar() {
    toolbar.innerHTML = '';

    if (mode === 'record') {
      const startBtn = document.createElement('button');
      startBtn.className = 'tool-btn danger';
      startBtn.textContent = `● ${t('overlay.startRecord')}`;
      startBtn.onclick = () => {
        const phys = getPhysicalSelection();
        cleanup();
        onConfirmRecord(phys);
      };

      const reselectBtn = document.createElement('button');
      reselectBtn.className = 'tool-btn';
      reselectBtn.textContent = t('overlay.reselect');
      reselectBtn.onclick = () => {
        selection = null;
        toolbar.classList.add('hidden');
        hint.classList.remove('hidden');
        render();
      };

      const cancelBtn = document.createElement('button');
      cancelBtn.className = 'tool-btn';
      cancelBtn.textContent = t('overlay.cancel');
      cancelBtn.onclick = () => {
        cleanup();
        onCancel();
      };

      toolbar.append(startBtn, reselectBtn, cancelBtn);
      return;
    }

    // Screenshot annotation toolbar
    const rectBtn = document.createElement('button');
    rectBtn.className = `tool-btn ${activeTool === 'rect' ? 'active' : ''}`;
    rectBtn.textContent = `▢ ${t('overlay.toolRect')}`;
    rectBtn.onclick = () => {
      commitActiveTextEditor();
      activeTool = 'rect';
      selectedTextIndex = -1;
      buildToolbar();
      positionToolbar();
      render();
    };

    const arrowBtn = document.createElement('button');
    arrowBtn.className = `tool-btn ${activeTool === 'arrow' ? 'active' : ''}`;
    arrowBtn.textContent = `↗ ${t('overlay.toolArrow')}`;
    arrowBtn.onclick = () => {
      commitActiveTextEditor();
      activeTool = 'arrow';
      selectedTextIndex = -1;
      buildToolbar();
      positionToolbar();
      render();
    };

    const textBtn = document.createElement('button');
    textBtn.className = `tool-btn ${activeTool === 'text' ? 'active' : ''}`;
    textBtn.textContent = `T ${t('overlay.toolText')}`;
    textBtn.onclick = () => {
      activeTool = 'text';
      buildToolbar();
      positionToolbar();
      render();
    };

    const div1 = document.createElement('div');
    div1.className = 'tool-divider';

    const swatches = document.createElement('div');
    swatches.className = 'color-swatches';
    for (const c of PRESET_COLORS) {
      const dot = document.createElement('button');
      dot.className = `color-dot ${activeColor.toLowerCase() === c ? 'active' : ''}`;
      dot.style.background = c;
      dot.title = c;
      dot.onclick = () => {
        applyColorChange(c);
        buildToolbar();
        positionToolbar();
      };
      swatches.appendChild(dot);
    }

    const nativeColor = document.createElement('input');
    nativeColor.type = 'color';
    nativeColor.className = 'color-picker-native';
    nativeColor.value = activeColor;
    nativeColor.title = t('overlay.color');
    nativeColor.oninput = (e) => applyColorChange(e.target.value);
    nativeColor.onchange = (e) => {
      applyColorChange(e.target.value);
      buildToolbar();
      positionToolbar();
    };
    swatches.appendChild(nativeColor);

    const div2 = document.createElement('div');
    div2.className = 'tool-divider';

    // Show font size controls when Text tool is active or a text item is selected; otherwise stroke width
    const sizeControlWrap = document.createElement('div');
    sizeControlWrap.className = 'stroke-group';
    const showFontControls = activeTool === 'text' || selectedTextIndex >= 0;

    if (showFontControls) {
      const decBtn = document.createElement('button');
      decBtn.className = 'tool-btn';
      decBtn.textContent = 'A-';
      decBtn.title = t('overlay.fontSize');
      decBtn.onclick = () => applyFontSizeChange(-4);

      const szLabel = document.createElement('span');
      szLabel.className = 'font-size-label';
      szLabel.textContent = `${activeFontSize}`;

      const incBtn = document.createElement('button');
      incBtn.className = 'tool-btn';
      incBtn.textContent = 'A+';
      incBtn.title = t('overlay.fontSize');
      incBtn.onclick = () => applyFontSizeChange(4);

      sizeControlWrap.append(decBtn, szLabel, incBtn);
    } else {
      const curW = getActiveWidth();
      for (const w of STROKE_WIDTHS) {
        const sb = document.createElement('button');
        sb.className = `stroke-btn ${curW === w ? 'active' : ''}`;
        sb.title = `${t('overlay.stroke')} ${w}px`;
        const sdot = document.createElement('span');
        sdot.className = 'stroke-dot';
        const sz = w + 4;
        sdot.style.width = `${sz}px`;
        sdot.style.height = `${sz}px`;
        sb.appendChild(sdot);
        sb.onclick = () => {
          setActiveWidth(w);
          buildToolbar();
          positionToolbar();
        };
        sizeControlWrap.appendChild(sb);
      }
    }

    const div3 = document.createElement('div');
    div3.className = 'tool-divider';

    const undoBtn = document.createElement('button');
    undoBtn.className = 'tool-btn';
    undoBtn.textContent = `↩ ${t('overlay.undo')}`;
    undoBtn.onclick = () => {
      commitActiveTextEditor();
      shapes.pop();
      if (selectedTextIndex >= shapes.length) selectedTextIndex = -1;
      render();
    };

    const clearBtn = document.createElement('button');
    clearBtn.className = 'tool-btn';
    clearBtn.textContent = t('overlay.clear');
    clearBtn.onclick = () => {
      commitActiveTextEditor();
      shapes = [];
      selectedTextIndex = -1;
      render();
    };

    const div4 = document.createElement('div');
    div4.className = 'tool-divider';

    const copyBtn = document.createElement('button');
    copyBtn.className = 'tool-btn';
    copyBtn.textContent = t('overlay.copy');
    copyBtn.onclick = async () => {
      const blob = await renderExportBlob();
      cleanup();
      onCopyImage(blob);
    };

    const saveBtn = document.createElement('button');
    saveBtn.className = 'tool-btn';
    saveBtn.textContent = t('overlay.save');
    saveBtn.onclick = async () => {
      const blob = await renderExportBlob();
      cleanup();
      onSaveImage(blob);
    };

    const copySaveBtn = document.createElement('button');
    copySaveBtn.className = 'tool-btn primary';
    copySaveBtn.textContent = t('overlay.copyAndSave');
    copySaveBtn.onclick = async () => {
      const blob = await renderExportBlob();
      cleanup();
      onCopyAndSaveImage(blob);
    };

    const longBtn = document.createElement('button');
    longBtn.className = 'tool-btn';
    longBtn.textContent = `📜 ${t('overlay.longCapture')}`;
    longBtn.onclick = () => {
      const phys = getPhysicalSelection();
      cleanup();
      onStartLongCapture(phys);
    };

    const cancelBtn = document.createElement('button');
    cancelBtn.className = 'tool-btn';
    cancelBtn.textContent = t('overlay.cancel');
    cancelBtn.onclick = () => {
      cleanup();
      onCancel();
    };

    toolbar.append(
      rectBtn,
      arrowBtn,
      textBtn,
      div1,
      swatches,
      div2,
      sizeControlWrap,
      div3,
      undoBtn,
      clearBtn,
      div4
    );
    if (!isLongEdit && onStartLongCapture) {
      toolbar.append(longBtn);
    }
    toolbar.append(copyBtn, saveBtn, copySaveBtn, cancelBtn);
  }

  function isInsideSelection(px, py) {
    if (!selection) return false;
    return (
      px >= selection.x &&
      px <= selection.x + selection.w &&
      py >= selection.y &&
      py <= selection.y + selection.h
    );
  }

  function onMouseDown(e) {
    if (e.button !== 0) return;
    const { x, y } = toCanvasPoint(e.clientX, e.clientY);

    if (!selection) {
      isSelecting = true;
      dragStarted = false;
      selectStart = { x, y };
      snapCandidate = hoveredWindow || findSnappedWindowAt(x, y);
      return;
    }

    if (!isAnnotatable || !isInsideSelection(x, y)) return;

    // First check if user clicked an existing text box (to move or resize it)
    const hit = hitTestText(x, y);
    if (hit) {
      commitActiveTextEditor();
      selectedTextIndex = hit.index;
      const item = shapes[hit.index];
      activeColor = item.color;
      activeFontSize = item.fontSize;
      buildToolbar();
      positionToolbar();

      if (hit.part === 'resize') {
        resizingText = {
          index: hit.index,
          startX: x,
          startY: y,
          startFontSize: item.fontSize,
        };
      } else {
        draggingText = {
          index: hit.index,
          offsetX: x - item.x,
          offsetY: y - item.y,
        };
      }
      render();
      return;
    }

    // Clicked empty area inside selection
    if (activeTool === 'text') {
      e.preventDefault();
      if (activeTextEditor) {
        commitActiveTextEditor();
        return;
      }
      openTextEditor(x, y, -1);
      return;
    }

    selectedTextIndex = -1;
    buildToolbar();
    positionToolbar();

    draftShape = {
      type: activeTool,
      x1: x,
      y1: y,
      x2: x,
      y2: y,
      color: activeColor,
      width: getActiveWidth(),
    };
    render();
  }

  function onDblClick(e) {
    if (!isAnnotatable || !selection) return;
    const { x, y } = toCanvasPoint(e.clientX, e.clientY);
    const hit = hitTestText(x, y);
    if (hit && hit.part === 'move') {
      openTextEditor(shapes[hit.index].x, shapes[hit.index].y, hit.index);
    }
  }

  function onMouseMove(e) {
    const { x, y } = toCanvasPoint(e.clientX, e.clientY);
    pointerPos = { x, y };

    if (isSelecting && selectStart) {
      if (!dragStarted && Math.hypot(x - selectStart.x, y - selectStart.y) >= 8) {
        dragStarted = true;
        hoveredWindow = null;
        hint.classList.add('hidden');
      }
      if (dragStarted) {
        selection = {
          x: Math.min(selectStart.x, x),
          y: Math.min(selectStart.y, y),
          w: Math.abs(x - selectStart.x),
          h: Math.abs(y - selectStart.y),
        };
      }
      render();
      return;
    }

    if (!selection) {
      hoveredWindow = findSnappedWindowAt(x, y);
      render();
      return;
    }

    if (draggingText) {
      const item = shapes[draggingText.index];
      if (item && selection) {
        item.x = Math.max(selection.x, Math.min(selection.x + selection.w - 20, x - draggingText.offsetX));
        item.y = Math.max(selection.y, Math.min(selection.y + selection.h - 20, y - draggingText.offsetY));
        render();
      }
      return;
    }

    if (resizingText) {
      const item = shapes[resizingText.index];
      if (item) {
        const delta = Math.round(((x - resizingText.startX) + (y - resizingText.startY)) * 0.35);
        const nextSize = Math.max(12, Math.min(96, resizingText.startFontSize + delta));
        item.fontSize = nextSize;
        activeFontSize = nextSize;
        const szLabel = toolbar.querySelector('.font-size-label');
        if (szLabel) szLabel.textContent = `${nextSize}`;
        render();
      }
      return;
    }

    if (draftShape) {
      draftShape.x2 = Math.max(selection.x, Math.min(selection.x + selection.w, x));
      draftShape.y2 = Math.max(selection.y, Math.min(selection.y + selection.h, y));
      render();
      return;
    }

    // Update hover cursor over text items
    if (isAnnotatable && selection && isInsideSelection(x, y)) {
      const hit = hitTestText(x, y);
      if (hit) {
        canvas.style.cursor = hit.part === 'resize' ? 'nwse-resize' : 'move';
      } else {
        canvas.style.cursor = activeTool === 'text' ? 'text' : 'crosshair';
      }
    } else {
      canvas.style.cursor = 'crosshair';
    }
  }

  function onMouseUp() {
    if (isSelecting) {
      isSelecting = false;
      if (!dragStarted && snapCandidate) {
        // Single click snaps to the highlighted window
        selection = { ...snapCandidate };
        hoveredWindow = null;
        snapCandidate = null;
        hint.classList.add('hidden');
        buildToolbar();
        positionToolbar();
      } else if (!selection || selection.w < 12 || selection.h < 12) {
        selection = null;
        hint.classList.remove('hidden');
        toolbar.classList.add('hidden');
      } else {
        hoveredWindow = null;
        snapCandidate = null;
        buildToolbar();
        positionToolbar();
      }
      dragStarted = false;
      render();
      return;
    }

    if (draggingText) {
      draggingText = null;
      return;
    }

    if (resizingText) {
      resizingText = null;
      return;
    }

    if (draftShape) {
      const dist = Math.hypot(draftShape.x2 - draftShape.x1, draftShape.y2 - draftShape.y1);
      if (dist >= 4) {
        shapes.push(draftShape);
      }
      draftShape = null;
      render();
    }
  }

  function onKeyDown(e) {
    if (activeTextEditor) return;
    if (e.key === 'Escape') {
      cleanup();
      onCancel();
    } else if (
      !isLongEdit &&
      (!selection || isSelecting) &&
      e.key.toLowerCase() === 'c'
    ) {
      if (navigator.clipboard && lastHexColor) {
        navigator.clipboard.writeText(lastHexColor).catch(() => {});
        onToast?.(`${t('overlay.magCopied')}${lastHexColor}`);
      }
    } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'z') {
      if (shapes.length > 0) {
        shapes.pop();
        if (selectedTextIndex >= shapes.length) selectedTextIndex = -1;
        render();
      }
    } else if ((e.key === 'Delete' || e.key === 'Backspace') && selectedTextIndex >= 0) {
      shapes.splice(selectedTextIndex, 1);
      selectedTextIndex = -1;
      buildToolbar();
      positionToolbar();
      render();
    }
  }

  canvas.addEventListener('mousedown', onMouseDown);
  canvas.addEventListener('dblclick', onDblClick);
  window.addEventListener('mousemove', onMouseMove);
  window.addEventListener('mouseup', onMouseUp);
  window.addEventListener('keydown', onKeyDown);
  window.addEventListener('resize', resizeCanvas);

  function cleanup() {
    if (activeTextEditor) {
      activeTextEditor.textarea.remove();
      activeTextEditor = null;
    }
    canvas.removeEventListener('mousedown', onMouseDown);
    canvas.removeEventListener('dblclick', onDblClick);
    window.removeEventListener('mousemove', onMouseMove);
    window.removeEventListener('mouseup', onMouseUp);
    window.removeEventListener('keydown', onKeyDown);
    window.removeEventListener('resize', resizeCanvas);
  }

  img.onload = () => {
    if (!isLongEdit) {
      srcCanvas = document.createElement('canvas');
      srcCanvas.width = img.naturalWidth;
      srcCanvas.height = img.naturalHeight;
      srcCtx = srcCanvas.getContext('2d', { willReadFrequently: true });
      srcCtx.drawImage(img, 0, 0);
    }
    resizeCanvas();
  };
  img.src = snapshotUrl;
}
