/* NusaCMS pustaka media: unggah file satu per satu lewat fetch.
 * Aman untuk CSP (tanpa inline handler dan tanpa eval). Tanpa JS, formulir
 * tetap bisa dikirim biasa. Validasi sebenarnya ada di server.
 */
(function () {
  'use strict';

  const form = document.getElementById('upload-form');
  if (!form) return;
  const input = form.querySelector('input[type="file"]');
  const status = document.getElementById('upload-status');
  const folder = form.querySelector('[name="folder_id"]');
  const maxBytes = Number(form.dataset.maxBytes) || 0;
  let busy = false;

  const csrf = () => {
    const m = document.querySelector('meta[name="csrf-token"]');
    return m ? m.content : '';
  };
  const say = (t) => { if (status) status.textContent = t; };

  async function uploadOne(file) {
    if (maxBytes && file.size > maxBytes) {
      return 'Ukuran file melebihi ' + Math.round(maxBytes / 1048576) + ' MB.';
    }
    const fd = new FormData();
    fd.append('file', file);
    fd.append('folder_id', folder ? folder.value : '');
    let res;
    try {
      res = await fetch(form.action, {
        method: 'POST',
        body: fd,
        credentials: 'same-origin',
        headers: { 'X-CSRF-Token': csrf(), Accept: 'application/json' },
      });
    } catch {
      return 'Koneksi terputus.';
    }
    let data = null;
    try { data = await res.json(); } catch { /* bukan JSON */ }
    if (res.ok && data && data.ok) return '';
    if (data) {
      if (data.error) return data.error;
      if (data.errors && data.errors[0] && data.errors[0].error) return data.errors[0].error;
    }
    return 'Gagal mengunggah (kode ' + res.status + ').';
  }

  async function run(files) {
    if (busy) return;
    busy = true;
    const errors = [];
    let ok = 0;
    for (let i = 0; i < files.length; i++) {
      say('Mengunggah ' + (i + 1) + ' dari ' + files.length + '…');
      const err = await uploadOne(files[i]);
      if (err) errors.push(files[i].name + ': ' + err);
      else ok++;
    }
    busy = false;
    if (input) input.value = '';
    if (errors.length) {
      say((ok ? ok + ' berhasil. ' : '') + errors.join(' '));
      if (ok) setTimeout(() => window.location.reload(), 2500);
      return;
    }
    say('Selesai. Memuat ulang…');
    window.location.reload();
  }

  form.addEventListener('submit', (e) => {
    e.preventDefault();
    if (input && input.files.length) run(Array.from(input.files));
    else say('Pilih file dulu.');
  });
  if (input) {
    input.addEventListener('change', () => {
      if (input.files.length) run(Array.from(input.files));
    });
  }
})();