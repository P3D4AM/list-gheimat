// jalali.go — تبدیل تاریخ میلادی→جلالی و تشخیص فصل (v1.4.0).
//
// الگوریتم برگرفته از کتابخانهٔ jalaali-js (مجوز MIT) — همان مرجع سمت UI
// (src/app/modules/utils.js)؛ بنابراین موتور Go و JS برای یک تاریخ، همیشه
// یک فصل را تشخیص می‌دهند.
//
// کاربرد (Section ۷ مأموریت v1.4.0): «تم پیش‌فرض فصلی» برای لیست بدون تم
// اختصاصی — بهار/تابستان/پاییز/زمستان از تقویم شمسی محلی سیستم:
//
//      بهار    ۱ فروردین – ۳۰/۳۱ خرداد  (jm 1..3)
//      تابستان ۱ تیر     – ۳۱ شهریور   (jm 4..6)
//      پاییز   ۱ مهر     – ۳۰ آذر      (jm 7..9)
//      زمستان  ۱ دی      – ۲۹/۳۰ اسفند (jm 10..12)
package main

import "time"

// jalaliBreaks — نقاط تقویم جلالی، عیناً از jalaali-js.
var jalaliBreaks = [...]int{-61, 9, 38, 199, 426, 686, 756, 818, 1111, 1181, 1210, 1635, 2060, 2097, 2192, 2262, 2324, 2394, 2456, 3178}

func jdiv(a, b int) int { return a / b }
func jmod(a, b int) int { return a - (a/b)*b }

// jalCal — همان jalCal جالا‌لی‌جی‌اس: برای سال جلالی، leap و شمارهٔ روز
// ۱ فروردین در مارس میلادی (march) را برمی‌گرداند.
func jalCal(jy int) (leap, march int) {
        bl := len(jalaliBreaks)
        gy := jy + 621
        leapJ := -14
        jp := jalaliBreaks[0]
        jm, jump := 0, 0
        for i := 1; i < bl; i++ {
                jm = jalaliBreaks[i]
                jump = jm - jp
                if jy < jm {
                        break
                }
                leapJ = leapJ + jdiv(jump, 33)*8 + jdiv(jmod(jump, 33), 4)
                jp = jm
        }
        n := jy - jp
        leapJ = leapJ + jdiv(n, 33)*8 + jdiv(jmod(n, 33)+3, 4)
        if jmod(jump, 33) == 4 && jump-n == 4 {
                leapJ++
        }
        leapG := jdiv(gy, 4) - jdiv((jdiv(gy, 100)+1)*3, 4) - 150
        march = 20 + leapJ - leapG
        if jump-n < 6 {
                n = n - jump + jdiv(jump+4, 33)*33
        }
        leap = jmod(jmod(n+1, 33)-1, 4)
        if leap == -1 {
                leap = 4
        }
        return leap, march
}

// g2d — Gregorian → شمارهٔ روز جولین (عیناً از jalaali-js).
func g2d(gy, gm, gd int) int {
        d := jdiv((gy+jdiv(gm-8, 6)+100100)*1461, 4) + jdiv(153*jmod(gm+9, 12)+2, 5) + gd - 34840408
        return d - jdiv(jdiv(gy+100100+jdiv(gm-8, 6), 100)*3, 4) + 752
}

// d2g — شمارهٔ روز جولین → Gregorian (عیناً از jalaali-js).
func d2g(jdn int) (gy, gm, gd int) {
        j := 4*jdn + 139361631
        j = j + jdiv(jdiv(4*jdn+183187720, 146097)*3, 4)*4 - 3908
        i := jdiv(jmod(j, 1461), 4)*5 + 308
        gd = jdiv(jmod(i, 153), 5) + 1
        gm = jmod(jdiv(i, 153), 12) + 1
        gy = jdiv(j, 1461) - 100100 + jdiv(8-gm, 6)
        return gy, gm, gd
}

// jalaliYMD — همان d2j جالا‌لی‌جی‌اس (سال/ماه/روز جلالی از تاریخ میلادی).
func jalaliYMD(t time.Time) (jy, jm, jd int) {
        gy, gm, gd := t.Year(), int(t.Month()), t.Day()
        jdn := g2d(gy, gm, gd)
        gyOfJdn, _, _ := d2g(jdn)
        jy = gyOfJdn - 621
        leap, march := jalCal(jy)
        k := jdn - g2d(gy, 3, march)
        if k >= 0 {
                if k <= 186 {
                        jm = 1 + jdiv(k, 31)
                        jd = jmod(k, 31) + 1
                        return jy, jm, jd
                }
                k -= 186
        } else {
                jy--
                k += 179
                if leap == 1 {
                        k++
                }
        }
        jm = 7 + jdiv(k, 30)
        jd = jmod(k, 30) + 1
        return jy, jm, jd
}

// seasonalTemplateFor — شناسهٔ تم فصل جاری برای تاریخ داده‌شده.
// نگاشت مطابق UI (utils.js SEASON_THEMES):
// بهار←spring، تابستان←summer، پاییز←autumn، زمستان←winter.
func seasonalTemplateFor(t time.Time) string {
        _, jm, _ := jalaliYMD(t)
        switch {
        case jm <= 3:
                return "spring"
        case jm <= 6:
                return "summer"
        case jm <= 9:
                return "autumn"
        default:
                return "winter"
        }
}

// seasonalTemplateNow — تم فصل جاری از ساعت محلی سیستم.
func seasonalTemplateNow() string { return seasonalTemplateFor(time.Now()) }
