// upgrade_state_test.go — تست واحد قرارداد فایل حالت ارتقا (PHASE 2)
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpgradeStateGate(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, upgradeStateFileName)

	/* نبود فایل = آزاد */
	if blocked, st := upgradeInProgress(dir); blocked || st != "" {
		t.Fatalf("بدون فایل حالت نباید مسدود باشد؛ blocked=%v st=%s", blocked, st)
	}

	/* حالت‌های فعال = مسدود */
	for _, st := range []string{
		"PRECHECK", "SERVICE_STOPPED", "BACKUP_CREATED", "FILES_STAGED",
		"FILES_REPLACED", "MIGRATION_COMPLETED", "VALIDATION_PASSED",
	} {
		if err := os.WriteFile(p, []byte("state="+st+"\nversion=2.1.2\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		blocked, got := upgradeInProgress(dir)
		if !blocked || got != st {
			t.Fatalf("state=%s باید مسدود کند؛ blocked=%v got=%s", st, blocked, got)
		}
		if upgradeBlockingMessage(st) == "" {
			t.Fatal("پیام مسدودیتی خالی است")
		}
	}

	/* حالت‌های پایانی/حذف فایل = آزاد */
	for _, st := range []string{"SERVICE_RESTORED", "COMMITTED", "ABORTED", "ROLLED_BACK", "garbage"} {
		if err := os.WriteFile(p, []byte("state="+st+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if blocked, _ := upgradeInProgress(dir); blocked {
			t.Fatalf("state=%s نباید مسدود کند", st)
		}
	}
	/* فایل خالی/خراب = آزاد (Fail-safe به سمت اجازه؛ ریسک مسدودماندن دائمی صفر) */
	if err := os.WriteFile(p, []byte("\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if blocked, _ := upgradeInProgress(dir); blocked {
		t.Fatal("فایل بدون state= نباید مسدود کند")
	}
}
