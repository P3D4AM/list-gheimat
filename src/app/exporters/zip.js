/* ------------------------------------------------------------------
 * ZipMini — ساخت فایل ZIP (روش Store، بدون فشرده‌سازی) برای خروجی
 * چندصفحه‌ای PNG. PNG از قبل فشرده است؛ Store سریع و سازگار است.
 * بدون وابستگی؛ محیط: مرورگر و Node. اسم فایل UTF-8 (پرچم 0x0800).
 * ------------------------------------------------------------------ */
(function (g) {
  'use strict';

  var CRC_TABLE = (function () {
    var t = new Uint32Array(256);
    for (var n = 0; n < 256; n++) {
      var c = n;
      for (var k = 0; k < 8; k++) c = (c & 1) ? (0xEDB88320 ^ (c >>> 1)) : (c >>> 1);
      t[n] = c >>> 0;
    }
    return t;
  })();

  function crc32(bytes) {
    var c = 0xFFFFFFFF;
    for (var i = 0; i < bytes.length; i++) c = CRC_TABLE[(c ^ bytes[i]) & 0xFF] ^ (c >>> 8);
    return (c ^ 0xFFFFFFFF) >>> 0;
  }

  function strBytes(s) {
    /* UTF-8 */
    var out = [], i = 0;
    while (i < s.length) {
      var code = s.codePointAt(i);
      if (code <= 0x7F) out.push(code);
      else if (code <= 0x7FF) {
        out.push(0xC0 | (code >> 6), 0x80 | (code & 63));
      } else if (code <= 0xFFFF) {
        out.push(0xE0 | (code >> 12), 0x80 | ((code >> 6) & 63), 0x80 | (code & 63));
      } else {
        out.push(0xF0 | (code >> 18), 0x80 | ((code >> 12) & 63), 0x80 | ((code >> 6) & 63), 0x80 | (code & 63));
        i++;
      }
      i++;
    }
    return new Uint8Array(out);
  }

  function dosDateTime(d) {
    d = d || new Date();
    var time = ((d.getHours() & 31) << 11) | ((d.getMinutes() & 63) << 5) | ((d.getSeconds() / 2) & 31);
    var date = (((d.getFullYear() - 1980) & 127) << 9) | (((d.getMonth() + 1) & 15) << 5) | (d.getDate() & 31);
    return { time: time, date: date };
  }

  function u16(v) { return [v & 255, (v >> 8) & 255]; }
  function u32(v) { return [v & 255, (v >> 8) & 255, (v >> 16) & 255, (v >>> 24) & 255]; }

  /* entries: [{name: string, data: Uint8Array}] → Uint8Array (فایل ZIP کامل) */
  function build(entries) {
    entries = entries || [];
    if (!entries.length) throw new Error('no entries');
    var dt = dosDateTime(new Date());
    var parts = [];
    var central = [];
    var offset = 0;

    function push(arr) {
      parts.push(arr);
      offset += arr.length;
    }

    entries.forEach(function (e) {
      if (!e || !e.name) throw new Error('entry without name');
      var nameB = strBytes(String(e.name));
      var data = e.data;
      if (!(data instanceof Uint8Array)) data = strBytes(String(data));
      var crc = crc32(data);
      var size = data.length;

      var lfhOffset = offset;   /* آفست واقعی همین هدر — قبل از درج ثبت می‌شود */

      /* Local File Header */
      var lfh = []
        .concat(u32(0x04034b50), u16(20), u16(0x0800), u16(0), u16(dt.time), u16(dt.date),
          u32(crc), u32(size), u32(size), u16(nameB.length), u16(0));
      push(new Uint8Array(lfh));
      push(nameB);
      push(data);

      /* Central Directory record */
      var cdr = []
        .concat(u32(0x02014b50), u16(20), u16(20), u16(0x0800), u16(0), u16(dt.time), u16(dt.date),
          u32(crc), u32(size), u32(size), u16(nameB.length), u16(0), u16(0), u16(0), u16(0), u32(0), u32(lfhOffset));
      central.push(new Uint8Array(cdr.concat(Array.prototype.slice.call(nameB))));
    });

    var cdStart = offset;
    central.forEach(function (c) {
      parts.push(c);
      offset += c.length;
    });
    var cdSize = offset - cdStart;

    /* End of Central Directory */
    var eocd = []
      .concat(u32(0x06054b50), u16(0), u16(0), u16(entries.length), u16(entries.length),
        u32(cdSize), u32(cdStart), u16(0));
    parts.push(new Uint8Array(eocd));
    offset += eocd.length;

    var out = new Uint8Array(offset);
    var pos = 0;
    parts.forEach(function (p) {
      out.set(p, pos);
      pos += p.length;
    });
    return out;
  }

  g.ZipMini = { build: build, crc32: crc32, strBytes: strBytes };
})(typeof window !== 'undefined' ? window : globalThis);
