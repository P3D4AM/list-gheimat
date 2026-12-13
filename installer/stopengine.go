// stopengine.go — توقف تمیز موتور نصب‌شده (همان پروتکل --exit موتور)
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type lockInfo struct {
	Port  int    `json:"port"`
	PID   int    `json:"pid"`
	Token string `json:"token"`
}

func readLock(dataPath string) (lockInfo, error) {
	b, err := os.ReadFile(filepath.Join(dataPath, "engine.lock"))
	if err != nil {
		return lockInfo{}, err
	}
	var l lockInfo
	if err := json.Unmarshal(b, &l); err != nil || l.Port <= 0 {
		return lockInfo{}, fmt.Errorf("قفل نامعتبر")
	}
	return l, nil
}

/* درخواست خاموشی تمیز — موتورِ زنده با توکن خودش بسته می‌شود */
func requestEngineStop(dataPath string) error {
	l, err := readLock(dataPath)
	if err != nil {
		return err /* موتور در حال اجرا نیست — عادی است */
	}
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/shutdown", l.Port), nil)
	req.Header.Set("X-LG-Token", l.Token)
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

/* آیا موتورِ همین Data زنده است؟ (بررسی health) */
func engineAlive(dataPath string) bool {
	l, err := readLock(dataPath)
	if err != nil {
		return false
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/health", l.Port))
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

/*
پایان اجباری همان PID فایل قفل — آخرین راه پس از مهلت خاموشی تمیز؛

	تصویر نام (taskkill /IM) هرگز استفاده نمی‌شود تا نسخه‌های پرتابلِ
	در حال اجرای کاربر آسیب نبینند.

(بخش ۷.۴ مأموریت Uninstaller) پیش از پایان اجباری، «مالکیت» فرایند بررسی
می‌شود: قفل کهنه می‌تواند به PID بازیافت‌شدهٔ فرایندی دیگر اشاره کند —
چنین فرایندی هرگز Kill نمی‌شود.
*/
func killEngineFromLock(dataPath string) error {
	l, err := readLock(dataPath)
	if err != nil {
		return err
	}
	if !pidBelongsToInstall(l.PID) {
		return fmt.Errorf("PID %d به موتور این نصب تعلق ندارد (قفل کهنه؟) — پایان اجباری انجام نشد", l.PID)
	}
	return killPID(l.PID)
}

/* pidBelongsToInstall — آیا این PID واقعاً ListGheimatِ همین نصب است؟
(در ویندوز مسیر تصویر فرایند بررسی می‌شود؛ در محیط تست/لینوکس TRUE تا
تست‌های تزریق، مسیر را عوض نکنند.) */
func pidBelongsToInstall(pid int) bool {
	if runtime.GOOS != "windows" {
		return true
	}
	if pid <= 0 {
		return false
	}
	out, err := exec.Command("powershell.exe", "-NoProfile", "-Command",
		fmt.Sprintf("(Get-Process -Id %d -ErrorAction SilentlyContinue).Path", pid)).Output()
	if err != nil {
		return false /* فرایند نیست */
	}
	exePath := strings.TrimSpace(string(out))
	if exePath == "" {
		return false
	}
	app, err := appDir()
	if err != nil {
		return false
	}
	rel, relErr := filepath.Rel(app, exePath)
	if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false /* تصویر فرایند بیرون از پوشهٔ برنامهٔ همین نصب است */
	}
	return true
}
