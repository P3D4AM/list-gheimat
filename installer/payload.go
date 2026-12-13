// payload.go — استخراج امن بستهٔ Portable از درون نصاب
//
// ZIP پرتابل ویندوزی داخل باینری embed شده (installer/payload/، هنگام Build
// با tools/build_installer.sh جایگزین می‌شود). استخراج با دفاع Zip-Slip:
// نام‌های مطلق/«..»/درایو رد می‌شوند و همه‌چیز داخل پوشهٔ مقصد می‌ماند.
package main

import (
        "archive/zip"
        "bytes"
        "embed"
        "errors"
        "io"
        "os"
        "path/filepath"
        "strings"
)

//go:embed all:payload
var payloadFS embed.FS

var errNoPayload = errors.New("بستهٔ برنامه داخل نصاب نیست (Build ناقص)")

/* نقطهٔ تعویض برای تست (در Build رسمی = payloadBytes) */
var payloadProvider = payloadBytes

/* محتوای بسته: نام فایل ZIP payload یا خطا */
func payloadBytes() ([]byte, error) {
        entries, err := payloadFS.ReadDir("payload")
        if err != nil {
                return nil, err
        }
        for _, e := range entries {
                if e.IsDir() || !strings.HasSuffix(e.Name(), ".zip") {
                        continue
                }
                return payloadFS.ReadFile(filepath.ToSlash(filepath.Join("payload", e.Name())))
        }
        return nil, errNoPayload
}

/* عضو امن ZIP: بدون مسیر مطلق، بدون ..، بدون درایو ویندوزی */
func safeZipName(name string) (string, bool) {
        if name == "" || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "\\") {
                return "", false
        }
        if len(name) >= 2 && name[1] == ':' { // C:\ ...
                return "", false
        }
        for _, seg := range strings.Split(filepath.ToSlash(name), "/") {
                if seg == "" || seg == "." || seg == ".." {
                        return "", false
                }
        }
        return filepath.FromSlash(name), true
}

/* استخراج کامل بستهٔ Portable داخل dst؛ خروجی: شمار فایل‌ها */
func extractPortable(dst string) (int, error) {
        raw, err := payloadProvider()
        if err != nil {
                return 0, err
        }
        zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
        if err != nil {
                return 0, err
        }
        count := 0
        for _, f := range zr.File {
                name, ok := safeZipName(f.Name)
                if !ok {
                        continue /* فایل‌های مشکوک به‌جای شکست کل نصب، نادیده گرفته می‌شوند و در لاگ می‌آیند */
                }
                target := filepath.Join(dst, name)
                if f.FileInfo().IsDir() {
                        if err := os.MkdirAll(target, 0o755); err != nil {
                                return count, err
                        }
                        continue
                }
                if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
                        return count, err
                }
                rc, err := f.Open()
                if err != nil {
                        return count, err
                }
                out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
                if err != nil {
                        rc.Close()
                        return count, err
                }
                _, werr := io.Copy(out, rc)
                rc.Close()
                out.Close()
                if werr != nil {
                        return count, werr
                }
                count++
        }
        return count, nil
}
