// verify_test.go — تست نشانهٔ نصب (install.marker) و صحت‌سنجی Data (بخش ۲ مأموریت)
package main

import (
        "encoding/json"
        "os"
        "path/filepath"
        "testing"
)

/* ---------- resolveDataRoot / install.marker ---------- */

func writeMarker(t *testing.T, exeDir, dataDir string) {
        t.Helper()
        if err := os.MkdirAll(exeDir, 0o755); err != nil {
                t.Fatal(err)
        }
        m := installMarker{Schema: 1, DataDir: dataDir}
        b, _ := json.Marshal(m)
        if err := os.WriteFile(filepath.Join(exeDir, markerName), b, 0o644); err != nil {
                t.Fatal(err)
        }
}

func TestDataRootFromMarkerRelative(t *testing.T) {
        base := t.TempDir()
        exeDir := filepath.Join(base, "VISTORA")
        writeMarker(t, exeDir, filepath.Join("..", "Data"))
        got, ok := dataRootFromMarker(exeDir)
        if !ok {
                t.Fatal("نشانهٔ معتبر شناخته نشد")
        }
        if want := filepath.Join(base, "Data"); got != want {
                t.Fatalf("مسیر نشانه: %s؛ انتظار %s", got, want)
        }
}

func TestDataRootFromMarkerAbsolute(t *testing.T) {
        base := t.TempDir()
        exeDir := filepath.Join(base, "app")
        target := filepath.Join(base, "custom", "Data")
        writeMarker(t, exeDir, target)
        got, ok := dataRootFromMarker(exeDir)
        if !ok || got != target {
                t.Fatalf("مسیر مطلق نشانه: %v %s", ok, got)
        }
}

func TestDataRootFromMarkerRejectsInvalid(t *testing.T) {
        base := t.TempDir()
        exeDir := filepath.Join(base, "app")
        if err := os.MkdirAll(exeDir, 0o755); err != nil {
                t.Fatal(err)
        }
        cases := map[string]string{
                "schema":    `{"schema":2,"dataDir":"../Data"}`,
                "empty-dir": `{"schema":1,"dataDir":""}`,
                "self":      `{"schema":1,"dataDir":"."}`,
                "parent":    `{"schema":1,"dataDir":".."}`,
                "garbage":   `not-json`,
        }
        for name, content := range cases {
                if err := os.WriteFile(filepath.Join(exeDir, markerName), []byte(content), 0o644); err != nil {
                        t.Fatal(err)
                }
                if got, ok := dataRootFromMarker(exeDir); ok {
                        t.Fatalf("%s: نشانهٔ نامعتبر پذیرفته شد → %s", name, got)
                }
        }
        /* بدون فایل نشانه = رفتار پرتابل */
        if _, ok := dataRootFromMarker(base); ok {
                t.Fatal("بدون فایل نشانه نباید مسیر نشانه‌ای برگردد")
        }
}

/* resolveDataRoot: پرچم --data همیشه برندهٔ نشانه است */
func TestResolveDataRootFlagWinsOverMarker(t *testing.T) {
        base := t.TempDir()
        exeDir := filepath.Join(base, "VISTORA")
        writeMarker(t, exeDir, "../Data")
        if err := os.WriteFile(filepath.Join(exeDir, markerName), func() []byte {
                m := installMarker{Schema: 1, DataDir: "../Data"}
                b, _ := json.Marshal(m)
                return b
        }(), 0o644); err != nil {
                t.Fatal(err)
        }
        flagged := filepath.Join(base, "explicit-Data")
        got, err := resolveDataRoot(flagged)
        if err != nil || got != flagged {
                t.Fatalf("پرچم --data باید اولویت داشته باشد: %v %s", err, got)
        }
}

/* ---------- --verify-data ---------- */

func TestVerifyDataIntegrityOK(t *testing.T) {
        s, root := newTestStore(t)
        s.Close()
        ok, detail := verifyDataIntegrity(root, nil)
        if !ok {
                t.Fatalf("دیتابیس سالم تأیید نشد: %s", detail)
        }
        /* دیتابیس واقعاً ساخته شده باشد */
        if _, err := os.Stat(filepath.Join(root, "database", DBFileName)); err != nil {
                t.Fatal(err)
        }
}

func TestVerifyDataIntegrityCorrupt(t *testing.T) {
        root := t.TempDir()
        if err := os.MkdirAll(filepath.Join(root, "database"), 0o755); err != nil {
                t.Fatal(err)
        }
        if err := os.WriteFile(filepath.Join(root, "database", DBFileName),
                []byte("this is definitely not a sqlite database at all"), 0o644); err != nil {
                t.Fatal(err)
        }
        ok, detail := verifyDataIntegrity(root, nil)
        if ok {
                t.Fatal("دیتابیس خراب باید رد شود")
        }
        _ = detail
}

func TestVerifyDataIntegrityMissing(t *testing.T) {
        root := t.TempDir()
        ok, _ := verifyDataIntegrity(root, nil)
        if ok {
                t.Fatal("بدون دیتابیس نباید تأیید شود")
        }
}

/* صحت‌سنجی فقط با خواندن باز می‌کند — فایل نباید تغییر کند */
func TestVerifyDataIsReadOnly(t *testing.T) {
        s, root := newTestStore(t)
        s.Close()
        dbFile := filepath.Join(root, "database", DBFileName)
        before := mustHash(t, dbFile)
        ok, detail := verifyDataIntegrity(root, nil)
        if !ok {
                t.Fatalf("تأیید ناموفق: %s", detail)
        }
        if after := mustHash(t, dbFile); before != after {
                t.Fatal("صحت‌سنجی نباید فایل دیتابیس را تغییر دهد")
        }
}

func mustHash(t *testing.T, p string) string {
        t.Helper()
        b, err := os.ReadFile(p)
        if err != nil {
                t.Fatal(err)
        }
        return string(b)
}
