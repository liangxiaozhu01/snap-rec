// Auto-discover all locale JSON files under ./locales/
// To add a new language (e.g. ja-JP, ko-KR), simply add locales/ja-JP.json with a "_meta" block.
const modules = import.meta.glob('./locales/*.json', { eager: true });

const locales = {};
const availableLanguages = [];

for (const path in modules) {
  const data = modules[path].default || modules[path];
  if (data && data._meta && data._meta.code) {
    locales[data._meta.code] = data;
    availableLanguages.push({
      code: data._meta.code,
      name: data._meta.name || data._meta.code,
      shortName: data._meta.shortName || data._meta.name || data._meta.code,
    });
  }
}

// Keep zh-CN first, en-US second, then alphabetical
availableLanguages.sort((a, b) => {
  const order = { 'zh-CN': 0, 'en-US': 1 };
  const oa = order[a.code] ?? 99;
  const ob = order[b.code] ?? 99;
  return oa !== ob ? oa - ob : a.code.localeCompare(b.code);
});

let currentLang = 'zh-CN';
const listeners = new Set();

export function getAvailableLanguages() {
  return availableLanguages;
}

export function getLanguage() {
  return currentLang;
}

export function setLanguage(code) {
  if (locales[code]) {
    currentLang = code;
  } else {
    currentLang = 'zh-CN';
  }
  listeners.forEach((fn) => fn(currentLang));
}

export function onLanguageChange(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

export function t(key) {
  const parts = key.split('.');
  let obj = locales[currentLang] || locales['zh-CN'] || {};
  for (const p of parts) {
    if (obj && typeof obj === 'object' && p in obj) {
      obj = obj[p];
    } else {
      // fallback to en-US
      let fb = locales['en-US'] || {};
      for (const fp of parts) {
        fb = fb?.[fp];
      }
      return typeof fb === 'string' ? fb : key;
    }
  }
  return typeof obj === 'string' ? obj : key;
}
