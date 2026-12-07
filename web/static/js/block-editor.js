/* NusaCMS block editor.
 * Vanilla JS, aman untuk CSP (tanpa inline handler dan tanpa eval).
 * Format data tidak berubah: #content-input berisi {"version":1,"blocks":[{id,type,data}]}.
 */
(function () {
  'use strict';

  const root = document.getElementById('block-editor');
  const form = document.getElementById('post-form');
  const contentInput = document.getElementById('content-input');
  if (!root || !form || !contentInput) return;

  // 6I: awalan URL admin; artikel memakai /admin/posts, halaman /admin/pages.
  const base = (form.dataset.base || '/admin/posts').replace(/\/+$/, '');

  const blockbar = document.getElementById('be-blockbar');
  const banner = document.getElementById('be-banner');
  const statusText = document.getElementById('autosave-status');
  const layout = document.getElementById('be-layout');
  const locked = root.dataset.locked === '1';
  const canHTML = root.dataset.canHtml === '1';

  const TABLE_MAX_ROWS = 50;
  const TABLE_MAX_COLS = 8;

  /* ================= util ================= */

  function h(tag, attrs, ...children) {
    const node = document.createElement(tag);
    if (attrs) {
      for (const [key, val] of Object.entries(attrs)) {
        if (val === false || val == null) continue;
        if (key === 'class') node.className = val;
        else if (key.startsWith('on') && typeof val === 'function') node.addEventListener(key.slice(2), val);
        else if (val === true) node.setAttribute(key, '');
        else node.setAttribute(key, String(val));
      }
    }
    for (const child of children.flat()) {
      if (child == null || child === false) continue;
      node.append(child.nodeType ? child : document.createTextNode(String(child)));
    }
    return node;
  }

  const uid = () => 'b' + Math.random().toString(36).slice(2, 9) + Date.now().toString(36).slice(-3);
  const validId = (id) => typeof id === 'string' && /^[A-Za-z0-9_-]{1,40}$/.test(id);
  const csrf = () => {
    const m = document.querySelector('meta[name="csrf-token"]');
    return m ? m.content : '';
  };
  const clampInt = (v, min, max, def) => {
    const n = Number(v);
    return Number.isInteger(n) && n >= min && n <= max ? n : def;
  };
  const escapeText = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  const escapeAttr = (s) => escapeText(s).replace(/"/g, '&quot;');

  const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
  const LANG_RE = /^[a-z0-9+#.-]{0,20}$/;
  const YT_RE = /^[A-Za-z0-9_-]{11}$/;
  const VIMEO_RE = /^[0-9]{5,12}$/;

  // Sama dengan validateURL di sisi server.
  function validUrl(raw) {
    raw = (raw || '').trim();
    if (!raw || raw.length > 2000 || /[\s\\\0]/.test(raw)) return false;
    if (raw.startsWith('#') || (raw.startsWith('/') && !raw.startsWith('//'))) return true;
    try {
      const u = new URL(raw);
      if (u.protocol === 'http:' || u.protocol === 'https:') return u.hostname !== '';
      return u.protocol === 'mailto:' || u.protocol === 'tel:';
    } catch {
      return false;
    }
  }

  function parseVideoUrl(raw) {
    let u;
    try {
      u = new URL((raw || '').trim());
    } catch {
      return null;
    }
    if (u.protocol !== 'https:' && u.protocol !== 'http:') return null;
    const host = u.hostname.toLowerCase().replace(/^www\./, '');
    const parts = u.pathname.replace(/^\/+|\/+$/g, '').split('/');
    if (host === 'youtube.com' || host === 'm.youtube.com' || host === 'youtube-nocookie.com') {
      const v = u.searchParams.get('v');
      if (v && YT_RE.test(v)) return { provider: 'youtube', id: v };
      if (parts.length === 2 && ['embed', 'shorts', 'live'].includes(parts[0]) && YT_RE.test(parts[1])) return { provider: 'youtube', id: parts[1] };
    } else if (host === 'youtu.be') {
      if (parts.length === 1 && YT_RE.test(parts[0])) return { provider: 'youtube', id: parts[0] };
    } else if (host === 'vimeo.com' || host === 'player.vimeo.com') {
      const last = parts[parts.length - 1];
      if (VIMEO_RE.test(last)) return { provider: 'vimeo', id: last };
    }
    return null;
  }

  function videoUrl(provider, id) {
    if (provider === 'youtube' && YT_RE.test(id || '')) return 'https://www.youtube.com/watch?v=' + id;
    if (provider === 'vimeo' && VIMEO_RE.test(id || '')) return 'https://vimeo.com/' + id;
    return '';
  }

  /* ================= HTML inline yang aman ================= */

  const INLINE_OK = new Set(['strong', 'em', 'b', 'i', 'u', 's', 'code', 'sub', 'sup', 'mark']);
  const BLOCKISH = new Set(['div', 'p', 'li', 'ul', 'ol', 'blockquote', 'pre', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'tr', 'table']);
  const SKIP = new Set(['script', 'style', 'template', 'head', 'title']);

  function walk(node) {
    let out = '';
    node.childNodes.forEach((ch) => {
      if (ch.nodeType === 3) {
        out += escapeText(ch.nodeValue.replace(/\u200b/g, '').replace(/\u00a0/g, ' ')).replace(/\r?\n/g, '<br>');
      } else if (ch.nodeType === 1) {
        const tag = ch.tagName.toLowerCase();
        if (SKIP.has(tag)) return;
        if (tag === 'br') {
          out += '<br>';
        } else if (tag === 'a') {
          const href = ch.getAttribute('href');
          const inner = walk(ch);
          out += validUrl(href) ? '<a href="' + escapeAttr(href.trim()) + '">' + inner + '</a>' : inner;
        } else if (INLINE_OK.has(tag)) {
          out += '<' + tag + '>' + walk(ch) + '</' + tag + '>';
        } else if (tag === 'strike' || tag === 'del') {
          out += '<s>' + walk(ch) + '</s>';
        } else if (BLOCKISH.has(tag)) {
          const inner = walk(ch);
          if (inner) {
            if (out && !out.endsWith('<br>')) out += '<br>';
            out += inner;
          }
        } else {
          out += walk(ch);
        }
      }
    });
    return out;
  }

  // Menghasilkan HTML inline yang sudah dibersihkan ('' bila kosong).
  function cleanInline(html) {
    if (!html) return '';
    const doc = new DOMParser().parseFromString('<body>' + html + '</body>', 'text/html');
    const out = walk(doc.body).replace(/^(<br>)+|(<br>)+$/g, '');
    const plain = out.replace(/<br>/g, '').replace(/<[^>]*>/g, '').trim();
    return plain === '' ? '' : out.trim();
  }

  function plainText(html) {
    return new DOMParser().parseFromString('<body>' + (html || '') + '</body>', 'text/html').body.textContent || '';
  }

  /* ================= definisi blok ================= */

  const TYPES = [
    { type: 'paragraph', label: 'Paragraf', icon: '¶', keywords: 'teks text paragraph' },
    { type: 'heading', label: 'Judul', icon: 'H', keywords: 'heading judul h2 h3 title' },
    { type: 'image', label: 'Gambar', icon: '▣', keywords: 'image foto gambar picture' },
    { type: 'gallery', label: 'Galeri', icon: '▦', keywords: 'gallery galeri foto' },
    { type: 'quote', label: 'Kutipan', icon: '❝', keywords: 'quote kutipan' },
    { type: 'list', label: 'Daftar', icon: '☰', keywords: 'list daftar bullet nomor' },
    { type: 'table', label: 'Tabel', icon: '▤', keywords: 'table tabel baris kolom grid' },
    { type: 'code', label: 'Kode', icon: '</>', keywords: 'code kode program' },
    { type: 'separator', label: 'Pemisah', icon: '―', keywords: 'separator pemisah garis hr' },
    { type: 'button', label: 'Tombol', icon: '▭', keywords: 'button tombol link' },
    { type: 'video', label: 'Video', icon: '▶', keywords: 'video youtube vimeo embed' },
    { type: 'html', label: 'HTML', icon: '‹›', keywords: 'html kustom custom' },
    { type: 'columns', label: 'Kolom', icon: '▥', keywords: 'columns kolom layout' },
    { type: 'spacer', label: 'Spasi', icon: '↕', keywords: 'spacer spasi jarak' },
  ];
  const TYPE_BY = Object.fromEntries(TYPES.map((t) => [t.type, t]));
  const TEXTUAL = new Set(['paragraph', 'heading', 'quote', 'list', 'code']);
  const INLINE_TYPES = new Set(['paragraph', 'heading', 'quote', 'list', 'table']);

  const DEFAULTS = {
    paragraph: () => ({ text: '', align: '' }),
    heading: () => ({ level: 2, text: '', align: '' }),
    image: () => ({ media_id: '', alt: '', caption: '', align: '', link: '' }),
    gallery: () => ({ columns: 3, images: [] }),
    quote: () => ({ text: '', citation: '' }),
    list: () => ({ ordered: false, items: [''] }),
    table: () => ({ header: true, caption: '', rows: [['', '', ''], ['', '', ''], ['', '', '']] }),
    code: () => ({ language: '', code: '' }),
    separator: () => ({ style: 'line' }),
    button: () => ({ text: '', url: '', style: 'primary', new_tab: false }),
    video: () => ({ url: '', provider: '', video_id: '', caption: '' }),
    html: () => ({ html: '' }),
    columns: () => ({ columns: [{ blocks: [] }, { blocks: [] }] }),
    spacer: () => ({ size: 'md' }),
  };

  const createBlock = (type) => ({ id: uid(), type, data: DEFAULTS[type]() });

  /* ================= state ================= */

  const state = { blocks: [], selectedId: null, dirty: false, loadError: false };
  const history = { past: [], future: [] };
  let syncers = [];
  let busy = false;
  let submitting = false;
  let changeSeq = 0;
  let autosavedSeq = 0;
  let autosaveTimer = 0;
  let lastEditable = null;

  function normalizeLoaded(raw) {
    if (!raw || typeof raw !== 'object' || typeof raw.type !== 'string') return null;
    const block = {
      id: validId(raw.id) ? raw.id : uid(),
      type: raw.type,
      data: raw.data && typeof raw.data === 'object' ? raw.data : {},
    };
    const make = DEFAULTS[block.type];
    if (!make) {
      block.unknown = true; // tipe dari plugin: dipertahankan apa adanya
      return block;
    }
    const base = make();
    const d = Object.assign(base, block.data);
    for (const k of Object.keys(base)) {
      if (typeof base[k] === 'string' && typeof d[k] !== 'string') d[k] = '';
    }
    block.data = d;

    switch (block.type) {
      case 'paragraph':
      case 'quote':
        d.text = cleanInline(d.text);
        break;
      case 'heading':
        d.text = cleanInline(d.text);
        d.level = clampInt(d.level, 2, 6, 2);
        break;
      case 'list':
        d.ordered = !!d.ordered;
        d.items = Array.isArray(d.items) ? d.items.map((s) => cleanInline(String(s))) : [];
        if (!d.items.length) d.items = [''];
        break;
      case 'table': {
        d.header = d.header !== false;
        d.caption = plainText(d.caption);
        let rows = Array.isArray(d.rows)
          ? d.rows.slice(0, TABLE_MAX_ROWS).map((r) =>
              Array.isArray(r) ? r.slice(0, TABLE_MAX_COLS).map((c) => cleanInline(String(c == null ? '' : c))) : [])
          : [];
        if (!rows.length) rows = DEFAULTS.table().rows;
        const cols = Math.max(1, ...rows.map((r) => r.length));
        rows.forEach((r) => { while (r.length < cols) r.push(''); });
        d.rows = rows;
        break;
      }
      case 'image':
        d.caption = plainText(d.caption);
        break;
      case 'gallery':
        d.columns = clampInt(d.columns, 1, 6, 3);
        d.images = Array.isArray(d.images)
          ? d.images.map((i) => ({
              media_id: String((i && i.media_id) || ''),
              alt: String((i && i.alt) || ''),
              caption: String((i && i.caption) || ''),
            }))
          : [];
        break;
      case 'video':
        d.url = videoUrl(d.provider, d.video_id) || d.url;
        break;
      case 'button':
        d.new_tab = !!d.new_tab;
        break;
      case 'columns': {
        const cols = Array.isArray(d.columns) ? d.columns.slice(0, 4) : [];
        d.columns = cols.map((c) => ({
          blocks: (c && Array.isArray(c.blocks) ? c.blocks : []).map(normalizeLoaded).filter(Boolean),
        }));
        while (d.columns.length < 2) d.columns.push({ blocks: [] });
        break;
      }
      default:
    }
    return block;
  }

  function load() {
    let doc;
    try {
      doc = JSON.parse(contentInput.value || '{}');
    } catch {
      state.loadError = true;
      return;
    }
    const arr = Array.isArray(doc) ? doc : doc && Array.isArray(doc.blocks) ? doc.blocks : [];
    state.blocks = arr.map(normalizeLoaded).filter(Boolean);
  }

  function findLoc(id, list = state.blocks, depth = 0) {
    for (let i = 0; i < list.length; i++) {
      const b = list[i];
      if (b.id === id) return { list, index: i, block: b, depth };
      if (b.type === 'columns' && !b.unknown) {
        for (const c of b.data.columns) {
          const r = findLoc(id, c.blocks, depth + 1);
          if (r) return r;
        }
      }
    }
    return null;
  }

  const flush = () => syncers.forEach((fn) => fn());
  const snapshot = () => JSON.stringify(state.blocks);

  function pushHistory() {
    flush();
    history.past.push(snapshot());
    if (history.past.length > 60) history.past.shift();
    history.future.length = 0;
    updateHistoryUI();
  }

  function undo() {
    if (!history.past.length) return;
    flush();
    history.future.push(snapshot());
    state.blocks = JSON.parse(history.past.pop());
    markDirty();
    rerender();
  }

  function redo() {
    if (!history.future.length) return;
    flush();
    history.past.push(snapshot());
    state.blocks = JSON.parse(history.future.pop());
    markDirty();
    rerender();
  }

  const undoBtn = document.getElementById('be-undo');
  const redoBtn = document.getElementById('be-redo');
  function updateHistoryUI() {
    if (undoBtn) undoBtn.disabled = !history.past.length;
    if (redoBtn) redoBtn.disabled = !history.future.length;
  }

  /* ================= serialisasi dan validasi ================= */

  function serializeBlocks(list) {
    const out = [];
    for (const b of list) {
      const s = serializeBlock(b);
      if (s) out.push(s);
    }
    return out;
  }

  function serializeBlock(b) {
    if (b.unknown) return { id: b.id, type: b.type, data: b.data };
    const d = b.data;
    const mk = (data) => ({ id: b.id, type: b.type, data });
    switch (b.type) {
      case 'paragraph': {
        const text = cleanInline(d.text);
        if (!text) return null;
        const data = { text };
        if (d.align) data.align = d.align;
        return mk(data);
      }
      case 'heading': {
        const text = cleanInline(d.text);
        if (!text) return null;
        const data = { level: d.level, text };
        if (d.align) data.align = d.align;
        return mk(data);
      }
      case 'image': {
        const id = (d.media_id || '').trim().toLowerCase();
        if (!id && !d.alt.trim() && !d.caption.trim() && !d.link.trim()) return null;
        const data = { media_id: id };
        if (d.alt.trim()) data.alt = d.alt.trim();
        if (d.caption.trim()) data.caption = d.caption.trim();
        if (d.align) data.align = d.align;
        if (d.link.trim()) data.link = d.link.trim();
        return mk(data);
      }
      case 'gallery': {
        const images = d.images
          .filter((i) => i.media_id.trim())
          .map((i) => {
            const o = { media_id: i.media_id.trim().toLowerCase() };
            if (i.alt.trim()) o.alt = i.alt.trim();
            if (i.caption.trim()) o.caption = i.caption.trim();
            return o;
          });
        if (!images.length) return null;
        return mk({ columns: d.columns, images });
      }
      case 'quote': {
        const text = cleanInline(d.text);
        if (!text) return null;
        const data = { text };
        if (d.citation.trim()) data.citation = d.citation.trim();
        return mk(data);
      }
      case 'list': {
        const items = d.items.map(cleanInline).filter(Boolean);
        if (!items.length) return null;
        return mk({ ordered: !!d.ordered, items });
      }
      case 'table': {
        const rows = d.rows.map((r) => r.map(cleanInline));
        if (!rows.some((r) => r.some(Boolean))) return null;
        const data = { header: !!d.header, rows };
        if (d.caption.trim()) data.caption = d.caption.trim();
        return mk(data);
      }
      case 'code': {
        if (!d.code.trim()) return null;
        const data = { code: d.code };
        if (d.language.trim()) data.language = d.language.trim().toLowerCase();
        return mk(data);
      }
      case 'separator':
        return mk({ style: d.style });
      case 'button': {
        if (!d.text.trim() && !d.url.trim()) return null;
        return mk({ text: d.text.trim(), url: d.url.trim(), style: d.style, new_tab: !!d.new_tab });
      }
      case 'video': {
        const url = (d.url || '').trim();
        const hasStored = d.provider && d.video_id;
        if (!url && !hasStored) return null;
        const data = {};
        if (url && url !== videoUrl(d.provider, d.video_id)) data.url = url;
        else {
          data.provider = d.provider;
          data.video_id = d.video_id;
        }
        if (d.caption.trim()) data.caption = d.caption.trim();
        return mk(data);
      }
      case 'html':
        if (!d.html.trim()) return null;
        return mk({ html: d.html });
      case 'columns':
        return mk({ columns: d.columns.map((c) => ({ blocks: serializeBlocks(c.blocks) })) });
      case 'spacer':
        return mk({ size: d.size });
      default:
        return null;
    }
  }

  function validateBlock(b) {
    if (b.unknown) return null;
    const d = b.data;
    switch (b.type) {
      case 'image':
        if (serializeBlock(b)) {
          if (!UUID_RE.test((d.media_id || '').trim().toLowerCase())) return 'ID media gambar tidak valid (harus berbentuk UUID).';
          if (d.link.trim() && !validUrl(d.link)) return 'Tautan gambar tidak valid.';
        }
        break;
      case 'gallery':
        for (const i of d.images) {
          if (i.media_id.trim() && !UUID_RE.test(i.media_id.trim().toLowerCase())) return 'ID media galeri tidak valid (harus berbentuk UUID).';
        }
        break;
      case 'button':
        if (d.text.trim() || d.url.trim()) {
          if (!d.text.trim()) return 'Teks tombol wajib diisi.';
          if (!validUrl(d.url)) return 'URL tombol tidak valid.';
        }
        break;
      case 'video': {
        const url = (d.url || '').trim();
        if (url && url !== videoUrl(d.provider, d.video_id) && !parseVideoUrl(url)) return 'URL video tidak didukung (hanya YouTube dan Vimeo).';
        break;
      }
      case 'code':
        if (!LANG_RE.test(d.language.trim().toLowerCase())) return 'Bahasa kode tidak valid.';
        break;
      default:
    }
    return null;
  }

  function validateAll() {
    flush();
    const find = (list) => {
      for (const b of list) {
        const msg = validateBlock(b);
        if (msg) return { block: b, message: msg };
        if (b.type === 'columns' && !b.unknown) {
          for (const c of b.data.columns) {
            const r = find(c.blocks);
            if (r) return r;
          }
        }
      }
      return null;
    };
    return find(state.blocks);
  }

  function syncInput() {
    if (state.loadError) return;
    flush();
    contentInput.value = JSON.stringify({ version: 1, blocks: serializeBlocks(state.blocks) });
  }

  /* ================= status, banner, dirty ================= */

  const setStatus = (t) => { if (statusText) statusText.textContent = t; };

  function showBanner(msg) {
    if (!banner) return;
    banner.textContent = msg;
    banner.hidden = false;
    banner.scrollIntoView({ block: 'nearest' });
  }

  function hideBanner() {
    if (banner && !banner.hidden) {
      banner.hidden = true;
      banner.textContent = '';
    }
  }

  function markDirty() {
    state.dirty = true;
    changeSeq++;
    hideBanner();
    root.querySelectorAll('.has-error').forEach((n) => n.classList.remove('has-error'));
    setStatus('Perubahan belum disimpan');
    scheduleAutosave();
  }

  function reportProblem(p) {
    root.querySelectorAll('.has-error').forEach((n) => n.classList.remove('has-error'));
    const w = blockEl(p.block.id);
    if (w) w.classList.add('has-error');
    const meta = TYPE_BY[p.block.type];
    showBanner((meta ? 'Blok ' + meta.label + ': ' : '') + p.message);
    focusBlock(p.block.id, 'start');
  }

  /* ================= caret ================= */

  function caretAtStart(el) {
    const sel = getSelection();
    if (!sel || !sel.rangeCount || !sel.isCollapsed || !el.contains(sel.anchorNode)) return false;
    const r = document.createRange();
    r.selectNodeContents(el);
    r.setEnd(sel.anchorNode, sel.anchorOffset);
    return r.toString() === '' && !r.cloneContents().querySelector('br, a, img');
  }

  function caretAtEnd(el) {
    const sel = getSelection();
    if (!sel || !sel.rangeCount || !sel.isCollapsed || !el.contains(sel.anchorNode)) return false;
    const r = document.createRange();
    r.selectNodeContents(el);
    r.setStart(sel.anchorNode, sel.anchorOffset);
    return r.toString() === '';
  }

  function locateOffset(el, n) {
    const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    let node;
    let left = n;
    while ((node = walker.nextNode())) {
      if (left <= node.nodeValue.length) return { node, offset: left };
      left -= node.nodeValue.length;
    }
    return null;
  }

  function placeCaret(el, where) {
    const sel = getSelection();
    const r = document.createRange();
    if (typeof where === 'number') {
      const pos = locateOffset(el, where);
      if (pos) {
        r.setStart(pos.node, pos.offset);
        r.collapse(true);
        sel.removeAllRanges();
        sel.addRange(r);
        return;
      }
      where = 'end';
    }
    r.selectNodeContents(el);
    r.collapse(where === 'start');
    sel.removeAllRanges();
    sel.addRange(r);
  }

  // Memotong isi el di posisi kursor; el menyisakan bagian kepala.
  function splitAtCaret(el) {
    const sel = getSelection();
    const range = sel.getRangeAt(0);
    if (!range.collapsed) range.deleteContents();
    const tailRange = document.createRange();
    tailRange.selectNodeContents(el);
    tailRange.setStart(range.endContainer, range.endOffset);
    const tmp = document.createElement('div');
    tmp.appendChild(tailRange.extractContents());
    return { head: cleanInline(el.innerHTML), tail: cleanInline(tmp.innerHTML) };
  }

  const blockEl = (id) => root.querySelector('.be-block[data-id="' + id + '"]');

  function focusBlock(id, where) {
    const w = blockEl(id);
    if (!w) return;
    w.scrollIntoView({ block: 'nearest' });
    if (w.dataset.type !== 'columns') {
      const eds = w.querySelectorAll('[contenteditable="true"]');
      if (eds.length) {
        const ed = where === 'end' || typeof where === 'number' ? eds[eds.length - 1] : eds[0];
        ed.focus();
        placeCaret(ed, where === undefined ? 'end' : where);
        return;
      }
      const field = w.querySelector('input:not([type="checkbox"]), textarea, select');
      if (field) {
        field.focus();
        return;
      }
    }
    w.focus();
  }

  function focusNeighbor(block, dir) {
    const loc = findLoc(block.id);
    if (!loc) return false;
    const target = loc.list[loc.index + dir];
    if (!target) return false;
    focusBlock(target.id, dir < 0 ? 'end' : 'start');
    return true;
  }

  /* ================= menu penyisip ================= */

  const menuState = { open: false, mode: '', el: null, listEl: null, search: null, items: [], active: 0, onPick: null, allowed: [], anchor: null };

  function allowedTypes(depth) {
    return TYPES.filter((t) => (t.type !== 'html' || canHTML) && (t.type !== 'columns' || depth === 0));
  }

  function openMenu(cfg) {
    const { anchor, mode = 'full', query = '', allowed, onPick } = cfg;

    if (menuState.open) {
      if (mode === 'slash' && menuState.mode === 'slash' && menuState.anchor === anchor) {
        menuState.onPick = onPick;
        menuState.allowed = allowed;
        setMenuQuery(query);
        return;
      }
      const same = menuState.anchor === anchor && mode === 'full';
      closeMenu();
      if (same) return;
    }

    const el = h('div', { class: 'be-menu', role: 'dialog', 'aria-label': 'Pilih blok' });
    let search = null;
    if (mode === 'full') {
      search = h('input', { type: 'search', class: 'be-input be-menu-search', placeholder: 'Cari blok…', 'aria-label': 'Cari blok', autocomplete: 'off' });
      search.addEventListener('input', () => setMenuQuery(search.value));
      search.addEventListener('keydown', onMenuKeydown);
      el.append(search);
    }
    const listEl = h('ul', { class: 'be-menu-list', role: 'listbox' });
    el.append(listEl);
    document.body.append(el);

    Object.assign(menuState, { open: true, mode, el, listEl, search, onPick, allowed, anchor, items: [], active: 0 });

    if (window.innerWidth >= 640) {
      const r = anchor.getBoundingClientRect();
      el.style.top = window.scrollY + r.bottom + 6 + 'px';
      const left = Math.min(window.scrollX + r.left, window.scrollX + window.innerWidth - el.offsetWidth - 8);
      el.style.left = Math.max(8, left) + 'px';
    }

    setMenuQuery(query);
    document.addEventListener('pointerdown', onOutsidePointer, true);
    if (search) search.focus();
  }

  function setMenuQuery(q) {
    const needle = (q || '').toLowerCase().trim();
    menuState.items = menuState.allowed.filter((t) => !needle || (t.label + ' ' + t.type + ' ' + t.keywords).toLowerCase().includes(needle));
    menuState.active = 0;
    menuState.listEl.textContent = '';
    if (!menuState.items.length) {
      menuState.listEl.append(h('li', { class: 'be-menu-empty' }, 'Tidak ada blok yang cocok'));
      return;
    }
    menuState.items.forEach((t, i) => {
      const btn = h('button', { type: 'button', class: 'be-menu-item' + (i === 0 ? ' is-active' : ''), role: 'option' }, h('span', { class: 'be-menu-icon', 'aria-hidden': 'true' }, t.icon), h('span', null, t.label));
      btn.addEventListener('mousedown', (e) => e.preventDefault());
      btn.addEventListener('click', () => {
        menuState.active = i;
        menuPick();
      });
      menuState.listEl.append(h('li', null, btn));
    });
  }

  function menuMove(dir) {
    const n = menuState.items.length;
    if (!n) return;
    menuState.active = (menuState.active + dir + n) % n;
    const btns = menuState.listEl.querySelectorAll('.be-menu-item');
    btns.forEach((b, i) => b.classList.toggle('is-active', i === menuState.active));
    if (btns[menuState.active]) btns[menuState.active].scrollIntoView({ block: 'nearest' });
  }

  function menuPick() {
    const item = menuState.items[menuState.active];
    if (!item) return false;
    const cb = menuState.onPick;
    closeMenu();
    if (cb) cb(item.type);
    return true;
  }

  function onMenuKeydown(e) {
    if (e.key === 'ArrowDown') { e.preventDefault(); menuMove(1); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); menuMove(-1); }
    else if (e.key === 'Enter') { e.preventDefault(); menuPick(); }
    else if (e.key === 'Escape') { e.preventDefault(); closeMenu(); }
  }

  function onOutsidePointer(e) {
    if (menuState.el && !menuState.el.contains(e.target) && e.target !== menuState.anchor) closeMenu();
  }

  function closeMenu() {
    if (!menuState.open) return;
    document.removeEventListener('pointerdown', onOutsidePointer, true);
    if (menuState.el) menuState.el.remove();
    Object.assign(menuState, { open: false, mode: '', el: null, listEl: null, search: null, items: [], onPick: null, anchor: null });
  }

  function openInserter(anchor, list, index, depth) {
    openMenu({ anchor, mode: 'full', allowed: allowedTypes(depth), onPick: (type) => insertBlock(list, index, type) });
  }

  /* ================= operasi blok ================= */

  function insertBlock(list, index, type) {
    pushHistory();
    const b = createBlock(type);
    const prev = list[index - 1];
    if (prev && prev.type === 'paragraph' && !prev.unknown && !cleanInline(prev.data.text)) list.splice(index - 1, 1, b);
    else list.splice(index, 0, b);
    markDirty();
    rerender({ focusId: b.id, caret: 'start' });
  }

  function replaceBlock(block, type) {
    pushHistory();
    if (type === 'paragraph') block.data = DEFAULTS.paragraph();
    else {
      block.type = type;
      block.data = DEFAULTS[type]();
    }
    markDirty();
    rerender({ focusId: block.id, caret: 'start' });
  }

  function moveBlock(block, list, dir) {
    const i = list.indexOf(block);
    const j = i + dir;
    if (i < 0 || j < 0 || j >= list.length) return;
    pushHistory();
    list.splice(i, 1);
    list.splice(j, 0, block);
    markDirty();
    rerender({ focusId: block.id });
  }

  function cloneWithNewIds(b) {
    const c = JSON.parse(JSON.stringify(b));
    const fix = (x) => {
      x.id = uid();
      if (x.type === 'columns' && !x.unknown) x.data.columns.forEach((col) => col.blocks.forEach(fix));
    };
    fix(c);
    return c;
  }

  function duplicateBlock(block, list) {
    pushHistory();
    const copy = cloneWithNewIds(block);
    list.splice(list.indexOf(block) + 1, 0, copy);
    markDirty();
    rerender({ focusId: copy.id });
  }

  function deleteBlock(block, list) {
    pushHistory();
    const i = list.indexOf(block);
    list.splice(i, 1);
    const near = list[i - 1] || list[i];
    markDirty();
    rerender({ focusId: near ? near.id : null, caret: 'end' });
  }

  function textOf(block) {
    const d = block.data;
    if (block.type === 'list') return d.items.join('<br>');
    if (block.type === 'code') return escapeText(d.code).replace(/\r?\n/g, '<br>');
    return d.text || '';
  }

  function convertTo(block, type) {
    if (block.type === type || !['paragraph', 'heading', 'quote', 'list', 'code'].includes(type)) return;
    pushHistory();
    const html = textOf(block);
    switch (type) {
      case 'paragraph': block.data = { text: html, align: '' }; break;
      case 'heading': block.data = { level: 2, text: html, align: '' }; break;
      case 'quote': block.data = { text: html, citation: '' }; break;
      case 'list': block.data = { ordered: false, items: html ? html.split(/<br>/i) : [''] }; break;
      case 'code': block.data = { language: '', code: plainText(html.replace(/<br>/gi, '\n')) }; break;
      default: return;
    }
    block.type = type;
    markDirty();
    rerender({ focusId: block.id, caret: 'end' });
  }

  function setColumnCount(block, n) {
    pushHistory();
    const cols = block.data.columns;
    while (cols.length < n) cols.push({ blocks: [] });
    while (cols.length > n) {
      const removed = cols.pop();
      cols[cols.length - 1].blocks.push(...removed.blocks); // tidak ada data yang hilang
    }
    markDirty();
    rerender({ focusId: block.id });
  }

  function ensureTrailing() {
    if (locked) return;
    const last = state.blocks[state.blocks.length - 1];
    if (!last || last.type !== 'paragraph' || last.unknown) state.blocks.push(createBlock('paragraph'));
  }

  /* ================= operasi tabel ================= */

  // Posisi sel yang sedang aktif di dalam blok tabel (bila tidak ada: baris terakhir, kolom pertama).
  function tablePos(block) {
    const w = blockEl(block.id);
    const d = block.data;
    if (w && lastEditable && lastEditable.dataset && lastEditable.dataset.r !== undefined && w.contains(lastEditable)) {
      return { r: Number(lastEditable.dataset.r), c: Number(lastEditable.dataset.c) };
    }
    return { r: d.rows.length - 1, c: 0 };
  }

  function tableOp(block, fn, cellAfter) {
    pushHistory(); // juga menyinkronkan isi sel dari DOM
    const ok = fn(block.data);
    if (ok === false) return;
    markDirty();
    rerender({ focusId: block.id, cell: cellAfter ? cellAfter(block.data) : null });
  }

  function tableAddRow(block, after) {
    if (block.data.rows.length >= TABLE_MAX_ROWS) { showBanner('Tabel maksimal ' + TABLE_MAX_ROWS + ' baris.'); return; }
    const at = Math.min(Math.max(after, 0), block.data.rows.length - 1) + 1;
    tableOp(block, (d) => {
      d.rows.splice(at, 0, new Array(d.rows[0].length).fill(''));
    }, () => ({ r: at, c: 0 }));
  }

  function tableAddCol(block, after, c0) {
    if (block.data.rows[0].length >= TABLE_MAX_COLS) { showBanner('Tabel maksimal ' + TABLE_MAX_COLS + ' kolom.'); return; }
    const at = Math.min(Math.max(after, 0), block.data.rows[0].length - 1) + 1;
    tableOp(block, (d) => {
      d.rows.forEach((r) => r.splice(at, 0, ''));
    }, (d) => ({ r: Math.min(c0, d.rows.length - 1), c: at }));
  }

  function tableDelRow(block, r) {
    if (block.data.rows.length <= 1) { showBanner('Tabel minimal punya satu baris. Hapus blok bila tidak diperlukan.'); return; }
    tableOp(block, (d) => {
      d.rows.splice(r, 1);
    }, (d) => ({ r: Math.min(r, d.rows.length - 1), c: 0 }));
  }

  function tableDelCol(block, c, r0) {
    if (block.data.rows[0].length <= 1) { showBanner('Tabel minimal punya satu kolom. Hapus blok bila tidak diperlukan.'); return; }
    tableOp(block, (d) => {
      d.rows.forEach((r) => r.splice(c, 1));
    }, (d) => ({ r: Math.min(r0, d.rows.length - 1), c: Math.min(c, d.rows[0].length - 1) }));
  }

  function tableToggleHeader(block) {
    const pos = tablePos(block);
    tableOp(block, (d) => {
      d.header = !d.header;
    }, () => pos);
  }

  /* ================= penyuntingan teks ================= */

  function exec(cmd, val) {
    document.execCommand(cmd, false, val);
    if (lastEditable) lastEditable.dispatchEvent(new Event('input', { bubbles: true }));
  }

  function onPaste(e) {
    e.preventDefault();
    const cd = e.clipboardData;
    if (!cd) return;
    const htmlData = cd.getData('text/html');
    const out = htmlData ? cleanInline(htmlData) : escapeText(cd.getData('text/plain')).replace(/\r?\n/g, '<br>');
    if (out) document.execCommand('insertHTML', false, out);
  }

  function editable(tag, cls, html, placeholder, block, key) {
    const el = h(tag, {
      class: cls,
      contenteditable: locked ? false : 'true',
      role: 'textbox',
      'aria-multiline': 'true',
      'aria-label': placeholder,
      'data-placeholder': placeholder,
      spellcheck: 'true',
    });
    el.innerHTML = cleanInline(html);
    if (!locked) {
      syncers.push(() => { block.data[key] = el.innerHTML; });
      el.addEventListener('input', () => { if (el.textContent === '') el.innerHTML = ''; });
      el.addEventListener('paste', onPaste);
    }
    return el;
  }

  function wireText(el, block, list, depth) {
    if (locked) return;
    el.addEventListener('beforeinput', (e) => onTextBeforeInput(e, el, block, list));
    el.addEventListener('keydown', (e) => onTextKeydown(e, el, block));
    el.addEventListener('input', () => onTextInput(el, block, depth));
  }

  function onTextBeforeInput(e, el, block, list) {
    if (e.inputType === 'insertParagraph') {
      e.preventDefault();
      if (menuState.open && menuState.mode === 'slash' && menuPick()) return;
      closeMenu();
      splitBlock(el, block, list);
    } else if (e.inputType === 'deleteContentBackward') {
      const sel = getSelection();
      if (sel && sel.isCollapsed && caretAtStart(el) && backspaceAtStart(el, block, list)) e.preventDefault();
    }
  }

  function onTextKeydown(e, el, block) {
    if (menuState.open && menuState.mode === 'slash') {
      if (e.key === 'ArrowDown') { e.preventDefault(); menuMove(1); return; }
      if (e.key === 'ArrowUp') { e.preventDefault(); menuMove(-1); return; }
      if (e.key === 'Escape') { e.preventDefault(); closeMenu(); return; }
      if (e.key === 'Enter' || e.key === 'Tab') {
        if (menuState.items.length) { e.preventDefault(); menuPick(); return; }
        closeMenu();
      }
    }
    if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      linkTool();
      return;
    }
    if (e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
    if (e.key === 'ArrowUp' && caretAtStart(el)) { if (focusNeighbor(block, -1)) e.preventDefault(); }
    else if (e.key === 'ArrowDown' && caretAtEnd(el)) { if (focusNeighbor(block, 1)) e.preventDefault(); }
  }

  function onTextInput(el, block, depth) {
    if (block.type !== 'paragraph') return;
    const txt = el.textContent || '';
    if (/^\/\S*$/.test(txt)) {
      openMenu({ anchor: el, mode: 'slash', query: txt.slice(1), allowed: allowedTypes(depth), onPick: (type) => replaceBlock(block, type) });
    } else if (menuState.open && menuState.mode === 'slash') {
      closeMenu();
    }
  }

  function splitBlock(el, block, list) {
    pushHistory(); // sebelum DOM diubah, agar "urungkan" kembali ke keadaan semula
    const { head, tail } = splitAtCaret(el);
    block.data.text = head;
    const nb = createBlock('paragraph');
    nb.data.text = tail;
    list.splice(list.indexOf(block) + 1, 0, nb);
    markDirty();
    rerender({ focusId: nb.id, caret: 'start' });
  }

  // Mengembalikan true bila Backspace sudah ditangani.
  function backspaceAtStart(el, block, list) {
    flush();
    const idx = list.indexOf(block);
    const html = cleanInline(el.innerHTML);

    if (block.type !== 'paragraph') {
      convertTo(block, 'paragraph');
      return true;
    }
    if (!html) {
      if (list.length <= 1 && list === state.blocks) return false;
      pushHistory();
      list.splice(idx, 1);
      const near = list[idx - 1] || list[idx];
      markDirty();
      rerender({ focusId: near ? near.id : null, caret: list[idx - 1] ? 'end' : 'start' });
      return true;
    }
    const prev = list[idx - 1];
    if (prev && !prev.unknown && ['paragraph', 'heading', 'quote'].includes(prev.type)) {
      pushHistory();
      const offset = plainText(prev.data.text).length;
      prev.data.text = (prev.data.text || '') + html;
      list.splice(idx, 1);
      markDirty();
      rerender({ focusId: prev.id, caret: offset });
      return true;
    }
    return false;
  }

  /* ================= tautan ================= */

  function linkTool() {
    const ed = lastEditable;
    const sel = getSelection();
    if (!ed || !sel.rangeCount || !ed.contains(sel.anchorNode)) {
      showBanner('Klik teks di dalam blok dulu, lalu pilih teks yang ingin ditautkan.');
      return;
    }
    if (sel.isCollapsed) {
      showBanner('Pilih (blok) teks yang ingin dijadikan tautan.');
      return;
    }
    const saved = sel.getRangeAt(0).cloneRange();
    let current = '';
    for (let n = sel.anchorNode; n && n !== ed; n = n.parentNode) {
      if (n.nodeType === 1 && n.tagName === 'A') { current = n.getAttribute('href') || ''; break; }
    }

    const restore = () => {
      ed.focus();
      const s = getSelection();
      s.removeAllRanges();
      s.addRange(saved);
    };
    const cancel = () => { renderBlockbar(); restore(); };
    const remove = () => { restore(); exec('unlink'); renderBlockbar(); };
    const apply = () => {
      const url = urlIn.value.trim();
      if (!url) { remove(); return; }
      if (!validUrl(url)) { showBanner('URL tautan tidak valid.'); urlIn.focus(); return; }
      hideBanner();
      restore();
      exec('createLink', url);
      renderBlockbar();
    };

    const urlIn = h('input', { type: 'text', class: 'be-input be-link-input', placeholder: 'https://… atau /halaman', 'aria-label': 'URL tautan', autocomplete: 'off', autocapitalize: 'none' });
    urlIn.value = current;
    urlIn.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') { e.preventDefault(); apply(); }
      else if (e.key === 'Escape') { e.preventDefault(); cancel(); }
    });

    blockbar.textContent = '';
    blockbar.append(urlIn, tbBtn('Terapkan', 'Terapkan tautan', apply, { cls: 'be-tb-solid' }), tbBtn('Hapus', 'Hapus tautan', remove), tbBtn('Batal', 'Batal', cancel));
    urlIn.focus();
  }

  /* ================= bilah alat blok ================= */

  function tbBtn(label, title, onClick, opts = {}) {
    const b = h('button', { type: 'button', class: 'be-tb' + (opts.cls ? ' ' + opts.cls : ''), title, 'aria-label': title, disabled: opts.disabled }, label);
    b.addEventListener('mousedown', (e) => e.preventDefault()); // jaga fokus dan seleksi teks
    b.addEventListener('click', onClick);
    return b;
  }

  function selectEl(options, value, onChange, label) {
    const sel = h('select', { class: 'be-select', 'aria-label': label, disabled: locked });
    options.forEach(([v, text]) => sel.append(h('option', { value: v, selected: v === value }, text)));
    sel.addEventListener('change', () => onChange(sel.value));
    return sel;
  }

  const sepEl = () => h('span', { class: 'be-sep', 'aria-hidden': 'true' });

  function renderBlockbar() {
    if (!blockbar) return;
    blockbar.textContent = '';
    if (locked) return;
    const loc = state.selectedId ? findLoc(state.selectedId) : null;
    if (!loc) {
      blockbar.append(h('span', { class: 'be-hint be-bar-hint' }, 'Ketuk sebuah blok untuk melihat alatnya. Ketik / di paragraf kosong untuk menambah blok.'));
      return;
    }
    buildToolbar(loc);
  }

  function buildToolbar(loc) {
    const { block, list, depth } = loc;
    const meta = TYPE_BY[block.type];
    const add = (...nodes) => nodes.forEach((n) => blockbar.append(n));
    const textual = TEXTUAL.has(block.type) && !block.unknown;

    const typeBtn = tbBtn((meta ? meta.icon + ' ' + meta.label : block.type), textual ? 'Ubah jenis blok' : 'Jenis blok', () => {
      if (!textual) return;
      openMenu({
        anchor: typeBtn,
        mode: 'full',
        allowed: allowedTypes(depth).filter((t) => TEXTUAL.has(t.type)),
        onPick: (type) => convertTo(block, type),
      });
    }, { cls: 'be-tb-type' });
    add(typeBtn);

    if (INLINE_TYPES.has(block.type) && !block.unknown) {
      add(sepEl());
      [['bold', 'B', 'Tebal (Ctrl+B)'], ['italic', 'I', 'Miring (Ctrl+I)'], ['underline', 'U', 'Garis bawah'], ['strikeThrough', 'S', 'Coret']].forEach(([cmd, label, title]) => {
        const b = tbBtn(label, title, () => exec(cmd), { cls: 'be-fmt-' + cmd });
        b.dataset.cmd = cmd;
        add(b);
      });
      add(tbBtn('Tautan', 'Sisipkan tautan (Ctrl+K)', linkTool));
    }

    if (block.type === 'heading') {
      add(sepEl(), selectEl([['2', 'H2'], ['3', 'H3'], ['4', 'H4'], ['5', 'H5'], ['6', 'H6']], String(block.data.level), (v) => {
        pushHistory();
        block.data.level = Number(v);
        markDirty();
        rerender({ focusId: block.id, caret: 'end' });
      }, 'Level judul'));
    }

    if (block.type === 'paragraph' || block.type === 'heading') {
      add(selectEl([['', 'Rata bawaan'], ['left', 'Kiri'], ['center', 'Tengah'], ['right', 'Kanan']], block.data.align || '', (v) => {
        block.data.align = v;
        const w = blockEl(block.id);
        const t = w && w.querySelector('[data-align-target]');
        if (t) t.style.textAlign = v;
        markDirty();
      }, 'Perataan teks'));
    }

    if (block.type === 'list') {
      add(tbBtn(block.data.ordered ? '1.' : '•', block.data.ordered ? 'Daftar bernomor (ketuk: butir)' : 'Daftar butir (ketuk: bernomor)', () => {
        pushHistory();
        block.data.ordered = !block.data.ordered;
        markDirty();
        rerender({ focusId: block.id, caret: 'end' });
      }));
    }

    if (block.type === 'table' && !block.unknown) {
      const hdr = tbBtn('Baris judul', 'Jadikan baris pertama sebagai judul kolom', () => tableToggleHeader(block));
      hdr.setAttribute('aria-pressed', block.data.header ? 'true' : 'false');
      add(sepEl(), hdr, sepEl(),
        tbBtn('+ Baris', 'Tambah baris di bawah baris aktif', () => tableAddRow(block, tablePos(block).r)),
        tbBtn('+ Kolom', 'Tambah kolom di kanan kolom aktif', () => { const p = tablePos(block); tableAddCol(block, p.c, p.r); }),
        tbBtn('− Baris', 'Hapus baris aktif', () => tableDelRow(block, tablePos(block).r), { cls: 'be-tb-danger' }),
        tbBtn('− Kolom', 'Hapus kolom aktif', () => { const p = tablePos(block); tableDelCol(block, p.c, p.r); }, { cls: 'be-tb-danger' }));
    }

    if (block.type === 'separator') {
      add(sepEl(), selectEl([['line', 'Garis'], ['dots', 'Titik']], block.data.style, (v) => {
        block.data.style = v;
        const w = blockEl(block.id);
        const t = w && w.querySelector('[data-sep]');
        if (t) t.className = 'be-sep-' + v;
        markDirty();
      }, 'Gaya pemisah'));
    }

    if (block.type === 'spacer') {
      add(sepEl(), selectEl([['sm', 'Kecil'], ['md', 'Sedang'], ['lg', 'Besar'], ['xl', 'Sangat besar']], block.data.size, (v) => {
        block.data.size = v;
        const w = blockEl(block.id);
        const t = w && w.querySelector('[data-spacer]');
        if (t) t.className = 'be-spacer be-sp-' + v;
        markDirty();
      }, 'Ukuran spasi'));
    }

    if (block.type === 'columns' && !block.unknown) {
      add(sepEl(), selectEl([['2', '2 kolom'], ['3', '3 kolom'], ['4', '4 kolom']], String(block.data.columns.length), (v) => setColumnCount(block, Number(v)), 'Jumlah kolom'));
    }

    add(h('span', { class: 'be-tb-spacer' }));
    add(
      tbBtn('↑', 'Pindahkan ke atas', () => moveBlock(block, list, -1), { disabled: list.indexOf(block) === 0 }),
      tbBtn('↓', 'Pindahkan ke bawah', () => moveBlock(block, list, 1), { disabled: list.indexOf(block) === list.length - 1 }),
      tbBtn('⧉', 'Gandakan blok', () => duplicateBlock(block, list)),
      tbBtn('✕', 'Hapus blok', () => deleteBlock(block, list), { cls: 'be-tb-danger' }),
    );
  }

  document.addEventListener('selectionchange', () => {
    if (!blockbar) return;
    blockbar.querySelectorAll('[data-cmd]').forEach((b) => {
      let on = false;
      try { on = document.queryCommandState(b.dataset.cmd); } catch { /* abaikan */ }
      b.setAttribute('aria-pressed', on ? 'true' : 'false');
    });
  });

  function select(id) {
    if (state.selectedId === id) return;
    state.selectedId = id;
    root.querySelectorAll('.is-selected, .has-selected-child').forEach((n) => n.classList.remove('is-selected', 'has-selected-child'));
    if (id) {
      const w = blockEl(id);
      if (w) {
        w.classList.add('is-selected');
        let p = w.parentElement ? w.parentElement.closest('.be-block') : null;
        while (p) {
          p.classList.add('has-selected-child');
          p = p.parentElement ? p.parentElement.closest('.be-block') : null;
        }
      }
    }
    renderBlockbar();
  }

  /* ================= render ================= */

  function field(label, control, wide) {
    return h('label', { class: 'be-field' + (wide ? ' is-wide' : '') }, h('span', { class: 'be-field-label' }, label), control);
  }

  function textInput(obj, key, opts = {}) {
    const el = h('input', {
      type: 'text',
      class: 'be-input' + (opts.mono ? ' be-mono' : ''),
      placeholder: opts.placeholder || '',
      maxlength: opts.maxlength || false,
      disabled: locked,
      autocomplete: 'off',
      spellcheck: 'false',
      'aria-label': opts.label || opts.placeholder || key,
    });
    el.value = obj[key] == null ? '' : String(obj[key]);
    el.addEventListener('input', () => { obj[key] = el.value; });
    return el;
  }

  function autogrow(el) {
    if (!el.scrollHeight) return;
    el.style.height = 'auto';
    el.style.height = Math.min(el.scrollHeight + 2, 600) + 'px';
  }

  function renderList(list, depth) {
    const wrap = h('div', { class: 'be-list' });
    const slot = (index) => h('div', { class: 'be-slot' }, h('button', {
      type: 'button',
      class: 'be-plus',
      title: 'Tambah blok',
      'aria-label': 'Tambah blok di sini',
      onclick: (e) => openInserter(e.currentTarget, list, index, depth),
    }, '+'));

    if (!locked) wrap.append(slot(0));
    list.forEach((block, i) => {
      wrap.append(renderBlock(block, list, depth));
      if (!locked) wrap.append(slot(i + 1));
    });
    if (!locked && depth > 0 && list.length === 0) {
      wrap.append(h('button', { type: 'button', class: 'be-col-add', onclick: (e) => openInserter(e.currentTarget, list, 0, depth) }, '+ Tambah blok'));
    }
    return wrap;
  }

  function renderBlock(block, list, depth) {
    const wrap = h('div', {
      class: 'be-block be-t-' + block.type.replace(/[^a-z0-9-]/g, '-'),
      'data-id': block.id,
      'data-type': block.type,
      tabindex: '-1',
    });
    if (depth === 0 && list[list.length - 1] === block && block.type === 'paragraph' && !block.unknown && !cleanInline(block.data.text)) {
      wrap.classList.add('is-appender');
    }
    const body = h('div', { class: 'be-body' }, bodyFor(block, list, depth));
    wrap.append(body);
    wrap.addEventListener('click', (e) => {
      if (e.target === wrap || e.target === body) wrap.focus();
    });
    return wrap;
  }

  function bodyFor(block, list, depth) {
    if (block.unknown) {
      return h('div', { class: 'be-unknown' }, 'Blok “' + block.type + '” tidak dikenali editor ini. Isinya tetap disimpan apa adanya.');
    }
    switch (block.type) {
      case 'paragraph': return bodyParagraph(block, list, depth);
      case 'heading': return bodyHeading(block, list, depth);
      case 'quote': return bodyQuote(block, list, depth);
      case 'list': return bodyList(block, list);
      case 'table': return bodyTable(block);
      case 'code': return bodyCode(block);
      case 'image': return bodyImage(block);
      case 'gallery': return bodyGallery(block);
      case 'separator': return h('div', { class: 'be-sep-' + block.data.style, 'data-sep': '1', role: 'separator' });
      case 'button': return bodyButton(block);
      case 'video': return bodyVideo(block);
      case 'html': return bodyHTML(block);
      case 'columns': return bodyColumns(block, depth);
      case 'spacer': return h('div', { class: 'be-spacer be-sp-' + block.data.size, 'data-spacer': '1' }, 'Spasi');
      default: return null;
    }
  }

  function bodyParagraph(block, list, depth) {
    const el = editable('p', 'be-p', block.data.text, 'Ketik / untuk memilih blok', block, 'text');
    el.dataset.alignTarget = '1';
    el.style.textAlign = block.data.align || '';
    wireText(el, block, list, depth);
    return el;
  }

  function bodyHeading(block, list, depth) {
    const el = editable('h' + block.data.level, 'be-h', block.data.text, 'Judul', block, 'text');
    el.dataset.alignTarget = '1';
    el.style.textAlign = block.data.align || '';
    wireText(el, block, list, depth);
    return el;
  }

  function bodyQuote(block, list, depth) {
    const q = editable('div', 'be-q', block.data.text, 'Tulis kutipan…', block, 'text');
    wireText(q, block, list, depth);
    const cite = textInput(block.data, 'citation', { placeholder: 'Sumber (opsional)', maxlength: 200 });
    cite.classList.add('be-cite');
    return h('blockquote', { class: 'be-quote' }, q, cite);
  }

  function bodyList(block, list) {
    const ul = h(block.data.ordered ? 'ol' : 'ul', { class: 'be-listbody' });

    const makeLi = (html) => {
      const li = h('li', { class: 'be-li', contenteditable: locked ? false : 'true', role: 'textbox', 'data-placeholder': 'Butir daftar', spellcheck: 'true' });
      li.innerHTML = cleanInline(html);
      if (!locked) {
        li.addEventListener('input', () => { if (li.textContent === '') li.innerHTML = ''; });
        li.addEventListener('paste', onPaste);
        li.addEventListener('beforeinput', (e) => onLiBeforeInput(e, li));
        li.addEventListener('keydown', (e) => onLiKeydown(e, li));
      }
      return li;
    };

    const onLiBeforeInput = (e, li) => {
      if (e.inputType === 'insertParagraph') {
        e.preventDefault();
        if (!cleanInline(li.innerHTML)) {
          // butir kosong: keluar dari daftar
          pushHistory();
          li.remove();
          const idx = list.indexOf(block);
          let focusId;
          if (!ul.children.length) {
            block.type = 'paragraph';
            block.data = DEFAULTS.paragraph();
            focusId = block.id;
          } else {
            const nb = createBlock('paragraph');
            list.splice(idx + 1, 0, nb);
            focusId = nb.id;
          }
          syncers.push(() => {});
          block.data.items = block.type === 'list' ? Array.from(ul.children).map((x) => x.innerHTML) : block.data.items;
          markDirty();
          rerender({ focusId, caret: 'start' });
          return;
        }
        const { head, tail } = splitAtCaret(li);
        li.innerHTML = head;
        const next = makeLi(tail);
        li.after(next);
        next.focus();
        placeCaret(next, 'start');
        markDirty();
      } else if (e.inputType === 'deleteContentBackward') {
        const sel = getSelection();
        if (!sel || !sel.isCollapsed || !caretAtStart(li)) return;
        const prev = li.previousElementSibling;
        if (!prev) {
          if (ul.children.length === 1 && !cleanInline(li.innerHTML)) {
            e.preventDefault();
            pushHistory();
            block.type = 'paragraph';
            block.data = DEFAULTS.paragraph();
            markDirty();
            rerender({ focusId: block.id, caret: 'start' });
          }
          return;
        }
        e.preventDefault();
        const offset = prev.textContent.length;
        prev.innerHTML = cleanInline(prev.innerHTML + li.innerHTML);
        li.remove();
        prev.focus();
        placeCaret(prev, offset);
        markDirty();
      }
    };

    const onLiKeydown = (e, li) => {
      if (e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) {
        if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'k') { e.preventDefault(); linkTool(); }
        return;
      }
      if (e.key === 'ArrowUp' && caretAtStart(li)) {
        const prev = li.previousElementSibling;
        if (prev) { e.preventDefault(); prev.focus(); placeCaret(prev, 'end'); }
        else if (focusNeighbor(block, -1)) e.preventDefault();
      } else if (e.key === 'ArrowDown' && caretAtEnd(li)) {
        const next = li.nextElementSibling;
        if (next) { e.preventDefault(); next.focus(); placeCaret(next, 'start'); }
        else if (focusNeighbor(block, 1)) e.preventDefault();
      }
    };

    block.data.items.forEach((it) => ul.append(makeLi(it)));
    if (!locked) syncers.push(() => { block.data.items = Array.from(ul.children).map((li) => li.innerHTML); });
    return ul;
  }

  function bodyTable(block) {
    const d = block.data;
    const tbody = h('tbody');
    const cellAt = (r, c) => {
      const w = blockEl(block.id);
      return w ? w.querySelector('[data-r="' + r + '"][data-c="' + c + '"]') : null;
    };

    const onCellKeydown = (e, cell) => {
      const r = Number(cell.dataset.r);
      const c = Number(cell.dataset.c);
      const rows = d.rows.length;
      const cols = d.rows[0].length;

      if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        linkTool();
        return;
      }
      if (e.ctrlKey || e.metaKey || e.altKey) return;

      if (e.key === 'Enter' && !e.shiftKey) {
        e.preventDefault();
        document.execCommand('insertLineBreak');
        cell.dispatchEvent(new Event('input', { bubbles: true }));
        return;
      }
      if (e.key === 'Tab') {
        e.preventDefault();
        const idx = r * cols + c + (e.shiftKey ? -1 : 1);
        if (idx < 0) { focusNeighbor(block, -1); return; }
        if (idx >= rows * cols) {
          if (e.shiftKey) return;
          tableAddRow(block, rows - 1);
          return;
        }
        const next = cellAt(Math.floor(idx / cols), idx % cols);
        if (next) { next.focus(); placeCaret(next, 'start'); }
        return;
      }
      if (e.shiftKey) return;
      if (e.key === 'ArrowUp' && caretAtStart(cell)) {
        e.preventDefault();
        const up = r > 0 ? cellAt(r - 1, c) : null;
        if (up) { up.focus(); placeCaret(up, 'end'); } else focusNeighbor(block, -1);
      } else if (e.key === 'ArrowDown' && caretAtEnd(cell)) {
        e.preventDefault();
        const down = r < rows - 1 ? cellAt(r + 1, c) : null;
        if (down) { down.focus(); placeCaret(down, 'start'); } else focusNeighbor(block, 1);
      }
    };

    d.rows.forEach((row, r) => {
      const tr = h('tr');
      row.forEach((html, c) => {
        const isHead = d.header && r === 0;
        const cell = h(isHead ? 'th' : 'td', {
          class: 'be-cell',
          contenteditable: locked ? false : 'true',
          role: 'textbox',
          'aria-label': (isHead ? 'Judul kolom ' : 'Sel ') + (c + 1) + (isHead ? '' : ', baris ' + (r + 1)),
          'data-r': r,
          'data-c': c,
          spellcheck: 'true',
        });
        cell.innerHTML = cleanInline(html);
        if (!locked) {
          cell.addEventListener('input', () => { if (cell.textContent === '') cell.innerHTML = ''; });
          cell.addEventListener('paste', onPaste);
          cell.addEventListener('keydown', (e) => onCellKeydown(e, cell));
        }
        tr.append(cell);
      });
      tbody.append(tr);
    });

    if (!locked) {
      syncers.push(() => {
        d.rows = Array.from(tbody.rows).map((tr) => Array.from(tr.cells).map((cell) => cell.innerHTML));
      });
    }

    const caption = textInput(d, 'caption', { placeholder: 'Keterangan tabel (opsional)', maxlength: 300, label: 'Keterangan tabel' });
    caption.classList.add('be-cite');
    return h('div', { class: 'be-table-wrap' }, h('div', { class: 'be-table-scroll' }, h('table', { class: 'be-table' }, tbody)), caption);
  }

  function bodyCode(block) {
    const d = block.data;
    const lang = textInput(d, 'language', { placeholder: 'Bahasa (mis. go, js, php)', maxlength: 20, mono: true, label: 'Bahasa kode' });
    const ta = h('textarea', { class: 'be-code-text', rows: 4, spellcheck: 'false', placeholder: 'Tulis kode…', disabled: locked, 'aria-label': 'Kode' }, d.code);
    ta.addEventListener('input', () => { d.code = ta.value; autogrow(ta); });
    return h('div', null, h('div', { class: 'be-code-head' }, lang), ta);
  }

  function bodyImage(block) {
    const d = block.data;
    return h('div', null,
      h('div', { class: 'be-media-frame' },
        h('span', { class: 'be-media-icon', 'aria-hidden': 'true' }, '▣'),
        h('div', null, h('strong', null, 'Gambar'), h('p', { class: 'be-hint' }, 'Pustaka media hadir di Phase 7. Sementara, tempel ID media (UUID) di bawah ini.'))),
      h('div', { class: 'be-fields' },
        field('ID media', textInput(d, 'media_id', { placeholder: 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx', mono: true, label: 'ID media' }), true),
        field('Teks alternatif', textInput(d, 'alt', { placeholder: 'Deskripsi gambar', maxlength: 300 }), true),
        field('Keterangan', textInput(d, 'caption', { placeholder: 'Keterangan gambar', maxlength: 500 }), true),
        field('Perataan', selectEl([['', 'Bawaan'], ['left', 'Kiri'], ['center', 'Tengah'], ['right', 'Kanan'], ['wide', 'Lebar'], ['full', 'Penuh']], d.align, (v) => { d.align = v; }, 'Perataan gambar')),
        field('Tautan (opsional)', textInput(d, 'link', { placeholder: 'https://… atau /halaman' }))));
  }

  function bodyGallery(block) {
    const d = block.data;
    const wrap = h('div');
    const build = () => {
      wrap.textContent = '';
      wrap.append(field('Jumlah kolom', selectEl([1, 2, 3, 4, 5, 6].map((n) => [String(n), String(n)]), String(d.columns), (v) => { d.columns = Number(v); }, 'Jumlah kolom galeri')));
      d.images.forEach((img, i) => {
        wrap.append(h('div', { class: 'be-gallery-row' },
          textInput(img, 'media_id', { placeholder: 'ID media (UUID)', mono: true, label: 'ID media' }),
          textInput(img, 'alt', { placeholder: 'Teks alternatif', maxlength: 300 }),
          locked ? null : h('button', { type: 'button', class: 'be-tb', title: 'Hapus gambar', 'aria-label': 'Hapus gambar', onclick: () => { d.images.splice(i, 1); markDirty(); build(); } }, '✕')));
      });
      if (!locked) {
        wrap.append(h('button', { type: 'button', class: 'be-add-row', onclick: () => { d.images.push({ media_id: '', alt: '', caption: '' }); markDirty(); build(); } }, '+ Tambah gambar'));
      }
    };
    build();
    return wrap;
  }

  function bodyButton(block) {
    const d = block.data;
    const preview = h('span', { class: 'be-btn-preview is-' + d.style }, d.text || 'Teks tombol');
    const textIn = textInput(d, 'text', { placeholder: 'Teks tombol', maxlength: 100 });
    textIn.addEventListener('input', () => { preview.textContent = d.text || 'Teks tombol'; });
    const check = h('input', { type: 'checkbox', disabled: locked });
    check.checked = !!d.new_tab;
    check.addEventListener('change', () => { d.new_tab = check.checked; });
    return h('div', null,
      h('div', { class: 'be-btn-row' }, preview),
      h('div', { class: 'be-fields' },
        field('Teks', textIn),
        field('URL', textInput(d, 'url', { placeholder: 'https://… atau /halaman' })),
        field('Gaya', selectEl([['primary', 'Utama'], ['secondary', 'Sekunder'], ['outline', 'Garis tepi']], d.style, (v) => { d.style = v; preview.className = 'be-btn-preview is-' + v; }, 'Gaya tombol')),
        h('label', { class: 'be-check' }, check, ' Buka di tab baru')));
  }

  function bodyVideo(block) {
    const d = block.data;
    const info = h('p', { class: 'be-hint' });
    const refresh = () => {
      const url = (d.url || '').trim();
      if (!url) { info.textContent = 'Tempel tautan YouTube atau Vimeo.'; info.classList.remove('is-error'); return; }
      const p = parseVideoUrl(url);
      info.textContent = p ? (p.provider === 'youtube' ? 'YouTube' : 'Vimeo') + ' · ID ' + p.id : 'URL tidak didukung (hanya YouTube dan Vimeo).';
      info.classList.toggle('is-error', !p);
    };
    const urlIn = textInput(d, 'url', { placeholder: 'https://www.youtube.com/watch?v=…', label: 'URL video' });
    urlIn.addEventListener('input', refresh);
    refresh();
    return h('div', null,
      h('div', { class: 'be-fields' }, field('URL video', urlIn, true), field('Keterangan', textInput(d, 'caption', { placeholder: 'Keterangan video', maxlength: 300 }), true)),
      info);
  }

  function bodyHTML(block) {
    const ta = h('textarea', { class: 'be-code-text', rows: 6, spellcheck: 'false', placeholder: '<div>HTML kustom</div>', disabled: locked || !canHTML, 'aria-label': 'HTML kustom' }, block.data.html);
    ta.addEventListener('input', () => { block.data.html = ta.value; autogrow(ta); });
    return h('div', null,
      h('p', { class: 'be-hint' }, canHTML ? 'HTML disanitasi saat disimpan: skrip dan atribut berbahaya dibuang.' : 'Anda tidak berhak mengubah blok HTML.'),
      ta);
  }

  function bodyColumns(block, depth) {
    const label = h('button', { type: 'button', class: 'be-col-label', onclick: () => { const w = blockEl(block.id); if (w) w.focus(); } }, '▥ Kolom (ketuk untuk memilih blok ini)');
    const grid = h('div', { class: 'be-columns be-cols-' + block.data.columns.length });
    block.data.columns.forEach((col) => grid.append(h('div', { class: 'be-col' }, renderList(col.blocks, depth + 1))));
    return h('div', null, label, grid);
  }

  function rerender(opts = {}) {
    closeMenu();
    syncers = [];
    state.selectedId = null;
    ensureTrailing();
    root.textContent = '';
    root.append(renderList(state.blocks, 0));
    root.querySelectorAll('textarea.be-code-text').forEach(autogrow);
    renderBlockbar();
    updateHistoryUI();
    if (opts.focusId) {
      requestAnimationFrame(() => {
        if (opts.cell) {
          const w = blockEl(opts.focusId);
          const cell = w && w.querySelector('[data-r="' + opts.cell.r + '"][data-c="' + opts.cell.c + '"]');
          if (cell) {
            cell.focus();
            placeCaret(cell, 'start');
            return;
          }
        }
        focusBlock(opts.focusId, opts.caret);
      });
    }
  }

  root.addEventListener('focusin', (e) => {
    if (e.target.isContentEditable) lastEditable = e.target;
    const w = e.target.closest ? e.target.closest('.be-block') : null;
    select(w ? w.dataset.id : null);
  });

  // Enter di kolom isian tidak boleh mengirim formulir.
  root.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && e.target.tagName === 'INPUT' && e.target.type !== 'checkbox') e.preventDefault();
  });

  /* ================= simpan, autosave, terbitkan ================= */

  function setBusy(on) {
    busy = on;
    document.querySelectorAll('[data-be-action]').forEach((b) => { b.disabled = on; });
  }

  async function readAlert(res) {
    try {
      const doc = new DOMParser().parseFromString(await res.text(), 'text/html');
      for (const a of doc.querySelectorAll('.alert-danger[role="alert"]')) {
        if (a.textContent.trim()) return a.textContent.trim();
      }
    } catch { /* abaikan */ }
    return '';
  }

  async function extractError(res) {
    const msg = await readAlert(res);
    if (msg) return msg;
    return res.status === 403 ? 'Anda tidak berhak melakukan tindakan ini.' : 'Gagal menyimpan (kode ' + res.status + ').';
  }

  // Menyimpan formulir lewat fetch tanpa memuat ulang halaman.
  async function saveViaFetch() {
    const problem = validateAll();
    if (problem) {
      reportProblem(problem);
      return { ok: false, error: '' };
    }
    syncInput();
    let res;
    try {
      res = await fetch(form.action, {
        method: 'POST',
        body: new URLSearchParams(new FormData(form)),
        credentials: 'same-origin',
        headers: { 'X-CSRF-Token': csrf() },
      });
    } catch {
      return { ok: false, error: 'Koneksi terputus. Coba lagi.' };
    }
    if (!res.ok) return { ok: false, error: await extractError(res) };
    // 6I: berlaku untuk artikel (/admin/posts) dan halaman (/admin/pages).
    const m = res.url.match(/\/admin\/(?:posts|pages)\/([0-9a-fA-F-]{36})\/edit/);
    if (!m) {
      // Server membalas 200 dengan formulir yang dirender ulang: ambil pesan kesalahannya.
      const msg = await readAlert(res);
      return { ok: false, error: msg || 'Respons server tidak dikenali.' };
    }
    return { ok: true, id: m[1] };
  }

  async function postStatus(url, body) {
    let res;
    try {
      res = await fetch(url, { method: 'POST', body, credentials: 'same-origin', headers: { 'X-CSRF-Token': csrf() } });
    } catch {
      showBanner('Koneksi terputus. Coba lagi.');
      return false;
    }
    if (!res.ok) {
      showBanner(await extractError(res));
      return false;
    }
    state.dirty = false;
    submitting = true;
    window.location.href = res.url;
    return true;
  }

  async function statusFlow(statusForm, submitter) {
    setBusy(true);
    const saved = await saveViaFetch();
    if (!saved.ok) {
      if (saved.error) showBanner(saved.error);
      setBusy(false);
      return;
    }
    const body = new URLSearchParams(new FormData(statusForm));
    body.set('status', submitter.value);
    if (!(await postStatus(statusForm.action, body))) setBusy(false);
  }

  async function publishNew() {
    setBusy(true);
    const saved = await saveViaFetch();
    if (!saved.ok) {
      if (saved.error) showBanner(saved.error);
      setBusy(false);
      return;
    }
    // Draf sudah dibuat: simpan berikutnya harus memperbarui, bukan membuat lagi.
    form.action = base + '/' + saved.id; // 6I
    form.dataset.autosaveUrl = base + '/' + saved.id + '/autosave'; // 6I
    const baseUpdated = form.querySelector('[name="base_updated_at"]');
    if (baseUpdated) baseUpdated.value = '';
    const body = new URLSearchParams({ csrf_token: csrf(), status: 'published' });
    if (!(await postStatus(base + '/' + saved.id + '/status', body))) setBusy(false); // 6I
  }

  function scheduleAutosave() {
    clearTimeout(autosaveTimer);
    if (!form.dataset.autosaveUrl || locked) return;
    autosaveTimer = setTimeout(autosave, 5000);
  }

  async function autosave() {
    const url = form.dataset.autosaveUrl;
    if (!url || locked || busy || submitting || changeSeq === autosavedSeq) return;
    const problem = validateAll();
    if (problem) {
      setStatus('Autosave ditunda: ' + problem.message);
      return;
    }
    const seq = changeSeq;
    syncInput();
    setStatus('Menyimpan otomatis…');
    try {
      const res = await fetch(url, {
        method: 'POST',
        body: new URLSearchParams(new FormData(form)),
        credentials: 'same-origin',
        headers: { 'X-CSRF-Token': csrf(), Accept: 'application/json' },
      });
      const data = await res.json().catch(() => ({}));
      if (res.ok && data.ok) {
        autosavedSeq = seq;
        setStatus('Autosave tersimpan ' + (data.at || ''));
      } else {
        setStatus(data.error || 'Autosave gagal.');
      }
    } catch {
      setStatus('Autosave gagal: koneksi terputus.');
    }
  }

  /* ================= panel samping ================= */

  const wide = window.matchMedia('(min-width: 1024px)');
  const SIDEBAR_KEY = 'nusa-be-sidebar';

  function toggleSidebar() {
    if (!layout) return;
    if (wide.matches) {
      const closed = layout.classList.toggle('is-sidebar-closed');
      try { localStorage.setItem(SIDEBAR_KEY, closed ? 'closed' : 'open'); } catch { /* abaikan */ }
    } else {
      layout.classList.toggle('is-sidebar-open');
    }
  }

  function initSidebar() {
    if (!layout) return;
    try {
      if (wide.matches && localStorage.getItem(SIDEBAR_KEY) === 'closed') layout.classList.add('is-sidebar-closed');
    } catch { /* abaikan */ }
    document.querySelectorAll('[data-sidebar-toggle]').forEach((b) => b.addEventListener('click', toggleSidebar));
    document.querySelectorAll('[data-sidebar-close]').forEach((b) => b.addEventListener('click', () => layout.classList.remove('is-sidebar-open')));
  }

  /* ================= inisialisasi ================= */

  try { document.execCommand('styleWithCSS', false, false); } catch { /* abaikan */ }
  initSidebar();

  load();
  if (state.loadError) {
    root.textContent = '';
    root.append(h('div', { class: 'alert alert-danger', role: 'alert' }, 'Editor tidak bisa membaca isi artikel ini. Isi lama tidak diubah. Hubungi administrator bila masalah berlanjut.'));
    return;
  }

  rerender();

  form.addEventListener('input', () => { if (!locked) markDirty(); });
  form.addEventListener('change', () => { if (!locked) markDirty(); });

  form.addEventListener('submit', (e) => {
    if (locked) return;
    const problem = validateAll();
    if (problem) {
      e.preventDefault();
      reportProblem(problem);
      return;
    }
    syncInput();
    // 6H: Pratinjau membuka tab baru (formtarget="_blank") dan editor tetap
    // terbuka, jadi jangan tandai "submitting" (autosave dan peringatan
    // keluar halaman harus tetap aktif).
    if (e.submitter && e.submitter.formTarget === '_blank') return;
    submitting = true;
  });

  const statusForm = document.getElementById('status-form');
  if (statusForm) {
    statusForm.addEventListener('submit', (e) => {
      const s = e.submitter;
      if (!s || !s.value) { e.preventDefault(); return; }
      if (s.value === 'trashed' || locked) { submitting = true; return; }
      e.preventDefault();
      statusFlow(statusForm, s);
    });
    const publishAt = document.getElementById('publish-at');
    if (publishAt) publishAt.addEventListener('keydown', (e) => { if (e.key === 'Enter') e.preventDefault(); });
  }

  const publishNewBtn = document.getElementById('be-publish-new');
  if (publishNewBtn) publishNewBtn.addEventListener('click', publishNew);

  const addBtn = document.getElementById('be-add');
  if (addBtn) {
    addBtn.addEventListener('click', () => {
      flush();
      const loc = state.selectedId ? findLoc(state.selectedId) : null;
      if (loc) openInserter(addBtn, loc.list, loc.index + 1, loc.depth);
      else openInserter(addBtn, state.blocks, state.blocks.length, 0);
    });
  }
  if (undoBtn) undoBtn.addEventListener('click', undo);
  if (redoBtn) redoBtn.addEventListener('click', redo);

  const titleInput = document.getElementById('p-title');
  if (titleInput) {
    titleInput.addEventListener('keydown', (e) => {
      if (e.key !== 'Enter') return;
      e.preventDefault();
      if (state.blocks[0]) focusBlock(state.blocks[0].id, 'start');
    });
  }

  document.addEventListener('keydown', (e) => {
    if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 's') {
      e.preventDefault();
      if (!locked && !busy) form.requestSubmit();
    }
  });

  window.addEventListener('beforeunload', (e) => {
    if (state.dirty && !submitting && !locked) {
      e.preventDefault();
      e.returnValue = '';
    }
  });
})();