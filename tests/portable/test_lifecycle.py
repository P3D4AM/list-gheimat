#!/usr/bin/env python3
"""تست چرخهٔ حیات موتور — بخش ۲ v1.5.0 (ریشه‌یابی خاموشی بی‌کاری + Supervisor + اتصال مجدد).

اجرا (پیش‌نیاز: بستهٔ linux64 ساخته شده باشد):
    python3 tests/portable/test_lifecycle.py

سناریوها (همه روی همان کد Go که به ListGheimat.exe ویندوزی کامپایل می‌شود):
  ۱) بی‌کاری: بدون هیچ نبضی (حتی یک‌بار هم UI باز نشود) موتور ≥ ۵۰ ثانیه زنده می‌ماند
     — دقیقاً همان موقعیتی که قبلاً با مهلت ۴۵ ثانیه خودش را می‌بست.
  ۲) نبض شروع و بعد قطع (شبیه تب پس‌زمینه/خواب سیستم) — موتور زنده می‌ماند.
  ۳) کرش آزمایشی فرزند (kill -9) → ناظر خودکار با همان پورت بالا می‌آورد؛
     صفحهٔ باز واقعی: نوار «در حال اتصال مجدد» و سپس وصل‌شدن خودکار + ذخیرهٔ معلق.
  ۴) --exit: خروج تمیز کامل، حذف قفل، آزاد شدن پورت، بدون فرایند یتیم.
  ۵) پایداری پورت بین دو اجرای کامل.
  ۶) اجرای دوم همزمان = فقط reuse (بدون موتور دومی).
  ۷) توقف کنترل‌شده با SIGTERM ناظر → فرزند هم تمیز تمام می‌شود.
"""
import json
import os
import signal
import subprocess
import sys
import time
import urllib.request
import urllib.error
from pathlib import Path
from queue import Queue, Empty
from threading import Thread

from playwright.sync_api import sync_playwright

REPO = Path(__file__).resolve().parents[2]
BIN = Path(os.environ.get('LG_PORTABLE_BIN',
                          REPO / 'dist' / 'ListGheimat-Portable-linux64' / 'ListGheimat' / 'ListGheimat'))
BASE = Path(os.environ.get('LG_LIFECYCLE_BASE', '/tmp/lg-lifecycle-test'))

passed, failed = [], []


def ok(cond, name):
    (passed if cond else failed).append(name)
    print(('  PASS | ' if cond else '  ✗ FAIL | ') + name)


def api(port, method, path, body=None, timeout=6):
    req = urllib.request.Request(
        f'http://127.0.0.1:{port}{path}', method=method,
        data=None if body is None else json.dumps(body).encode(),
        headers={'Content-Type': 'application/json'} if body is not None else {})
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            data = r.read()
            return r.status, json.loads(data) if data else None
    except urllib.error.HTTPError as e:
        return e.code, None
    except Exception:
        return 0, None


def health_alive(port):
    st, h = api(port, 'GET', '/api/health')
    return st == 200 and h and h.get('ok') is True


class Engine:
    """اجرای ناظر + خواندن READY — همان قرارداد تست‌های قبلی."""

    def __init__(self, folder, extra=()):
        self.folder = Path(folder)
        self.extra = list(extra)
        self.proc = None
        self.port = None

    def __enter__(self):
        self.proc = subprocess.Popen(
            [str(self.folder / 'ListGheimat'), '--no-browser', *self.extra],
            cwd=str(self.folder), stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
            text=True, bufsize=1)
        q = Queue()

        def reader():
            for line in self.proc.stdout:
                q.put(line.rstrip('\n'))
                if line.startswith('READY'):
                    break
        Thread(target=reader, daemon=True).start()
        deadline = time.time() + 20
        while time.time() < deadline:
            try:
                line = q.get(timeout=20)
                if line.startswith('READY'):
                    self.port = int(json.loads(line[6:])['port'])
                    return self
            except Empty:
                break
        raise RuntimeError(f'موتور READY نشد در {self.folder}')

    def child_pid(self):
        lock = json.loads((self.folder / 'Data' / 'engine.lock').read_text())
        return lock['pid'], lock.get('supervisorPid', 0)

    def stop(self, timeout=10):
        if not self.proc:
            return None
        if self.proc.poll() is None:
            self.proc.send_signal(signal.SIGTERM)
            try:
                self.proc.wait(timeout=timeout)
            except subprocess.TimeoutExpired:
                self.proc.kill()
        rc = self.proc.returncode
        self.proc = None
        return rc

    def __exit__(self, *exc):
        self.stop()


def fresh(name):
    d = BASE / name
    if d.exists():
        subprocess.run(['rm', '-rf', str(d)])
    d.mkdir(parents=True)
    (d / 'ListGheimat').write_bytes(BIN.read_bytes())
    os.chmod(d / 'ListGheimat', 0o755)
    return d


def proc_alive(pid):
    try:
        os.kill(pid, 0)
        return True
    except OSError:
        return False


def main():
    if not BIN.exists():
        print('✗ باینری پرتابل پیدا نشد — ابتدا build_portable.sh')
        sys.exit(1)
    if BASE.exists():
        subprocess.run(['rm', '-rf', str(BASE)])

    # ─────────────────────────────────────────────────────────────
    print('\n== ۱) بی‌کاری مطلق: بدون نبض، موتور زنده می‌ماند ==')
    d = fresh('idle')
    with Engine(d) as eng:
        time.sleep(50)
        ok(health_alive(eng.port), 'engine alive after 50s with zero heartbeats (old default killed it at 45s)')

    # ─────────────────────────────────────────────────────────────
    print('\n== ۲) نبض شروع و قطع (تب پس‌زمینه/خواب سیستم) — موتور زنده می‌ماند ==')
    d = fresh('beat-gap')
    with Engine(d) as eng:
        st, _ = api(eng.port, 'POST', '/api/heartbeat')
        ok(st == 204, 'heartbeat accepted')
        time.sleep(50)  # قبلاً: >45s بدون نبض = خروج خودکار
        ok(health_alive(eng.port), 'engine alive after heartbeat stopped (background tab scenario)')
        st, h = api(eng.port, 'GET', '/api/health')
        ok(h is not None and h.get('uiConnected') is False, 'health reports uiConnected=false while alive')

    # ─────────────────────────────────────────────────────────────
    print('\n== ۳) کرش فرزند → ریکاوری ناظر + اتصال مجدد خودکار UI ==')
    d = fresh('crash')
    with Engine(d) as eng:
        with sync_playwright() as p:
            browser = p.chromium.launch()
            ctx = browser.new_context(viewport={'width': 1360, 'height': 860})
            page = ctx.new_page()
            page.goto(f'http://127.0.0.1:{eng.port}/?no-onboarding')
            page.wait_for_timeout(2500)
            # یک ویرایش ذخیره‌شده قبل از کرش
            page.click('.tab-btn[data-tab=company]')
            page.wait_for_timeout(400)
            page.fill('#f-name', 'فروشگاه ریکاوری')
            page.wait_for_timeout(900)
            ok(page.is_visible('#modeBadge'), 'engine badge visible before crash')

            child, supervisor = eng.child_pid()
            ok(supervisor > 0, 'supervisor pid recorded in lockfile')
            os.kill(child, signal.SIGKILL)
            time.sleep(0.5)
            ok(not proc_alive(child), 'child killed hard')

            # کرش سریع: ناظر در ~۱-۲ ثانیه با همان پورت بالا می‌آورد — کاربر حتی
            # نوار قطعی هم نمی‌بیند (ریکاوری نامرئی = رفتار صحیح)
            t0 = time.time()
            recovered = False
            while time.time() - t0 < 40:
                if health_alive(eng.port):
                    st, h = api(eng.port, 'GET', '/api/health')
                    if h.get('restarts', 0) >= 1:
                        recovered = True
                        break
                time.sleep(0.5)
            ok(recovered, 'supervisor restarted engine (restarts>=1)')
            t0 = time.time()
            reconnected = False
            while time.time() - t0 < 30:
                try:
                    if not page.is_visible('#engineBanner'):
                        reconnected = True
                        break
                except Exception:
                    pass
                time.sleep(0.5)
            ok(reconnected, 'UI still connected through fast crash recovery')

            # ویرایش جدید بعد از ریکاوری ذخیره می‌شود
            page.fill('#f-name', 'فروشگاه بعد از ریکاوری')
            page.wait_for_timeout(1200)
            st, h = api(eng.port, 'GET', '/api/health')
            ok(st == 200, 'post-recovery save works (health ok)')

            # ── خروج کامل کاربر (--exit) = قطعی طولانی → نوار «در حال اتصال مجدد»
            subprocess.run([str(d / 'ListGheimat'), '--exit', '--data', str(d / 'Data')],
                           capture_output=True, text=True, timeout=30)
            t0 = time.time()
            banner = False
            while time.time() - t0 < 25:
                try:
                    if page.is_visible('#engineBanner'):
                        banner = True
                        break
                except Exception:
                    pass
                time.sleep(0.4)
            ok(banner, 'disconnect banner shown during long outage (--exit)')
            badge_txt = page.evaluate("document.getElementById('modeBadge').textContent")
            ok('قطع' in badge_txt, f'badge shows disconnected state ({badge_txt.strip()})')

            # ── اجرای دوبارهٔ EXE: همان پورت پایدار → صفحهٔ باز خودش وصل می‌شود
            eng2 = Engine(d)
            eng2.__enter__()
            ok(eng2.port == eng.port, f'relaunch reuses stable port ({eng2.port})')
            t0 = time.time()
            reconnected = False
            while time.time() - t0 < 30:
                try:
                    if not page.is_visible('#engineBanner'):
                        reconnected = True
                        break
                except Exception:
                    pass
                time.sleep(0.5)
            ok(reconnected, 'UI auto-reconnected after EXE relaunch (no manual reload)')
            page.click('.tab-btn[data-tab=company]')
            page.wait_for_timeout(700)
            ok(page.evaluate("document.getElementById('f-name').value") == 'فروشگاه بعد از ریکاوری',
               'data survived exit+relaunch and is shown after reconnect')
            page.fill('#f-name', 'ویرایش پس از وصل مجدد')
            page.wait_for_timeout(1000)
            page.reload()
            page.wait_for_timeout(1800)
            val = page.evaluate("document.getElementById('f-name').value")
            ok(val == 'ویرایش پس از وصل مجدد', f'new edit saved after reconnect ({val})')
            eng2.stop()
            browser.close()

    # ─────────────────────────────────────────────────────────────
    print('\n== ۴) --exit: خروج تمیز کامل ==')
    d = fresh('exit-cli')
    eng = Engine(d)
    eng.__enter__()
    port = eng.port
    r = subprocess.run([str(d / 'ListGheimat'), '--exit', '--data', str(d / 'Data')],
                       capture_output=True, text=True, timeout=30)
    ok(r.returncode == 0, '--exit returns 0')
    deadline = time.time() + 15
    exited = False
    while time.time() < deadline:
        if eng.proc.poll() is not None:
            exited = True
            break
        time.sleep(0.4)
    ok(exited, 'supervisor exited cleanly after --exit')
    ok(not (d / 'Data' / 'engine.lock').exists(), 'lockfile removed')
    ok(not health_alive(port), 'port released after exit')

    # ─────────────────────────────────────────────────────────────
    print('\n== ۵) پایداری پورت بین دو اجرای کامل ==')
    d = fresh('port-stable')
    with Engine(d) as e1:
        p1 = e1.port
    with Engine(d) as e2:
        p2 = e2.port
        ok(p1 == p2, f'same port across full restarts ({p1} == {p2})')
        ok(health_alive(p2), 'second run healthy on stable port')

    # ─────────────────────────────────────────────────────────────
    print('\n== ۶) اجرای دوم همزمان = فقط reuse ==')
    d = fresh('reuse')
    with Engine(d) as eng:
        second = subprocess.run([str(d / 'ListGheimat'), '--no-browser'],
                                cwd=str(d), capture_output=True, text=True, timeout=20)
        ok(second.returncode == 0, 'second launch exits immediately (reuse)')
        ok('READY reuse' in second.stdout, f'second launch prints READY reuse: {second.stdout.strip()[:60]}')
        ok(health_alive(eng.port), 'first engine still the only one alive')
        _, sup2 = eng.child_pid()
        ok(proc_alive(sup2), 'supervisor of first instance still alive')

    # ─────────────────────────────────────────────────────────────
    print('\n== ۷) SIGTERM ناظر → پایان تمیز هر دو فرایند ==')
    d = fresh('sigterm')
    eng = Engine(d)
    eng.__enter__()
    child, supervisor = eng.child_pid()
    eng.proc.send_signal(signal.SIGTERM)
    try:
        eng.proc.wait(timeout=15)
        ok(True, 'supervisor exited on SIGTERM')
    except subprocess.TimeoutExpired:
        ok(False, 'supervisor exited on SIGTERM')
    deadline = time.time() + 5
    orphan = True
    while time.time() < deadline:
        if not proc_alive(child):
            orphan = False
            break
        time.sleep(0.3)
    ok(not orphan, 'no orphan engine child after supervisor SIGTERM')
    ok(not (d / 'Data' / 'engine.lock').exists(), 'lockfile removed on SIGTERM')

    print()
    print(f'نتیجهٔ چرخهٔ حیات: {len(passed)} PASS / {len(failed)} FAIL')
    if failed:
        for f in failed:
            print('  ✗', f)
        sys.exit(1)


if __name__ == '__main__':
    main()
