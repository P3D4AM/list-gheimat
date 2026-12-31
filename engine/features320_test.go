package main

import "testing"

/* 3.2.0 — اعتبارسنجی جلد/تاریخ/شمارهٔ صفحه و پاصفحهٔ قابل جابه‌جایی */
func Test320PreviewAndFooterValidation(t *testing.T) {
	pv := validPreviewOpts(map[string]interface{}{
		"showCover": true, "showPageNumbers": false, "showDatePages": true,
		"coverLayout": "split", "coverTitle": "جلد test",
		"coverImage": "data:text/html,bad",
	})
	if pv["showCover"] != true || pv["showPageNumbers"] != false || pv["showDatePages"] != true {
		t.Fatalf("preview flags: %#v", pv)
	}
	if pv["coverLayout"] != "split" || pv["coverTitle"] != "جلد test" || pv["coverImage"] != "" {
		t.Fatalf("cover fields: %#v", pv)
	}
	legacy := validPreviewOpts(nil)
	if legacy["showCover"] != false || legacy["showDatePages"] != false || legacy["showPageNumbers"] != true {
		t.Fatalf("legacy preview defaults changed: %#v", legacy)
	}
	if got := validPreviewOpts(map[string]interface{}{"coverLayout": "unknown"})["coverLayout"]; got != "center" {
		t.Fatalf("invalid cover layout: %v", got)
	}
}

func Test320FooterSharedLayer(t *testing.T) {
	clean, _ := cleanSharedLayer(map[string]interface{}{
		"footer": map[string]interface{}{"x": 0.1, "y": 0.9, "w": 0.8, "h": 0.07, "lh": 9.0, "gap": -2.0, "evil": 1},
		"fonts":  map[string]interface{}{"family": "iransans"},
	})
	ft, ok := clean["footer"].(map[string]interface{})
	if !ok || ft["x"] != 0.1 || ft["y"] != 0.9 || ft["w"] != 0.8 || ft["h"] != 0.07 {
		t.Fatalf("footer coordinates: %#v", clean["footer"])
	}
	if ft["lh"] != 2.5 || ft["gap"] != 0.0 {
		t.Fatalf("footer line spacing clamp: %#v", ft)
	}
	if _, exists := ft["evil"]; exists {
		t.Fatal("unknown footer path was accepted")
	}
	fo := clean["fonts"].(map[string]interface{})
	if fo["family"] != "iransans" {
		t.Fatalf("iransans should be accepted: %#v", fo)
	}
}
