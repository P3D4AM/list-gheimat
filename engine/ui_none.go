//go:build !embed_ui

// ui_none.go — بدون تگ embed_ui یک صفحهٔ جایگزین می‌چسبد تا Build/تست بدون
// فایل درون‌سازی ممکن باشد (رسمی با -tags embed_ui ساخته می‌شود).
package main

var uiHTMLBytes []byte

var uiHTMLFallback = []byte(`<!doctype html><html lang="fa" dir="rtl"><head><meta charset="utf-8">
<title>VISTORA</title></head><body style="font-family:Tahoma,sans-serif;direction:rtl;padding:40px">
<h2>رابط کاربری در این بیلد درون‌سازی نشده است</h2>
<p>این باینری برای تست/توسعهٔ موتور است. برای ساخت نسخهٔ کامل:</p>
<pre>python3 tools/build_app.py --mode engine engine/ui_embed/app.html
go build -tags embed_ui ./engine</pre>
</body></html>`)

func uiHTML() []byte {
        if len(uiHTMLBytes) != 0 {
                return uiHTMLBytes
        }
        return uiHTMLFallback
}
