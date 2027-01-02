/* UI layer. Talks only to window.Backend. */
(function () {
  'use strict';
  const $ = (s, el = document) => el.querySelector(s);
  const $$ = (s, el = document) => [...el.querySelectorAll(s)];
  const esc = s => String(s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

  /* ---------- icons ---------- */
  const PATHS = {
    bolt: '<path d="M13 2 4 14h7l-1 8 9-12h-7z"/>', plus: '<path d="M12 5v14M5 12h14"/>',
    pause: '<path d="M8 5v14M16 5v14"/>', play: '<path d="M7 4.5v15l12-7.5z"/>',
    gear: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-2.9 1.2V21a2 2 0 1 1-4 0v-.1A1.7 1.7 0 0 0 7.1 19.7l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1A1.7 1.7 0 0 0 3.1 14H3a2 2 0 1 1 0-4h.1A1.7 1.7 0 0 0 4.3 7.1l-.1-.1A2 2 0 1 1 7 4.2l.1.1A1.7 1.7 0 0 0 10 3.1V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 2.9 1.2l.1-.1A2 2 0 1 1 19.8 7l-.1.1a1.7 1.7 0 0 0 1.2 2.9h.1a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M2 12h2M20 12h2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
    moon: '<path d="M21 13A9 9 0 1 1 11 3a7 7 0 0 0 10 10z"/>',
    gauge: '<path d="M4 18a9 9 0 1 1 16 0M12 14l4-5"/>', x: '<path d="M6 6l12 12M18 6 6 18"/>',
    file: '<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5"/>',
    image: '<rect x="3" y="4" width="18" height="16" rx="3"/><circle cx="8.5" cy="9.5" r="1.5"/><path d="m21 16-5-5-4 4-2.5-2.5L3 19"/>',
    video: '<rect x="2.5" y="5" width="19" height="14" rx="3"/><path d="m10 9 5.5 3-5.5 3z"/>',
    archive: '<path d="M4 8h16v11a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2zM3 4h18v4H3z"/><path d="M10 12h4M12 8v4"/>',
    app: '<rect x="3.5" y="3.5" width="17" height="17" rx="4"/><path d="M3.5 9h17M9 3.5v5.5M12 13v4M10 15h4"/>',
    doc: '<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5"/><path d="M9 13h6M9 17h4"/>',
    music: '<path d="M9 18V5l11-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="17" cy="16" r="3"/>',
    folder: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
    trash: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>',
    retry: '<path d="M20 11a8 8 0 1 0-2.3 6.3M20 4v7h-7"/>',
    link: '<path d="M10 14a4 4 0 0 0 6 0l3-3a4 4 0 0 0-6-6l-1 1M14 10a4 4 0 0 0-6 0l-3 3a4 4 0 0 0 6 6l1-1"/>',
    chevron: '<path d="m6 9 6 6 6-6"/>', down: '<path d="M12 4v12M6 11l6 6 6-6M5 21h14"/>',
    arrowUp: '<path d="M12 19V5M6 11l6-6 6 6"/>', arrowDown: '<path d="M12 5v14M6 13l6 6 6-6"/>',
    clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
    power: '<path d="M12 3v9M18.4 6.6a9 9 0 1 1-12.8 0"/>',
    external: '<path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6M15 3h6v6M10 14 21 3"/>',
    search: '<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>',
    check: '<circle cx="12" cy="12" r="9"/><path d="m8 12 3 3 5-6"/>',
    magnet: '<path d="M6 4v8a6 6 0 0 0 12 0V4h-4v8a2 2 0 0 1-4 0V4zM6 8h4M14 8h4"/>',
    list: '<path d="M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01"/>',
    inbox: '<path d="M3 13h5l2 3h4l2-3h5M5 5h14l2 8v6H3v-6z"/>'
  };
  const icon = n => `<svg class="i" viewBox="0 0 24 24" aria-hidden="true">${PATHS[n] || PATHS.file}</svg>`;
  $$('[data-icon]').forEach(el => el.insertAdjacentHTML('afterbegin', icon(el.dataset.icon)));

  /* ---------- formatting ---------- */
  const bytes = b => {
    if (!Number.isFinite(b) || b <= 0) return '0 B';
    const u = ['B', 'KB', 'MB', 'GB', 'TB'], i = Math.min(4, Math.floor(Math.log(b) / Math.log(1024)));
    return (b / 1024 ** i).toFixed(i > 1 ? (i > 2 ? 2 : 1) : 0) + ' ' + u[i];
  };
  const mbs = b => (b / 1048576).toFixed(2) + ' MB/s';
  const etaHistory = new Map();
  const eta = t => {
    if (t.status !== 'downloading' || !Number.isFinite(t.speed) || t.speed < 1024 || !t.size || t.downloaded >= t.size) {
      etaHistory.delete(t.id);
      return '--';
    }
    const raw = (t.size - t.downloaded) / t.speed;
    const prev = etaHistory.get(t.id);
    const smoothed = prev ? 0.3 * raw + 0.7 * prev : raw;
    etaHistory.set(t.id, smoothed);
    if (!Number.isFinite(smoothed) || smoothed > 99 * 3600) return '>99h';
    const s = Math.max(1, Math.ceil(smoothed));
    return s >= 3600 ? `${Math.floor(s / 3600)}h ${Math.floor(s % 3600 / 60)}m` : s >= 60 ? `${Math.floor(s / 60)}m ${s % 60}s` : `${s}s`;
  };
  const pct = (a, b) => (!Number.isFinite(a) || !Number.isFinite(b) || b <= 0 || a <= 0) ? 0 : Math.min(100, Math.max(0, a / b * 100));
  const host = t => {
    if (t.type === 'magnet') return 'DHT / trackers';
    try { return new URL(t.url).hostname; } catch (e) { return 'local file'; }
  };
  const fmtSched = ms => {
    const d = new Date(ms), now = new Date();
    const sameDay = d.toDateString() === now.toDateString();
    const time = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
    return sameDay ? time : d.toLocaleDateString([], { month: 'short', day: 'numeric' }) + ' ' + time;
  };
  const toLocalInput = ms => {
    const d = new Date(ms), pad = n => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
  };

  /* ---------- state ---------- */
  const FILTERS = [
    ['all', 'All', 'list', () => true],
    ['downloading', 'Downloading', 'down', t => t.status === 'downloading' || t.status === 'reconnecting' || t.status === 'queued'],
    ['paused', 'Paused', 'pause', t => t.status === 'paused'],
    ['completed', 'Completed', 'check', t => t.status === 'completed' || t.status === 'seeding'],
    ['torrents', 'Torrents', 'magnet', t => t.type !== 'http'],
    ['video', 'Video Downloader', 'video', null],
    ['companion', 'Phone Companion', 'link', null]
  ];
  let tasks = [], settings = {}, filter = 'all', query = '', sysAccent = null, onceShutdown = false;
  let selectMode = false;
  const selectedIds = new Set();
  const cards = new Map();          // id -> { el, refs, ... }
  const history = new Map();        // id -> speed samples
  const totalHistory = Array(120).fill(0);

  /* ---------- sparkline ---------- */
  function spark(svg, data) {
    const w = 120, h = 28, max = Math.max(...data, 1);
    const pts = data.map((v, i) => `${(i / (data.length - 1) * w).toFixed(1)},${(h - 2 - v / max * (h - 4)).toFixed(1)}`).join(' ');
    svg.innerHTML = `<polygon points="0,${h} ${pts} ${w},${h}"/><polyline points="${pts}"/>`;
  }

  /* ---------- sidebar ---------- */
  $('#nav').innerHTML = FILTERS.map(([k, label, ic]) =>
    `<button data-filter="${k}">${icon(ic)}<span>${label}</span><span class="count num"></span></button>`).join('');
  function showMainPane(mode) {
    $('#downloadsPane').hidden = mode !== 'downloads';
    $('#companionPane').hidden = mode !== 'companion';
    $('#videoPane').hidden = mode !== 'video';
    if (mode === 'companion') {
      refreshCompanionUI();
      refreshSharedFiles();
      refreshCompanionUploads();
    } else if (mode === 'video') {
      refreshVideoToolStatus();
    }
  }
  $('#nav').addEventListener('click', e => {
    const b = e.target.closest('button'); if (!b) return;
    filter = b.dataset.filter;
    showMainPane(filter === 'companion' ? 'companion' : (filter === 'video' ? 'video' : 'downloads'));
    render();
  });
  $('#searchInput').addEventListener('input', e => {
    query = e.target.value.trim().toLowerCase();
    render();
  });
  function syncSelectUI() {
    document.body.classList.toggle('select-mode', selectMode);
    $('#btnSelectMode').classList.toggle('active', selectMode);
    $('#bulkBar').hidden = !selectMode;
    $('#selCount').textContent = `${selectedIds.size} selected`;
    $('#btnBulkDelete').disabled = selectedIds.size === 0;
  }
  $('#btnSelectMode').onclick = () => {
    selectMode = !selectMode;
    if (!selectMode) selectedIds.clear();
    syncSelectUI();
    render();
  };
  $('#btnSelectAll').onclick = () => {
    tasks.forEach(t => {
      const card = cards.get(t.id);
      if (card && !card.el.hidden) selectedIds.add(t.id);
    });
    render();
  };
  $('#btnClearSelect').onclick = () => {
    selectedIds.clear();
    render();
  };
  $('#btnBulkDelete').onclick = async () => {
    const ids = [...selectedIds];
    if (!ids.length) return;
    $('#delName').textContent = `Delete ${ids.length} selected download${ids.length === 1 ? '' : 's'}?`;
    $('#delFiles').checked = false;
    if (await ask('#dlgDelete') === 'ok') {
      await run(Backend.RemoveDownloads(ids, $('#delFiles').checked));
      selectedIds.clear();
      selectMode = false;
      syncSelectUI();
    }
  };

  function fileKind(t) {
    const extMatch = (t.name || t.savePath || '').toLowerCase().match(/\.([a-z0-9]+)$/);
    const ext = extMatch ? extMatch[1] : '';
    if (['png', 'jpg', 'jpeg', 'gif', 'webp', 'svg', 'bmp', 'ico', 'avif'].includes(ext)) return { cat: 'Images', ic: 'image' };
    if (['mp4', 'mkv', 'avi', 'mov', 'webm', 'flv', 'wmv', 'm4v'].includes(ext)) return { cat: 'Video', ic: 'video' };
    if (['zip', 'rar', '7z', 'tar', 'gz', 'bz2', 'xz', 'tgz'].includes(ext)) return { cat: 'Archives', ic: 'archive' };
    if (['exe', 'msi', 'deb', 'dmg', 'apk', 'appimage', 'pkg'].includes(ext)) return { cat: 'Programs', ic: 'app' };
    if (['pdf', 'doc', 'docx', 'txt', 'md', 'csv', 'xlsx', 'xls', 'pptx', 'ppt', 'rtf'].includes(ext)) return { cat: 'Documents', ic: 'doc' };
    if (['mp3', 'flac', 'wav', 'm4a', 'aac', 'ogg', 'opus'].includes(ext)) return { cat: 'Music', ic: 'music' };
    const cat = t.category || 'Other';
    const ic = { Images: 'image', Video: 'video', Archives: 'archive', Programs: 'app', Documents: 'doc', Music: 'music' }[cat] || 'file';
    return { cat, ic };
  }

  /* ---------- task cards ---------- */
  function createCard(t) {
    const el = document.createElement('article');
    el.className = 'task'; el.dataset.id = t.id; el.draggable = true;
    const { cat, ic } = fileKind(t);
    el.innerHTML = `
      <div class="task-main" tabindex="0" role="button" aria-expanded="false">
        <input type="checkbox" class="task-check" aria-label="Select download">
        <div class="ficon" data-cat="${esc(cat)}">${icon(ic)}</div>
        <div class="tbody">
          <div class="title-row">
            <span class="fname" title="${esc(t.name)}">${esc(t.name)}</span>
            <span class="type-badge">${t.type.toUpperCase()}</span>
            <span class="source">${esc(host(t))}</span>
            <span class="status"></span>
          </div>
          <div class="bar"><i></i></div>
          <div class="segments">${t.segments.map(() => '<span><i></i></span>').join('')}</div>
          <div class="meta num"><span data-r="size"></span><span data-r="pct"></span><span data-r="speed"></span><span data-r="eta"></span><span data-r="sched" class="sched-chip" hidden></span><span data-r="err" class="err"></span></div>
        </div>
        <div class="actions"></div>
      </div>
      <div class="details"><div></div></div>`;
    const card = { el, open: false, actionsKey: '', iconKey: `${cat}:${ic}`, refs: {
      main: $('.task-main', el), check: $('.task-check', el), ficon: $('.ficon', el), fname: $('.fname', el), status: $('.status', el), bar: $('.bar>i', el), segs: $$('.segments span', el),
      actions: $('.actions', el), size: $('[data-r=size]', el), pct: $('[data-r=pct]', el), speed: $('[data-r=speed]', el),
      eta: $('[data-r=eta]', el), sched: $('[data-r=sched]', el), err: $('[data-r=err]', el), details: $('.details>div', el)
    } };
    cards.set(t.id, card);
    return card;
  }

  const isMediaFile = t => /\.(mp4|webm|mkv|mov|avi|mp3|m4a|wav|flac|aac)$/i.test(t.name || t.savePath || '');

  function actionButtons(t) {
    const b = (act, ic, label, cls = '') => `<button class="icon-btn ${cls}" data-act="${act}" title="${label}" aria-label="${label}">${icon(ic)}</button>`;
    let h = b('up', 'arrowUp', 'Move up') + b('down', 'arrowDown', 'Move down');
    if (['downloading', 'reconnecting', 'queued'].includes(t.status)) h += b('pause', 'pause', 'Pause');
    if (t.status === 'seeding') h += b('pause', 'pause', 'Stop seeding');
    if (t.status === 'paused') h += b('resume', 'play', 'Resume');
    if (t.status === 'failed') h += b('retry', 'retry', 'Retry');
    if ((t.type === 'http' || !t.type) && ['expired', 'failed', 'paused'].includes(t.status)) h += b('refresh', 'link', 'Refresh Link');
    if (t.status === 'completed' || t.status === 'seeding') {
      h += isMediaFile(t) ? b('openfile', 'play', 'Play') : b('openfile', 'external', 'Open');
    }
    return h + b('folder', 'folder', 'Open folder') + b('delete', 'trash', 'Delete', 'danger') + b('toggle', 'chevron', 'Details', 'chev');
  }

  function patchCard(card, t) {
    const r = card.refs, knownSize = Number.isFinite(t.size) && t.size > 0, p = pct(t.downloaded, t.size), now = Date.now();
    if (r.check) r.check.checked = selectedIds.has(t.id);
    const mode = t.scheduleMode || 'none';
    const isScheduled = t.status === 'queued' && (mode === 'day' || mode === 'night' || t.scheduleAt > now);
    card.el.dataset.status = t.status;
    card.el.dataset.scheduled = isScheduled ? '1' : '';
    if (r.fname && r.fname.textContent !== t.name) { r.fname.textContent = t.name; r.fname.title = t.name; }
    const fk = fileKind(t), fkKey = `${fk.cat}:${fk.ic}`;
    if (r.ficon && card.iconKey !== fkKey) {
      r.ficon.dataset.cat = fk.cat;
      r.ficon.innerHTML = icon(fk.ic);
      card.iconKey = fkKey;
    }
    r.status.textContent = isScheduled ? (mode === 'day' ? 'Day Queue' : mode === 'night' ? 'Night Queue' : 'Scheduled')
      : t.status === 'reconnecting' ? 'Reconnecting…'
      : t.status === 'expired' ? 'Link expired' : t.status[0].toUpperCase() + t.status.slice(1);
    r.bar.style.width = (knownSize ? p : (t.status === 'completed' ? 100 : 0)) + '%';
    const segs = t.segments || [];
    if (r.segs.length !== segs.length) {
      $('.segments', card.el).innerHTML = segs.map(() => '<span><i></i></span>').join('');
      r.segs = $$('.segments span', card.el);
    }
    segs.forEach((g, i) => {
      const s = r.segs[i]; if (!s) return;
      const segPct = g.size > 0 ? pct(g.done, g.size) : (t.status === 'completed' ? 100 : 0);
      s.firstChild.style.width = segPct + '%';
      s.classList.toggle('live', t.status === 'downloading' && (g.size <= 0 || g.done < g.size) && (!t.sequential || segs.findIndex(x => x.done < x.size) === i));
    });
    r.size.textContent = knownSize ? `${bytes(t.downloaded)} / ${bytes(t.size)}` : (t.status === 'completed' ? bytes(t.downloaded) : `${bytes(t.downloaded)} / Unknown`);
    r.pct.textContent = knownSize ? (p.toFixed(p > 99.999 ? 0 : 1) + '%') : (t.status === 'completed' ? '100%' : '');
    r.speed.textContent = t.status === 'downloading' ? '↓ ' + mbs(t.speed) : t.status === 'seeding' ? '↑ ' + mbs(t.upSpeed) : '';
    r.eta.textContent = t.status === 'downloading' ? 'ETA ' + eta(t) : '';
    const schedParts = [];
    if (mode === 'day') schedParts.push(`Day (${settings.dayStart || '07:00'}–${settings.dayEnd || '22:00'})`);
    else if (mode === 'night') schedParts.push(`Night (${settings.nightStart || '22:00'}–${settings.nightEnd || '07:00'})`);
    else if (t.scheduleAt > now) schedParts.push('Start ' + fmtSched(t.scheduleAt));
    if (t.scheduleStop > now && t.status !== 'completed' && t.status !== 'seeding') schedParts.push('Stop ' + fmtSched(t.scheduleStop));
    r.sched.hidden = !schedParts.length;
    if (schedParts.length) r.sched.innerHTML = icon('clock') + '<span>' + esc(schedParts.join(' · ')) + '</span>';
    r.err.textContent = t.error || '';
    // Rebuild buttons only when the status changes, so hover and focus survive the 500ms updates.
    if (card.actionsKey !== t.status) { r.actions.innerHTML = actionButtons(t); card.actionsKey = t.status; }
    if (card.open) patchDetails(card, t);
  }

  function buildDetails(card, t) {
    const torrent = t.type === 'torrent' || t.type === 'magnet';
    const done = t.status === 'completed' || t.status === 'seeding';
    const pkts = t.packets || [], segs = t.segments || [];
    card.detailsKey = `${done}:${segs.length}:${pkts.length}`;
    card.refs.details.innerHTML = `<div class="details-inner">
      <dl class="kv">
        <dt>${torrent ? 'Info-hash' : 'URL'}</dt><dd data-d="src"></dd>
        <dt data-d="mirrorRow" hidden>Active mirror</dt><dd data-d="mirror" hidden></dd>
        <dt>Save path</dt><dd>${esc(t.savePath)}</dd>
        <dt>Added</dt><dd>${new Date(t.addedAt).toLocaleString()}</dd>
        <dt data-d="schedRow" hidden>Schedule</dt><dd data-d="sched" hidden></dd>
        ${torrent ? '<dt>Seeds / Peers</dt><dd class="num" data-d="peers"></dd><dt>Uploaded</dt><dd class="num" data-d="up"></dd>' : ''}
      </dl>
      <svg class="spark spark-only big-spark" viewBox="0 0 120 28" preserveAspectRatio="none"></svg>
      <div><small>${torrent ? 'Piece groups' : 'Segments'}</small>
        <div class="seg-grid num">${t.segments.map((_, i) => `<div class="seg-cell"><span>#${i + 1}</span><span></span></div>`).join('')}</div></div>
      ${pkts.length ? `<div class="pkt-section">
        <div class="pkt-head">
          <small>Packets / Blocks <span class="num muted" data-d="pktSummary"></span></small>
          <div class="pkt-legend">
            <span><i class="dot done"></i>Done</span>
            <span><i class="dot active"></i>Active</span>
            <span><i class="dot pending"></i>Pending</span>
          </div>
        </div>
        <div class="pkt-map" role="grid" aria-label="Download packet map">
          ${pkts.map(p => `<button type="button" class="pkt-cell" data-pkt="${p.index}" data-state="${p.state}"></button>`).join('')}
        </div>
        <div class="pkt-table-wrap">
          <table class="pkt-table num">
            <thead><tr><th>#</th><th>Seg</th><th>Offset</th><th>Size</th><th>Done</th><th>State</th></tr></thead>
            <tbody>
              ${pkts.map(p => `<tr data-pkt-row="${p.index}"><td>${p.index + 1}</td><td>S${p.segment + 1}</td><td>${bytes(p.offset)}</td><td>${bytes(p.size)}</td><td data-pkt-done></td><td><span class="pkt-state" data-pkt-state></span></td></tr>`).join('')}
            </tbody>
          </table>
        </div>
      </div>` : ''}
      ${done ? `<div><small>Verify checksum</small>
        <div class="checksum">
          <select data-d="algo" aria-label="Algorithm"><option value="sha256">SHA-256</option><option value="md5">MD5</option></select>
          <input type="text" data-d="expected" placeholder="Paste the expected hash (optional)" aria-label="Expected hash">
          <button class="btn" data-act="verify">Verify</button>
        </div>
        <div class="verdict" data-d="verdict"></div></div>` : ''}
    </div>`;
  }

  function patchDetails(card, t) {
    const done = t.status === 'completed' || t.status === 'seeding';
    const pkts = t.packets || [], segs = t.segments || [];
    if (card.detailsKey !== `${done}:${segs.length}:${pkts.length}`) buildDetails(card, t);
    const d = card.refs.details, set = (k, v) => { const n = $(`[data-d=${k}]`, d); if (n) n.textContent = v; };
    set('src', t.type === 'torrent' || t.type === 'magnet' ? t.infoHash : t.url);
    const mirrorRow = $('[data-d=mirrorRow]', d), mirrorVal = $('[data-d=mirror]', d);
    if (mirrorRow && mirrorVal) {
      const mirrors = Array.isArray(t.mirrorUrls) ? t.mirrorUrls : [];
      const hasMirrors = !t.type || t.type === 'http' ? mirrors.length > 0 : false;
      mirrorRow.hidden = mirrorVal.hidden = !hasMirrors;
      if (hasMirrors) {
        const activeSrc = t.activeMirror || t.url;
        const allSources = [t.url, ...mirrors];
        const idx = allSources.findIndex(u => u && u.toLowerCase() === activeSrc.toLowerCase());
        const label = idx >= 0 ? `Source ${idx + 1}/${allSources.length}` : `1 + ${mirrors.length} mirrors`;
        mirrorVal.textContent = `${host(activeSrc)} (${label})`;
      }
    }
    set('peers', `${t.seeds} / ${t.peers}`);
    set('up', `${bytes(t.uploaded)} (ratio ${(t.size ? t.uploaded / t.size : 0).toFixed(2)})`);
    const schedParts = [];
    if (t.scheduleMode === 'day') schedParts.push(`Day window (${settings.dayStart || '07:00'}–${settings.dayEnd || '22:00'})`);
    else if (t.scheduleMode === 'night') schedParts.push(`Night window (${settings.nightStart || '22:00'}–${settings.nightEnd || '07:00'})`);
    else if (t.scheduleAt) schedParts.push('Start: ' + new Date(t.scheduleAt).toLocaleString());
    if (t.scheduleStop) schedParts.push('Stop: ' + new Date(t.scheduleStop).toLocaleString());
    const schedRow = $('[data-d=schedRow]', d), schedVal = $('[data-d=sched]', d);
    if (schedRow && schedVal) {
      schedRow.hidden = schedVal.hidden = !schedParts.length;
      schedVal.textContent = schedParts.join(' · ');
    }
    $$('.seg-cell span:last-child', d).forEach((n, i) => {
      const seg = t.segments[i];
      n.textContent = seg.size > 0 ? (pct(seg.done, seg.size).toFixed(0) + '%') : (t.status === 'completed' ? '100%' : bytes(seg.done));
    });
    if (pkts.length) {
      let doneCount = 0, activeCount = 0;
      const cells = $$('.pkt-cell', d), rows = $$('[data-pkt-row]', d);
      pkts.forEach((p, i) => {
        if (p.state === 'done') doneCount++;
        else if (p.state === 'active') activeCount++;
        const cell = cells[i], row = rows[i];
        if (cell) {
          cell.dataset.state = p.state;
          cell.title = `#${p.index + 1} · Seg ${p.segment + 1} · ${bytes(p.offset)} + ${bytes(p.size)} · ${pct(p.done, p.size).toFixed(0)}% (${p.state})`;
        }
        if (row) {
          row.dataset.state = p.state;
          $('[data-pkt-done]', row).textContent = `${bytes(p.done)} (${pct(p.done, p.size).toFixed(0)}%)`;
          const st = $('[data-pkt-state]', row);
          st.textContent = p.state;
          st.dataset.state = p.state;
        }
      });
      set('pktSummary', `(${doneCount}/${pkts.length} done${activeCount ? `, ${activeCount} active` : ''})`);
    }
    const svg = $('.big-spark', d);
    const drawSpark = t.status === 'downloading' && settings.showSparkline !== false && !document.hidden;
    svg.style.display = drawSpark ? '' : 'none';
    if (drawSpark) spark(svg, history.get(t.id) || [0, 0]);
  }

  function toggle(id) {
    const card = cards.get(id), t = tasks.find(x => x.id === id);
    card.open = !card.open;
    if (card.open) patchDetails(card, t);
    card.el.classList.toggle('open', card.open);
    card.refs.main.setAttribute('aria-expanded', card.open);
  }

  /* ---------- render ---------- */
  function render() {
    const list = $('#list');
    const ids = new Set(tasks.map(t => t.id));
    cards.forEach((c, id) => {
      if (ids.has(id)) return;
      cards.delete(id); history.delete(id); etaHistory.delete(id); selectedIds.delete(id);
      c.el.classList.add('leaving'); setTimeout(() => c.el.remove(), 200);
    });
    const activeFilter = FILTERS.find(f => f[0] === filter);
    const test = (activeFilter && activeFilter[3]) || (() => false);
    let prev = null, shown = 0;
    const visibleCards = [];
    if (filter !== 'companion') {
      tasks.forEach(t => {
        const card = cards.get(t.id) || createCard(t);
        patchCard(card, t);
        const visible = test(t) && (!query || t.name.toLowerCase().includes(query));
        card.el.hidden = !visible;
        if (visible) { shown++; visibleCards.push(card); }
        let expected = prev ? prev.nextElementSibling : list.firstElementChild;
        while (expected && expected.classList.contains('leaving')) expected = expected.nextElementSibling;
        if (expected !== card.el) list.insertBefore(card.el, expected);
        prev = card.el;
      });
      visibleCards.forEach((c, i) => {
        const up = $('[data-act=up]', c.refs.actions), dn = $('[data-act=down]', c.refs.actions);
        if (up) up.disabled = i === 0;
        if (dn) dn.disabled = i === visibleCards.length - 1;
      });
    }
    $$('#nav button').forEach(b => {
      const f = FILTERS.find(x => x[0] === b.dataset.filter);
      b.classList.toggle('active', f[0] === filter);
      $('.count', b).textContent = f[3] ? tasks.filter(f[3]).length : '';
    });
    if (filter !== 'companion') {
      $('#viewTitle').textContent = filter === 'all' ? 'All downloads' : activeFilter[1];
      $('#viewCount').textContent = shown + (shown === 1 ? ' item' : ' items');
      $('#empty').hidden = shown > 0;
    }
    const down = tasks.reduce((s, t) => s + t.speed, 0);
    $('#sumActive').textContent = tasks.filter(t => t.status === 'downloading').length;
    $('#sumDown').textContent = $('#topSpeed').textContent = mbs(down);
    $('#sumUp').textContent = mbs(tasks.reduce((s, t) => s + t.upSpeed, 0));
    syncSelectUI();
  }

  let pendingRender = false;
  function onUpdate(next) {
    tasks = next || [];
    if (document.hidden) {
      pendingRender = true;
      return;
    }
    render();
  }
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden && pendingRender) {
      pendingRender = false;
      render();
    }
  });
  // Sample on a fixed clock so extra updates (pause, delete) don't distort the chart.
  setInterval(() => {
    totalHistory.push(tasks.reduce((s, t) => s + t.speed, 0)); totalHistory.shift();
    if (!document.hidden && settings.showSparkline !== false) spark($('#topSpark'), totalHistory);
    tasks.forEach(t => {
      const h = history.get(t.id) || Array(60).fill(0);
      h.push(t.speed); h.shift(); history.set(t.id, h);
    });
  }, 500);

  /* ---------- drag & drop prioritization ---------- */
  let dragId = null, dropTarget = null, dropPos = '';
  function clearDrop() {
    if (dropTarget) dropTarget.classList.remove('drop-before', 'drop-after');
    dropTarget = null; dropPos = '';
  }
  $('#list').addEventListener('dragstart', e => {
    if (e.target.closest('button, input, select, textarea, .details-inner')) { e.preventDefault(); return; }
    const el = e.target.closest('.task'); if (!el) return;
    dragId = el.dataset.id;
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', dragId);
    requestAnimationFrame(() => el.classList.add('dragging'));
  });
  $('#list').addEventListener('dragover', e => {
    if (!dragId) return;
    const el = e.target.closest('.task');
    if (!el || el.dataset.id === dragId) { clearDrop(); return; }
    e.preventDefault();
    e.dataTransfer.dropEffect = 'move';
    const rect = el.getBoundingClientRect();
    const pos = e.clientY < rect.top + rect.height / 2 ? 'before' : 'after';
    if (dropTarget !== el || dropPos !== pos) {
      clearDrop(); dropTarget = el; dropPos = pos;
      el.classList.add(pos === 'before' ? 'drop-before' : 'drop-after');
    }
  });
  $('#list').addEventListener('dragleave', e => {
    if (!$('#list').contains(e.relatedTarget)) clearDrop();
  });
  $('#list').addEventListener('drop', e => {
    e.preventDefault();
    if (dragId && dropTarget && dropTarget.dataset.id !== dragId) {
      const targetId = dropTarget.dataset.id, pos = dropPos;
      clearDrop();
      run(Backend.PrioritizeDownload(dragId, `${pos}:${targetId}`));
    } else clearDrop();
  });
  $('#list').addEventListener('dragend', () => {
    $$('.task.dragging', $('#list')).forEach(x => x.classList.remove('dragging'));
    clearDrop(); dragId = null;
  });

  /* ---------- list actions ---------- */
  $('#list').addEventListener('click', async e => {
    const el = e.target.closest('.task'); if (!el) return;
    const id = el.dataset.id, t = tasks.find(x => x.id === id); if (!t) return;
    if (e.target.classList.contains('task-check')) {
      if (e.target.checked) selectedIds.add(id); else selectedIds.delete(id);
      syncSelectUI();
      return;
    }
    const pktCell = e.target.closest('[data-pkt]');
    if (pktCell) {
      const row = $(`[data-pkt-row="${pktCell.dataset.pkt}"]`, el);
      if (row) {
        row.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
        row.classList.remove('flash'); void row.offsetWidth; row.classList.add('flash');
      }
      return;
    }
    const btn = e.target.closest('[data-act]');
    if (!btn) { if (e.target.closest('.task-main')) toggle(id); return; }
    const act = btn.dataset.act;
    if (act === 'toggle') toggle(id);
    if (act === 'up') run(Backend.PrioritizeDownload(id, 'up'));
    if (act === 'down') run(Backend.PrioritizeDownload(id, 'down'));
    if (act === 'pause') run(Backend.PauseDownload(id));
    if (act === 'resume') run(Backend.ResumeDownload(id));
    if (act === 'retry') run(Backend.RetryDownload(id));
    if (act === 'openfile') run(Backend.OpenDownloadedFile(id));
    if (act === 'folder') run(Backend.OpenDownloadFolder(id));
    if (act === 'delete') {
      $('#delName').textContent = t.name; $('#delFiles').checked = false;
      if (await ask('#dlgDelete') === 'ok') run(Backend.RemoveDownload(id, $('#delFiles').checked));
    }
    if (act === 'refresh') {
      openRefreshLinkDialog(t);
    }
    if (act === 'verify') {
      const out = $('[data-d=verdict]', el), algo = $('[data-d=algo]', el).value, expected = $('[data-d=expected]', el).value;
      out.className = 'verdict'; out.textContent = 'Computing…'; btn.disabled = true;
      try {
        const r = await Backend.VerifyChecksum(id, algo, expected);
        out.className = 'verdict ' + (r.match === true ? 'ok' : r.match === false ? 'bad' : '');
        out.textContent = (r.match === true ? '✓ Match: ' : r.match === false ? '✗ Mismatch. Actual: ' : 'Computed: ') + r.actual
          + (Backend.isMock ? ' (simulated hash)' : '');
      } catch (err) { out.className = 'verdict bad'; out.textContent = String(err); }
      btn.disabled = false;
    }
  });
  $('#list').addEventListener('keydown', e => {
    if (!e.target.classList.contains('task-main') || (e.key !== 'Enter' && e.key !== ' ')) return;
    e.preventDefault(); toggle(e.target.closest('.task').dataset.id);
  });

  /* ---------- helpers: errors, dialogs, toasts ---------- */
  const run = p => Promise.resolve(p).catch(err => toast('Something went wrong', String(err)));
  const ask = sel => new Promise(resolve => {
    const d = $(sel);
    d.returnValue = '';
    d.addEventListener('close', () => resolve(d.returnValue), { once: true });
    d.showModal();
  });
  $$('[data-close]').forEach(b => b.addEventListener('click', () => b.closest('dialog').close(b.value || 'cancel')));
  $('#conflictName').addEventListener('keydown', e => {
    if (e.key === 'Enter') { e.preventDefault(); $('#dlgDuplicateConflict').close('rename'); }
  });

  let refreshTargetId = '';
  function openRefreshLinkDialog(t) {
    refreshTargetId = t.id;
    $('#inRefreshLinkURL').value = t.url || '';
    const errEl = $('#refreshLinkError');
    errEl.hidden = true; errEl.textContent = '';
    if ($('#inRefreshLinkHeaders')) $('#inRefreshLinkHeaders').value = '';
    $('#btnRefreshLink').disabled = false;
    $('#btnRefreshLink').textContent = 'Verify & Resume';
    $('#dlgRefreshLink').showModal();
    $('#inRefreshLinkURL').focus();
    $('#inRefreshLinkURL').select();
  }
  $('#formRefreshLink').onsubmit = async e => {
    e.preventDefault();
    const url = normalizeUrl($('#inRefreshLinkURL').value);
    const headers = $('#inRefreshLinkHeaders') ? $('#inRefreshLinkHeaders').value.trim() : '';
    const errEl = $('#refreshLinkError');
    if (url && !/^https?:\/\//i.test(url)) {
      errEl.textContent = 'Enter a valid http or https URL.';
      errEl.hidden = false;
      return;
    }
    errEl.hidden = true;
    const btn = $('#btnRefreshLink');
    btn.disabled = true;
    btn.textContent = 'Verifying…';
    try {
      if (Backend.ReLinkDownload) {
        await Backend.ReLinkDownload(refreshTargetId, url, headers);
      } else {
        await Backend.RefreshTaskURL(refreshTargetId, url);
      }
      $('#dlgRefreshLink').close();
      toast('Link refreshed', 'Download verified and resumed.');
    } catch (err) {
      errEl.textContent = String(err);
      errEl.hidden = false;
    } finally {
      btn.disabled = false;
      btn.textContent = 'Verify & Resume';
    }
  };

  function toast(title, message, actions = [], ms = 4500) {
    const box = $('#toasts'), el = document.createElement('div');
    el.className = 'toast';
    el.innerHTML = `<b>${esc(title)}</b><p>${esc(message)}</p>`;
    const close = () => { el.remove(); if (!box.children.length && box.matches(':popover-open')) box.hidePopover(); };
    if (actions.length) {
      const row = document.createElement('div'); row.className = 'inline';
      actions.forEach(([label, fn, cls]) => {
        const b = document.createElement('button');
        b.className = 'btn small ' + (cls || ''); b.textContent = label;
        b.onclick = () => { close(); if (fn) fn(); };
        row.append(b);
      });
      el.append(row);
    }
    box.append(el);
    while (box.children.length > 3) box.firstElementChild.remove();
    // Re-open so toasts stay above any open modal.
    if (box.showPopover) { if (box.matches(':popover-open')) box.hidePopover(); box.showPopover(); }
    setTimeout(close, ms);
  }

  /* ---------- theme and preferences ---------- */
  function applyAccent(s) {
    const hex = s.accentMode === 'system' ? (sysAccent || s.accentColor || '#3b6cf6') : (s.accentColor || '#3b6cf6');
    const root = document.documentElement;
    root.style.setProperty('--accent', hex);
    root.style.setProperty('--accent-soft', `color-mix(in srgb, ${hex} 14%, transparent)`);
  }
  function applySettings(s) {
    document.documentElement.dataset.theme = s.theme;
    try { localStorage.setItem('fg.theme', s.theme); } catch (e) {}
    applyAccent(s);
    document.body.classList.toggle('compact', s.compact);
    document.body.classList.toggle('no-segments', !s.showSegments);
    document.body.classList.toggle('no-spark', !s.showSparkline);
    $('#btnTheme').innerHTML = icon(s.theme === 'dark' ? 'sun' : 'moon');
    // In Wails, also sync the native window chrome.
    if (!Backend.isMock && window.runtime) (s.theme === 'dark' ? window.runtime.WindowSetDarkTheme : window.runtime.WindowSetLightTheme)?.();
    renderSpeedSelect(s.downLimit);
    const sideBoost = $('#sideBoostToggle');
    if (sideBoost) sideBoost.checked = !!s.boostSpeed;
    const badge = $('#schedBadge');
    badge.textContent = s.autoShutdown ? 'Auto-shutdown armed' : onceShutdown ? 'One-time shutdown armed' : `Day ${s.dayStart || '07:00'} · Night ${s.nightStart || '22:00'}`;
    badge.classList.toggle('on', !!(s.autoShutdown || onceShutdown));
  }
  function renderSpeedSelect(current) {
    const opts = [0, 500, 2048, 5120];
    if (!opts.includes(current)) opts.push(current);
    $('#speedLimit').innerHTML = opts.map(v =>
      `<option value="${v}">${v === 0 ? 'Unlimited' : v >= 1024 && v % 1024 === 0 ? v / 1024 + ' MB/s' : v + ' KB/s'}</option>`).join('');
    $('#speedLimit').value = current;
  }
  async function save(patch) {
    settings = await Backend.SaveSettings({ ...settings, ...patch });
    applySettings(settings);
  }
  $('#btnTheme').onclick = () => run(save({ theme: settings.theme === 'dark' ? 'light' : 'dark' }));
  $('#speedLimit').onchange = e => run(save({ downLimit: Number(e.target.value) }));
  $('#sideBoostToggle').onchange = e => run(Backend.SetBoostSpeed(e.target.checked));
  $('#btnThrottleOverride').onclick = () => run(Backend.OverrideAutoThrottle());

  let bwRange = '30d', bwDays = [];
  async function loadAnalytics() {
    try {
      const st = await Backend.GetBandwidthStats(bwRange);
      $('#bwTotalDown').textContent = bytes(st.totalDown);
      $('#bwTotalUp').textContent = bytes(st.totalUp);
      const boostPct = st.totalDown > 0 ? Math.min(100, st.totalBoost / st.totalDown * 100) : 0;
      $('#bwBoostShare').textContent = boostPct.toFixed(0) + '%';
      $('#bwCapStatus').textContent = st.dataCapGB > 0
        ? `${bytes(st.monthDown)} / ${st.dataCapGB} GB (${st.capPct.toFixed(0)}%)`
        : 'Unlimited';

      const days = bwDays = st.days || [];
      const svg = $('#bwChart');
      const w = 640, h = 190, padL = 12, padR = 12, padT = 14, padB = 22, chartH = h - padT - padB;
      const max = Math.max(...days.map(d => d.downloaded), 1);
      $('#bwPeakLabel').textContent = `Peak: ${bytes(max > 1 ? max : 0)}/day`;
      $('#bwHoverReadout').textContent = 'Hover chart to inspect daily usage';

      const gridYs = [0.25, 0.5, 0.75, 1].map(f => (padT + chartH * (1 - f)).toFixed(1));
      const grid = gridYs.map(y => `<line x1="${padL}" y1="${y}" x2="${w - padR}" y2="${y}" stroke="var(--border)" stroke-dasharray="3 3" stroke-width="1"/>`).join('');

      const n = days.length || 1;
      const step = (w - padL - padR) / n;
      const barW = Math.max(2, step - 2);
      const pts = days.map((d, i) => {
        const cx = padL + i * step + barW / 2;
        const cy = padT + chartH - (d.downloaded / max) * chartH;
        return `${cx.toFixed(1)},${cy.toFixed(1)}`;
      }).join(' ');
      const areaPts = days.length
        ? `${(padL + barW / 2).toFixed(1)},${padT + chartH} ${pts} ${(padL + (n - 1) * step + barW / 2).toFixed(1)},${padT + chartH}`
        : '';

      const bars = days.map((d, i) => {
        const x = padL + i * step;
        const bh = Math.max(d.downloaded > 0 ? 2 : 0, (d.downloaded / max) * chartH);
        const bsh = Math.max(d.boostBytes > 0 ? 2 : 0, (d.boostBytes / max) * chartH);
        return `<rect x="${x.toFixed(1)}" y="${(padT + chartH - bh).toFixed(1)}" width="${barW.toFixed(1)}" height="${bh.toFixed(1)}" rx="2" fill="url(#bwGrad)"/>`
          + (bsh > 0 ? `<rect x="${x.toFixed(1)}" y="${(padT + chartH - bsh).toFixed(1)}" width="${barW.toFixed(1)}" height="${bsh.toFixed(1)}" rx="2" fill="var(--violet)" opacity="0.9"/>` : '');
      }).join('');

      const firstLbl = days.length ? days[0].date.slice(5) : '';
      const lastLbl = days.length ? days[days.length - 1].date.slice(5) : '';
      svg.innerHTML = `<defs><linearGradient id="bwGrad" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="var(--accent)" stop-opacity="0.95"/><stop offset="100%" stop-color="var(--accent)" stop-opacity="0.35"/></linearGradient><linearGradient id="bwArea" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="var(--accent)" stop-opacity="0.18"/><stop offset="100%" stop-color="var(--accent)" stop-opacity="0"/></linearGradient></defs>`
        + grid
        + (areaPts ? `<polygon points="${areaPts}" fill="url(#bwArea)"/>` : '')
        + bars
        + `<text x="${padL}" y="${h - 6}" fill="var(--muted)" font-size="10">${esc(firstLbl)}</text>`
        + `<text x="${w - padR}" y="${h - 6}" text-anchor="end" fill="var(--muted)" font-size="10">${esc(lastLbl)}</text>`
        + `<line id="bwCrosshair" x1="0" y1="${padT}" x2="0" y2="${padT + chartH}" stroke="var(--text)" stroke-opacity="0.45" stroke-dasharray="2 2" visibility="hidden"/>`;
    } catch (err) { toast('Analytics error', String(err)); }
  }
  $('#bwChart').addEventListener('mousemove', e => {
    if (!bwDays.length) return;
    const svg = $('#bwChart'), rect = svg.getBoundingClientRect();
    const relX = ((e.clientX - rect.left) / rect.width) * 640;
    const padL = 12, padR = 12, step = (640 - padL - padR) / bwDays.length;
    const idx = Math.max(0, Math.min(bwDays.length - 1, Math.floor((relX - padL) / step)));
    const d = bwDays[idx];
    const cx = padL + idx * step + Math.max(2, step - 2) / 2;
    const ch = $('#bwCrosshair');
    if (ch) { ch.setAttribute('x1', cx.toFixed(1)); ch.setAttribute('x2', cx.toFixed(1)); ch.setAttribute('visibility', 'visible'); }
    $('#bwHoverReadout').textContent = `${d.date}: ↓ ${bytes(d.downloaded)} (Boost ${bytes(d.boostBytes)}) · ↑ ${bytes(d.uploaded)}`;
  });
  $('#bwChart').addEventListener('mouseleave', () => {
    const ch = $('#bwCrosshair');
    if (ch) ch.setAttribute('visibility', 'hidden');
    $('#bwHoverReadout').textContent = 'Hover chart to inspect daily usage';
  });
  $('#btnAnalytics').onclick = () => { $('#dlgAnalytics').showModal(); loadAnalytics(); };
  $$('[data-bwrange]').forEach(b => b.onclick = () => {
    bwRange = b.dataset.bwrange;
    $$('[data-bwrange]').forEach(x => x.classList.toggle('active', x === b));
    loadAnalytics();
  });
  $('#btnPauseAll').onclick = () => run(Backend.PauseAll());
  $('#btnResumeAll').onclick = () => run(Backend.ResumeAll());

  /* ---------- settings window ---------- */
  const form = $('#formSettings');
  const fields = () => $$('[name]', form);
  const fillForm = s => {
    fields().forEach(f => { if (f.type === 'checkbox') f.checked = !!s[f.name]; else f.value = s[f.name] ?? ''; });
    const useSys = (s.accentMode || 'system') === 'system';
    $('#setAccentSystem').checked = useSys;
    $$('.swatch', form).forEach(b => b.classList.toggle('active', b.dataset.swatch.toLowerCase() === String(s.accentColor || '').toLowerCase()));
  };
  const readForm = () => {
    const raw = Object.fromEntries(fields().map(f => {
      if (f.type === 'checkbox') return [f.name, f.checked];
      if (f.type !== 'number') return [f.name, f.value];
      const n = f.value === '' ? settings[f.name] : Number(f.value);
      return [f.name, Math.min(f.max === '' ? Infinity : +f.max, Math.max(+f.min || 0, n))];
    }));
    return {
      ...raw,
      tray: raw.trayMode === 'on',
      accentMode: $('#setAccentSystem').checked ? 'system' : 'custom'
    };
  };
  $('#setAccentSystem').onchange = async e => {
    if (e.target.checked) sysAccent = await Backend.GetSystemAccentColor().catch(() => sysAccent || '#3b6cf6');
    applySettings({ ...settings, ...readForm() });
  };
  form.accentColor.addEventListener('input', () => {
    $('#setAccentSystem').checked = false;
    $$('.swatch', form).forEach(x => x.classList.toggle('active', x.dataset.swatch.toLowerCase() === form.accentColor.value.toLowerCase()));
    applySettings({ ...settings, ...readForm() });
  });
  $$('.swatch', form).forEach(b => b.onclick = () => {
    $('#setAccentSystem').checked = false;
    form.accentColor.value = b.dataset.swatch;
    $$('.swatch', form).forEach(x => x.classList.toggle('active', x === b));
    applySettings({ ...settings, ...readForm() });
  });
  function showTab(name) {
    $$('#setTabs button').forEach(b => b.classList.toggle('active', b.dataset.tab === name));
    $$('[data-pane]', form).forEach(p => p.hidden = p.dataset.pane !== name);
  }
  $('#setTabs').onclick = e => { if (e.target.dataset.tab) showTab(e.target.dataset.tab); };
  $('#btnSettings').onclick = async () => {
    fillForm(settings); showTab('appearance'); $('#dlgSettings').showModal();
    const st = await Backend.GetExtensionStatus();
    $('#extDot').classList.toggle('ok', st.connected);
    $('#extStatus').textContent = st.connected ? `Listening on port ${st.port}${Backend.isMock ? ' (simulated)' : ''}` : 'Extension not connected';
    refreshMagnetStatus();
  };
  async function refreshCompanionUI(stOverride) {
    if (Backend.isMock || !$('#companionCard')) return;
    try {
      const st = stOverride || await Backend.GetCompanionStatus();
      $('#companionEnabled').checked = !!st.enabled;
      $('#companionPinRequired').checked = !!st.pinRequired;
      $('#companionPort').value = st.port || 6890;
      $('#companionPIN').value = st.pin || '------';
      $('#companionDot').classList.toggle('ok', !!st.enabled);
      $('#companionStatus').textContent = st.enabled ? `Active on ${st.url}` : 'Server Off';
      $('#companionPair').hidden = !st.enabled;
      $('#companionURL').textContent = st.url || '';
      if (st.enabled) {
        const svg = await Backend.GetCompanionQRSVG();
        $('#companionQR').innerHTML = svg || '';
      } else {
        $('#companionQR').innerHTML = '';
      }
    } catch (_) {}
  }
  async function refreshSharedFiles(listOverride) {
    const box = $('#companionSharedList');
    if (!box || Backend.isMock) return;
    try {
      const list = listOverride || await Backend.ListCompanionSharedFiles();
      if (!list || !list.length) {
        box.innerHTML = '<small class="muted">No files shared yet.</small>';
        return;
      }
      box.innerHTML = list.map(f => `<div class="shared-row">
        <div class="s-info"><span class="s-name" title="${esc(f.name)}">${esc(f.name)}</span><small class="muted num">${bytes(f.size)}</small></div>
        <div class="s-acts"><button type="button" class="icon-btn danger" data-unshare="${esc(f.id)}" title="Remove">${icon('trash')}</button></div>
      </div>`).join('');
    } catch (_) {}
  }
  async function refreshCompanionUploads(listOverride) {
    const box = $('#companionUploadsList');
    if (!box || Backend.isMock) return;
    try {
      const list = listOverride || await Backend.ListCompanionUploads();
      if (!list || !list.length) {
        box.innerHTML = '<small class="muted">No files received from phone yet.</small>';
        return;
      }
      box.innerHTML = list.map(f => `<div class="shared-row">
        <div class="s-info"><span class="s-name" title="${esc(f.name)}">${esc(f.name)}</span><small class="muted num">${bytes(f.size)}</small></div>
        <div class="s-acts">
          <button type="button" class="icon-btn" data-up-open="${esc(f.name)}" title="Open">${icon('external')}</button>
          <button type="button" class="icon-btn" data-up-folder="${esc(f.name)}" title="Open folder">${icon('folder')}</button>
          <button type="button" class="icon-btn danger" data-up-del="${esc(f.name)}" title="Delete">${icon('trash')}</button>
        </div>
      </div>`).join('');
    } catch (_) {}
  }
  $('#btnCopyCompanionURL').onclick = async () => {
    const u = $('#companionURL') ? $('#companionURL').textContent : '';
    if (!u) return;
    try { await navigator.clipboard.writeText(u); toast('URL copied', u); } catch (_) {}
  };
  $('#btnOpenCompanionUploads').onclick = () => run(Backend.OpenCompanionUploadFolder(''));
  $('#btnRefreshUploads').onclick = () => refreshCompanionUploads();
  $('#companionUploadsList').onclick = async e => {
    const btn = e.target.closest('button');
    if (!btn) return;
    if (btn.dataset.upOpen) await run(Backend.OpenCompanionUpload(btn.dataset.upOpen));
    else if (btn.dataset.upFolder) await run(Backend.OpenCompanionUploadFolder(btn.dataset.upFolder));
    else if (btn.dataset.upDel) {
      try {
        const list = await Backend.DeleteCompanionUpload(btn.dataset.upDel);
        await refreshCompanionUploads(list);
      } catch (err) { toast('Delete failed', String(err)); }
    }
  };
  async function toggleCompanion() {
    const enabled = $('#companionEnabled').checked;
    const port = Math.min(65535, Math.max(1024, Number($('#companionPort').value) || 6890));
    try {
      const st = await Backend.SetCompanionEnabled(enabled, port);
      await refreshCompanionUI(st);
      toast(enabled ? 'Phone Companion enabled' : 'Phone Companion stopped', enabled ? `Open ${st.url} on your phone.` : 'LAN server stopped.');
    } catch (err) {
      $('#companionEnabled').checked = !enabled;
      toast('Phone Companion error', String(err));
    }
  }
  $('#companionEnabled').onchange = toggleCompanion;
  $('#companionPort').onchange = () => { if ($('#companionEnabled').checked) toggleCompanion(); };
  $('#companionPinRequired').onchange = async () => {
    const req = $('#companionPinRequired').checked;
    try {
      const st = await Backend.SetCompanionPinRequired(req);
      await refreshCompanionUI(st);
      toast(req ? 'PIN lock enabled' : 'PIN lock disabled', req ? 'Phone sessions now require the 6-digit PIN.' : 'LAN access unlocked without PIN.');
    } catch (err) {
      $('#companionPinRequired').checked = !req;
      toast('Phone Companion error', String(err));
    }
  };
  $('#btnRotatePIN').onclick = async () => {
    try {
      const st = await Backend.RotateCompanionPIN();
      await refreshCompanionUI(st);
      toast('PIN rotated', 'Existing phone sessions have been locked.');
    } catch (err) { toast('Rotate PIN failed', String(err)); }
  };
  $('#btnShareCompanionFile').onclick = async () => {
    try {
      const list = await Backend.PickAndShareCompanionFile();
      await refreshSharedFiles(list);
    } catch (err) { toast('Share failed', String(err)); }
  };
  $('#companionSharedList').onclick = async e => {
    const btn = e.target.closest('button[data-unshare]');
    if (!btn) return;
    try {
      const list = await Backend.RemoveCompanionSharedFile(btn.dataset.unshare);
      await refreshSharedFiles(list);
    } catch (_) {}
  };
  async function refreshMagnetStatus() {
    const dot = $('#magnetDot'), txt = $('#magnetStatus');
    if (!dot || !txt || Backend.isMock) return;
    try {
      const ok = await Backend.IsMagnetHandlerRegistered();
      dot.classList.toggle('ok', !!ok);
      txt.textContent = ok ? 'Magnet & .torrent handler: Registered' : 'Magnet & .torrent handler: Not registered';
    } catch (_) {
      txt.textContent = 'Magnet & .torrent handler: Unavailable';
    }
  }
  $('#btnRegMagnet').onclick = async () => {
    try {
      await Backend.RegisterMagnetHandler();
      await refreshMagnetStatus();
      toast('Handlers registered', 'Argon can now be selected in Windows "Open with" / Default Apps for magnet: and .torrent.');
    } catch (err) { toast('Registration failed', String(err)); }
  };
  $('#btnUnregMagnet').onclick = async () => {
    try {
      await Backend.UnregisterMagnetHandler();
      await refreshMagnetStatus();
      toast('Handlers unregistered', 'Removed Argon magnet: and .torrent associations.');
    } catch (err) { toast('Unregister failed', String(err)); }
  };
  // Appearance changes preview live; closing without saving restores them.
  form.addEventListener('change', e => { if (e.target.closest('[data-pane=appearance]')) applySettings({ ...settings, ...readForm() }); });
  $('#dlgSettings').addEventListener('close', () => applySettings(settings));
  form.onsubmit = async e => {
    e.preventDefault();
    await run(save(readForm()));
    $('#dlgSettings').close(); toast('Settings saved', 'Your preferences have been applied.');
  };
  $('#btnReset').onclick = async () => {
    const d = await Backend.GetDefaultSettings();
    fillForm(d); applySettings(d);
    toast('Defaults restored in the form', 'Press Save Settings to keep them.');
  };
  $('#btnBrowseDefault').onclick = async () => {
    const dir = await Backend.SelectFolder(form.saveDir.value); if (dir) form.saveDir.value = dir;
  };
  $('#btnOpenLog').onclick = () => run(Backend.OpenLogFile());
  function renderMarkdown(md) {
    const raw = String(md || '').trim();
    if (!raw) return '<p class="muted">No release notes provided.</p>';
    const inline = s => esc(s)
      .replace(/`([^`]+)`/g, '<code>$1</code>')
      .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
      .replace(/\*([^*]+)\*/g, '<em>$1</em>')
      .replace(/\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)/g, '<a href="$2" data-exturl="$2">$1</a>');
    const lines = raw.replace(/\r\n/g, '\n').split('\n');
    const out = [];
    let inList = false, inCode = false, codeBuf = [];
    const closeList = () => { if (inList) { out.push('</ul>'); inList = false; } };
    for (const line of lines) {
      if (/^```/.test(line.trim())) {
        closeList();
        if (inCode) {
          out.push('<pre><code>' + esc(codeBuf.join('\n')) + '</code></pre>');
          codeBuf = [];
          inCode = false;
        } else {
          inCode = true;
        }
        continue;
      }
      if (inCode) { codeBuf.push(line); continue; }
      const h = line.match(/^(#{1,3})\s+(.*)$/);
      if (h) {
        closeList();
        const tag = h[1].length === 1 ? 'h3' : h[1].length === 2 ? 'h4' : 'h5';
        out.push(`<${tag}>${inline(h[2])}</${tag}>`);
        continue;
      }
      const li = line.match(/^\s*[-*]\s+(.*)$/);
      if (li) {
        if (!inList) { out.push('<ul>'); inList = true; }
        out.push(`<li>${inline(li[1])}</li>`);
        continue;
      }
      closeList();
      if (line.trim() === '') continue;
      out.push(`<p>${inline(line)}</p>`);
    }
    if (inCode) out.push('<pre><code>' + esc(codeBuf.join('\n')) + '</code></pre>');
    closeList();
    return out.join('');
  }

  let pendingUpdate = null;
  function resetUpdateProgress() {
    $('#updateProgWrap').hidden = true;
    $('#updateProgBar').classList.remove('indeterminate');
    $('#updateProgBar').style.width = '0%';
    $('#updateProgText').textContent = '0%';
  }
  function showUpdateModal(info) {
    pendingUpdate = info;
    $('#updateVerBadge').textContent = info.latestVersion;
    $('#updateSummary').textContent = `A new version (${info.latestVersion}) is available. You are on ${info.currentVersion}.`;
    const comps = Array.isArray(info.components) ? info.components : [];
    const compEl = $('#updateComponents');
    if (comps.length > 1) {
      compEl.hidden = false;
      compEl.textContent = 'Included updates: ' + comps.map(c => `${c.name} (${c.assetName})`).join(' + ');
      $('#btnUpdateNow').textContent = 'Update All';
    } else {
      compEl.hidden = true;
      compEl.textContent = '';
      $('#btnUpdateNow').textContent = 'Update Now';
    }
    $('#updateNotes').innerHTML = renderMarkdown(info.releaseNotes);
    resetUpdateProgress();
    $('#btnUpdateNow').disabled = false;
    $('#btnUpdateLater').disabled = false;
    if (!$('#dlgUpdate').open) $('#dlgUpdate').showModal();
  }
  $('#updateNotes').addEventListener('click', e => {
    const a = e.target.closest('a[data-exturl]');
    if (!a) return;
    e.preventDefault();
    run(Backend.OpenExternalURL(a.dataset.exturl));
  });
  $('#btnCheckUpdates').onclick = async () => {
    const btn = $('#btnCheckUpdates'), msg = $('#updateCheckMsg');
    btn.disabled = true; msg.hidden = false; msg.textContent = 'Checking for updates…';
    try {
      const info = await Backend.CheckForUpdates();
      if (info && info.available) {
        msg.textContent = `Update available: ${info.latestVersion}`;
        showUpdateModal(info);
      } else {
        msg.textContent = `You are up to date (${(info && info.currentVersion) || 'v1.1.1'}).`;
      }
    } catch (err) {
      msg.textContent = 'Update check failed: ' + err;
    } finally {
      btn.disabled = false;
    }
  };
  $('#btnUpdateNow').onclick = async () => {
    if (!pendingUpdate || !pendingUpdate.assetURL) return;
    $('#btnUpdateNow').disabled = true;
    $('#btnUpdateLater').disabled = true;
    $('#updateProgWrap').hidden = false;
    $('#updateProgBar').classList.add('indeterminate');
    $('#updateProgBar').style.width = '100%';
    $('#updateProgText').textContent = 'Starting download…';
    try {
      if (Backend.DownloadAndInstallBundledUpdate) {
        await Backend.DownloadAndInstallBundledUpdate(pendingUpdate);
      } else {
        await Backend.DownloadAndInstallUpdate(pendingUpdate.assetURL);
      }
      resetUpdateProgress();
    } catch (err) {
      toast('Update failed', String(err));
      resetUpdateProgress();
      $('#btnUpdateNow').disabled = false;
      $('#btnUpdateLater').disabled = false;
    }
  };
  $('#btnDownloadExt').onclick = async () => {
    const btn = $('#btnDownloadExt');
    btn.disabled = true;
    try {
      const b64 = await Backend.GetExtensionZipBase64();
      const bin = atob(b64);
      const arr = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) arr[i] = bin.charCodeAt(i);
      const blob = new Blob([arr], { type: 'application/zip' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = 'Argon-Download-Manager-Extension.zip';
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
      toast('Extension ZIP ready', 'Extract Argon-Download-Manager-Extension.zip and load it in your browser.');
    } catch (err) {
      toast('Extension export failed', String(err));
    } finally {
      btn.disabled = false;
    }
  };
  $('#btnOpenExt').onclick = () => run(Backend.OpenExtensionFolder());
  $('#btnCopyExtUrl').onclick = async () => {
    try {
      await navigator.clipboard.writeText('chrome://extensions');
      toast('Copied', 'Paste chrome://extensions (or edge://extensions) in your browser.');
    } catch (err) {
      toast('Extensions URL', 'Open chrome://extensions or edge://extensions in your browser.');
    }
  };
  $$('[data-exturl]', form).forEach(a => a.onclick = e => {
    e.preventDefault();
    run(Backend.OpenExternalURL(a.dataset.exturl));
  });

  /* ---------- new download ---------- */
  let newTab = 'single', torrent = null, inspected = null, inspectSeq = 0, inspectTimer, inspectState = 'idle', inspectPromise = null;
  function normalizeUrl(raw) {
    const s = String(raw || '').trim();
    if (!s) return '';
    if (/^magnet:\?/i.test(s)) return s;
    if (!/^https?:\/\//i.test(s)) return '';
    const fixed = s.replace(/ /g, '%20');
    try {
      const parsed = new URL(fixed);
      return (parsed.protocol === 'http:' || parsed.protocol === 'https:') && parsed.hostname ? fixed : '';
    } catch (e) { return ''; }
  }
  const sourceType = u => {
    const norm = normalizeUrl(u);
    if (!norm) return null;
    return /^magnet:\?/i.test(norm) ? 'magnet' : /\.torrent($|\?)/i.test(norm) ? 'torrent' : 'http';
  };

  function setNewTab(name) {
    newTab = name;
    $$('[data-newtab]').forEach(b => b.classList.toggle('active', b.dataset.newtab === name));
    $$('[data-newpane]').forEach(p => p.hidden = p.dataset.newpane !== name);
    $('#newError').hidden = true;
    updateNewState();
  }
  $$('[data-newtab]').forEach(b => b.onclick = () => setNewTab(b.dataset.newtab));

  function updateNewState() {
    const type = torrent ? 'torrent' : sourceType($('#inUrl').value.trim());
    const isTorrent = newTab === 'single' && (type === 'torrent' || type === 'magnet');
    const sched = $('#inScheduleMode').value !== 'none';
    $('#typeBadge').textContent = type ? type.toUpperCase() : 'Auto';
    $('#inSequential').disabled = !isTorrent;
    $('#btnAdd').textContent = newTab === 'batch' ? (sched ? 'Schedule all' : 'Add all') : (sched ? 'Schedule download' : 'Start download');
  }

  // Debounced; a sequence number discards answers for a link the user has since changed.
  function inspect() {
    clearTimeout(inspectTimer);
    const mine = ++inspectSeq, url = $('#inUrl').value.trim(), type = sourceType(url);
    inspected = null; inspectPromise = null; inspectState = 'idle';
    $('#fileList').hidden = true; $('#newError').hidden = true; updateNewState();
    if (!torrent && type !== 'magnet' && type !== 'torrent') return;

    inspectState = 'loading';
    $('#fileList').innerHTML = `<div class="muted" style="padding:8px 10px">Fetching ${type === 'magnet' ? 'magnet metadata &amp; ' : ''}file list… (or click <b>Start download</b> to fetch in queue)</div>`;
    $('#fileList').hidden = false;

    inspectTimer = setTimeout(() => {
      if (mine !== inspectSeq) return;
      inspectPromise = (async () => {
        try {
          const info = await Backend.InspectSource(torrent ? { torrentName: torrent.name, torrentData: torrent.data } : { url });
          if (mine !== inspectSeq) return;
          inspected = info;
          inspectState = 'ready';
          const files = info.files || [];
          if (!files.length) {
            $('#fileList').innerHTML = `<div class="muted" style="padding:8px 10px">Metadata loaded (${esc(info.name || 'torrent')}). Ready to download.</div>`;
          } else {
            $('#fileList').innerHTML = `<label class="head"><input type="checkbox" data-all checked><span>Select files</span><small class="num" data-total></small></label>`
              + files.map(f => `<label><input type="checkbox" data-file="${f.index}" checked><span>${esc(f.path)}</span><small class="num">${bytes(f.size)}</small></label>`).join('');
            updateTotal();
          }
          $('#fileList').hidden = false;
        } catch (err) {
          if (mine !== inspectSeq) return;
          inspectState = 'error';
          $('#fileList').innerHTML = `<div class="inline" style="padding:8px 10px;justify-content:space-between">
            <span class="muted">Could not fetch file list yet (${esc(String(err))}).</span>
            <button type="button" class="btn small" id="btnRetryInspect">Retry</button>
          </div>`;
          const retryBtn = $('#btnRetryInspect');
          if (retryBtn) retryBtn.onclick = () => inspect();
          $('#fileList').hidden = false;
        }
      })();
    }, torrent ? 0 : 250);
  }
  const selected = () => $$('#fileList [data-file]:checked').map(c => inspected.files.find(f => f.index === +c.dataset.file));
  function updateTotal() {
    const sel = selected(), all = $('#fileList [data-all]');
    all.checked = sel.length === inspected.files.length;
    all.indeterminate = sel.length > 0 && !all.checked;
    $('#fileList [data-total]').textContent = `${sel.length} of ${inspected.files.length} · ${bytes(sel.reduce((s, f) => s + f.size, 0))}`;
  }
  $('#fileList').onchange = e => {
    if (e.target.hasAttribute('data-all')) $$('#fileList [data-file]').forEach(c => c.checked = e.target.checked);
    updateTotal();
  };

  // Expands [01-12] and [a-d]; several ranges per line multiply. Returns at most `limit` links.
  function expand(line, limit = 500) {
    const m = /\[(\d+)-(\d+)\]|\[([a-z])-([a-z])\]/i.exec(line);
    if (!m) return [line];
    const num = m[1] !== undefined;
    let a = num ? +m[1] : m[3].charCodeAt(0), b = num ? +m[2] : m[4].charCodeAt(0);
    if (a > b) [a, b] = [b, a];
    const out = [];
    for (let i = a; i <= b && out.length < limit; i++) {
      const v = num ? String(i).padStart(m[1].length, '0') : String.fromCharCode(i);
      out.push(...expand(line.slice(0, m.index) + v + line.slice(m.index + m[0].length), limit - out.length));
    }
    return out;
  }
  function batchLinks() {
    const out = [];
    for (const line of $('#inBatch').value.split('\n').map(s => s.trim()).filter(Boolean)) {
      if (out.length >= 500) break;
      out.push(...expand(line, 500 - out.length));
    }
    return { valid: out.filter(sourceType), invalid: out.filter(u => !sourceType(u)).length };
  }
  $('#inBatch').oninput = () => {
    const { valid, invalid } = batchLinks();
    $('#batchPreview').textContent = `${valid.length} link${valid.length === 1 ? '' : 's'}${valid.length >= 500 ? ' (limit)' : ''}${invalid ? `, ${invalid} invalid` : ''}`
      + (valid.length > 1 ? ` · first: ${valid[0].split('/').pop()} · last: ${valid[valid.length - 1].split('/').pop()}` : '');
  };

  function openNew(url = '') {
    if ($('#dlgNew').open) return;
    $('#formNew').reset(); torrent = null;
    $('#torrentName').textContent = 'No file selected';
    $('#batchPreview').textContent = '0 links';
    $('#inDir').value = settings.saveDir || '';
    $('#inSegments').value = $('#segVal').textContent = settings.segments || 8;
    $('#inUrl').value = url;
    $('#inScheduleMode').value = 'none';
    $('#scheduleFields').hidden = true;
    setNewTab('single'); inspect();
    $('#dlgNew').showModal(); $('#inUrl').focus();
  }
  function openNewTorrent(fileObj) {
    if (!fileObj || !fileObj.data) return;
    if ($('#dlgNew').open) $('#dlgNew').close();
    $('#formNew').reset();
    torrent = { name: fileObj.name || 'download.torrent', data: fileObj.data };
    $('#torrentName').textContent = torrent.name;
    $('#batchPreview').textContent = '0 links';
    $('#inDir').value = settings.saveDir || '';
    $('#inSegments').value = $('#segVal').textContent = settings.segments || 8;
    $('#inUrl').value = '';
    $('#inScheduleMode').value = 'none';
    $('#scheduleFields').hidden = true;
    setNewTab('single'); inspect();
    $('#dlgNew').showModal();
  }
  $('#btnNew').onclick = () => openNew();
  $('#inUrl').oninput = () => { torrent = null; $('#inTorrent').value = ''; $('#torrentName').textContent = 'No file selected'; $('#newError').hidden = true; inspect(); };
  $('#inSegments').oninput = e => $('#segVal').textContent = e.target.value;
  $('#inScheduleMode').onchange = e => {
    const mode = e.target.value;
    $('#scheduleFields').hidden = mode !== 'custom';
    if (mode === 'custom' && !$('#inScheduleAt').value) $('#inScheduleAt').value = toLocalInput(Date.now() + 15 * 60 * 1000);
    $('#newError').hidden = true;
    updateNewState();
  };
  $('#btnBrowse').onclick = async () => { const dir = await Backend.SelectFolder($('#inDir').value); if (dir) $('#inDir').value = dir; };
  $('#btnTorrent').onclick = () => $('#inTorrent').click();
  $('#inTorrent').onchange = e => {
    const file = e.target.files[0]; if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      torrent = { name: file.name, data: reader.result.split(',')[1] || '' };  // base64 for Go
      $('#inUrl').value = ''; $('#torrentName').textContent = file.name; inspect();
    };
    reader.readAsDataURL(file);
  };

  function showError(msg) { const p = $('#newError'); p.textContent = msg; p.hidden = false; }

  $('#formNew').onsubmit = async e => {
    e.preventDefault();
    const scheduleMode = $('#inScheduleMode').value;
    let scheduleAt = 0, scheduleStop = 0;
    if (scheduleMode === 'custom') {
      scheduleAt = $('#inScheduleAt').value ? new Date($('#inScheduleAt').value).getTime() : 0;
      if (!scheduleAt || Number.isNaN(scheduleAt)) return showError('Choose a valid scheduled start date and time.');
      if ($('#inScheduleStop').value) {
        scheduleStop = new Date($('#inScheduleStop').value).getTime();
        if (Number.isNaN(scheduleStop) || scheduleStop <= scheduleAt) return showError('Scheduled stop time must be after the start time.');
      }
    }
    const common = { dir: $('#inDir').value.trim() || settings.saveDir, segments: +$('#inSegments').value,
      headers: $('#inHeaders').value, cookies: $('#inCookies').value, scheduleMode, scheduleAt, scheduleStop };
    let requests;
    if (newTab === 'batch') {
      const { valid } = batchLinks();
      if (!valid.length) return showError('Add at least one http, https or magnet link.');
      requests = valid.map(url => ({ ...common, url: normalizeUrl(url) }));
    } else {
      const url = normalizeUrl($('#inUrl').value), type = sourceType(url);
      if (!torrent && !type) return showError('Enter an http, https or magnet link, or choose a .torrent file.');
      const mirrorUrls = ($('#inMirrors')?.value || '')
        .split(/\r?\n/)
        .map(s => normalizeUrl(s))
        .filter(u => /^https?:\/\//i.test(u));
      const req = { ...common, url, name: $('#inName').value.trim().replace(/[\\/]/g, '_'), mirrorUrls };
      if (torrent || type !== 'http') {
        if (torrent && !inspected && inspectPromise) {
          await inspectPromise;
        }
        if (inspected && inspected.files && inspected.files.length) {
          const files = selected();
          if (!files.length) return showError('Select at least one file.');
          Object.assign(req, { name: req.name || inspected.name, selectedFiles: files.map(f => f.index),
            size: files.reduce((s, f) => s + f.size, 0), sequential: $('#inSequential').checked });
        } else if (torrent && !inspected) {
          return showError('Could not read the .torrent file.');
        } else {
          // Magnet metadata still loading or timed out: queue directly so TorrentEngine fetches metadata and starts automatically.
          Object.assign(req, { sequential: $('#inSequential').checked });
        }
        if (torrent) Object.assign(req, { torrentName: torrent.name, torrentData: torrent.data });
      }
      requests = [req];
    }
    $('#btnAdd').disabled = true;
    try {
      const res = await Backend.AddDownloads(requests);
      $('#dlgNew').close();
      let added = res.added;
      if (res.conflicts && res.conflicts.length) {
        for (const c of res.conflicts) {
          await new Promise(resolve => {
            confirmQueue = confirmQueue.then(() => resolveDuplicateConflict(c)).then(n => { added += n; resolve(); });
          });
        }
      } else {
        for (const dup of res.duplicates || []) {
          $('#dupName').textContent = dup.name;
          const choice = await ask('#dlgDup');
          if (choice === 'rename' || choice === 'overwrite') added += (await Backend.AddDownloads([{ ...dup, onDuplicate: choice }])).added;
        }
      }
      if (added) toast('Added to queue', added === 1 ? '1 download added.' : added + ' downloads added.');
    } catch (err) { showError(String(err)); }
    finally { $('#btnAdd').disabled = false; }
  };

  function syncOnceShutdown(on) {
    onceShutdown = !!on;
    const btn = $('#btnOnceShutdown');
    if (btn) {
      btn.classList.toggle('armed', onceShutdown);
      btn.setAttribute('aria-pressed', String(onceShutdown));
    }
    applySettings(settings);
  }
  $('#btnOnceShutdown').onclick = async () => {
    const next = !onceShutdown;
    try {
      await Backend.SetOneTimeShutdown(next);
      syncOnceShutdown(next);
    } catch (err) { toast('Something went wrong', String(err)); }
  };

  /* ---------- shutdown warning ---------- */
  let countdown;
  function showShutdown({ seconds }) {
    syncOnceShutdown(false);
    clearInterval(countdown);
    const end = Date.now() + seconds * 1000;
    const paint = () => {
      const left = Math.max(0, Math.ceil((end - Date.now()) / 1000));
      $('#countNum').textContent = $('#countText').textContent = left;
      $('.countdown').style.setProperty('--p', left / seconds * 100 + '%');
    };
    paint(); countdown = setInterval(paint, 250);
    if (!$('#dlgShutdown').open) $('#dlgShutdown').showModal();
  }
  function endShutdown() { clearInterval(countdown); $('#dlgShutdown').close(); }
  async function cancelShutdown() {
    await run(Backend.CancelShutdown()); endShutdown();
    toast('Shutdown cancelled', 'Your PC will stay on.');
  }
  $('#btnCancelShutdown').onclick = cancelShutdown;
  $('#dlgShutdown').addEventListener('cancel', e => { e.preventDefault(); cancelShutdown(); });

  /* ---------- global ---------- */
  document.addEventListener('keydown', e => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'n' && !$('dialog[open]')) { e.preventDefault(); openNew(); }
  });
  if (Backend.isMock) {
    $('#simPanel').hidden = false;
    $('#simPanel').onclick = e => { if (e.target.dataset.sim) window.MockBackend.simulate(e.target.dataset.sim); };
  }

  /* ---------- drag & drop zone ---------- */
  let dropDepth = 0;
  const dropOverlay = $('#dropOverlay');
  const isExternalDrag = e => !dragId && e.dataTransfer && (e.dataTransfer.types.includes('Files') || e.dataTransfer.types.includes('text/uri-list') || e.dataTransfer.types.includes('text/plain'));
  window.addEventListener('dragenter', e => {
    if (!isExternalDrag(e)) return;
    e.preventDefault();
    dropDepth++;
    if (dropOverlay) dropOverlay.hidden = false;
  });
  window.addEventListener('dragover', e => {
    if (!isExternalDrag(e)) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = 'copy';
  });
  window.addEventListener('dragleave', e => {
    if (dragId) return;
    dropDepth = Math.max(0, dropDepth - 1);
    if (dropDepth === 0 && dropOverlay) dropOverlay.hidden = true;
  });
  window.addEventListener('drop', e => {
    if (dragId) return;
    dropDepth = 0;
    if (dropOverlay) dropOverlay.hidden = true;
    if (!e.dataTransfer) return;
    const files = [...(e.dataTransfer.files || [])];
    const tor = files.find(f => /\.torrent$/i.test(f.name));
    if (tor) {
      e.preventDefault();
      const reader = new FileReader();
      reader.onload = () => openNewTorrent({ name: tor.name, data: reader.result.split(',')[1] || '' });
      reader.readAsDataURL(tor);
      return;
    }
    const rawText = (e.dataTransfer.getData('text/uri-list') || e.dataTransfer.getData('text/plain') || '').trim();
    if (rawText) {
      const firstLine = rawText.split(/\r?\n/).map(s => s.trim()).find(s => s && !s.startsWith('#')) || '';
      const norm = normalizeUrl(firstLine);
      if (norm) {
        e.preventDefault();
        if ($('#dlgNew').open) $('#dlgNew').close();
        openNew(norm);
      }
    }
  });

  Backend.on('downloads:update', onUpdate);
  Backend.on('download:completed', t => {
    if (settings.notificationsEnabled === false || settings.notifyOnComplete === false) return;
    const actions = settings.notifyActionsEnabled !== false && t && t.id
      ? [['Open Folder', () => run(Backend.OpenDownloadFolder(t.id)), 'primary']]
      : [];
    toast('Download complete', (t && t.name) || 'Completed', actions, 6000);
  });
  Backend.on('download:failed', t => {
    if (settings.notificationsEnabled === false || settings.notifyOnFailed === false) return;
    const actions = settings.notifyActionsEnabled !== false && t && t.id
      ? [['Retry', () => run(Backend.RetryDownload(t.id)), 'primary']]
      : [];
    toast('Download failed', (t && (t.error ? `${t.name}: ${t.error}` : t.name)) || 'Transfer failed', actions, 7000);
  });
  Backend.on('app:notice', n => toast(n.title, n.message));
  Backend.on('app:drop-link', payload => {
    const url = payload && payload.url ? payload.url : '';
    const norm = normalizeUrl(url);
    if (!norm) return;
    if ($('#dlgNew').open) $('#dlgNew').close();
    openNew(norm);
  });
  Backend.on('app:drop-torrent', fileObj => openNewTorrent(fileObj));
  Backend.on('companion:upload', ({ name }) => {
    toast('Uploaded from Phone', `Saved ${name} to CompanionUploads/`);
    refreshCompanionUploads();
  });
  Backend.on('settings:updated', next => {
    if (!next) return;
    settings = next;
    applySettings(settings);
    if ($('#dlgSettings').open) fillForm(settings);
  });
  function applyThrottleUI(st) {
    const chip = $('#throttleChip');
    if (!chip) return;
    chip.hidden = !(st && st.active);
    if (st && st.active) $('#throttleText').textContent = `Throttled (${st.reason || 'Busy'})`;
  }
  Backend.on('throttle:state', applyThrottleUI);
  Backend.on('bandwidth:cap-warning', ({ pct: p, monthDown, capGB }) => {
    toast(`Monthly data cap ${p >= 100 ? 'reached' : 'warning'} (${p}%)`, `${bytes(monthDown)} used of ${capGB} GB monthly cap.`);
  });
  Backend.on('update:available', info => {
    if (!info || !info.available) return;
    toast(`Update available: ${info.latestVersion}`, info.assetName || 'Click to view release notes and install.', [['Later'], ['Update Now', () => showUpdateModal(info), 'primary']], 12000);
  });
  Backend.on('update:progress', ({ stage, downloaded, total }) => {
    const bar = $('#updateProgBar'), txt = $('#updateProgText');
    const prefix = stage ? `${stage} ` : '';
    if (Number.isFinite(total) && total > 0) {
      const p = Math.max(0, Math.min(100, (downloaded / total) * 100));
      bar.classList.remove('indeterminate');
      bar.style.width = p.toFixed(1) + '%';
      txt.textContent = `${prefix}${bytes(downloaded)} / ${bytes(total)} (${p.toFixed(0)}%)`;
    } else {
      bar.classList.add('indeterminate');
      bar.style.width = '100%';
      txt.textContent = `${prefix}${bytes(downloaded)} downloaded…`;
    }
  });
  $('#btnConfirmBrowse').onclick = async () => {
    const dir = await Backend.SelectFolder($('#confirmDir').value);
    if (dir) $('#confirmDir').value = dir;
  };
  let confirmQueue = Promise.resolve();
  async function resolveDuplicateConflict(conflict) {
    if (!conflict || !conflict.request) return 0;
    const why = conflict.reason === 'url'
      ? `This URL already exists in Argon as "${conflict.existingName}".`
      : `A file named "${conflict.existingName}" already exists.`;
    $('#conflictSummary').textContent = `${why} Choose Rename to keep both or Replace to overwrite.`;
    $('#conflictName').value = conflict.suggestedName || conflict.existingName || '';
    const choice = await ask('#dlgDuplicateConflict');
    if (choice === 'rename') {
      const customName = $('#conflictName').value.trim().replace(/[\\/]/g, '_') || conflict.suggestedName;
      const res = await Backend.AddDownloads([{ ...conflict.request, name: customName, onDuplicate: 'rename' }]);
      return res.added || 0;
    }
    if (choice === 'replace') {
      const res = await Backend.AddDownloads([{ ...conflict.request, onDuplicate: 'replace' }]);
      return res.added || 0;
    }
    return 0;
  }
  Backend.on('download:conflict', conflict => {
    confirmQueue = confirmQueue.then(() => run(resolveDuplicateConflict(conflict)));
  });
  Backend.on('download:confirm', req => {
    if (!req || !req.url) return;
    confirmQueue = confirmQueue.then(async () => {
      $('#confirmUrl').value = req.url;
      $('#confirmName').value = req.name || '';
      $('#confirmDir').value = req.dir || settings.saveDir || '';
      const choice = await ask('#dlgConfirmDownload');
      if (choice === 'ok') {
        const finalReq = {
          ...req,
          name: $('#confirmName').value.trim().replace(/[\\/]/g, '_'),
          dir: $('#confirmDir').value.trim() || settings.saveDir
        };
        await run(Backend.AddDownloads([finalReq]));
      }
    });
  });
  Backend.on('app:close-request', async () => {
    if ($('#dlgClose').open) return;
    const rem = $('#closeRemember');
    if (rem) rem.checked = false;
    const choice = await ask('#dlgClose');
    if (choice === 'tray') {
      if (rem && rem.checked) await run(save({ ...settings, trayMode: 'on', tray: true }));
      run(Backend.MinimizeToTray());
    } else if (choice === 'exit') {
      if (rem && rem.checked) await run(save({ ...settings, trayMode: 'off', tray: false }));
      run(Backend.QuitApp());
    }
  });
  Backend.on('shutdown:warning', showShutdown);
  Backend.on('shutdown:once', syncOnceShutdown);
  Backend.on('shutdown:executed', () => { endShutdown(); toast('Shutdown (simulated)', 'The PC would power off now.'); });
  Backend.on('download:post-action', ({ status, error }) => {
    if (error) toast('Post-download action failed', error);
    else if (status) toast('Post-download action', status);
  });

  /* ---------- Video Downloader (on-demand yt-dlp) ---------- */
  let lastProbedMedia = null;
  async function refreshMediaHistory() {
    if (Backend.isMock || !$('#videoHistoryCard')) return;
    try {
      const list = await Backend.ListMediaHistory();
      const items = Array.isArray(list) ? list : [];
      $('#mediaHistoryCount').textContent = String(items.length);
      $('#btnClearMediaHistory').disabled = items.length === 0;
      $('#mediaHistoryEmpty').hidden = items.length > 0;
      const box = $('#mediaHistoryList');
      box.innerHTML = items.map(it => {
        const thumbHtml = it.thumbnail
          ? `<img src="${esc(it.thumbnail)}" alt="">`
          : icon('video');
        const durHtml = it.durationText
          ? `<span class="video-dur-badge num">${esc(it.durationText)}</span>`
          : '';
        const metaParts = [];
        if (it.formatLabel) metaParts.push(esc(it.formatLabel));
        if (it.fileSizeBytes > 0) metaParts.push(bytes(it.fileSizeBytes));
        if (it.completedAt > 0) metaParts.push(new Date(it.completedAt).toLocaleDateString());
        return `<div class="mh-row" data-mhid="${esc(it.id)}">
          <div class="mh-thumb">${thumbHtml}${durHtml}</div>
          <div class="mh-info">
            <div class="mh-title" title="${esc(it.title)}">${esc(it.title)}</div>
            <div class="mh-meta">${metaParts.join(' · ')}</div>
          </div>
          <div class="mh-acts">
            <button type="button" class="btn small" data-mh-open="${esc(it.id)}" title="Open folder"><span class="i">${icon('folder')}</span>Open File</button>
            <button type="button" class="btn small primary" data-mh-play="${esc(it.id)}" title="Play in default player"><span class="i">${icon('play')}</span>Play</button>
            <button type="button" class="icon-btn danger" data-mh-del="${esc(it.id)}" title="Delete from history">${icon('trash')}</button>
          </div>
        </div>`;
      }).join('');
    } catch (_) {}
  }

  function applyVideoToolStatus(st) {
    if (!$('#videoPane')) return false;
    const installed = Boolean(st && st.ytdlpInstalled);
    $('#videoSetupCard').hidden = installed;
    $('#videoDownloaderCard').hidden = !installed;
    $('#videoHistoryCard').hidden = !installed;
    $('#ytdlpVersionBadge').hidden = !installed || !st.ytdlpVersion;
    $('#btnUpdateYtdlp').hidden = !installed;
    if (installed && st.ytdlpVersion) {
      $('#ytdlpVersionBadge').textContent = `yt-dlp ${st.ytdlpVersion}`;
    }
    if (installed) {
      refreshMediaHistory();
    }
    return installed;
  }

  async function refreshVideoToolStatus() {
    if (Backend.isMock || !$('#videoPane')) return false;
    try {
      const st = await Backend.GetMediaToolStatus();
      return applyVideoToolStatus(st);
    } catch (_) {
      return false;
    }
  }
  Backend.on('media:tools-updated', st => applyVideoToolStatus(st));
  Backend.on('media:history-updated', () => refreshMediaHistory());
  Backend.on('media:tools-progress', ({ stage, downloaded, total }) => {
    const wrap = $('#mediaToolsProgWrap'), bar = $('#mediaToolsProgBar'), txt = $('#mediaToolsProgText');
    if (!wrap) return;
    wrap.hidden = false;
    const prefix = stage ? `${stage} ` : '';
    if (Number.isFinite(total) && total > 0) {
      const p = Math.max(0, Math.min(100, (downloaded / total) * 100));
      bar.classList.remove('indeterminate');
      bar.style.width = p.toFixed(1) + '%';
      txt.textContent = total === 1 ? prefix.trim() : `${prefix}${bytes(downloaded)} / ${bytes(total)} (${p.toFixed(0)}%)`;
    } else {
      bar.classList.add('indeterminate');
      bar.style.width = '100%';
      txt.textContent = downloaded > 0 ? `${prefix}${bytes(downloaded)}…` : (prefix.trim() || 'Working…');
    }
  });
  let mediaDlToken = 0;
  Backend.on('media:download-progress', ({ stage, percent, speed, sizeText, eta: etaVal }) => {
    const wrap = $('#mediaDlProgWrap'), bar = $('#mediaDlProgBar'), badge = $('#mediaDlStatusBadge'), tel = $('#mediaDlTelemetry'), pctEl = $('#mediaDownloadPct');
    if (!wrap || !mediaDlToken) return;
    wrap.hidden = false;
    const p = Math.max(0, Math.min(100, Number(percent) || 0));
    bar.classList.remove('indeterminate');
    bar.style.width = p.toFixed(1) + '%';
    if (badge) badge.textContent = stage || 'Downloading';
    if (pctEl) pctEl.textContent = `${p.toFixed(1)}%`;
    if (tel) {
      const parts = [];
      if (speed) parts.push(speed);
      if (sizeText) parts.push(sizeText);
      if (etaVal) parts.push(`ETA ${etaVal}`);
      tel.textContent = parts.join(' · ');
    }
  });
  if ($('#mediaUrlInput') && $('#btnClearMediaUrl')) {
    const syncClearBtn = () => {
      $('#btnClearMediaUrl').hidden = !$('#mediaUrlInput').value;
    };
    $('#mediaUrlInput').addEventListener('input', syncClearBtn);
    $('#btnClearMediaUrl').onclick = () => {
      $('#mediaUrlInput').value = '';
      syncClearBtn();
      $('#mediaMetaCard').hidden = true;
      $('#mediaDlError').hidden = true;
      lastProbedMedia = null;
      $('#mediaUrlInput').focus();
    };
  }
  if ($('#btnInstallYtdlp')) {
    $('#btnInstallYtdlp').onclick = async () => {
      const btn = $('#btnInstallYtdlp'), errEl = $('#mediaToolsError');
      btn.disabled = true;
      errEl.hidden = true;
      $('#mediaToolsProgWrap').hidden = false;
      $('#mediaToolsProgBar').classList.add('indeterminate');
      $('#mediaToolsProgBar').style.width = '100%';
      $('#mediaToolsProgText').textContent = 'Preparing yt-dlp download…';
      try {
        await Backend.InstallYtdlp();
        const ready = await refreshVideoToolStatus();
        if (!ready) {
          errEl.textContent = 'yt-dlp was downloaded but could not be detected or executed. Check antivirus or folder permissions and try again.';
          errEl.hidden = false;
          return;
        }
        toast('yt-dlp installed', 'Video Downloader is ready.');
      } catch (err) {
        errEl.textContent = String(err);
        errEl.hidden = false;
      } finally {
        btn.disabled = false;
      }
    };
  }
  if ($('#btnUpdateYtdlp')) {
    $('#btnUpdateYtdlp').onclick = async () => {
      const btn = $('#btnUpdateYtdlp');
      btn.disabled = true;
      try {
        await Backend.UpdateYtdlp();
        await refreshVideoToolStatus();
        toast('yt-dlp checked', 'yt-dlp is up to date.');
      } catch (err) {
        toast('yt-dlp update failed', String(err));
      } finally {
        btn.disabled = false;
      }
    };
  }
  if ($('#btnProbeMedia')) {
    $('#btnProbeMedia').onclick = async () => {
      const rawUrl = ($('#mediaUrlInput').value || '').trim();
      const errEl = $('#mediaDlError'), btn = $('#btnProbeMedia');
      errEl.hidden = true;
      if (!/^https?:\/\//i.test(rawUrl)) {
        errEl.textContent = 'Enter a valid http or https URL.';
        errEl.hidden = false;
        return;
      }
      btn.disabled = true;
      btn.textContent = 'Probing…';
      try {
        const res = await Backend.ProbeMediaURL(rawUrl);
        $('#mediaTitle').textContent = res.title || 'Media ready';
        const dur = Math.round(Number(res.durationSec) || 0);
        const durText = dur > 0 ? `${Math.floor(dur / 60)}:${String(dur % 60).padStart(2, '0')}` : '';
        $('#mediaDuration').textContent = durText;
        if (res.thumbnail) {
          $('#mediaThumb').src = res.thumbnail;
          $('#mediaThumbWrap').hidden = false;
        } else {
          $('#mediaThumbWrap').hidden = true;
        }
        const fmts = Array.isArray(res.formats) ? res.formats : [];
        const summaryTokens = [];
        const seenRes = new Set();
        for (const f of fmts) {
          const tok = f.kind === 'audio' ? `Audio ${String(f.ext || '').toUpperCase()}` : f.resolution;
          if (tok && !seenRes.has(tok)) {
            seenRes.add(tok);
            summaryTokens.push(tok);
            if (summaryTokens.length >= 4) break;
          }
        }
        $('#mediaFormatSummary').textContent = summaryTokens.join(' · ') || 'Ready to download';
        lastProbedMedia = { title: res.title || '', thumbnail: res.thumbnail || '', durationText: durText };

        const sel = $('#mediaFormatSelect');
        const opts = [
          `<option value="video:">Best Pre-Muxed Video (MP4)</option>`,
          `<option value="audio:">Best Audio (M4A / WEBM)</option>`
        ];
        for (const f of fmts) {
          const sz = f.filesize > 0 ? ` · ${bytes(f.filesize)}` : '';
          opts.push(`<option value="${esc(f.kind)}:${esc(f.formatId)}">${esc(f.label)}${sz}</option>`);
        }
        sel.innerHTML = opts.join('');
        $('#mediaMetaCard').hidden = false;
      } catch (err) {
        errEl.textContent = String(err);
        errEl.hidden = false;
      } finally {
        btn.disabled = false;
        btn.textContent = 'Probe';
      }
    };
  }
  if ($('#btnCancelMediaDownload')) {
    $('#btnCancelMediaDownload').onclick = () => {
      mediaDlToken = 0;
      $('#btnCancelMediaDownload').hidden = true;
      $('#btnStartMediaDownload').disabled = false;
      $('#mediaDlProgWrap').hidden = true;
      $('#mediaDlProgBar').classList.remove('indeterminate');
      $('#mediaDlProgBar').style.width = '0%';
      $('#mediaDownloadPct').textContent = '0%';
      $('#mediaDlStatusBadge').textContent = 'Cancelled';
      $('#mediaDlTelemetry').textContent = '';
    };
  }
  if ($('#btnStartMediaDownload')) {
    $('#btnStartMediaDownload').onclick = async () => {
      const rawUrl = ($('#mediaUrlInput').value || '').trim();
      const errEl = $('#mediaDlError'), btn = $('#btnStartMediaDownload'), cancelBtn = $('#btnCancelMediaDownload');
      errEl.hidden = true;
      const sel = $('#mediaFormatSelect');
      const val = (sel.value || 'video:').split(':');
      const kind = val[0] || 'video';
      const formatId = val.slice(1).join(':');
      const formatLabel = sel.selectedOptions && sel.selectedOptions[0] ? sel.selectedOptions[0].textContent : '';
      const tok = ++mediaDlToken;
      btn.disabled = true;
      if (cancelBtn) cancelBtn.hidden = false;
      $('#mediaDlProgWrap').hidden = false;
      $('#mediaDlProgBar').classList.add('indeterminate');
      $('#mediaDlProgBar').style.width = '0%';
      $('#mediaDownloadPct').textContent = '0%';
      $('#mediaDlStatusBadge').textContent = 'Starting…';
      $('#mediaDlTelemetry').textContent = '';
      try {
        const outPath = await Backend.StartMediaDownload({
          url: rawUrl,
          formatId,
          kind,
          title: lastProbedMedia ? lastProbedMedia.title : '',
          thumbnail: lastProbedMedia ? lastProbedMedia.thumbnail : '',
          formatLabel,
          durationText: lastProbedMedia ? lastProbedMedia.durationText : ''
        });
        if (tok !== mediaDlToken) return;
        $('#mediaDlProgBar').classList.remove('indeterminate');
        $('#mediaDlProgBar').style.width = '100%';
        $('#mediaDownloadPct').textContent = '100%';
        $('#mediaDlStatusBadge').textContent = 'Completed';
        toast('Video download complete', outPath || 'Saved to your download folder.');
        refreshMediaHistory();
      } catch (err) {
        if (tok !== mediaDlToken) return;
        errEl.textContent = String(err);
        errEl.hidden = false;
      } finally {
        if (tok === mediaDlToken) {
          mediaDlToken = 0;
          btn.disabled = false;
          if (cancelBtn) cancelBtn.hidden = true;
        }
      }
    };
  }
  if ($('#mediaHistoryList')) {
    $('#mediaHistoryList').onclick = async e => {
      const btn = e.target.closest('button');
      if (!btn) return;
      try {
        if (btn.dataset.mhOpen) await Backend.OpenMediaHistoryFile(btn.dataset.mhOpen);
        else if (btn.dataset.mhPlay) await Backend.PlayMediaHistoryFile(btn.dataset.mhPlay);
        else if (btn.dataset.mhDel) {
          await Backend.DeleteMediaHistoryItem(btn.dataset.mhDel, false);
          await refreshMediaHistory();
        }
      } catch (err) {
        toast('Action failed', String(err));
      }
    };
  }
  if ($('#btnClearMediaHistory')) {
    $('#btnClearMediaHistory').onclick = async () => {
      await run(Backend.ClearMediaHistory());
      await refreshMediaHistory();
    };
  }
  Backend.on('clipboard:link', ({ url }) => {
    if (settings.clipboard) toast('Clipboard Link Detected', url, [['Dismiss'], ['Download', () => openNew(url), 'primary']], 9000);
  });

  (async function init() {
    try {
      Backend.GetAppVersion().then(v => { if (v) $('#aboutVersion').textContent = v; }).catch(() => {});
      sysAccent = await Backend.GetSystemAccentColor().catch(() => '#3b6cf6');
      onceShutdown = !!(await Backend.GetOneTimeShutdown().catch(() => false));
      settings = (await Backend.GetSettings()) || {};
      const boostOn = await Backend.GetBoostSpeed().catch(() => settings.boostSpeed);
      settings.boostSpeed = !!boostOn;
      // The header toggle's saved choice wins over the backend default on first load.
      try { settings.theme = localStorage.getItem('fg.theme') || settings.theme || 'dark'; } catch (e) {}
      syncOnceShutdown(onceShutdown);
      applyThrottleUI(await Backend.GetThrottleState().catch(() => ({ active: false })));
      onUpdate(await Backend.GetDownloads());
      Backend.start();
      refreshCompanionUI();
      if (!Backend.isMock) {
        const launchItems = await Backend.ConsumePendingLaunch().catch(() => []);
        if (Array.isArray(launchItems) && launchItems.length) {
          for (const it of launchItems) {
            if (it.kind === 'link' && it.url) {
              const norm = normalizeUrl(it.url);
              if (norm) {
                if ($('#dlgNew').open) $('#dlgNew').close();
                openNew(norm);
              }
            } else if (it.kind === 'torrent' && it.data) {
              openNewTorrent(it);
            }
          }
        }
      }
    } catch (err) {
      toast('Backend unavailable', String(err));
    }
  })();
})();
