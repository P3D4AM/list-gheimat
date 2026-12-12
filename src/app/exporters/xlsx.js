/* ------------------------------------------------------------------
 * XlsxMini — سبک‌ترین مولد فایل Excel (xlsx) بدون هیچ وابستگی
 * خروجی: Uint8Array از فایل xlsx ( زیپ با ذخیره بدون فشرده‌سازی )
 * محیط: مرورگر و Node
 * ------------------------------------------------------------------ */
(function (g) {
  'use strict';

  /* ---------------- ابزارهای عمومی ---------------- */
  var CRC_TABLE = (function () {
    var t = new Uint32Array(256), c, n, k;
    for (n = 0; n < 256; n++) {
      c = n;
      for (k = 0; k < 8; k++) c = (c & 1) ? (0xEDB88320 ^ (c >>> 1)) : (c >>> 1);
      t[n] = c >>> 0;
    }
    return t;
  })();
  function crc32(bytes) {
    var c = 0xFFFFFFFF;
    for (var i = 0; i < bytes.length; i++) c = CRC_TABLE[(c ^ bytes[i]) & 0xFF] ^ (c >>> 8);
    return (c ^ 0xFFFFFFFF) >>> 0;
  }
  function utf8(str) {
    return new TextEncoder().encode(String(str == null ? '' : str));
  }
  function xmlEsc(s) {
    return String(s == null ? '' : s)
      .replace(/[\u0000-\u0008\u000B\u000C\u000E-\u001F]/g, '')
      .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;').replace(/'/g, '&apos;');
  }
  function colRef(i) { // 0 -> A
    var s = '';
    i = i + 1;
    while (i > 0) { var m = (i - 1) % 26; s = String.fromCharCode(65 + m) + s; i = Math.floor((i - 1) / 26); }
    return s;
  }

  /* ---------------- ساخت ZIP (STORED) ---------------- */
  function dosTime(d) {
    var time = ((d.getHours() & 31) << 11) | ((d.getMinutes() & 63) << 5) | ((d.getSeconds() / 2) & 31);
    var date = (((d.getFullYear() - 1980) & 127) << 9) | (((d.getMonth() + 1) & 15) << 5) | (d.getDate() & 31);
    return { time: time, date: date };
  }
  function makeZip(files) { // files: [{name, data(Uint8Array)}]
    var chunks = [], offset = 0, central = [], now = dosTime(new Date());
    function push(u8) { chunks.push(u8); offset += u8.length; }
    function u16(v) { return new Uint8Array([v & 255, (v >> 8) & 255]); }
    function u32(v) { return new Uint8Array([v & 255, (v >> 8) & 255, (v >> 16) & 255, (v >>> 24) & 255]); }
    files.forEach(function (f) {
      var nameB = utf8(f.name);
      var crc = crc32(f.data);
      var head = [].concat(
        u32(0x04034b50), u16(20), u16(0), u16(0), u16(now.time), u16(now.date),
        u32(crc), u32(f.data.length), u32(f.data.length), u16(nameB.length), u16(0)
      );
      head.forEach(push); push(nameB); push(f.data);
      central.push({ nameB: nameB, crc: crc, size: f.data.length, off: offset - f.data.length - nameB.length - 30 });
    });
    var cdStart = offset;
    central.forEach(function (e) {
      [].concat(
        u32(0x02014b50), u16(20), u16(20), u16(0), u16(0), u16(now.time), u16(now.date),
        u32(e.crc), u32(e.size), u32(e.size), u16(e.nameB.length), u16(0), u16(0),
        u16(0), u16(0), u32(0), u32(e.off)
      ).forEach(push); push(e.nameB);
    });
    var cdSize = offset - cdStart;
    [].concat(u32(0x06054b50), u16(0), u16(0), u16(central.length), u16(central.length),
      u32(cdSize), u32(cdStart), u16(0)).forEach(push);
    var total = offset; var out = new Uint8Array(total); var pos = 0;
    chunks.forEach(function (c) { out.set(c, pos); pos += c.length; });
    return out;
  }

  /* ---------------- استایل‌ها ---------------- */
  function stylesXml(theme) {
    var dark = theme.dark, fill = theme.fill, band = theme.band;
    return '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>' +
    '<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">' +
    '<numFmts count="1"><numFmt numFmtId="164" formatCode="0&quot;%&quot;"/></numFmts>' +
    '<fonts count="7">' +
      '<font><sz val="11"/><color theme="1"/><name>Vazirmatn</name><family val="2"/></font>' +                     // 0 عادی
      '<font><b/><sz val="15"/><color rgb="FF' + dark + '"/><name>Vazirmatn</name><family val="2"/></font>' +      // 1 عنوان
      '<font><sz val="10"/><color rgb="FF595959"/><name>Vazirmatn</name><family val="2"/></font>' +                // 2 اطلاعات
      '<font><b/><sz val="11"/><color rgb="FFFFFFFF"/><name>Vazirmatn</name><family val="2"/></font>' +            // 3 سرستون
      '<font><b/><sz val="11"/><color rgb="FF1E7D46"/><name>Vazirmatn</name><family val="2"/></font>' +            // 4 موجود
      '<font><b/><sz val="11"/><color rgb="FFC0271B"/><name>Vazirmatn</name><family val="2"/></font>' +            // 5 ناموجود
      '<font><strike/><sz val="11"/><color rgb="FF8C8C8C"/><name>Vazirmatn</name><family val="2"/></font>' +       // 6 خط‌خورده
    '</fonts>' +
    '<fills count="4">' +
      '<fill><patternFill patternType="none"/></fill>' +
      '<fill><patternFill patternType="gray125"/></fill>' +
      '<fill><patternFill patternType="solid"><fgColor rgb="FF' + fill + '"/><bgColor indexed="64"/></patternFill></fill>' +
      '<fill><patternFill patternType="solid"><fgColor rgb="FF' + band + '"/><bgColor indexed="64"/></patternFill></fill>' +
    '</fills>' +
    '<borders count="2">' +
      '<border><left/><right/><top/><bottom/><diagonal/></border>' +
      '<border>' +
        '<left style="thin"><color rgb="FFD6D6D6"/></left><right style="thin"><color rgb="FFD6D6D6"/></right>' +
        '<top style="thin"><color rgb="FFD6D6D6"/></top><bottom style="thin"><color rgb="FFD6D6D6"/></bottom><diagonal/>' +
      '</border>' +
    '</borders>' +
    '<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>' +
    '<cellXfs count="18">' +
      '<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>' +                                                          // 0
      '<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/>' +                                            // 1 عنوان
      '<xf numFmtId="0" fontId="2" fillId="0" borderId="0" xfId="0" applyFont="1"/>' +                                            // 2 اطلاعات
      '<xf numFmtId="0" fontId="3" fillId="2" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center" wrapText="1" readingOrder="2"/></xf>' + // 3 سرستون
      '<xf numFmtId="0" fontId="0" fillId="0" borderId="1" xfId="0" applyBorder="1" applyAlignment="1"><alignment horizontal="right" vertical="center" wrapText="1" readingOrder="2"/></xf>' +   // 4 متن
      '<xf numFmtId="0" fontId="0" fillId="3" borderId="1" xfId="0" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="right" vertical="center" wrapText="1" readingOrder="2"/></xf>' + // 5 متن نوار
      '<xf numFmtId="3" fontId="0" fillId="0" borderId="1" xfId="0" applyNumberFormat="1" applyBorder="1" applyAlignment="1"><alignment horizontal="left" vertical="center"/></xf>' +  // 6 عدد
      '<xf numFmtId="3" fontId="0" fillId="3" borderId="1" xfId="0" applyNumberFormat="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="left" vertical="center"/></xf>' + // 7 عدد نوار
      '<xf numFmtId="164" fontId="0" fillId="0" borderId="1" xfId="0" applyNumberFormat="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center"/></xf>' + // 8 درصد
      '<xf numFmtId="164" fontId="0" fillId="3" borderId="1" xfId="0" applyNumberFormat="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center"/></xf>' + // 9 درصد نوار
      '<xf numFmtId="0" fontId="0" fillId="0" borderId="1" xfId="0" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center"/></xf>' +  // 10 وسط
      '<xf numFmtId="0" fontId="0" fillId="3" borderId="1" xfId="0" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center"/></xf>' + // 11 وسط نوار
      '<xf numFmtId="3" fontId="6" fillId="0" borderId="1" xfId="0" applyNumberFormat="1" applyFont="1" applyBorder="1" applyAlignment="1"><alignment horizontal="left" vertical="center"/></xf>' + // 12 خط‌خورده
      '<xf numFmtId="3" fontId="6" fillId="3" borderId="1" xfId="0" applyNumberFormat="1" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="left" vertical="center"/></xf>' + // 13
      '<xf numFmtId="0" fontId="4" fillId="0" borderId="1" xfId="0" applyFont="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center"/></xf>' + // 14 موجود
      '<xf numFmtId="0" fontId="4" fillId="3" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center"/></xf>' + // 15
      '<xf numFmtId="0" fontId="5" fillId="0" borderId="1" xfId="0" applyFont="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center"/></xf>' + // 16 ناموجود
      '<xf numFmtId="0" fontId="5" fillId="3" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center"/></xf>' + // 17
    '</cellXfs>' +
    '<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>' +
    '</styleSheet>';
  }

  /* ---------------- ساخت برگه ----------------
   * opts = {
   *   sheetName, info:{line1,line2,line3}, header:[...], colWidths:[...],
   *   rows:[[ {v,s} | raw ]...], theme:{dark,fill,band}
   * }
   * ------------------------------------------------ */
  function build(opts) {
    var nCols = opts.header.length;
    var sheetXml = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>' +
      '<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">' +
      '<dimension ref="A1:' + colRef(nCols - 1) + (opts.rows.length + 8) + '"/>' +
      '<sheetViews><sheetView rightToLeft="1" showGridLines="0" workbookViewId="0">' +
      '<pane ySplit="' + (opts.infoRows + 2) + '" topLeftCell="A' + (opts.infoRows + 3) + '" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>' +
      '<sheetFormatPr defaultRowHeight="20"/>' +
      '<cols>' + opts.colWidths.map(function (w, i) {
        return '<col min="' + (i + 1) + '" max="' + (i + 1) + '" width="' + w + '" customWidth="1"/>';
      }).join('') + '</cols><sheetData>';

    function rowXml(r, cells, height, custom) {
      var x = '<row r="' + r + '"' + (custom ? ' ht="' + height + '" customHeight="1"' : '') + '>';
      cells.forEach(function (c, i) {
        if (c === null || c === undefined || c === '') return;
        var ref = colRef(i) + r;
        var style = (c && typeof c === 'object' && c.s !== undefined) ? c.s : 0;
        var v = (c && typeof c === 'object') ? c.v : c;
        if (typeof v === 'number' && isFinite(v)) {
          x += '<c r="' + ref + '" s="' + style + '"><v>' + v + '</v></c>';
        } else {
          x += '<c r="' + ref + '" s="' + style + '" t="inlineStr"><is><t xml:space="preserve">' + xmlEsc(v) + '</t></is></c>';
        }
      });
      return x + '</row>';
    }

    var r = 1;
    // ردیف‌های اطلاعاتی (ادغام‌شده در کل عرض)
    for (var k = 0; k < opts.infoRows; k++) {
      var line = opts.info[k] || '';
      sheetXml += rowXml(r, [{ v: line, s: k === 0 ? 1 : 2 }], k === 0 ? 26 : 18, true);
      r++;
    }
    r++; // یک ردیف فاصله
    // سرستون
    sheetXml += rowXml(r - 1 + 1, opts.header.map(function (h) { return { v: h, s: 3 }; }), 26, true);
    r++;
    // داده‌ها
    opts.rows.forEach(function (cells) {
      sheetXml += rowXml(r, cells.map(function (c) {
        if (c === null || c === undefined) return null;
        return c;
      }), 22, true);
      r++;
    });
    sheetXml += '</sheetData>';
    var merges = [];
    for (var m = 1; m <= opts.infoRows; m++) merges.push('A' + m + ':' + colRef(nCols - 1) + m);
    sheetXml += '<mergeCells count="' + merges.length + '">' + merges.map(function (mm) { return '<mergeCell ref="' + mm + '"/>'; }).join('') + '</mergeCells>';
    sheetXml += '<pageMargins left="0.5" right="0.5" top="0.6" bottom="0.6" header="0.3" footer="0.3"/></worksheet>';

    var contentTypes = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>' +
      '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">' +
      '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>' +
      '<Default Extension="xml" ContentType="application/xml"/>' +
      '<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>' +
      '<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>' +
      '<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>' +
      '</Types>';
    var rootRels = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>' +
      '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">' +
      '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>' +
      '</Relationships>';
    var wb = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>' +
      '<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">' +
      '<sheets><sheet name="' + xmlEsc(opts.sheetName || 'Sheet1') + '" sheetId="1" r:id="rId1"/></sheets>' +
      '</workbook>';
    var wbRels = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>' +
      '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">' +
      '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>' +
      '<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>' +
      '</Relationships>';

    return makeZip([
      { name: '[Content_Types].xml', data: utf8(contentTypes) },
      { name: '_rels/.rels', data: utf8(rootRels) },
      { name: 'xl/workbook.xml', data: utf8(wb) },
      { name: 'xl/_rels/workbook.xml.rels', data: utf8(wbRels) },
      { name: 'xl/styles.xml', data: utf8(stylesXml(opts.theme)) },
      { name: 'xl/worksheets/sheet1.xml', data: utf8(sheetXml) }
    ]);
  }

  g.XlsxMini = { build: build, colRef: colRef };
})(typeof window !== 'undefined' ? window : globalThis);
