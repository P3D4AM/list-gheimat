//go:build windows

// elevop_windows_test.go — تست واقعی ماشین حالت Elevated روی ویندوز (فاز ۱)
//
// در CI ویندوز (windows-latest) پروسه Elevated است → مسیر مستقیم (A) کامل
// اجرا می‌شود: pending → running → راستی‌آزمایی → success. قاعدهٔ فایروال
// واقعاً با netsh ساخته/حذف و سپس مستقلاً راستی‌آزمایی می‌شود.
// مسیر UAC تعاملی (کاربر عادی + پنجرهٔ تأیید) در CI قابل اتوماسیون نیست
// و فقط روی ویندوز تعاملی قابل تأیید است (گزارش نهایی: NOT TESTED).
package main

import (
	"os/exec"
	"testing"
	"time"
)

func firewallAvailable() bool {
	return exec.Command("netsh", "advfirewall", "show", "allprofiles", "state").Run() == nil
}

/* waitForElevTerminal — تا مهلت، رفتن به حالت نهایی را می‌پیماید */
func waitForElevTerminal(t *testing.T, store *elevOpsStore, id string, timeout time.Duration) elevOpRecord {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		rec, ok := store.Get(id)
		if !ok {
			t.Fatalf("رکورد %s پیدا نشد", id)
		}
		if rec.State.terminal() {
			return *rec
		}
		time.Sleep(200 * time.Millisecond)
	}
	rec, _ := store.Get(id)
	t.Fatalf("عملیات در مهلت نهایی نشد؛ آخرین وضعیت: %s (خطا: %s)", rec.State, rec.Error)
	return elevOpRecord{}
}

func TestElevFirewallOpDirectPathWindows(t *testing.T) {
	if !isElevated() {
		t.Skip("نیازمند Elevated — روی ویندوز تعاملی با «Run as administrator» اجرا شود")
	}
	if !firewallAvailable() {
		t.Skip("سرویس Windows Firewall در دسترس نیست (netsh)")
	}
	port := 47912 /* پورت آزمایشی؛ خارج از پورت‌های برنامه */
	root := t.TempDir()
	a := &App{Root: root}

	/* افزودن قاعده — باید تا success برود و قاعده واقعاً موجود باشد */
	id, err := a.beginFirewallOp("add", root, port, nil)
	if err != nil {
		t.Fatalf("شروع عملیات: %v", err)
	}
	store, _ := a.elevOpsEnsure()
	rec := waitForElevTerminal(t, store, id, 90*time.Second)
	if rec.State != elevSuccess {
		t.Fatalf("add باید success شود؛ شد: %s (خطا: %s)", rec.State, rec.Error)
	}
	if !firewallRuleMatchesPort(port) {
		t.Fatal("قاعده پس از add یافت نشد (راستی‌آزمایی مستقل)")
	}

	/* حذف قاعده — و اطمینان از حذف واقعی */
	id2, err := a.beginFirewallOp("remove", root, port, nil)
	if err != nil {
		t.Fatalf("شروع حذف: %v", err)
	}
	rec2 := waitForElevTerminal(t, store, id2, 90*time.Second)
	if rec2.State != elevSuccess {
		t.Fatalf("remove باید success شود؛ شد: %s (خطا: %s)", rec2.State, rec2.Error)
	}
	if firewallRuleMatchesPort(port) {
		t.Fatal("قاعده پس از remove هنوز موجود است")
	}
}
