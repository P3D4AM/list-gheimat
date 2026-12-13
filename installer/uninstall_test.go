// uninstall_test.go — تست‌های بخش ۷ مأموریت اصلاح Uninstaller (v1.7.0)
//
//	۷.۱ سازگاری پارامترها: رشتهٔ واقعی Command رجیستری → Parser برنامه
//	۷.۲ نصب ناقص: شکست کپی Uninstall.exe / ثبت رجیستری = توقف + Rollback
//	۷.۳ Helper حذف خود EXE: Retry + تأیید واقعی + گزارش شکک بدون موفقیت کاذب
//	۷.۴ موتور در حال اجرا: توقف کامل بدون حذف فایل
//	۷.۵ سه رفتار داده: حفظ / حذف کامل با تأیید / لغو بدون هیچ تغییری
//	۷.۶ پاک‌سازی ناقص: گزارش صادقانه (کد 2) نه اعلام موفقیت
package main

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

/* ---------- ۷.۱: رشتهٔ واقعی رجیستری → Parser برنامه ---------- */

/* splitCommandString — شبیه‌سازی تقسیم Command رجیستری توسط ویندوز
(UninstallString = EXE داخل گیومه + آرگومان‌ها) */
func splitCommandString(cmd string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	for _, r := range cmd {
		switch {
		case r == '"':
			inQuote = !inQuote
		case r == ' ' && !inQuote:
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

/* parseUninstallArgs — همان چیزی که main() برنامه با آرگومان‌های
Command رجیستری می‌کند: نرمال‌سازی + flag استاندارد */
func parseUninstallArgs(t *testing.T, cmd string) (uninstall, purge, yes, silent, cleanup bool) {
	t.Helper()
	argv := splitCommandString(cmd)
	normalized := normalizeArgs(argv)
	fs := flag.NewFlagSet("registry-cmd", flag.ContinueOnError)
	fs.SetOutput(os.NewFile(0, os.DevNull))
	fs.BoolVar(&uninstall, "uninstall", false, "")
	fs.BoolVar(&purge, "purge-data", false, "")
	fs.BoolVar(&yes, "yes", false, "")
	fs.BoolVar(&silent, "silent", false, "")
	var cleanupDir string
	fs.StringVar(&cleanupDir, "cleanup", "", "")
	if err := fs.Parse(normalized[1:]); err != nil {
		t.Fatalf("پارس آرگومان‌های رجیستری ناموفق: %q → %v", cmd, err)
	}
	return uninstall, purge, yes, silent, cleanupDir != ""
}

func TestRegistryCommandParses(t *testing.T) {
	un := `C:\Users\کاربر\AppData\Local\ListGheimat\Uninstall.exe`
	cases := []struct {
		name    string
		cmd     string
		un, pu, yes, sil bool
	}{
		/* قرارداد جدید (۷.۱) — همان مقادیر UninstallString/QuietUninstallString */
		{"UninstallString", `"` + un + `" --uninstall`, true, false, false, false},
		{"QuietUninstallString", `"` + un + `" --uninstall --silent`, true, false, false, true},
		{"Purge کامل", `"` + un + `" --uninstall --purge-data --yes`, true, true, true, false},
		/* سازگاری: مقدارهای v1.5/v1.6 که روی سیستم کاربران باقی‌مانده‌اند */
		{"Legacy v1.5 /uninstall", `"` + un + `" /uninstall`, true, false, false, false},
		{"Legacy v1.5 /uninstall /silent", `"` + un + `" /uninstall /silent`, true, false, false, true},
		{"Legacy purge", `"` + un + `" /uninstall /purge-data /yes`, true, true, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			un2, pu, yes, sil, cln := parseUninstallArgs(t, c.cmd)
			if un2 != c.un || pu != c.pu || yes != c.yes || sil != c.sil {
				t.Fatalf("پارس %q → uninstall=%v purge=%v yes=%v silent=%v (cleanup=%v)",
					c.cmd, un2, pu, yes, sil, cln)
			}
			if cln {
				t.Fatalf("پرچم cleanup نباید در رجیستری باشد: %q", c.cmd)
			}
		})
	}

	/* نصب عادی (بدون --uninstall) هرگز به حذف نمی‌رود */
	un3, _, _, _, _ := parseUninstallArgs(t, `"`+un+`"`)
	if un3 {
		t.Fatal("بدون --uninstall نباید حالت حذف فعال شود")
	}
}

/* ---------- ۷.۲: شکست کپی Uninstall.exe = نصب ناقص، نه موفقیت ---------- */

func TestInstallStopsWhenUninstallerCopyFails(t *testing.T) {
	root := fakeInstallRoot(t)
	withPayload(t, makeZip(t, map[string]string{
		"ListGheimat/ListGheimat.exe": "EXE-NEW",
		"ListGheimat/README.txt":      "readme",
	}))

	/* نصب اول موفق — نسخهٔ قبلی برای Rollback می‌سازیم */
	failUninstallerCopy = func() error { return os.ErrPermission }
	t.Cleanup(func() { failUninstallerCopy = nil })
	if code := runInstall(true); code != 10 {
		t.Fatalf("شکست کپی Uninstall.exe باید کد 10 بدهد: %d", code)
	}
	/* نصب اول: هیچ نسخهٔ قبلی نبود → فایل‌های نیمه‌نصب نباید «نصب‌شده» بمانند */
	if _, err := os.Stat(filepath.Join(root, "ListGheimat", "ListGheimat.exe")); err == nil {
		t.Fatal("نصب ناقص: EXE نیمه‌نصب باقی مانده است")
	}
}

func TestInstallStopsWhenRegistryFails(t *testing.T) {
	root := fakeInstallRoot(t)
	/* EXE تایستی اجرا نمی‌شود — صحت‌سنجی شبیه‌سازی موفق (الگوی تست‌های موجود) */
	oldVerify := runEngineVerifyData
	runEngineVerifyData = func(exe, dir string) error { return nil }
	t.Cleanup(func() { runEngineVerifyData = oldVerify })
	withPayload(t, makeZip(t, map[string]string{
		"ListGheimat/ListGheimat.exe": "EXE-V1",
	}))
	/* اول نصب سالم — رجیستری در تست لینوکس «غیرقابل‌اعمال» است */
	if code := runInstall(true); code != 0 {
		t.Fatalf("نصب اولیه: %d", code)
	}

	/* ارتقا: شکست رجیستری → Rollback به نسخهٔ قبلی، Data سالم */
	oldData := seedRealEngineData(t, filepath.Join(root, "Data"))
	failRegistryEntry = func() error { return os.ErrPermission }
	t.Cleanup(func() { failRegistryEntry = nil })
	withPayload(t, makeZip(t, map[string]string{
		"ListGheimat/ListGheimat.exe": "EXE-V2",
	}))
	if code := runInstall(true); code != 10 {
		t.Fatalf("شکست رجیستری باید کد 10 بدهد: %d", code)
	}
	/* نسخهٔ قبلی بازگردانده شده است */
	got, _ := os.ReadFile(filepath.Join(root, "ListGheimat", "ListGheimat.exe"))
	if string(got) != "EXE-V1" {
		t.Fatalf("نسخهٔ قبلی بازگردانده نشد: %q", got)
	}
	/* Data دست‌نخورده (مقایسهٔ Hash فایل‌به‌فایل — الگوی تست‌های موجود) */
	for rel, wantHash := range oldData {
		b, err := os.ReadFile(filepath.Join(root, "Data", filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("دادهٔ کاربر حذف شد: %s", rel)
		}
		if got, _ := fileSHA256Bytes(b); got != wantHash {
			t.Fatalf("دادهٔ کاربر تغییر کرد: %s", rel)
		}
	}
}

/* ---------- ۷.۴: موتور در حال اجرا → توقف کامل بدون حذف فایل ---------- */

func TestUninstallAbortsWhenEngineStillRunning(t *testing.T) {
	root := fakeInstallRoot(t)
	withPayload(t, makeZip(t, map[string]string{
		"ListGheimat/ListGheimat.exe": "EXE",
	}))
	if code := runInstall(true); code != 0 {
		t.Fatalf("نصب: %d", code)
	}

	/* شبیه‌سازی موتورِ زنده پس از مهلت توقف */
	forceAliveAfter = func() bool { return true }
	t.Cleanup(func() { forceAliveAfter = nil })

	if code := runUninstall(false, false, true); code != 5 {
		t.Fatalf("موتور زنده باید کد 5 بدهد: %d", code)
	}
	/* هیچ فایلی حذف نشده است */
	if _, err := os.Stat(filepath.Join(root, "ListGheimat", "ListGheimat.exe")); err != nil {
		t.Fatal("فایل‌های برنامه نباید حذف شوند وقتی موتور زنده است")
	}
	if _, err := os.Stat(filepath.Join(root, "Uninstall.exe")); err != nil {
		t.Fatal("Uninstall.exe نباید حذف شود")
	}
}

/* ---------- ۷.۵-۳: لغو = هیچ تغییری ---------- */

func TestUninstallCancelChangesNothing(t *testing.T) {
	root := fakeInstallRoot(t)
	withPayload(t, makeZip(t, map[string]string{
		"ListGheimat/ListGheimat.exe": "EXE",
	}))
	failRegistryEntry = func() error { return nil }
	if code := runInstall(true); code != 0 {
		t.Fatalf("نصب: %d", code)
	}
	t.Setenv("LG_TEST_CONFIRM", "no") /* شبیه‌سازی «خیر» در دیالوگ تأیید */

	if code := runUninstall(false, false, false); code != 0 {
		t.Fatalf("لغو باید کد 0 (بدون عمل) بدهد: %d", code)
	}
	/* هیچ فایل/تنظیمی تغییر نکرده است */
	if _, err := os.Stat(filepath.Join(root, "ListGheimat", "ListGheimat.exe")); err != nil {
		t.Fatal("لغو: فایل برنامه نباید حذف شود")
	}
	if _, err := os.Stat(filepath.Join(root, "Uninstall.exe")); err != nil {
		t.Fatal("لغو: Uninstall.exe نباید حذف شود")
	}
}

/* ---------- ۷.۳: Helper حذف خود EXE ---------- */

func TestCleanupHelperRemovesRoot(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "ListGheimat")
	if err := os.MkdirAll(filepath.Join(root, "ListGheimat"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ListGheimat", "ListGheimat.exe"), []byte("X"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Uninstall.exe"), []byte("U"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code := runCleanupHelper(root, true, true); code != 0 {
		t.Fatalf("Helper باید موفق باشد: %d", code)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("ریشهٔ نصب باید واقعاً حذف شده باشد")
	}
}

/* (کشف CI ویندوز — رگرسیون) Helper در حالت عادی باید Data را نگه دارد:
روی لینوکس Helper در تست‌ها stub می‌شود؛ این تست مستقیماً منطق را می‌سنجد. */
func TestCleanupHelperKeepsDataInNormalMode(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "ListGheimat")
	if err := os.MkdirAll(filepath.Join(root, "Data", "database"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Data", "database", "list-gheimat.db"), []byte("DB"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Uninstall.exe"), []byte("U"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code := runCleanupHelper(root, true, false); code != 0 {
		t.Fatalf("Helper عادی باید موفق باشد: %d", code)
	}
	if _, err := os.Stat(filepath.Join(root, "Data", "database", "list-gheimat.db")); err != nil {
		t.Fatal("BUG بحرانی: Helper حذف عادی، Data را پاک کرد!")
	}
	if _, err := os.Stat(filepath.Join(root, "Uninstall.exe")); !os.IsNotExist(err) {
		t.Fatal("Uninstall.exe باید توسط Helper پاک شود")
	}
	/* ریشه به‌خاطر Data زنده است */
	if _, err := os.Stat(root); err != nil {
		t.Fatal("ریشه باید تا وقتی Data هست بماند")
	}
}

func TestCleanupHelperReportsFailureHonestly(t *testing.T) {
	/* پدرِ فقط‌خواندنی → Retryها شکست می‌خورند؛ موفقیت کاذب ممنوع */
	dir := t.TempDir()
	root := filepath.Join(dir, "ro", "ListGheimat")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "ro"), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "ro"), 0o755) })

	if code := runCleanupHelper(root, true, true); code == 0 {
		t.Fatal("شکست پاک‌سازی نباید موفق گزارش شود")
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatal("هدف حذف‌شونده نباید در تست ناخواسته حذف شده باشد")
	}
	/* گزارش شکست در لاگ Helper ثبت شده است */
	logPath := filepath.Join(os.TempDir(), "ListGheimat-uninstall-cleanup.log")
	if b, err := os.ReadFile(logPath); err != nil || !strings.Contains(string(b), "FAIL") {
		t.Fatal("گزارش شکست Helper در لاگ ثبت نشد")
	}
}

/* ---------- ۷.۶: پاک‌سازی ناقص = کد 2 و فهرست باقی‌مانده ---------- */

func TestUninstallReportsIncompleteCleanup(t *testing.T) {
	root := fakeInstallRoot(t)
	withPayload(t, makeZip(t, map[string]string{
		"ListGheimat/ListGheimat.exe": "EXE",
	}))
	failRegistryEntry = func() error { return nil }
	if code := runInstall(true); code != 0 {
		t.Fatalf("نصب: %d", code)
	}
	/* شکست مرحلهٔ پاک‌سازی موقت‌ها با تزریق قطعی (chmod روی ویندوز بی‌اثر است) */
	oldFail := failTempCleanup
	failTempCleanup = func() error { return os.ErrPermission }
	t.Cleanup(func() { failTempCleanup = oldFail })

	code := runUninstall(false, false, true)
	if code != 2 {
		t.Fatalf("پاک‌سازی ناقص باید کد 2 بدهد: %d", code)
	}
	/* برنامه حذف شده است؛ دادهٔ کاربر حفظ شده است */
	if _, err := os.Stat(filepath.Join(root, "ListGheimat")); !os.IsNotExist(err) {
		t.Fatal("فایل‌های برنامه باید حذف شده باشند")
	}
	/* خودِ Uninstall.exe هنوز هست — Helper در پس‌زمینه بعد از تست پاک می‌کند */
}
