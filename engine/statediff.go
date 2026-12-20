// statediff.go — مقایسهٔ بخش‌های State برای مجوز سمت سرور (بخش ۵.۲ مأموریت)
//
// چون UI با «کل State» کار می‌کند، سرور پیش از پذیرش ذخیره، بخش‌های تغییر‌یافته را
// تشخیص می‌دهد و برای هر بخشِ دست‌خورده مجوز متناسبش را الزام می‌کند:
//
//      محصولات → products.update | دسته‌ها → categories.update
//      شرکت   → company.update  | قالب/تم → pricelists.format
package main

import (
        "encoding/json"
        "reflect"
        "strings"
)

func sectionsDifferProducts(a, b *State) bool {
        if len(a.Products) != len(b.Products) {
                return true
        }
        ai := map[string]Product{}
        for _, p := range a.Products {
                ai[p.ID] = p
        }
        for _, p := range b.Products {
                if _, ok := ai[p.ID]; !ok {
                        return true
                }
                if !reflect.DeepEqual(ai[p.ID], p) {
                        return true
                }
        }
        return false
}

func sectionsDifferCategories(a, b *State) bool {
        if len(a.Categories) != len(b.Categories) {
                return true
        }
        ai := map[string]Category{}
        for _, c := range a.Categories {
                ai[c.ID] = c
        }
        for _, c := range b.Categories {
                if _, ok := ai[c.ID]; !ok {
                        return true
                }
                if !reflect.DeepEqual(ai[c.ID], c) {
                        return true
                }
        }
        return false
}

func sectionsDifferCompany(a, b *State) bool {
        return !reflect.DeepEqual(a.Company, b.Company)
}

func sectionsDifferSettings(a, b *State) bool {
        aj, _ := json.Marshal(a.Settings)
        bj, _ := json.Marshal(b.Settings)
        return string(aj) != string(bj)
}

/* (مأموریت 2.1.1 فاز ۲) تفکیک ریزتر بخش تنظیمات:
   «تنظیمات خروجی» (واحد پول + عنوان سند) مجوز مستقل settings.output.update
   دارد؛ بقیهٔ تنظیمات (تم/قالب/چیدمان/پس‌زمینه) همچنان pricelists.format. */
func sectionsDifferOutputSettings(a, b *State) bool {
        return a.Settings.Currency != b.Settings.Currency || a.Settings.DocTitle != b.Settings.DocTitle
}

/* sectionsDifferSettingsRest: هر تفاوتی در Settings به‌جز Currency/DocTitle */
func sectionsDifferSettingsRest(a, b *State) bool {
        ca, cb := a.Settings, b.Settings
        ca.Currency, cb.Currency = "", ""
        ca.DocTitle, cb.DocTitle = "", ""
        aj, _ := json.Marshal(ca)
        bj, _ := json.Marshal(cb)
        return string(aj) != string(bj)
}

/* (مأموریت 2.1.1 فاز ۲) جابه‌جایی دادهٔ نمونه (meta.seeded) مجوز مستقل
   data.demo.manage می‌خواهد؛ رد/بستن نوار دادهٔ نمونه (demoDismissed) یک
   ترجیح ظاهری است و مجوز نمی‌خواهد. */
func sectionsDifferDemoSeed(a, b *State) bool {
        return a.Meta.Seeded != b.Meta.Seeded
}

/* (مأموریت 2.1.3 §۷) خلاصهٔ بخش‌های تغییر‌یافته برای گزارش فعالیت —
   «نرم‌افزارِ درگیرِ تغییر» ثبت می‌شود؛ مقدار قدیم/جدید رکورد-به‌رکورد برای
   محصولات/شرکت در خروجی‌های PDF/ZIP معنا ندارد و حجم گزارش را غیرقابل‌استفاده
   می‌کند؛ برای تنظیمات تم، ثبت مسیر-به-مسیر در themesettings.go انجام می‌شود. */
func sectionsChangedSummary(a, b *State) string {
        parts := []string{}
        if sectionsDifferProducts(a, b) {
                parts = append(parts, "products")
        }
        if sectionsDifferCategories(a, b) {
                parts = append(parts, "categories")
        }
        if sectionsDifferCompany(a, b) {
                parts = append(parts, "company")
        }
        if sectionsDifferOutputSettings(a, b) {
                parts = append(parts, "settings.output")
        }
        if sectionsDifferSettingsRest(a, b) {
                parts = append(parts, "settings.rest")
        }
        if sectionsDifferDemoSeed(a, b) {
                parts = append(parts, "meta.seeded")
        }
        return strings.Join(parts, ",")
}
