'use strict';

const DEFAULTS = {
  port: 6800,
  token: '',
  autoCatch: true,
  mediaSniffer: false,
  minSizeMB: 0,
  bypassDomains: []
};

const MENU_ID = 'argon-download-link';
const MENU_FORCE_ID = 'argon-download-force';
const EXTENSION_START_MS = Date.now();

const IMAGE_RE = /\.(png|jpe?g|gif|webp|svg|bmp|ico|avif)(\?|#|$)/i;
const DEV_EXT_RE = /\.(tsx?|jsx?|mjs|cjs|map|css|scss|less|sass|woff2?|ttf|eot|wasm)(\?|#|$)/i;
const MEDIA_RE = /\.(mp4|webm|m3u8)(\?|#|$)/i;

const tabMedia = new Map();   // tabId -> Map(url -> { url, ext, name, referer, ts })
const recentSent = new Map(); // idempotencyKey -> timestamp
let mediaSnifferEnabled = false;

async function getConfig() {
  const stored = await chrome.storage.local.get(DEFAULTS);
  mediaSnifferEnabled = Boolean(stored.mediaSniffer);
  return {
    port: Number(stored.port) || 6800,
    token: String(stored.token || '').trim(),
    autoCatch: Boolean(stored.autoCatch),
    mediaSniffer: mediaSnifferEnabled,
    minSizeMB: Math.max(0, Number(stored.minSizeMB) || 0),
    bypassDomains: Array.isArray(stored.bypassDomains) ? stored.bypassDomains : []
  };
}

getConfig();

function normalizeUrl(raw) {
  const s = String(raw || '').trim();
  if (!s) return '';
  if (/^magnet:\?/i.test(s)) return s;
  if (!/^https?:\/\//i.test(s)) return '';
  const fixed = s.replace(/ /g, '%20');
  try {
    const u = new URL(fixed);
    return (u.protocol === 'http:' || u.protocol === 'https:') && u.hostname ? fixed : '';
  } catch (e) {
    return '';
  }
}

function filenameFromUrl(raw) {
  try {
    const u = new URL(raw);
    let seg = decodeURIComponent(u.pathname.split('/').pop() || '').trim();
    if (!seg || seg === '/') return '';
    if (!/\.[a-z0-9]{2,5}$/i.test(seg)) {
      const fmt = (u.searchParams.get('format') || u.searchParams.get('ext') || u.searchParams.get('fm') || '').toLowerCase();
      if (/^(jpe?g|png|webp|gif|avif|svg|bmp|mp4|webm)$/.test(fmt)) {
        seg = `${seg}.${fmt === 'jpeg' ? 'jpg' : fmt}`;
      } else {
        return '';
      }
    }
    return seg;
  } catch (e) {
    return '';
  }
}

function isLocalOrLan(rawUrl) {
  try {
    const host = new URL(rawUrl).hostname.toLowerCase();
    if (!host) return true;
    if (host === 'localhost' || host === '127.0.0.1' || host === '::1' || host === '[::1]' || host === '0.0.0.0' || host.endsWith('.local')) {
      return true;
    }
    const parts = host.split('.').map(Number);
    if (parts.length === 4 && parts.every(n => Number.isInteger(n) && n >= 0 && n <= 255)) {
      if (parts[0] === 10 || parts[0] === 127) return true;
      if (parts[0] === 192 && parts[1] === 168) return true;
      if (parts[0] === 172 && parts[1] >= 16 && parts[1] <= 31) return true;
    }
    return false;
  } catch (e) {
    return false;
  }
}

function isBypassed(url, bypassDomains) {
  try {
    const host = new URL(url).hostname.toLowerCase();
    return bypassDomains.some(d => {
      const dom = String(d || '').trim().toLowerCase();
      return dom && (host === dom || host.endsWith('.' + dom));
    });
  } catch (e) {
    return false;
  }
}

function checkIdempotency(key) {
  const now = Date.now();
  for (const [k, ts] of recentSent) {
    if (now - ts > 60000) recentSent.delete(k);
  }
  if (recentSent.has(key)) return false;
  recentSent.set(key, now);
  return true;
}

async function checkHealth() {
  const cfg = await getConfig();
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), 1500);
  try {
    const res = await fetch(`http://127.0.0.1:${cfg.port}/api/status`, { signal: ctrl.signal });
    const ok = res.ok;
    await chrome.action.setBadgeText({ text: ok ? 'ON' : 'OFF' });
    await chrome.action.setBadgeBackgroundColor({ color: ok ? '#14925a' : '#69707d' });
    return { connected: ok, port: cfg.port };
  } catch (e) {
    await chrome.action.setBadgeText({ text: 'OFF' });
    await chrome.action.setBadgeBackgroundColor({ color: '#69707d' });
    return { connected: false, port: cfg.port };
  } finally {
    clearTimeout(timer);
  }
}

async function getCookiesFor(url) {
  if (!/^https?:\/\//i.test(url)) return '';
  try {
    const list = await chrome.cookies.getAll({ url });
    return list.map(c => `${c.name}=${c.value}`).join('; ');
  } catch (e) {
    return '';
  }
}

async function sendToArgon({ url, name = '', referer = '', force = false }) {
  const norm = normalizeUrl(url);
  if (!norm) return { ok: false, error: 'Unsupported or invalid URL' };

  const cfg = await getConfig();
  const cookies = await getCookiesFor(norm);
  const headerLines = [];
  if (referer && /^https?:\/\//i.test(referer)) headerLines.push(`Referer: ${referer}`);
  if (typeof navigator !== 'undefined' && navigator.userAgent) headerLines.push(`User-Agent: ${navigator.userAgent}`);
  const headers = headerLines.join('\n');

  try {
    const reqHeaders = { 'Content-Type': 'application/json' };
    if (cfg.token) reqHeaders['X-Argon-Token'] = cfg.token;
    const res = await fetch(`http://127.0.0.1:${cfg.port}/api/downloads`, {
      method: 'POST',
      headers: reqHeaders,
      body: JSON.stringify({
        url: norm,
        name: name || '',
        headers,
        cookies,
        force
      })
    });
    if (!res.ok) {
      const msg = await res.text();
      if (res.status === 401 || res.status === 403) {
        return { ok: false, error: 'Unauthorized: paste Bridge Token from Argon Settings into extension.' };
      }
      return { ok: false, error: msg || `HTTP ${res.status}` };
    }
    const data = await res.json();
    return { ok: true, data };
  } catch (e) {
    return { ok: false, error: 'Could not reach Argon Download Manager' };
  }
}

function setupContextMenu() {
  chrome.contextMenus.removeAll(() => {
    chrome.contextMenus.create({
      id: MENU_ID,
      title: 'Download with Argon Download Manager',
      contexts: ['link', 'image', 'video', 'audio']
    });
    chrome.contextMenus.create({
      id: MENU_FORCE_ID,
      title: 'Download with Argon (Force)',
      contexts: ['link', 'image', 'video', 'audio', 'page']
    });
  });
}

chrome.runtime.onInstalled.addListener(() => {
  setupContextMenu();
  checkHealth();
});

chrome.runtime.onStartup.addListener(() => {
  setupContextMenu();
  checkHealth();
});

chrome.storage.onChanged.addListener((changes) => {
  if (changes.mediaSniffer) {
    mediaSnifferEnabled = Boolean(changes.mediaSniffer.newValue);
    if (!mediaSnifferEnabled) tabMedia.clear();
  }
  checkHealth();
});

setInterval(checkHealth, 15000);

chrome.contextMenus.onClicked.addListener(async (info, tab) => {
  if (info.menuItemId !== MENU_ID && info.menuItemId !== MENU_FORCE_ID) return;
  const force = info.menuItemId === MENU_FORCE_ID;
  const targetUrl = info.srcUrl || info.linkUrl || (force ? info.pageUrl : '') || '';
  if (!targetUrl) return;
  if (/^(blob|data|chrome|chrome-extension|edge|about):/i.test(targetUrl)) {
    return;
  }
  await sendToArgon({
    url: targetUrl,
    name: filenameFromUrl(targetUrl),
    referer: info.pageUrl || (tab && tab.url) || '',
    force
  });
});

chrome.downloads.onCreated.addListener(async (item) => {
  // Strictly intercept brand-new active downloads only; never historical items.
  if (!item || item.state !== 'in_progress') return;

  const startedMs = item.startTime ? Date.parse(item.startTime) : 0;
  const nowMs = Date.now();
  if (!startedMs || (nowMs - startedMs) > 10000 || startedMs < (EXTENSION_START_MS - 5000)) {
    return;
  }

  const cfg = await getConfig();
  if (!cfg.autoCatch) return;

  const rawUrl = item.finalUrl || item.url || '';
  if (/^(chrome|chrome-extension|edge|about):/i.test(rawUrl)) return;
  if (/^(blob|data):/i.test(rawUrl)) {
    await chrome.storage.local.set({
      lastNotice: 'Browser-generated blob/data download kept in browser (direct URL unavailable).'
    });
    return;
  }

  const url = normalizeUrl(rawUrl);
  if (!url) return;
  if (isLocalOrLan(url) || isBypassed(url, cfg.bypassDomains)) return;

  let filename = '';
  if (item.filename) {
    filename = item.filename.split(/[\\/]/).pop() || '';
  }

  // Never auto-capture images or dev/source files (use context menu if needed).
  if (IMAGE_RE.test(url) || IMAGE_RE.test(filename)) return;
  if (DEV_EXT_RE.test(url) || DEV_EXT_RE.test(filename)) return;

  const minBytes = cfg.minSizeMB * 1024 * 1024;
  if (minBytes > 0 && item.fileSize > 0 && item.fileSize < minBytes) return;

  let referer = item.referrer || '';
  let tabId = 0;
  try {
    const [tab] = await chrome.tabs.query({ active: true, lastFocusedWindow: true });
    if (tab) {
      tabId = tab.id || 0;
      if (!referer && tab.url && /^https?:\/\//i.test(tab.url)) referer = tab.url;
    }
  } catch (e) {}

  const idempKey = `${url}|${tabId}|${Math.floor(startedMs / 15000)}`;
  if (!checkIdempotency(idempKey)) return;

  const res = await sendToArgon({ url, name: filename || filenameFromUrl(url), referer });
  if (res.ok) {
    try {
      await chrome.downloads.cancel(item.id);
      await chrome.downloads.erase({ id: item.id });
    } catch (e) {}
  }
});

/* ---------- Opt-In Page Media Detector (.mp4, .webm, .m3u8) ---------- */
chrome.webRequest.onBeforeRequest.addListener(
  (details) => {
    if (!mediaSnifferEnabled) return;
    if (details.tabId < 0 || !/^https?:\/\//i.test(details.url)) return;
    const m = MEDIA_RE.exec(details.url);
    if (!m) return;
    let map = tabMedia.get(details.tabId);
    if (!map) {
      map = new Map();
      tabMedia.set(details.tabId, map);
    }
    if (!map.has(details.url) && map.size < 25) {
      map.set(details.url, {
        url: details.url,
        ext: m[1].toUpperCase(),
        name: filenameFromUrl(details.url) || `media.${m[1].toLowerCase()}`,
        referer: details.initiator || details.documentUrl || '',
        ts: Date.now()
      });
    }
  },
  { urls: ['<all_urls>'] }
);

chrome.tabs.onRemoved.addListener((tabId) => {
  tabMedia.delete(tabId);
});

chrome.tabs.onUpdated.addListener((tabId, changeInfo) => {
  if (changeInfo.status === 'loading' && changeInfo.url) {
    tabMedia.delete(tabId);
  }
});

chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  if (msg && msg.type === 'GET_STATUS') {
    checkHealth().then(sendResponse);
    return true;
  }
  if (msg && msg.type === 'SEND_URL') {
    sendToArgon({ url: msg.url, name: msg.name || '', referer: msg.referer || '', force: Boolean(msg.force) }).then(sendResponse);
    return true;
  }
  if (msg && msg.type === 'GET_TAB_MEDIA') {
    if (!mediaSnifferEnabled) {
      chrome.tabs.query({ active: true, lastFocusedWindow: true }).then(([tab]) => {
        sendResponse({ media: [], pageUrl: (tab && tab.url) || '', enabled: false });
      });
      return true;
    }
    chrome.tabs.query({ active: true, lastFocusedWindow: true }).then(([tab]) => {
      if (!tab) {
        sendResponse({ media: [], pageUrl: '', enabled: true });
        return;
      }
      const list = tabMedia.has(tab.id) ? [...tabMedia.get(tab.id).values()] : [];
      sendResponse({
        media: list,
        pageUrl: tab.url || '',
        enabled: true
      });
    });
    return true;
  }
});
