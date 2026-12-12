//go:build embed_ui

// ui.go (تگ embed_ui) — درون‌سازی رابط کاربری در باینری موتور.
// فایل engine/ui_embed/app.html توسط tools/build_portable.sh از
// tools/build_app.py --mode engine ساخته می‌شود (خارج از git).
package main

import _ "embed"

//go:embed ui_embed/app.html
var uiHTMLBytes []byte

func uiHTML() []byte { return uiHTMLBytes }
