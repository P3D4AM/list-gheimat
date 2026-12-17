//go:build windows

// svc_mgmt_setup_windows_test.go — (2.1.2 PHASE 1) تست ویندوزی فعل‌های Helper نصاب
//
// پوشش (در CI ویندوز که Elevated اجرا می‌شود):
//   ۱) stop-setup روی سرویس متعلق به root دیگر → رد با خطای مالکیت
//      (حتی اگر سرویس متوقف باشد — اعتبارسنجی پیش از هر کاری)
//   ۲) stop-setup روی سرویسِ همین root (از قبل متوقف) → موفق بدون تغییر وضعیت
//   ۳) فعل خارج از فهرست سفید → رد صریح
// مسیر UAC تعاملی (پنجرهٔ تأیید با کاربر استاندارد واقعی) در CI قابل
// اتوماسیون نیست → NOT TESTED (ثبت در گزارش نهایی).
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
	ourRoot := filepath.Join(os.TempDir(), "vistora-setup-test-our", "Data")
	foreignRoot := filepath.Join(os.TempDir(), "vistora-setup-test-foreign", "Data")

	/* ۱) سرویس با Data بیگانه → رد حتی وقتی متوقف است */
	mkSvcForTest(t, os.Args[0], foreignRoot)
	err := performServiceOp("stop-setup", "", ourRoot)
	if err == nil || !strings.Contains(err.Error(), "متعلق به این نصب نیست") {
		t.Fatalf("stop-setup روی سرویس بیگانه باید رد شود؛ خطا: %v", err)
	}

	/* ۲) سرویس همین root (متوقف) → توقفِ تکرار = موفق */
	if err := performServiceOp("stop-setup", "", foreignRoot); err != nil {
		t.Fatalf("stop-setup روی سرویس متوقفِ خودی باید موفق باشد: %v", err)
	}

	/* ۳) فعل خارج از فهرست سفید Helper */
	if err := performServiceOp("explode-setup", "", foreignRoot); err == nil || !strings.Contains(err.Error(), "عملیات ناشناخته") {
		t.Fatalf("فعل ناشناخته باید رد شود؛ خطا: %v", err)
	}
}
