import {
  t,
  setLanguage,
  getLanguage,
  getAvailableLanguages,
  onLanguageChange,
} from './i18n/index.js';
import { mountOverlay } from './annotator.js';
import { RegionRecorder } from './recorder.js';
import logoUrl from './assets/logo.png';

const api = () => window.go.main.App;

const appEl = document.getElementById('app');
const toastEl = document.getElementById('toast');

let serverPort = 0;
let config = {
  language: 'zh-CN',
  saveDir: '',
  fps: 24,
  quality: 'high',
  hotkeyScreenshot: 'Alt+1',
  hotkeyRecord: 'Alt+2',
  autoStart: false,
  minimizeToTray: true,
  showCursor: true,
  theme: 'light',
};
let currentView = 'home'; // 'home' | 'settings' | 'overlay' | 'recording'
let activeRecorder = null;
let longCaptureCleanup = null;
let toastTimer = null;
const darkMediaQuery = window.matchMedia('(prefers-color-scheme: dark)');

function applyTheme(theme) {
  let resolved = theme || 'light';
  if (resolved === 'system') {
    resolved = darkMediaQuery.matches ? 'dark' : 'light';
  }
  document.documentElement.setAttribute('data-theme', resolved);
}

darkMediaQuery.addEventListener('change', () => {
  if (config.theme === 'system') {
    applyTheme('system');
  }
});

function showToast(msg, duration = 3200) {
  toastEl.textContent = msg;
  toastEl.classList.remove('hidden');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    toastEl.classList.add('hidden');
  }, duration);
}

function formatDuration(ms) {
  const totalSec = Math.floor(ms / 1000);
  const m = String(Math.floor(totalSec / 60)).padStart(2, '0');
  const s = String(totalSec % 60).padStart(2, '0');
  return `${m}:${s}`;
}

function formatHotkeyFromEvent(e) {
  const parts = [];
  if (e.ctrlKey) parts.push('Ctrl');
  if (e.metaKey) parts.push('Cmd');
  if (e.altKey) parts.push('Alt');
  if (e.shiftKey) parts.push('Shift');

  const key = e.key;
  if (['Control', 'Alt', 'Shift', 'Meta'].includes(key)) {
    return null;
  }
  let mainKey = '';
  if (/^[a-zA-Z0-9]$/.test(key)) {
    mainKey = key.toUpperCase();
  } else if (/^F([1-9]|1[0-2])$/i.test(key)) {
    mainKey = key.toUpperCase();
  } else {
    return null;
  }
  if (parts.length === 0 && !mainKey.startsWith('F')) {
    return null; // Require modifier unless function key
  }
  parts.push(mainKey);
  return parts.join('+');
}

function renderHome() {
  currentView = 'home';
  const langs = getAvailableLanguages();
  const curLang = getLanguage();
  const nextLang = langs[(langs.findIndex((l) => l.code === curLang) + 1) % langs.length];

  appEl.innerHTML = `
    <div class="home-container">
      <div class="header">
        <div class="brand">
          <div class="brand-icon"><img src="${logoUrl}" alt="SnapRec" class="brand-logo" /></div>
          <div>
            <div class="brand-title">${t('app.title')}</div>
            <div class="brand-sub">${t('app.subtitle')}</div>
          </div>
        </div>
        <div class="header-actions">
          <button id="btn-lang-quick" class="icon-btn" title="${t('settings.language')}">
            🌐 ${nextLang ? nextLang.shortName : curLang}
          </button>
          <button id="btn-tray" class="icon-btn" title="${t('home.minimizeTray')}">
            ⬇ ${t('home.minimizeTray')}
          </button>
          <button id="btn-settings" class="icon-btn">
            ⚙ ${t('home.settings')}
          </button>
        </div>
      </div>

      <div class="action-grid">
        <button id="btn-screenshot" class="action-card screenshot">
          <div class="card-top">
            <div class="card-badge blue">✂</div>
            <span class="hotkey-pill">${config.hotkeyScreenshot}</span>
          </div>
          <div class="card-title">${t('home.screenshot')}</div>
          <div class="card-desc">${t('home.screenshotDesc')}</div>
        </button>

        <button id="btn-record" class="action-card record">
          <div class="card-top">
            <div class="card-badge red">●</div>
            <span class="hotkey-pill">${config.hotkeyRecord}</span>
          </div>
          <div class="card-title">${t('home.record')}</div>
          <div class="card-desc">${t('home.recordDesc')}</div>
        </button>
      </div>

      <div class="footer-bar">
        <div class="save-path-wrap">
          <div class="save-path-label">${t('home.currentSaveDir')}</div>
          <div class="save-path-val" title="${config.saveDir}">${config.saveDir}</div>
        </div>
        <button id="btn-open-folder" class="icon-btn">📁 ${t('home.openFolder')}</button>
      </div>
    </div>
  `;

  document.getElementById('btn-lang-quick').onclick = async () => {
    if (!nextLang) return;
    config.language = nextLang.code;
    setLanguage(config.language);
    await api().SaveConfig(config);
  };

  document.getElementById('btn-tray').onclick = () => api().HideToTray();
  document.getElementById('btn-settings').onclick = () => renderSettings();
  document.getElementById('btn-open-folder').onclick = () => api().OpenSaveDir();
  document.getElementById('btn-screenshot').onclick = () => startCaptureFlow('screenshot');
  document.getElementById('btn-record').onclick = () => startCaptureFlow('record');
}

function renderSettings() {
  currentView = 'settings';
  const langs = getAvailableLanguages();
  const langOptions = langs
    .map(
      (l) =>
        `<option value="${l.code}" ${l.code === config.language ? 'selected' : ''}>${l.name}</option>`
    )
    .join('');

  appEl.innerHTML = `
    <div class="settings-container">
      <div class="settings-header">
        <div class="settings-title">⚙ ${t('settings.title')}</div>
        <button id="btn-back" class="icon-btn">← ${t('settings.back')}</button>
      </div>

      <div class="form-grid-2">
        <div class="form-group">
          <label class="form-label" for="sel-lang">${t('settings.language')}</label>
          <select id="sel-lang" class="select-input">${langOptions}</select>
          <div class="form-hint">${t('settings.languageHint')}</div>
        </div>
        <div class="form-group">
          <label class="form-label" for="sel-theme">${t('settings.theme')}</label>
          <select id="sel-theme" class="select-input">
            <option value="light" ${config.theme === 'light' ? 'selected' : ''}>${t('settings.themeLight')}</option>
            <option value="dark" ${config.theme === 'dark' ? 'selected' : ''}>${t('settings.themeDark')}</option>
            <option value="system" ${config.theme === 'system' ? 'selected' : ''}>${t('settings.themeSystem')}</option>
          </select>
        </div>
      </div>

      <div class="form-group">
        <label class="form-label" for="inp-savedir">${t('settings.saveDir')}</label>
        <div class="input-row">
          <input id="inp-savedir" class="text-input" type="text" value="${config.saveDir}" readonly />
          <button id="btn-browse" class="btn btn-primary">${t('settings.browse')}</button>
        </div>
      </div>

      <div class="form-grid-2">
        <div class="form-group">
          <label class="form-label" for="inp-hk-shot">${t('settings.hotkeyScreenshot')}</label>
          <input id="inp-hk-shot" class="text-input hotkey-input" type="text" value="${config.hotkeyScreenshot}" readonly />
        </div>
        <div class="form-group">
          <label class="form-label" for="inp-hk-rec">${t('settings.hotkeyRecord')}</label>
          <input id="inp-hk-rec" class="text-input hotkey-input" type="text" value="${config.hotkeyRecord}" readonly />
        </div>
      </div>
      <div class="form-hint" style="margin-top:-10px">${t('settings.hotkeyHint')}</div>

      <div class="toggle-row">
        <div>
          <div class="form-label">${t('settings.autoStart')}</div>
          <div class="form-hint">${t('settings.autoStartHint')}</div>
        </div>
        <label class="switch">
          <input id="chk-autostart" type="checkbox" ${config.autoStart ? 'checked' : ''} />
          <span class="slider"></span>
        </label>
      </div>

      <div class="toggle-row">
        <div>
          <div class="form-label">${t('settings.minimizeToTray')}</div>
          <div class="form-hint">${t('settings.minimizeToTrayHint')}</div>
        </div>
        <label class="switch">
          <input id="chk-tray" type="checkbox" ${config.minimizeToTray ? 'checked' : ''} />
          <span class="slider"></span>
        </label>
      </div>

      <div class="toggle-row">
        <div>
          <div class="form-label">${t('settings.showCursor')}</div>
          <div class="form-hint">${t('settings.showCursorHint')}</div>
        </div>
        <label class="switch">
          <input id="chk-cursor" type="checkbox" ${config.showCursor ? 'checked' : ''} />
          <span class="slider"></span>
        </label>
      </div>

      <div class="form-grid-2">
        <div class="form-group">
          <label class="form-label" for="sel-fps">${t('settings.fps')}</label>
          <select id="sel-fps" class="select-input">
            <option value="15" ${config.fps === 15 ? 'selected' : ''}>15 FPS</option>
            <option value="24" ${config.fps === 24 ? 'selected' : ''}>24 FPS</option>
            <option value="30" ${config.fps === 30 ? 'selected' : ''}>30 FPS</option>
          </select>
        </div>

        <div class="form-group">
          <label class="form-label" for="sel-quality">${t('settings.quality')}</label>
          <select id="sel-quality" class="select-input">
            <option value="standard" ${config.quality === 'standard' ? 'selected' : ''}>${t('settings.qualityStandard')}</option>
            <option value="high" ${config.quality === 'high' ? 'selected' : ''}>${t('settings.qualityHigh')}</option>
          </select>
        </div>
      </div>
    </div>
  `;

  const persist = async () => {
    await api().SaveConfig(config);
    showToast(t('settings.saved'), 1800);
  };

  const bindHotkeyInput = (el, field) => {
    el.addEventListener('focus', () => {
      el.dataset.prev = config[field];
      el.value = t('settings.hotkeyListening');
      el.classList.add('listening');
    });
    el.addEventListener('blur', () => {
      el.classList.remove('listening');
      el.value = config[field];
    });
    el.addEventListener('keydown', async (e) => {
      e.preventDefault();
      e.stopPropagation();
      if (e.key === 'Escape') {
        el.blur();
        return;
      }
      const combo = formatHotkeyFromEvent(e);
      if (!combo) return;
      config[field] = combo;
      el.value = combo;
      el.blur();
      await persist();
    });
  };

  bindHotkeyInput(document.getElementById('inp-hk-shot'), 'hotkeyScreenshot');
  bindHotkeyInput(document.getElementById('inp-hk-rec'), 'hotkeyRecord');

  document.getElementById('btn-back').onclick = () => renderHome();

  document.getElementById('sel-lang').onchange = async (e) => {
    config.language = e.target.value;
    setLanguage(config.language);
    await persist();
  };

  document.getElementById('sel-theme').onchange = async (e) => {
    config.theme = e.target.value;
    applyTheme(config.theme);
    await persist();
  };

  document.getElementById('btn-browse').onclick = async () => {
    try {
      const dir = await api().SelectSaveDir();
      if (dir) {
        config.saveDir = dir;
        document.getElementById('inp-savedir').value = dir;
        await persist();
      }
    } catch (err) {
      showToast(`${t('toast.errorPrefix')}${err}`);
    }
  };

  document.getElementById('chk-autostart').onchange = async (e) => {
    config.autoStart = e.target.checked;
    await persist();
  };

  document.getElementById('chk-tray').onchange = async (e) => {
    config.minimizeToTray = e.target.checked;
    await persist();
  };

  document.getElementById('chk-cursor').onchange = async (e) => {
    config.showCursor = e.target.checked;
    await persist();
  };

  document.getElementById('sel-fps').onchange = async (e) => {
    config.fps = parseInt(e.target.value, 10) || 24;
    await persist();
  };

  document.getElementById('sel-quality').onchange = async (e) => {
    config.quality = e.target.value;
    await persist();
  };
}

async function startCaptureFlow(mode) {
  if (currentView === 'overlay' || currentView === 'recording') return;
  try {
    currentView = 'overlay';
    const info = await api().PrepareCapture();
    const snapshotUrl = `http://127.0.0.1:${serverPort}/api/snapshot?t=${info.token}`;

    mountOverlay({
      container: appEl,
      mode,
      snapshotUrl,
      snapshotInfo: info,
      onCancel: async () => {
        await api().RestoreMainWindow();
        renderHome();
      },
      onSaveImage: async (blob) => {
        try {
          const res = await fetch(`http://127.0.0.1:${serverPort}/api/save-image`, {
            method: 'POST',
            body: blob,
          });
          if (!res.ok) throw new Error(await res.text());
          const data = await res.json();
          await api().RestoreMainWindow();
          renderHome();
          showToast(`${t('toast.savedImage')}${data.path}`);
        } catch (err) {
          await api().RestoreMainWindow();
          renderHome();
          showToast(`${t('toast.errorPrefix')}${err.message || err}`);
        }
      },
      onCopyImage: async (blob) => {
        try {
          const res = await fetch(`http://127.0.0.1:${serverPort}/api/copy-image`, {
            method: 'POST',
            body: blob,
          });
          if (!res.ok) {
            await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })]);
          }
          await api().RestoreMainWindow();
          renderHome();
          showToast(t('toast.copiedImage'));
        } catch (err) {
          await api().RestoreMainWindow();
          renderHome();
          showToast(`${t('toast.errorPrefix')}${err.message || err}`);
        }
      },
      onCopyAndSaveImage: async (blob) => {
        try {
          const [copyRes, saveRes] = await Promise.all([
            fetch(`http://127.0.0.1:${serverPort}/api/copy-image`, {
              method: 'POST',
              body: blob,
            }),
            fetch(`http://127.0.0.1:${serverPort}/api/save-image`, {
              method: 'POST',
              body: blob,
            }),
          ]);
          if (!copyRes.ok) {
            try {
              await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })]);
            } catch {
              // ignore clipboard fallback error
            }
          }
          if (!saveRes.ok) throw new Error(await saveRes.text());
          const data = await saveRes.json();
          await api().RestoreMainWindow();
          renderHome();
          showToast(`${t('toast.copiedAndSavedImage')}${data.path}`);
        } catch (err) {
          await api().RestoreMainWindow();
          renderHome();
          showToast(`${t('toast.errorPrefix')}${err.message || err}`);
        }
      },
      onStartLongCapture: async (physRegion) => {
        await startLongCaptureFlow(physRegion);
      },
      onConfirmRecord: async (physRegion) => {
        await startRecordingSession(physRegion);
      },
      onToast: (msg) => showToast(msg, 1800),
    });
  } catch (err) {
    await api().RestoreMainWindow();
    renderHome();
    showToast(`${t('toast.errorPrefix')}${err.message || err}`);
  }
}

async function startLongCaptureFlow(physRegion) {
  currentView = 'recording';
  try {
    await api().StartLongCapture(physRegion.x, physRegion.y, physRegion.w, physRegion.h);
  } catch (err) {
    await api().RestoreMainWindow();
    renderHome();
    showToast(`${t('toast.errorPrefix')}${err.message || err}`);
    return;
  }

  appEl.innerHTML = `
    <div class="long-panel">
      <div id="long-preview-wrap" class="long-preview-wrap">
        <img id="long-preview-img" class="long-preview-img" alt="Preview" />
        <div id="long-size" class="long-size-badge">${physRegion.w} × ${physRegion.h}</div>
      </div>

      <div class="long-actions">
        <button id="btn-long-edit" class="btn btn-secondary btn-xs">${t('longCapture.edit')}</button>
        <button id="btn-long-copy" class="btn btn-secondary btn-xs">${t('overlay.copy')}</button>
        <button id="btn-long-save" class="btn btn-secondary btn-xs">${t('overlay.save')}</button>
        <button id="btn-long-copysave" class="btn btn-primary btn-xs">${t('overlay.copyAndSave')}</button>
        <button id="btn-long-cancel" class="btn btn-secondary btn-xs">${t('overlay.cancel')}</button>
      </div>
    </div>
  `;

  const sizeEl = document.getElementById('long-size');
  const previewImg = document.getElementById('long-preview-img');
  const editBtn = document.getElementById('btn-long-edit');
  const copyBtn = document.getElementById('btn-long-copy');
  const saveBtn = document.getElementById('btn-long-save');
  const copySaveBtn = document.getElementById('btn-long-copysave');
  const cancelBtn = document.getElementById('btn-long-cancel');

  let lastHeight = 0;
  const refreshPreview = () => {
    previewImg.src = `http://127.0.0.1:${serverPort}/api/long-preview?t=${Date.now()}`;
  };
  refreshPreview();

  const pollId = setInterval(async () => {
    try {
      const st = await api().GetLongCaptureStatus();
      if (st && st.width > 0) {
        sizeEl.textContent = `${st.width} × ${st.height}`;
        if (st.height !== lastHeight) {
          lastHeight = st.height;
          await api().ResizeLongCapturePreview(st.width, st.height);
          refreshPreview();
        }
      }
    } catch {
      // ignore
    }
  }, 260);

  const setButtonsDisabled = (flag) => {
    editBtn.disabled = flag;
    copyBtn.disabled = flag;
    saveBtn.disabled = flag;
    copySaveBtn.disabled = flag;
    cancelBtn.disabled = flag;
  };

  editBtn.onclick = async () => {
    window.removeEventListener('keydown', onLongEsc);
    clearInterval(pollId);
    setButtonsDisabled(true);
    try {
      const info = await api().EditLongCapture();
      currentView = 'overlay';
      const snapshotUrl = `http://127.0.0.1:${serverPort}/api/snapshot?t=${info.token}`;
      mountOverlay({
        container: appEl,
        mode: 'long-edit',
        snapshotUrl,
        snapshotInfo: info,
        onCancel: async () => {
          await api().RestoreMainWindow();
          renderHome();
        },
        onSaveImage: async (blob) => {
          try {
            const res = await fetch(`http://127.0.0.1:${serverPort}/api/save-image`, {
              method: 'POST',
              body: blob,
            });
            if (!res.ok) throw new Error(await res.text());
            const data = await res.json();
            await api().RestoreMainWindow();
            renderHome();
            showToast(`${t('toast.savedImage')}${data.path}`);
          } catch (err) {
            await api().RestoreMainWindow();
            renderHome();
            showToast(`${t('toast.errorPrefix')}${err.message || err}`);
          }
        },
        onCopyImage: async (blob) => {
          try {
            const res = await fetch(`http://127.0.0.1:${serverPort}/api/copy-image`, {
              method: 'POST',
              body: blob,
            });
            if (!res.ok) {
              await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })]);
            }
            await api().RestoreMainWindow();
            renderHome();
            showToast(t('toast.copiedImage'));
          } catch (err) {
            await api().RestoreMainWindow();
            renderHome();
            showToast(`${t('toast.errorPrefix')}${err.message || err}`);
          }
        },
        onCopyAndSaveImage: async (blob) => {
          try {
            const [copyRes, saveRes] = await Promise.all([
              fetch(`http://127.0.0.1:${serverPort}/api/copy-image`, {
                method: 'POST',
                body: blob,
              }),
              fetch(`http://127.0.0.1:${serverPort}/api/save-image`, {
                method: 'POST',
                body: blob,
              }),
            ]);
            if (!copyRes.ok) {
              try {
                await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })]);
              } catch {
                // ignore
              }
            }
            if (!saveRes.ok) throw new Error(await saveRes.text());
            const data = await saveRes.json();
            await api().RestoreMainWindow();
            renderHome();
            showToast(`${t('toast.copiedAndSavedImage')}${data.path}`);
          } catch (err) {
            await api().RestoreMainWindow();
            renderHome();
            showToast(`${t('toast.errorPrefix')}${err.message || err}`);
          }
        },
      });
    } catch (err) {
      await api().RestoreMainWindow();
      renderHome();
      showToast(`${t('toast.errorPrefix')}${err.message || err}`);
    }
  };

  const finishWithMode = async (mode) => {
    clearInterval(pollId);
    setButtonsDisabled(true);
    sizeEl.textContent = t('longCapture.saving');
    try {
      const savedPath = await api().FinishLongCapture(mode);
      await api().RestoreMainWindow();
      renderHome();
      if (mode === 'copy') {
        showToast(t('toast.copiedImage'));
      } else if (mode === 'save') {
        showToast(`${t('toast.savedImage')}${savedPath}`, 4200);
      } else {
        showToast(`${t('toast.copiedAndSavedImage')}${savedPath}`, 4200);
      }
    } catch (err) {
      await api().RestoreMainWindow();
      renderHome();
      showToast(`${t('toast.errorPrefix')}${err.message || err}`, 4200);
    }
  };

  const cleanupLong = () => {
    window.removeEventListener('keydown', onLongEsc);
    clearInterval(pollId);
    longCaptureCleanup = null;
  };
  longCaptureCleanup = cleanupLong;

  const onLongEsc = async (e) => {
    if (e.key === 'Escape') {
      cleanupLong();
      await api().CancelLongCapture();
      renderHome();
    }
  };
  window.addEventListener('keydown', onLongEsc);

  copyBtn.onclick = () => {
    cleanupLong();
    finishWithMode('copy');
  };
  saveBtn.onclick = () => {
    cleanupLong();
    finishWithMode('save');
  };
  copySaveBtn.onclick = () => {
    cleanupLong();
    finishWithMode('copy_save');
  };
  cancelBtn.onclick = async () => {
    cleanupLong();
    await api().CancelLongCapture();
    renderHome();
  };
}

async function startRecordingSession(physRegion) {
  currentView = 'recording';
  await api().EnterRecordingBar(physRegion.x, physRegion.y, physRegion.w, physRegion.h);

  appEl.innerHTML = `
    <div class="rec-bar">
      <div class="rec-status">
        <div id="rec-dot" class="rec-dot"></div>
        <div>
          <div id="rec-timer" class="rec-timer">00:00</div>
          <div id="rec-label" class="rec-label">${t('recorder.recording')}</div>
        </div>
      </div>
      <div class="rec-controls">
        <button id="btn-pause" class="btn btn-secondary">${t('recorder.pause')}</button>
        <button id="btn-stop" class="btn btn-danger">${t('recorder.stop')}</button>
      </div>
    </div>
  `;

  const dotEl = document.getElementById('rec-dot');
  const timerEl = document.getElementById('rec-timer');
  const labelEl = document.getElementById('rec-label');
  const pauseBtn = document.getElementById('btn-pause');
  const stopBtn = document.getElementById('btn-stop');

  activeRecorder = new RegionRecorder({
    serverPort,
    region: physRegion,
    fps: config.fps || 24,
    quality: config.quality || 'high',
    onTick: (elapsedMs) => {
      timerEl.textContent = formatDuration(elapsedMs);
    },
  });

  try {
    await activeRecorder.start();
  } catch (err) {
    activeRecorder = null;
    await api().RestoreMainWindow();
    renderHome();
    showToast(`${t('toast.errorPrefix')}${err.message || err}`);
    return;
  }

  pauseBtn.onclick = () => {
    if (!activeRecorder) return;
    if (activeRecorder.paused) {
      activeRecorder.resume();
      dotEl.classList.remove('paused');
      labelEl.textContent = t('recorder.recording');
      pauseBtn.textContent = t('recorder.pause');
    } else {
      activeRecorder.pause();
      dotEl.classList.add('paused');
      labelEl.textContent = t('recorder.paused');
      pauseBtn.textContent = t('recorder.resume');
    }
  };

  stopBtn.onclick = async () => {
    if (!activeRecorder) return;
    stopBtn.disabled = true;
    pauseBtn.disabled = true;
    labelEl.textContent = t('recorder.encoding');
    try {
      const result = await activeRecorder.stopAndSave();
      activeRecorder = null;
      await api().RestoreMainWindow();
      renderHome();
      showToast(`${t('toast.savedVideo')}${result.path}`, 4200);
    } catch (err) {
      activeRecorder = null;
      await api().RestoreMainWindow();
      renderHome();
      showToast(`${t('toast.errorPrefix')}${err.message || err}`, 4200);
    }
  };
}

onLanguageChange(() => {
  if (currentView === 'home') renderHome();
  else if (currentView === 'settings') renderSettings();
});

async function init() {
  try {
    serverPort = await api().GetServerPort();
    config = await api().GetConfig();
    setLanguage(config.language || 'zh-CN');
    applyTheme(config.theme || 'light');
  } catch (err) {
    console.error('Init error:', err);
    applyTheme('light');
  }

  // Listen for global hotkeys and system tray menu actions from Go
  if (window.runtime && typeof window.runtime.EventsOn === 'function') {
    window.runtime.EventsOn('native:action', (action) => {
      if (action === 'screenshot') {
        startCaptureFlow('screenshot');
      } else if (action === 'record') {
        startCaptureFlow('record');
      } else if (action === 'settings') {
        if (currentView !== 'overlay' && currentView !== 'recording') {
          renderSettings();
        }
      } else if (action === 'home') {
        if (currentView !== 'overlay' && currentView !== 'recording') {
          renderHome();
        }
      } else if (action === 'cancel-long') {
        if (longCaptureCleanup) longCaptureCleanup();
        renderHome();
      }
    });
  }

  renderHome();
}

init();
