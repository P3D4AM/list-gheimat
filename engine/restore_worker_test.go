package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRestoreDataGuardOutsideSwappableTrees(t *testing.T) {
	root := t.TempDir()
	if err := ensureDataDirs(root); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(root, "database", "engine.guard")
	if err := os.WriteFile(legacy, []byte("legacy"), 0o600); err != nil {
		t.Fatal(err)
	}
	if dataGuardPath(root) != filepath.Join(root, "data.guard.lock") {
		t.Fatalf("قفل جدید باید بیرون درخت‌های قابل تعویض باشد: %s", dataGuardPath(root))
	}
	g, err := acquireDataGuard(root)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseDataGuard(g)
	/* Handle قفل عمداً باز است؛ Rename پوشهٔ database باید روی ویندوز هم موفق شود. */
	old := filepath.Join(root, "database")
	renamed := filepath.Join(root, "database-renamed")
	if err := os.Rename(old, renamed); err != nil {
		t.Fatalf("قفل Data هنوز Rename را مسدود می‌کند: %v", err)
	}
	if err := os.Rename(renamed, old); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Fatalf("فایل قدیمی نباید حذف شود: %v", err)
	}
}

func TestRestoreConcurrentGuardAdmitsOnlyOneOwner(t *testing.T) {
	root := t.TempDir()
	var active, maximum atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			g, err := acquireDataGuard(root)
			if err == nil {
				n := active.Add(1)
				for old := maximum.Load(); n > old && !maximum.CompareAndSwap(old, n); old = maximum.Load() {
				}
				time.Sleep(5 * time.Millisecond)
				active.Add(-1)
				releaseDataGuard(g)
			}
		}()
	}
	close(start)
	wg.Wait()
	if maximum.Load() != 1 {
		t.Fatalf("حداکثر مالک هم‌زمان قفل باید ۱ باشد: %d", maximum.Load())
	}
}

func TestRestoreJournalAtomicAndRejectsConcurrentOperation(t *testing.T) {
	root := t.TempDir()
	first := newRestoreJournal(root, newID(), "console", "aa", "")
	if err := writeRestoreJournal(root, first); err != nil {
		t.Fatal(err)
	}
	second := newRestoreJournal(root, newID(), "console", "bb", "")
	if err := writeRestoreJournal(root, second); err != nil {
		t.Fatal(err)
	}
	active, err := findActiveRestoreJournal(root)
	if err != nil || active == nil || active.ID != second.ID {
		t.Fatalf("Journal فعال جدید بازیابی نشد: %+v %v", active, err)
	}
	if err := setRestoreState(root, first, restoreStateCompleted); err != nil {
		t.Fatal(err)
	}
	if err := setRestoreState(root, second, restoreStateFailed); err != nil {
		t.Fatal(err)
	}
	active, err = findActiveRestoreJournal(root)
	if err != nil || active != nil {
		t.Fatalf("Journal نهایی نباید فعال بماند: %+v %v", active, err)
	}
	if _, err := readRestoreJournal(root, "../escape"); err == nil {
		t.Fatal("شناسهٔ مسیر ناامن باید رد شود")
	}
	entries, _ := os.ReadDir(restoreOpDir(root, first.ID))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".restore-write-") {
			t.Fatalf("فایل موقت Journal باقی مانده است: %s", e.Name())
		}
	}
}

func TestRestoreRollbackRenameFailurePerTree(t *testing.T) {
	for _, tree := range backupTrees {
		t.Run(tree, func(t *testing.T) {
			root := t.TempDir()
			id := newID()
			j := newRestoreJournal(root, id, "cli", "", "")
			j.State = restoreStateRollingBack
			j.Moved = []movedTree{{Name: tree, Existed: true}}
			oldDir := restoreOldDir(root, id)
			if err := os.MkdirAll(filepath.Join(oldDir, tree), 0o700); err != nil {
				t.Fatal(err)
			}
			safe := filepath.Join(oldDir, tree, "safe.txt")
			if err := os.WriteFile(safe, []byte("last-good"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(root, tree), 0o700); err != nil {
				t.Fatal(err)
			}
			originalRename := restoreRename
			restoreRename = func(src, dst string) error {
				if dst == filepath.Join(root, tree) {
					return errors.New("injected rename failure")
				}
				return originalRename(src, dst)
			}
			defer func() { restoreRename = originalRename }()
			if err := rollbackRestoreJournal(root, j); err == nil {
				t.Fatal("شکست Rename باید به فراخواننده برگردد")
			}
			data, err := os.ReadFile(safe)
			if err != nil || string(data) != "last-good" {
				t.Fatalf("آخرین نسخهٔ سالم نباید حذف شود: %q %v", data, err)
			}
		})
	}
}

func TestRestoreRollbackRemoveFailureKeepsSafeTree(t *testing.T) {
	root := t.TempDir()
	id := newID()
	j := newRestoreJournal(root, id, "cli", "", "")
	j.Moved = []movedTree{{Name: "images", Existed: true}}
	if err := os.MkdirAll(filepath.Join(restoreOldDir(root, id), "images"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(restoreOldDir(root, id), "images", "safe"), []byte("safe"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "images"), 0o700); err != nil {
		t.Fatal(err)
	}
	original := restoreRemoveAll
	restoreRemoveAll = func(string) error { return errors.New("injected RemoveAll failure") }
	defer func() { restoreRemoveAll = original }()
	if err := rollbackRestoreJournal(root, j); err == nil {
		t.Fatal("خطای RemoveAll نباید نادیده گرفته شود")
	}
	if _, err := os.Stat(filepath.Join(restoreOldDir(root, id), "images", "safe")); err != nil {
		t.Fatal("نسخهٔ سالم پس از شکست حذف نشد")
	}
}

func validRestorePlanForTest(t *testing.T, root string, products int) *restorePlan {
	t.Helper()
	s, err := openStore(root, testLogger)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveState(sampleState(products), ValidateReport{}); err != nil {
		t.Fatal(err)
	}
	name, _, err := s.CreateBackup()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "backups", name))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := prepareRestoreStage(root, b, filepath.Join(root, "test-stage"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(plan.cleanup)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestRestoreCommitCopyFailureRollsBackEveryTree(t *testing.T) {
	for _, failedTree := range backupTrees {
		t.Run(failedTree, func(t *testing.T) {
			root := t.TempDir()
			if err := ensureDataDirs(root); err != nil {
				t.Fatal(err)
			}
			plan := validRestorePlanForTest(t, root, 2)
			for _, tree := range backupTrees {
				src := filepath.Join(plan.stage, tree)
				if _, err := os.Stat(src); os.IsNotExist(err) {
					if err := os.MkdirAll(src, 0o700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(src, "copy-fixture.txt"), []byte(tree), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			j := newRestoreJournal(root, newID(), "cli", "", "")
			original := restoreCopyTree
			restoreCopyTree = func(src, dst string) error {
				if filepath.Base(src) == failedTree {
					return errors.New("injected copy failure")
				}
				return original(src, dst)
			}
			defer func() { restoreCopyTree = original }()
			_, err := commitRestoreJournal(root, j, plan, false)
			restoreCopyTree = original
			if err == nil {
				t.Fatal("شکست Copy باید گزارش شود")
			}
			if j.State != restoreStateFailed || j.RollbackStatus != restoreRollbackCompleted {
				t.Fatalf("Rollback ناقص موفق گزارش شد: state=%s rollback=%s", j.State, j.RollbackStatus)
			}
			st, err := openStore(root, testLogger)
			if err != nil {
				t.Fatalf("دیتابیس قبلی پس از Rollback باز نمی‌شود: %v", err)
			}
			defer st.Close()
			c, _ := st.Counts()
			if c.Products != 2 {
				t.Fatalf("دادهٔ قبلی برنگشت: %+v", c)
			}
		})
	}
}

func TestRestoreOpenAndIntegrityFailuresRollback(t *testing.T) {
	for _, kind := range []string{"open", "integrity"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			if err := ensureDataDirs(root); err != nil {
				t.Fatal(err)
			}
			plan := validRestorePlanForTest(t, root, 1)
			j := newRestoreJournal(root, newID(), "cli", "", "")
			if kind == "open" {
				original := restoreOpenStore
				restoreOpenStore = func(string, *log.Logger) (*Store, error) { return nil, errors.New("injected open failure") }
				defer func() { restoreOpenStore = original }()
			} else {
				original := restoreVerifySQLite
				restoreVerifySQLite = func(string) error { return errors.New("injected integrity failure") }
				defer func() { restoreVerifySQLite = original }()
			}
			_, err := commitRestoreJournal(root, j, plan, false)
			if err == nil || j.State != restoreStateFailed || j.RollbackStatus != restoreRollbackCompleted {
				t.Fatalf("شکست Verify باید Rollback کامل کند: %v state=%s rollback=%s", err, j.State, j.RollbackStatus)
			}
		})
	}
}

func TestRestoreCrashRollbackPendingAfterRename(t *testing.T) {
	root := t.TempDir()
	if err := ensureDataDirs(root); err != nil {
		t.Fatal(err)
	}
	id := newID()
	j := newRestoreJournal(root, id, "cli", "", "")
	j.Moved = []movedTree{{Name: "images", Existed: true}}
	j.RollbackPendingTree = "images"
	/* old دیگر نیست چون Rename بازگشتی پیش از Crash انجام شده؛ مقصد نسخهٔ سالم است. */
	if err := os.MkdirAll(filepath.Join(root, "images"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeRestoreJournal(root, j); err != nil {
		t.Fatal(err)
	}
	if err := rollbackRestoreJournal(root, j); err != nil {
		t.Fatalf("تشخیص Rename بازگشتیِ کامل‌شده ناموفق: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "images")); err != nil {
		t.Fatal("مقصد سالم نباید حذف شود")
	}
}

func TestRestoreStartOrHealthFailureRollsBackAndStartsPrevious(t *testing.T) {
	for _, kind := range []string{"start", "health"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			if err := ensureDataDirs(root); err != nil {
				t.Fatal(err)
			}
			plan := validRestorePlanForTest(t, root, 2)
			/* نسخهٔ فعلی یک محصول و بکاپ دو محصول؛ Rollback باید تعداد قبلی را برگرداند. */
			old, err := openStore(root, testLogger)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := old.SaveState(sampleState(1), ValidateReport{}); err != nil {
				t.Fatal(err)
			}
			if err := old.Close(); err != nil {
				t.Fatal(err)
			}
			j := newRestoreJournal(root, newID(), "cli", "", "")
			if _, err := commitRestoreJournal(root, j, plan, false); err != nil {
				t.Fatal(err)
			}
			originalStart, originalStop, originalHealth := restoreStartEngine, restoreStopEngine, restoreWaitForHealth
			starts := 0
			restoreStopEngine = func(string, string) error { return nil }
			/* ورود به تابع، معادل شکست راه‌اندازی نسخهٔ جدید است؛ در این مسیر
			   فقط راه‌اندازی نسخهٔ قبلی تزریقی و همیشه موفق است. */
			restoreStartEngine = func(string, string) error {
				starts++
				return nil
			}
			restoreWaitForHealth = func(string, time.Duration) bool { return true }
			defer func() {
				restoreStartEngine, restoreStopEngine, restoreWaitForHealth = originalStart, originalStop, originalHealth
			}()
			code := rollbackAfterStartedFailure(root, j, testLogger, errors.New("injected start/health failure"))
			if code != 1 || j.State != restoreStateFailed || j.RollbackStatus != restoreRollbackCompleted || !j.HealthVerified {
				t.Fatalf("شکست راه‌اندازی باید Rollback و Health نسخهٔ قبلی را اثبات کند: code=%d state=%s rollback=%s health=%v error=%q rollbackError=%q", code, j.State, j.RollbackStatus, j.HealthVerified, j.Error, j.RollbackError)
			}
			st, err := openStore(root, testLogger)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			c, _ := st.Counts()
			if c.Products != 1 {
				t.Fatalf("نسخهٔ قبلی بازگردانده نشد: %+v", c)
			}
		})
	}
}

func TestRestoreAcceptsLegacyFormatOne(t *testing.T) {
	s, root := newTestStore(t)
	if _, err := s.SaveState(sampleState(1), ValidateReport{}); err != nil {
		t.Fatal(err)
	}
	name, _, err := s.CreateBackup()
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(filepath.Join(root, "backups", name))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, file := range zr.File {
		rc, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if file.Name == "manifest.json" {
			var mf Manifest
			if err := json.Unmarshal(content, &mf); err != nil {
				t.Fatal(err)
			}
			mf.Format = BackupMinFormat
			content, err = json.Marshal(mf)
			if err != nil {
				t.Fatal(err)
			}
		}
		w, err := zw.Create(file.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RestoreBackup(buf.Bytes()); err != nil {
		t.Fatalf("فرمت پشتیبان قدیمی باید پشتیبانی شود: %v", err)
	}
}

func TestRestoreFailureBeforeSwapAllowsPreviousEngine(t *testing.T) {
	root := t.TempDir()
	if err := ensureDataDirs(root); err != nil {
		t.Fatal(err)
	}
	plan := validRestorePlanForTest(t, root, 1)
	_ = plan
	j := newRestoreJournal(root, newID(), "cli", "", "")
	j.State = restoreStatePreparing
	j.Error = "injected pre-swap failure"
	originalStart, originalHealth := restoreStartEngine, restoreWaitForHealth
	restoreStartEngine = func(string, string) error {
		if j.State != restoreStateStartingService && j.State != restoreStateWaitingHealth {
			return errors.New("previous engine would be blocked by active restore journal")
		}
		return nil
	}
	restoreWaitForHealth = func(string, time.Duration) bool { return true }
	defer func() { restoreStartEngine, restoreWaitForHealth = originalStart, originalHealth }()
	if code := startRestoredEngineAndVerify(root, j, nil, errors.New(j.Error), testLogger); code != 1 || j.State != restoreStateFailed {
		t.Fatalf("شکست پیش از تعویض باید نسخهٔ قبلی را بالا بیاورد: code=%d state=%s error=%s", code, j.State, j.Error)
	}
}

func TestRestoreHTTPHandsOffAndExposesPersistentStatus(t *testing.T) {
	a, srv := newServerApp(t)
	mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)
	c := newJarClient()
	loginAs(t, srv, c, "root", "root-password-12345")
	if r, _ := putState(t, c, srv, sampleStateJSON(1), nil); r.StatusCode != http.StatusOK {
		t.Fatalf("setup: %d", r.StatusCode)
	}
	name, _, err := a.Store.CreateBackup()
	if err != nil {
		t.Fatal(err)
	}
	zipBytes, _ := os.ReadFile(filepath.Join(a.Root, "backups", name))
	originalSpawn := spawnRestoreWorkerProcess
	spawnRestoreWorkerProcess = func(string, string) error { return nil }
	defer func() { spawnRestoreWorkerProcess = originalSpawn }()
	atomic.StoreInt32(&a.restoreInProgress, 0)

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/restore", bytes.NewReader(zipBytes))
	req.Header.Set("Content-Type", "application/zip")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var accepted struct {
		RestoreID string `json:"restoreId"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&accepted); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted || !validRestoreID(accepted.RestoreID) {
		t.Fatalf("تحویل Worker باید 202 و شناسهٔ معتبر بدهد: %d %+v", resp.StatusCode, accepted)
	}
	statusReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/restore/status?id="+accepted.RestoreID, nil)
	statusResp, err := http.DefaultClient.Do(statusReq)
	if err != nil {
		t.Fatal(err)
	}
	var status restorePublicStatus
	if err := json.NewDecoder(statusResp.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	statusResp.Body.Close()
	if statusResp.StatusCode != http.StatusOK || status.ID != accepted.RestoreID {
		t.Fatalf("وضعیت پایدار خوانده نشد: %d %+v", statusResp.StatusCode, status)
	}
	/* درخواست دوم پیش از پایان عملیات اول باید رد شود. */
	req2, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/restore", bytes.NewReader(zipBytes))
	resp2, err := c.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusConflict {
		t.Fatalf("Restore هم‌زمان پذیرفته شد: %d", resp2.StatusCode)
	}
	j, _ := readRestoreJournal(a.Root, accepted.RestoreID)
	_ = setRestoreState(a.Root, j, restoreStateFailed)
	atomic.StoreInt32(&a.restoreInProgress, 0)
}
