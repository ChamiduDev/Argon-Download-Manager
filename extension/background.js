'use strict';

const DEFAULTS = {
  port: 6800,
  autoCatch: true,
  catchImages: true,
  minSizeMB: 0,
  bypassDomains: []
};

const MENU_ID = 'argon-download-link';
const IMAGE_RE = /\.(png|jpe?g|gif|webp|svg|bmp|ico|avif)(\?|#|$)/i;
const MEDIA_RE = /\.(mp4|webm|m3u8)(\?|#|$)/i;

const tabMedia = new Map(); // tabId -> Map(url -> { url, ext, referer, ts })

async function getConfig() {
  const stored = await chrome.storage.local.get(DEFAULTS);
  return {
    port: Number(stored.port) || 6800,
    autoCatch: Boolean(stored.autoCatch),
    catchImages: Boolean(stored.catchImages),
    minSizeMB: Math.max(0, Number(stored.minSizeMB) || 0),
    bypassDomains: Array.isArray(stored.bypassDomains) ? stored.bypassDomains : []
  };
}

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
        // Leave empty so the Argon backend resolves the true extension from Content-Disposition / Content-Type.
        return '';
      }
    }
    return seg;
  } catch (e) {
    return '';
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

async function sendToArgon({ url, name = '', referer = '' }) {
  const norm = normalizeUrl(url);
  if (!norm) return { ok: false, error: 'Unsupported or invalid URL' };

  const cfg = await getConfig();
  const cookies = await getCookiesFor(norm);
  const headerLines = [];
  if (referer && /^https?:\/\//i.test(referer)) headerLines.push(`Referer: ${referer}`);
  if (typeof navigator !== 'undefined' && navigator.userAgent) headerLines.push(`User-Agent: ${navigator.userAgent}`);
  const headers = headerLines.join('\n');

  try {
    const res = await fetch(`http://127.0.0.1:${cfg.port}/api/downloads`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        url: norm,
        name: name || '',
        headers,
        cookies
      })
    });
    if (!res.ok) {
      const msg = await res.text();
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

chrome.storage.onChanged.addListener(() => {
  checkHealth();
});

setInterval(checkHealth, 15000);

chrome.contextMenus.onClicked.addListener(async (info, tab) => {
  if (info.menuItemId !== MENU_ID) return;
  const targetUrl = info.srcUrl || info.linkUrl || '';
  if (!targetUrl) return;
  if (/^(blob|data):/i.test(targetUrl)) {
    console.info('[Argon] Skipping non-HTTP(S) context menu URL:', targetUrl.slice(0, 32));
    return;
  }
  await sendToArgon({
    url: targetUrl,
    name: filenameFromUrl(targetUrl),
    referer: info.pageUrl || (tab && tab.url) || ''
  });
});

chrome.downloads.onCreated.addListener(async (item) => {
  const cfg = await getConfig();
  if (!cfg.autoCatch) return;

  const rawUrl = item.finalUrl || item.url || '';
  if (/^(blob|data):/i.test(rawUrl)) {
    await chrome.storage.local.set({
      lastNotice: 'Browser-generated blob/data download kept in browser (direct URL unavailable).'
    });
    return;
  }

  const url = normalizeUrl(rawUrl);
  if (!url) return;
  if (isBypassed(url, cfg.bypassDomains)) return;

  let filename = '';
  if (item.filename) {
    filename = item.filename.split(/[\\/]/).pop() || '';
  }
  if (!cfg.catchImages && (IMAGE_RE.test(url) || IMAGE_RE.test(filename))) {
    return;
  }

  const minBytes = cfg.minSizeMB * 1024 * 1024;
  if (minBytes > 0 && item.fileSize > 0 && item.fileSize < minBytes) return;

  let referer = item.referrer || '';
  if (!referer) {
    try {
      const [tab] = await chrome.tabs.query({ active: true, lastFocusedWindow: true });
      if (tab && tab.url && /^https?:\/\//i.test(tab.url)) referer = tab.url;
    } catch (e) {}
  }

  const res = await sendToArgon({ url, name: filename || filenameFromUrl(url), referer });
  if (res.ok) {
    try {
      await chrome.downloads.cancel(item.id);
      await chrome.downloads.erase({ id: item.id });
    } catch (e) {}
  }
});

/* ---------- Page Media Sniffer (.mp4, .webm, .m3u8) ---------- */
chrome.webRequest.onBeforeRequest.addListener(
  (details) => {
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
    sendToArgon({ url: msg.url, name: msg.name || '', referer: msg.referer || '' }).then(sendResponse);
    return true;
  }
  if (msg && msg.type === 'GET_TAB_MEDIA') {
    chrome.tabs.query({ active: true, lastFocusedWindow: true }).then(([tab]) => {
      if (!tab) {
        sendResponse({ media: [], pageUrl: '' });
        return;
      }
      const list = tabMedia.has(tab.id) ? [...tabMedia.get(tab.id).values()] : [];
      sendResponse({
        media: list,
        pageUrl: tab.url || ''
      });
    });
    return true;
  }
});
