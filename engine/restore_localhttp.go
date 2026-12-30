// restore_localhttp.go — اتصال Loopback با همان گواهی نصب (HTTP/HTTPS)
package main

import (
	"crypto/tls"
	"crypto/x509"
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
		pool := x509.NewCertPool()
		cert, err := os.ReadFile(cfg.TLSCertFile)
		if err != nil {
			return nil, "", fmt.Errorf("خواندن گواهی برای ارتباط محلی: %w", err)
		}
		if !pool.AppendCertsFromPEM(cert) {
			return nil, "", fmt.Errorf("گواهی محلی نامعتبر است")
		}
		client.Transport = &http.Transport{TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12, RootCAs: pool,
		}}
		scheme = "https"
	}
	return client, scheme, nil
}
