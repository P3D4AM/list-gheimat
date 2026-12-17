//go:build windows

// svc_mgmt_setup_windows_test.go — (2.1.2 PHASE 1) تست ویندوزی فعل‌های Helper نصاب
//
// پوشش (در CI ویندوز که Elevated اجرا می‌شود):
//   ۱) stop-setup روی سرویسِ متعلق به نصبِ دیگر → رد با خطای مالکیت
//      (حتی اگر سرویس متوقف باشد — اعتبارسنجی پیش از هر کاری)
//   ۲) stop-setup روی سرویسِ همین نصب (از قبل متوقف) → موفق بدون تغییر وضعیت
//   ۳) فعل خارج از فهرست سفید → رد صریح
// نکتهٔ طراحی تست: سرویس باید واقعاً «همین نصب» باشد — یعنی EXE سرویس داخل
// ریشهٔ برنامه و --data همان Data نصب. برای همین، EXE تست در پوشهٔ برنامهٔ
// آزمایشی کپی می‌شود (سرویس هرگز اجرا نمی‌شود؛ فقط ImagePath آن سنجیده
// می‌شود). مسیر UAC تعاملی در CI قابل اتوماسیون نیست → NOT TESTED.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows/svc/mgr"
)

/* mkSvcForTest — ساخت سرویس آزمایشی VISTORA با ImagePath دلخواه (شروع دستی،
   هرگز اجرا نمی‌شود)؛ پاک‌سازی با t.Cleanup */
func mkSvcForTest(t *testing.T, bin, dataRoot string) {
	t.Helper()
	m, err := mgr.Connect()
	if err != nil {
		t.Skipf("اتصال به SCM ناموفق (نیازمند Elevated): %v", err)
	}
	t.Cleanup(func() {
		if s, err := m.OpenService(svcName); err == nil {
			_ = s.Delete()
			s.Close()
		}
		m.Disconnect()
	})
	/* سرویس قبلی اگر مانده باشد (تست شکسته‌خورده) حذف کن */
	if s, err := m.OpenService(svcName); err == nil {
		_ = s.Delete()
		s.Close()
		time.Sleep(300 * time.Millisecond)
	}
	_, err = m.CreateService(svcName, bin, mgr.Config{
		StartType:   mgr.StartManual,
		DisplayName: "VISTORA Test",
		Description: "تست PHASE 1",
	}, "--server", "--data", dataRoot)
	if err != nil {
		t.Fatalf("ساخت سرویس آزمایشی: %v", err)
	}
}

func TestSetupHelperOwnershipGate(t *testing.T) {
	if !isElevated() {
		t.Skip("نیازمند Elevated — در CI ویندوز اجرا می‌شود")
	}
	base := t.TempDir()
	/* نصبِ «خودی»: ریشهٔ برنامه با EXE واقعی داخلش (کپی EXE تست) */
	ourApp := filepath.Join(base, "VISTORA")
	if err := os.MkdirAll(filepath.Join(ourApp, "VISTORA"), 0o755); err != nil {
		t.Fatal(err)
	}
	selfExe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	selfBin, err := os.ReadFile(selfExe)
	if err != nil {
		t.Fatal(err)
	}
	ourExe := filepath.Join(ourApp, "VISTORA", "VISTORA.exe")
	if err := os.WriteFile(ourExe, selfBin, 0o755); err != nil {
		t.Fatal(err)
	}
	ourRoot := filepath.Join(ourApp, "Data")
	foreignRoot := filepath.Join(base, "foreign", "Data")

	/* سرویس متعلق به نصبِ خودی (متوقف، هرگز اجرا نمی‌شود) */
	mkSvcForTest(t, ourExe, ourRoot)

	/* ۱) Data بیگانه → رد مالکیت حتی وقتی سرویس متوقف است */
	err = performServiceOp("stop-setup", "", foreignRoot)
	if err == nil || !strings.Contains(err.Error(), "متعلق به این نصب نیست") {
		t.Fatalf("stop-setup با Data بیگانه باید رد شود؛ خطا: %v", err)
	}
	/* ۱-ب) سرویس دست‌نخورده ماند */
	st := serviceStatusInfo()
	if state, _ := st["state"].(string); state != "stopped" {
		t.Fatalf("سرویس پس از رد مالکیت باید همچنان متوقف باشد؛ وضعیت: %v", state)
	}

	/* ۲) ریشهٔ خودی (سرویس از قبل متوقف) → توقفِ تکرار = موفق */
	if err := performServiceOp("stop-setup", "", ourRoot); err != nil {
		t.Fatalf("stop-setup روی سرویس متوقفِ خودی باید موفق باشد: %v", err)
	}

	/* ۳) فعل خارج از فهرست سفید Helper */
	if err := performServiceOp("explode-setup", "", ourRoot); err == nil || !strings.Contains(err.Error(), "عملیات ناشناخته") {
		t.Fatalf("فعل ناشناخته باید رد شود؛ خطا: %v", err)
	}
}
