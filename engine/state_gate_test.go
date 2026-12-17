// state_gate_test.go — (مأموریت 2.1.2 PHASE 4) ۸ گروه تست گیت GET /api/state
//
// پوشش الزام: «هر بخش، مجوز دید مستقل خودش را دارد» — هم در گیت ورودی،
// هم در محتوای پاسخ (فیلتر)، هم در Status Code:
//
//	G1..G4: تک‌مجوز دید (فقط products.view / فقط categories.view /
//	        فقط company.view / فقط settings.output.view) → ۲۰۰ + فقط همان بخش
//	G5:     ترکیب مجوزها → ۲۰۰ + همهٔ بخش‌های مجاز
//	G6:     بدون هیچ مجوز دید (فقط مجوز مدیریتی) → ۴۰۳
//	G7:     فقط دید (بدون update) + PUT با تغییر همان بخش → ۴۰۳ مجوز update
//	G8:     دید + ویرایش + PUT با تغییر همان بخش → ۲۰۰ و اعمال شد
package main

import (
	"net/http"
	"net/http/cookiejar"
	"testing"
)

func TestStateGateEightGroups(t *testing.T) {
	a, srv := newServerApp(t)
	mkUser(t, a, "root", "root-password-12345", roleSuperAdmin, true)

	/* دادهٔ پایه */
	cRoot := newJarClient()
	loginAs(t, srv, cRoot, "root", "root-password-12345")
	r, out := putState(t, cRoot, srv, sampleStateJSON(3), nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("راه‌اندازی: %d %v", r.StatusCode, out)
	}
	rev := int64(out["revision"].(float64))

	/* نقش‌های هشت‌گانه */
	g1 := mkRoleWithPerms(t, a, "فقط-محصولات", "products.view", "tabs.products")
	g2 := mkRoleWithPerms(t, a, "فقط-دسته‌ها", "categories.view", "tabs.categories")
	g3 := mkRoleWithPerms(t, a, "فقط-شرکت", "company.view", "tabs.company")
	g4 := mkRoleWithPerms(t, a, "فقط-خروجی", "settings.output.view", "tabs.company")
	g5 := mkRoleWithPerms(t, a, "ترکیب", "products.view", "categories.view", "company.view",
		"settings.output.view", "pricelists.view", "tabs.company", "tabs.categories", "tabs.products")
	g6 := mkRoleWithPerms(t, a, "مدیریتی-بدون-دید", "users.view", "tabs.admin")
	g7 := mkRoleWithPerms(t, a, "فقط-دید-محصول", "products.view", "tabs.products")
	g8 := mkRoleWithPerms(t, a, "دید-و-ویرایش-محصول", "products.view", "products.update", "tabs.products")

	for _, u := range []struct{ name, role string }{
		{"g1", g1}, {"g2", g2}, {"g3", g3}, {"g4", g4}, {"g5", g5},
		{"g6", g6}, {"g7", g7}, {"g8", g8},
	} {
		mkUser(t, a, u.name, u.name+"-password-12345", u.role, true)
	}

	client := func(name string) *http.Client {
		jar, _ := cookiejar.New(nil)
		c := &http.Client{Jar: jar}
		loginAs(t, srv, c, name, name+"-password-12345")
		return c
	}

	/* محتوای پایه برای مقایسه */
	rootSt, _ := getStateJSON(t, cRoot, srv)
	_ = rootSt

	/* ---------- G1: فقط products.view ---------- */
	c1 := client("g1")
	st1, o1 := getStateJSON(t, c1, srv)
	if st1 != http.StatusOK {
		t.Fatalf("G1: دارندهٔ فقط products.view باید ۲۰۰ بگیرد؛ گرفت %d", st1)
	}
	if prods := o1["state"].(map[string]interface{})["products"].([]interface{}); len(prods) != 3 {
		t.Fatalf("G1: محصولات باید دیده شوند؛ %v", prods)
	}
	if cats := o1["state"].(map[string]interface{})["categories"].([]interface{}); len(cats) != 0 {
		t.Fatalf("G1: بدون categories.view نباید دسته‌ها بیاید؛ %v", cats)
	}

	/* ---------- G2: فقط categories.view (کاستی 2.1.1: ۴۰۳ کامل می‌گرفت) ---------- */
	c2 := client("g2")
	st2, o2 := getStateJSON(t, c2, srv)
	if st2 != http.StatusOK {
		t.Fatalf("G2: دارندهٔ فقط categories.view باید ۲۰۰ بگیرد (در 2.1.1 خطا می‌گرفت)؛ گرفت %d", st2)
	}
	if cats := o2["state"].(map[string]interface{})["categories"].([]interface{}); len(cats) == 0 {
		t.Fatal("G2: دسته‌ها باید دیده شوند")
	}
	if prods := o2["state"].(map[string]interface{})["products"].([]interface{}); len(prods) != 0 {
		t.Fatalf("G2: بدون products.view نباید محصولات بیاید؛ %v", prods)
	}

	/* ---------- G3: فقط company.view ---------- */
	c3 := client("g3")
	st3, o3 := getStateJSON(t, c3, srv)
	if st3 != http.StatusOK {
		t.Fatalf("G3: دارندهٔ فقط company.view باید ۲۰۰ بگیرد؛ گرفت %d", st3)
	}
	comp := o3["state"].(map[string]interface{})["company"].(map[string]interface{})
	if comp["name"] == "" {
		t.Fatalf("G3: اطلاعات شرکت باید دیده شود؛ %v", comp)
	}
	if prods := o3["state"].(map[string]interface{})["products"].([]interface{}); len(prods) != 0 {
		t.Fatalf("G3: بدون products.view نباید محصولات بیاید؛ %v", prods)
	}

	/* ---------- G4: فقط settings.output.view ---------- */
	c4 := client("g4")
	st4, o4 := getStateJSON(t, c4, srv)
	if st4 != http.StatusOK {
		t.Fatalf("G4: دارندهٔ فقط settings.output.view باید ۲۰۰ بگیرد؛ گرفت %d", st4)
	}
	sett := o4["state"].(map[string]interface{})["settings"].(map[string]interface{})
	if sett["currency"] == "" {
		t.Fatalf("G4: واحد پول باید دیده شود؛ %v", sett)
	}
	if sett["template"] != "" {
		t.Fatalf("G4: بدون pricelists.view نباید قالب بیاید؛ %v", sett)
	}

	/* ---------- G5: ترکیب هر پنج مجوز دید ---------- */
	c5 := client("g5")
	st5, o5 := getStateJSON(t, c5, srv)
	if st5 != http.StatusOK {
		t.Fatalf("G5: ترکیب مجوزها باید ۲۰۰ بگیرد؛ گرفت %d", st5)
	}
	s5 := o5["state"].(map[string]interface{})
	if len(s5["products"].([]interface{})) != 3 || len(s5["categories"].([]interface{})) == 0 ||
		s5["company"].(map[string]interface{})["name"] == "" ||
		s5["settings"].(map[string]interface{})["currency"] == "" {
		t.Fatalf("G5: همهٔ بخش‌های مجاز باید دیده شوند؛ %v", s5)
	}

	/* ---------- G6: بدون هیچ مجوز دید → ۴۰۳ ---------- */
	c6 := client("g6")
	st6, _ := getStateJSON(t, c6, srv)
	if st6 != http.StatusForbidden {
		t.Fatalf("G6: بدون مجوز دید باید ۴۰۳ بگیرد؛ گرفت %d", st6)
	}

	/* ---------- G7: فقط دید محصول + PUT تغییر محصول → ۴۰۳ ---------- */
	c7 := client("g7")
	st7, _ := getStateJSON(t, c7, srv)
	if st7 != http.StatusOK {
		t.Fatalf("G7 GET: %d", st7)
	}
	edited7 := sampleStateJSON(3)
	edited7["products"].([]map[string]interface{})[0]["name"] = "تغییر بی‌مجاز G7"
	r7p, o7p := putState(t, c7, srv, edited7, &rev)
	if r7p.StatusCode != http.StatusForbidden {
		t.Fatalf("G7 PUT: بدون products.update باید ۴۰۳ بگیرد؛ گرفت %d %v", r7p.StatusCode, o7p)
	}

	/* ---------- G8: دید + ویرایش محصول + PUT → ۲۰۰ و اعمال ---------- */
	c8 := client("g8")
	st8, _ := getStateJSON(t, c8, srv)
	if st8 != http.StatusOK {
		t.Fatalf("G8 GET: %d", st8)
	}
	edited8 := sampleStateJSON(3)
	edited8["products"].([]map[string]interface{})[0]["name"] = "تغییر مجاز G8"
	r8p, o8p := putState(t, c8, srv, edited8, &rev)
	if r8p.StatusCode != http.StatusOK {
		t.Fatalf("G8 PUT: دارندهٔ products.update باید ذخیره کند؛ گرفت %d %v", r8p.StatusCode, o8p)
	}
	_, finalBody := getStateJSON(t, cRoot, srv)
	fProds := finalBody["state"].(map[string]interface{})["products"].([]interface{})
	if fProds[0].(map[string]interface{})["name"] != "تغییر مجاز G8" {
		t.Fatalf("G8: تغییر باید اعمال شده باشد؛ %v", fProds[0])
	}
}
