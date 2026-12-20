'use strict';

const $ = s => document.querySelector(s);

const DEFAULTS = {
  port: 6800,
  token: '',
  autoCatch: true,
  mediaSniffer: false,
  minSizeMB: 0,
  bypassDomains: [],
  lastNotice: ''
};

let currentPageUrl = '';

async function refreshStatus() {
  const pill = $('#statusPill');
  try {
    const res = await chrome.runtime.sendMessage({ type: 'GET_STATUS' });
    pill.textContent = res && res.connected ? `Connected :${res.port}` : 'Offline';
    pill.classList.toggle('ok', Boolean(res && res.connected));
  } catch (e) {
    pill.textContent = 'Offline';
    pill.classList.remove('ok');
  }
}

async function loadConfig() {
  const cfg = await chrome.storage.local.get(DEFAULTS);
  $('#port').value = cfg.port || 6800;
  $('#bridgeToken').value = cfg.token || '';
  $('#autoCatch').checked = Boolean(cfg.autoCatch);
  $('#mediaSniffer').checked = Boolean(cfg.mediaSniffer);
  $('#minSizeMB').value = cfg.minSizeMB ?? 0;
  $('#bypassDomains').value = (cfg.bypassDomains || []).join('\n');
  if (cfg.lastNotice) {
    $('#noticeMsg').textContent = cfg.lastNotice;
    $('#noticeMsg').hidden = false;
    chrome.storage.local.remove('lastNotice');
  }
}

async function loadTabMedia() {
  try {
    const res = await chrome.runtime.sendMessage({ type: 'GET_TAB_MEDIA' });
    if (!res) return;
    currentPageUrl = res.pageUrl || '';

    const list = res.media || [];
    if (list.length) {
      $('#mediaCard').hidden = false;
      $('#mediaCount').textContent = `${list.length} found`;
      const container = $('#mediaList');
      container.innerHTML = '';
      list.forEach((item) => {
        const row = document.createElement('div');
        row.className = 'media-item';

        const badge = document.createElement('span');
        badge.className = 'fmt';
        badge.textContent = item.ext || 'MEDIA';

        const name = document.createElement('span');
        name.className = 'media-name';
        name.title = item.url;
        name.textContent = item.name || item.url;

        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'btn primary small';
        btn.textContent = 'Send';
        btn.addEventListener('click', async () => {
          btn.disabled = true;
          const r = await chrome.runtime.sendMessage({
            type: 'SEND_URL',
            url: item.url,
            name: item.name || '',
            referer: item.referer || currentPageUrl
          });
          const msg = $('#mediaMsg');
          msg.hidden = false;
          if (r && r.ok) {
            msg.textContent = `Sent ${item.name || 'media'} to Argon.`;
            msg.className = 'msg ok';
          } else {
            msg.textContent = (r && r.error) || 'Failed to send media.';
            msg.className = 'msg err';
          }
          btn.disabled = false;
        });

        row.append(badge, name, btn);
        container.append(row);
      });
    }
  } catch (e) {}
}

$('#cfgForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const port = Math.min(65535, Math.max(1024, Number($('#port').value) || 6800));
  const token = $('#bridgeToken').value.trim();
  const minSizeMB = Math.max(0, Number($('#minSizeMB').value) || 0);
  const autoCatch = $('#autoCatch').checked;
  const mediaSniffer = $('#mediaSniffer').checked;
  const bypassDomains = $('#bypassDomains').value
    .split('\n')
    .map(s => s.trim().toLowerCase())
    .filter(Boolean);

  await chrome.storage.local.set({ port, token, autoCatch, mediaSniffer, minSizeMB, bypassDomains });
  const msg = $('#saveMsg');
  msg.textContent = 'Saved';
  msg.className = 'msg ok';
  setTimeout(() => { msg.textContent = ''; }, 2000);
  refreshStatus();
  loadTabMedia();
});

$('#btnSend').addEventListener('click', async () => {
  const url = $('#quickUrl').value.trim();
  const msg = $('#quickMsg');
  msg.hidden = false;
  if (!url) {
    msg.textContent = 'Enter a URL or magnet link.';
    msg.className = 'msg err';
    return;
  }
  msg.textContent = 'Sending…';
  msg.className = 'msg';
  const res = await chrome.runtime.sendMessage({ type: 'SEND_URL', url, referer: currentPageUrl });
  if (res && res.ok) {
    msg.textContent = 'Sent to Argon Download Manager.';
    msg.className = 'msg ok';
    $('#quickUrl').value = '';
  } else {
    msg.textContent = (res && res.error) || 'Failed to send.';
    msg.className = 'msg err';
  }
});

loadConfig();
refreshStatus();
loadTabMedia();
