// modeswitch_test.go — تست‌های 2.1.4: چرخهٔ تغییر حالت Local↔Server
//
// پوشش:
//   ۱) /api/local/activate-server روی موتور سرور → 409 تفکیک‌شده (نه 404 خام)
//   ۲) /api/local/server-mode روی موتور سرور → وضعیت صادقانه mode=server
//   ۳) درخواست تکراری switch-local → 200 سپس 409 (ضد spawn دوم)
//   ۴) تازگی نیت local-restart (نیت کهنه/خراب رد می‌شود)
//   ۵) applyLocalRestartIntent: شکست spawn → (hadIntent=true, spawned=false) + STARTUP-ERROR
//   ۶) waitForRootEngineExit: موتور زنده → صبر؛ مرگ کامل → بازگشت
//   ۷) crashBackoffIndex — رگرسیون BUG-2 (پانیک اندیس -1 ناظر)
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

/* ---------- ۱) activate-server روی سرور: 401 بدون نشست، 409 با نشست ---------- */

func TestActivateServerOnServerConflict(t *testing.T) {
	a, srv := newServerApp(t)
	mkUser(t, a, "root", "pass-pass-pass-1", roleSuperAdmin, true)

	/* بدون نشست → 401 (Middleware احراز هویت دست‌نخورده) */
	resp0, err := http.Post(srv.URL+"/api/local/activate-server", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp0.Body.Close()
	if resp0.StatusCode != http.StatusUnauthorized {
		t.Fatalf("بدون نشست باید 401 باشد: %d", resp0.StatusCode)
	}

	/* با نشست → 409 با پیام روشن (نه 404 خام) */
	client := newJarClient()
	loginAs(t, srv, client, "root", "pass-pass-pass-1")
	resp, err := client.Post(srv.URL+"/api/local/activate-server", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("فعال‌سازی روی سرور باید 409 باشد: %d", resp.StatusCode)
	}
	var m map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("پاسخ JSON نیست: %v", err)
	}
	if s, _ := m["error"].(string); !strings.Contains(s, "حالت سرور") {
		t.Fatalf("پیام 409 روشن نیست: %v", m["error"])
	}
	/* هیچ نیت‌ای نوشته نشده باشد */
	if _, err := os.Stat(localRestartPath(a.Root)); !os.IsNotExist(err) {
		t.Fatal("روی سرور نباید نیت محلی نوشته شود")
	}
}

/* ---------- ۲) server-mode روی سرور: وضعیت صادقانه ---------- */

func TestServerModeStatusOnServer(t *testing.T) {
	a, srv := newServerApp(t)
	mkUser(t, a, "root", "pass-pass-pass-1", roleSuperAdmin, true)

	client := newJarClient()
	loginAs(t, srv, client, "root", "pass-pass-pass-1")
	resp, err := client.Get(srv.URL + "/api/local/server-mode")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("server-mode روی سرور باید 200 باشد: %d", resp.StatusCode)
	}
	var m map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatal(err)
	}
	if m["mode"] != "server" || m["supported"] != true {
		t.Fatalf("وضعیت صادقانه نیست: %v", m)
	}
}

/* ---------- ۳) درخواست تکراری switch-local → 200 سپس 409 ---------- */

func TestSwitchLocalDuplicateRequest(t *testing.T) {
	a, srv := newServerApp(t)
	mkUser(t, a, "root", "pass-pass-pass-1", roleSuperAdmin, true)

	/* تزریق بازاجرای ساختگی (فرایند واقعی در تست تولید نمی‌شود) */
	reexecCalls := 0
	orig := reexecServerSelf
	reexecServerSelf = func(args []string) error {
		reexecCalls++
		if !strings.Contains(strings.Join(args, " "), "--wait-parent") {
			t.Errorf("بازاجرای switch-local باید --wait-parent بگیرد: %v", args)
		}
		return nil
	}
	t.Cleanup(func() { reexecServerSelf = orig })

	client := newJarClient()
	loginAs(t, srv, client, "root", "pass-pass-pass-1")

	/* اولین درخواست → 200 */
	resp1, err := client.Post(srv.URL+"/api/admin/server/switch-local", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp1.Body.Close()
	if resp1.StatusCode != 200 {
		t.Fatalf("اولین switch-local باید 200 باشد: %d", resp1.StatusCode)
	}
	/* دومین درخواست (تکراری/دو پنجره) → 409 */
	resp2, err := client.Post(srv.URL+"/api/admin/server/switch-local", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusConflict {
		t.Fatalf("درخواست تکراری switch-local باید 409 باشد: %d", resp2.StatusCode)
	}
	var m map[string]interface{}
	_ = json.NewDecoder(resp2.Body).Decode(&m)
	if s, _ := m["error"].(string); !strings.Contains(s, "در جریان") {
		t.Fatalf("پیام 409 روشن نیست: %v", m["error"])
	}
	if reexecCalls != 1 {
		t.Fatalf("فقط یک spawn باید انجام شود: %d", reexecCalls)
	}
}

/* ---------- ۴) تازگی و سلامت نیت local-restart ---------- */

func TestLocalRestartIntentFreshness(t *testing.T) {
	root := t.TempDir()

	/* نیتی نیست */
	if _, ok := takeLocalRestartIntent(root); ok {
		t.Fatal("بدون نیت نباید چیزی برگردد")
	}

	/* نیت تازه → پذیرش */
	if err := writeLocalRestartIntent(root, "server-gui"); err != nil {
		t.Fatal(err)
	}
	mode, ok := takeLocalRestartIntent(root)
	if !ok || mode != "server-gui" {
		t.Fatalf("نیت تازه باید پذیرفته شود: %q %v", mode, ok)
	}
	/* نیت مصرف شد */
	if _, err := os.Stat(localRestartPath(root)); !os.IsNotExist(err) {
		t.Fatal("نیت باید پس از مصرف حذف شود")
	}

	/* نیت کهنه (بیش از ۵ دقیقه) → رد */
	old := time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339)
	stale := fmt.Sprintf(`{"mode":"server-gui","at":%q}`, old)
	if err := os.MkdirAll(filepath.Join(root, "settings"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localRestartPath(root), []byte(stale), 0o600); err != nil {
		t.Fatal(err)
	}
	if mode, ok := takeLocalRestartIntent(root); ok {
		t.Fatalf("نیت کهنه نباید پذیرفته شود: %q", mode)
	}

	/* نیت خراب → رد */
	if err := os.WriteFile(localRestartPath(root), []byte(`{garbage`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := takeLocalRestartIntent(root); ok {
		t.Fatal("نیت خراب نباید پذیرفته شود")
	}

	/* نیت بدون at (سازگاری قدیمی) → پذیرش (نمی‌توان سن را تشخیص داد؛ محافظه‌کارانه پذیرش) */
	if err := os.WriteFile(localRestartPath(root), []byte(`{"mode":"server-gui"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if mode, ok := takeLocalRestartIntent(root); !ok || mode != "server-gui" {
		t.Fatalf("نیت بدون at باید پذیرفته شود: %q %v", mode, ok)
	}
}

/* ---------- ۵) applyLocalRestartIntent — موفقیت و شکست spawn ---------- */

func TestApplyLocalRestartIntent(t *testing.T) {
	root := t.TempDir()
	orig := spawnDetachedForRestart
	t.Cleanup(func() { spawnDetachedForRestart = orig })

	/* بدون نیت → (false,false) */
	spawned, had := applyLocalRestartIntent(root, testLogger, "/nonexistent/exe")
	if spawned || had {
		t.Fatalf("بدون نیت: %v %v", spawned, had)
	}

	/* نیت تازه + spawn موفق → (true,true) */
	if err := writeLocalRestartIntent(root, "server-gui"); err != nil {
		t.Fatal(err)
	}
	spawnDetachedForRestart = func(exe string, args ...string) error { return nil }
	spawned, had = applyLocalRestartIntent(root, testLogger, "/nonexistent/exe")
	if !spawned || !had {
		t.Fatalf("spawn موفق: %v %v", spawned, had)
	}

	/* نیت تازه + شکست spawn → (false,true) + STARTUP-ERROR + نیت مصرف‌شده */
	if err := writeLocalRestartIntent(root, "server-gui"); err != nil {
		t.Fatal(err)
	}
	spawnDetachedForRestart = func(exe string, args ...string) error {
		return fmt.Errorf("اجرا ممکن نیست")
	}
	spawned, had = applyLocalRestartIntent(root, testLogger, "/nonexistent/exe")
	if spawned || !had {
		t.Fatalf("شکست spawn: %v %v", spawned, had)
	}
	b, rerr := os.ReadFile(filepath.Join(root, "STARTUP-ERROR.txt"))
	if rerr != nil || !strings.Contains(string(b), "حالت تک‌کاربره ادامه می‌دهد") {
		t.Fatalf("STARTUP-ERROR روشن نیست: %v %s", rerr, string(b))
	}
	if _, err := os.Stat(localRestartPath(root)); !os.IsNotExist(err) {
		t.Fatal("نیت باید پس از تلاش مصرف شود")
	}
}

/* ---------- ۶) waitForRootEngineExit — صبر بر مرگ کامل موتور ---------- */

func TestWaitForRootEngineExit(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "database"), 0o755); err != nil {
		t.Fatal(err)
	}

	/* موتور ساختگی: HTTP زنده روی پورت آزاد + فایل قفل + قفل Data */
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	fake := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	fake.Listener = ln
	fake.Start()
	defer fake.Close()

	lock := LockInfo{Port: port, PID: os.Getpid(), Started: nowRFC3339(), Token: "t"}
	if err := writeLock(root, lock); err != nil {
		t.Fatal(err)
	}
	guard, err := acquireDataGuard(root)
	if err != nil {
		t.Fatal(err)
	}

	/* موتور زنده → مهلت کوچک منقضی می‌شود (false) */
	if waitForRootEngineExit(root, testLogger, 700*time.Millisecond) {
		t.Fatal("با موتور زنده نباید برگردد")
	}

	/* مرگ کامل: HTTP بسته + guard آزاد → true سریع */
	fake.Close()
	releaseDataGuard(guard)
	t0 := time.Now()
	if !waitForRootEngineExit(root, testLogger, 10*time.Second) {
		t.Fatal("پس از مرگ کامل موتور باید true برگردد")
	}
	if d := time.Since(t0); d > 5*time.Second {
		t.Fatalf("انتظار بیش از حد طول کشید: %v", d)
	}
}

/* ---------- ۷) crashBackoffIndex — رگرسیون BUG-2 (پانیک اندیس -1) ---------- */

func TestCrashBackoffIndex(t *testing.T) {
	/* مسیر باگ قدیمی: پایدار → bi=0 → اندیس -1 → پانیک ناظر */
	if got := crashBackoffIndex(0, true); got != 1 {
		t.Fatalf("کرش پس از پایداری باید از کوتاه‌ترین backoff شروع شود: %d", got)
	}
	if got := crashBackoffIndex(4, true); got != 1 {
		t.Fatalf("پایداری باید شمارنده را صفر کند (نه اندیس): %d", got)
	}
	if got := crashBackoffIndex(0, false); got != 1 {
		t.Fatalf("اولین کرش ناپایدار: %d", got)
	}
	if got := crashBackoffIndex(3, false); got != 4 {
		t.Fatalf("کرش‌های پی‌درپی باید فزاینده باشند: %d", got)
	}
	/* هر مقدار بازگشتی باید اندیس معتبر آرایهٔ backoff باشد */
	for bi := 0; bi <= len(supervisorBackoffs)+1; bi++ {
		for _, stable := range []bool{true, false} {
			idx := crashBackoffIndex(bi, stable)
			if idx < 1 {
				t.Fatalf("اندیس %d < 1 — پانیک می‌شد (bi=%d, stable=%v)", idx, bi, stable)
			}
		}
	}
}
