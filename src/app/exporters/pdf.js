/* ------------------------------------------------------------------
 * PdfMini — مولد فایل PDF سبک برای صفحات A4 تصویری (JPEG)
 * بدون هیچ وابستگی؛ محیط: مرورگر و Node
 * ------------------------------------------------------------------ */
(function (g) {
  'use strict';

  /* ابعاد JPEG را از نشانگرهای SOF می‌خواند */
  function jpegSize(bytes) {
    if (bytes[0] !== 0xFF || bytes[1] !== 0xD8) return null;
    var i = 2;
    while (i < bytes.length - 8) {
      if (bytes[i] !== 0xFF) { i++; continue; }
      var m = bytes[i + 1];
      if (m === 0xD8 || m === 0x01 || (m >= 0xD0 && m <= 0xD7)) { i += 2; continue; }
      var len = (bytes[i + 2] << 8) | bytes[i + 3];
      if (m >= 0xC0 && m <= 0xCF && m !== 0xC4 && m !== 0xC8 && m !== 0xCC) {
        return { h: (bytes[i + 5] << 8) | bytes[i + 6], w: (bytes[i + 7] << 8) | bytes[i + 8] };
      }
      i += 2 + len;
    }
    return null;
  }

  function dataUrlToBytes(u) {
    var b64 = String(u).replace(/^data:[^,]*,/, '');
    var bin = atob(b64), out = new Uint8Array(bin.length);
    for (var i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i) & 0xFF;
    return out;
  }

  /* متن فارسی به رشته‌ی هگز UTF-16BE برای /Title و /Author */
  function pdfTextHex(str) {
    var out = 'FEFF';
    for (var i = 0; i < str.length; i++) {
      var c = str.charCodeAt(i);
      out += (c >> 8).toString(16).padStart(2, '0') + (c & 255).toString(16).padStart(2, '0');
    }
    return '<' + out + '>';
  }

  var A4W = 595.276, A4H = 841.89;

  /* images: آرایه‌ای از dataURLهای JPEG — یکی برای هر صفحه.
     pageW/pageH: اندازهٔ صفحه بر حسب pt (پیش‌فرض A4؛ برای نسخهٔ موبایل هم‌اندازهٔ گوشی) */
  function build(opts) {
    var images = opts.images || [];
    if (!images.length) throw new Error('no pages');
    var PW = opts.pageW || A4W, PH = opts.pageH || A4H;
    var chunks = [], offsets = [], objN = 0;
    function push(s) {
      if (typeof s === 'string') {
        var u = new Uint8Array(s.length);
        for (var i = 0; i < s.length; i++) u[i] = s.charCodeAt(i) & 0xFF;
        chunks.push(u);
      } else chunks.push(s);
    }
    function mark() { offsets[objN] = tot(); objN++; }
    function tot() { var t = 0; chunks.forEach(function (c) { t += c.length; }); return t; }

    push('%PDF-1.4\n%\xE2\xE3\xCF\xD3\n');
    var nPages = images.length;
    var firstPageObj = 5; // 1 Catalog, 2 Pages, 3 Info, 4 spare(فاصله‌گذاری)
    var kids = [];
    for (var p = 0; p < nPages; p++) kids.push((firstPageObj + p * 3) + ' 0 R');

    /* obj 1: Catalog */
    mark(); push('1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n');
    /* obj 2: Pages */
    mark(); push('2 0 obj\n<< /Type /Pages /Kids [' + kids.join(' ') + '] /Count ' + nPages + ' >>\nendobj\n');
    /* obj 3: Info */
    mark(); push('3 0 obj\n<< /Title ' + pdfTextHex(opts.title || '') +
      ' /Author ' + pdfTextHex(opts.author || '') +
      ' /Creator ' + pdfTextHex('ویستورا VISTORA') + ' >>\nendobj\n');
    /* obj 4: خالی (نسخه‌گذاری) */
    mark(); push('4 0 obj\n<< /Version /1.4 >>\nendobj\n');

    images.forEach(function (dataUrl, idx) {
      var imgBytes = dataUrlToBytes(dataUrl);
      var dim = jpegSize(imgBytes) || { w: PW * 2, h: PH * 2 };
      var pageObj = firstPageObj + idx * 3, contentObj = pageObj + 1, imgObj = pageObj + 2;
      /* Page */
      mark();
      push(pageObj + ' 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 ' + PW.toFixed(3) + ' ' + PH.toFixed(3) + ']' +
        ' /Resources << /XObject << /Im1 ' + imgObj + ' 0 R >> >> /Contents ' + contentObj + ' 0 R >>\nendobj\n');
      /* Contents */
      var cs = 'q ' + PW.toFixed(3) + ' 0 0 ' + PH.toFixed(3) + ' 0 0 cm /Im1 Do Q\n';
      mark();
      push(contentObj + ' 0 obj\n<< /Length ' + cs.length + ' >>\nstream\n' + cs + 'endstream\nendobj\n');
      /* Image */
      mark();
      push(imgObj + ' 0 obj\n<< /Type /XObject /Subtype /Image /Width ' + dim.w + ' /Height ' + dim.h +
        ' /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length ' + imgBytes.length + ' >>\nstream\n');
      push(imgBytes);
      push('\nendstream\nendobj\n');
    });

    var xrefPos = tot();
    var count = objN;
    var xref = 'xref\n0 ' + (count + 1) + '\n0000000000 65535 f \n';
    for (var o = 1; o <= count; o++) {
      xref += String(offsets[o]).padStart(10, '0') + ' 00000 n \n';
    }
    push(xref + 'trailer\n<< /Size ' + (count + 1) + ' /Root 1 0 R /Info 3 0 R >>\nstartxref\n' + xrefPos + '\n%%EOF');

    var total = tot(); var out = new Uint8Array(total); var pos = 0;
    chunks.forEach(function (c) { out.set(c, pos); pos += c.length; });
    return out;
  }

  g.PdfMini = { build: build, jpegSize: jpegSize, A4: { w: A4W, h: A4H } };
})(typeof window !== 'undefined' ? window : globalThis);
