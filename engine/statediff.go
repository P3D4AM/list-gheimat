// statediff.go — مقایسهٔ بخش‌های State برای مجوز سمت سرور (بخش ۵.۲ مأموریت)
//
// چون UI با «کل State» کار می‌کند، سرور پیش از پذیرش ذخیره، بخش‌های تغییر‌یافته را
// تشخیص می‌دهد و برای هر بخشِ دست‌خورده مجوز متناسبش را الزام می‌کند:
//
//	محصولات → products.update | دسته‌ها → categories.update
//	شرکت   → company.update  | قالب/تم → pricelists.format
package main

import (
	"encoding/json"
	"reflect"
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
