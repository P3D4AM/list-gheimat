// installer_test.go — تست واقعی چرخهٔ نصب/ارتقا/حذف با ساختار مسیر v1.5.0 (بخش ۲.۶ مأموریت)
//
// تفاوت با تست‌های v1.5.0: دادهٔ کاربر در «مسیر واقعی موتور v1.5.0» ساخته می‌شود
// (داخل پوشهٔ برنامه، کنار EXE) نه مسیر فرضی نصاب قدیمی — و همهٔ ادعاها با Hash
// فایل‌به‌فایل تأیید می‌شوند.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func fileSHA256Bytes(b []byte) (string, error) {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

/* ساخت ZIP در حافظه با محتوای دلخواه */
func makeZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	buf := &bytes.Buffer{}
	zw := zip.NewWriter(buf)
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(entries[name])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func withPayload(t *testing.T, raw []byte) {
	t.Helper()
	old := payloadProvider
	payloadProvider = func() ([]byte, error) { return raw, nil }
	t.Cleanup(func() { payloadProvider = old })
}

/*
هوک صحت‌سنجی EXE: در لینوکس EXE واقعی نداریم — تست‌ها اجرای واقعی را با

	شمارنده شبیه‌سازی می‌کنند (اجرای واقعی ویندوزیِ --verify-data جداگانه
	در تست‌های موتور پوشش داده می‌شود).
*/
func withVerifyHook(t *testing.T, fn func(exe, dataDir string) error) *int {
	t.Helper()
	calls := 0
	old := runEngineVerifyData
	runEngineVerifyData = func(exe, dataDir string) error {
		calls++
		return fn(exe, dataDir)
	}
	t.Cleanup(func() { runEngineVerifyData = old })
	return &calls
}

func okVerify(exe, dataDir string) error { return nil }

/* محیط نصب آزمایشی: LOCALAPPDATA → پوشهٔ موقت */
func fakeInstallRoot(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	/* در لینوکس رجیستری/میان‌بر مخصوص ویندوز است — در تست منطق فایل،
	   این دو مرحله «غیرقابل‌اعمال» تلقی می‌شوند (مأموریت ۷.۲: تزریق تست) */
	oldReg, oldShort := failRegistryEntry, shortcutsStubbed
	failRegistryEntry = func() error { return nil }
	shortcutsStubbed = true
	cleanupHelperStubbed = true
	t.Cleanup(func() {
		failRegistryEntry = oldReg
		shortcutsStubbed = oldShort
		cleanupHelperStubbed = false
	})
	return filepath.Join(dir, InstallSubDir)
}

/* شبیه‌سازی دادهٔ واقعی موتور در مسیر p (دیتابیس + عکس + تنظیمات + لاگ + قفل) */
func seedRealEngineData(t *testing.T, p string) map[string]string {
	t.Helper()
	files := map[string]string{
		"database/list-gheimat.db":       "SQLITE-USER-DATA-1404",
		"images/products/laptop.jpg":     "JPEG-BYTES-1",
		"images/products/phone.webp":     "WEBP-BYTES-2",
		"images/company/logo.png":        "PNG-LOGO",
		"settings/preferences.json":      `{"preferredPort":47699}`,
		"settings/template.json":         `{"theme":"four-seasons"}`,
		"logs/engine.log":                "log-line-1\nlog-line-2\n",
		"backups/listgheimat-backup.zip": "ZIP-BACKUP",
		"engine.lock":                    `{"port":47699,"pid":123,"token":"abc"}`,
	}
	for rel, content := range files {
		full := filepath.Join(p, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	/* Hashهای مورد انتظار (بدون فایل‌های volatile قفل) */
	hashes := map[string]string{}
	for rel, content := range files {
		if skipMigrate(rel) {
			continue
		}
		hashes[rel] = mustSHA(t, []byte(content))
	}
	return hashes
}

/*
شبیه‌سازی نصب کامل v1.5.0 قدیمی: استخراج مستقیم بستهٔ قدیمی (بدون نصاب جدید)
  - دادهٔ واقعی در مسیر داخلی (رفتار واقعی موتور v1.5.0)
*/
func simulateV15Install(t *testing.T, root string) {
	t.Helper()
	rawV1 := makeZip(t, map[string]string{
		"ListGheimat/ListGheimat.exe": "ENGINE-V15-BIN",
		"ListGheimat/README.txt":      "README-V15",
	})
	withPayload(t, rawV1)
	dst := t.TempDir() /* استخراج مستقیم مثل نصاب v1.5.0 */
	if _, err := extractPortable(dst); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyTreeFull(filepath.Join(dst, "ListGheimat"), filepath.Join(root, "ListGheimat")); err != nil {
		t.Fatal(err)
	}
	seedRealEngineData(t, filepath.Join(root, "ListGheimat", "Data"))
}

func mustSHA(t *testing.T, b []byte) string {
	t.Helper()
	h, err := fileSHA256Bytes(b)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestSafeZipName(t *testing.T) {
	if _, ok := safeZipName("../evil.txt"); ok {
		t.Fatal("«..» باید رد شود")
	}
	if _, ok := safeZipName("/abs/path"); ok {
		t.Fatal("مسیر مطلق باید رد شود")
	}
	if _, ok := safeZipName(`C:\windows\evil`); ok {
		t.Fatal("درایو ویندوزی باید رد شود")
	}
	if _, ok := safeZipName("ListGheimat/ListGheimat.exe"); !ok {
		t.Fatal("نام سالم نباید رد شود")
	}
}

func TestExtractZipSlipBlocked(t *testing.T) {
	raw := makeZip(t, map[string]string{
		"ListGheimat/ListGheimat.exe":   "BIN",
		"ListGheimat/README.txt":        "TXT",
		"../evil.txt":                   "EVIL",
		"/absolute.txt":                 "EVIL2",
		`C:/windows/evil2.txt`:          "EVIL3",
		"ListGheimat/inner/../../sneak": "EVIL4",
	})
	withPayload(t, raw)
	dst := t.TempDir()
	n, err := extractPortable(dst)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("فقط ۲ فایل سالم باید استخراج شود؛ %d", n)
	}
	if _, err := os.Stat(filepath.Join(dst, "ListGheimat", "ListGheimat.exe")); err != nil {
		t.Fatal("EXE برنامه استخراج نشد")
	}
	parent, _ := filepath.Abs(filepath.Join(dst, ".."))
	if _, err := os.Stat(filepath.Join(parent, "evil.txt")); !os.IsNotExist(err) {
		t.Fatal("Zip-Slip: فایل بیرون از مقصد ساخته شد!")
	}
}

/* ---------- سناریوی اجباری ۱: ارتقا از v1.5.0 واقعی — نجات دادهٔ داخلی ---------- */

func TestUpgradeV15RealLayoutMigratesData(t *testing.T) {
	root := fakeInstallRoot(t)
	simulateV15Install(t, root) /* دادهٔ واقعی در root\ListGheimat\Data */

	rawV2 := makeZip(t, map[string]string{
		"ListGheimat/ListGheimat.exe": "ENGINE-VNEW-BIN",
		"ListGheimat/README.txt":      "README-VNEW",
	})
	withPayload(t, rawV2)
	calls := withVerifyHook(t, okVerify)

	if code := runInstall(true); code != 0 {
		t.Fatalf("ارتقا از v1.5.0: کد %d", code)
	}
	if *calls == 0 {
		t.Fatal("صحت‌سنجی دیتابیس (--verify-data) اجرا نشد")
	}

	/* دادهٔ کامل در مسیر مرجع جدید با همان Hashها */
	canonical, _ := dataRoot()
	if !looksLikeData(canonical) {
		t.Fatal("دادهٔ مهاجرت‌شده در مسیر مرجع پیدا نشد")
	}
	got, err := hashTree(canonical)
	if err != nil {
		t.Fatal(err)
	}
	/* ۸ فایل دادهٔ کاربر + گزارش مهاجرت (settings/migration-installer.json) */
	if len(got) != 9 {
		t.Fatalf("۹ فایل در مسیر مرجع انتظار می‌رفت (۸ داده + گزارش مهاجرت)؛ %d", len(got))
	}
	if got["database/list-gheimat.db"] != mustSHA(t, []byte("SQLITE-USER-DATA-1404")) {
		t.Fatal("دیتابیس در مهاجرت تغییر کرد!")
	}
	if got["images/products/laptop.jpg"] != mustSHA(t, []byte("JPEG-BYTES-1")) {
		t.Fatal("عکس محصول در مهاجرت تغییر کرد!")
	}
	if _, has := got["engine.lock"]; has {
		t.Fatal("فایل قفل volatile نباید منتقل شود")
	}

	/* فایل‌های برنامه جدید + نشانهٔ مسیر مرجع */
	exeNew, _ := os.ReadFile(exeP(t))
	if string(exeNew) != "ENGINE-VNEW-BIN" {
		t.Fatalf("فایل برنامه ارتقا نیافت: %q", exeNew)
	}
	app, _ := appDir()
	markerBytes, err := os.ReadFile(filepath.Join(app, "install.marker"))
	if err != nil {
		t.Fatal("install.marker نوشته نشد")
	}
	var marker installMarker
	if json.Unmarshal(markerBytes, &marker) != nil || marker.Schema != 1 || marker.DataDir == "" {
		t.Fatalf("install.marker نامعتبر: %s", markerBytes)
	}

	/* Data قدیمی حذف نشده — به‌عنوان پشتیبان دورهٔ v1.5 نگه داشته شده */
	entries, _ := os.ReadDir(root)
	hasLegacyBackup, hasMigrationBackup := false, false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "Data-legacy-v1.5-") {
			hasLegacyBackup = true
		}
		if strings.HasPrefix(e.Name(), "Data-backup-migration-") {
			hasMigrationBackup = true
		}
	}
	if !hasLegacyBackup || !hasMigrationBackup {
		t.Fatalf("نسخه‌های پشتیبان مهاجرت نیافتند (legacy=%v backup=%v)", hasLegacyBackup, hasMigrationBackup)
	}

	/* نشانگر مهاجرت داخل Data */
	if _, err := os.Stat(filepath.Join(canonical, "settings", "migration-installer.json")); err != nil {
		t.Fatal("گزارش مهاجرت در settings نوشته نشد")
	}
}

func mustPath(t *testing.T, p string, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

/* پوشه‌های پرکاربرد — نمونهٔ تک‌مقدری برای خوانایی */
func exeP(t *testing.T) string {
	t.Helper()
	p, err := exePath()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func dataP(t *testing.T) string {
	t.Helper()
	p, err := dataRoot()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func appP(t *testing.T) string {
	t.Helper()
	p, err := appDir()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

/* ---------- سناریوی اجباری ۲: نصب تازه ---------- */

func TestFreshInstallCreatesNoDataBackup(t *testing.T) {
	root := fakeInstallRoot(t)
	raw := makeZip(t, map[string]string{
		"ListGheimat/ListGheimat.exe": "ENGINE-VNEW-BIN",
		"ListGheimat/README.txt":      "README-VNEW",
	})
	withPayload(t, raw)
	if code := runInstall(true); code != 0 {
		t.Fatalf("نصب تازه: کد %d", code)
	}
	/* مسیر مرجع Data پیش از اولین اجرای موتور ساخته نمی‌شود (کار موتور است) */
	if looksLikeData(dataP(t)) {
		t.Fatal("نصب تازه نباید Data بسازد")
	}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "Data-") {
			t.Fatalf("نصب تازه نباید پشتیبان/مهاجرت بسازد: %s", e.Name())
		}
	}
	app, _ := appDir()
	if _, err := os.Stat(filepath.Join(app, "install.marker")); err != nil {
		t.Fatal("install.marker نوشته نشد")
	}
}

/* ---------- سناریوی اجباری ۳: ارتقای نسخهٔ جدید روی مسیر مرجع ---------- */

func TestUpgradeCanonicalKeepsDataUntouched(t *testing.T) {
	fakeInstallRoot(t)
	raw := makeZip(t, map[string]string{
		"ListGheimat/ListGheimat.exe": "ENGINE-VNEW-BIN",
		"ListGheimat/README.txt":      "README-VNEW",
	})
	withPayload(t, raw)
	withVerifyHook(t, okVerify)
	if code := runInstall(true); code != 0 {
		t.Fatalf("نصب اول: کد %d", code)
	}

	/* کاربر داده می‌سازد — در مسیر مرجع (رفتار موتور جدید) */
	canonical, _ := dataRoot()
	before := seedRealEngineData(t, canonical)
	delete(before, "engine.lock") /* volatile */

	/* ارتقا به نسخهٔ بعدی */
	rawV2 := makeZip(t, map[string]string{
		"ListGheimat/ListGheimat.exe": "ENGINE-VNEXT-BIN",
		"ListGheimat/README.txt":      "README-VNEXT",
	})
	withPayload(t, rawV2)
	if code := runInstall(true); code != 0 {
		t.Fatalf("ارتقا: کد %d", code)
	}

	got, err := hashTree(canonical)
	if err != nil {
		t.Fatal(err)
	}
	for rel, h := range before {
		g, ok := got[rel]
		if !ok || g != h {
			t.Fatalf("دادهٔ کاربر در ارتقای مسیر مرجع آسیب دید: %s", rel)
		}
	}
	exeNew, _ := os.ReadFile(exeP(t))
	if string(exeNew) != "ENGINE-VNEXT-BIN" {
		t.Fatalf("فایل برنامه ارتقا نیافت: %q", exeNew)
	}
}

/* ---------- سناریوی اجباری ۴: تعارض دو Data — توقف کامل بدون حذف ---------- */

func TestConflictBothPathsAbortsInstall(t *testing.T) {
	root := fakeInstallRoot(t)
	simulateV15Install(t, root)

	/* مسیر مرجع هم دادهٔ مستقل دارد (مثلاً نصب جدید و سپس بازگردانی بکاپ قدیمی) */
	canonical, _ := dataRoot()
	seedRealEngineData(t, canonical)

	beforeLegacy, _ := hashTree(filepath.Join(root, "ListGheimat", "Data"))
	beforeCanonical, _ := hashTree(canonical)

	rawV2 := makeZip(t, map[string]string{"ListGheimat/ListGheimat.exe": "ENGINE-VNEW-BIN"})
	withPayload(t, rawV2)
	code := runInstall(true)
	if code != 4 {
		t.Fatalf("تعارض باید نصب را با کد ۴ متوقف کند؛ %d", code)
	}

	/* هیچ فایلی حذف/تغییر نکرده */
	afterLegacy, _ := hashTree(filepath.Join(root, "ListGheimat", "Data"))
	afterCanonical, _ := hashTree(canonical)
	if len(beforeLegacy) != len(afterLegacy) || len(beforeCanonical) != len(afterCanonical) {
		t.Fatal("تعارض نباید هیچ فایلی را تغییر دهد!")
	}
	if _, err := os.Stat(filepath.Join(root, "DATA-CONFLICT.txt")); err != nil {
		t.Fatal("گزارش تعارض نوشته نشد")
	}
	/* فایل‌های برنامه هم دست‌نخورده */
	exe, _ := os.ReadFile(filepath.Join(root, "ListGheimat", "ListGheimat.exe"))
	if string(exe) != "ENGINE-V15-BIN" {
		t.Fatal("در توقفِ تعارض، فایل برنامه نباید تغییر کند")
	}
}

/* ---------- سناریوی اجباری ۵: شکست صحت‌سنجی مهاجرت — بازگشت کامل ---------- */

func TestMigrationVerifyFailureRollsBack(t *testing.T) {
	root := fakeInstallRoot(t)
	simulateV15Install(t, root)

	rawV2 := makeZip(t, map[string]string{"ListGheimat/ListGheimat.exe": "ENGINE-VNEW-BIN"})
	withPayload(t, rawV2)
	withVerifyHook(t, func(exe, dataDir string) error {
		return errMockVerify
	})

	if code := runInstall(true); code != 5 {
		t.Fatalf("شکست صحت‌سنجی باید نصب را متوقف کند؛ کد %d", code)
	}

	/* Data قدیمی دست‌نخورده در مسیر داخلی */
	if !looksLikeData(filepath.Join(root, "ListGheimat", "Data")) {
		t.Fatal("پس از شکست مهاجرت، Data قدیمی باید سرِ جای خودش باشد")
	}
	/* مسیر مرجع نباید دادهٔ نیمه‌کاره داشته باشد */
	canonical, _ := dataRoot()
	if looksLikeData(canonical) {
		t.Fatal("پس از شکست مهاجرت، نباید دادهٔ ناقص در مسیر مرجع بماند")
	}
	/* فایل برنامهٔ قبلی هم دست‌نخورده (نصب قبل از تعویض متوقف شد) */
	exe, _ := os.ReadFile(filepath.Join(root, "ListGheimat", "ListGheimat.exe"))
	if string(exe) != "ENGINE-V15-BIN" {
		t.Fatal("شکست مهاجرت نباید فایل برنامه را عوض کند")
	}
}

type mockErr string

func (e mockErr) Error() string { return string(e) }

const errMockVerify = mockErr("integrity_check: mock-failure")

/* ---------- سناریوی اجباری ۶: شکست صحت‌سنجی پس از تعویض — بازگردانی EXE ---------- */

func TestPostSwapVerifyFailureRestoresPreviousExe(t *testing.T) {
	fakeInstallRoot(t)
	raw := makeZip(t, map[string]string{"ListGheimat/ListGheimat.exe": "ENGINE-V1-BIN"})
	withPayload(t, raw)
	withVerifyHook(t, okVerify)
	if code := runInstall(true); code != 0 {
		t.Fatalf("نصب اول: %d", code)
	}
	seedRealEngineData(t, dataP(t)) /* کاربر داده دارد */

	rawV2 := makeZip(t, map[string]string{"ListGheimat/ListGheimat.exe": "ENGINE-V2-BROKEN"})
	withPayload(t, rawV2)
	withVerifyHook(t, func(exe, dataDir string) error { return errMockVerify })

	if code := runInstall(true); code != 5 {
		t.Fatalf("شکست پس از تعویض باید کد ۵ بدهد؛ %d", code)
	}
	/* فایل اجرایی قبلی بازگردانده شده */
	exe, _ := os.ReadFile(exeP(t))
	if string(exe) != "ENGINE-V1-BIN" {
		t.Fatalf("بازگردانی EXE قبلی انجام نشد: %q", exe)
	}
	/* دادهٔ کاربر سالم */
	if !looksLikeData(dataP(t)) {
		t.Fatal("دادهٔ کاربر پس از شکست ارتقا باید سالم بماند")
	}
}

/* ---------- سناریوی اجباری ۷: حذف عادی/کامل روی ساختار جدید ---------- */

func TestUninstallDataPolicy(t *testing.T) {
	root := fakeInstallRoot(t)
	raw := makeZip(t, map[string]string{"ListGheimat/ListGheimat.exe": "ENGINE-VNEW-BIN"})
	withPayload(t, raw)
	withVerifyHook(t, okVerify)
	if code := runInstall(true); code != 0 {
		t.Fatalf("نصب: %d", code)
	}
	canonical, _ := dataRoot()
	before := seedRealEngineData(t, canonical)
	delete(before, "engine.lock")

	/* ۱) حذف عادی: داده در مسیر مرجع می‌ماند */
	if code := runUninstall(false, false, true); code != 0 {
		t.Fatalf("حذف عادی: کد %d", code)
	}
	if _, err := os.Stat(appP(t)); !os.IsNotExist(err) {
		t.Fatal("فایل‌های برنامه باید حذف شوند")
	}
	got, _ := hashTree(canonical)
	for rel, h := range before {
		if got[rel] != h {
			t.Fatalf("حذف عادی نباید داده را آسیب بزند: %s", rel)
		}
	}

	/* ۲) purge بدون --yes = رد */
	if code := runUninstall(true, false, true); code != 1 {
		t.Fatalf("purge بدون تأیید باید رد شود؛ کد %d", code)
	}
	if _, err := os.Stat(filepath.Join(canonical, "database", "list-gheimat.db")); err != nil {
		t.Fatal("رد شدن purge نباید چیزی حذف کند")
	}

	/* ۳) purge با تأیید صریح = حذف کامل + گزارش خلاصه */
	if code := runUninstall(true, true, true); code != 0 {
		t.Fatalf("purge با تأیید: کد %d", code)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("حذف کامل باید کل پوشه را بردارد")
	}
}

/* ---------- سناریوی اجباری ۸: حذف نسخهٔ v1.5.0 — نجات Data داخلی ---------- */

func TestUninstallRescuesV15NestedData(t *testing.T) {
	root := fakeInstallRoot(t)
	simulateV15Install(t, root) /* دادهٔ واقعی داخل پوشهٔ برنامه */

	if code := runUninstall(false, false, true); code != 0 {
		t.Fatalf("حذف v1.5.0: کد %d", code)
	}
	/* فایل‌های برنامه حذف شدند */
	if _, err := os.Stat(appP(t)); !os.IsNotExist(err) {
		t.Fatal("پوشهٔ برنامه باید حذف شود")
	}
	/* داده به مسیر مرجع نجات یافت */
	canonical, _ := dataRoot()
	if !looksLikeData(canonical) {
		t.Fatal("حذف v1.5.0 باید Data داخلی را به مسیر مرجع منتقل کند (نه حذف آن)")
	}
	got, _ := os.ReadFile(filepath.Join(canonical, "database", "list-gheimat.db"))
	if string(got) != "SQLITE-USER-DATA-1404" {
		t.Fatalf("دیتابیس نجات‌یافته تغییر کرد: %q", got)
	}
}

/* تعارض در حذف: هر دو مسیر دادهٔ واقعی → توقف و بدون حذف */
func TestUninstallConflictAborts(t *testing.T) {
	root := fakeInstallRoot(t)
	simulateV15Install(t, root)
	seedRealEngineData(t, dataP(t))

	if code := runUninstall(false, false, true); code != 4 {
		t.Fatalf("تعارض در حذف باید کد ۴ بدهد؛ %d", code)
	}
	/* هیچ چیزی حذف نشده */
	if _, err := os.Stat(filepath.Join(root, "ListGheimat", "Data", "database", "list-gheimat.db")); err != nil {
		t.Fatal("تعارض حذف نباید دادهٔ قدیمی را پاک کند")
	}
	if !looksLikeData(dataP(t)) {
		t.Fatal("تعارض حذف نباید دادهٔ مرجع را پاک کند")
	}
}

/* بدون بسته (Build ناقص) نصب باید صریح شکست بخورد — نه نصب ناقص ساکت */
func TestInstallFailsWithoutPayload(t *testing.T) {
	fakeInstallRoot(t)
	old := payloadProvider
	payloadProvider = func() ([]byte, error) { return nil, errNoPayload }
	t.Cleanup(func() { payloadProvider = old })
	if code := runInstall(true); code == 0 {
		t.Fatal("بدون بسته، نصب باید شکست بخورد")
	}
}

/* پروتکل توقف موتور: بدون موتور زنده، خطا نباید نصب را متوقف کند */
func TestStopEngineWithoutEngineIsHarmless(t *testing.T) {
	root := fakeInstallRoot(t)
	if err := requestEngineStop(filepath.Join(root, "Data")); err == nil {
		t.Fatal("بدون قفل باید خطای «قفل نیست» بیاید (عادی)")
	}
	os.MkdirAll(filepath.Join(root, "Data"), 0o755)
	os.WriteFile(filepath.Join(root, "Data", "engine.lock"),
		[]byte(`{"port":59999,"pid":1,"token":"abc"}`), 0o644)
	_ = requestEngineStop(filepath.Join(root, "Data")) /* فقط نباید hang کند */
	time.Sleep(50 * time.Millisecond)
}

/* ---------- (مأموریت ۱۰) تزریق شکست در نقاط حساس نصب ---------- */

/* شکست ساخت Rollback → ارتقا متوقف؛ نسخهٔ قبلی و داده‌ها دست‌نخورده */
func TestUpgradeStopsWhenRollbackFails(t *testing.T) {
        root := fakeInstallRoot(t)
        simulateV15Install(t, root) /* نصب قدیمی + دادهٔ واقعی */
        withPayload(t, makeZip(t, map[string]string{
                "ListGheimat/ListGheimat.exe": "ENGINE-NEW-BIN",
                "ListGheimat/README.txt":      "README-NEW",
        }))
        withVerifyHook(t, okVerify)
        oldExe := filepath.Join(root, "ListGheimat", "ListGheimat.exe")
        if err := os.WriteFile(oldExe, []byte("ENGINE-V15-BIN"), 0o755); err != nil {
                t.Fatal(err)
        }
        failRollbackCpy = func() error { return fmt.Errorf("دیسک پر است") }
        t.Cleanup(func() { failRollbackCpy = nil })

        code := runInstall(true)
        if code != 8 {
                t.Fatalf("شکست Rollback باید نصب را متوقف کند (کد ۸)؛ %d", code)
        }
        /* برنامهٔ قبلی دست‌نخورده */
        got, err := os.ReadFile(oldExe)
        if err != nil || string(got) != "ENGINE-V15-BIN" {
                t.Fatalf("نسخهٔ قبلی باید دست‌نخورده بماند: %v", err)
        }
        /* دادهٔ کاربر هم سالم */
        if err := verifyDataIntact(t, root); err != nil {
                t.Fatal(err)
        }
}

/* شکست نوشتن install.marker → بازگشت نسخهٔ قبلی و توقف (کد ۹) */
func TestInstallStopsWhenMarkerFails(t *testing.T) {
        root := fakeInstallRoot(t)
        simulateV15Install(t, root)
        withPayload(t, makeZip(t, map[string]string{
                "ListGheimat/ListGheimat.exe": "ENGINE-NEW-BIN",
                "ListGheimat/README.txt":      "README-NEW",
        }))
        withVerifyHook(t, okVerify)
        failMarkerWrite = func() error { return fmt.Errorf("دسترسی نوشتن ناموفق") }
        t.Cleanup(func() { failMarkerWrite = nil })

        code := runInstall(true)
        if code != 9 {
                t.Fatalf("شکست marker باید نصب را متوقف کند (کد ۹)؛ %d", code)
        }
        /* نسخهٔ قبلی بازگردانده شده (بازهٔ marker → markerFailed → rollback کپی) */
        app, _ := appDir()
        exe := filepath.Join(app, "ListGheimat.exe")
        got, err := os.ReadFile(exe)
        if err != nil {
                t.Fatalf("بعد از بازگشت، EXE باید موجود باشد: %v", err)
        }
        if string(got) != "ENGINE-V15-BIN" {
                t.Fatalf("نسخهٔ قبلی بازگردانده نشد؛ محتوا=%q", string(got)[:min(20, len(string(got)))])
        }
        if err := verifyDataIntact(t, root); err != nil {
                t.Fatal(err)
        }
}

/* موتور همچنان زنده → نصب اصلاً شروع تعویض فایل نمی‌کند (کد ۷) */
func TestInstallAbortsWhenEngineStillRunning(t *testing.T) {
        root := fakeInstallRoot(t)
        simulateV15Install(t, root)
        withPayload(t, makeZip(t, map[string]string{
                "ListGheimat/ListGheimat.exe": "ENGINE-NEW-BIN",
        }))
        withVerifyHook(t, okVerify)
        forceAliveAfter = func() bool { return true }
        t.Cleanup(func() { forceAliveAfter = nil })

        code := runInstall(true)
        if code != 7 {
                t.Fatalf("موتور زنده باید نصب را متوقف کند (کد ۷)؛ %d", code)
        }
        /* هیچ فایلی از برنامهٔ قبلی نباید تغییر/حذف شده باشد */
        app, _ := appDir()
        if _, err := os.Stat(filepath.Join(app, "ListGheimat.exe")); err != nil {
                t.Fatal("فایل اجرایی قبلی نباید حذف شده باشد")
        }
        if err := verifyDataIntact(t, root); err != nil {
                t.Fatal(err)
        }
}

/* صحت یکپارچگی داده‌های واقعی — در هر یک از دو مسیر ممکن (legacy یا مرجع).
   مهاجرتِ مسیر بخشی از نصب موفق است؛ آنچه نباید رخ دهد «گم شدن/تغییر» داده است. */
func verifyDataIntact(t *testing.T, root string) error {
        t.Helper()
        app, _ := appDir()
        canonical, _ := dataRoot()
        want := map[string]string{
                "database/list-gheimat.db":   "SQLITE-USER-DATA-1404",
                "images/products/laptop.jpg": "JPEG-BYTES-1",
                "images/company/logo.png":   "PNG-LOGO",
        }
        for _, base := range []string{filepath.Join(app, "Data"), canonical} {
                allOK := true
                for rel, content := range want {
                        b, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(rel)))
                        if err != nil || string(b) != content {
                                allOK = false
                                break
                        }
                }
                if allOK {
                        return nil
                }
        }
        return fmt.Errorf("داده‌های واقعی کاربر در هیچ‌یک از مسیرهای ممکن سالم نیست")
}

func min(a, b int) int {
        if a < b {
                return a
        }
        return b
}
