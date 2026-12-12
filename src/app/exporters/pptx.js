/* ------------------------------------------------------------------
 * PptxBuilder — ساخت فایل PowerPoint با PptxGenJS
 * پشتیبانی از ۴ سبک طراحی (مدرن/مینیمال/لوکس/تیره) + تم فصلی
 * محیط: مرورگر و Node (همان کد در هر دو)
 * ------------------------------------------------------------------ */
(function (g) {
  'use strict';
  var U = g.PriceUtils;
  var FONT = 'Tahoma';

  /* رنگ‌های هر سبک (C) بر اساس تم فصلی (T) */
  function styleColors(T, style) {
    if (style === 'lux') return {
      slideBg: 'FFFFFF', band: '242C3C', bandText: 'FFFFFF', sub: 'E3C77E', gold: 'A8853B',
      cardBg: 'FFFDF6', cardLine: 'E3D9C2', name: '242C3C', desc: '7A6A45', price: '8A6D2F',
      accent: '8A6D2F', foot: '242C3C', footText: 'E3C77E', title: '242C3C', titleSub: '7A6A45',
    };
    if (style === 'dark') return {
      slideBg: '141B29', band: '1B2436', bandText: 'FFFFFF', sub: 'A6B2C5',
      cardBg: '1B2436', cardLine: '2C3A57', name: 'F3F6FB', desc: 'A6B2C5', price: U.hex(T.primary),
      accent: U.hex(T.primary), foot: '10151F', footText: 'B9C4D6', title: 'F3F6FB', titleSub: 'A6B2C5',
    };
    if (style === 'minimal') return {
      slideBg: 'FFFFFF', band: 'FFFFFF', bandText: U.hex(T.dark), sub: '6B7280', bandLine: U.hex(T.primary),
      cardBg: 'FFFFFF', cardLine: 'E5E7EB', name: '111827', desc: '6B7280', price: U.hex(T.price),
      accent: U.hex(T.accent), foot: 'F5F6F8', footText: '4B5563', title: '111827', titleSub: '6B7280',
    };
    return {
      slideBg: 'FFFFFF', band: U.hex(T.primary), bandText: 'FFFFFF', sub: 'FFFFFF',
      cardBg: 'FFFFFF', cardLine: U.hex(T.band), name: U.hex(T.dark), desc: '6B7280', price: U.hex(T.price),
      accent: U.hex(T.accent), foot: U.hex(T.dark), footText: 'FFFFFF', title: U.hex(T.dark), titleSub: '4B5563',
    };
  }

  function contactParts(company) {
    var p = [];
    if (company.phone) p.push('تلفن: ' + company.phone);
    if (company.mobile) p.push('همراه: ' + company.mobile);
    if (company.email) p.push(company.email);
    if (company.website) p.push(company.website);
    if (company.instagram) p.push('اینستاگرام: ' + company.instagram);
    if (company.telegram) p.push('تلگرام: ' + company.telegram);
    return p;
  }

  function addFooter(pptx, slide, C, company, withName) {
    slide.addShape(pptx.ShapeType.rect, { x: 0, y: 5.27, w: 10, h: 0.355, fill: { color: C.foot } });
    var parts = [];
    if (withName && company.name) parts.push(company.name);
    parts = parts.concat(contactParts(company));
    slide.addText(parts.join('   |   ') || ' ', {
      x: 0.3, y: 5.27, w: 9.4, h: 0.355, fontFace: FONT, fontSize: 8, color: C.footText,
      align: 'center', valign: 'middle', rtlMode: true,
    });
  }

  function addBand(pptx, slide, C, style, title, right) {
    if (style === 'minimal') {
      slide.addShape(pptx.ShapeType.rect, { x: 0, y: 0, w: 10, h: 0.62, fill: { color: 'FFFFFF' } });
      slide.addShape(pptx.ShapeType.rect, { x: 0, y: 0.585, w: 10, h: 0.035, fill: { color: C.bandLine } });
    } else {
      slide.addShape(pptx.ShapeType.rect, { x: 0, y: 0, w: 10, h: 0.62, fill: { color: C.band } });
    }
    slide.addText(title, {
      x: 0.25, y: 0.04, w: 6.0, h: 0.54, fontFace: FONT, fontSize: 17, bold: true,
      color: C.bandText, align: 'right', valign: 'middle', rtlMode: true,
    });
    slide.addText(right || '', {
      x: 0.25, y: 0.07, w: 4.2, h: 0.48, fontFace: FONT, fontSize: 9,
      color: (style === 'minimal' || style === 'dark') ? C.sub : 'FFFFFF', align: 'left', valign: 'middle', rtlMode: true,
    });
  }

  function placeholderShape(pptx, slide, x, y, w, h, letter, C) {
    slide.addShape(pptx.ShapeType.roundRect, {
      x: x, y: y, w: w, h: h, fill: { color: C.cardLine }, line: { color: C.accent, width: 0.75 }, rectRadius: 0.06,
    });
    slide.addText(letter || '•', {
      x: x, y: y, w: w, h: h, fontFace: FONT, fontSize: 26, bold: true,
      color: C.accent, align: 'center', valign: 'middle', rtlMode: true,
    });
  }

  function addProductCard(pptx, slide, p, cardX, cardY, ctx) {
    var C = ctx.colors, cur = ctx.currency;
    var CW = 4.62, CH = 2.32;
    slide.addShape(pptx.ShapeType.roundRect, {
      x: cardX, y: cardY, w: CW, h: CH, fill: { color: C.cardBg },
      line: { color: C.cardLine, width: 1 }, rectRadius: 0.05,
    });
    /* عکس در سمت راست کارت */
    var imX = cardX + CW - 0.14 - 1.78, imY = cardY + 0.17, imS = 1.78;
    if (p.photo) {
      slide.addImage({ data: p.photo, x: imX, y: imY, w: imS, h: imS, sizing: { type: 'cover', w: imS, h: imS } });
    } else {
      placeholderShape(pptx, slide, imX, imY, imS, imS, (p.name || ' ').trim().charAt(0), C);
    }
    var txW = CW - 0.28 - imS - 0.1;
    var tx = cardX + 0.14, tw = txW;
    /* نام */
    slide.addText(p.name || '', {
      x: tx, y: cardY + 0.10, w: tw, h: 0.40, fontFace: FONT, fontSize: 12, bold: true,
      color: C.name, align: 'right', valign: 'middle', rtlMode: true,
    });
    /* برند / سازنده */
    if (p.brand) {
      slide.addText(p.brand, {
        x: tx, y: cardY + 0.50, w: tw, h: 0.26, fontFace: FONT, fontSize: 9,
        color: C.accent, align: 'right', valign: 'middle', rtlMode: true,
      });
    }
    /* قیمت */
    var runs = [];
    if (p.oldPrice && p.oldPrice > p.price) runs.push({ text: U.fmtPriceShort(p.oldPrice, cur) + '  ', options: { fontSize: 10, strike: true, color: '9CA3AF' } });
    runs.push({ text: U.fmtPriceShort(p.price, cur), options: { fontSize: 15, bold: true, color: C.price } });
    if (p.unit) runs.push({ text: '  ' + p.unit, options: { fontSize: 9, color: '6B7280' } });
    if (p.oldPrice && p.oldPrice > p.price) {
      var pct = Math.round((1 - p.price / p.oldPrice) * 100);
      runs.push({ text: '   ' + U.faDigits(pct) + '٪ تخفیف', options: { fontSize: 9, bold: true, color: C.accent } });
    }
    slide.addText(runs, {
      x: tx, y: cardY + 0.78, w: tw, h: 0.44, fontFace: FONT, align: 'right', valign: 'middle', rtlMode: true,
    });
    /* توضیحات */
    var desc = p.desc || '';
    if (desc.length > 110) desc = desc.slice(0, 108) + '…';
    slide.addText(desc, {
      x: tx, y: cardY + 1.24, w: tw, h: 0.66, fontFace: FONT, fontSize: 8.5,
      color: C.desc, align: 'right', valign: 'top', rtlMode: true, wrap: true,
    });
    /* موجودی + گارانتی */
    var meta = p.available === false ? 'ناموجود' : 'موجود';
    if (p.warranty) meta += '   ·   گارانتی ' + p.warranty;
    slide.addText(meta, {
      x: tx, y: cardY + CH - 0.36, w: tw, h: 0.26, fontFace: FONT, fontSize: 8.5, bold: true,
      color: p.available === false ? 'C0271B' : '1E7D46', align: 'right', valign: 'middle', rtlMode: true,
    });
  }

  function addTableSlide(pptx, items, catName, ctx, idx) {
    var C = ctx.colors, cur = ctx.currency;
    var slide = pptx.addSlide();
    slide.background = { color: C.slideBg };
    addBand(pptx, slide, C, ctx.style, catName + (idx > 0 ? ' (ادامه)' : ''), 'لیست قیمت — ' + ctx.seasonLabel);
    var header = ['قیمت (' + ctx.currencyLabel + ')', 'موجودی', 'گارانتی', 'واحد', 'توضیحات', 'برند', 'نام محصول', 'ردیف'].map(function (h) {
      return { text: h, options: { bold: true, color: C.bandText, fill: { color: C.band }, align: 'center', valign: 'middle', fontSize: 10 } };
    });
    var rows = [header];
    items.forEach(function (p, i) {
      var bandFill = i % 2 ? { color: C.cardLine } : { color: C.slideBg === 'FFFFFF' ? 'FFFFFF' : C.slideBg };
      var num = i + 1 + idx * 8;
      var priceRuns = [];
      if (p.oldPrice && p.oldPrice > p.price) {
        priceRuns.push({ text: U.fmtPriceShort(p.oldPrice, cur), options: { strike: true, color: '9CA3AF', fontSize: 9 } });
        priceRuns.push({ text: '\n' });
      }
      priceRuns.push({ text: U.fmtPriceShort(p.price, cur), options: { bold: true, color: C.price, fontSize: 11 } });
      rows.push([
        { text: priceRuns, options: { fill: bandFill, align: 'center', valign: 'middle' } },
        { text: p.available === false ? 'ناموجود' : 'موجود', options: { fill: bandFill, color: p.available === false ? 'C0271B' : '1E7D46', bold: true, align: 'center', valign: 'middle', fontSize: 10 } },
        { text: p.warranty || '—', options: { fill: bandFill, align: 'center', valign: 'middle', fontSize: 9.5, color: C.desc } },
        { text: p.unit || '', options: { fill: bandFill, align: 'center', valign: 'middle', fontSize: 10 } },
        { text: p.desc || '', options: { fill: bandFill, align: 'right', valign: 'middle', fontSize: 9, color: C.desc } },
        { text: p.brand || '', options: { fill: bandFill, align: 'right', valign: 'middle', fontSize: 9, color: C.accent } },
        { text: p.name || '', options: { fill: bandFill, bold: true, color: C.name, align: 'right', valign: 'middle', fontSize: 10.5 } },
        { text: U.faDigits(num), options: { fill: bandFill, align: 'center', valign: 'middle', fontSize: 10, color: '6B7280' } },
      ]);
    });
    slide.addTable(rows, {
      x: 0.25, y: 0.78, w: 9.5, colW: [1.4, 0.75, 0.9, 0.65, 2.5, 1.15, 1.6, 0.55],
      border: { type: 'solid', pt: 0.5, color: C.cardLine }, fontFace: FONT,
      rowH: 0.42, valign: 'middle', margin: 0.04,
    });
    addFooter(pptx, slide, C, ctx.company, true);
    slide.slideNumber = { x: 9.45, y: 5.29, fontFace: FONT, fontSize: 8, color: C.footText };
    return slide;
  }

  /* ================================================================
   * نسخهٔ موبایل: اسلایدهای عمودی هم‌اندازهٔ گوشی (۵×۱۰٫۸۳ اینچ)
   * هر محصول یک اسلاید تمام‌صفحه (کارتی) یا فهرست ۵تایی (جدولی) — خواندن بدون زوم
   * ================================================================ */
  function buildMobile(pptx, state, ctx) {
    var style = ctx.style || 'modern';
    var C = styleColors(ctx.theme, style);
    ctx.colors = C;
    pptx.defineLayout({ name: 'PHONE', width: 5, height: 10.83 });
    pptx.layout = 'PHONE';
    pptx.author = ctx.company.name || '';
    pptx.title = 'لیست قیمت — ' + ctx.seasonLabel;
    pptx.rtlMode = true;
    var W = 5, H = 10.83;

    function foot(slide) {
      slide.addShape(pptx.ShapeType.rect, { x: 0, y: H - 0.42, w: W, h: 0.42, fill: { color: C.foot } });
      var parts = [];
      if (ctx.company.name) parts.push(ctx.company.name);
      parts = parts.concat(contactParts(ctx.company));
      slide.addText(parts.join('  |  ') || ' ', {
        x: 0.18, y: H - 0.42, w: W - 0.36, h: 0.42, fontFace: FONT, fontSize: 7.5,
        color: C.footText, align: 'center', valign: 'middle', rtlMode: true,
      });
      slide.slideNumber = { x: W - 0.55, y: H - 0.4, fontFace: FONT, fontSize: 7.5, color: C.footText };
    }
    function band(slide, title) {
      if (style === 'minimal') {
        slide.addShape(pptx.ShapeType.rect, { x: 0, y: 0, w: W, h: 0.58, fill: { color: 'FFFFFF' } });
        slide.addShape(pptx.ShapeType.rect, { x: 0, y: 0.545, w: W, h: 0.035, fill: { color: C.bandLine } });
      } else {
        slide.addShape(pptx.ShapeType.rect, { x: 0, y: 0, w: W, h: 0.58, fill: { color: C.band } });
      }
      slide.addText(title, {
        x: 0.2, y: 0, w: W - 0.4, h: 0.58, fontFace: FONT, fontSize: 13.5, bold: true,
        color: style === 'minimal' ? C.bandText : 'FFFFFF', align: 'right', valign: 'middle', rtlMode: true,
      });
    }

    /* ---- اسلاید عنوان ---- */
    var s1 = pptx.addSlide();
    s1.background = { color: C.slideBg };
    if (style === 'minimal') {
      s1.addShape(pptx.ShapeType.rect, { x: 0, y: 0, w: W, h: 0.05, fill: { color: C.bandLine } });
      s1.addShape(pptx.ShapeType.rect, { x: 0, y: H - 0.47, w: W, h: 0.05, fill: { color: C.bandLine } });
    } else {
      s1.addShape(pptx.ShapeType.rect, { x: 0, y: 0, w: W, h: 0.14, fill: { color: C.band } });
      if (style === 'lux') s1.addShape(pptx.ShapeType.rect, { x: 0, y: 0.14, w: W, h: 0.05, fill: { color: 'A8853B' } });
    }
    var ls = 1.55;
    if (ctx.company.logo) {
      s1.addImage({ data: ctx.company.logo, x: (W - ls) / 2, y: 0.78, w: ls, h: ls });
    } else {
      placeholderShape(pptx, s1, (W - ls) / 2, 0.78, ls, ls, (ctx.company.name || '•').trim().charAt(0), C);
    }
    s1.addText(ctx.company.name || '', {
      x: 0.3, y: 2.6, w: W - 0.6, h: 0.5, fontFace: FONT, fontSize: 19, bold: true,
      color: C.title, align: 'center', valign: 'middle', rtlMode: true,
    });
    if (ctx.company.tagline) {
      s1.addText(ctx.company.tagline, {
        x: 0.3, y: 3.12, w: W - 0.6, h: 0.32, fontFace: FONT, fontSize: 10.5,
        color: C.titleSub, align: 'center', valign: 'middle', rtlMode: true,
      });
    }
    s1.addText(ctx.docTitle || 'لیست قیمت محصولات', {
      x: 0.3, y: 3.5, w: W - 0.6, h: 0.4, fontFace: FONT, fontSize: 14, bold: true,
      color: C.titleSub, align: 'center', valign: 'middle', rtlMode: true,
    });
    if (style === 'minimal') {
      s1.addText(ctx.seasonLabel, {
        x: (W - 2.6) / 2, y: 4.05, w: 2.6, h: 0.5, fontFace: FONT, fontSize: 11.5, bold: true,
        color: C.bandText, align: 'center', valign: 'middle', rtlMode: true,
      });
    } else {
      s1.addShape(pptx.ShapeType.roundRect, {
        x: (W - 2.6) / 2, y: 4.05, w: 2.6, h: 0.5, rectRadius: 0.25,
        fill: { color: style === 'lux' ? 'A8853B' : C.band },
      });
      s1.addText(ctx.seasonLabel, {
        x: (W - 2.6) / 2, y: 4.05, w: 2.6, h: 0.5, fontFace: FONT, fontSize: 11.5, bold: true,
        color: 'FFFFFF', align: 'center', valign: 'middle', rtlMode: true,
      });
    }
    s1.addText(ctx.dateStr, {
      x: 0.3, y: 4.68, w: W - 0.6, h: 0.3, fontFace: FONT, fontSize: 9.5,
      color: C.titleSub, align: 'center', valign: 'middle', rtlMode: true,
    });
    foot(s1);

    /* ---- گروه‌بندی بر اساس دسته ---- */
    var cats = (state.categories || []).slice();
    var groups = cats.map(function (c) {
      return { name: c.name, items: (state.products || []).filter(function (p) { return p.catId === c.id; }) };
    }).filter(function (gr) { return gr.items.length; });
    var noCat = (state.products || []).filter(function (p) {
      return !cats.some(function (c) { return c.id === p.catId; });
    });
    if (noCat.length) groups.push({ name: 'سایر محصولات', items: noCat });

    if (!groups.length) {
      var se = pptx.addSlide();
      se.background = { color: C.slideBg };
      band(se, 'فهرست');
      se.addText('هنوز محصولی ثبت نشده است.', {
        x: 0.4, y: 4, w: W - 0.8, h: 0.7, fontFace: FONT, fontSize: 12, color: C.desc,
        align: 'center', valign: 'middle', rtlMode: true,
      });
      foot(se);
      return;
    }

    var curTxt = (ctx.currency === 'usd' || ctx.currency === 'eur') ? '' : '  ' + ctx.currencyLabel;

    groups.forEach(function (gr) {
      if (ctx.layout === 'table') {
        /* فهرست جدولی: ۵ محصول در هر اسلاید، متن درشت */
        for (var i = 0; i < gr.items.length; i += 5) {
          var part = i / 5;
          var slide = pptx.addSlide();
          slide.background = { color: C.slideBg };
          band(slide, gr.name + (part > 0 ? ' (ادامه)' : ''));
          var headFill = { color: style === 'minimal' ? 'FFFFFF' : C.band };
          var headColor = style === 'minimal' ? C.bandText : 'FFFFFF';
          var rows = [[
            { text: 'قیمت', options: { bold: true, color: headColor, fill: headFill, align: 'center', valign: 'middle', fontSize: 10.5 } },
            { text: 'محصول', options: { bold: true, color: headColor, fill: headFill, align: 'right', valign: 'middle', fontSize: 10.5 } },
          ]];
          gr.items.slice(i, i + 5).forEach(function (p, k) {
            var cellFill = { color: k % 2 ? C.cardLine : (C.slideBg === 'FFFFFF' ? 'FFFFFF' : C.slideBg) };
            var spec = [{ text: (p.name || '') + (p.unit ? '  (' + p.unit + ')' : ''), options: { bold: true, fontSize: 11.5, color: C.name } }];
            var line2 = [];
            if (p.brand) line2.push(p.brand);
            if (p.warranty) line2.push('گارانتی ' + p.warranty);
            if (line2.length) spec.push({ text: '\n' + line2.join('  ·  '), options: { fontSize: 9, color: C.accent } });
            if (p.desc) {
              var d = p.desc.length > 64 ? p.desc.slice(0, 62) + '…' : p.desc;
              spec.push({ text: '\n' + d, options: { fontSize: 9, color: C.desc } });
            }
            spec.push({
              text: '\n' + (p.available === false ? 'ناموجود' : 'موجود'),
              options: { fontSize: 9.5, bold: true, color: p.available === false ? 'C0271B' : '1E7D46' },
            });
            var pr = [];
            if (p.oldPrice && p.oldPrice > p.price) {
              pr.push({ text: U.fmtPriceShort(p.oldPrice, ctx.currency), options: { strike: true, color: '9CA3AF', fontSize: 9.5 } });
              pr.push({ text: '\n' });
            }
            pr.push({ text: U.fmtPriceShort(p.price, ctx.currency), options: { bold: true, color: C.price, fontSize: 13 } });
            rows.push([
              { text: pr, options: { fill: cellFill, align: 'center', valign: 'middle' } },
              { text: spec, options: { fill: cellFill, align: 'right', valign: 'middle' } },
            ]);
          });
          slide.addTable(rows, {
            x: 0.2, y: 0.78, w: W - 0.4, colW: [1.35, 3.05],
            border: { type: 'solid', pt: 0.5, color: C.cardLine }, fontFace: FONT,
            rowH: 1.72, valign: 'middle', margin: 0.05,
          });
          foot(slide);
        }
      } else {
        /* کارتی: هر محصول یک اسلاید تمام‌صفحه با عکس بزرگ */
        gr.items.forEach(function (p) {
          var slide = pptx.addSlide();
          slide.background = { color: C.slideBg };
          band(slide, gr.name);
          var im = 3.1;
          if (p.photo) {
            slide.addImage({ data: p.photo, x: (W - im) / 2, y: 0.82, w: im, h: im, sizing: { type: 'cover', w: im, h: im } });
          } else {
            placeholderShape(pptx, slide, (W - im) / 2, 0.82, im, im, (p.name || ' ').trim().charAt(0), C);
          }
          slide.addText(p.name || '', {
            x: 0.3, y: 4.12, w: W - 0.6, h: 0.62, fontFace: FONT, fontSize: 15.5, bold: true,
            color: C.name, align: 'right', valign: 'middle', rtlMode: true, wrap: true,
          });
          var sub = [];
          if (p.brand) sub.push(p.brand);
          if (p.unit) sub.push('واحد: ' + p.unit);
          if (sub.length) {
            slide.addText(sub.join('  ·  '), {
              x: 0.3, y: 4.78, w: W - 0.6, h: 0.3, fontFace: FONT, fontSize: 10.5,
              color: C.accent, align: 'right', valign: 'middle', rtlMode: true,
            });
          }
          var desc = p.desc || '';
          if (desc.length > 150) desc = desc.slice(0, 148) + '…';
          slide.addText(desc, {
            x: 0.3, y: 5.16, w: W - 0.6, h: 1.1, fontFace: FONT, fontSize: 10.5,
            color: C.desc, align: 'right', valign: 'top', rtlMode: true, wrap: true,
          });
          var meta = p.available === false ? 'ناموجود' : 'موجود';
          if (p.warranty) meta += '  ·  گارانتی ' + p.warranty;
          slide.addText(meta, {
            x: 0.3, y: 6.38, w: W - 0.6, h: 0.32, fontFace: FONT, fontSize: 11, bold: true,
            color: p.available === false ? 'C0271B' : '1E7D46', align: 'right', valign: 'middle', rtlMode: true,
          });
          var runs = [];
          if (p.oldPrice && p.oldPrice > p.price) {
            var pct = Math.round((1 - p.price / p.oldPrice) * 100);
            runs.push({ text: U.fmtPriceShort(p.oldPrice, ctx.currency) + '  ', options: { fontSize: 12, strike: true, color: '9CA3AF' } });
            runs.push({ text: U.faDigits(pct) + '٪ تخفیف', options: { fontSize: 11, bold: true, color: C.accent } });
            runs.push({ text: '\n' });
          }
          runs.push({ text: U.fmtPriceShort(p.price, ctx.currency), options: { fontSize: 23, bold: true, color: C.price } });
          runs.push({ text: curTxt, options: { fontSize: 11.5, color: C.desc } });
          slide.addText(runs, {
            x: 0.3, y: 6.78, w: W - 0.6, h: 1.35, fontFace: FONT, align: 'right', valign: 'middle', rtlMode: true,
          });
          foot(slide);
        });
      }
    });
  }

  /* ctx = {theme, style, currency, currencyLabel, seasonLabel, dateStr, company, layout, mobile, docTitle} */
  function build(pptx, state, ctx) {
    var T = ctx.theme;
    var style = ctx.style || 'modern';
    if (ctx.mobile) return buildMobile(pptx, state, ctx);
    var C = styleColors(T, style);
    ctx.colors = C;
    pptx.layout = 'LAYOUT_16x9';
    pptx.author = ctx.company.name || '';
    pptx.title = 'لیست قیمت — ' + ctx.seasonLabel;
    pptx.rtlMode = true;

    /* ---- اسلاید عنوان ---- */
    var s1 = pptx.addSlide();
    s1.background = { color: C.slideBg };
    if (style === 'minimal') {
      s1.addShape(pptx.ShapeType.rect, { x: 0, y: 0, w: 10, h: 0.05, fill: { color: C.bandLine } });
      s1.addShape(pptx.ShapeType.rect, { x: 0, y: 5.575, w: 10, h: 0.05, fill: { color: C.bandLine } });
    } else {
      s1.addShape(pptx.ShapeType.rect, { x: 0, y: 0, w: 10, h: 0.14, fill: { color: C.band } });
      s1.addShape(pptx.ShapeType.rect, { x: 0, y: 5.485, w: 10, h: 0.14, fill: { color: C.band } });
      if (style === 'lux') {
        s1.addShape(pptx.ShapeType.rect, { x: 0, y: 0.14, w: 10, h: 0.05, fill: { color: 'A8853B' } });
        s1.addShape(pptx.ShapeType.rect, { x: 0, y: 5.435, w: 10, h: 0.05, fill: { color: 'A8853B' } });
      }
    }
    var logoSize = 1.25;
    if (ctx.company.logo) {
      s1.addImage({ data: ctx.company.logo, x: (10 - logoSize) / 2, y: 0.62, w: logoSize, h: logoSize });
    } else {
      placeholderShape(pptx, s1, (10 - logoSize) / 2, 0.62, logoSize, logoSize, (ctx.company.name || '•').trim().charAt(0), C);
    }
    s1.addText(ctx.company.name || '', {
      x: 0.5, y: 1.98, w: 9, h: 0.55, fontFace: FONT, fontSize: 25, bold: true,
      color: C.title, align: 'center', valign: 'middle', rtlMode: true,
    });
    if (ctx.company.tagline) {
      s1.addText(ctx.company.tagline, {
        x: 0.5, y: 2.52, w: 9, h: 0.34, fontFace: FONT, fontSize: 12,
        color: C.titleSub, align: 'center', valign: 'middle', rtlMode: true,
      });
    }
    s1.addText(ctx.docTitle || 'لیست قیمت محصولات', {
      x: 0.5, y: 2.94, w: 9, h: 0.42, fontFace: FONT, fontSize: 15.5,
      color: C.titleSub, align: 'center', valign: 'middle', rtlMode: true,
    });
    if (style === 'minimal') {
      s1.addText(ctx.seasonLabel, {
        x: 3.7, y: 3.5, w: 2.6, h: 0.5, fontFace: FONT, fontSize: 13, bold: true,
        color: C.bandText, align: 'center', valign: 'middle', rtlMode: true,
      });
    } else {
      s1.addShape(pptx.ShapeType.roundRect, {
        x: 3.7, y: 3.5, w: 2.6, h: 0.52, rectRadius: 0.26,
        fill: { color: style === 'lux' ? 'A8853B' : C.band },
      });
      s1.addText(ctx.seasonLabel, {
        x: 3.7, y: 3.5, w: 2.6, h: 0.52, fontFace: FONT, fontSize: 13, bold: true,
        color: 'FFFFFF', align: 'center', valign: 'middle', rtlMode: true,
      });
    }
    s1.addText(ctx.dateStr, {
      x: 0.5, y: 4.14, w: 9, h: 0.32, fontFace: FONT, fontSize: 10.5,
      color: C.titleSub, align: 'center', valign: 'middle', rtlMode: true,
    });
    addFooter(pptx, s1, C, ctx.company, true);

    /* ---- گروه‌بندی بر اساس دسته ---- */
    var cats = (state.categories || []).slice();
    var groups = cats.map(function (c) {
      return { name: c.name, items: (state.products || []).filter(function (p) { return p.catId === c.id; }) };
    }).filter(function (gr) { return gr.items.length; });
    var noCat = (state.products || []).filter(function (p) {
      return !cats.some(function (c) { return c.id === p.catId; });
    });
    if (noCat.length) groups.push({ name: 'سایر محصولات', items: noCat });

    if (!groups.length) {
      var se = pptx.addSlide();
      se.background = { color: C.slideBg };
      addBand(pptx, se, C, style, 'فهرست', 'لیست قیمت — ' + ctx.seasonLabel);
      se.addText('هنوز محصولی ثبت نشده است. از تب «محصولات» در نرم‌افزار، محصول جدید اضافه کنید.', {
        x: 0.7, y: 2.2, w: 8.6, h: 0.8, fontFace: FONT, fontSize: 13, color: C.desc,
        align: 'center', valign: 'middle', rtlMode: true,
      });
      addFooter(pptx, se, C, ctx.company, true);
      return;
    }

    groups.forEach(function (gr) {
      if (ctx.layout === 'table') {
        for (var i = 0; i < gr.items.length; i += 8) addTableSlide(pptx, gr.items.slice(i, i + 8), gr.name, ctx, i / 8);
      } else {
        for (var j = 0; j < gr.items.length; j += 4) {
          var slide = pptx.addSlide();
          slide.background = { color: C.slideBg };
          addBand(pptx, slide, C, style, gr.name + (j > 0 ? ' (ادامه)' : ''), 'لیست قیمت — ' + ctx.seasonLabel);
          var chunk = gr.items.slice(j, j + 4);
          var pos = [[5.12, 0.72], [0.26, 0.72], [5.12, 3.12], [0.26, 3.12]];
          chunk.forEach(function (p, k) { addProductCard(pptx, slide, p, pos[k][0], pos[k][1], ctx); });
          addFooter(pptx, slide, C, ctx.company, true);
          slide.slideNumber = { x: 9.45, y: 5.29, fontFace: FONT, fontSize: 8, color: C.footText };
        }
      }
    });
  }

  g.PptxBuilder = { build: build };
})(typeof window !== 'undefined' ? window : globalThis);
