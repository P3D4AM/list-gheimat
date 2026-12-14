; vistora.iss — VISTORA-Setup (نصاب رسمی و عمومی محصول — Inno Setup)
; ============================================================================
; معماری (VISTORA-PLAN.md §۴ و §۵):
;
;   %LOCALAPPDATA%\VISTORA\            ← {app} = ریشهٔ نصب (انتخابی کاربر)
;       VISTORA\VISTORA.exe            ← فایل‌های برنامه (هرگز Data داخلش نیست)
;       VISTORA\install.marker          ← قرارداد مسیر Data موتور (../Data)
;       Data\                           ← دادهٔ کاربر — در لاگ نصب «ثبت نمی‌شود»
;       unins000.exe
;
;   • per-user (بدون Administrator)؛ سرویس/فایروال فقط هنگام استفاده،
;     از داخل برنامه و فقط همان عملیات با UAC.
;   • ارتقا: موتور تمیز متوقف می‌شود؛ فقط فایل‌های برنامه عوض می‌شوند؛
;     Data هرگز لمس نمی‌شود.
;   • حذف: پیش‌فرض = حفظ Data؛ حذف کامل داده فقط با انتخاب صریح کاربر و
;     تأیید دوم (هرگز در حالت Silent رخ نمی‌دهد).
;   • مهاجرت نصب قدیمی ListGheimat (v1.5–v1.7): توقف موتور قدیم ← کپی
;     Data (robocopy) ← صحت‌سنجی با EXE جدید (--verify-data) ← فقط پس از
;     تأیید، حذف کامل نصب قدیمی با Uninstall.exe خودش (قرارداد موجود).
;     هر شکست = توقف با گزارش؛ نصب قدیمی همیشه تا تأیید نهایی دست‌نخورده.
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
; توقف/راه‌اندازی برنامهٔ در حال اجرا را خودمان (تمیز، با پروتکل موتور)
; انجام می‌دهیم — نه با Restart Manager
CloseApplications=no
RestartApplications=no
OutputDir=..\dist
OutputBaseFilename=VISTORA-Setup-win64-v{#VistoraVer}

[Tasks]
; §۱۱: میان‌برها به‌طور پیش‌فرض روشن‌اند (بدون flag غیرفعال‌سازی)
Name: "desktopicon"; Description: "میان‌بر دسکتاپ (توصیه‌شده)"; GroupDescription: "میان‌برهای اضافه:"
Name: "startmenuicon"; Description: "میان‌بر منوی استارت"; GroupDescription: "میان‌برهای اضافه:"

[Files]
; پیلود از Build پر می‌شود (tools/build_inno.sh / CI): payload\VISTORA.exe
Source: "payload\VISTORA.exe"; DestDir: "{app}\VISTORA"; Flags: ignoreversion; BeforeInstall: UpdateInstallLog
Source: "payload\README.txt"; DestDir: "{app}\VISTORA"; Flags: ignoreversion
Source: "install.marker"; DestDir: "{app}\VISTORA"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\VISTORA\ویستورا VISTORA"; Filename: "{app}\VISTORA\VISTORA.exe"; WorkingDir: "{app}\VISTORA"; Parameters: "--data ""{app}\Data"""; IconFilename: "{app}\VISTORA\VISTORA.exe"; Tasks: startmenuicon
Name: "{autodesktop}\ویستورا VISTORA"; Filename: "{app}\VISTORA\VISTORA.exe"; WorkingDir: "{app}\VISTORA"; Parameters: "--data ""{app}\Data"""; IconFilename: "{app}\VISTORA\VISTORA.exe"; Tasks: desktopicon
; نمونهٔ کنترل ASCII برای تشخیص — اگر این سالم و فارسی خالی بود، مشکل نام‌گذاری است
Name: "{autodesktop}\VISTORA-probe"; Filename: "{app}\VISTORA\VISTORA.exe"; WorkingDir: "{app}\VISTORA"; Parameters: "--data ""{app}\Data"""; IconFilename: "{app}\VISTORA\VISTORA.exe"; Tasks: desktopicon

[Run]
; اجرای برنامه پس از نصب (گزینهٔ تیک‌دار صفحهٔ پایان؛ در Silent رد می‌شود)
Filename: "{app}\VISTORA\VISTORA.exe"; WorkingDir: "{app}\VISTORA"; Parameters: "--data ""{app}\Data"""; Description: "اجرای ویستورا"; Flags: postinstall nowait skipifsilent

[Languages]
Name: "en"; MessagesFile: "compiler:Default.isl"

[Messages]
; فارس‌سازی صفحات کلیدی ویزارد (بقیهٔ متن‌های فرعی انگلیسی استاندارد Inno می‌مانند)
WelcomeLabel1=به نصب ویستورا خوش آمدید
WelcomeLabel2=این نصب‌کننده، [name/ver] را روی رایانهٔ شما نصب می‌کند.%n%nتوصیه می‌شود پیش از ادامه، نسخهٔ قبلی برنامه را از منوی ترِی (کنار ساعت) کاملاً ببندید.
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
ButtonCancel=&لغو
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

var
  LegacyRoot: String;      // ریشهٔ نصب قدیمی v1.x ('' = موجود نیست)
  PrevVistoraRoot: String; // ریشهٔ نصب قبلی VISTORA در مسیر دیگر (تغییر مسیر نصب)
  CopiedLegacyData: Boolean; // در «این اجرا» کپی Data قدیم انجام و تأیید شد
  CopiedPrevData: Boolean;   // در «این اجرا» کپی Data نصب قبلی (تغییر مسیر) شد

{ ---------- کمکی‌ها ---------- }

function AppDataRoot(): String;
begin
  Result := ExpandConstant('{app}\Data');
end;

function HasRealData(root: String): Boolean;
begin
  Result := FileExists(AddBackslash(root) + 'Data\database\list-gheimat.db');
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
  // نقطهٔ هوک برای لاگ گام‌ها در نسخه‌های بعد (فعلاً عمداً خالی)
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

{ ---------- ۱) پیش از کپی فایل‌ها: توقف موتورها + کپی Data (اگر لازم) ---------- }

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  appData, legacyData, prevData: String;
begin
  Result := '';
  appData := AppDataRoot();
  CopiedLegacyData := False;
  CopiedPrevData := False;

  LegacyRoot := DetectLegacyRoot();
  PrevVistoraRoot := '';
  if RegQueryStringValue(HKCU,
      'Software\Microsoft\Windows\CurrentVersion\Uninstall\{#VistoraAppId}_is1',
      'InstallLocation', PrevVistoraRoot) and
     DirExists(PrevVistoraRoot) and
     (Lowercase(RemoveBackslash(PrevVistoraRoot)) <> Lowercase(RemoveBackslash(ExpandConstant('{app}')))) then
  begin
    // تغییر مسیر نصب VISTORA: Data قبلی منتقل می‌شود (§۱۴)
    StopEngineOn(PrevVistoraRoot + '\VISTORA\VISTORA.exe', PrevVistoraRoot + '\Data');
  end
  else
    PrevVistoraRoot := '';

  // توقف موتور همین مسیر (ارتقای هم‌مسیر)
  StopEngineOn(ExpandConstant('{app}\VISTORA\VISTORA.exe'), appData);

  // توقف موتور قدیمی v1.x
  legacyData := '';
  if LegacyRoot <> '' then
  begin
    legacyData := AddBackslash(LegacyRoot) + 'Data';
    StopEngineOn(AddBackslash(LegacyRoot) + 'ListGheimat\ListGheimat.exe', legacyData);
  end;

  // کپی Data — فقط وقتی مقصد خالی است (idempotent؛ تعارض = بدون حذف)
  if (LegacyRoot <> '') and HasRealData(LegacyRoot) and (not HasRealData(ExpandConstant('{app}'))) then
  begin
    if not RobocopyTree(legacyData, appData) then
    begin
      Result := 'کپی داده‌های نسخهٔ قدیمی به مسیر جدید ناموفق بود.' + #13#10 +
        'نصب متوقف شد؛ نسخهٔ قدیمی و داده‌های شما دست‌نخورده باقی مانده‌اند.' + #13#10 +
        'مسیرها: ' + legacyData + '  ←  ' + appData;
      Exit;
    end;
    CopiedLegacyData := True;
  end;

  if (PrevVistoraRoot <> '') and HasRealData(PrevVistoraRoot) and (not HasRealData(ExpandConstant('{app}'))) then
  begin
    prevData := AddBackslash(PrevVistoraRoot) + 'Data';
    if not RobocopyTree(prevData, appData) then
    begin
      Result := 'کپی داده‌ها از مسیر نصب قبلی VISTORA ناموفق بود.' + #13#10 +
        'نصب متوقف شد؛ داده‌های شما در مسیر قبلی دست‌نخورده است.' + #13#10 +
        'مسیرها: ' + prevData + '  ←  ' + appData;
      Exit;
    end;
    CopiedPrevData := True;
  end;
end;

{ ---------- ۲) پس از نصب فایل‌ها: صحت‌سنجی + پاک‌سازی قدیم ---------- }

procedure CurStepChanged(CurStep: TSetupStep);
var
  rc: Integer;
  exe, appData: String;
begin
  if CurStep <> ssPostInstall then
    Exit;
  exe := ExpandConstant('{app}\VISTORA\VISTORA.exe');
  appData := AppDataRoot();

  // صحت‌سنجی کپی Data با خود EXE جدید (§۱۴: هر حذفی فقط بعد از تأیید)
  if (CopiedLegacyData or CopiedPrevData) and HasRealData(ExpandConstant('{app}')) then
  begin
    if not Exec(AddQuotes(exe), '--verify-data --data "' + appData + '"',
        ExtractFilePath(exe), SW_HIDE, ewWaitUntilTerminated, rc) or (rc <> 0) then
    begin
      { شکست صحت‌سنجی = توقف با گزارش صریح؛ نصب قدیمی دست‌نخورده می‌ماند }
      MsgBox('صحت‌سنجی دادهٔ منتقل‌شده ناموفق بود.' + #13#10 +
        'هیچ داده‌ای حذف نشده است: نسخهٔ قدیمی دست‌نخورده و کپیِ تازه هم در ' + appData +
        ' موجود است.' + #13#10 +
        'نصب را دوباره اجرا کنید یا از بازیابی پشتیبان (VISTORA.exe --restore) استفاده کنید.',
        mbError, MB_OK);
      Log('Migration verify failed — aborting install (old install intact).');
      Abort;
    end;
  end;

  // حذف نصب قدیمی v1.x — فقط بعد از تأیید (یا وقتی نصب قدیم اصلاً داده نداشت)
  if LegacyRoot <> '' then
  begin
    if CopiedLegacyData then
    begin
      // کپی تأییدشده داریم → حذف کامل قدیم (برنامه + Data قدیم) با Uninstall.exe خودش
      if FileExists(AddBackslash(LegacyRoot) + '\Uninstall.exe') then
      begin
        Exec(AddQuotes(AddBackslash(LegacyRoot) + '\Uninstall.exe'),
          '--uninstall --purge-data --yes --silent', LegacyRoot,
          SW_HIDE, ewWaitUntilTerminated, rc);
        Sleep(4000); // Helper خودحذف پس از خروج
      end;
    end
    else
    begin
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
  if PrevVistoraRoot <> '' then
  begin
    if FileExists(AddBackslash(PrevVistoraRoot) + '\unins000.exe') then
      Exec(AddQuotes(AddBackslash(PrevVistoraRoot) + '\unins000.exe'),
        '/VERYSILENT /SUPPRESSMSGBOXES', PrevVistoraRoot, SW_HIDE, ewWaitUntilTerminated, rc);
    if CopiedPrevData and DirExists(AddBackslash(PrevVistoraRoot) + '\Data') then
      DelTree(AddBackslash(PrevVistoraRoot) + '\Data', True, True, True);
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  appData, exe: String;
  rc: Integer;
  wantDelete: Boolean;
begin
  // ۱) پیش از حذف فایل‌ها: موتور در حال اجرا باید تمیز خاموش شود
  if CurUninstallStep = usUninstall then
  begin
    exe := ExpandConstant('{app}\VISTORA\VISTORA.exe');
    appData := AppDataRoot();
    StopEngineOn(exe, appData);
    Exit;
  end;

  // ۲) پس از حذف فایل‌ها: سیاست داده — پیش‌فرض حفظ (§۱۳)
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
