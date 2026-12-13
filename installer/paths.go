// paths.go — مرجع مرکزی مسیرهای نصب (بخش ۲ مأموریت اصلاح Installer)
//
// ساختار نهایی نصب (استاندارد واحد — همهٔ اجزا فقط از این فایل مسیر می‌گیرند):
//
//	%LOCALAPPDATA%\ListGheimat\        ← installRoot
//	    ListGheimat\                   ← appDir (فایل‌های برنامه؛ هرگز شامل Data نیست)
//	        ListGheimat.exe
//	        install.marker              ← نشانهٔ مسیر Data برای موتور
//	        README.txt
//	    Data\                           ← dataRoot (مسیر مرجع Data — والد نصب)
//	        database\ images\ documents\
//	        templates\ settings\ backups\ exports\ logs\
//	    Uninstall.exe
//
// مسیر قدیمی v1.5.0 (نقص):  installRoot\ListGheimat\Data  ← legacyDataDir
// موتور v1.5.0 بدون --data اجرا می‌شد و Data را کنار EXE می‌ساخت؛ نصاب v1.5.0
// مسیر والد را فرض می‌کرد → ناهماهنگی و ریسک حذف/بی‌اعتنایی به دادهٔ واقعی.
package main

import (
	"os"
	"path/filepath"
)

/* installRoot: پوشهٔ پایهٔ نصب per-user */
func installRoot() (string, error) {
	base, err := localAppData()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, InstallSubDir), nil
}

/* appDir: پوشهٔ فایل‌های برنامه (EXE/README/marker) — نباید هرگز Data داشته باشد */
func appDir() (string, error) {
	root, err := installRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "ListGheimat"), nil
}

/* dataRoot: مسیر مرجع Data (والد نصب) — تنها مسیر معتبر برای نسخهٔ نصبی */
func dataRoot() (string, error) {
	root, err := installRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "Data"), nil
}

/* legacyDataDir: مسیر Data در ساختار معیوب v1.5.0 (کنار EXE داخل پوشهٔ برنامه) */
func legacyDataDir() (string, error) {
	app, err := appDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(app, "Data"), nil
}

/* installMarkerPath: فایل نشانهٔ کنار EXE (قرارداد موتور/نصاب) */
func installMarkerPath() (string, error) {
	app, err := appDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(app, "install.marker"), nil
}

/* exePath: مسیر EXE برنامه */
func exePath() (string, error) {
	app, err := appDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(app, "ListGheimat.exe"), nil
}

/* looksLikeData: آیا این پوشه «Data واقعی» است؟ (دیتابیس موجود = دادهٔ واقعی) */
func looksLikeData(p string) bool {
	st, err := os.Stat(filepath.Join(p, "database"))
	if err != nil || !st.IsDir() {
		return false
	}
	_, err = os.Stat(filepath.Join(p, "database", "list-gheimat.db"))
	return err == nil
}

/* dirEmptyOrMissing: خالی یا ناموجود */
func dirEmptyOrMissing(p string) bool {
	st, err := os.Stat(p)
	if err != nil {
		return true
	}
	if !st.IsDir() {
		return false
	}
	entries, err := os.ReadDir(p)
	return err != nil || len(entries) == 0
}
