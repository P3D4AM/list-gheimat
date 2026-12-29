// svcpath.go — (مأموریت 2.1.2 PHASE 1) اعتبارسنجی مالکیت سرویس از روی ImagePath
//
// زمینه: نصاب Inno با PrivilegesRequired=lowest اجرا می‌شود؛ برای توقف/
// راه‌اندازی سرویس ویندوز به‌عنوان کاربر استاندارد، همان EXE محصول
// («Helper امضاشدنی» — پیلود نصاب) با فعل runas اجرا می‌شود
// (--service-op stop-setup / start-setup). اصل «فقط مدیریت سرویس، نه فرمان
// دلخواه» علاوه بر فهرست سفید فعل‌ها، به اعتبارسنجی هدف هم نیاز دارد:
// سرویسِ VISTORA فقط وقتی دست می‌خورد که واقعاً متعلق به همین نصب باشد —
// یعنی EXE سرویس داخل ریشهٔ برنامه و پارامتر --data آن با Data همین
// نصب یکی باشد. این فایل مستقل از سیستم‌عامل است تا روی لینوکس هم
// واحد-تست شود؛ فراخوانندهٔ آن svc_mgmt_windows.go است.
package main

import (
        "fmt"
        "os"
        "path/filepath"
        "strings"
)

/* serviceExeOverride — مسیر EXE «نصب‌شده» که Helper نصاب با --service-exe پاس می‌دهد.
   برای نصب‌هایی که Data بیرون از ریشهٔ نصب است (Program Files + ProgramData)
   تنها مرجع درست مسیر EXE همین است. خالی = در دسترس نیست (فراخوانی دستی). */
var serviceExeOverride string

/*
serviceBinaryForRoot — مسیر EXE «نصب‌شده» از روی ریشهٔ Data.

چیدمان رسمی نصاب:

        {app}\VISTORA\VISTORA.exe   ← فایل برنامه
        {app}\Data\                  ← ریشهٔ داده (root)
        {app}\VISTORA\install.marker ← dataDir=..\Data

پس از نصب، EXE همیشه در {app}\VISTORA\VISTORA.exe است؛ ImagePath سرویس باید
به همین مسیر پایدار اشاره کند، نه به Helper موقت نصاب ({tmp}\VISTORA.exe)
که در پایان نصب حذف می‌شود.

خروجی خالی یعنی چیدمان رسمی پیدا نشد (مثلاً --data سفارشی بیرون از نصب)؛
در آن حالت فراخواننده به os.Executable() برمی‌گردد.
*/
func serviceBinaryForRoot(root string) string {
        app := filepath.Dir(strings.TrimRight(root, `/\`))
        if app == "" || app == "." {
                return ""
        }
        cand := filepath.Join(app, "VISTORA", "VISTORA.exe")
        if st, err := os.Stat(cand); err == nil && !st.IsDir() {
                return cand
        }
        return ""
}

/*
splitCmdLine — توکن‌بندی خط فرمان ویندوز (پشتیبانی از "..." و بدون ”)

        شکل سادهٔ قواعد CommandLineToArgvW برای ImagePath سرویس کافی است:
        درون گیومه فاصله معنا ندارد؛ گیومهٔ تکی حذف می‌شود.
*/
func splitCmdLine(s string) []string {
        var toks []string
        i := 0
        for i < len(s) {
                for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
                        i++
                }
                if i >= len(s) {
                        break
                }
                var b strings.Builder
                inQuote := false
                for i < len(s) {
                        c := s[i]
                        if c == '"' {
                                inQuote = !inQuote
                                i++
                                continue
                        }
                        if (c == ' ' || c == '\t') && !inQuote {
                                break
                        }
                        b.WriteByte(c)
                        i++
                }
                if b.Len() > 0 {
                        toks = append(toks, b.String())
                }
        }
        return toks
}

/*
normWinPath — نرمال‌سازی مسیر ویندوز برای مقایسهٔ مستقل از OS:

        \ → / ، حروف کوچک، بدون اسلش انتهایی (مقایسهٔ «C:\A\B» و «c:/a/b»)
*/
func normWinPath(p string) string {
        p = strings.ReplaceAll(p, `\`, "/")
        p = strings.ToLower(p)
        for len(p) > 1 && strings.HasSuffix(p, "/") {
                p = p[:len(p)-1]
        }
        return p
}

/*
binPathOwnedByRoot — اثبات مالکیت سرویس به یک نصب مشخص.

        bin = ImagePath سرویس (مثل «C:\…\VISTORA\VISTORA.exe --server --data C:\…\Data»)،
        appRoot = ریشهٔ نصب (پوشهٔ VISTORA شامل EXE)، root = پوشهٔ Data همین نصب.
        خطا یعنی «این سرویس متعلق به این نصب نیست» → عملیات رد می‌شود.
*/
func binPathOwnedByRoot(bin, appRoot, root string) error {
        if strings.TrimSpace(bin) == "" {
                return fmt.Errorf("ImagePath سرویس خالی است")
        }
        toks := splitCmdLine(bin)
        if len(toks) == 0 {
                return fmt.Errorf("ImagePath سرویس ناقص است: %s", bin)
        }
        exe := toks[0]
        appLow := normWinPath(appRoot) + "/"
        /* (۳.۱) دو اثبات مالکیت معتبر: EXE داخل ریشهٔ نصب (چیدمان per-user
           که Data کنار EXE است) یا EXE همان مسیری که نصاب با --service-exe
           داده (نصب Program Files که Data در ProgramData است). */
        if !strings.HasPrefix(normWinPath(exe), appLow) {
                if serviceExeOverride == "" || normWinPath(exe) != normWinPath(serviceExeOverride) {
                        return fmt.Errorf("سرویس VISTORA متعلق به این نصب نیست — فایل اجرایی سرویس بیرون از ریشهٔ نصب است (ImagePath: %s)", bin)
                }
        }
        for i := 1; i+1 < len(toks); i++ {
                if strings.EqualFold(toks[i], "--data") {
                        if normWinPath(toks[i+1]) != normWinPath(root) {
                                return fmt.Errorf("سرویس VISTORA متعلق به این نصب نیست — مسیر Data سرویس با Data این نصب یکی نیست (ImagePath: %s)", bin)
                        }
                        return nil
                }
        }
        return fmt.Errorf("در ImagePath سرویس مسیر Data مشخص نیست (ImagePath: %s)", bin)
}

/*
svcSetupHelperActions — فعل‌های مجاز Helper نصاب (فهرست سفید؛ هر فعل

        دیگر با پیام صریح رد می‌شود — «نه فرمان دلخواه»)
*/
var svcSetupHelperActions = map[string]bool{
        "stop-setup":  true,
        "start-setup": true,
}

func isSvcSetupHelperAction(action string) bool {
        return svcSetupHelperActions[action]
}
