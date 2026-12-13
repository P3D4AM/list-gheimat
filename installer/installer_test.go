// installer_test.go — تست منطق نصاب: استخراج امن، ارتقا بدون آسیب به Data، حذف با حفظ Data
package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

/* ساخت ZIP در حافظه با محتوای دلخواه */
func makeZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	buf := &bytes.Buffer{}
	zw := zip.NewWriter(buf)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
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

func fakeInstallDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	return filepath.Join(dir, InstallSubDir)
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
		`C:/windows/evil2.txt`:         "EVIL3",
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
	for _, evil := range []string{"../evil.txt", "/absolute.txt"} {
		/* فایل‌های نامطمئن نادیده گرفته شده‌اند؛ چیزی بیرون dst نبود */
		_ = evil
	}
	if _, err := os.Stat(filepath.Join(dst, "ListGheimat", "ListGheimat.exe")); err != nil {
		t.Fatal("EXE برنامه استخراج نشد")
	}
	/* هیچ فایلی بیرون از dst ساخته نشده باشد */
	parent, _ := filepath.Abs(filepath.Join(dst, ".."))
	if _, err := os.Stat(filepath.Join(parent, "evil.txt")); !os.IsNotExist(err) {
		t.Fatal("Zip-Slip: فایل بیرون از مقصد ساخته شد!")
	}
}

/* نصب → دادهٔ واقعی در Data → ارتقا: داده دست‌نخورده و فایل‌ها جایگزین */
func TestInstallUpgradeKeepsData(t *testing.T) {
	rawV1 := makeZip(t, map[string]string{"ListGheimat/ListGheimat.exe": "V1"})
	rawV2 := makeZip(t, map[string]string{"ListGheimat/ListGheimat.exe": "V2", "ListGheimat/README.txt": "V2-README"})
	dir := fakeInstallDir(t)

	/* نصب اول */
	withPayload(t, rawV1)
	if code := runInstall(true); code != 0 {
		t.Fatalf("نصب اول: کد %d", code)
	}

	/* کاربر داده می‌سازد (مثل موتور واقعی) */
	dataPath := filepath.Join(dir, "Data")
	if err := os.MkdirAll(filepath.Join(dataPath, "database"), 0o755); err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(dataPath, "database", "list-gheimat.db")
	if err := os.WriteFile(db, []byte("USER-DATA-1404"), 0o644); err != nil {
		t.Fatal(err)
	}

	/* ارتقا */
	withPayload(t, rawV2)
	if code := runInstall(true); code != 0 {
		t.Fatalf("ارتقا: کد %d", code)
	}

	/* داده سالم + فایل‌ها جدید */
	got, err := os.ReadFile(db)
	if err != nil || string(got) != "USER-DATA-1404" {
		t.Fatalf("دادهٔ کاربر در ارتقا آسیب دید: %v %q", err, got)
	}
	exeNew, _ := os.ReadFile(filepath.Join(dir, "ListGheimat", "ListGheimat.exe"))
	if string(exeNew) != "V2" {
		t.Fatalf("فایل برنامه به V2 ارتقا نیافت: %q", exeNew)
	}
	if _, err := os.Stat(filepath.Join(dir, "Uninstall.exe")); err != nil {
		t.Fatal("Uninstall.exe نوشته نشد")
	}
}

/* حذف: پیش‌فرض Data حفظ؛ حذف کامل فقط با دو پرچم صریح */
func TestUninstallDataPolicy(t *testing.T) {
	raw := makeZip(t, map[string]string{"ListGheimat/ListGheimat.exe": "BIN"})
	dir := fakeInstallDir(t)
	withPayload(t, raw)
	if code := runInstall(true); code != 0 {
		t.Fatalf("نصب: %d", code)
	}
	dataPath := filepath.Join(dir, "Data")
	os.MkdirAll(filepath.Join(dataPath, "database"), 0o755)
	os.WriteFile(filepath.Join(dataPath, "database", "list-gheimat.db"), []byte("D"), 0o644)

	/* ۱) حذف عادی: داده می‌ماند */
	if code := runUninstall(false, false, true); code != 0 {
		t.Fatalf("حذف عادی: کد %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "ListGheimat")); !os.IsNotExist(err) {
		t.Fatal("فایل‌های برنامه باید حذف شوند")
	}
	if _, err := os.Stat(filepath.Join(dataPath, "database", "list-gheimat.db")); err != nil {
		t.Fatal("پیش‌فرض حذف، Data را حفظ نمی‌کند!")
	}

	/* ۲) purge بدون --yes = رد */
	if code := runUninstall(true, false, true); code != 1 {
		t.Fatalf("purge بدون تأیید باید رد شود؛ کد %d", code)
	}
	if _, err := os.Stat(filepath.Join(dataPath, "database", "list-gheimat.db")); err != nil {
		t.Fatal("رد شدن purge نباید چیزی حذف کند")
	}

	/* ۳) purge با تأیید صریح = حذف کامل */
	if code := runUninstall(true, true, true); code != 0 {
		t.Fatalf("purge با تأیید: کد %d", code)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("حذف کامل باید کل پوشه را بردارد")
	}
}

/* بدون بسته (Build ناقص) نصب باید صریح شکست بخورد — نه نصب ناقص ساکت */
func TestInstallFailsWithoutPayload(t *testing.T) {
	fakeInstallDir(t)
	old := payloadProvider
	payloadProvider = func() ([]byte, error) { return nil, errNoPayload }
	t.Cleanup(func() { payloadProvider = old })
	if code := runInstall(true); code == 0 {
		t.Fatal("بدون بسته، نصب باید شکست بخورد")
	}
}

/* پروتکل توقف موتور: بدون موتور زنده، خطا نباید نصب را متوقف کند */
func TestStopEngineWithoutEngineIsHarmless(t *testing.T) {
	dir := fakeInstallDir(t)
	/* بدون قفل → err → فقط هشدار در runInstall؛ اینجا مستقیم: */
	if err := requestEngineStop(filepath.Join(dir, "Data")); err == nil {
		t.Fatal("بدون قفل باید خطای «قفل نیست» بیاید (عادی)")
	}
	/* قفل کهنه → درخواست به پورت مرده → خطا، نه پنیک */
	os.MkdirAll(filepath.Join(dir, "Data"), 0o755)
	os.WriteFile(filepath.Join(dir, "Data", "engine.lock"),
		[]byte(`{"port":59999,"pid":1,"token":"abc"}`), 0o644)
	_ = requestEngineStop(filepath.Join(dir, "Data")) /* فقط نباید hang کند */
	time.Sleep(50 * time.Millisecond)
}
