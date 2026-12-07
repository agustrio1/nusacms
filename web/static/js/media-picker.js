/* NusaCMS pemilih gambar dari pustaka media.
 * Menyisipkan tombol "Pilih dari pustaka" ke blok gambar, baris galeri, dan
 * kolom gambar unggulan. Tidak mengubah block-editor.js: nilai diisi lewat
 * event "input" agar editor mencatatnya seperti ketikan biasa.
 * Aman untuk CSP (tanpa inline handler dan tanpa eval).
 */
(function () {
  'use strict';

  const editorRoot = document.getElementById('block-editor');
  const featured = document.getElementById('p-media');
  if (!editorRoot && !featured) return;

  const locked = editorRoot && editorRoot.dataset.locked === '1';
  if (locked) return;

  function h(tag, attrs, ...children) {
    const node = document.createElement(tag);
    if (attrs) {
      for (const [k, v] of Object.entries(attrs)) {
        if (v === false || v == null) continue;
        if (k === 'class') node.className = v;
        else node.setAttribute(k, String(v));
      }
    }
    for (const c of children.flat()) {
      if (c == null || c === false) continue;
      node.append(c.nodeType ? c : document.createTextNode(String(c)));
    }
    return node;
  }

  function setValue(input, value) {
    input.value = value;
    input.dispatchEvent(new Event('input', { bubbles: true }));
  }

  /* ---------- jendela pemilih ---------- */

  let overlay = null;
  let returnFocus = null;

  function closePicker() {
    if (!overlay) return;
    document.removeEventListener('keydown', onKey, true);
    overlay.remove();
    overlay = null;
    if (returnFocus && returnFocus.focus) returnFocus.focus();
    returnFocus = null;
  }

  function onKey(e) {
    if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      closePicker();
    }
  }

  function openPicker(trigger, onPick) {
    closePicker();
    returnFocus = trigger;

    let query = '';
    let page = 0;
    let loading = false;
    let seq = 0;
    let timer = 0;

    const grid = h('ul', { class: 'mp-grid' });
    const status = h('p', { class: 'mp-status', role: 'status', 'aria-live': 'polite' });
    const more = h('button', { type: 'button', class: 'mp-more', hidden: '' }, 'Muat lebih banyak');
    const search = h('input', {
      type: 'search', class: 'mp-search', placeholder: 'Cari judul atau nama file…',
      'aria-label': 'Cari media', autocomplete: 'off',
    });
    const closeBtn = h('button', { type: 'button', class: 'mp-close', 'aria-label': 'Tutup' }, '✕');

    const box = h('div', { class: 'mp-box' },
      h('div', { class: 'mp-head' }, h('strong', null, 'Pilih gambar'), closeBtn),
      search,
      grid,
      status,
      more,
      h('p', { class: 'mp-foot' },
        'Belum ada gambarnya? ',
        h('a', { href: '/admin/media', target: '_blank', rel: 'noopener' }, 'Unggah di pustaka media'),
        ' lalu buka pemilih ini lagi.'));

    overlay = h('div', { class: 'mp-overlay', role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Pilih gambar' }, box);
    document.body.append(overlay);
    document.addEventListener('keydown', onKey, true);

    closeBtn.addEventListener('click', closePicker);
    overlay.addEventListener('mousedown', (e) => { if (e.target === overlay) closePicker(); });

    function addItem(item) {
      const img = h('img', { src: item.url, alt: '', loading: 'lazy', decoding: 'async' });
      const btn = h('button', { type: 'button', class: 'mp-item', title: item.title }, img, h('span', { class: 'mp-name' }, item.title));
      btn.addEventListener('click', () => {
        closePicker();
        onPick(item);
      });
      grid.append(h('li', null, btn));
    }

    async function load(reset) {
      if (loading && !reset) return;
      loading = true;
      const mine = ++seq;
      if (reset) {
        page = 0;
        grid.textContent = '';
        more.hidden = true;
      }
      status.textContent = 'Memuat…';
      let data = null;
      try {
        const res = await fetch('/admin/media/picker?q=' + encodeURIComponent(query) + '&page=' + (page + 1), {
          credentials: 'same-origin',
          headers: { Accept: 'application/json' },
        });
        data = await res.json().catch(() => null);
        if (mine !== seq) return;
        if (!res.ok || !data || !data.ok) {
          status.textContent = (data && data.error) || 'Gagal memuat pustaka (kode ' + res.status + ').';
          loading = false;
          return;
        }
      } catch {
        if (mine !== seq) return;
        status.textContent = 'Koneksi terputus.';
        loading = false;
        return;
      }
      page = data.page;
      data.items.forEach(addItem);
      more.hidden = !data.more;
      status.textContent = grid.children.length ? '' : (query ? 'Tidak ada media yang cocok.' : 'Pustaka masih kosong.');
      loading = false;
    }

    more.addEventListener('click', () => load(false));
    search.addEventListener('input', () => {
      clearTimeout(timer);
      timer = setTimeout(() => {
        query = search.value.trim();
        load(true);
      }, 300);
    });

    load(true);
    search.focus();
  }

  /* ---------- tombol di blok gambar dan galeri ---------- */

  function pickButton(label) {
    return h('button', { type: 'button', class: 'mp-pick btn btn-secondary btn-sm' }, label || 'Pilih dari pustaka');
  }

  function decorateImageBlock(block) {
    const input = block.querySelector('input[aria-label="ID media"]');
    if (!input || input.dataset.mp) return;
    input.dataset.mp = '1';

    const btn = pickButton();
    const note = h('span', { class: 'mp-note' });
    const wrap = h('div', { class: 'mp-row' }, btn, note);
    const anchor = input.closest('label') || input;
    anchor.after(wrap);

    btn.addEventListener('click', () => {
      openPicker(btn, (item) => {
        setValue(input, item.id);
        const alt = block.querySelector('input[placeholder="Deskripsi gambar"]');
        if (alt && !alt.value.trim() && item.alt) setValue(alt, item.alt);
        note.textContent = 'Dipilih: ' + item.title;
      });
    });
  }

  function decorateGalleryRow(row) {
    const input = row.querySelector('input[aria-label="ID media"]');
    if (!input || input.dataset.mp) return;
    input.dataset.mp = '1';

    const btn = pickButton();
    const note = h('span', { class: 'mp-note' });
    row.after(h('div', { class: 'mp-row' }, btn, note));

    btn.addEventListener('click', () => {
      openPicker(btn, (item) => {
        setValue(input, item.id);
        const alt = row.querySelector('input[placeholder="Teks alternatif"]');
        if (alt && !alt.value.trim() && item.alt) setValue(alt, item.alt);
        note.textContent = 'Dipilih: ' + item.title;
      });
    });
  }

  function decorateEditor() {
    if (!editorRoot) return;
    editorRoot.querySelectorAll('.be-block[data-type="image"]').forEach(decorateImageBlock);
    editorRoot.querySelectorAll('.be-gallery-row').forEach(decorateGalleryRow);
  }

  if (editorRoot) {
    let queued = false;
    const observer = new MutationObserver(() => {
      if (queued) return;
      queued = true;
      requestAnimationFrame(() => {
        queued = false;
        decorateEditor();
      });
    });
    observer.observe(editorRoot, { childList: true, subtree: true });
    decorateEditor();
  }

  /* ---------- gambar unggulan ---------- */

  if (featured && !featured.dataset.mp) {
    featured.dataset.mp = '1';
    const btn = pickButton();
    const clear = h('button', { type: 'button', class: 'btn btn-ghost btn-sm' }, 'Kosongkan');
    const note = h('span', { class: 'mp-note' });
    featured.after(h('div', { class: 'mp-row' }, btn, clear, note));

    btn.addEventListener('click', () => {
      openPicker(btn, (item) => {
        setValue(featured, item.id);
        note.textContent = 'Dipilih: ' + item.title;
      });
    });
    clear.addEventListener('click', () => {
      setValue(featured, '');
      note.textContent = '';
    });
  }
})();