// Pratinjau Google, meter panjang SEO, dan konfirmasi hapus untuk
// halaman kategori dan tag. Tanpa inline script, kompatibel dengan CSP ketat.
(function () {
  'use strict';

  var STATUS = {
    empty: 'Belum diisi',
    short: 'Terlalu pendek',
    good: 'Panjang sudah baik',
    long: 'Terlalu panjang'
  };

  function len(s) { return Array.from(s).length; }
  function collapse(s) { return s.replace(/\s+/g, ' ').trim(); }

  function clip(s, max) {
    var chars = Array.from(s);
    if (chars.length <= max) { return s; }
    return chars.slice(0, max - 1).join('').replace(/\s+$/, '') + '…';
  }

  function slugify(s) {
    return s.toLowerCase()
      .normalize('NFD').replace(/[\u0300-\u036f]/g, '')
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '');
  }

  function updateMeter(box, value) {
    if (!box) { return; }
    var min = Number(box.dataset.min);
    var max = Number(box.dataset.max);
    var bar = box.querySelector('[data-bar]');
    var count = box.querySelector('[data-count]');
    var status = box.querySelector('[data-status]');
    var n = len(value);

    [box.dataset.ok, box.dataset.warn, box.dataset.bad].forEach(function (c) {
      if (c) { bar.classList.remove(c); }
    });

    var state, cls;
    if (n === 0) { state = 'empty'; cls = ''; }
    else if (n < min) { state = 'short'; cls = box.dataset.warn; }
    else if (n <= max) { state = 'good'; cls = box.dataset.ok; }
    else { state = 'long'; cls = box.dataset.bad; }

    if (cls) { bar.classList.add(cls); }
    bar.style.width = Math.min(n / max, 1) * 100 + '%';
    count.textContent = n + ' / ' + max;
    status.textContent = STATUS[state];
  }

  function initForm(form) {
    var field = function (n) { return form.querySelector('[data-f="' + n + '"]'); };
    var pv = function (n) { return form.querySelector('[data-pv="' + n + '"]'); };

    var name = field('name');
    var slug = field('slug');
    var desc = field('desc');
    var seoTitle = field('seo-title');
    var seoDesc = field('seo-desc');
    var path = form.dataset.seoPath || 'category';

    var pvUrl = pv('url');
    var pvTitle = pv('title');
    var pvDesc = pv('desc');
    var meterTitle = form.querySelector('[data-meter="title"]');
    var meterDesc = form.querySelector('[data-meter="desc"]');

    function update() {
      var st = collapse(seoTitle.value);
      var sd = collapse(seoDesc.value);
      var nm = collapse(name.value);
      var ds = collapse(desc.value);
      var sl = slugify(slug.value) || slugify(name.value) || 'slug-anda';

      pvUrl.textContent = location.host + ' › ' + path + ' › ' + sl;
      pvTitle.textContent = clip(st || nm || 'Judul halaman', 60);
      pvDesc.textContent = clip(sd || ds || 'Belum ada deskripsi. Google akan memilih potongan teks sendiri.', 156);

      updateMeter(meterTitle, st);
      updateMeter(meterDesc, sd);
    }

    form.addEventListener('input', update);
    update();
  }

  document.querySelectorAll('form[data-seo-form]').forEach(initForm);

  // Konfirmasi hapus; didelegasikan agar tetap jalan setelah daftar tag di-swap HTMX.
  document.addEventListener('submit', function (e) {
    var msg = e.target && e.target.getAttribute && e.target.getAttribute('data-confirm-submit');
    if (msg && !window.confirm(msg)) {
      e.preventDefault();
    }
  });
})();