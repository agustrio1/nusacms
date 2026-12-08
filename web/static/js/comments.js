/* Moderasi komentar: pilih semua dan konfirmasi aksi massal.
 * Aman untuk CSP (tanpa inline handler dan tanpa eval). */
(function () {
  'use strict';

  const form = document.getElementById('bulk-form');
  if (!form) return;

  // Delegasi: daftar diganti HTMX saat mencari, jadi jangan pasang per elemen.
  form.addEventListener('change', (e) => {
    if (e.target && e.target.id === 'check-all') {
      form.querySelectorAll('input[name="ids"]').forEach((c) => { c.checked = e.target.checked; });
    }
  });

  form.addEventListener('submit', (e) => {
    const action = form.querySelector('#bulk-action');
    const picked = form.querySelectorAll('input[name="ids"]:checked').length;
    if (!action || !action.value) {
      e.preventDefault();
      action && action.focus();
      return;
    }
    if (!picked) {
      e.preventDefault();
      window.alert('Pilih komentar dulu.');
      return;
    }
    if (action.value === 'delete' && !window.confirm('Hapus ' + picked + ' komentar secara permanen?')) {
      e.preventDefault();
    }
  });
})();