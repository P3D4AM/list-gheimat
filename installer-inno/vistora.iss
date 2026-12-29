; vistora.iss — VISTORA-Setup (نصاب رسمی و عمومی محصول — Inno Setup)
; ============================================================================
; معماری (VISTORA-PLAN.md §۴ و §۵ + الحاقیه‌های 2.1.1):
;
;   %LOCALAPPDATA%\VISTORA\            ← {app} = ریشهٔ نصب (انتخابی کاربر)
;       VISTORA\VISTORA.exe            ← فایل‌های برنامه (هرگز Data داخلش نیست)
;       VISTORA\install.marker         ← قرارداد مسیر Data موتور (../Data)
;       VISTORA\VISTORA.exe.previous   ← نسخهٔ پشتیبان EXE قبلی هنگام ارتقا
;       Data\                          ← دادهٔ کاربر — در لاگ نصب «ثبت نمی‌شود»
;       unins000.exe
;   %LOCALAPPDATA%\VISTORA-Backups\    ← پشتیبان ایمنی ارتقا (DB+تنظیمات؛
;                                         فقط ۲ نسخهٔ آخر نگه داشته می‌شود)
;
;   • per-user (بدون Administrator)؛ سرویس/فایروال فقط هنگام استفاده،
;     از داخل برنامه و فقط همان عملیات با UAC.
;
;   • (2.1.1 الحاقیه A) تشخیص چهار حالت نصب از رجیستری Uninstall معتبر
;     (AppId ثابت + InstallLocation + DisplayVersion):
;         Fresh  → نصب عادی
;         Upgrade→ نسخه‌ها نمایش داده می‌شود؛ مسیر قبلی حفظ؛ Data محفوظ
;         Repair → اجرای مجدد همان نسخه؛ بازسازی فایل‌های برنامه
;         Downgrade → رد صریح (مگر /ALLOWDOWNGRADE اضطراری + پشتیبان + تأیید)
;
;   • (2.1.1 الحاقیه B) پیش از هر عملیات نصب/ارتقا/تعمیر:
;         ۱) شناسایی سرویس ویندوز VISTORA از رجیستری + اعتبارسنجی ImagePath
;            (متعلق به همین نصب؛ نام تنها کافی نیست)
;         ۲) توقف کنترل‌شده از طریق Service Control Manager + انتظار STOPPED
;         ۳) توقف موتور standalone با پروتکل تمیز --exit
;         ۴) اثبات آزادشدن قفل فایل: تغییرنام EXE قدیمی (retry با مهلت)
;         ۵) اگر چیزی متوقف نشد → نصب شروع نمی‌شود (بدون Kill کورکورانه)
;         ۶) پس از نصب: سرویس فقط اگر قبل نصب فعال بود راه‌اندازی می‌شود؛
;            Startup Type هیچ‌وقت تغییر نمی‌کند (سرویس بازسازی نمی‌شود)
;         ۷) شکست راه‌اندازی مجدد = گزارش صریح، جدا از موفقیت نصب
;
;   • ارتقا: فایل‌های اجرایی/کتابخانه‌ها عوض می‌شوند؛ Data هرگز لمس
;     نمی‌شود؛ پشتیبان ایمن DB+تنظیمات پیش از عملیات.
;   • Rollback: EXE قبلی قابل بازیابی؛ شکست صحت‌سنجی = بازگرداندن خودکار.
;   • حذف: پیش‌فرض = حفظ Data؛ حذف کامل داده فقط با انتخاب صریح و تأیید دوم.
;   • مهاجرت نصب قدیمی ListGheimat (v1.5–v1.7): توقف موتور قدیم ← کپی
;     Data (robocopy) ← صحت‌سنجی با EXE جدید (--verify-data) ← فقط پس از
;     تأیید، حذف کامل نصب قدیمی با Uninstall.exe خودش.
;   • Silent: /VERYSILENT /SUPPRESSMSGBOXES /NORESTART  (تست واقعی در CI)
;
; Build: tools/build_inno.sh (لینوکس/CI — ISCC لازم است)
; ============================================================================
; ⚠️ این فایل باید UTF-8 با BOM ذخیره بماند (Inno برای متن فارسی لازم است).

; نسخه — از خط فرمان ISCC /DVistoraVer=x.y.z قابل تزریق است (tools/build_inno.sh)
#ifndef VistoraVer
#define VistoraVer "2.0.0"
#endif
#define VistoraAppId "{8A3F5E21-9C47-4B6A-8E2D-1F0A5C93B7D4}"
; در بخش Setup آکولاد دوتایی یعنی آکولاد واقعی؛ در Code مقدار تک‌آکولادی لازم است
#define VistoraAppIdEscaped "{{8A3F5E21-9C47-4B6A-8E2D-1F0A5C93B7D4}"

[Setup]
AppId={#VistoraAppIdEscaped}
AppName=VISTORA
AppVersion={#VistoraVer}
AppVerName=VISTORA {#VistoraVer} — استودیوی محصول و کاتالوگ
AppPublisher=P3D4AM — VISTORA
AppPublisherURL=https://github.com/P3D4AM/list-gheimat
AppSupportURL=https://github.com/P3D4AM/list-gheimat/issues
AppUpdatesURL=https://github.com/P3D4AM/list-gheimat/releases
AppComments=ویستورا — استودیوی محصول و کاتالوگ (Product & Catalog Studio)
AppContact=P3D4AM (github.com/P3D4AM/list-gheimat)
DefaultDirName={localappdata}\VISTORA
DefaultGroupName=VISTORA
PrivilegesRequired=lowest
ArchitecturesAllowed=x64
ArchitecturesInstallIn64BitMode=x64
MinVersion=10.0
; ویزارد کامل: خوش‌آمد + صفحهٔ پایان (در WizardStyle=modern پیش‌فرض پنهان‌اند)
WizardStyle=modern
DisableWelcomePage=no
DisableFinishedPage=no
SetupIconFile=..\assets\brand\vistora.ico
UninstallDisplayName=VISTORA
UninstallDisplayIcon={app}\VISTORA\VISTORA.exe
VersionInfoVersion={#VistoraVer}.0
VersionInfoProductTextVersion={#VistoraVer}
VersionInfoDescription=VISTORA Setup — استودیوی محصول و کاتالوگ
VersionInfoProductName=VISTORA
LicenseFile=license-fa.txt
Compression=lzma2/max
SolidCompression=yes
; توقف/راه‌اندازی برنامهٔ در حال اجرا را خودمان (تمیز، با پروتکل موتور و SCM)
; انجام می‌دهیم — نه با Restart Manager
CloseApplications=no
RestartApplications=no
OutputDir=..\dist
OutputBaseFilename=VISTORA-Setup-win64-v{#VistoraVer}

[Tasks]
; §۱۱: میان‌برها به‌طور پیش‌فرض روشن‌اند (بدون flag غیرفعال‌سازی)
Name: "desktopicon"; Description: "میان‌بر دسکتاپ (توصیه‌شده)"; GroupDescription: "میان‌برهای اضافه:"
Name: "startmenuicon"; Description: "میان‌بر منوی استارت"; GroupDescription: "میان‌برهای اضافه:"
Name: "installservice"; Description: "نصب Windows Service (اجرای خودکار با روشن‌شدن سرور — توصیه‌شده)"; GroupDescription: "سرور:"
Name: "firewallrule"; Description: "اجازه‌ی دسترسی شبکه‌ی خصوصی برای پورت 47700 (فایروال ویندوز)"; GroupDescription: "سرور:"

[Files]
; پیلود از Build پر می‌شود (tools/build_inno.sh / CI): payload\VISTORA.exe
Source: "payload\VISTORA.exe"; DestDir: "{app}\VISTORA"; Flags: ignoreversion; BeforeInstall: UpdateInstallLog
Source: "payload\README.txt"; DestDir: "{app}\VISTORA"; Flags: ignoreversion
Source: "install.marker"; DestDir: "{app}\VISTORA"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\VISTORA\ویستورا VISTORA"; Filename: "{app}\VISTORA\VISTORA.exe"; WorkingDir: "{app}\VISTORA"; Parameters: "--open-ui --data ""{app}\Data"""; IconFilename: "{app}\VISTORA\VISTORA.exe"; Tasks: startmenuicon
Name: "{autodesktop}\ویستورا VISTORA"; Filename: "{app}\VISTORA\VISTORA.exe"; WorkingDir: "{app}\VISTORA"; Parameters: "--open-ui --data ""{app}\Data"""; IconFilename: "{app}\VISTORA\VISTORA.exe"; Tasks: desktopicon

[Run]
; اجرای برنامه پس از نصب (گزینهٔ تیک‌دار صفحهٔ پایان؛ در Silent رد می‌شود)
Filename: "{app}\VISTORA\VISTORA.exe"; WorkingDir: "{app}\VISTORA"; Parameters: "--open-ui --data ""{app}\Data"""; Description: "بازکردن ویستورا در مرورگر"; Flags: postinstall nowait skipifsilent

[UninstallDelete]
; فایل پشتیبان Rollback نصبِ ناتمام قبلی — فایل برنامه است (نه دادهٔ کاربر)
Type: files; Name: "{app}\VISTORA\VISTORA.exe.previous"

[Languages]
Name: "en"; MessagesFile: "compiler:Default.isl"

[Messages]
; فارس‌سازی صفحات کلیدی ویزارد (بقیهٔ متن‌های فرعی انگلیسی استاندارد Inno می‌مانند)
WelcomeLabel1=به نصب ویستورا خوش آمدید
WelcomeLabel2=این نصب‌کننده، [name/ver] را روی رایانهٔ شما نصب می‌کند.%n%nاگر نسخهٔ قبلی در حال اجراست، نصب‌کننده خودش آن را تمیز متوقف می‌کند؛ لازم نیست چیزی را ببندید.
SelectDirDesc=نصب در کدام پوشه انجام شود؟
SelectDirLabel3=نصب [name] در پوشهٔ زیر انجام می‌شود:
SelectDirBrowseLabel=برای ادامه «بعدی» را بزنید، یا برای انتخاب پوشهٔ دیگری «مرور…» را بزنید.
DiskSpaceMBLabel=فضای لازم: دست‌کم [mb/2] مگابایت
WizardReady=آمادهٔ نصب
ReadyLabel1=نصب‌کننده آمادهٔ نصب VISTORA روی رایانهٔ شماست.
ReadyLabel2b=برای شروع نصب، «نصب» را بزنید.
InstallingLabel=لطفاً تا پایان نصب VISTORA صبر کنید.
FinishedHeadingLabel=نصب VISTORA کامل شد
FinishedLabelNoIcons=VISTORA روی رایانهٔ شما نصب شد.%n%nمیان‌بر روی دسکتاپ و منوی استارت ساخته شده است — همین حالا می‌توانید برنامه را اجرا کنید.
FinishedLabel=VISTORA روی رایانهٔ شما نصب شد.%n%nمیان‌بر روی دسکتاپ و منوی استارت ساخته شده است — همین حالا می‌توانید برنامه را اجرا کنید.
ClickFinish=برای بستن نصب‌کننده «پایان» را بزنید.
ExitSetupTitle=خروج از نصب
ExitSetupMessage=نصب هنوز کامل نشده است. اگر الان خارج شوید، برنامه نصب نمی‌شود.%n%nخروج از نصب؟
WizardLicense=شرایط استفاده
WizardSelectDir=پوشهٔ نصب
WizardSelectTasks=گزینه‌های نصب
SelectTasksDesc=کدام میان‌برها ساخته شوند؟
SelectTasksLabel2=گزینه‌های دلخواه (پیش‌فرض هر دو روشن است):
ButtonNext=&بعدی >
ButtonInstall=&نصب
ButtonFinish=&پایان
ButtonCancel=لغو
ButtonBack=< &قبلی
ButtonBrowse=&مرور…
StatusClosingApplications=
StatusCreateDirs=ساخت پوشه‌ها…
StatusCreateFiles=کپی فایل‌های برنامه…
StatusUninstalling=در حال حذف…
; حذف‌کننده
UninstallAppTitle=حذف VISTORA

[Code]
const
  LegacyUninstallKey = 'Software\Microsoft\Windows\CurrentVersion\Uninstall\ListGheimat';
  VistoraUninstallKey = 'Software\Microsoft\Windows\CurrentVersion\Uninstall\{#VistoraAppId}_is1';
  SvcRegKey = 'SYSTEM\CurrentControlSet\Services\VISTORA';
  SvcName = 'VISTORA';
  // مهلت‌ها — الحاقیه B: توقف کنترل‌شده با مهلت و تلاش مجدد
  // (پاسکالِ Inno تابع زمان ندارد؛ مهلت با شمار گام و Sleep ساخته می‌شود)
  SvcStopPolls = 43;   // ۴۳ × ۰٫۷s ≈ ۳۰ ثانیه انتظار توقف سرویس
  LockTries = 10;      // ۱۰ × ۱٫۵s = ۱۵ ثانیه برای آزادشدن قفل فایل
  // (2.1.2 PHASE 1) Helper Elevated — مهلت انتظار نتیجه از پروتکل elevops
  HelperResultPolls = 170;  // ۱۷۰ × ۰٫۷s ≈ ۱۲۰ ثانیه انتظار نتیجهٔ Helper
  SE_ERR_ACCESSDENIED = 5;  // ShellExecuteW: رد پنجرهٔ UAC (یا دسترسی رد شده)

var
  LegacyRoot: String;        // ریشهٔ نصب قدیمی v1.x ('' = موجود نیست)
  PrevVistoraRoot: String;   // ریشهٔ نصب قبلی VISTORA در مسیر دیگر
  CopiedLegacyData: Boolean;  // در «این اجرا» کپی Data قدیم انجام و تأیید شد
  CopiedPrevData: Boolean;    // در «این اجرا» کپی Data نصب قبلی شد
  // (2.1.1 الحاقیه A) وضعیت نصب قبلی
  PrevDetected: Boolean;      // نصب قبلی از رجیستری تشخیص شد؟
  PrevVersion: String;       // نسخهٔ نصب‌شدهٔ فعلی
  InstallKind: String;       // 'fresh' | 'upgrade' | 'repair' | 'downgrade'
  // (2.1.1 الحاقیه B) چرخهٔ حیات سرویس
  SvcOurs: Boolean;          // سرویس VISTORAِ همین نصب وجود دارد
  SvcWasRunning: Boolean;    // قبل از نصب فعال بود؟
  // (۳.۰.۱) نصب ۳.۰.۰ ImagePath سرویس را به Helper موقت ({tmp}) اشاره داده بود؛
  // این سرویس مال همین نصب است (–data یکی است) ولی EXE بیرون از ریشهٔ نصب است
  // و Helperهای توقف/راه‌اندازی مالکیت را رد می‌کنند → باید بازثبت شود.
  SvcBrokenPath: Boolean;
  // (2.1.2 PHASE 1) وضعیت سرویس + UAC
  SvcStartTypeSaved: String;   // نوع شروع سرویس پیش از نصب — هرگز تغییر نمی‌کنیم؛ فقط ثبت
  SvcStopUacCancelled: Boolean; // کاربر پنجرهٔ UACِ توقف سرویس را لغو کرد
  SvcHelperExeOverride: String; // در حالت حذف‌کننده: EXE نصب‌شده (آرشیو نصب در دسترس نیست)
  // (2.1.1) پشتیبان/Rollback
  ExeBackupPath: String;     // EXE قبلی که با تغییرنام کنار گذاشتیم
  DataBackupDir: String;     // پشتیبان ایمن DB+تنظیمات همین ارتقا
  InstallSucceeded: Boolean; // پرچم پایان موفق (برای Rollback در شکست)
  LogLines: TStringList;     // لاگ گام‌ها → انتهای لاگ Inno

{ ---------- کمکی‌ها ---------- }

procedure LogStep(msg: String);
begin
  Log('VISTORA: ' + msg);
  if LogLines <> nil then LogLines.Add(msg);
end;

function AppDataRoot(): String;
begin
  Result := ExpandConstant('{app}\Data');
end;

function HasRealData(root: String): Boolean;
begin
  Result := FileExists(AddBackslash(root) + 'Data\database\list-gheimat.db');
end;

var
  ExecSeq: Integer;  // نام یکتا برای فایل‌های موقت خروجی

{ اجرای فرمان و گرفتن خروجی (از طریق فایل موقت — Exec خروجی نمی‌گیرد) }
function ExecCapture(prog, args: String; var outp: String): Boolean;
var
  tmp: String;
  rc, i: Integer;
  lines: TArrayOfString;
begin
  ExecSeq := ExecSeq + 1;
  tmp := ExpandConstant('{tmp}') + '\vistora-exec-' + IntToStr(ExecSeq) + '.txt';
  Result := False;
  if not Exec(ExpandConstant('{cmd}'), '/C ' + AddQuotes(prog) + ' ' + args + ' > "' + tmp + '" 2>&1',
    '', SW_HIDE, ewWaitUntilTerminated, rc) then
    Exit;
  if rc <> 0 then
    Exit;
  { خواندن خروجی با LoadStringsFromFile (امضای پایدار بین نسخه‌های Inno) }
  outp := '';
  if LoadStringsFromFile(tmp, lines) then begin
    for i := 0 to GetArrayLength(lines) - 1 do
      outp := outp + lines[i] + #13#10;
    Result := True;
  end;
  DeleteFile(tmp);
end;

{ اجرای ساده بدون خروجی }
function RunHidden(prog, args: String; wait: Boolean): Boolean;
var
  rc: Integer;
  flags: TExecWait;
begin
  if wait then flags := ewWaitUntilTerminated else flags := ewNoWait;
  Result := Exec(prog, args, '', SW_HIDE, flags, rc);
  if Result and wait then Result := (rc = 0);
end;

{ شمارش یک نویسه در رشته }
function CountChar(s: String; ch: Char): Integer;
var
  i: Integer;
begin
  Result := 0;
  for i := 1 to Length(s) do
    if s[i] = ch then Result := Result + 1;
end;

{ مقدار عددی بخش idx (۱-مبنا) از رشتهٔ نسخهٔ نقطه‌دار }
function VersionPart(s: String; idx: Integer): Integer;
var
  p, i: Integer;
begin
  Result := 0;
  for i := 1 to idx - 1 do begin
    p := Pos('.', s);
    if p <= 0 then exit;
    s := Copy(s, p + 1, Length(s) - p);
  end;
  p := Pos('.', s);
  if p > 0 then s := Copy(s, 1, p - 1);
  Result := StrToIntDef(s, 0);
end;

{ مقایسهٔ نسخهٔ سه‌بخشی: -1/0/1 (بخش‌های فراتر نادیده گرفته می‌شوند) }
function CompareVersions(a, b: String): Integer;
var
  i, va, vb: Integer;
begin
  Result := 0;
  { فقط بخش اصلی نسخه (پیش از تیره) }
  if Pos('-', a) > 0 then a := Copy(a, 1, Pos('-', a) - 1);
  if Pos('-', b) > 0 then b := Copy(b, 1, Pos('-', b) - 1);
  { تضمین سه بخش: x.y.z }
  while CountChar(a, '.') < 2 do a := a + '.0';
  while CountChar(b, '.') < 2 do b := b + '.0';
  for i := 1 to 3 do begin
    va := VersionPart(a, i); vb := VersionPart(b, i);
    if va < vb then begin Result := -1; exit; end;
    if va > vb then begin Result := 1; exit; end;
  end;
end;

{ پارامتر بولی خط فرمان؟ (مثل /ALLOWDOWNGRADE) }
function HasParam(name: String): Boolean;
var
  i: Integer;
begin
  Result := False;
  for i := 1 to ParamCount do
    if Lowercase(ParamStr(i)) = '/' + Lowercase(name) then Result := True;
end;

{ آیا Installer Silent اجرا شده است؟ (/SILENT یا /VERYSILENT) — بدون وابستگی
  به نسخهٔ Inno؛ پیام‌های تعاملی در Silent نمایش داده نمی‌شوند }
function SetupIsSilent(): Boolean;
begin
  Result := HasParam('SILENT') or HasParam('VERYSILENT');
end;

{ توقف تمیز موتور روی یک ریشهٔ Data (پروتکل --exit موتور؛ سریع برمی‌گردد) }
procedure StopEngineOn(exe, dataRoot: String);
var
  rc: Integer;
begin
  if (exe = '') or (not FileExists(exe)) or (not DirExists(dataRoot)) then
    Exit;
  Exec(AddQuotes(exe), '--exit --data "' + dataRoot + '"', ExtractFilePath(exe),
    SW_HIDE, ewWaitUntilTerminated, rc);
  Sleep(2500); // مهلت خاموشی واقعی (supervisor + مرورگر جدا است)
end;

{ کپی کامل درخت با robocopy — خروجی True فقط اگر موفق (کد < ۸) }
function RobocopyTree(src, dst: String): Boolean;
var
  rc: Integer;
begin
  ForceDirectories(dst);
  Result := Exec('robocopy.exe',
    AddQuotes(src) + ' ' + AddQuotes(dst) + ' /E /COPY:DAT /DCOPY:DAT /R:2 /W:1 /NFL /NDL /NJH /NJS /NP',
    '', SW_HIDE, ewWaitUntilTerminated, rc) and (rc < 8);
end;

procedure UpdateInstallLog();
begin
  // لاگ واقعی گام‌ها در LogStep انجام می‌شود (خط لاگ Inno)
end;

{ ریشهٔ نصب قدیمی: اول رجیستری v1.x، بعد مسیر پیش‌فرض }
function DetectLegacyRoot(): String;
var
  s: String;
begin
  Result := '';
  if RegQueryStringValue(HKCU, LegacyUninstallKey, 'InstallLocation', s) and
     DirExists(s) then
    Result := RemoveBackslash(s);
  if Result = '' then
    if DirExists(ExpandConstant('{localappdata}') + '\ListGheimat\Data') then
      Result := ExpandConstant('{localappdata}') + '\ListGheimat';
end;

{ ---------- (2.1.1 الحاقیه A) تشخیص وضعیت نصب از رجیستری معتبر ---------- }

procedure DetectInstallState();
var
  loc, ver: String;
begin
  PrevDetected := False;
  PrevVersion := '';
  InstallKind := 'fresh';
  loc := ''; ver := '';
  if RegQueryStringValue(HKCU, VistoraUninstallKey, 'InstallLocation', loc) then
    loc := RemoveBackslash(loc)
  else
    loc := '';
  RegQueryStringValue(HKCU, VistoraUninstallKey, 'DisplayVersion', ver);
  { معتبربودن: مسیر ثبت‌شده باید ردپای واقعی برنامه را داشته باشد.
    (2.1.2 PHASE 2) «ردپا» = EXE یا پشتیبان Rollback (.previous) یا ژورنال
    ارتقای ناتمام (نام فایل = UpgradeStateFileName / engine/upgrade_state.go) —
    ارتقای ناتمامِ کرش‌شده نیز همان «ارتقا» است، نه نصب پاک (پشتیبان/ماشین
    حالت باید فعال بمانند). بدون هیچ ردپا = Fresh با هشدار در لاگ. }
  if (loc <> '') and DirExists(loc) and
     (FileExists(AddBackslash(loc) + 'VISTORA\VISTORA.exe') or
      FileExists(AddBackslash(loc) + 'VISTORA\VISTORA.exe.previous') or
      FileExists(AddBackslash(loc) + 'VISTORA\upgrade-state.txt')) then begin
    PrevDetected := True;
    PrevVersion := ver;
    if CompareVersions(ver, '{#VistoraVer}') < 0 then
      InstallKind := 'upgrade'
    else if CompareVersions(ver, '{#VistoraVer}') = 0 then
      InstallKind := 'repair'
    else
      InstallKind := 'downgrade';
  end else begin
    if loc <> '' then
      LogStep('نصب قبلی ثبت‌شده در «' + loc + '» معتبر نیست (فایل اجرایی نیست) — نصب پاک/تعمیر انجام می‌شود')
    else
      LogStep('نصب قبلی یافت نشد — حالت نصب پاک');
    { توجه: ثابت مسیر نصب در InitializeSetup هنوز تعیین نشده و ExpandConstant
      آن خطا می‌دهد؛ تشخیص فقط بر مبنای رجیستری معتبر است (همین منبع ویندوز است). }
  end;
end;

{ ---------- (2.1.1 الحاقیه B) چرخهٔ حیات سرویس ویندوز ---------- }

{ وضعیت جاری سرویس از خروجی sc query (STATE خط) }
function ServiceStateIs(stateWord: String): Boolean;
var
  outp: String;
begin
  Result := False;
  if ExecCapture('sc.exe', 'query ' + SvcName, outp) then
    Result := Pos(' ' + stateWord, outp) > 0;
end;

{ ---------- (2.1.2 PHASE 1) UAC کنترل‌شده — Helper = خودِ EXE محصول ---------- }

{ اجرای برنامه با فعل runas (پنجرهٔ واقعی UAC). خروجی‌های <= ۳۲ خطا هستند؛
  مقدار ۵ (SE_ERR_ACCESSDENIED) = رد پنجرهٔ UAC توسط کاربر.
  (پاسکال Inno امضای پایدار: HWND/رشته‌ها را خودش تبدیل می‌کند) }
function ShellExecuteWForElev(hwnd: Longint; lpOperation: String; lpFile: String;
  lpParameters: String; lpDirectory: String; nShowCmd: Integer): Longint;
  external 'ShellExecuteW@shell32.dll stdcall';

{ آیا فرایند نصاب از قبل Elevated است؟ («net session» فقط در زمینهٔ Elevated
  موفق است؛ بدون هیچ عارضه‌ای سطح دسترسی را می‌سنجد — تشخیص سطح دسترسی) }
function SetupIsElevated(): Boolean;
var
  outp: String;
begin
  Result := ExecCapture('net.exe', 'session', outp);
end;

{ نوع شروع سرویس از رجیستری (مستقل از زبان ویندوز: reg.exe مقدار عددی
  می‌دهد) — فقط برای ثبت در گزارش؛ نصاب هرگز StartType را تغییر نمی‌دهد }
function ServiceStartTypeFromReg(): String;
var
  outp, v: String;
  p: Integer;
begin
  Result := '';
  if not ExecCapture('reg.exe',
    'query HKLM\SYSTEM\CurrentControlSet\Services\' + SvcName + ' /v Start', outp) then
    Exit;
  p := Pos('0x', outp);
  if p <= 0 then Exit;
  v := Copy(outp, p, 3);
  if v = '0x2' then Result := 'auto'
  else if v = '0x3' then Result := 'manual'
  else if v = '0x4' then Result := 'disabled'
  else if v = '0x1' then Result := 'system'
  else if v = '0x0' then Result := 'boot';
end;

{ اجرای Helper Elevated (خودِ EXE محصول — پیلود نسخهٔ جدید، استخراج‌شده در
  پوشهٔ موقت نصب) و خواندن نتیجه از پروتکل elevops موتور (نوشتن اتمیک در
  <Data>\settings\elevops\<id>.result.json). قرارداد Helper:
  «فقط مدیریت سرویس، نه فرمان دلخواه» + اعتبارسنجی ImagePath داخل خود موتور.
  خروجی:
    ''                    موفق (راستی‌آزمایی داخل Helper انجام شده)
    'UAC_CANCELLED'       کاربر پنجرهٔ UAC را لغو کرد
    'HELPER_TIMEOUT'      نتیجه در مهلت نرسید
    'HELPER_FAILED: …'    خطای عملیات (پیام موتور)
    'HELPER_LAUNCH_FAILED_n'  اجرای Helper ممکن نشد
    'HELPER_EXTRACT_FAILED'   استخراج پیلود به پوشهٔ موقت شکست خورد }
{ (۳.۰) Helper Elevated فایروال: --firewall-op add/remove --fw-port <p> —
  همان قرارداد فایل نتیجهٔ elevops؛ خروجی '' یعنی موفقیت. }
function RunElevatedFirewallOp(action: String; port: Integer): String;
var
  h: Longint;
  opID, resFile, body, norm: String;
  tries, i: Integer;
  lines: TArrayOfString;
begin
  Result := '';
  ExecSeq := ExecSeq + 1;
  opID := 'fw-' + Copy(GetMD5OfString(ParamStr(0) + '#' + action + '#' + IntToStr(ExecSeq)), 1, 12);
  resFile := ExpandConstant('{app}\VISTORA\Data\settings\elevops\') + opID + '.result.json';
  DeleteFile(resFile);
  LogStep('Helper Elevated: --firewall-op ' + action + ' port=' + IntToStr(port) + ' [id=' + opID + ']');
  h := ShellExecuteWForElev(0, 'runas', ExpandConstant('{app}\VISTORA\VISTORA.exe'),
    '--firewall-op ' + action + ' --fw-port ' + IntToStr(port) + ' --data "' +
    ExpandConstant('{app}\Data') + '" --op-id ' + opID,
    ExpandConstant('{app}\VISTORA'), SW_HIDE);
  if h <= 32 then begin
    if h = SE_ERR_ACCESSDENIED then
      Result := 'UAC_CANCELLED'
    else
      Result := 'HELPER_LAUNCH_FAILED_' + IntToStr(h);
    Exit;
  end;
  for tries := 1 to HelperResultPolls do begin
    Sleep(700);
    if FileExists(resFile) then begin
      body := '';
      if LoadStringsFromFile(resFile, lines) then
        for i := 0 to GetArrayLength(lines) - 1 do
          body := body + lines[i];
      norm := body;
      StringChangeEx(norm, ' ', '', True);
      StringChangeEx(norm, #9, '', True);
      if Pos('"ok":true', norm) > 0 then begin
        LogStep('فایروال: عملیات ' + action + ' با موفقیت انجام و راستی' + 'آزمایی شد');
        Exit;
      end;
      Result := Copy(body, 1, 200);
      Exit;
    end;
  end;
  Result := 'TIMEOUT';
end;

function RunElevatedServiceOp(action, dataRoot, extraArgs: String): String;
var
  h: Longint;
  opID, resFile, body, errText, exe, norm: String;
  tries, i, p1, p2: Integer;
  lines: TArrayOfString;
begin
  Result := '';
  { EXE Helper: در نصاب، پیلود نسخهٔ جدید در پوشهٔ موقت؛ در
    حذف‌کننده، EXE نصب‌شده (استخراج موقت در حالت حذف معنا ندارد).
    (۳.۰.۱) برای «نصب سرویس» که پس از کپی فایل‌ها اجرا می‌شود، Helper همان
    EXE نصب‌شده است: مسیر پایدار برای ImagePath سرویس و پنجرهٔ UAC. }
  if SvcHelperExeOverride <> '' then
    exe := SvcHelperExeOverride
  else if (action = 'install') and
          FileExists(ExpandConstant('{app}\VISTORA\VISTORA.exe')) then
    exe := ExpandConstant('{app}\VISTORA\VISTORA.exe')
  else begin
    exe := ExpandConstant('{tmp}\VISTORA.exe');
    try
      ExtractTemporaryFile('VISTORA.exe');
    except
      Result := 'HELPER_EXTRACT_FAILED';
      Exit;
    end;
  end;
  ExecSeq := ExecSeq + 1;
  opID := 'setup-' + Copy(GetMD5OfString(ParamStr(0) + '#' + action + '#' + IntToStr(ExecSeq)), 1, 12);
  resFile := AddBackslash(dataRoot) + 'settings\elevops\' + opID + '.result.json';
  DeleteFile(resFile); { نتیجهٔ کهنه با همان شناسه نباید خوانده شود }
  LogStep('Helper Elevated: --service-op ' + action + ' [UAC-HELPER id=' + opID + ']');
  h := ShellExecuteWForElev(0, 'runas', exe,
    '--service-op ' + action + ' --data "' + dataRoot + '"' + extraArgs + ' --op-id ' + opID,
    ExpandConstant('{tmp}'), SW_HIDE);
  if h <= 32 then begin
    if h = SE_ERR_ACCESSDENIED then
      Result := 'UAC_CANCELLED'
    else
      Result := 'HELPER_LAUNCH_FAILED_' + IntToStr(h);
    Exit;
  end;
  { نظرسنجی فایل نتیجه (Helper پس از اتمام واقعی عملیات می‌نویسد) }
  for tries := 1 to HelperResultPolls do begin
    Sleep(700);
    if FileExists(resFile) then begin
      body := '';
      if LoadStringsFromFile(resFile, lines) then
        for i := 0 to GetArrayLength(lines) - 1 do
          body := body + lines[i];
      LogStep('Helper Elevated: نتیجه=' + body);
      { (2.1.2) فایل نتیجه با تورفتگی نوشته می‌شود (MarshalIndent) — کلید ok
        با حذف فاصله‌ها تطبیق داده می‌شود تا شکل JSON به نتایج وابسته نباشد }
      norm := body;
      StringChangeEx(norm, ' ', '', True);
      StringChangeEx(norm, #9, '', True);
      if Pos('"ok":true', norm) > 0 then Exit;
      { استخراج پیام خطا: هر دو شکل «"error":"x"» و «"error": "x"» }
      errText := '';
      p1 := Pos('"error":', body);
      if p1 > 0 then begin
        errText := Copy(body, p1 + 8, Length(body));
        while (Length(errText) > 0) and ((errText[1] = ' ') or (errText[1] = '"')) do
          errText := Copy(errText, 2, Length(errText) - 1);
        p2 := Pos('"', errText);
        if p2 > 0 then errText := Copy(errText, 1, p2 - 1);
      end;
      if errText = '' then errText := body;
      Result := 'HELPER_FAILED: ' + errText;
      Exit;
    end;
  end;
  Result := 'HELPER_TIMEOUT';
end;

{ ---------- (2.1.2 PHASE 1) توقف ایمن ۹-گامی سرویس ----------
  (dataRoot = Data همان نصبی که سرویس به آن تعلق دارد؛ Helper Elevated
   مالکیت را با همین ریشه راستی‌آزمایی می‌کند)
  ۱) وجود سرویس از sc query              ۲) مالکیت: ImagePath داخل ریشهٔ نصب
  ۳) ثبت وضعیت (WasRunning + StartType)
  ۴) مسیر سریع: از قبل STOPPED
  ۵) تلاش SCM در زمینهٔ کاربر (sc.exe stop)
  ۶) پایش STOP_PENDING/STOPPED تا مهلت (~۳۰ ثانیه)
  ۷) نرسید → Helper Elevated با UAC کنترل‌شده (خودِ EXE محصول؛ فقط سرویس)
  ۸) لغو UAC → لغو کل نصب؛ هیچ فایلی تغییر نکرده است
  ۹) تأیید نهایی STOPPED — وگرنه نصب شروع نمی‌شود (بدون Kill کورکورانه) }
function StopServiceGracefully(dataRoot: String): Boolean;
var
  tries: Integer;
  r: String;
begin
  Result := False;
  SvcStopUacCancelled := False;
  { ۴) مسیر سریع — سرویس از قبل متوقف است }
  if ServiceStateIs('STOPPED') then begin
    Result := True;
    Exit;
  end;
  { ۵) تلاش در زمینهٔ کاربر — تصمیم با وضعیت واقعی SCM است، نه پیام sc }
  LogStep('توقف سرویس از طریق SCM در زمینهٔ کاربر [SVC-STOP]');
  RunHidden('sc.exe', 'stop ' + SvcName, False);
  { ۶) پایش توقف }
  for tries := 1 to SvcStopPolls do begin
    Sleep(700);
    if ServiceStateIs('STOPPED') then begin
      Result := True;
      LogStep('سرویس متوقف شد (SCM) [SVC-STOPPED]');
      Exit;
    end;
    if not ServiceStateIs('STOP_PENDING') then break; // وضعیت عوض شد
  end;
  { ۷) توقف با دسترسی کاربر نرسید — برای کاربر استاندارد یعنی Access Denied
     (DACL پیش‌فرض سرویس فقط به Administrators اجازهٔ توقف می‌دهد) →
     Helper Elevated: فقط همین عملیات سرویس، با پنجرهٔ UAC واقعی }
  LogStep('توقف در زمینهٔ کاربر نرسید → Helper Elevated (UAC) [SVC-UAC]');
  r := RunElevatedServiceOp('stop-setup', dataRoot, '');
  if r = '' then begin
    { ۹) راستی‌آزمایی مستقل نصاب }
    if ServiceStateIs('STOPPED') then begin
      Result := True;
      LogStep('سرویس با Helper Elevated متوقف شد [SVC-STOPPED-ELEV]');
    end
    else
      LogStep('هشدار: Helper موفق شد ولی وضعیت هنوز STOPPED نیست');
    Exit;
  end;
  if r = 'UAC_CANCELLED' then SvcStopUacCancelled := True;
  LogStep('Helper Elevated نتیجه داد: ' + r);
end;

{ ---------- (2.1.2 PHASE 2) ماشین حالت تراکنشی ارتقا ---------- }
{ ژورنال ماندگار: upgrade-state.txt در پوشهٔ برنامه کنار EXE (همان‌جا که
  موتور هم می‌خواندش). زنجیرهٔ حالت‌ها:
    PRECHECK → SERVICE_STOPPED → BACKUP_CREATED → FILES_STAGED →
    FILES_REPLACED → MIGRATION_COMPLETED → VALIDATION_PASSED →
    SERVICE_RESTORED → COMMITTED (حذف ژورنال)
  پایان‌های ناموفق: ABORTED / ROLLED_BACK (حذف ژورنال).
  قرارداد موتور (engine/upgrade_state.go): تا وقتی ژورنال در حالت فعال است،
  اجرای عادی موتور/سرور رد می‌شود (قفل ارتقا)؛ یک‌بار‌اجراها مجازند. }

const
  UpgradeStateFileName = 'upgrade-state.txt';
  ERROR_ALREADY_EXISTS_MUTEX = 183;

var
  UpgStateActive: Boolean;         // در این اجرا ژورنال نوشته شده است
  UpgInheritedSvcRunning: Boolean; // سرویس پیش از ارتقای ناتمامِ قبلی فعال بود
  UpgRecoveryNote: String;         // توضیح بازیابی ارتقای ناتمام (برای لاگ)
  PathChangeConfirmed: Boolean;    // (PHASE 3) کاربر جابه‌جایی مسیر را صریحاً تأیید کرد
  OldSvcOurs: Boolean;             // (PHASE 3) سرویسِ متعلق به نصب قدیم (مسیر دیگر)
  OldSvcWasRunning: Boolean;       // (PHASE 3) آن سرویس فعال بود
  OldSvcStartType: String;         // (PHASE 3) نوع شروع همان سرویس (پس از بازثبت حفظ می‌شود)
  OldSvcReregOK: Boolean;          // (PHASE 3) بازثبت سرویس به مسیر جدید موفق بود

function CreateMutexW(lpMutexAttributes: Longint; bInitialOwner: Boolean;
  lpName: String): Longint;
  external 'CreateMutexW@kernel32.dll stdcall';
function GetLastErrorW(): Longint;
  external 'GetLastError@kernel32.dll stdcall';

function UpgradeStatePath(): String;
begin
  Result := ExpandConstant('{app}\VISTORA\') + UpgradeStateFileName;
end;

{ نوشتن اتمیک ژورنال (tmp + تغییرنام) — خواننده هرگز نیم‌خط نمی‌بیند }
procedure UpgradeStateWrite(st: String);
var
  body, p: String;
begin
  p := UpgradeStatePath();
  if not DirExists(ExpandConstant('{app}\VISTORA')) then
    CreateDir(ExpandConstant('{app}\VISTORA'));
  if SvcWasRunning then body := 'svcwasrunning=1' else body := 'svcwasrunning=0';
  body := 'state=' + st + #13#10 +
    'version=' + '{#VistoraVer}' + #13#10 +
    'app=' + ExpandConstant('{app}') + #13#10 +
    'kind=' + InstallKind + #13#10 +
    'svcstarttype=' + SvcStartTypeSaved + #13#10 +
    body + #13#10;
  DeleteFile(p + '.tmp');
  if SaveStringToFile(p + '.tmp', body, False) then begin
    DeleteFile(p);
    RenameFile(p + '.tmp', p);
    UpgStateActive := True;
  end
  else
    LogStep('هشدار: نوشتن ژورنال ارتقا ناموفق: ' + p);
  LogStep('ارتقا: حالت=' + st + ' [UPG-STATE]');
end;

function UpgradeStateRead(key: String; var val: String): Boolean;
var
  lines: TArrayOfString;
  i: Integer;
begin
  Result := False;
  val := '';
  if not FileExists(UpgradeStatePath()) then Exit;
  if not LoadStringsFromFile(UpgradeStatePath(), lines) then Exit;
  for i := 0 to GetArrayLength(lines) - 1 do begin
    if Pos(key + '=', lines[i]) = 1 then begin
      val := Copy(lines[i], Length(key) + 2, Length(lines[i]));
      Result := True;
      Exit;
    end;
  end;
end;

function UpgradeStateCurrent(): String;
var
  v: String;
begin
  if UpgradeStateRead('state', v) then Result := v else Result := '';
end;

procedure UpgradeStateDelete();
begin
  if FileExists(UpgradeStatePath()) then begin
    DeleteFile(UpgradeStatePath());
    LogStep('ارتقا: ژورنال پاک شد — پایان ارتقا [UPG-CLEAR]');
  end;
  UpgStateActive := False;
end;

{ ---------- (2.1.2 PHASE 3) تناقض مسیر نصب + سرویس نصب قدیم ---------- }

function ServiceImagePathFromReg(): String;
var
  img: String;
begin
  Result := '';
  if RegQueryStringValue(HKLM, SvcRegKey, 'ImagePath', img) then
    Result := img;
end;

{ آیا path داخل root است (مقایسهٔ بدون بزرگی/کوچکی + جداکنندهٔ انتهایی) }
function PathIsUnder(path, root: String): Boolean;
begin
  Result := (root <> '') and
    (Pos(Lowercase(RemoveBackslash(root)) + '\', Lowercase(path) + '\') > 0);
end;

{ سرویسِ متعلق به نصب قبلی در «مسیر دیگر» — نه نصب جاری (SvcOurs) و نه
  بیگانه. تغییر مسیر بدون مدیریت این سرویس = سرویسِ ناشکسته به EXE حذف‌شده }
procedure DetectOldRootService();
var
  img: String;
begin
  OldSvcOurs := False;
  OldSvcWasRunning := False;
  if PrevVistoraRoot = '' then Exit;
  if SvcOurs then Exit; { سرویس از قبل به همین مسیر تعلق دارد }
  img := ServiceImagePathFromReg();
  if img = '' then Exit;
  if not PathIsUnder(img, PrevVistoraRoot) then Exit;
  OldSvcOurs := True;
  OldSvcWasRunning := ServiceStateIs('RUNNING') or ServiceStateIs('STOP_PENDING');
  OldSvcStartType := ServiceStartTypeFromReg();
  if OldSvcWasRunning then
    LogStep('سرویس VISTORA به نصب قبلی اشاره می‌کند و فعال است — بازثبت در مسیر جدید لازم است [SVC-OLD-RUNNING]')
  else
    LogStep('سرویس VISTORA به نصب قبلی اشاره می‌کند (متوقف) — بازثبت در مسیر جدید لازم است [SVC-OLD-STOPPED]');
end;

{ تأیید صریح جابه‌جایی مسیر نصب — بدون تأیید، هیچ جابه‌جایی‌ای انجام نمی‌شود.
  در حالت Silent: لغو نصب (جابه‌جایی بی‌صدا ممنوع — سیاست ایمنی) }
function ConfirmPathChange(): Boolean;
begin
  Result := False;
  if SetupIsSilent() then begin
    LogStep('خطا: تغییر مسیر نصب در حالت Silent پشتیبانی نمی‌شود — نصب لغو شد (بدون هیچ تغییر)');
    Exit;
  end;
  Result := MsgBox('مسیر نصب انتخاب‌شده با مسیر نصب قبلی متفاوت است!' + #13#10#13#10 +
    'نصب قبلی: ' + PrevVistoraRoot + #13#10 +
    'مسیر جدید: ' + ExpandConstant('{app}') + #13#10#13#10 +
    'در صورت ادامه:' + #13#10 +
    '• داده‌های مسیر قبلی به مسیر جدید منتقل و صحت‌سنجی می‌شوند' + #13#10 +
    '• نصب قبلی پس از تأیید صحت، حذف می‌شود' + #13#10 +
    '• سرویس VISTORA (در صورت وجود) به مسیر جدید بازثبت می‌شود (پنجرهٔ تأیید مدیر)' + #13#10#13#10 +
    'ادامه در مسیر جدید؟' + #13#10 +
    'برای ارتقا در همان مسیر قبلی، «نه» را بزنید و در ویزارد مسیر قبلی را انتخاب کنید.',
    mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES;
end;

{ بازگردانی EXE قبلی از .previous — سطح «فایل»، مستقل از Rollback داده }
function RestoreExeBackup(): Boolean;
var
  exe, prev: String;
  tries: Integer;
begin
  Result := True;
  exe := ExpandConstant('{app}\VISTORA\VISTORA.exe');
  prev := exe + '.previous';
  if not FileExists(prev) then Exit; // چیزی برای بازگردانی نیست
  for tries := 1 to LockTries do begin
    if FileExists(exe) then DeleteFile(exe);
    if RenameFile(prev, exe) then begin
      LogStep('Rollback: EXE قبلی بازیابی شد [UPG-ROLLBACK-EXE]');
      ExeBackupPath := '';
      Exit;
    end;
    Sleep(1500);
  end;
  Result := False;
  LogStep('خطا: Rollback EXE ناموفق — فایل پشتیبان باقی است: ' + prev);
end;

{ راه‌اندازی مجدد سرویس — تلاش زمینهٔ کاربر، سپس Helper Elevated (UAC) }
function RestartServiceBestEffort(context: String): Boolean;
var
  tries: Integer;
  r: String;
begin
  Result := False;
  if not SvcOurs then Exit;
  if not SvcWasRunning then Exit;
  if ServiceStateIs('RUNNING') then begin Result := True; Exit; end;
  RunHidden('sc.exe', 'start ' + SvcName, False);
  for tries := 1 to 21 do begin
    Sleep(700);
    if ServiceStateIs('RUNNING') then begin Result := True; break; end;
    if ServiceStateIs('STOPPED') then break;
  end;
  if not Result then begin
    r := RunElevatedServiceOp('start-setup', AppDataRoot(), '');
    if (r = '') and ServiceStateIs('RUNNING') then Result := True;
  end;
  if Result then
    LogStep('سرویس راه‌اندازی شد (' + context + ') [SVC-RESTART]')
  else
    LogStep('هشدار: راه‌اندازی سرویس در «' + context + '» ناموفق ماند [SVC-RESTART-FAILED]');
end;

{ لغو نصب پیش از تعویض فایل‌ها: بازگردانی کامل به وضعیت قبل (EXE + سرویس).
  توجه: ژورنال «پیش از» شروع سرویس پاک می‌شود — دروازهٔ ارتقای موتور
  (خروج 75) باید باز باشد وگرنه سرویسِ بازگردانده‌شده بالا نمی‌آید }
procedure UpgradeAbortAndRestore();
begin
  RestoreExeBackup();
  UpgradeStateDelete();
  RestartServiceBestEffort('لغو نصب');
  LogStep('ارتقا: لغو شد — سیستم به وضعیت پیش از نصب بازگشت [UPG-ABORT]');
end;

{ کشف و بازیابی ارتقای ناتمامِ اجرای قبلی — پیش از شروع کار در همین اجرا.
  اصل: «فایل‌ها هنوز عوض نشده‌اند» = بازگردانی EXE و ادامه؛
  «فایل‌های جدید کامل‌اند» = Roll-Forward (ادامهٔ نصب از سر) }
procedure UpgradeRecoveryIfNeeded();
var
  st, v: String;
  exe, prev: String;
begin
  UpgInheritedSvcRunning := False;
  UpgRecoveryNote := '';
  if not FileExists(UpgradeStatePath()) then Exit;
  st := UpgradeStateCurrent();
  if st = '' then begin
    LogStep('ژورنال ارتقای ناتمام بدون حالت معتبر — پاک شد و ادامهٔ نصب پاک');
    UpgradeStateDelete();
    Exit;
  end;
  LogStep('کشف ارتقای ناتمامِ اجرای قبلی (حالت: ' + st + ') — بازیابی [UPG-RECOVER]');
  if UpgradeStateRead('svcwasrunning', v) then
    UpgInheritedSvcRunning := (v = '1');
  UpgRecoveryNote := 'ارتقای ناتمام قبلی (حالت ' + st + ') شناسایی و بازیابی شد؛';
  exe := ExpandConstant('{app}\VISTORA\VISTORA.exe');
  prev := exe + '.previous';
  if (st = 'PRECHECK') or (st = 'SERVICE_STOPPED') or (st = 'BACKUP_CREATED') or (st = 'FILES_STAGED') then begin
    { فایل‌های برنامه هنوز تعویض نشده‌اند؛ اگر EXE به .previous تغییرنام
      یافته ولی نسخهٔ جدید کپی نشده (کرش نصاب) → نصبِ قبلی شکسته است:
      بازگردانی EXEِ سالم }
    if FileExists(prev) and (not FileExists(exe)) then begin
      if RenameFile(prev, exe) then begin
        LogStep('بازیابی: EXE سالمِ قبلی بازگردانده شد [UPG-RESTORE-EXE]');
        ExeBackupPath := '';
      end
      else
        LogStep('خطای بازیابی: بازگردانی EXE ناموفق — ادامهٔ نصب/تعمیر آن را بازسازی می‌کند');
    end;
    { سرویسِ متوقف‌مانده از اجرای قبلی: تلاش برای روشن‌کردن (بدون UAC).
      ژورنال پیش از شروع سرویس پاک می‌شود (دروازهٔ ارتقای موتور باید باز
      باشد)؛ وضعیت لازم از قبل در UpgInheritedSvcRunning خوانده شده }
    if UpgInheritedSvcRunning and ServiceStateIs('STOPPED') then begin
      UpgradeStateDelete();
      RunHidden('sc.exe', 'start ' + SvcName, False);
      Sleep(2100);
      if ServiceStateIs('RUNNING') then
        LogStep('بازیابی: سرویس دوباره راه‌اندازی شد [UPG-RESTORE-SVC]')
      else
        LogStep('بازیابی: راه‌اندازی سرویس با دسترسی کاربر نرسید — پس از نصب بازسازی می‌شود');
    end;
  end
  else begin
    { FILES_REPLACED / MIGRATION_COMPLETED / VALIDATION_PASSED / SERVICE_RESTORED:
      Inno مجموعهٔ کامل فایل‌ها را کپی کرده است (برنامهٔ تک‌EXE) → Roll-Forward؛
      .previous حفظ می‌شود تا در شکست همین اجرا، Rollback ممکن بماند }
    LogStep('بازیابی: فایل‌های جدید کامل‌اند — تکمیل ارتقا از سر (Roll-Forward)');
  end;
end;

{ استقرار پیلود نسخهٔ جدید در پوشهٔ موقت + اثبات هویت و سلامت آن — بدون
  دست‌زدن به نصب. معیار: پیلود باید اجرا شود و هویت موتور VISTORA را چاپ
  کند (نسخهٔ EXE از make_syso/ldflags می‌آید و با نسخهٔ نمایشیِ نصاب یکی
  نیست لزوماً — به‌طرح آزمون‌های ارتقا نگاه کنید). خروجی False = پیلود
  خراب/ناخوانا → نصب شروع نمی‌شود }
function StagePayloadAndVerify(): Boolean;
var
  outp: String;
begin
  Result := False;
  try
    ExtractTemporaryFile('VISTORA.exe');
  except
    LogStep('خطا: استخراج پیلود به پوشهٔ موقت ناموفق [STAGE-FAIL]');
    Exit;
  end;
  if not ExecCapture(ExpandConstant('{tmp}\VISTORA.exe'), '--version', outp) then begin
    LogStep('خطا: اجرای پیلود جدید برای تعیین نسخه ناموفق [STAGE-FAIL]');
    Exit;
  end;
  if Pos('VISTORA Engine', outp) = 0 then begin
    LogStep('خطا: پیلود استخراج‌شده هویت موتور VISTORA را نشان نداد [STAGE-VER]: ' + outp);
    Exit;
  end;
  LogStep('پیلود جدید استقرار و راستی‌آزمایی شد: ' + Trim(outp) + ' [STAGE-OK]');
  Result := True;
end;

{ آیا سرویس VISTORA «متعلق به همین نصب» است؟ نام تنها کافی نیست —
  ImagePath باید داخل ریشهٔ نصب قبلی/جاری باشد. }
{ (۳.۰) آیا سرویس VISTORA در SCM ثبت شده است (هر مسیری)؟
  نصب سرویس از نصاب فقط وقتی انجام می‌شود که سرویسی نباشد؛ در غیر این
  صورت بازنصب، سرویسِ متعلق به نصب دیگر را می‌رباید. }
function ServiceExistsAny(): Boolean;
var
  img: String;
begin
  Result := RegQueryStringValue(HKLM, SvcRegKey, 'ImagePath', img) and (img <> '');
end;

procedure DetectServiceState();
var
  img, loc, qcOut: String;
begin
  SvcOurs := False;
  SvcWasRunning := False;
  SvcBrokenPath := False;
  img := '';
  if not RegQueryStringValue(HKLM, SvcRegKey, 'ImagePath', img) then
    Exit; // سرویس نصب نیست
  { ImagePath مثل: "C:\...\VISTORA\VISTORA.exe" --server --data "C:\...\Data" }
  loc := ExpandConstant('{app}');
  LogStep('سرویس VISTORA در رجیستری یافت شد: ' + img);
  if Pos(Lowercase(RemoveBackslash(loc)) + '\', Lowercase(img) + '\') > 0 then
    SvcOurs := True
  else begin
    { (۳.۰.۱) نصب ۳.۰.۰ ImagePath را به Helper موقت ({tmp}\VISTORA.exe) ثبت
      کرده بود. اگر --data سرویس با Data همین نصب یکی است، سرویس قطعاً مال
      همین نصب است — فقط مسیر EXE اشتباه است و باید بازثبت شود. }
    if Pos(Lowercase('--data "' + RemoveBackslash(ExpandConstant('{app}\Data')) + '"'),
           Lowercase(img)) > 0 then begin
      SvcOurs := True;
      SvcBrokenPath := True;
      LogStep('سرویس VISTORA با ImagePath موقت (نصب ۳.۰.۰) — متعلق به همین نصب؛ بازثبت می‌شود [SVC-BROKEN-PATH]');
    end else
      LogStep('سرویس VISTORA به این نصب تعلق ندارد (ImagePath بیرون از مسیر نصب) — دست نمی‌خورد');
  end;
  if not SvcOurs then Exit;
  SvcWasRunning := ServiceStateIs('RUNNING') or ServiceStateIs('STOP_PENDING');
  if SvcWasRunning then LogStep('سرویس: WasRunning=1') else LogStep('سرویس: WasRunning=0');
  { (2.1.2 PHASE 1) ثبت وضعیت سرویس پیش از نصب — بازیابی پس از نصب فقط
    «اگر فعال بود شروع شود» است؛ StartType هرگز تغییر نمی‌کند (فقط ثبت) }
  SvcStartTypeSaved := ServiceStartTypeFromReg();
  if SvcStartTypeSaved <> '' then LogStep('سرویس: StartType=' + SvcStartTypeSaved + ' (ثبت — بدون تغییر)');
  { نوع شروع سرویس از sc qc خوانده می‌شود (پاسکال Inno تابع خواندن DWORD
    از رجیستری ندارد؛ ما Startup Type را هرگز تغییر نمی‌دهیم — فقط ثبت لاگ) }
  if ExecCapture('sc.exe', 'qc ' + SvcName, qcOut) then
    LogStep('سرویس: StartupType=' + qcOut);
end;

{ اثبات آزادشدن قفل فایل: تغییرنام EXE جاری با چند تلاش.
  (2.1.2 PHASE 2 — رفع حذف زودهنگام) ترتیب امن: اول تغییرنام EXE به نام
  موقت (اثبات قفل‌نبودن)؛ فقط پس از موفقیت، پشتیبان قبلی حذف و موقت به
  .previous تبدیل می‌شود. اگر تغییرنام شکست بخورد، لایهٔ Rollback قبلی
  دست‌نخورده می‌ماند (شکست = نصب شروع نمی‌شود). }
function ReleaseExeLock(exe: String; var backup: String): Boolean;
var
  tries: Integer;
  tmp: String;
begin
  Result := False;
  backup := exe + '.previous';
  if not FileExists(exe) then begin Result := True; backup := ''; exit; end;
  tmp := exe + '.locktest';
  DeleteFile(tmp);
  for tries := 1 to LockTries do begin
    if RenameFile(exe, tmp) then begin
      if FileExists(backup) then begin
        { (2.1.2) اجرای مجدد پس از ارتقای ناتمام: .previous موجود همان
          لایهٔ Rollback عمیق‌تر (نسخهٔ قدیمی‌تر از اجرای خراب‌شده) است —
          حفظ می‌شود؛ EXE جاری (کپیِ همان پیلود ناقص) دور ریخته می‌شود }
        DeleteFile(tmp);
        Result := True;
        exit;
      end;
      if RenameFile(tmp, backup) then begin Result := True; exit; end;
      { بازگشت اضطراری: فایل موقت همان EXE سالم قبلی است }
      RenameFile(tmp, exe);
      exit;
    end;
    Sleep(1500);
  end;
end;

{ (2.1.2 PHASE 2) پشتیبان ایمن دیتابیس + تنظیمات (نه تصاویر — حجم)؛ فقط
  ۲ نسخهٔ آخر نگه می‌ماند. الگو: «اول بساز، بعد راستی‌آزمایی، بعد ثبت» —
  کپی robocopy در backup-N.tmp ساخته، دیتابیسِ آن با EXE جدید
  (--verify-data = PRAGMA integrity_check) تأیید، و فقط پس از تأیید به نام
  نهایی backup-N «ثبت» می‌شود. شکست = حذف tmp و False (نصب شروع نمی‌شود). }
function SafetyBackupData(): Boolean;
var
  dst, old, appd, final: String;
  sr: TFindRec;
  dirs: TStringList;
  i, n: Integer;
  dbok: Boolean;
  rc: Integer;
begin
  Result := False;
  LogStep('[SBD:0] start');
  if not HasRealData(ExpandConstant('{app}')) then begin
    LogStep('[SBD:0] بدون Data واقعی — رد شد (موفق: چیزی برای پشتیبان نیست)');
    Result := True;
    Exit;
  end;
  { نام یکتای پشتیبان با شمارنده (بدون GetDateTimeString — در Inno 6.7
    با Type Mismatch زمان‌اجرا شکست می‌خورد؛ این مسیر فقط Pos/DirExists است) }
  appd := ExpandConstant('{localappdata}') + '\VISTORA-Backups\backup';
  n := 1;
  while DirExists(appd + '-' + IntToStr(n)) or DirExists(appd + '-' + IntToStr(n) + '.tmp') do
    n := n + 1;
  appd := appd + '-' + IntToStr(n);
  final := appd;
  appd := appd + '.tmp'; { مرحلهٔ موقت — تا راستی‌آزمایی «ثبت» نمی‌شود }
  LogStep('[SBD:1] dir=' + appd);
  dst := appd + '\Data';
  dbok := RobocopyTree(ExpandConstant('{app}') + '\Data\database', dst + '\database');
  if dbok then LogStep('[SBD:2] database robocopy=OK') else LogStep('[SBD:2] database robocopy=FAILED');
  if dbok and DirExists(ExpandConstant('{app}') + '\Data\settings') then begin
    dbok := RobocopyTree(ExpandConstant('{app}') + '\Data\settings', dst + '\settings');
    if dbok then LogStep('[SBD:3] settings robocopy=OK') else LogStep('[SBD:3] settings robocopy=FAILED');
  end;
  { راستی‌آزمایی پشتیبان با خود EXE جدید (پیلود استقراریافته در پوشهٔ موقت) }
  if dbok and FileExists(ExpandConstant('{tmp}\VISTORA.exe')) then begin
    if Exec(AddQuotes(ExpandConstant('{tmp}\VISTORA.exe')), '--verify-data --data "' + dst + '"',
        ExpandConstant('{tmp}'), SW_HIDE, ewWaitUntilTerminated, rc) and (rc = 0) then
      LogStep('[SBD:4] verify backup=OK (integrity_check)')
    else begin
      dbok := False;
      LogStep('[SBD:4] verify backup=FAILED — پشتیبان ثبت نمی‌شود');
    end;
  end;
  if not dbok then begin
    DelTree(appd, True, True, True);
    LogStep('[SBD:5] پشتیبان موقت حذف شد — بدون پشتیبان معتبر، ارتقا ممنوع');
    Exit;
  end;
  { ثبت: فقط پس از تأیید، نام نهایی می‌گیرد }
  if DirExists(final) then begin
    LogStep('[SBD:5] برخورد نام یکتای پشتیبان — tmp حذف شد');
    DelTree(appd, True, True, True);
    Exit;
  end;
  if not RenameFile(appd, final) then begin
    LogStep('[SBD:5] ثبت پشتیبان (تغییرنام) ناموفق');
    DelTree(appd, True, True, True);
    Exit;
  end;
  DataBackupDir := final;
  LogStep('پشتیبان معتبر DB+تنظیمات (ثبت‌شده): ' + DataBackupDir);
  { نگهداری فقط ۲ نسخهٔ آخر }
  dirs := TStringList.Create();
  try
    if FindFirst(ExpandConstant('{localappdata}') + '\VISTORA-Backups\*', sr) then begin
      repeat
        if (sr.Attributes and FILE_ATTRIBUTE_DIRECTORY) <> 0 then
          if (sr.Name <> '.') and (sr.Name <> '..') then dirs.Add(sr.Name);
      until not FindNext(sr);
    end;
    FindClose(sr);
    dirs.Sort();
    n := dirs.Count;
    for i := 0 to n - 3 do begin
      old := ExpandConstant('{localappdata}') + '\VISTORA-Backups\' + dirs[i];
      if DelTree(old, True, True, True) then LogStep('پشتیبان قدیمی حذف شد: ' + dirs[i]);
    end;
  finally
    dirs.Free();
  end;
  Result := True;
end;

{ ---------- ۱) پیش از کپی فایل‌ها: تشخیص حالت + توقف ایمن + پشتیبان ---------- }

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  appData, legacyData, prevData, exe, r: String;
begin
  Result := '';
  appData := AppDataRoot();
  exe := ExpandConstant('{app}\VISTORA\VISTORA.exe');
  CopiedLegacyData := False;
  CopiedPrevData := False;
  ExeBackupPath := '';
  InstallSucceeded := False;
  UpgStateActive := False;
  PathChangeConfirmed := False;
  OldSvcOurs := False;
  OldSvcWasRunning := False;
  OldSvcStartType := '';
  OldSvcReregOK := False;
  if LogLines = nil then LogLines := TStringList.Create();

  LogStep('=== VISTORA Setup {#VistoraVer} — شروع ===');
  { (2.1.2 PHASE 1) تشخیص سطح دسترسی نصاب — ثبت برای شفافیت و تشخیص مسیر }
  if SetupIsElevated() then
    LogStep('زمینهٔ نصاب: Elevated (دسترسی مدیر)')
  else
    LogStep('زمینهٔ نصاب: کاربر عادی — عملیات سرویس در صورت نیاز با UAC انجام می‌شود');
  DetectInstallState();
  { (2.1.2 PHASE 2) بازیابی ارتقای ناتمامِ اجرای قبلی (پیش از هر تغییر) }
  UpgradeRecoveryIfNeeded();
  { (2.1.2 PHASE 3) نصبِ یتیم: EXE در مسیر هدف هست ولی رجیستری نصبی ثبت
    نکرده (حذف ناقص/کپی دستی). رفتار ایمن = تعمیر (پشتیبان + ژورنال ارتقا)،
    نه نصب پاک بی‌خبر }
  if (not PrevDetected) and (InstallKind = 'fresh') and FileExists(exe) then begin
    InstallKind := 'repair';
    LogStep('هشدار: برنامهٔ ثبت‌نشده در مسیر هدف پیدا شد (نصب یتیم) — حالت تعمیر: پشتیبان داده + مسیر ارتقا فعال');
  end;
  if PrevDetected then
    LogStep('وضعیت نصب: ' + InstallKind + ' (نسخهٔ نصب‌شده: ' + PrevVersion + ')')
  else
    LogStep('وضعیت نصب: ' + InstallKind + ' (بدون نصب قبلی)');

  { ---------- الحاقیه B: توقف ایمنِ همهٔ پردازش‌های این نصب ---------- }
  DetectServiceState();
  { (2.1.2 PHASE 2) وراثت وضعیت سرویس از ارتقای ناتمامِ قبلی: اگر آن ارتقا
    سرویس را متوقف کرده و رها شده، «قصدِ روشن‌بودن» حفظ می‌شود تا پس از این
    نصب بازیابی شود }
  if UpgInheritedSvcRunning and (not SvcWasRunning) then begin
    SvcWasRunning := True;
    LogStep('وراثت: سرویس پیش از ارتقای ناتمامِ قبلی فعال بود — پس از نصب بازگردانی می‌شود [UPG-INHERIT]');
  end;
  { (2.1.2 PHASE 2) ژورنال ارتقا — PRECHECK پیش از هر تغییری (وضعیت سرویس
    ثبت‌شده است؛ پس از PRECHECK تمام گذارها اتمیک نوشته می‌شوند) }
  if InstallKind <> 'fresh' then
    UpgradeStateWrite('PRECHECK');
  { (۳.۰.۱) سرویسِ با ImagePath موقت (نصب ۳.۰.۰) را پیش از توقف بازثبت کن:
    Helperهای توقف/راه‌اندازی مالکیت را از مسیر EXE می‌سنجند و با مسیر
    موقت رد می‌کردند؛ پس از بازثبت، مسیر EXE داخل ریشهٔ نصب و پایدار است. }
  if SvcBrokenPath then begin
    LogStep('بازثبت سرویس VISTORA از مسیر موقت به مسیر نصب [SVC-REPAIR-START]');
    r := RunElevatedServiceOp('repair', appData, '');
    if r = '' then begin
      SvcBrokenPath := False;
      LogStep('سرویس به مسیر پایدار بازثبت شد [SVC-REPAIRED]');
    end else begin
      Result := 'بازثبت سرویس VISTORA (مسیر موقت نصب ۳.۰.۰) ناموفق بود.' + #13#10 +
        'هیچ فایلی تغییر نکرده است. دوباره تلاش کنید و پنجرهٔ تأیید مدیر را بپذیرید.' + #13#10 +
        'جزئیات: ' + r;
      LogStep('خطا: بازثبت سرویس ناموفق: ' + r + ' [SVC-REPAIR-FAILED]');
      UpgradeAbortAndRestore();
      Exit;
    end;
  end;
  if SvcOurs and SvcWasRunning then begin
    if not StopServiceGracefully(AppDataRoot()) then begin
      if ServiceStateIs('STOPPED') then
        LogStep('سرویس در مهلت متوقف شد')
      else begin
        if SvcStopUacCancelled then begin
          Result := 'پنجرهٔ تأیید مدیر (UAC) لغو شد.' + #13#10 +
            'برای حفاظت از دیتابیس و فایل‌ها، نصب شروع نمی‌شود و هیچ فایلی تغییر نکرده است.' + #13#10 +
            'دوباره تلاش کنید و پنجرهٔ تأیید را بپذیرید، یا سرویس VISTORA را از services.msc دستی متوقف کنید.';
          LogStep('خطا: لغو UAC توقف سرویس — نصب بدون هیچ تغییری لغو شد [UAC-CANCELLED]');
          UpgradeAbortAndRestore();
        end
        else begin
          Result := 'سرویس ویندوز VISTORA در مهلت ' + IntToStr(SvcStopPolls * 7 div 10) +
            ' ثانیه متوقف نشد.' + #13#10 +
            'برای حفاظت از دیتابیس و فایل‌ها، نصب شروع نمی‌شود.' + #13#10 +
            'سرویس را از services.msc (سرویس VISTORA Server) دستی متوقف کنید و دوباره تلاش کنید.';
          LogStep('خطا: توقف سرویس ناموفق — نصب لغو شد');
          UpgradeAbortAndRestore();
        end;
        Exit;
      end;
    end;
  end;

  LegacyRoot := DetectLegacyRoot();
  PrevVistoraRoot := '';
  if RegQueryStringValue(HKCU, VistoraUninstallKey, 'InstallLocation', PrevVistoraRoot) then
    PrevVistoraRoot := RemoveBackslash(PrevVistoraRoot);
  if (PrevVistoraRoot <> '') and DirExists(PrevVistoraRoot) and
     (Lowercase(PrevVistoraRoot) <> Lowercase(RemoveBackslash(ExpandConstant('{app}')))) then begin
    { (2.1.2 PHASE 3) تناقض مسیر: تأیید صریح کاربر پیش از هر جابه‌جایی.
      بدون تأیید = لغو کل نصب بدون هیچ تغییری (سیاست ایمنی) }
    DetectOldRootService();
    if not ConfirmPathChange() then begin
      Result := 'تغییر مسیر نصب لغو شد.' + #13#10 +
        'هیچ فایل یا داده‌ای تغییر نکرده است.' + #13#10 +
        'برای ارتقا، نصب را دوباره اجرا و مسیر نصب قبلی (' + PrevVistoraRoot + ') را انتخاب کنید.';
      LogStep('خطا: تأیید تغییر مسیر داده نشد — نصب بدون هیچ تغییری لغو شد [PATH-CHANGE-DENIED]');
      UpgradeAbortAndRestore();
      Exit;
    end;
    PathChangeConfirmed := True;
    { (2.1.2 PHASE 3) توقف سرویسِ نصب قدیم پیش از جابه‌جایی — همان توقف
      ۹-گامی؛ Helper Elevated با Data مسیر قدیم (اعتبارسنجی مالکیت درستی) }
    if OldSvcOurs and OldSvcWasRunning then begin
      if not StopServiceGracefully(PrevVistoraRoot + '\Data') then begin
        if not ServiceStateIs('STOPPED') then begin
          Result := 'سرویس نصب قبلی (مسیر قدیم) متوقف نشد.' + #13#10 +
            'برای حفاظت از داده‌ها، نصب شروع نمی‌شود و هیچ فایلی تغییر نکرده است.' + #13#10 +
            'سرویس را از services.msc دستی متوقف کنید و دوباره تلاش کنید.';
          LogStep('خطا: توقف سرویس نصب قدیم ناموفق — نصب لغو شد');
          UpgradeAbortAndRestore();
          Exit;
        end;
      end;
    end;
    // تغییر مسیر نصب VISTORA: Data قبلی منتقل می‌شود (§۱۴)
    StopEngineOn(PrevVistoraRoot + '\VISTORA\VISTORA.exe', PrevVistoraRoot + '\Data');
  end
  else
    PrevVistoraRoot := '';

  // توقف موتور standalone همین مسیر (ارتقای هم‌مسیر)
  StopEngineOn(exe, appData);

  // توقف موتور قدیمی v1.x
  legacyData := '';
  if LegacyRoot <> '' then begin
    legacyData := AddBackslash(LegacyRoot) + 'Data';
    StopEngineOn(AddBackslash(LegacyRoot) + 'ListGheimat\ListGheimat.exe', legacyData);
  end;

  { (2.1.2 PHASE 2) حالت: همهٔ پردازش‌های این نصب متوقف شدند }
  if InstallKind <> 'fresh' then
    UpgradeStateWrite('SERVICE_STOPPED');

  { (2.1.2 PHASE 2) استقرار پیلود جدید در پوشهٔ موقت + تعیین هویت (نسخه) —
    پیش از هر پشتیبان/تغییر؛ پیلودِ خراب یعنی نصب از ابتدا شروع نمی‌شود }
  if (InstallKind <> 'fresh') and (not StagePayloadAndVerify()) then begin
    Result := 'فایل برنامهٔ نسخهٔ جدید سالم به نظر نمی‌رسد (استخراج/نسخه ناموفق).' + #13#10 +
      'هیچ فایلی از نصب شما تغییر نکرده و داده‌ها سالم‌اند.' + #13#10 +
      'فایل Setup را دوباره دانلود کنید و از سلامت آن مطمئن شوید.';
    UpgradeAbortAndRestore();
    Exit;
  end;

  { (2.1.2 PHASE 2 — الحاقیه A) پشتیبان ایمن داده‌ها پیش از ارتقا/تعمیر:
    «اول بساز، بعد راستی‌آزمایی با خود EXE جدید، بعد ثبت» — پشتیبانِ
    ثبت‌شده فقط پشتیبانِ معتبر است }
  if InstallKind <> 'fresh' then begin
    if not SafetyBackupData() then begin
      Result := 'پشتیبان ایمن از دیتابیس/تنظیمات پیش از ارتقا ساخته یا تأیید نشد.' + #13#10 +
        'برای حفاظت از داده‌ها، نصب شروع نمی‌شود و هیچ فایلی تغییر نکرده است.' + #13#10 +
        'مطمئن شوید دیسک پر نیست و دوباره تلاش کنید.';
      LogStep('خطا: پشتیبان معتبر پیش از ارتقا در دسترس نیست — نصب لغو شد');
      UpgradeAbortAndRestore();
      Exit;
    end;
    UpgradeStateWrite('BACKUP_CREATED');
  end;

  { ---------- مهاجرت Data نسخهٔ قدیمی/v1.x — فقط وقتی مقصد خالی است ---------- }
  if (LegacyRoot <> '') and HasRealData(LegacyRoot) and (not HasRealData(ExpandConstant('{app}'))) then begin
    if not RobocopyTree(legacyData, appData) then begin
      Result := 'کپی داده‌های نسخهٔ قدیمی به مسیر جدید ناموفق بود.' + #13#10 +
        'نصب متوقف شد؛ نسخهٔ قدیمی و داده‌های شما دست‌نخورده باقی مانده‌اند.' + #13#10 +
        'مسیرها: ' + legacyData + '  ←  ' + appData;
      UpgradeAbortAndRestore();
      Exit;
    end;
    CopiedLegacyData := True;
  end;

  if (PrevVistoraRoot <> '') and HasRealData(PrevVistoraRoot) and (not HasRealData(ExpandConstant('{app}'))) then begin
    prevData := AddBackslash(PrevVistoraRoot) + 'Data';
    if not RobocopyTree(prevData, appData) then begin
      Result := 'کپی داده‌ها از مسیر نصب قبلی VISTORA ناموفق بود.' + #13#10 +
        'نصب متوقف شد؛ داده‌های شما در مسیر قبلی دست‌نخورده است.' + #13#10 +
        'مسیرها: ' + prevData + '  ←  ' + appData;
      UpgradeAbortAndRestore();
      Exit;
    end;
    CopiedPrevData := True;
  end;

  { الحاقیه B: اثبات آزادشدن قفل فایل اجرایی — اگر پردازشی از ما مانده باشد
    (سرویس/موتور نیمه‌بسته) این‌جا آشکار می‌شود؛ نصبِ روی فایل قفل‌شده ممنوع.
    (2.1.2 PHASE 2) پس از پشتیبان — تغییرنام EXE یعنی ورود به مرحلهٔ FILES_STAGED }
  if (InstallKind <> 'fresh') and FileExists(exe) then begin
    if not ReleaseExeLock(exe, ExeBackupPath) then begin
      Result := 'فایل اجرایی VISTORA هنوز توسط پردازش دیگری قفل است و پس از ' +
        IntToStr(LockTries * 3 div 2) + ' ثانیه آزاد نشد.' + #13#10 +
        'دیتابیس و داده‌ها دست‌نخورده‌اند و هیچ چیز نصب نشده است.' + #13#10 +
        'برنامه را کامل ببندید (آیکون کنار ساعت ← خروج) و نصب را دوباره اجرا کنید.';
      LogStep('خطا: قفل فایل اجرایی آزاد نشد — نصب لغو شد');
      UpgradeAbortAndRestore();
      Exit;
    end;
    if ExeBackupPath <> '' then
      LogStep('EXE قبلی برای Rollback: ' + ExeBackupPath)
    else
      LogStep('EXE قبلی موجود نبود (نصب/تعمیر فایل تازه)');
    UpgradeStateWrite('FILES_STAGED');
  end;
end;

{ ---------- ۲) پس از نصب فایل‌ها: صحت‌سنجی + پاک‌سازی قدیم + سرویس ---------- }

procedure CurStepChanged(CurStep: TSetupStep);
var
  rc: Integer;
  exe, appData, r: String;
  restartOK, valOK: Boolean;
begin
  if CurStep = ssInstall then begin
    LogStep('کپی فایل‌های برنامه آغاز شد');
    Exit;
  end;
  if CurStep <> ssPostInstall then
    Exit;
  exe := ExpandConstant('{app}\VISTORA\VISTORA.exe');
  appData := AppDataRoot();

  { (2.1.2 PHASE 2) کپی فایل‌های برنامه کامل شد (تک‌EXE) }
  if InstallKind <> 'fresh' then
    UpgradeStateWrite('FILES_REPLACED');

  { (2.1.2 PHASE 2) شکست پس از کپی = بازگردانی کامل + گزارش صریح (Abort) }
  valOK := True;

  // صحت‌سنجی کپی Data با خود EXE جدید (§۱۴: هر حذفی فقط بعد از تأیید)
  if (CopiedLegacyData or CopiedPrevData) and HasRealData(ExpandConstant('{app}')) then begin
    if not Exec(AddQuotes(exe), '--verify-data --data "' + appData + '"',
        ExtractFilePath(exe), SW_HIDE, ewWaitUntilTerminated, rc) or (rc <> 0) then begin
      { شکست صحت‌سنجی مهاجرت: دادهٔ اصلی و نسخهٔ قدیمی دست‌نخورده‌اند؛
        نصب نیمه‌کاره نمی‌ماند — Rollback کامل + لغو نصب }
      RestoreExeBackup();
      UpgradeStateDelete();
      RestartServiceBestEffort('شکست صحت‌سنجی مهاجرت');
      MsgBox('صحت‌سنجی دادهٔ منتقل‌شده ناموفق بود.' + #13#10 +
        'هیچ داده‌ای حذف نشده است: نسخهٔ قدیمی دست‌نخورده و کپیِ تازه هم در ' + appData +
        ' موجود است.' + #13#10 +
        'نصب به نسخهٔ قبلی بازگردانده شد. دوباره تلاش کنید یا از بازیابی پشتیبان (VISTORA.exe --restore) استفاده کنید.',
        mbError, MB_OK);
      Log('Migration verify failed — install rolled back (old install intact).');
      Abort;
    end;
  end;
  if valOK and (InstallKind <> 'fresh') then
    UpgradeStateWrite('MIGRATION_COMPLETED');

  { (2.1.2 PHASE 2) اعتبارسنجی نصب جدید: هویت EXE نصب‌شده (نسخه) + صحت
    دیتابیس همین Data — پیش از راه‌اندازی سرویس و پیش از COMMIT }
  if InstallKind <> 'fresh' then begin
    valOK := False;
    if Exec(AddQuotes(exe), '--version', ExtractFilePath(exe), SW_HIDE,
        ewWaitUntilTerminated, rc) and (rc = 0) then
      valOK := True
    else
      LogStep('خطا: EXE نصب‌شده جدید اجرا نمی‌شود [VAL-EXE]');
    if valOK and HasRealData(ExpandConstant('{app}')) then begin
      if not Exec(AddQuotes(exe), '--verify-data --data "' + appData + '"',
          ExtractFilePath(exe), SW_HIDE, ewWaitUntilTerminated, rc) or (rc <> 0) then begin
        valOK := False;
        LogStep('خطا: صحت دیتابیس پس از نصب تأیید نشد [VAL-DATA]');
      end;
    end;
    if not valOK then begin
      RestoreExeBackup();
      UpgradeStateDelete();
      RestartServiceBestEffort('شکست اعتبارسنجی نصب');
      if not SetupIsSilent() then
        MsgBox('فایل‌های نسخهٔ جدید پس از نصب، درستی خودشان را نشان ندادند.' + #13#10 +
          'برای ایمنی داده‌ها، نصب به نسخهٔ قبلیِ سالم بازگردانده شد.' + #13#10 +
          'هیچ داده‌ای حذف نشده است. لطفاً دوباره تلاش کنید یا فایل Setup تازه‌ای دانلود کنید.',
          mbError, MB_OK);
      Log('Post-install validation failed — rolled back to previous EXE.');
      Abort;
    end;
    UpgradeStateWrite('VALIDATION_PASSED');
  end;
  { (2.1.2 PHASE 2) ورود به فاز بازگردانی سرویس — پیش از هر شروعِ سرویس:
    دروازهٔ ارتقای موتور حالت SERVICE_RESTORED را عبور می‌دهد تا سرویسِ
    بازگردانده‌شده/بازثبت‌شده بالا بیاید }
  if InstallKind <> 'fresh' then
    UpgradeStateWrite('SERVICE_RESTORED');

  { (2.1.2 PHASE 3) تغییر مسیر: بازثبت سرویس به مسیر جدید — پیش از حذف نصب
    قدیم. Helper = EXE نصب‌شدهٔ جدید؛ پس از بازثبت، نوع شروعِ اصلی سرویس
    بازگردانی می‌شود و در صورت فعال‌بودن قبلی، سرویس روشن می‌شود.
    شکست/لغو UAC = حفظ نصب قدیم (حذفش انجام نمی‌شود) + گزارش صریح؛
    سرویسِ بازمانده به مسیر قدیمِ سالم اشاره می‌کند (خطرناک نیست). }
  if PathChangeConfirmed and OldSvcOurs then begin
    SvcHelperExeOverride := exe;
    r := RunElevatedServiceOp('repair', appData, '');
    if r = '' then begin
      LogStep('سرویس به مسیر جدید بازثبت شد [SVC-REREG]');
      if (OldSvcStartType = 'manual') or (OldSvcStartType = 'disabled') then begin
        r := RunElevatedServiceOp('set-startup', appData, ' --start-type ' + OldSvcStartType);
        if r = '' then
          LogStep('نوع شروع سرویس به حالت اصلی بازگردانده شد: ' + OldSvcStartType + ' [SVC-STARTTYPE-RESTORED]')
        else
          LogStep('هشدار: بازگردانی نوع شروع سرویس ناموفق: ' + r);
      end;
      if OldSvcWasRunning then begin
        r := RunElevatedServiceOp('start-setup', appData, '');
        if (r = '') and ServiceStateIs('RUNNING') then
          LogStep('سرویس بازثبت‌شده در مسیر جدید راه‌اندازی شد [SVC-REREG-START]')
        else
          LogStep('هشدار: راه‌اندازی سرویس بازثبت‌شده ناموفق بود: ' + r + ' [SVC-REREG-START-FAILED]');
      end;
      OldSvcReregOK := True;
    end
    else begin
      LogStep('هشدار: بازثبت سرویس به مسیر جدید ناموفق: ' + r + ' [SVC-REREG-FAILED]');
      if not SetupIsSilent() then
        MsgBox('نصب در مسیر جدید کامل شد، اما بازثبت سرویس VISTORA به مسیر جدید ناموفق بود.' + #13#10 +
          'نصب قبلی (مسیر قدیم) دست‌نخورده نگه داشته شد؛ سرویس همچنان به آن مسیر اشاره می‌کند.' + #13#10 +
          'سرویس را بعداً از داخل برنامه (مدیریت ← سرور و شبکه) به مسیر جدید بازثبت کنید.',
          mbError, MB_OK);
    end;
  end;

  // حذف نصب قدیمی v1.x — فقط بعد از تأیید (یا وقتی نصب قدیم اصلاً داده نداشت)
  if LegacyRoot <> '' then begin
    if CopiedLegacyData then begin
      // کپی تأییدشده داریم → حذف کامل قدیم (برنامه + Data قدیم) با Uninstall.exe خودش
      if FileExists(AddBackslash(LegacyRoot) + '\Uninstall.exe') then begin
        Exec(AddQuotes(AddBackslash(LegacyRoot) + '\Uninstall.exe'),
          '--uninstall --purge-data --yes --silent', LegacyRoot,
          SW_HIDE, ewWaitUntilTerminated, rc);
        Sleep(4000); // Helper خودحذف پس از خروج
      end;
    end
    else begin
      // نصب قدیم داده نداشت یا Data جدید از قبل موجود بود → فقط برنامهٔ قدیم را تمیز کن
      if FileExists(AddBackslash(LegacyRoot) + '\Uninstall.exe') then
        Exec(AddQuotes(AddBackslash(LegacyRoot) + '\Uninstall.exe'),
          '--uninstall --silent', LegacyRoot, SW_HIDE, ewWaitUntilTerminated, rc);
      if DirExists(AddBackslash(LegacyRoot) + '\Data') and
         (not HasRealData(LegacyRoot)) then
        DelTree(AddBackslash(LegacyRoot) + '\Data', True, True, True);
    end;
  end;

  // حذف نصب قبلی VISTORA در مسیر دیگر — برنامه با unins خودش (Data فقط اگر کپی تأیید شد)
  { (2.1.2 PHASE 3) اگر سرویسِ نصب قدیم بازثبت نشد، حذف نصب قدیم انجام
    نمی‌شود — سرویس هنوز به فایل‌های آن مسیر اشاره می‌کند (حذف = سرویس شکسته) }
  if (PrevVistoraRoot <> '') and (not (OldSvcOurs and (not OldSvcReregOK))) then begin
    if FileExists(AddBackslash(PrevVistoraRoot) + '\unins000.exe') then
      Exec(AddQuotes(AddBackslash(PrevVistoraRoot) + '\unins000.exe'),
        '/VERYSILENT /SUPPRESSMSGBOXES', PrevVistoraRoot, SW_HIDE, ewWaitUntilTerminated, rc);
    if CopiedPrevData and DirExists(AddBackslash(PrevVistoraRoot) + '\Data') then
      DelTree(AddBackslash(PrevVistoraRoot) + '\Data', True, True, True);
  end;

  { (2.1.2 PHASE 2) بازگردانی سرویس — فقط اگر قبل از نصب فعال بود (شکست
    راه‌اندازی جدا از موفقیت نصب گزارش می‌شود) }
  if InstallKind <> 'fresh' then begin
    if SvcOurs and SvcWasRunning then
      restartOK := RestartServiceBestEffort('پایان ارتقا')
    else begin
      restartOK := True;
      if SvcOurs then
        LogStep('سرویس قبل از نصب متوقف بود — بدون تغییر (Stopped) باقی ماند [SVC-KEPT-STOPPED]');
    end;
    if not restartOK and (not SetupIsSilent()) then
      MsgBox('نصب با موفقیت انجام شد، اما راه‌اندازی مجدد سرویس VISTORA ناموفق بود.' + #13#10 +
        'سرویس را از services.msc دستی اجرا کنید (VISTORA Server).', mbError, MB_OK);
  end;

  { (2.1.2 PHASE 2) COMMIT — نقطهٔ بی‌بازگشت: فقط اکنون پشتیبان Rollback
    EXE حذف می‌شود (رفع حذف زودهنگام .previous) و ژورنال پایان می‌یابد }
  if ExeBackupPath <> '' then begin
    if DeleteFile(ExeBackupPath) then
      LogStep('COMMIT: پشتیبان EXE قدیمی حذف شد [UPG-COMMIT]')
    else
      LogStep('هشدار: حذف پشتیبان EXE ناموفق — UninstallDelete آن را پاک می‌کند');
  end;
  UpgradeStateDelete();
  InstallSucceeded := True;
  LogStep('نصب کامل و COMMIT شد [UPG-COMMITTED]');

  { (۳.۰ Server-Only) نصب Windows Service از خود نصاب — یک UAC، سپس شروع سرویس.
    لغو UAC = نصب برنامه کامل می‌ماند؛ سرویس بعداً از Wizard گام «راه‌اندازی»
    یا پنل مدیریت قابل نصب است (رفع بده‌بستان، نه شکست نصب). }
  if WizardIsTaskSelected('installservice') and (not ServiceExistsAny()) then begin
    r := RunElevatedServiceOp('install', appData, '');
    if r = '' then begin
      LogStep('سرویس VISTORA نصب شد [SVC-INSTALL]');
      r := RunElevatedServiceOp('start', appData, '');
      if r = '' then
        LogStep('سرویس VISTORA شروع شد [SVC-START]')
      else
        LogStep('هشدار: شروع سرویس ناموفق: ' + r + ' [SVC-START-FAILED]');
    end
    else if r = 'UAC_CANCELLED' then
      LogStep('نصب سرویس رد شد (UAC لغو شد) — بعداً از Wizard/پنل نصب کنید [SVC-SKIPPED]')
    else
      LogStep('هشدار: نصب سرویس ناموفق: ' + r + ' [SVC-INSTALL-FAILED]');
  end
  else if WizardIsTaskSelected('installservice') then
    LogStep('سرویس از قبل موجود بود — نصب مجدد نشد [SVC-EXISTS]');

  { (۳.۰) قاعدهٔ فایروال پورت پیش‌فرض ۴۷۷۰۰ (شبکهٔ خصوصی) — Wizard در صورت
    تغییر پورت، قاعدهٔ نهایی را می‌سازد؛ این کار فقط شروع امن است. }
  if WizardIsTaskSelected('firewallrule') then begin
    r := RunElevatedFirewallOp('add', 47700);
    if r = '' then
      LogStep('قاعدهٔ فایروال پورت 47700 ساخته شد [FW-ADD]')
    else if r = 'UAC_CANCELLED' then
      LogStep('قاعدهٔ فایروال رد شد (UAC لغو شد) [FW-SKIPPED]')
    else
      LogStep('هشدار: ساخت قاعدهٔ فایروال ناموفق: ' + r + ' [FW-ADD-FAILED]');
  end;
end;

{ ---------- ۳) پایان نصب: لاگ خلاصه + پاک‌سازی پشتیبان EXE ---------- }

procedure DeinitializeSetup();
var
  i: Integer;
begin
  if LogLines <> nil then begin
    Log('VISTORA: --- خلاصهٔ گام‌ها ---');
    for i := 0 to LogLines.Count - 1 do
      Log('VISTORA: ' + LogLines[i]);
    Log('VISTORA: --- پایان ---');
  end;
  { (2.1.2 PHASE 2) شکست/لغو نصب پس از شروع کپی فایل‌ها (لغو کاربر، خطای
    دیسک، کرش کنترل‌شدهٔ Inno): نصب نیمه‌کاره نمی‌ماند — EXE قبلی از پشتیبان
    بازگردانی می‌شود، سرویس (اگر فعال بود) دوباره روشن می‌شود و ژورنال
    پاک می‌شود. توجه: مسیرهای لغو در PrepareToInstall خودشان بازیابی
    کرده‌اند (UpgStateActive=False) و این‌جا کاری برایشان نمی‌ماند. }
  if (not InstallSucceeded) and UpgStateActive then begin
    Log('VISTORA: نصب ناتمام پایان یافت — بازگردانی به نسخهٔ قبلی');
    RestoreExeBackup();
    UpgradeStateDelete();
    RestartServiceBestEffort('شکست نصب');
  end;
end;

{ ---------- InitializeSetup: بلوکهٔ Downgrade (الحاقیه A §۴) ---------- }

function InitializeSetup(): Boolean;
var
  allow: Boolean;
  mtx: Longint;
begin
  Result := True;
  { (2.1.2 PHASE 2) قفل تک‌نصاب: دو Installer هم‌زمان ممنوع — mutex ویندوز
    (مرگ فرایند قفل را آزاد می‌کند؛ هیچ قفلِ یتیم نمی‌ماند) }
  mtx := CreateMutexW(0, False, 'Local\\VISTORA-Setup-2A3F5E21-9C47-4B6A-8E2D-1F0A5C93B7D4');
  if (mtx <> 0) and (GetLastErrorW() = ERROR_ALREADY_EXISTS_MUTEX) then begin
    Log('VISTORA: نصاب دیگری از قبل در حال اجراست — نصاب دوم مسدود شد (mutex)');
    if not SetupIsSilent() then
      MsgBox('نصاب VISTORA از قبل در حال اجراست.' + #13#10 +
        'لطفاً پنجرهٔ نصاب دیگر را کامل کنید یا ببندید، بعد دوباره تلاش کنید.' + #13#10 +
        'اگر نصب قبلی نیمه‌کاره رها شده، همین نصاب جدید آن را تشخیص و بازیابی می‌کند.',
        mbError, MB_OK);
    Result := False;
    Exit;
  end;
  DetectInstallState();
  if InstallKind <> 'downgrade' then Exit;
  allow := HasParam('ALLOWDOWNGRADE');
  if allow then begin
    LogStep('هشدار: Downgrade اضطراری با پارامتر صریح ALLOWDOWNGRADE');
    if not SetupIsSilent() then
      Result := MsgBox('شما در حال نصب نسخهٔ قدیمی‌تر هستید!' + #13#10#13#10 +
        'نسخهٔ نصب‌شدهٔ فعلی: ' + PrevVersion + #13#10 +
        'نسخهٔ Installer: {#VistoraVer}' + #13#10#13#10 +
        'پیش از ادامه، از دیتابیس و تنظیمات پشتیبان تهیه می‌شود، اما مهاجرت‌های دیتابیسِ نسخهٔ جدید ممکن است قابل بازگشت نباشند.' + #13#10#13#10 +
        'مطمئنید ادامه می‌کنید؟', mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES;
    Exit;
  end;
  if SetupIsSilent() then begin
    Log('VISTORA: نصب رد شد — Downgrade بدون پارامتر ALLOWDOWNGRADE مجاز نیست');
  end else begin
    MsgBox('نصب نسخهٔ قدیمی‌تر مجاز نیست.' + #13#10#13#10 +
      'نسخهٔ نصب‌شدهٔ فعلی: ' + PrevVersion + #13#10 +
      'نسخهٔ این Installer: {#VistoraVer}' + #13#10#13#10 +
      'برای ارتقا، آخرین نسخهٔ VISTORA را از صفحهٔ انتشار رسمی دانلود کنید.' + #13#10 +
      'اگر Downgrade اضطراری لازم است، Installer را با پارامتر «/ALLOWDOWNGRADE» اجرا کنید (پشتیبان‌گیری خودکار انجام می‌شود).',
      mbError, MB_OK);
  end;
  Result := False;
end;

{ ---------- حذف برنامه (سیاست Data بدون تغییر — §۱۳) ---------- }

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  appData, exe: String;
  rc: Integer;
  wantDelete: Boolean;
begin
  // ۱) پیش از حذف فایل‌ها: سرویس و موتور در حال اجرا باید تمیز خاموش شوند
  if CurUninstallStep = usUninstall then
  begin
    // سرویس: اگر متعلق به همین مسیر است و فعال است → توقف SCM
    // (2.1.2 PHASE 1) همان توقف ۹-گامی؛ برای کاربر استاندارد در صورت لزوم
    // پنجرهٔ UAC می‌آید؛ شکست توقف = لغو حذف (به‌جای حذف نیمه‌کاره).
    // در Silent (اتوماسیون/مهاجرت) فقط لاگ — رفتار 2.1.1 حفظ شده است.
    { در حالت حذف‌کننده، Helper = EXE نصب‌شده (پیش از حذف فایل‌ها) }
    SvcHelperExeOverride := ExpandConstant('{app}\VISTORA\VISTORA.exe');
    DetectServiceState();
    if SvcOurs and SvcWasRunning then begin
      if not StopServiceGracefully(AppDataRoot()) then begin
        if ServiceStateIs('STOPPED') then
          LogStep('حذف: سرویس در مهلت متوقف شد')
        else if UninstallSilent() then
          LogStep('حذف Silent: توقف سرویس نرسید — ادامهٔ حذف (فایل قفل‌شده ممکن است به تعویق بیفتد)')
        else begin
          if SvcStopUacCancelled then
            MsgBox('پنجرهٔ تأیید مدیر (UAC) لغو شد.' + #13#10 +
              'برای حفاظت از داده‌ها، حذف برنامه لغو شد و هیچ فایلی تغییر نکرده است.' + #13#10 +
              'سرویس VISTORA را از services.msc دستی متوقف کنید و دوباره تلاش کنید.', mbError, MB_OK)
          else
            MsgBox('سرویس VISTORA در مهلت متوقف نشد.' + #13#10 +
              'برای جلوگیری از حذف نیمه‌کاره، حذف لغو شد.' + #13#10 +
              'سرویس را از services.msc دستی متوقف کنید و دوباره تلاش کنید.', mbError, MB_OK);
          LogStep('حذف: توقف سرویس ناموفق — حذف لغو شد');
          Abort;
        end;
      end;
    end;
    exe := ExpandConstant('{app}\VISTORA\VISTORA.exe');
    appData := AppDataRoot();
    StopEngineOn(exe, appData);

    { (۳.۰) سرویس ویندوز + قاعدهٔ فایروال — پیش از حذف فایل‌ها (EXE Helper
      هنوز موجود است). بدون حذف سرویس، سرویسِ یتیم به EXE حذف‌شده اشاره
      می‌کند. پیش‌فرض = حذف؛ Silent فقط گزارش می‌کند (UAC در Silent ممکن
      نیست — محدودیت مستند). }
    if SvcOurs then begin
      if UninstallSilent() then
        Log('Uninstall(silent): سرویس VISTORA حذف نشد — با sc delete VISTORA دستی حذف کنید')
      else if MsgBox('سرویس ویندوز VISTORA هم حذف شود؟' + #13#10#13#10 +
          'برنامه در حال حذف است؛ نگه‌داشتن سرویس معنا ندارد (به فایل حذف‌شده اشاره می‌کند).' + #13#10 +
          'پنجرهٔ تأیید مدیر (UAC) باز می‌شود.',
          mbConfirmation, MB_YESNO or MB_DEFBUTTON1) = IDYES then
      begin
        if RunElevatedServiceOp('remove', appData, '') = '' then
          Log('Uninstall: سرویس VISTORA حذف شد')
        else
          Log('Uninstall: حذف سرویس ناموفق — از services.msc دستی حذف کنید');
      end;
    end;
    if (not UninstallSilent()) then begin
      if MsgBox('قاعدهٔ فایروال VISTORA (پورت 47700) هم حذف شود؟',
          mbConfirmation, MB_YESNO or MB_DEFBUTTON1) = IDYES then begin
        if RunElevatedFirewallOp('remove', 47700) = '' then
          Log('Uninstall: قاعدهٔ فایروال حذف شد')
        else
          Log('Uninstall: حذف قاعدهٔ فایروال ناموفق (از فایروال ویندوز دستی حذف کنید)');
      end;
    end;
    Exit;
  end;

  // ۲) پس از حذف فایل‌ها: پاک‌سازی سرویس/فایروال + سیاست داده — پیش‌فرض حفظ (§۱۳ + ۳.۰)
  if CurUninstallStep = usPostUninstall then
  begin
    appData := AppDataRoot();

    if not DirExists(appData) then
      Exit;
    if UninstallSilent() then
    begin
      // Silent: همیشه حفظ می‌شود (بدون هیچ پرسش) — خروجی تمیز اتوماسیون
      Log('Uninstall: Data preserved (silent mode) at ' + appData);
      Exit;
    end;
    if MsgBox('حذف برنامه انجام شد.' + #13#10#13#10 +
        'داده‌های شما (محصولات، عکس‌ها، تنظیمات) در این مسیر «حفظ» می‌شوند:' + #13#10 +
        appData + #13#10#13#10 +
        'اگر مطمئنید دیگر چیزی نمی‌خواهید، می‌توانید داده‌ها را هم کامل حذف کنید.' + #13#10 +
        'حذف کامل داده‌ها؟',
        mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDNO then
    begin
      Log('Uninstall: Data preserved at ' + appData);
      Exit;
    end;
    wantDelete := MsgBox('هشدار: این کار «همهٔ» داده‌های ویستورا را برای همیشه حذف می‌کند:' + #13#10 +
      appData + #13#10#13#10 +
      'این عمل قابل بازگشت نیست. پیش از تأیید، از داخل برنامه پشتیبان ZIP تهیه کنید.' + #13#10#13#10 +
      'همچنان حذف کامل انجام شود؟',
      mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES;
    if wantDelete then
    begin
      if DelTree(appData, True, True, True) then
        Log('Uninstall: Data fully removed at ' + appData)
      else
        MsgBox('حذف کامل داده‌ها ناموفق بود — پوشهٔ Data باقی مانده است:' + #13#10 +
          appData + #13#10 + 'می‌توانید آن را دستی حذف کنید.', mbError, MB_OK);
    end;
  end;
end;
