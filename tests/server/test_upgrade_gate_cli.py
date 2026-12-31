#!/usr/bin/env python3
"""test_upgrade_gate_cli.py — (3.2.1) قرارداد CLI در برابر ژورنال Restore ناتمام.

ریشهٔ باگ «هر ارتقا Rollback می‌شود»: گیت guardInterruptedRestoreAtStartup پیش از
یک‌باراجراها اجرا می‌شد و با هر ژورنال Restore ناتمام:
  • --verify-data → خروج ساکت ۳ → نصاب [VAL-DATA] → Rollback همیشگی ارتقا
  • --restore (مسیر نجاتِ پیشنهادی خود نصاب) → همان خروج ۳ → کاربر بن‌بست
  • ضمناً Worker بازیابی spawn و ژورنال دادهٔ کاربر جهش می‌یافت

این تست با باینری واقعی موتور قرارداد جدید را قفل می‌کند:
  ۱) --verify-data + ژورنال فعال → خروج 0 + نشانهٔ RESTORE-JOURNAL-ACTIVE + VERIFY-OK
  ۲) --verify-data ژورنال را تغییر نمی‌دهد و Worker نمی‌سازد
  ۳) --restore از گیت عبور می‌کند (به خطای واقعی ZIP می‌رسد، نه خروج ۳)
  ۴) شروع سرور با ژورنال فعال → خروج ۳ + پیام صریح stderr
  ۵) بدون ژورنال همه‌چیز مثل قبل سالم است

اجرا:  GO_BIN=<go> python3 tests/server/test_upgrade_gate_cli.py
"""
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.request

sys.path.insert(0, os.path.dirname(__file__))
from e2e_harness import build_engine, free_port, ENGINE_BIN, REPO  # noqa: E402

RESULTS = []


def ok(cond, label):
    mark = "PASS" if cond else "FAIL"
    RESULTS.append(cond)
    print(f"  {mark} | {label}")


def run(args, data, timeout=30):
    p = subprocess.run([ENGINE_BIN, *args, "--data", data],
                       capture_output=True, text=True, timeout=timeout)
    return p.returncode, p.stdout, p.stderr


def make_data(root):
    """ساخت دیتابیس واقعی با اجرای کوتاه سرور (همان مسیر نصب واقعی)."""
    port = free_port()
    proc = subprocess.Popen([ENGINE_BIN, "--server", "--server-port", str(port), "--data", root],
                            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    deadline = time.time() + 20
    while time.time() < deadline:
        try:
            with urllib.request.urlopen(f"http://127.0.0.1:{port}/api/health", timeout=1) as r:
                if r.status == 200:
                    break
        except Exception:
            time.sleep(0.25)
    else:
        proc.kill()
        raise RuntimeError("engine did not start for data seeding")
    proc.terminate()
    proc.wait(timeout=10)


def plant_journal(root, jid, state):
    ops = os.path.join(root, ".restore-ops", jid)
    os.makedirs(ops, exist_ok=True)
    with open(os.path.join(ops, "journal.json"), "w", encoding="utf-8") as f:
        json.dump({"id": jid, "state": state,
                   "createdAt": "2026-11-02T10:00:00Z", "updatedAt": "2026-11-02T10:00:05Z",
                   "mode": "upload", "sourceSha256": "0" * 64,
                   "submitterPid": 999999, "rollbackStatus": "not_needed"}, f)


def journal_state(root, jid):
    with open(os.path.join(root, ".restore-ops", jid, "journal.json"), encoding="utf-8") as f:
        return json.load(f)["state"]


def main():
    if not build_engine():
        raise SystemExit("engine build failed")
    work = tempfile.mkdtemp(prefix="lg-gate-cli-")
    try:
        clean = os.path.join(work, "clean")
        os.makedirs(clean)
        make_data(clean)

        print("== ۱) بدون ژورنال: رفتار سالم پیش‌فرض ==")
        rc, out, err = run(["--version"], clean)
        ok(rc == 0 and "VISTORA Engine" in out, f"--version سالم: rc={rc}")
        rc, out, err = run(["--verify-data"], clean)
        ok(rc == 0 and "VERIFY-OK" in out and "RESTORE-JOURNAL-ACTIVE" not in out,
           f"--verify-data سالم: rc={rc} out={out.strip()[:40]}")

        print("== ۲) ژورنال Restore فعال + --verify-data (باگ اصلی ارتقا) ==")
        jid = "22222222222222222222222222222222"
        vdir = os.path.join(work, "with-journal")
        shutil.copytree(clean, vdir)
        plant_journal(vdir, jid, "validating")
        rc, out, err = run(["--verify-data"], vdir)
        ok(rc == 0, f"خروج ۳ ساکت حذف شد — rc={rc}")
        ok("RESTORE-JOURNAL-ACTIVE validating" in out,
           f"نشانهٔ ماشینی برای نصاب چاپ شد: {out.strip().splitlines()[0][:60]}")
        ok("VERIFY-OK" in out, "صحت دیتابیس همچنان راستی‌آزمایی شد")
        ok("ژورنال" in err and "validating" in err, "توضیح فارسی در stderr")
        ok(journal_state(vdir, jid) == "validating",
           "verify-data ژورنال را جهش نمی‌دهد (بدون spawn Worker)")

        print("== ۳) ژورنال فعال + --restore (مسیر نجات نصاب) ==")
        rdir = os.path.join(work, "restore-path")
        shutil.copytree(clean, rdir)
        plant_journal(rdir, "44444444444444444444444444444444", "validating")
        bad_zip = os.path.join(work, "bad.zip")
        open(bad_zip, "wb").write(b"not-a-zip")
        p = subprocess.run([ENGINE_BIN, "--restore", bad_zip, "--data", rdir],
                           capture_output=True, text=True, timeout=60)
        ok(p.returncode != 3, f"--restore از گیت ژورنال عبور کرد (rc={p.returncode})")
        ok("not a valid zip" in (p.stdout + p.stderr),
           "به خطای واقعی ZIP رسید، نه خروج ساکت گیت")

        print("== ۴) ژورنال فعال + شروع سرور (گیت ایمنی حفظ شد) ==")
        sdir = os.path.join(work, "server-gate")
        shutil.copytree(clean, sdir)
        plant_journal(sdir, "33333333333333333333333333333333", "validating")
        p = subprocess.run([ENGINE_BIN, "--server", "--data", sdir],
                           capture_output=True, text=True, timeout=30)
        ok(p.returncode == 3, f"شروع موتور همچنان مسدود: rc={p.returncode}")
        ok(len(p.stderr.strip()) > 10 and "ژورنال" in p.stderr,
           f"دلیل مسدودی در stderr صریح است: {p.stderr.strip()[:70]}")

        print("== ۵) ژورنال پایانی (failed) مانع صحت‌سنجی نیست ==")
        fdir = os.path.join(work, "failed-journal")
        shutil.copytree(clean, fdir)
        plant_journal(fdir, "55555555555555555555555555555555", "failed")
        rc, out, err = run(["--verify-data"], fdir)
        ok(rc == 0 and "RESTORE-JOURNAL-ACTIVE" not in out,
           "ژورنال خاتمه‌یافته هیچ نشانه/مانعی تولید نمی‌کند")
    finally:
        shutil.rmtree(work, ignore_errors=True)

    n_pass = sum(1 for r in RESULTS if r)
    print(f"\nنتیجهٔ قرارداد گیت ارتقا/بازیابی: {n_pass} PASS / {len(RESULTS) - n_pass} FAIL")
    sys.exit(0 if n_pass == len(RESULTS) else 1)


if __name__ == "__main__":
    main()
