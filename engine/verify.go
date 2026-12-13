// verify.go — صحت‌سنجی Data بدون UI (بخش ۲ مأموریت اصلاح Installer)
//
// کاربرد: ListGheimat.exe --verify-data [--data <مسیر>]
//
//        نصاب پس از مهاجرت مسیر Data و پیش از تعویض فایل‌های اجرایی، این حالت را
//        روی Data مقصد صدا می‌زند تا صحت دیتابیس با PRAGMA integrity_check تأیید شود.
//        کد خروج: 0 = سالم، 1 = ناسالم/خطا.
package main

import (
        "database/sql"
        "fmt"
        "log"
        "path/filepath"

        _ "modernc.org/sqlite"
)

/*
فقط با خواندن باز می‌کند — هیچ مهاجرت/نوشتنی انجام نمی‌دهد.

        (openStore عمداً به‌کار نمی‌رود چون migrate می‌نویسد؛ اینجا سنجشِ خالص است.
        query_only=1 هر نوشتن را روی این اتصال ممنوع می‌کند.)
*/
func verifyDataIntegrity(root string, lg *log.Logger) (bool, string) {
        dbFile := filepath.Join(root, "database", DBFileName)
        dsn := "file:" + filepath.ToSlash(dbFile) + "?_pragma=busy_timeout(5000)&_pragma=query_only(1)"
        db, err := sql.Open("sqlite", dsn)
        if err != nil {
                return false, "بازکردن: " + err.Error()
        }
        defer db.Close()

        var result string
        if err := db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil {
                return false, "integrity_check: " + err.Error()
        }
        if result != "ok" {
                return false, "integrity_check: " + result
        }

        /* جداول انتظاری موجودند و خواندنی‌اند؟ (سنجش منطقی روی اسکیمای شناخته‌شده) */
        for _, tbl := range []string{"meta", "products", "categories", "settings", "schema_migrations"} {
                var n int
                if err := db.QueryRow("SELECT COUNT(*) FROM " + tbl).Scan(&n); err != nil {
                        return false, fmt.Sprintf("خواندن جدول %s: %v", tbl, err)
                }
        }
        if lg != nil {
                lg.Printf("verify-data: OK (%s)", root)
        }
        return true, ""
}
