// restore_localhttp.go — اتصال Loopback با همان گواهی نصب (HTTP/HTTPS)
package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"
	"os"
	"time"
)

func restoreLocalClient(root string, timeout time.Duration) (*http.Client, string, error) {
	cfg, err := loadServerConfig(root)
	if err != nil {
		return nil, "", err
	}
	scheme := "http"
	client := &http.Client{Timeout: timeout}
	if cfg.TLSEnabled() {
		certPEM, err := os.ReadFile(cfg.TLSCertFile)
		if err != nil {
			return nil, "", fmt.Errorf("خواندن گواهی برای ارتباط محلی: %w", err)
		}
		block, _ := pem.Decode(certPEM)
		if block == nil {
			return nil, "", fmt.Errorf("گواهی محلی نامعتبر است")
		}
		pinned, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, "", fmt.Errorf("گواهی محلی نامعتبر است: %w", err)
		}
		client.Transport = &http.Transport{TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			/* SAN می‌تواند نام شبکه باشد نه 127.0.0.1؛ امنیت با تطابق بیت‌به‌بیت
			   همان گواهی تنظیم‌شده برقرار است، نه با اعتماد به هر گواهی. */
			InsecureSkipVerify: true, //nolint:gosec
			VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
				if len(rawCerts) == 0 || !bytes.Equal(rawCerts[0], pinned.Raw) {
					return fmt.Errorf("گواهی سرور محلی با گواهی تنظیم‌شدهٔ این نصب مطابقت ندارد")
				}
				return nil
			},
		}}
		scheme = "https"
	}
	return client, scheme, nil
}
