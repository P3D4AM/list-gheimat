// ratelimit.go — (۳.۰) محدودسازی عمومی نرخ درخواست per-IP برای APIها
//
// در ۲.x فقط ورود (login) محدود بود؛ در معماری Server-Only که سرور روی شبکهٔ
// محلی سرو می‌دهد، سایر APIها هم در برابر درخواست‌های شدید غیرعادی محافظت
// می‌شوند. Loopback (ادمین محلی و تست‌های خودکار) معاف است.
package main

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	apiRatePerMinute = 180 // نرخ پایدار مجاز در دقیقه برای هر IP
	apiRateBurst      = 60  // حداکثر انباشت (درخواست‌های پیاپی)
	apiRateWindow     = time.Minute
	apiRateMaxIPs     = 10000 // سقف حافظه (پاک‌سازی دوره‌ای)
)

type ipBucket struct {
	tokens   float64
	lastFill time.Time
}

type apiLimiter struct {
	mu      sync.Mutex
	buckets map[string]*ipBucket
}

func newAPILimiter() *apiLimiter {
	return &apiLimiter{buckets: map[string]*ipBucket{}}
}

/* allow — سطل توکن ساده: نرخ پایدار + burst */
func (l *apiLimiter) allow(ip string, now time.Time) bool {
	if ip == "" {
		ip = "unknown"
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	/* کنترل حافظه: اگر نقشهٔ IPها بیش از حد بزرگ شد، قدیمی‌ها پاک می‌شوند */
	if len(l.buckets) > apiRateMaxIPs {
		l.buckets = map[string]*ipBucket{}
	}

	b, ok := l.buckets[ip]
	if !ok {
		b = &ipBucket{tokens: float64(apiRateBurst), lastFill: now}
		l.buckets[ip] = b
	}
	/* پرشدن خطی */
	elapsed := now.Sub(b.lastFill).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * (float64(apiRatePerMinute) / 60.0)
		if b.tokens > float64(apiRateBurst) {
			b.tokens = float64(apiRateBurst)
		}
		b.lastFill = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

/* clientIP — IP واقعی کلاینت (بدون اعتماد به XFF؛ TrustedProxies در auth.go برای ورود بررسی می‌شود) */
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return strings.TrimSpace(host)
}

/* loopbackRequest — آیا درخواست از خود این ماشین آمده است؟ */
func loopbackRequest(r *http.Request) bool {
	ip := net.ParseIP(clientIP(r))
	return ip != nil && ip.IsLoopback()
}
