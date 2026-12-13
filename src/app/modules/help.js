/* ------------------------------------------------------------------
 * Help — مرکز راهنمای داخلی فارسی (بخش ۶ v1.5.0)
 *
 * ویژگی‌ها:
 *   - ۲۸ موضوع با محتوای «دقیقاً منطبق با امکانات واقعی» برنامه
 *   - جست‌وجو با نرمال‌سازی فارسی (ی/ك/نیم‌فاصله/ارقام)
 *   - راهنمای زمینه‌ای: دکمه‌های «؟» کنار امکانات (data-help)
 *   - آموزش اولین اجرا (Onboarding): قابل رد شدن، قابل دوباره‌دیدن
 *   - تصاویر واقعی از خود برنامه (assets/help-shots — تعبیه‌شده در Build)
 *
 * هیچ ادعایی دربارهٔ توانی که برنامه ندارد نوشته نمی‌شود؛ بعد از هر تغییر
 * امکانات، متن متناظر هم باید به‌روز شود (تست واحد همین را چک می‌کند).
 * ------------------------------------------------------------------ */
'use strict';
var LGHelp = (function (g) {
  var SHOTS = g.LGHelpShots || {};

  var OB_KEY = 'pricelist_help_onboard_v1';
  function onboarded() {
    try { return g.localStorage && g.localStorage.getItem(OB_KEY) === '1'; } catch (e) { return false; }
  }
  function markOnboarded() {
    try { g.localStorage && g.localStorage.setItem(OB_KEY, '1'); } catch (e) { }
  }

  /* ---------- گروه‌ها ---------- */
  var GROUPS = [
    { id: 'basics', title: 'شروع کار' },
    { id: 'content', title: 'محتوا و داده‌ها' },
    { id: 'design', title: 'طراحی، تم و قالب' },
    { id: 'output', title: 'خروجی‌ها' },
    { id: 'engine', title: 'نسخهٔ پرتابل، نصب و موتور' },
    { id: 'multiuser', title: 'سرور و کاربرد چندنفره' },
  ];

  /* ---------- ۲۸ موضوع ----------
   * kw: کلیدواژه‌های جست‌وجو | shot: شناسهٔ تصویر واقعی (اختیاری)
   * body: HTML — فقط امکانات واقعی؛ ارجاع «مرتبط» پایین هر صفحه خودکار است. */
  var TOPICS = [
    {
      id: 'start', g: 'basics', title: 'شروع سریع — پنج قدم', shot: 'preview',
      kw: 'شروع اول کار آموزش جدید راه اندازی راهنمای سریع quick',
      body: '<p>لیست قیمت‌ساز کاملاً آفلاین کار می‌کند و همهٔ چیز را همان‌جا روی سیستم شما نگه می‌دارد:</p>' +
        '<ol><li>در تب <b>شرکت و تنظیمات</b>، نام شرکت، لوگو، شماره‌های تماس و واحد پول (تومان/ریال/دلار/یورو) را وارد کنید.</li>' +
        '<li>در تب <b>دسته‌بندی‌ها</b> دسته‌های محصولات را بسازید (مثلاً «لیزر و IPL»).</li>' +
        '<li>در تب <b>محصولات</b> کالاها را با عکس، قیمت، تخفیف، برند، گارانتی و موجودی اضافه کنید.</li>' +
        '<li>در تب <b>پیش‌نمایش و خروجی</b> یکی از ۱۳ تم تصویری را انتخاب و قالب‌بندی/چیدمان را تعیین کنید؛ با دکمهٔ «تنظیمات محتوا و استودیوی تم» پنل تنظیمات کنار پیش‌نمایش باز می‌شود.</li>' +
        '<li>خروجی بگیرید: PDF، PNG، ZIP تصاویر، Excel، PowerPoint یا چاپ.</li></ol>' +
        '<p>همهٔ تغییرات خودکار ذخیره می‌شود؛ در نسخهٔ پرتابل در پوشهٔ <b>Data</b> کنار برنامه.</p>'
    },
    {
      id: 'company', g: 'basics', title: 'مشخصات شرکت و لوگو', shot: 'company',
      kw: 'شرکت لوگو سربرگ نام تلفن ایمیل آدرس مشخصات برند',
      body: '<p>در تب <b>شرکت و تنظیمات</b>:</p>' +
        '<ul><li><b>لوگو</b>: روی کادر لوگو کلیک کنید یا فایل را بکشید و رها کنید. PNG با پس‌زمینهٔ شفاف یا SVG بهترین نتیجه را می‌دهد.</li>' +
        '<li>نام، زمینهٔ فعالیت، تلفن ثابت/همراه، ایمیل، وب‌سایت، اینستاگرام، تلگرام و آدرس — مواردی که خالی باشند در خروجی نمایش داده نمی‌شوند.</li>' +
        '<li><b>واحد پول</b> و <b>عنوان سند</b> (مثل «لیست قیمت محصولات») سرصفحهٔ همهٔ خروجی‌ها را می‌سازند.</li></ul>' +
        '<p>این مشخصات در سربرگ و پانویس هر صفحهٔ PDF/PNG/PowerPoint تکرار می‌شود.</p>'
    },
    {
      id: 'categories', g: 'basics', title: 'دسته‌بندی محصولات',
      kw: 'دسته گروه بندی مرتب سازی دسته بندی',
      body: '<p>در تب <b>دسته‌بندی‌ها</b> نام دستهٔ جدید را بنویسید و «افزودن دسته» را بزنید.</p>' +
        '<ul><li>محصولات در خروجی بر اساس همین دسته‌ها جدا و مرتب می‌شوند.</li>' +
        '<li>ترتیب دسته‌ها = ترتیب نمایش در لیست؛ با دکمه‌های جابه‌جایی تغییرش دهید.</li>' +
        '<li>حذف دسته‌ای که محصول دارد، محصولاتش را به دستهٔ <b>«سایر»</b> منتقل می‌کند (پیام تأیید قبل از حذف می‌آید).</li></ul>'
    },
    {
      id: 'products', g: 'basics', title: 'افزودن و ویرایش محصول', shot: 'products',
      kw: 'محصول کالا عکس قیمت جدید ویرایش حذف موجودی انبار',
      body: '<p>در تب <b>محصولات</b> روی «محصول جدید» بزنید و در پنجرهٔ بازشده:</p>' +
        '<ul><li><b>نام محصول</b> (اجباری) و دسته‌بندی را تعیین کنید.</li>' +
        '<li><b>قیمت</b> را با عدد بنویسید (جداکنندهٔ هزار اختیاری است)؛ قیمت پیش از تخفیف را هم اگر پر کنید، تخفیف به‌صورت خط‌خورده نمایش داده می‌شود.</li>' +
        '<li><b>عکس</b>: فایل را انتخاب کنید؛ برنامه خودش برای چاپ بهینه‌اش می‌کند (حداکثر بعد ۹۰۰ پیکسل).</li>' +
        '<li>واحد فروش، کد کالا، برند/سازنده، گارانتی، موجودی و توضیحات اختیاری‌اند.</li></ul>' +
        '<p>جست‌وجوی نوار بالا و فیلتر دسته، محصولات زیاد را سریع پیدا می‌کند. ویرایش با کلیک روی ردیف و حذف با دکمهٔ حذف (بعد از تأیید) انجام می‌شود.</p>'
    },
    {
      id: 'pricing', g: 'basics', title: 'قیمت، تخفیف و واحد پول',
      kw: 'قیمت تخفیف ارزان ریال تومان دلار یورو واحد',
      body: '<ul><li><b>قیمت</b> فقط عدد است؛ نمایش با جداکنندهٔ هزار و رقم فارسی انجام می‌شود.</li>' +
        '<li><b>قیمت پیش از تخفیف</b> پر شود، قیمت جدید به‌عنوان قیمت فروش و قیمت قبلی خط‌خورده کنارش نمایش می‌یابد.</li>' +
        '<li><b>واحد پول</b> در «شرکت و تنظیمات» انتخاب می‌شود: تومان، ریال، دلار، یورو. با کلید «کلمهٔ واحد پول» در تنظیمات محتوا می‌توانید کلمهٔ واحد را کنار هر قیمت نشان دهید یا پنهان کنید.</li></ul>'
    },
    {
      id: 'themes', g: 'design', title: '۱۳ تم تصویری و گالری', shot: 'gallery',
      kw: 'تم قالب گرافیک گالری تصویری پوستر پس زمینه',
      body: '<p>در تب <b>پیش‌نمایش و خروجی</b>، نوار «قالب» گالری ۱۳ تم تصویری است:</p>' +
        '<ul><li>چهار تم فصلی (<b>بهار، تابستان، پاییز، زمستان</b>) همیشه در صدر گالری‌اند؛ بعد تم‌های مناسبتی (نوروز، شب یلدا، رمضان، روز زن، روز معلم، روز مهندس، ولنتاین) و بعد تم‌های تجاری (بلک فرایدی، جشنوارهٔ تخفیف).</li>' +
        '<li>تم <b>«پیشنهاد فصل»</b> با برچسب سبز مشخص می‌شود.</li>' +
        '<li>هر تم با هر دو برچسب «تیره» یا روشن شناخته می‌شود تا روی خروجی چاپی انتخاب درست کنید.</li>' +
        '<li>انتخاب هر تمی ترتیب گالری را عوض نمی‌کند و فقط برای همین لیست ذخیره می‌شود.</li></ul>' +
        '<p>تصاویر تم‌ها از پوشهٔ Background برنامه خوانده و داخل خود نرم‌افزار تعبیه شده‌اند — آفلاین کامل.</p>'
    },
    {
      id: 'season', g: 'design', title: 'تم پیش‌فرض هوشمند فصلی',
      kw: 'فصل بهار تابستان پاییز زمستان پیشنهاد پیش فرض شمسی تقویم',
      body: '<p>برنامه از <b>تقویم شمسی</b> سیستم شما فصل جاری را تشخیص می‌دهد:</p>' +
        '<ul><li>بهار ۱ فروردین تا ۳۰ خرداد — تابستان ۱ تیر تا ۳۱ شهریور — پاییز ۱ مهر تا ۳۰ آذر — زمستان ۱ دی تا پایان اسفند.</li>' +
        '<li><b>لیست جدید</b> به‌طور خودکار از تم فصل جاری شروع می‌شود (برچسب «پیشنهاد فصل» در گالری).</li>' +
        '<li>تم فصلی فقط «پیشنهاد شروع» است: هر لیست، تم انتخابی خودش را به‌خاطر می‌سپارد و دفعهٔ بعد دقیقاً همان باز می‌شود — حتی اگر فصل عوض شده باشد.</li></ul>'
    },
    {
      id: 'theme-studio', g: 'design', title: 'استودیوی تم — سفارشی‌سازی', shot: 'studio',
      kw: 'استودیو رنگ فونت جدول شفافیت تنظیم تم سفارشی',
      body: '<p>با دکمهٔ «تنظیمات محتوا و استودیوی تم»، پنل کناری باز می‌شود. بخش <b>استودیوی تم</b>:</p>' +
        '<ul><li>شفافیت/حالت/بزرگ‌نمایی و جای تصویر پس‌زمینه.</li>' +
        '<li>رنگ‌ها و خطوط جدول، رنگ قیمت، فونت و اندازه‌ها (وزیرمتن، شبنم، ساحل) و رنگ متن/عنوان.</li>' +
        '<li>انتخاب و ترتیب/عرض/تراز ستون‌های جدول.</li>' +
        '<li>موقعیت بلوک محتوا روی صفحه.</li></ul>' +
        '<p>هر تنظیم برای هر <b>ترکیب تم×قالب‌بندی</b> جداگانه ذخیره می‌شود؛ یعنی سفارشی‌سازی «بهار در A4 عمودی» با «بهار در موبایل» فرق دارد. ابزار «جابه‌جایی» (خاموش/پس‌زمینه/بلوک محتوا) اجازه می‌دهد مستقیم روی پیش‌نمایش بکشید.</p>'
    },
    {
      id: 'side-panel', g: 'design', title: 'پنل کناری کنار پیش‌نمایش', shot: 'preview',
      kw: 'پنل کناری کشویی استودیو تنظیمات محتوا نمایش همزمان',
      body: '<ul><li>پنل «تنظیمات محتوا و استودیوی تم» از سمت راست باز می‌شود و <b>پیش‌نمایش زنده کنار آن سرجایش می‌ماند</b> — نتیجهٔ هر تغییر را همان لحظه می‌بینید.</li>' +
        '<li>اسکرول پنل مستقل است و صفحه را جابه‌جا نمی‌کند.</li>' +
        '<li>در نمایشگرهای کوچک، پنل به Drawer تمام‌عرض با پس‌زمینهٔ تیره تبدیل می‌شود (بستن با ✕، کلیک روی نوار تیره یا Esc).</li>' +
        '<li>وضعیت باز/بسته به‌خاطر سپرده می‌شود.</li></ul>'
    },
    {
      id: 'formats', g: 'design', title: 'قالب‌بندی صفحه', shot: 'preview',
      kw: 'a4 عمودی افقی موبایل فرمت قالب بندی ابعاد رزولوشن 9:19.5',
      body: '<p>چهار قالب‌بندی با رندر در رزولوشن کامل:</p>' +
        '<ul><li><b>A4 عمودی</b> — ۲۱۰×۲۹۷ میلی‌متر (رندر ۲۴۸۰×۳۵۰۸)</li>' +
        '<li><b>A4 افقی</b> — ۲۹۷×۲۱۰ میلی‌متر (رندر ۳۵۰۸×۲۴۸۰)</li>' +
        '<li><b>موبایل 9:19.5</b> — ۱۴۴۰×۳۱۲۰؛ پیش‌فرض موبایل و قالب‌بندی پیش‌فرض لیست جدید</li>' +
        '<li><b>موبایل 9:16</b> — ۱۴۴۰×۲۵۶۰؛ برای نمایشگرهای قدیمی‌تر</li></ul>' +
        '<p>تنظیمات پس‌زمینه، مناطق، موقعیت و چیدمانِ هر قالب‌بندی <b>جداگانه</b> ذخیره می‌شود؛ تغییر موبایل اثری روی A4 ندارد (و برعکس). پیش‌نمایش، PDF، PNG، ZIP، PowerPoint و چاپ همه با همین ابعاد ساخته می‌شوند.</p>'
    },
    {
      id: 'layouts', g: 'design', title: 'چیدمان محتوا',
      kw: 'چیدمان جدول کارتی مجله ای لیست',
      body: '<ul><li><b>جدولی</b> — لیست رسمی و متراکم؛ مناسب لیست‌های طولانی.</li>' +
        '<li><b>کارتی</b> — کارت محصول با عکس؛ مناسب کاتالوگ تصویری (تعداد ستون کارت‌ها به قالب‌بندی بستگی دارد).</li>' +
        '<li><b>مجله‌ای</b> — چیدمان نامتقارن ممتاز برای لیست‌های کوتاه.</li></ul>' +
        '<p>صفحه‌بندی هوشمند در هر سه چیدمان فعال است: ضد-عنوان‌یتیتیم، تکرار سرستون جدول در صفحات بعد و تداوب راه‌راه (zebra).</p>'
    },
    {
      id: 'backgrounds', g: 'design', title: 'پس‌زمینهٔ سفارشی و جابه‌جایی',
      kw: 'پس زمینه تصویر سفارشی درگ جابجایی بلوک شفافیت',
      body: '<ul><li>در استودیوی تم می‌توانید برای هر تم×قالب‌بندی <b>تصویر پس‌زمینهٔ دلخواه</b> بارگذاری کنید؛ تصویر سفارشی همیشه بر تصویر اصلی تم اولویت دارد.</li>' +
        '<li>شفافیت، حالت پرکردن، بزرگ‌نمایی و نقطهٔ کانونی تصویر قابل تنظیم است.</li>' +
        '<li>حالت <b>جابه‌جایی</b>: «پس‌زمینه» یا «بلوک محتوا» را مستقیماً روی پیش‌نمایش بکشید — مختصات نسبی ذخیره می‌شود و در همهٔ قالب‌بندی‌ها درست می‌ماند.</li></ul>'
    },
    {
      id: 'pagination', g: 'output', title: 'صفحه‌بندی و ناوبری صفحات', shot: 'pagenav',
      kw: 'صفحه بندی ناوبری بیست شماره صفحه برو',
      body: '<p>در سندهای چندصفحه‌ای، نوار ناوبری حداکثر <b>۲۰ شمارهٔ هم‌زمان</b> نشان می‌دهد:</p>' +
        '<ul><li>دکمه‌های «بازهٔ قبلی/بعدی» پنجرهٔ ۲۰تایی را جابه‌جا می‌کنند و دکمه‌های اول/آخر به سر و ته سند می‌پرند.</li>' +
        '<li>در جابه‌جایی بین بازه‌ها، شمارهٔ صفحهٔ فعال حفظ می‌شود.</li>' +
        '<li>مربع «برو…» ورود مستقیم شمارهٔ صفحه است — با رقم فارسی هم کار می‌کند.</li></ul>' +
        '<p><b>محدودیت فقط نمایشی است</b>: تعداد واقعی صفحات خروجی محدود نمی‌شود؛ لیست ۳۰۰ محصولی که ۴۵ صفحه می‌شود، در PDF/PNG/ZIP همان ۴۵ صفحه است.</p>'
    },
    {
      id: 'preview', g: 'output', title: 'پیش‌نمایش = خروجی واقعی',
      kw: 'پیش نمایش زنده پیشنمایش همان خروجی',
      body: '<p>پیش‌نمایش با همان موتور خروجی ساخته می‌شود: همان تم، پس‌زمینه، فونت، جدول و همان صفحه‌بندی که در PDF/PNG/ZIP/PowerPoint می‌رود. چیزی که می‌بینید دقیقاً چیزی است که می‌گیرید — موتور جدا برای پیش‌نمایش وجود ندارد.</p>' +
        '<p>برای PDF با متن قابل جست‌وجو از دکمهٔ <b>«چاپ»</b> و «ذخیره به‌صورت PDF» مرورگر استفاده کنید.</p>'
    },
    {
      id: 'outputs-pdf', g: 'output', title: 'PDF و چاپ',
      kw: 'pdf چاپ پرینت ذخیره متن قابل جستجو',
      body: '<ul><li><b>دکمهٔ PDF</b>: فایل PDF با ابعاد دقیق قالب‌بندی (مثلاً A4 عمودی یا ۱۴۴۰×۳۱۲۰) ساخته می‌شود.</li>' +
        '<li><b>دکمهٔ چاپ</b>: پنجرهٔ چاپ مرورگر باز می‌شود؛ با «ذخیره به‌صورت PDF» خروجی برداری با <b>متن قابل جست‌وجو</b> می‌گیرید.</li></ul>' +
        '<p>در هر دو حالت، همان چیزی که در پیش‌نمایش می‌بینید چاپ می‌شود.</p>'
    },
    {
      id: 'outputs-images', g: 'output', title: 'PNG و ZIP تصاویر',
      kw: 'png تصویر عکس zip همه صفحات خروجی عکس',
      body: '<ul><li><b>PNG</b>: تصویر صفحهٔ فعال با رزولوشن کامل قالب‌بندی (مثلاً ۲۴۸۰×۳۵۰۸ برای A4 عمودی).</li>' +
        '<li><b>ZIP تصاویر</b>: همهٔ صفحات سند، هرکدام یک PNG با نام صفحه، داخل یک فایل ZIP.</li></ul>' +
        '<p>مناسب ارسال در پیام‌رسان‌ها یا شبکه‌های اجتماعی.</p>'
    },
    {
      id: 'outputs-office', g: 'output', title: 'Excel و PowerPoint',
      kw: 'excel اکسل powerpoint پاورپوینت اسلاید جدول داده',
      body: '<ul><li><b>Excel</b>: دادهٔ ساختاری محصولات (نام، دسته، قیمت، تخفیف، برند، گارانتی، موجودی، کد) — قابل فیلتر و مرتب؛ برای حسابداری و انبار.</li>' +
        '<li><b>PowerPoint</b>: هر صفحهٔ سند یک اسلاید قابل ویرایش با همان تم و چیدمان — مناسب ارائه.</li></ul>'
    },
    {
      id: 'server-vs-local', g: 'multiuser', title: 'سه حالت اجرا: پرتابل، نصبی و سرور', kw: 'سرور server شبکه چندکاربره چند نفره اشتراکی',
      body: '<p>برنامهٔ «لیست قیمت‌ساز» در سه حالت اجرا می‌شود و حالت را خودتان انتخاب می‌کنید:</p>' +
        '<ul>' +
        '<li><b>پرتابل</b>: یک پوشه، بدون نصب؛ داده‌ها در همان پوشه (Data). تک‌کاربره.</li>' +
        '<li><b>نصبی</b>: نصب استاندارد ویندوز با میان‌بر/آیکون؛ داده‌ها در مسیر پایدار پروفایل کاربر (سطح والد نصب). تک‌کاربره.</li>' +
        '<li><b>سرور (جدید)</b>: نصب یک‌باره روی یک رایانهٔ سرور در شبکه؛ چند کاربر هم‌زمان از مرورگر (بدون نصب چیزی) با حساب و مجوزهای جدا وارد می‌شوند و روی داده‌های <b>مشترک</b> کار می‌کنند.</li>' +
        '</ul>' +
        '<p>تغییر حالت، داده‌های حالت‌های دیگر را حذف یا بازنویسی نمی‌کند. راهنمای کامل استقرار سرور در «مدیریت ← وضعیت سرور» و مستندات پروژه است.</p>',
    },
    {
      id: 'server-login', g: 'multiuser', title: 'ورود، حساب کاربری و نشست‌ها', kw: 'ورود login رمز عبور حساب خروج نشست session',
      body: '<p>در حالت سرور، ورود اجباری است: نشانی سرور را در مرورگر باز می‌کنید و با نام کاربری/رمز وارد می‌شوید.</p>' +
        '<ul>' +
        '<li>نام و نقش شما بالای صفحه (دکمهٔ حساب) دیده می‌شود.</li>' +
        '<li><b>تغییر رمز عبور</b> از منوی حساب؛ حداقل ۱۲ کاراکتر. بعد از تغییر، همهٔ دستگاه‌های دیگر شما از حساب خارج می‌شوند.</li>' +
        '<li><b>نشست‌های من</b>: فهرست دستگاه‌های متصل (IP/مرورگر) و «خروج از همهٔ دستگاه‌ها».</li>' +
        '<li>اگر مدیر برای شما رمز اولیه ساخته باشد، در اولین ورود باید آن را عوض کنید.</li>' +
        '</ul>' +
        '<p>رمزها به‌صورت امن (Argon2id) نگه‌داری می‌شوند و اطلاعاتی در مرورگر ذخیره نمی‌شود مگر یک کوکی امن نشست.</p>',
    },
    {
      id: 'server-users', g: 'multiuser', title: 'کاربران، نقش‌ها و مجوزها', kw: 'کاربر نقش مجوز مدیر کل admin دسترسی پنل مدیریت',
      body: '<p>پنل «مدیریت» (برای مدیران) چهار بخش دارد: کاربران، نقش‌ها و ماتریس مجوزها، نشست‌های فعال و گزارش فعالیت.</p>' +
        '<ul>' +
        '<li><b>مدیر کل</b> همهٔ اختیارات را دارد؛ آخرین مدیر کل قابل حذف یا تنزل نیست.</li>' +
        '<li><b>مدیر</b> مجوزهایش را مدیر کل تعیین می‌کند (پیش‌فرض: مدیریت محتوا و کاربران عادی).</li>' +
        '<li>مجوزها ریز هستند: مثلاً «ثبت محصول» یا «خروجی PDF» هرکدام جدا فعال/غیرفعال می‌شوند.</li>' +
        '<li>تغییر مجوزهای نقش، نشست کاربران آن نقش را تازه می‌کند تا فوراً اعمال شود.</li>' +
        '<li><b>گزارش فعالیت</b>: ورود/خروج‌ها و همهٔ عملیات مهم با زمان و IP — بدون هیچ اطلاعات محرمانه.</li>' +
        '</ul>' +
        '<p>پنهان‌شدن یک دکمه در رابط فقط تجربهٔ کاربری است؛ اعمال واقعی مجوز همیشه در خودِ سرور انجام می‌شود.</p>',
    },
    {
      id: 'server-conflict', g: 'multiuser', title: 'داده‌های مشترک و تداخل ویرایش', kw: 'همزمان تعارض تداخل conflict نسخه مشترک بروزرسانی',
      body: '<p>در حالت سرور همهٔ کاربران مجاز روی همان داده‌های مشترک کار می‌کنند. اگر هم‌زمان با شما کسی ذخیره کرده باشد:</p>' +
        '<ul>' +
        '<li>هنگام ذخیره، پیام «تغییرات دیگری ذخیره شده است» می‌بینید — تغییرات شما بی‌دلیل حذف نمی‌شود.</li>' +
        '<li><b>بارگذاری آخرین نسخه</b>: نسخهٔ تازه از سرور می‌آید و تغییرات خود را دوباره اعمال می‌کنید.</li>' +
        '<li><b>ذخیرهٔ دوبارهٔ من</b>: نسخهٔ تازه مبنای کار شما قرار می‌گیرد و ذخیره دوباره تلاش می‌شود.</li>' +
        '<li>اگر کسی داده‌ها را عوض کرده باشد، نوار زرد «به‌روزرسانی» بالای صفحه ظاهر می‌شود؛ با بازآوری، نسخهٔ جدید را می‌بینید.</li>' +
        '</ul>' +
        '<p>سیستم با «شمارهٔ نسخه» جلوی بازنویسی حذف‌وخیر تغییرات دیگران را می‌گیرد.</p>',
    },
    {
      id: 'server-admin', g: 'multiuser', title: 'راه‌اندازی سرور و مدیر کل', kw: 'نصب سرور setup توکن راه اندازی مدیر کل service سرویس فایروال',
      body: '<p>راه‌اندازی سرور روی رایانهٔ سرور (یک‌بار برای همیشه):</p>' +
        '<ol>' +
        '<li>بستهٔ سرور را در یک پوشهٔ قابل‌نوشتن قرار دهید.</li>' +
        '<li>دستور <code>ListGheimat --setup-server</code> یک «توکن راه‌اندازی» یک‌بارمصرف می‌سازد.</li>' +
        '<li>سرور را اجرا کنید (<code>--server</code>) و در مرورگر نشانی <code>http://127.0.0.1:47700/setup</code> را باز کنید.</li>' +
        '<li>با توکن، نام کاربری و رمز (حداقل ۱۲ کاراکتر) «مدیر کل» را بسازید؛ توکن بلافاصله باطل می‌شود.</li>' +
        '<li>مدیر کل از پنل مدیریت می‌تواند دسترسی شبکه را فعال و برای کاربران شبکه حساب بسازد.</li>' +
        '</ol>' +
        '<p>حساب پیش‌فرض (admin/admin) وجود ندارد. برای اجرای دائمی، از سرویس ویندوز یا systemd طبق مستندات پروژه استفاده کنید.</p>',
    },
    {
      id: 'server-backup', g: 'multiuser', title: 'پشتیبان سرور و انتقال از نسخهٔ پرتابل', kw: 'پشتیبان سرور انتقال پرتابل بازیابی restore migrate',
      body: '<p>در حالت سرور:</p>' +
        '<ul>' +
        '<li>«پشتیبان کامل (ZIP)» شامل دیتابیس + همهٔ عکس‌ها و تنظیمات است و روی خود سرور ذخیره/دانلود می‌شود (مجوز جدا دارد).</li>' +
        '<li>«بازیابی کامل» فقط با مجوز ویژه انجام می‌شود و قبل از آن خودکار پشتیبان گرفته می‌شود.</li>' +
        '</ul>' +
        '<p>برای <b>انتقال داده‌های پرتابل به سرور</b>: در نسخهٔ پرتابل «پشتیبان کامل (ZIP)» بگیرید و همان فایل را روی سرور «بازیابی» کنید — محصولات، عکس‌ها، دسته‌ها، شرکت و تنظیمات همه منتقل می‌شوند. بازیابی روی فضای کاری خالی انجام می‌شود و چیزی را بی‌اجازه بازنویسی نمی‌کند.</p>',
    },
    {
            id: 'backup', g: 'engine', title: 'پشتیبان‌گیری و بازیابی', shot: 'backup',
      kw: 'پشتیبان بکاپ بازیابی restore zip json ذخیره',
      body: '<p>دو مسیر مکمل (هر دو در نوار بالا و تب پیش‌نمایش):</p>' +
        '<ul><li><b>پشتیبان‌گیری / بازیابی (JSON)</b>: یک فایل سبک با همهٔ داده‌ها و عکس‌های درون‌سازی‌شده؛ در هر نسخه‌ای از برنامه (حتی تک‌فایل مرورگری) قابل بازیابی است.</li>' +
        '<li><b>پشتیبان کامل (ZIP)</b> — فقط نسخهٔ پرتابل: دیتابیس + همهٔ عکس‌ها و تنظیمات در یک ZIP داخل <span dir="ltr">Data/backups</span>؛ بازیابی کامل از همان تب.</li></ul>' +
        '<p>اگر دیتابیس خراب شود، بازیابی از خط فرمان هم ممکن است: <span dir="ltr">ListGheimat.exe --restore "file.zip"</span> — پیش از بازنویسی، از دادهٔ فعلی پشتیبان نجات گرفته می‌شود.</p>'
    },
    {
      id: 'portable-data', g: 'engine', title: 'داده‌های پرتابل کجاست؟', shot: 'backup',
      kw: 'data داده پوشه ذخیره sqlite انتقال فلش جابجایی',
      body: '<p>در نسخهٔ پرتابل همهٔ اطلاعات در پوشهٔ <b>Data</b> کنار فایل اجرایی است (نه در مرورگر، نه جای دیگر):</p>' +
        '<ul><li><span dir="ltr">Data/database/list-gheimat.db</span> — پایگاه دادهٔ SQLite</li>' +
        '<li><span dir="ltr">Data/images/…</span> — عکس‌های واقعی محصولات و لوگو</li>' +
        '<li><span dir="ltr">Data/backups</span> و <span dir="ltr">Data/exports</span> — پشتیبان‌ها و خروجی‌ها</li></ul>' +
        '<p><b>انتقال به سیستم/فلش دیگر = کپی کل پوشهٔ برنامه.</b> اگر قبلاً از نسخهٔ مرورگری استفاده می‌کردید، برنامه در اولین اجرا «مهاجرت داده‌های مرورگر» را پیشنهاد می‌دهد و تا تأیید شما هیچ‌چیز حذف نمی‌شود.</p>'
    },
    {
      id: 'engine', g: 'engine', title: 'موتور محلی: اجرا، ترِی و خروج کامل',
      kw: 'موتور اجرا تری ساعت بستن قفل تک نمونه خروج',
      body: '<ul><li><b>بستن تب مرورگر، موتور را خاموش نمی‌کند</b> — موتور محلی روشن می‌ماند تا وقتی خودتان «خروج کامل» بزنید. اگر تب را در پس‌زمینه هم بگذارید (که مرورگرها کندش می‌کنند) هیچ خطری برای داده‌ها نیست.</li>' +
        '<li>در ویندوز، آیکون برنامه کنار <b>ساعت</b> می‌نشیند: کلیک چپ = باز کردن برنامه، راست‌کلیک = منوی «خروج کامل».</li>' +
        '<li>آدرس برنامه روی <b>پورت پایدار</b> (پیش‌فرض ۴۷۶۹۹) سرو می‌شود؛ اگر موتور به هر دلیلی قطع/کرش کند، ناظر آن را خودکار با همان پورت بالا می‌آورد و صفحهٔ باز دوباره وصل می‌شود — نیازی به بازکردن دوبارهٔ EXE نیست.</li>' +
        '<li>اجرای دوبارهٔ EXE هم موتور دومی نمی‌سازد؛ فقط همان برنامه را باز می‌کند (تک‌نمونه).</li>' +
        '<li>«خروج کامل» = راست‌کلیک آیکون کنار ساعت → خروج، یا از خط فرمان: <span dir="ltr">ListGheimat.exe --exit</span></li></ul>'
    },
    {
      id: 'install', g: 'engine', title: 'نصب ویندوزی: نصب، ارتقا، حذف',
      kw: 'نصب نصاب uninstall ارتقا حذف اینستالر installer آپدیت',
      body: '<p>بستهٔ <b>ListGheimat-Setup</b> (نسخهٔ نصب‌شدهٔ ویندوز ۱۰/۱۱ ۶۴بیتی):</p>' +
        '<ul><li>بدون نیاز به دسترسی مدیر نصب می‌شود؛ محل نصب: <span dir="ltr">%LOCALAPPDATA%\\ListGheimat</span> (قابل‌نوشتن، بدون دخالت Program Files).</li>' +
        '<li>میان‌بر دسکتاپ و استارت‌منو می‌سازد؛ هیچ پیش‌نیازی (Node/NET/…) نمی‌خواهد.</li>' +
        '<li><b>ارتقا</b>: نصب نسخهٔ جدید روی نسخهٔ قبلی، برنامه را جایگزین و <b>پوشهٔ Data را دست‌نخورده</b> نگه می‌دارد.</li>' +
        '<li><b>حذف</b> از «افزودن/حذف برنامه‌ها»: به‌طور پیش‌فرض <b>داده‌ها حفظ می‌شوند</b>؛ حذف کامل داده گزینه‌ای جدا با هشدار است.</li>' +
        '<li>داده‌های نسخهٔ پرتابل را می‌توانید با <span dir="ltr">ListGheimat.exe --import-data "…\\Portable\\Data"</span> به نصب تازه منتقل کنید.</li></ul>'
    },
    {
      id: 'offline-privacy', g: 'engine', title: 'آفلاین بودن و حریم خصوصی',
      kw: 'آفلاین اینترنت حریم خصوصی امنیت بدون نت',
      body: '<ul><li>این برنامه <b>هیچ اتصالی به اینترنت برقرار نمی‌کند</b> — نه ارسال داده، نه دریافت تبلیغ، نه حساب کاربری.</li>' +
        '<li>موتور محلی فقط روی ۱۲۷.۰٫۰٫۱ (لوپ‌بک همان سیستم) گوش می‌دهد و صفحه‌های دیگر نمی‌توانند به داده‌های شما دست بزنند (محافظت Host/Origin فعال است).</li>' +
        '<li>داده‌ها فقط روی دیسک خودتان (پوشهٔ Data) ذخیره می‌شوند.</li></ul>'
    },
  ];

  /* ---------- نرمال‌سازی فارسی برای جست‌وجو ---------- */
  function normFa(s) {
    return String(s || '').toLowerCase()
      .replace(/\u200c/g, ' ')            /* نیم‌فاصله → فاصله */
      .replace(/[\u064a\u0640]/g, '\u06cc') /* ي/کشیده → ی */
      .replace(/\u0643/g, '\u06a9')       /* ك → ک */
      .replace(/[\u0660-\u0669]/g, function (d) { return String(d.charCodeAt(0) - 0x0660); })
      .replace(/[\u06f0-\u06f9]/g, function (d) { return String(d.charCodeAt(0) - 0x06f0); })
      .replace(/\s+/g, ' ')
      .trim();
  }

  function searchText(t) {
    if (!t._search) t._search = normFa(t.title + ' ' + t.kw + ' ' + t.body.replace(/<[^>]+>/g, ' '));
    return t._search;
  }

  /* جست‌وجو: امتیاز = عنوان > کلیدواژه > متن؛ فقط نتایج مرتبط */
  function search(q) {
    q = normFa(q);
    if (!q) return TOPICS.slice();
    var words = q.split(' ').filter(Boolean);
    return TOPICS.map(function (t) {
      var title = normFa(t.title), kw = normFa(t.kw), text = searchText(t);
      var score = 0;
      words.forEach(function (w) {
        if (title.indexOf(w) >= 0) score += 5;
        if (kw.indexOf(w) >= 0) score += 3;
        if (text.indexOf(w) >= 0) score += 1;
      });
      return { t: t, score: score };
    }).filter(function (r) { return r.score > 0; })
      .sort(function (a, b) { return b.score - a.score; })
      .map(function (r) { return r.t; });
  }

  function topicById(id) {
    for (var i = 0; i < TOPICS.length; i++) if (TOPICS[i].id === id) return TOPICS[i];
    return null;
  }

  function relatedOf(t) {
    var ids = [];
    TOPICS.forEach(function (o) { if (o.g === t.g && o.id !== t.id) ids.push(o.id); });
    return ids.slice(0, 4);
  }

  /* ---------- رندر ---------- */
  function esc(s) {
    return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  }

  function listHtml(results, activeId) {
    var html = '';
    GROUPS.forEach(function (gr) {
      var items = results.filter(function (t) { return t.g === gr.id; });
      if (!items.length) return;
      html += '<div class="hp-group">' + esc(gr.title) + '</div>';
      items.forEach(function (t) {
        html += '<button type="button" class="hp-item' + (t.id === activeId ? ' active' : '') + '" data-topic="' + t.id + '">' +
          (SHOTS[t.shot] ? '<img class="hp-item-thumb" src="' + SHOTS[t.shot] + '" alt="">' : '') +
          '<span>' + esc(t.title) + '</span></button>';
      });
    });
    if (!html) html = '<div class="hp-empty">موضوعی پیدا نشد — عبارت دیگری امتحان کنید.</div>';
    return html;
  }

  function contentHtml(t) {
    var rel = relatedOf(t);
    var relHtml = rel.length
      ? '<div class="hp-related"><span>موضوع‌های مرتبط:</span> ' +
        rel.map(function (id) {
          var o = topicById(id);
          return '<button type="button" class="hp-link" data-topic="' + o.id + '">' + esc(o.title) + '</button>';
        }).join(' ') + '</div>'
      : '';
    return '<h3 class="hp-title">' + esc(t.title) + '</h3>' +
      (SHOTS[t.shot] ? '<img class="hp-shot" src="' + SHOTS[t.shot] + '" alt="نمای واقعی برنامه">' : '') +
      '<div class="hp-body">' + t.body + '</div>' + relHtml;
  }

  var currentTopic = 'start';
  var lastResults = TOPICS.slice();

  function renderList() {
    var list = document.getElementById('helpList');
    if (list) list.innerHTML = listHtml(lastResults, currentTopic);
  }
  function renderContent() {
    var t = topicById(currentTopic) || TOPICS[0];
    var el = document.getElementById('helpContent');
    if (el) {
      el.innerHTML = contentHtml(t);
      el.scrollTop = 0;
    }
  }

  function open(id) {
    var t = topicById(id);
    currentTopic = t ? t.id : 'start';
    document.getElementById('helpSearch').value = '';
    lastResults = TOPICS.slice();
    renderList();
    renderContent();
    var back = document.getElementById('helpBack');
    if (back) back.classList.add('open');
    var inp = document.getElementById('helpSearch');
    if (inp) inp.focus();
  }

  /* راهنمای زمینه‌ای: ؟ کنار امکانات */
  function openContextual(id) {
    open(id);
    var back = document.getElementById('helpBack');
    if (back && !back.classList.contains('open')) back.classList.add('open');
  }

  function onSearchInput() {
    var q = this.value || '';
    lastResults = search(q);
    currentTopic = lastResults.length ? lastResults[0].id : currentTopic;
    renderList();
    renderContent();
  }

  /* ---------- Onboarding (آموزش اولین اجرا) ---------- */
  var OB_STEPS = [
    {
      title: 'خوش آمدید 👋',
      body: 'لیست قیمت‌ساز، برنامهٔ آفلاین ساخت لیست قیمت است — بدون اینترنت، بدون حساب کاربری. این آموزش ۵ قدمی را می‌توانید همین حالا رد کنید و بعداً از «مرکز راهنما» دوباره ببینید.'
    },
    {
      title: '۱) شرکت و دسته‌ها',
      body: 'در تب «شرکت و تنظیمات» نام، لوگو و تماس‌های خود را وارد کنید و واحد پول (تومان/ریال/دلار/یورو) را انتخاب کنید. در تب «دسته‌بندی‌ها» دسته‌های محصولات را بسازید.'
    },
    {
      title: '۲) محصولات',
      body: 'در تب «محصولات» کالاهای خود را با عکس، قیمت، تخفیف، برند، گارانتی و موجودی اضافه کنید. همه‌چیز خودکار ذخیره می‌شود.'
    },
    {
      title: '۳) طراحی با پیش‌نمایش زنده',
      body: 'در تب «پیش‌نمایش و خروجی» یکی از ۱۳ تم تصویری را انتخاب کنید (تم فصل جاری پیشنهاد می‌شود). قالب‌بندی (A4/موبایل 9:19.5) و چیدمان (جدولی/کارتی/مجله‌ای) را تعیین کنید و با پنل کناری، استودیوی تم را همان‌جا کنار پیش‌نمایش تنظیم کنید.'
    },
    {
      title: '۴) خروجی و پشتیبان',
      body: 'PDF، PNG، ZIP تصاویر، Excel، PowerPoint یا چاپ — پیش‌نمایش دقیقاً همان خروجی است. برای اطمینان، از «پشتیبان‌گیری» استفاده کنید. در نسخهٔ پرتابر، موتور محلی با آیکون کنار ساعت فعال می‌ماند و بستن مرورگر چیزی را از بین نمی‌برد.'
    },
  ];

  function renderOnboard(step) {
    var s = OB_STEPS[step];
    var back = document.getElementById('onboardBack');
    if (!back || !s) { closeOnboard(); return; }
    back.classList.add('open');
    var dots = OB_STEPS.map(function (_, i) {
      return '<span class="ob-dot' + (i === step ? ' on' : '') + (i < step ? ' done' : '') + '"></span>';
    }).join('');
    document.getElementById('obTitle').textContent = s.title;
    document.getElementById('obBody').textContent = s.body;
    document.getElementById('obDots').innerHTML = dots;
    document.getElementById('obPrev').hidden = step === 0;
    document.getElementById('obNext').textContent = (step === OB_STEPS.length - 1) ? 'شروع می‌کنم' : 'بعدی';
    back.dataset.step = String(step);
  }

  function closeOnboard() {
    markOnboarded();
    var back = document.getElementById('onboardBack');
    if (back) back.classList.remove('open');
  }

  function showOnboarding() { renderOnboard(0); }
  function onboardingSeen() { return onboarded(); }

  /* ---------- نصب/نمایش مرکز راهنما ---------- */
  function mount() {
    var back = document.getElementById('helpBack');
    if (!back) return;

    /* ساختار مرکز راهنما داخل مودال */
    var head = back.querySelector('.modal-head');
    if (head && !document.getElementById('helpSearch')) {
      head.innerHTML = '<h3 class="m-title">مرکز راهنما</h3>' +
        '<div class="hp-search"><input type="text" id="helpSearch" placeholder="جست‌وجو در راهنما… (مثلاً: پشتیبان، تم، PDF)">' +
        '<button type="button" class="hp-replay" id="obReplay" title="نمایش آموزش اولین اجرا">آموزش اولین اجرا</button></div>' +
        '<button class="btn-icon x" id="helpClose">' + (typeof icon === 'function' ? icon('x', 14) : '×') + '</button>';
    }

    var bodyEl = back.querySelector('.modal-body');
    if (bodyEl && !document.getElementById('helpList')) {
      bodyEl.innerHTML = '<div class="hp-wrap">' +
        '<div class="hp-side" id="helpList"></div>' +
        '<div class="hp-main" id="helpContent"></div>' +
        '</div>';
    }

    currentTopic = 'start';
    lastResults = TOPICS.slice();
    renderList();
    renderContent();

    var btnOpen = document.getElementById('btnHelp');
    if (btnOpen) btnOpen.addEventListener('click', function () { open('start'); });
    var btnClose = document.getElementById('helpClose');
    if (btnClose) btnClose.addEventListener('click', function () { back.classList.remove('open'); });
    back.addEventListener('click', function (e) { if (e.target === back) back.classList.remove('open'); });

    var search = document.getElementById('helpSearch');
    if (search) search.addEventListener('input', onSearchInput);

    /* کلیک‌های موضوع/لینک مرتبط (delegate) */
    bodyEl.addEventListener('click', function (e) {
      var b = e.target.closest ? e.target.closest('[data-topic]') : null;
      if (b) { currentTopic = b.dataset.topic; renderList(); renderContent(); }
    });

    /* راهنمای زمینه‌ای — دکمه‌های «؟» */
    document.addEventListener('click', function (e) {
      var c = e.target.closest ? e.target.closest('.ctx-help') : null;
      if (c && c.dataset.help) { e.preventDefault(); e.stopPropagation(); openContextual(c.dataset.help); }
    });

    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape' && back.classList.contains('open')) back.classList.remove('open');
    });

    var replay = document.getElementById('obReplay');
    if (replay) replay.addEventListener('click', function () {
      back.classList.remove('open');
      showOnboarding();
    });

    /* Onboarding: فقط اولین اجرا */
    var obBack = document.getElementById('onboardBack');
    if (obBack && !obBack.dataset.bound) {
      obBack.dataset.bound = '1';
      obBack.addEventListener('click', function (e) {
        var step = parseInt(this.dataset.step || '0', 10);
        if (e.target.closest && e.target.closest('#obNext')) {
          if (step >= OB_STEPS.length - 1) closeOnboard();
          else renderOnboard(step + 1);
        } else if (e.target.closest && e.target.closest('#obPrev')) {
          renderOnboard(Math.max(0, step - 1));
        } else if ((e.target.closest && e.target.closest('#obSkip')) || e.target === this) {
          closeOnboard();
        }
      });
    }
    /* Onboarding: فقط اولین اجرا — مگر با پرچم URL برای اتوماسیون/تست (?no-onboarding) */
    var noOnboard = false;
    try { noOnboard = /[?&]no-onboarding/.test(g.location.search || ''); } catch (e) { }
    if (!onboarded() && !noOnboard) showOnboarding();
  }

  return {
    mount: mount,
    open: open,
    openContextual: openContextual,
    search: search,
    showOnboarding: showOnboarding,
    onboardingSeen: onboardingSeen,
    topicById: topicById,
    topics: TOPICS,
    groups: GROUPS,
    stepCount: OB_STEPS.length,
  };
})(typeof window !== 'undefined' ? window : globalThis);
