// restore_worker.go — Restore Worker مستقل از چرخهٔ عمر موتور/سرویس
//
// فرایند HTTP فقطZIP را اعتبارسنجی و پشتیبان می‌سازد و سپس این Worker را
// مستقل اجرا می‌کند. Worker با SCM یا Shutdown تمیز، موتور را متوقف می‌کند و
// پیش از Rename قفل مشترک Data را می‌گیرد؛ بنابراین handle داخل درخت database
// دیگر با تعویض آن تعارض ندارد.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

var (
	restoreStopEngine    = stopRestoreEngine
	restoreStartEngine   = startRestoreEngine
	restoreWaitForHealth = waitForRestoreHealth
)

var spawnRestoreWorkerProcess = func(root, id string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return spawnDetachedProcess(exe, "--restore-worker", id, "--data", root)
}

func acquireRestoreNamedLock(root, name string) (*os.File, error) {
	dir := restoreOpsDir(root)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return acquireFileLock(filepath.Join(dir, name))
}

/*
	admission فقط برای بررسی «یک عملیات فعال» و ساخت Journal است؛ Worker با

worker.lock مستقل جلوی اجرای دو Worker را می‌گیرد. هر دو پس از Crash آزادند.
*/
func withRestoreAdmission(root string, fn func() error) error {
	lock, err := acquireRestoreNamedLock(root, restoreAdmissionLockName)
	if err != nil {
		return fmt.Errorf("بررسی عملیات بازیابی هم‌زمان ناموفق: %w", err)
	}
	defer releaseDataGuard(lock)
	return fn()
}

func restoreWorkerIsRunning(root string) bool {
	lock, err := acquireRestoreNamedLock(root, restoreWorkerLockName)
	if err != nil {
		return true
	}
	releaseDataGuard(lock)
	return false
}

func runRestoreWorker(root, id string, lg *log.Logger) int {
	lock, err := acquireRestoreNamedLock(root, restoreWorkerLockName)
	if err != nil {
		logRestore(lg, "Restore Worker %s هم‌زمان رد شد: %v", id, err)
		return 2
	}
	defer releaseDataGuard(lock)

	j, err := readRestoreJournal(root, id)
	if err != nil {
		logRestore(lg, "خواندن Journal %s: %v", id, err)
		return 1
	}
	if j.State == restoreStateRecoveryRequired {
		return recoverInterruptedSwap(root, j, lg)
	}
	if restoreTerminal(j.State) {
		if j.State == restoreStateCompleted {
			return 0
		}
		return 1
	}
	originalState := j.State
	j.WorkerPID = os.Getpid()
	j.Resumed = originalState != restoreStateValidating && originalState != restoreStatePreparing
	if err := writeRestoreJournal(root, j); err != nil {
		logRestore(lg, "ثبت Worker PID ناموفق: %v", err)
		return 1
	}
	logRestore(lg, "Restore Worker %s شروع شد (phase=%s, resumed=%v, pid=%d)", id, j.State, j.Resumed, os.Getpid())

	/* پس از Crash در میانهٔ تعویض، امن‌ترین راه ازسرگیری Rollback است؛
	   در starting/waiting داده و Verify تمام شده و نباید دوباره Rollback شود. */
	if j.State == restoreStateSwapping || j.State == restoreStateVerifying || j.State == restoreStateRollingBack {
		return recoverInterruptedSwap(root, j, lg)
	}
	if j.State == restoreStateStartingService || j.State == restoreStateWaitingHealth {
		return startRestoredEngineAndVerify(root, j, nil, nil, lg)
	}
	if len(j.Moved) > 0 || j.MovingTree != "" || len(j.RestoredTrees) > 0 {
		return recoverInterruptedSwap(root, j, lg)
	}

	if err := setRestoreState(root, j, restoreStatePreparing); err != nil {
		return workerJournalFailure(root, j, lg, err)
	}
	zipBytes, err := os.ReadFile(restoreSourcePath(root, id))
	if err != nil {
		return failBeforeSwap(root, j, lg, err)
	}
	sum := sha256.Sum256(zipBytes)
	if hex.EncodeToString(sum[:]) != j.SourceSHA256 {
		return failBeforeSwap(root, j, lg, fmt.Errorf("SHA-256 فایل ZIP با Journal نمی‌خواند؛ فایل پس از پذیرش تغییر کرده است"))
	}
	plan, err := prepareRestoreStage(root, zipBytes, restoreStageDir(root, id))
	if err != nil {
		return failBeforeSwap(root, j, lg, fmt.Errorf("اعتبارسنجی مجدد ZIP: %w", err))
	}
	if j.Mode != "rescue" && j.Mode != "cli-rescue" {
		if err := validatePreRestoreArchive(root, j); err != nil {
			return failBeforeSwap(root, j, lg, err)
		}
	}

	guard, err := stopEngineAndAcquireGuard(root, j, lg)
	if err != nil {
		return failBeforeSwap(root, j, lg, err)
	}
	res, commitErr := commitRestoreJournal(root, j, plan, j.Mode == "rescue" || j.Mode == "cli-rescue")
	if commitErr != nil {
		logRestore(lg, "تعویض داده ناموفق: %v", commitErr)
		return finishFailedWorker(root, j, guard, lg)
	}
	j.Result = res
	if err := prepareRestoredDatabaseForStart(root, j); err != nil {
		j.recordError(fmt.Errorf("آماده‌سازی دیتابیس بازیابی‌شده ناموفق: %w", err))
		if rbErr := rollbackChangedData(root, j); rbErr != nil {
			j.RollbackError = rbErr.Error()
			j.RollbackStatus = restoreRollbackFailed
			_ = setRestoreState(root, j, restoreStateRecoveryRequired)
			releaseDataGuard(guard)
			return 1
		}
		return finishFailedWorker(root, j, guard, lg)
	}
	return startRestoredEngineAndVerify(root, j, guard, nil, lg)
}

func logRestore(lg *log.Logger, format string, args ...interface{}) {
	if lg != nil {
		lg.Printf("[restore] "+format, args...)
	}
}

func workerJournalFailure(root string, j *RestoreJournal, lg *log.Logger, err error) int {
	logRestore(lg, "Journal نوشته نشد؛ عملیات متوقف شد: %v", err)
	return 1
}

func failBeforeSwap(root string, j *RestoreJournal, lg *log.Logger, err error) int {
	if len(j.Moved) > 0 || j.MovingTree != "" || len(j.RestoredTrees) > 0 {
		j.recordError(err)
		j.RollbackStatus = restoreRollbackFailed
		j.RollbackError = "عملیات پس از جابه‌جایی داده متوقف شد؛ درخت‌ها و Journal برای Rollback حفظ شدند."
		_ = setRestoreState(root, j, restoreStateRecoveryRequired)
		logRestore(lg, "توقف ناگهانی پس از جابه‌جایی؛ اجازهٔ شروع موتور داده نشد: %v", err)
		return 1
	}
	j.recordError(err)
	j.RollbackStatus = restoreRollbackNotNeeded
	if j.State == restoreStateStoppingService || j.State == restoreStateWaitingShutdown {
		/* توقف ناموفق است؛ اگر موتور متوقف شده ولی Guard گرفته نشده،
		   هیچ Rename انجام نشده و موتور قبلی دوباره راه می‌افتد. */
		j.State = restoreStatePreparing
		return finishFailedWorker(root, j, nil, lg)
	}
	if saveErr := setRestoreState(root, j, restoreStateFailed); saveErr != nil {
		logRestore(lg, "ثبت خطای پیش از تعویض ناموفق: %v", saveErr)
	}
	logRestore(lg, "Restore پیش از تعویض متوقف شد: %v", err)
	return 1
}

func validatePreRestoreArchive(root string, j *RestoreJournal) error {
	if j.PreRestore == "" {
		return fmt.Errorf("پشتیبان پیش از Restore ثبت نشده؛ تعویض داده مجاز نیست")
	}
	path := filepath.Join(root, "backups", filepath.Base(j.PreRestore))
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("خواندن پشتیبان پیش از Restore: %w", err)
	}
	checkDir := filepath.Join(restoreOpDir(root, j.ID), "prebackup-check")
	defer os.RemoveAll(checkDir)
	plan, err := prepareRestoreStage(root, b, checkDir)
	if err != nil {
		return fmt.Errorf("پشتیبان پیش از Restore قابل اعتبارسنجی نیست: %w", err)
	}
	_ = plan
	return nil
}

func stopEngineAndAcquireGuard(root string, j *RestoreJournal, lg *log.Logger) (*os.File, error) {
	if err := setRestoreState(root, j, restoreStateStoppingService); err != nil {
		return nil, err
	}
	if err := restoreStopEngine(root, j.Mode); err != nil {
		return nil, fmt.Errorf("توقف موتور/سرویس: %w", err)
	}
	if err := setRestoreState(root, j, restoreStateWaitingShutdown); err != nil {
		return nil, err
	}
	guard, err := acquireDataGuardWait(root, 45*time.Second)
	if err != nil {
		return nil, fmt.Errorf("آزادشدن قفل و Handleهای Data: %w", err)
	}
	if healthAlive(root) {
		releaseDataGuard(guard)
		return nil, fmt.Errorf("یک نمونهٔ سرور هنوز روی همین Data پاسخ می‌دهد؛ تعویض انجام نشد")
	}
	return guard, nil
}

func prepareRestoredDatabaseForStart(root string, j *RestoreJournal) error {
	st, err := openStore(root, nil)
	if err != nil {
		return err
	}
	defer st.Close()
	if _, err := st.db.Exec("UPDATE sessions SET revoked_at=? WHERE revoked_at IS NULL",
		time.Now().UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("ابطال نشست‌های قدیمی: %w", err)
	}
	if err := st.SetMeta("last_restore_at", time.Now().UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("ثبت زمان بازیابی: %w", err)
	}
	return nil
}

func startRestoredEngineAndVerify(root string, j *RestoreJournal, guard *os.File, failure error, lg *log.Logger) int {
	if guard == nil && j.State != restoreStateStartingService && j.State != restoreStateWaitingHealth {
		/* شکست پیش از تعویض یا Rollback کامل: داده ثابت است، اما موتور جدید
		   فقط با این وضعیت اجازهٔ شروع دارد. */
		if err := setRestoreState(root, j, restoreStateStartingService); err != nil {
			return workerJournalFailure(root, j, lg, err)
		}
	}
	if guard != nil {
		if err := setRestoreState(root, j, restoreStateStartingService); err != nil {
			releaseDataGuard(guard)
			return workerJournalFailure(root, j, lg, err)
		}
		/* از این نقطه داده ثابت است؛ موتور مجاز به گرفتن Guard و ادامه است. */
		releaseDataGuard(guard)
	}
	if err := restoreStartEngine(root, j.Mode); err != nil {
		if failure != nil {
			j.recordErrorText(restoreErrorMessage(failure) + "\nراه‌اندازی مجدد نسخهٔ قبلی نیز ناموفق: " + err.Error())
			j.RollbackStatus = restoreRollbackFailed
			_ = setRestoreState(root, j, restoreStateRecoveryRequired)
			return 1
		}
		return rollbackAfterStartedFailure(root, j, lg, fmt.Errorf("راه‌اندازی موتور پس از Restore: %w", err))
	}
	if err := setRestoreState(root, j, restoreStateWaitingHealth); err != nil {
		return workerJournalFailure(root, j, lg, err)
	}
	if !restoreWaitForHealth(root, 50*time.Second) {
		err := fmt.Errorf("Health Endpoint پس از Restore در مهلت مقرر آماده نشد")
		if failure != nil {
			j.recordErrorText(restoreErrorMessage(failure) + "\n" + err.Error() + "\nنسخهٔ سالم قبلی و پشتیبان‌ها حفظ شده‌اند.")
			j.RollbackStatus = restoreRollbackFailed
			_ = setRestoreState(root, j, restoreStateRecoveryRequired)
			return 1
		}
		return rollbackAfterStartedFailure(root, j, lg, err)
	}
	j.HealthVerified = true
	if failure == nil {
		j.Error = ""
		j.FailedPhase = ""
	}
	if failure != nil {
		j.Error = restoreErrorMessage(failure)
		j.Warnings = append(j.Warnings, "نسخهٔ قبلی بازگردانده شد و Health آن تأیید شد.")
		if err := auditRestoreOutcome(root, j, "failed"); err != nil {
			j.Warnings = append(j.Warnings, "ثبت Audit شکست Restore ناموفق: "+err.Error())
		}
		if err := setRestoreState(root, j, restoreStateFailed); err != nil {
			return workerJournalFailure(root, j, lg, err)
		}
		cleanupRestoreArtifacts(root, j, false)
		return 1
	}
	if err := auditRestoreOutcome(root, j, "ok"); err != nil {
		j.Warnings = append(j.Warnings, "ثبت Audit موفقیت Restore ناموفق: "+err.Error())
	}
	if err := setRestoreState(root, j, restoreStateCompleted); err != nil {
		return workerJournalFailure(root, j, lg, err)
	}
	cleanupRestoreArtifacts(root, j, false)
	/* فقط پس از Verify + Health واقعی؛ Journal و pre-restore همیشه می‌مانند. */
	if err := os.RemoveAll(restoreOldDir(root, j.ID)); err != nil {
		logRestore(lg, "پاک‌سازی درخت قدیمی پس از موفقیت ناموفق: %v", err)
	}
	if err := os.RemoveAll(restoreStageDir(root, j.ID)); err != nil {
		logRestore(lg, "پاک‌سازی staging ناموفق: %v", err)
	}
	return 0
}

func rollbackAfterStartedFailure(root string, j *RestoreJournal, lg *log.Logger, cause error) int {
	logRestore(lg, "Rollback پس از راه‌اندازی ناموفق: %v", cause)
	j.recordError(cause)
	if err := setRestoreState(root, j, restoreStateRollingBack); err != nil {
		return workerJournalFailure(root, j, lg, err)
	}
	guard, err := stopEngineAndAcquireGuard(root, j, lg)
	if err != nil {
		j.RollbackError = "توقف نمونهٔ جدید برای Rollback: " + err.Error()
		j.RollbackStatus = restoreRollbackFailed
		_ = setRestoreState(root, j, restoreStateRecoveryRequired)
		return 1
	}
	if err := rollbackChangedData(root, j); err != nil {
		releaseDataGuard(guard)
		j.RollbackError = err.Error()
		j.RollbackStatus = restoreRollbackFailed
		_ = setRestoreState(root, j, restoreStateRecoveryRequired)
		return 1
	}
	return startRestoredEngineAndVerify(root, j, guard, cause, lg)
}

func recoverInterruptedSwap(root string, j *RestoreJournal, lg *log.Logger) int {
	logRestore(lg, "عملیات نیمه‌تمام شناسایی شد؛ Rollback ایمن شروع می‌شود")
	j.Warnings = append(j.Warnings, "Worker پیش‌تر قطع شده بود؛ عملیات نیمه‌تمام دوباره بررسی شد.")
	j.recordErrorText("پردازش Worker در میانهٔ تعویض قطع شد؛ نسخهٔ قبلی بازگردانده شد.")
	guard, err := stopEngineAndAcquireGuard(root, j, lg)
	if err != nil {
		j.RollbackError = err.Error()
		j.RollbackStatus = restoreRollbackFailed
		_ = setRestoreState(root, j, restoreStateRecoveryRequired)
		return 1
	}
	if err := rollbackChangedData(root, j); err != nil {
		releaseDataGuard(guard)
		j.RollbackError = err.Error()
		j.RollbackStatus = restoreRollbackFailed
		_ = setRestoreState(root, j, restoreStateRecoveryRequired)
		return 1
	}
	return startRestoredEngineAndVerify(root, j, guard, fmt.Errorf("%s", j.Error), lg)
}

func finishFailedWorker(root string, j *RestoreJournal, guard *os.File, lg *log.Logger) int {
	if j.RollbackStatus == restoreRollbackFailed {
		if guard != nil {
			releaseDataGuard(guard)
		}
		_ = setRestoreState(root, j, restoreStateRecoveryRequired)
		return 1
	}
	cause := fmt.Errorf("%s", j.Error)
	return startRestoredEngineAndVerify(root, j, guard, cause, lg)
}

func rollbackChangedData(root string, j *RestoreJournal) error {
	if len(j.Moved) == 0 && j.MovingTree == "" {
		j.RollbackStatus = restoreRollbackNotNeeded
		return nil
	}
	j.RollbackStatus = restoreRollbackFailed
	if err := setRestoreState(root, j, restoreStateRollingBack); err != nil {
		return err
	}
	if err := rollbackRestoreJournal(root, j); err != nil {
		j.RollbackError = err.Error()
		return err
	}
	if err := verifySQLite(dbPath(root)); err != nil {
		j.recordError(fmt.Errorf("فایل‌های قبلی برگشتند اما دیتابیس قبلی صحت‌سنجی نشد: %w", err))
		j.RollbackError = j.Error
		return fmt.Errorf("%s", j.RollbackError)
	}
	j.RollbackStatus = restoreRollbackCompleted
	j.RollbackError = ""
	j.RollbackPendingTree = ""
	return writeRestoreJournal(root, j)
}

func auditRestoreOutcome(root string, j *RestoreJournal, result string) error {
	st, err := openStore(root, nil)
	if err != nil {
		return err
	}
	defer st.Close()
	detail := "phase=" + j.State
	if j.Result != nil {
		detail = fmt.Sprintf("products=%d files=%d rollback=%s", j.Result.Products, j.Result.Files, j.RollbackStatus)
	}
	if result == "failed" {
		detail += " error=" + j.Error
	}
	return st.auditWithError(j.RequestUserID, j.RequestedBy, "backup.restore", "backup", j.ID, j.RequestIP, result, detail)
}

func waitForRestoreHealth(root string, timeout time.Duration) bool {
	cfg, err := loadServerConfig(root)
	if err != nil {
		return false
	}
	client, scheme, err := restoreLocalClient(root, 2*time.Second)
	if err != nil {
		return false
	}
	url := fmt.Sprintf("%s://127.0.0.1:%d/api/health", scheme, cfg.Port)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := client.Get(url)
		if err == nil {
			var health struct {
				OK   bool   `json:"ok"`
				Mode string `json:"mode"`
			}
			err = json.NewDecoder(resp.Body).Decode(&health)
			resp.Body.Close()
			if err == nil && resp.StatusCode == http.StatusOK && health.OK && health.Mode == "server" {
				return true
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return false
}

/*
	راه‌اندازی مجدد پس از Crash/reboot: تا وقتی Journal فعالی هست، موتور عادی

روی داده halt می‌کند. اگر Worker زنده نیست، Worker بازیابی مستقل تولید می‌شود.
*/
func guardInterruptedRestoreAtStartup(root string) bool {
	j, err := findActiveRestoreJournal(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Journal بازیابی نیمه‌تمام قابل خواندن نیست؛ موتور شروع نشد:", err)
		return true
	}
	if j == nil {
		return false
	}
	if restoreWorkerIsRunning(root) {
		if j.State == restoreStateStartingService || j.State == restoreStateWaitingHealth {
			return false /* موتورِ همین Worker مجاز به شروع است */
		}
		/* (3.2.1) هیچ شاخه‌ای ساکت خارج نمی‌شود — علت همیشه در stderr است */
		fmt.Fprintln(os.Stderr, "بازیابی نیمه‌تمام در حال اجراست (Worker فعال، وضعیت: "+j.State+") — شروع عادی موتور رد شد")
		return true
	}
	if j.WorkerPID == 0 && restoreSubmitterActive(j) {
		fmt.Fprintln(os.Stderr, "فرایند پذیرش بازیابی هنوز فعال است (وضعیت: "+j.State+") — شروع عادی موتور رد شد")
		return true
	}
	if err := spawnRestoreWorkerProcess(root, j.ID); err != nil {
		fmt.Fprintln(os.Stderr, "اجرای Worker بازیابی نیمه‌تمام ناموفق:", err)
	} else {
		fmt.Fprintln(os.Stderr, "ژورنال بازیابی نیمه‌تمام فعال است (وضعیت: "+j.State+") — Worker بازیابی مستقل تولید شد؛ پس از تکمیل آن دوباره اجرا کنید")
	}
	return true
}

func readRestoreUpload(path string, r io.Reader) (string, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, 200*1024*1024+1))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(path + ".tmp")
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(path + ".tmp")
		return "", closeErr
	}
	if n > 200*1024*1024 {
		_ = os.Remove(path + ".tmp")
		return "", fmt.Errorf("فایل ZIP بزرگ‌تر از حد مجاز ۲۰۰ مگابایت است")
	}
	if n < 22 {
		return "", fmt.Errorf("فایل ZIP خالی است")
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func cleanupRestoreArtifacts(root string, j *RestoreJournal, preserveRecovery bool) {
	if preserveRecovery {
		return
	}
	if err := os.RemoveAll(restoreStageDir(root, j.ID)); err != nil {
		logRestore(nil, "پاک‌سازی staging پس از نتیجهٔ نهایی: %v", err)
	}
	if err := os.Remove(restoreSourcePath(root, j.ID)); err != nil && !os.IsNotExist(err) {
		logRestore(nil, "پاک‌سازی ZIP عملیات پس از نتیجهٔ نهایی: %v", err)
	}
}

func restoreSubmitterActive(j *RestoreJournal) bool {
	if !restoreProcessAlive(j.SubmitterPID) {
		return false
	}
	updated, _ := time.Parse(time.RFC3339Nano, j.UpdatedAt)
	if restoreProcessMatchesExecutable(j.SubmitterPID) {
		return time.Since(updated) < restoreInterruptedStaleAfter
	}
	/* PID ممکن است پس از Restart به فرایند دیگری رسیده باشد. */
	return time.Since(updated) < 30*time.Second
}
