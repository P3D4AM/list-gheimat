package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRestoreAuditRollbackContinuesAndDatabaseReturns(t *testing.T) {
	root := t.TempDir()
	if err := ensureDataDirs(root); err != nil {
		t.Fatal(err)
	}
	plan := validRestorePlanForTest(t, root, 2)
	j := newRestoreJournal(root, newID(), "cli", "", "")
	if _, err := commitRestoreJournal(root, j, plan, false); err != nil {
		t.Fatal(err)
	}
	original := restoreRemoveAll
	restoreRemoveAll = func(path string) error {
		if path == filepath.Join(root, "images") {
			return errors.New("injected sharing violation")
		}
		return original(path)
	}
	defer func() { restoreRemoveAll = original }()
	if err := rollbackRestoreJournal(root, j); err == nil {
		t.Fatal("خطای یک درخت باید گزارش شود")
	}
	restoreRemoveAll = original
	/* database آخرین درخت نیست که با اولین خطا رها شود. */
	if err := verifySQLite(dbPath(root)); err != nil {
		t.Fatalf("دیتابیس اصلی پس از خطای درخت دیگر برنگشت: %v", err)
	}
	st, err := openStore(root, testLogger)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c, _ := st.Counts()
	if c.Products != 2 {
		t.Fatalf("محصولات نسخهٔ اصلی برنگردند: %+v", c)
	}
	j.State = restoreStateRecoveryRequired
	if err := writeRestoreJournal(root, j); err != nil {
		t.Fatal(err)
	}
	active, err := findActiveRestoreJournal(root)
	if err != nil || active == nil || active.ID != j.ID {
		t.Fatalf("recovery_required باید حل‌نشده تلقی شود: %+v %v", active, err)
	}
}

func TestRestoreAuditCrashBeforeForwardRenameKeepsOriginal(t *testing.T) {
	root := t.TempDir()
	if err := ensureDataDirs(root); err != nil {
		t.Fatal(err)
	}
	plan := validRestorePlanForTest(t, root, 1)
	_ = plan
	j := newRestoreJournal(root, newID(), "cli", "", "")
	j.MovingTree = "database"
	j.MovingExisted = true
	if err := writeRestoreJournal(root, j); err != nil {
		t.Fatal(err)
	}
	if err := rollbackRestoreJournal(root, j); err != nil {
		t.Fatalf("Crash پیش از Rename نباید گم‌شدن نسخه اعلام کند: %v", err)
	}
	if err := verifySQLite(dbPath(root)); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreAuditAbortedUploadDoesNotBlockStartup(t *testing.T) {
	root := t.TempDir()
	id := newID()
	if err := os.MkdirAll(restoreOpDir(root, id), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(restoreSourcePath(root, id)+".tmp", []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	active, err := findActiveRestoreJournal(root)
	if err != nil || active != nil {
		t.Fatalf("آپلود بدون Journal نباید startup را قفل کند: %+v %v", active, err)
	}
}

func TestRestoreAuditRecoveryRequiredNeverCreatesEmptyDatabase(t *testing.T) {
	root := t.TempDir()
	j := newRestoreJournal(root, newID(), "console", "", "")
	j.State = restoreStateRecoveryRequired
	j.Error = "rollback incomplete"
	if err := writeRestoreJournal(root, j); err != nil {
		t.Fatal(err)
	}
	app := &App{Root: root, shutdown: make(chan struct{}), logg: testLogger}
	if code := runServerCoreReady(app, root, 0, nil, nil); code != 3 {
		t.Fatalf("موتور نباید روی recovery_required شروع شود: %d", code)
	}
	if _, err := os.Stat(filepath.Join(root, "database")); !os.IsNotExist(err) {
		t.Fatalf("دیتابیس خالی نباید ساخته شود: %v", err)
	}
}

func TestRestoreAuditOldSubmitterPIDHasBoundedWait(t *testing.T) {
	j := newRestoreJournal(t.TempDir(), newID(), "console", "", "")
	j.SubmitterPID = os.Getpid()
	j.UpdatedAt = time.Now().Add(-restoreInterruptedStaleAfter - time.Minute).Format(time.RFC3339Nano)
	if restoreSubmitterActive(j) {
		t.Fatal("PID قدیمی نباید startup را بی‌نهایت مسدود کند")
	}
}

func TestRestoreAuditMovedDataCannotRestartThroughFreshFlow(t *testing.T) {
	root := t.TempDir()
	j := newRestoreJournal(root, newID(), "console", "", "")
	j.State = restoreStateStoppingService
	j.Moved = []movedTree{{Name: "database", Existed: true}}
	original := restoreStartEngine
	started := false
	restoreStartEngine = func(string, string) error {
		started = true
		return nil
	}
	defer func() { restoreStartEngine = original }()
	if code := failBeforeSwap(root, j, testLogger, errors.New("resume stop failed")); code != 1 || started || j.State != restoreStateRecoveryRequired {
		t.Fatalf("دادهٔ جابه‌جاشده نباید مسیر Fresh را طی کند: code=%d started=%v state=%s", code, started, j.State)
	}
}

func TestRestoreAuditTLSLocalClientUsesConfiguredCertificate(t *testing.T) {
	root := t.TempDir()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "VISTORA test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:    []string{"listgheimat.company.local"},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	certFile := filepath.Join(root, "local-cert.pem")
	if err := os.WriteFile(certFile, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":true}`))
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}
	srv.StartTLS()
	defer srv.Close()
	_ = cert
	_ = keyPEM
	cfg := defaultServerConfig()
	cfg.Enabled, cfg.TLSKeyFile, cfg.TLSCertFile = true, "unused-key", certFile
	cfg.Port = 47700
	if err := saveServerConfig(root, cfg); err != nil {
		t.Fatal(err)
	}
	client, scheme, err := restoreLocalClient(root, 2*time.Second)
	if err != nil || scheme != "https" {
		t.Fatalf("HTTPS محلی پشتیبانی نشد: %v", err)
	}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("کلاینت با گواهی معتبر نصب متصل نشد: %v", err)
	}
	resp.Body.Close()
}
