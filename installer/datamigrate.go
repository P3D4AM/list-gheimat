// datamigrate.go — مهاجرت امن مسیر Data نسخهٔ v1.5.0 (نقص) به مسیر مرجع (بخش ۲ مأموریت)
//
// ساختار معیوب v1.5.0:  installRoot\ListGheimat\Data   (کنار EXE — تصادفی در مسیر حذف برنامه)
// مسیر مرجع جدید:        installRoot\Data              (والد نصب — مستقل از فایل‌های برنامه)
//
// قواعد مهاجرت (بخش ۲.۳):
//   - فقط وقتی legacy واقعی (دیتابیس دارد) و canonical خالی است، انتقال انجام می‌شود.
//   - قبل از هر کاری Snapshot کامل با تأیید Hash گرفته می‌شود.
//   - پس از کپی، تمام فایل‌ها Hash‌به‌Hash با مبدا مقایسه می‌شوند.
//   - صحت دیتابیس با PRAGMA integrity_check (اجرای EXE جدید با --verify-data) تأیید می‌شود.
//   - تا تأیید کامل، legacy حذف نمی‌شود — فقط تغییرنام می‌شود (نسخهٔ پشتیبان می‌ماند).
//   - اگر هر دو مسیر دادهٔ واقعی و مستقل داشته باشند: هیچ Overwrite/ادغامی انجام نمی‌شود؛
//     نصب متوقف و گزارش کتبی ارائه می‌شود.
//   - شکست در هر مرحله = بازگشت به وضعیت قبل (canonical خالی می‌شود، legacy دست‌نخورده).
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

/* نقطهٔ تعویض برای تست: اجرای واقعی EXE برای --verify-data (در Build رسمی = runEngineVerifyDataDefault) */
var runEngineVerifyData = runEngineVerifyDataDefault

/* layout وضعیت Data را طبق قواعد بخش ۲.۳ تعیین می‌کند */
type dataLayout int

const (
	layoutFresh    dataLayout = iota /* نه legacy نه canonical */
	layoutUpgrade                    /* canonical واقعی؛ legacy بی‌داده */
	layoutMigrate                    /* legacy واقعی؛ canonical خالی */
	layoutConflict                   /* هر دو واقعی → توقف نصب */
)

func analyzeDataLayout() (dataLayout, error) {
	legacy, err := legacyDataDir()
	if err != nil {
		return layoutFresh, err
	}
	canonical, err := dataRoot()
	if err != nil {
		return layoutFresh, err
	}
	legacyHas := looksLikeData(legacy)
	canonicalHas := looksLikeData(canonical)
	switch {
	case legacyHas && canonicalHas:
		return layoutConflict, nil
	case legacyHas:
		return layoutMigrate, nil
	case canonicalHas:
		return layoutUpgrade, nil
	default:
		return layoutFresh, nil
	}
}

/* ---------- Hash و کپی تأییدپذیر ---------- */

/* skipMigrate: فایل‌های زمان‌اجرای بی‌معنی در انتقال (قفل/نگهبان) */
func skipMigrate(rel string) bool {
	switch rel {
	case "engine.lock", filepath.Join("engine.lock"):
		return true
	}
	return filepath.Base(rel) == "engine.guard"
}

/* hashTree: نقشهٔ Hash همهٔ فایل‌های یک پوشه (کلید = مسیر نسبی با اسلش) */
func hashTree(root string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		h, err := fileSHA256(p)
		if err != nil {
			return fmt.Errorf("hash %s: %w", rel, err)
		}
		out[filepath.ToSlash(rel)] = h
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

/* compareTreesFull: یکسان بودن کامل دو پوشه (Snapshot کامل — بدون هیچ استثنایی) */
func compareTreesFull(src, dst string) error {
	hs, err := hashTree(src)
	if err != nil {
		return err
	}
	hd, err := hashTree(dst)
	if err != nil {
		return err
	}
	return diffTrees(hs, hd)
}

/* compareTreesData: یکسان بودن با فیلتر فایل‌های volatile (قفل/نگهبان) */
func compareTreesData(src, dst string) error {
	hs, err := hashTree(src)
	if err != nil {
		return err
	}
	hd, err := hashTree(dst)
	if err != nil {
		return err
	}
	filterSkip := func(m map[string]string) map[string]string {
		out := map[string]string{}
		for k, v := range m {
			if !skipMigrate(k) {
				out[k] = v
			}
		}
		return out
	}
	return diffTrees(filterSkip(hs), filterSkip(hd))
}

func diffTrees(hs, hd map[string]string) error {
	if len(hs) != len(hd) {
		return fmt.Errorf("شمار فایل متفاوت: %d در برابر %d", len(hs), len(hd))
	}
	for rel, h1 := range hs {
		h2, ok := hd[rel]
		if !ok {
			return fmt.Errorf("فایل مفقود در مقصد: %s", rel)
		}
		if h1 != h2 {
			return fmt.Errorf("Hash نابرابر برای %s", rel)
		}
	}
	return nil
}

/* copyTreeFull: کپی کامل بدون هیچ استثنایی (Snapshot واقعی) */
func copyTreeFull(src, dst string) error {
	return copyTreeImpl(src, dst, nil)
}

/* copyTreeData: کپی با حذف فایل‌های زمان‌اجرای volatile */
func copyTreeData(src, dst string) error {
	return copyTreeImpl(src, dst, skipMigrate)
}

func copyTreeImpl(src, dst string, skip func(string) bool) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if skip != nil && skip(filepath.ToSlash(rel)) {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			in.Close()
			return err
		}
		_, cerr := io.Copy(out, in)
		in.Close()
		out.Close()
		if cerr != nil {
			return cerr
		}
		/* بازخوانی Hash مقصد = تأیید کپی فایل‌به‌فایل */
		h1, e1 := fileSHA256(p)
		h2, e2 := fileSHA256(target)
		if e1 != nil || e2 != nil || h1 != h2 {
			return fmt.Errorf("تأیید کپی ناموفق: %s", rel)
		}
		return nil
	})
}

/* ---------- گزارش مهاجرت ---------- */

type migrationReport struct {
	From        string `json:"from"`
	To          string `json:"to"`
	Backup      string `json:"backup"`
	FileCount   int    `json:"fileCount"`
	At          string `json:"at"`
	Installer   string `json:"installer"`
	DBIntegrity string `json:"dbIntegrity"`
}

/*
migrateLegacyData: انتقال امن کامل؛ خروجی گزارش برای لاگ/نشانگر.

	legacyDataDir → dataRoot ؛ stagedExe = EXE جدید برای --verify-data.
*/
func migrateLegacyData(stagedExe string) (*migrationReport, error) {
	root, err := installRoot()
	if err != nil {
		return nil, err
	}
	legacy, err := legacyDataDir()
	if err != nil {
		return nil, err
	}
	canonical, err := dataRoot()
	if err != nil {
		return nil, err
	}

	/* canonical باید خالی از دادهٔ واقعی باشد (analyzeDataLayout تضمین کرده؛ دفاع دوم) */
	if looksLikeData(canonical) {
		return nil, fmt.Errorf("مسیر مقصد از قبل داده دارد — مهاجرت ادغامی مجاز نیست")
	}
	/* اگر canonical محتوای بی‌داده دارد (ناقص/زبالهٔ زمان اجرا)، کنار بگذار؛ چیزی بی‌اجازه پاک نمی‌شود */
	if !dirEmptyOrMissing(canonical) {
		aside := filepath.Join(root, "Data-partial-"+timestamp())
		if err := os.Rename(canonical, aside); err != nil {
			return nil, fmt.Errorf("کنارگذاشتن Data ناقص مقصد ناموفق: %w", err)
		}
		logf("Data ناقص مقصد به %s منتقل شد (بدون حذف)", aside)
	}

	ts := timestamp()
	/* ۱) Snapshot کامل با تأیید Hash — قبل از هر تغییری (بدون استثنا؛ حتی قفل) */
	backup := filepath.Join(root, "Data-backup-migration-"+ts)
	if err := copyTreeFull(legacy, backup); err != nil {
		return nil, fmt.Errorf("تهیهٔ پشتیبان مهاجرت ناموفق: %w", err)
	}
	if err := compareTreesFull(legacy, backup); err != nil {
		_ = os.RemoveAll(backup)
		return nil, fmt.Errorf("تأیید پشتیبان مهاجرت ناموفق: %w", err)
	}
	logf("پشتیبان کامل مهاجرت: %s", backup)

	/* ۲) انتقال به مسیر مرجع */
	if err := copyTreeData(legacy, canonical); err != nil {
		_ = os.RemoveAll(canonical) /* canonical پیش از این خالی بود — بازگشت به قبل */
		return nil, fmt.Errorf("کپی به مسیر مرجع ناموفق: %w", err)
	}
	if err := compareTreesData(legacy, canonical); err != nil {
		_ = os.RemoveAll(canonical)
		return nil, fmt.Errorf("تأیید کپی مسیر مرجع ناموفق: %w", err)
	}

	/* ۳) صحت دیتابیس با EXE جدید (PRAGMA integrity_check) */
	counts, _ := hashTree(canonical)
	if err := runEngineVerifyData(stagedExe, canonical); err != nil {
		_ = os.RemoveAll(canonical)
		return nil, fmt.Errorf("صحت‌سنجی دیتابیس پس از انتقال ناموفق: %w", err)
	}

	/* ۴) legacy حذف نمی‌شود — با تغییرنام به‌عنوان پشتیبان دورهٔ v1.5 نگه داشته می‌شود */
	legacyKeep := filepath.Join(root, "Data-legacy-v1.5-"+ts)
	if err := os.Rename(legacy, legacyKeep); err != nil {
		return nil, fmt.Errorf("تغییرنام Data قدیمی ناموفق (داده سالم است، اما ادامهٔ نصب باید دستی بررسی شود): %w", err)
	}

	/* ۵) نشانگر مهاجرت داخل Data جدید (سابقهٔ شفاف) */
	rep := &migrationReport{
		From: legacy, To: canonical, Backup: backup,
		FileCount: len(counts), At: time.Now().UTC().Format(time.RFC3339),
		Installer: AppVersion, DBIntegrity: "ok",
	}
	if b, err := json.MarshalIndent(rep, "", "  "); err == nil {
		_ = os.MkdirAll(filepath.Join(canonical, "settings"), 0o755)
		_ = os.WriteFile(filepath.Join(canonical, "settings", "migration-installer.json"), append(b, '\n'), 0o644)
	}
	return rep, nil
}

/* runEngineVerifyDataDefault: اجرای EXE --verify-data --data <dir> با مهلت */
func runEngineVerifyDataDefault(exe, dataDir string) error {
	/* در ویندوز EXE واقعی؛ در تست‌های لینوکسی منطق با هوک تعویض می‌شود */
	return execVerifyData(exe, dataDir)
}

func timestamp() string { return time.Now().UTC().Format("20060102-150405") }

/* install.marker — قرارداد مشترک نصاب/موتور (موتور در engine/main.go همین ساختار را می‌خواند) */
type installMarker struct {
	Schema  int    `json:"schema"`
	DataDir string `json:"dataDir"`
}

/* writeInstallMarker: نشانهٔ مسیر مرجع Data کنار EXE (قرارداد با engine/resolveDataRoot) */
func writeInstallMarker() error {
	app, err := appDir()
	if err != nil {
		return err
	}
	marker := installMarker{Schema: 1, DataDir: filepath.Join("..", "Data")}
	b, err := json.MarshalIndent(marker, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(app, "install.marker"), append(b, '\n'), 0o644)
}

/* conflictReport: گزارش کتبی تعارض دو Data — راهنمای گام‌به‌گام تصمیم کاربر */
func conflictReport(legacy, canonical string) string {
	return fmt.Sprintf(
		"هشدار: در هر دو مسیر زیر دادهٔ واقعی برنامه پیدا شد:\n\n"+
			"  ۱) %s\n"+
			"  ۲) %s\n\n"+
			"برای جلوگیری از از دست رفتن اطلاعات، نصب متوقف شد و هیچ فایلی تغییر نکرد.\n\n"+
			"راه حل:\n"+
			"  - اگر دادهٔ مسیر ۱ (نسخهٔ v1.5.0) درست است: پوشهٔ Data مسیر ۲ را دستی به نام دیگری تغییر دهید و نصب را دوباره اجرا کنید.\n"+
			"  - اگر دادهٔ مسیر ۲ درست است: پوشهٔ Data مسیر ۱ را دستی به نام دیگری تغییر دهید و نصب را دوباره اجرا کنید.\n"+
			"  - در هر حالتی هیچ‌کدام را حذف نکنید تا از محتوا مطمئن شوید.", legacy, canonical)
}
