// restore_journal.go — Journal پایدار عملیات Restore
//
// Journal و قفل‌های هماهنگی همگی بیرون از database/images/documents/templates/settings
// قرار دارند. نوشتن هر رکورد با tmp + fsync + rename انجام می‌شود؛ رکورد قبلی هرگز
// پیش از رسیدگی به عملیات نیمه‌تمام حذف نمی‌شود.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	restoreStateValidating       = "validating"
	restoreStatePreparing        = "preparing"
	restoreStateStoppingService  = "stopping_service"
	restoreStateWaitingShutdown  = "waiting_for_shutdown"
	restoreStateCreatingBackup   = "creating_pre_restore_backup"
	restoreStateSwapping         = "swapping_data"
	restoreStateVerifying        = "verifying_database"
	restoreStateStartingService  = "starting_service"
	restoreStateWaitingHealth    = "waiting_for_health"
	restoreStateCompleted        = "completed"
	restoreStateRollingBack      = "rolling_back"
	restoreStateFailed           = "failed"
	restoreStateRecoveryRequired = "recovery_required"
	restoreRollbackNotNeeded     = "not_needed"
	restoreRollbackCompleted     = "completed"
	restoreRollbackFailed        = "failed"
	restoreSourceName            = "source.zip"
	restoreJournalName           = "journal.json"
	restoreWorkerLockName        = "worker.lock"
	restoreAdmissionLockName     = "admission.lock"
	restoreInterruptedStaleAfter = 10 * time.Minute
)

func restoreOpsDir(root string) string { return filepath.Join(root, ".restore-ops") }

func restoreOpDir(root, id string) string { return filepath.Join(restoreOpsDir(root), id) }

func restoreJournalPath(root, id string) string {
	return filepath.Join(restoreOpDir(root, id), restoreJournalName)
}

func restoreSourcePath(root, id string) string {
	return filepath.Join(restoreOpDir(root, id), restoreSourceName)
}

func restoreOldDir(root, id string) string {
	return filepath.Join(restoreOpDir(root, id), "old")
}

func restoreStageDir(root, id string) string {
	return filepath.Join(restoreOpDir(root, id), "staging")
}

type RestoreJournal struct {
	ID                  string         `json:"id"`
	State               string         `json:"state"`
	CreatedAt           string         `json:"createdAt"`
	UpdatedAt           string         `json:"updatedAt"`
	Mode                string         `json:"mode"`
	SourceSHA256        string         `json:"sourceSha256"`
	PreRestore          string         `json:"preRestore,omitempty"`
	RequestedBy         string         `json:"requestedBy,omitempty"`
	RequestUserID       string         `json:"requestUserId,omitempty"`
	RequestIP           string         `json:"requestIp,omitempty"`
	SubmitterPID        int            `json:"submitterPid,omitempty"`
	Error               string         `json:"error,omitempty"`
	FailedPhase         string         `json:"failedPhase,omitempty"`
	Warnings            []string       `json:"warnings,omitempty"`
	RollbackStatus      string         `json:"rollbackStatus"`
	RollbackError       string         `json:"rollbackError,omitempty"`
	RollbackPendingTree string         `json:"rollbackPendingTree,omitempty"`
	RestoredTrees       []string       `json:"restoredTrees,omitempty"`
	MovingTree          string         `json:"movingTree,omitempty"`
	MovingExisted       bool           `json:"movingExisted,omitempty"`
	Moved               []movedTree    `json:"moved,omitempty"`
	WorkerPID           int            `json:"workerPid,omitempty"`
	Resumed             bool           `json:"resumed,omitempty"`
	Result              *RestoreResult `json:"result,omitempty"`
	HealthVerified      bool           `json:"healthVerified,omitempty"`
}

type restorePublicStatus struct {
	ID             string         `json:"id"`
	State          string         `json:"state"`
	Mode           string         `json:"mode"`
	UpdatedAt      string         `json:"updatedAt"`
	Error          string         `json:"error,omitempty"`
	FailedPhase    string         `json:"failedPhase,omitempty"`
	Warnings       []string       `json:"warnings,omitempty"`
	RollbackStatus string         `json:"rollbackStatus"`
	RollbackError  string         `json:"rollbackError,omitempty"`
	PreRestore     string         `json:"preRestore,omitempty"`
	OldDataPath    string         `json:"oldDataPath,omitempty"`
	Result         *RestoreResult `json:"result,omitempty"`
	HealthVerified bool           `json:"healthVerified"`
	Resumed        bool           `json:"resumed"`
}

func validRestoreID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, r := range id {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func newRestoreJournal(root, id, mode, sourceHash, preRestore string) *RestoreJournal {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return &RestoreJournal{
		ID: id, State: restoreStateValidating, CreatedAt: now, UpdatedAt: now,
		Mode: mode, SourceSHA256: sourceHash, PreRestore: preRestore,
		RollbackStatus: restoreRollbackNotNeeded,
	}
}

func writeRestoreJournal(root string, j *RestoreJournal) error {
	if !validRestoreID(j.ID) {
		return fmt.Errorf("شناسهٔ Restore نامعتبر است")
	}
	j.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	b, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	path := restoreJournalPath(root, j.ID)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return atomicWriteFile(path, b, 0o600)
}

func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, perm); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".restore-write-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			_ = f.Close()
			_ = os.Remove(tmp)
		}
	}()
	if err := f.Chmod(perm); err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := renameRestoreAtomic(tmp, path); err != nil {
		return err
	}
	ok = true
	return nil
}

func readRestoreJournal(root, id string) (*RestoreJournal, error) {
	if !validRestoreID(id) {
		return nil, fmt.Errorf("شناسهٔ Restore نامعتبر است")
	}
	b, err := os.ReadFile(restoreJournalPath(root, id))
	if err != nil {
		return nil, err
	}
	var j RestoreJournal
	if err := json.Unmarshal(b, &j); err != nil {
		return nil, fmt.Errorf("Journal بازیابی خراب است: %w", err)
	}
	if j.ID != id || !validRestoreState(j.State) {
		return nil, fmt.Errorf("Journal بازیابی ناسازگار است")
	}
	return &j, nil
}

func validRestoreState(s string) bool {
	switch s {
	case restoreStateValidating, restoreStatePreparing, restoreStateStoppingService,
		restoreStateWaitingShutdown, restoreStateCreatingBackup, restoreStateSwapping,
		restoreStateVerifying, restoreStateStartingService, restoreStateWaitingHealth,
		restoreStateCompleted, restoreStateRollingBack, restoreStateFailed, restoreStateRecoveryRequired:
		return true
	}
	return false
}

func restoreTerminal(s string) bool {
	return s == restoreStateCompleted || s == restoreStateFailed || s == restoreStateRecoveryRequired
}

func setRestoreState(root string, j *RestoreJournal, state string) error {
	if !validRestoreState(state) {
		return fmt.Errorf("وضعیت Restore نامعتبر: %s", state)
	}
	previous := j.State
	j.State = state
	if err := writeRestoreJournal(root, j); err != nil {
		j.State = previous
		return fmt.Errorf("ثبت Journal در مرحلهٔ %s: %w", state, err)
	}
	return nil
}

/*
	findActiveRestoreJournal — جدیدترین عملیات غیرنهایی؛ Journal خراب باعث

شروع موتور روی دادهٔ نامعلوم نمی‌شود و به‌عنوان خطای صریح برگردانده می‌شود.
*/
func findActiveRestoreJournal(root string) (*RestoreJournal, error) {
	entries, err := os.ReadDir(restoreOpsDir(root))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var active []*RestoreJournal
	for _, entry := range entries {
		if !entry.IsDir() || !validRestoreID(entry.Name()) {
			continue
		}
		j, err := readRestoreJournal(root, entry.Name())
		if os.IsNotExist(err) {
			continue /* آپلودی که هرگز پذیرفته نشده؛ داده‌ای تغییر نکرده */
		}
		if err != nil {
			return nil, err
		}
		if j.State != restoreStateCompleted && j.State != restoreStateFailed {
			active = append(active, j)
		}
	}
	if len(active) == 0 {
		return nil, nil
	}
	sort.Slice(active, func(i, k int) bool {
		ai, _ := time.Parse(time.RFC3339Nano, active[i].UpdatedAt)
		ak, _ := time.Parse(time.RFC3339Nano, active[k].UpdatedAt)
		return ai.After(ak)
	})
	return active[0], nil
}

func (j *RestoreJournal) publicStatus(root string) restorePublicStatus {
	oldPath := ""
	if j.MovingTree != "" || len(j.Moved) > 0 || j.RollbackStatus != restoreRollbackNotNeeded {
		oldPath = restoreOldDir(root, j.ID)
	}
	return restorePublicStatus{
		ID: j.ID, State: j.State, Mode: j.Mode, UpdatedAt: j.UpdatedAt,
		Error: j.Error, FailedPhase: j.FailedPhase, Warnings: append([]string(nil), j.Warnings...),
		RollbackStatus: j.RollbackStatus, RollbackError: j.RollbackError,
		PreRestore: j.PreRestore, OldDataPath: oldPath, Result: j.Result,
		HealthVerified: j.HealthVerified, Resumed: j.Resumed,
	}
}

func restoreErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	/* مسیرهای سیستمی مجازند؛ توکن/کلید در این عملیات به خطا اضافه نمی‌شود. */
	return strings.TrimSpace(err.Error())
}

func (j *RestoreJournal) recordError(err error) {
	j.FailedPhase = j.State
	j.Error = restoreErrorMessage(err)
}

func (j *RestoreJournal) recordErrorText(text string) {
	j.FailedPhase = j.State
	j.Error = text
}

func renameRestoreAtomic(src, dst string) error {
	var err error
	for attempt := 0; attempt < 100; attempt++ {
		err = os.Rename(src, dst)
		if err == nil || !retryableRestoreRenameError(err) {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
	return err
}
