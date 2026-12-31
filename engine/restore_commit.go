// restore_commit.go — تعویض Journal-محور و Rollback قابل‌اثبات
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

var (
	restoreRename       = renameRestoreAtomic
	restoreRemoveAll    = os.RemoveAll
	restoreCopyTree     = copyTree
	restoreOpenStore    = openStore
	restoreVerifySQLite = verifySQLite
)

func commitRestoreJournal(root string, j *RestoreJournal, plan *restorePlan, rescue bool) (*RestoreResult, error) {
	oldDir := restoreOldDir(root, j.ID)
	if _, err := os.Lstat(oldDir); err == nil {
		return commitRestoreFailure(root, j, fmt.Errorf("درخت نگه‌داری این عملیات از قبل وجود دارد: %s", oldDir))
	} else if !os.IsNotExist(err) {
		return commitRestoreFailure(root, j, err)
	}
	j.Moved = nil
	j.MovingTree = ""
	j.RollbackStatus = restoreRollbackNotNeeded
	if err := setRestoreState(root, j, restoreStateSwapping); err != nil {
		return commitRestoreFailure(root, j, err)
	}
	if err := os.MkdirAll(oldDir, 0o700); err != nil {
		return commitRestoreFailure(root, j, err)
	}

	for _, tree := range backupTrees {
		src := filepath.Join(root, tree)
		fi, err := os.Lstat(src)
		existed := err == nil
		if err != nil && !os.IsNotExist(err) {
			return commitRestoreFailure(root, j, err)
		}
		if existed && !fi.IsDir() {
			return commitRestoreFailure(root, j, fmt.Errorf("%s باید پوشه باشد؛ Rename انجام نشد", src))
		}
		/* پیش از Rename مشخصات حرکت ثبت می‌شود؛ Crash میان Rename و ثبت
		   بعدی از روی وجود oldDir قابل تشخیص است. */
		j.MovingTree, j.MovingExisted = tree, existed
		if err := writeRestoreJournal(root, j); err != nil {
			return commitRestoreFailure(root, j, err)
		}
		if existed {
			if err := restoreRename(src, filepath.Join(oldDir, tree)); err != nil {
				/* Rename انجام نشده؛ دادهٔ سالم همان src است و نباید حذف شود. */
				j.MovingTree = ""
				return commitRestoreFailure(root, j, fmt.Errorf("Rename %s: %w", src, err))
			}
		}
		j.MovingTree = ""
		j.Moved = append(j.Moved, movedTree{Name: tree, Existed: existed})
		if err := writeRestoreJournal(root, j); err != nil {
			return commitRestoreFailure(root, j, err)
		}
	}

	for _, tree := range backupTrees {
		src := filepath.Join(plan.stage, tree)
		if _, err := os.Stat(src); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return commitRestoreFailure(root, j, err)
		}
		if err := restoreCopyTree(src, filepath.Join(root, tree)); err != nil {
			return commitRestoreFailure(root, j, fmt.Errorf("بازیابی %s: %w", tree, err))
		}
	}
	if err := setRestoreState(root, j, restoreStateVerifying); err != nil {
		return commitRestoreFailure(root, j, err)
	}
	if err := restoreVerifySQLite(dbPath(root)); err != nil {
		return commitRestoreFailure(root, j, fmt.Errorf("Integrity Check پس از کپی: %w", err))
	}
	st, err := restoreOpenStore(root, nil)
	if err != nil {
		return commitRestoreFailure(root, j, fmt.Errorf("OpenStore پس از کپی: %w", err))
	}
	counts, err := st.Counts()
	if err != nil {
		st.Close()
		return commitRestoreFailure(root, j, fmt.Errorf("خواندن شمارش‌ها: %w", err))
	}
	res := &RestoreResult{
		Products: counts.Products, Categories: counts.Categories,
		Images: len(plan.mf.Files), Files: len(plan.mf.Files), PreRestore: j.PreRestore,
	}
	if counts.Products != plan.mf.Counts.Products || counts.Categories != plan.mf.Counts.Categories {
		res.Notes = append(res.Notes, fmt.Sprintf("هشدار: شمارش رکوردها با manifest فرق دارد (manifest %d/%d، واقعی %d/%d)",
			plan.mf.Counts.Products, plan.mf.Counts.Categories, counts.Products, counts.Categories))
	}
	if err := st.Close(); err != nil {
		return commitRestoreFailure(root, j, fmt.Errorf("بستن دیتابیس Verify: %w", err))
	}

	if rescue {
		rescueDir := filepath.Join(root, "backups", "pre-restore-rescue-"+time.Now().Format("20060102-150405"))
		if err := restoreRename(oldDir, rescueDir); err != nil {
			res.Notes = append(res.Notes, "درخت قبلی حذف نشد؛ جابه‌جایی به backups ناموفق بود: "+oldDir)
		} else {
			res.PreRestore = "backups/" + filepath.Base(rescueDir)
			res.Notes = append(res.Notes, "درخت دادهٔ قبلی به‌جای حذف نگه‌داری شد")
		}
	}
	return res, nil
}

/*
	commitRestoreFailure — نتیجهٔ Rollback را صادقانه در همان Error و Journal

نگه می‌دارد؛ «وضعیت قبلی حفظ شد» فقط پس از Verify واقعی استفاده می‌شود.
*/
func commitRestoreFailure(root string, j *RestoreJournal, cause error) (*RestoreResult, error) {
	j.recordError(cause)
	if len(j.Moved) == 0 && j.MovingTree == "" {
		j.RollbackStatus = restoreRollbackNotNeeded
		if err := setRestoreState(root, j, restoreStateFailed); err != nil {
			return nil, fmt.Errorf("%v؛ ثبت Journal نیز ناموفق: %v", cause, err)
		}
		return nil, cause
	}
	if err := rollbackChangedData(root, j); err != nil {
		j.RollbackStatus = restoreRollbackFailed
		j.RollbackError = err.Error()
		_ = setRestoreState(root, j, restoreStateRecoveryRequired)
		return nil, fmt.Errorf("%v؛ Rollback ناقص: %v", cause, err)
	}
	if err := setRestoreState(root, j, restoreStateFailed); err != nil {
		j.RollbackStatus = restoreRollbackFailed
		_ = setRestoreState(root, j, restoreStateRecoveryRequired)
		return nil, fmt.Errorf("%v؛ ثبت نتیجهٔ Rollback ناموفق: %v", cause, err)
	}
	return nil, fmt.Errorf("%v؛ Rollback کامل انجام و دیتابیس قبلی صحت‌سنجی شد", cause)
}

func rollbackRestoreJournal(root string, j *RestoreJournal) error {
	var firstErr error
	record := func(err error) {
		if firstErr == nil {
			firstErr = err
		}
	}
	contains := func(tree string) bool {
		for _, name := range j.RestoredTrees {
			if name == tree {
				return true
			}
		}
		return false
	}
	for i := len(backupTrees) - 1; i >= 0; i-- {
		tree := backupTrees[i]
		if contains(tree) {
			continue
		}
		var recorded *movedTree
		for k := range j.Moved {
			if j.Moved[k].Name == tree {
				recorded = &j.Moved[k]
				break
			}
		}
		moving := j.MovingTree == tree
		if recorded == nil && !moving {
			continue
		}
		existed := (recorded != nil && recorded.Existed) || (moving && j.MovingExisted)
		oldPath := filepath.Join(restoreOldDir(root, j.ID), tree)
		_, oldErr := os.Lstat(oldPath)
		oldExists := oldErr == nil
		if oldErr != nil && !os.IsNotExist(oldErr) {
			record(fmt.Errorf("بررسی نسخهٔ سالم %s: %w", oldPath, oldErr))
			continue
		}
		dst := filepath.Join(root, tree)
		_, dstErr := os.Lstat(dst)
		dstExists := dstErr == nil
		if dstErr != nil && !os.IsNotExist(dstErr) {
			record(fmt.Errorf("بررسی مقصد %s: %w", dst, dstErr))
			continue
		}
		if !existed {
			if dstExists {
				if err := restoreRemoveAll(dst); err != nil {
					record(fmt.Errorf("حذف درخت جدید %s: %w", dst, err))
					continue
				}
			}
			if moving {
				j.Moved = append(j.Moved, movedTree{Name: tree})
				j.MovingTree = ""
			}
			if err := writeRestoreJournal(root, j); err != nil {
				record(err)
			}
			continue
		}
		if !oldExists {
			if j.RollbackPendingTree == tree && dstExists {
				/* Crash درست پس از Rename بازگشتی؛ عملیات کامل شده است. */
				j.RestoredTrees = append(j.RestoredTrees, tree)
				j.RollbackPendingTree = ""
			} else if moving && dstExists {
				/* Journal پیش از Rename نوشته شده ولی خود Rename انجام نشده؛
				   دادهٔ سالم همان dst است و نباید حذف یا «گم‌شده» گزارش شود. */
				j.MovingTree = ""
			} else {
				record(fmt.Errorf("آخرین نسخهٔ سالم در %s یافت نشد؛ هیچ فایلی حذف نشد", oldPath))
				continue
			}
			if err := writeRestoreJournal(root, j); err != nil {
				record(err)
			}
			continue
		}
		/* oldPath وجود دارد؛ حذف مقصد فقط نسخهٔ نیمه‌کارهٔ جدید است. */
		if dstExists {
			if err := restoreRemoveAll(dst); err != nil {
				record(fmt.Errorf("حذف نسخهٔ نیمه‌کارهٔ %s؛ نسخهٔ سالم در %s: %w", dst, oldPath, err))
				continue
			}
		}
		j.RollbackPendingTree = tree
		if err := writeRestoreJournal(root, j); err != nil {
			record(err)
			continue
		}
		if err := restoreRename(oldPath, dst); err != nil {
			record(fmt.Errorf("بازگرداندن %s از %s: %w", dst, oldPath, err))
			continue
		}
		j.RestoredTrees = append(j.RestoredTrees, tree)
		j.RollbackPendingTree = ""
		if err := writeRestoreJournal(root, j); err != nil {
			record(err)
		}
	}
	j.MovingTree = ""
	if err := writeRestoreJournal(root, j); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}
