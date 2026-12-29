// svcpath_test.go — تست واحد اعتبارسنجی مالکیت سرویس (مستقل از OS — PHASE 1)
package main

import (
	"strings"
	"testing"
)

func TestSplitCmdLine(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{`C:\A\B.exe --server --data D:\Root\Data`, []string{`C:\A\B.exe`, `--server`, `--data`, `D:\Root\Data`}},
		{`"C:\Program Files\A B.exe" --server --data "D:\My Data"`, []string{`C:\Program Files\A B.exe`, `--server`, `--data`, `D:\My Data`}},
		{`  "D:\x y\V.exe"   --data   "E:\d d"  `, []string{`D:\x y\V.exe`, `--data`, `E:\d d`}},
		{``, nil},
	}
	for _, c := range cases {
		got := splitCmdLine(c.in)
		if len(got) != len(c.want) {
			t.Fatalf("splitCmdLine(%q) = %v؛ انتظار %v", c.in, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("splitCmdLine(%q)[%d] = %q؛ انتظار %q", c.in, i, got[i], c.want[i])
			}
		}
	}
}

func TestBinPathOwnedByRoot(t *testing.T) {
	app := `C:\Users\Shop\AppData\Local\VISTORA`
	root := `C:\Users\Shop\AppData\Local\VISTORA\Data`

	/* ۱) EXE داخل ریشه + --data یکسان (نقل‌قولی و بدون نقل‌قول + بزرگی حروف) */
	ok := []string{
		`C:\Users\Shop\AppData\Local\VISTORA\VISTORA.exe --server --data ` + root,
		`"C:\Users\Shop\AppData\Local\VISTORA\VISTORA.exe" --server --data "` + root + `"`,
		`c:\users\shop\appdata\local\vistora\vistora.exe --server --data ` + strings.ToLower(root),
	}
	for _, bin := range ok {
		if err := binPathOwnedByRoot(bin, app, root); err != nil {
			t.Fatalf("مالکیت معتبر رد شد (%s): %v", bin, err)
		}
	}

	/* ۲) EXE بیرون از ریشهٔ نصب (سرویسِ نصب دیگر) */
	foreign := `"C:\Program Files\Other\VISTORA.exe" --server --data "` + root + `"`
	err := binPathOwnedByRoot(foreign, app, root)
	if err == nil || !strings.Contains(err.Error(), "بیرون از ریشهٔ نصب") {
		t.Fatalf("سرویس بیگانه باید رد شود؛ خطا: %v", err)
	}

	/* ۳) --data متفاوت (سرویس روی Data دیگری — نصب موازی) */
	foreignData := `C:\Users\Shop\AppData\Local\VISTORA\VISTORA.exe --server --data D:\Elsewhere\Data`
	err = binPathOwnedByRoot(foreignData, app, root)
	if err == nil || !strings.Contains(err.Error(), "مسیر Data سرویس") {
		t.Fatalf("Data بیگانه باید رد شود؛ خطا: %v", err)
	}

	/* ۴) بدون --data */
	err = binPathOwnedByRoot(`C:\Users\Shop\AppData\Local\VISTORA\VISTORA.exe --server`, app, root)
	if err == nil || !strings.Contains(err.Error(), "مسیر Data مشخص نیست") {
		t.Fatalf("بدون --data باید رد شود؛ خطا: %v", err)
	}

	/* ۵) ImagePath خالی */
	if err := binPathOwnedByRoot(``, app, root); err == nil {
		t.Fatal("ImagePath خالی باید رد شود")
	}
}

func TestSvcSetupHelperActionWhitelist(t *testing.T) {
	for _, a := range []string{"stop-setup", "start-setup"} {
		if !isSvcSetupHelperAction(a) {
			t.Fatalf("فعل Helper مجاز باید پذیرفته شود: %s", a)
		}
	}
	for _, a := range []string{"stop", "install", "remove", "", "cmd", "shell", "stop-setup-x"} {
		if isSvcSetupHelperAction(a) {
			t.Fatalf("فعل خارج از فهرست سفید نباید پذیرفته شود: %s", a)
		}
	}
}

/* (۳.۱) مالکیت در نصب Program Files: Data در ProgramData است و EXE بیرون از
   ریشهٔ Data — تنها با --service-exe نصاب (serviceExeOverride) قابل اثبات است. */
func TestBinPathOwnedByRootWithServiceExe(t *testing.T) {
	pfApp := `C:\Program Files\VISTORA`
	pfExe := `C:\Program Files\VISTORA\VISTORA\VISTORA.exe`
	pdRoot := `C:\ProgramData\VISTORA`
	bin := `"` + pfExe + `" --server --data "` + pdRoot + `"`

	/* بدون override: EXE بیرون از والد Data (ProgramData) → رد */
	old := serviceExeOverride
	serviceExeOverride = ""
	defer func() { serviceExeOverride = old }()
	if err := binPathOwnedByRoot(bin, `C:\ProgramData`, pdRoot); err == nil {
		t.Fatal("بدون --service-exe باید رد شود (EXE بیرون از ریشهٔ Data)")
	}

	/* با override همان مسیر → پذیرفته */
	serviceExeOverride = pfExe
	if err := binPathOwnedByRoot(bin, `C:\ProgramData`, pdRoot); err != nil {
		t.Fatalf("با --service-exe باید پذیرفته شود: %v", err)
	}
	if err := binPathOwnedByRoot(bin, pfApp, pdRoot); err != nil {
		t.Fatalf("چیدمان per-user هم همچنان باید پذیرفته شود: %v", err)
	}

	/* --data متفاوت حتی با override → رد */
	foreign := `C:\Elsewhere\Data`
	if err := binPathOwnedByRoot(bin, `C:\ProgramData`, foreign); err == nil {
		t.Fatal("--data متفاوت باید رد شود")
	}
}
