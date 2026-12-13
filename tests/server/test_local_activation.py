#!/usr/bin/env python3
"""test_local_activation.py — پذیرش فاز ۳ VISTORA (§۷): فعال‌سازی سرور از داخل UI حالت Local.

سناریوی کامل روی موتور واقعی (لینوکسی — همان کد ویندوزی):
  ۱) اجرای عادی (ناظر + موتور Local) با Data تازه
  ۲) GET  /api/local/server-mode → supported
  ۳) POST /api/local/activate-server (از Loopback)
  ۴) کل فرایند Local باید تمیز تمام شود (خروج عمدی ناظر)
  ۵) نمونهٔ جدیدِ سرور (spawn ناظر) روی پورت تنظیم‌شده بالا بیاید (mode=server)
  ۶) همان Data مشترک است — دیتابیس همان فایل و engine.lock همان مسیر است
  ۷) نیت‌فایل مصرف شده است (settings/local-restart.json حذف شده)
"""
import json
import os
import signal
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path
from queue import Empty, Queue
from threading import Thread

REPO = Path(__file__).resolve().parents[2]
BIN = Path(os.environ.get('LG_ENGINE_BIN') or
           REPO / 'dist' / 'VISTORA-Portable-linux64' / 'VISTORA' / 'VISTORA')
BASE = Path(os.environ.get('LG_LOCAL_ACT_BASE', '/tmp/lg-local-activation'))
SERVER_PORT = int(os.environ.get('LG_LOCAL_ACT_PORT', '47733'))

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
            return r.status, (json.loads(data) if data else None)
    except urllib.error.HTTPError as e:
        return e.code, None
    except Exception:
        return 0, None


def wait_health(port, timeout=25):
    deadline = time.time() + timeout
    while time.time() < deadline:
        st, h = api(port, 'GET', '/api/health')
        if st == 200 and h and h.get('ok') is True:
            return h
        time.sleep(0.4)
    return None


def main():
    if not BIN.exists():
        print(f'✗ باینری یافت نشد: {BIN} (ابتدا tools/build_portable.sh)')
        return 1

    folder = BASE / 'act1'
    if folder.exists():
        subprocess.run(['rm', '-rf', str(folder)], check=True)
    (folder / 'Data' / 'settings').mkdir(parents=True, exist_ok=True)
    # پورت سرورِ نمونهٔ جدید را از پیش تنظیم می‌کنیم (تداخل با تست‌های دیگر نداشته باشد)
    (folder / 'Data' / 'settings' / 'server.json').write_text(
        json.dumps({'enabled': False, 'listen': '127.0.0.1', 'port': SERVER_PORT}),
        encoding='utf-8')

    print(f'— پوشه: {folder}')

    # ۱) اجرای عادی (ناظر + موتور Local)
    proc = subprocess.Popen(
        [str(BIN), '--no-browser', '--data', str(folder / 'Data')],
        cwd=str(folder), stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
        text=True, bufsize=1)
    q = Queue()

    def reader():
        for line in proc.stdout:
            q.put(line.rstrip('\n'))
            if line.startswith('READY'):
                break
    Thread(target=reader, daemon=True).start()

    port = None
    deadline = time.time() + 20
    while time.time() < deadline:
        try:
            line = q.get(timeout=20)
            if line.startswith('READY'):
                port = int(json.loads(line[6:])['port'])
                break
        except Empty:
            break
    ok(port is not None, 'موتور Local بالا آمد (READY)')
    if port is None:
        proc.kill()
        return 1

    # ۲) وضعیت کارت UI
    st, rj = api(port, 'GET', '/api/local/server-mode')
    ok(st == 200 and rj and rj.get('supported') is True, 'GET /api/local/server-mode → supported')

    # ۳) فعال‌سازی از داخل UI
    st, rj = api(port, 'POST', '/api/local/activate-server', body={})
    ok(st == 200 and rj and rj.get('ok') is True, 'POST activate-server → ok')

    # ۴) فرایند Local باید تمیز تمام شود (خروج عمدی، نه کرش)
    try:
        rc = proc.wait(timeout=15)
        ok(rc == 0, f'ناظر Local با کد 0 تمام شد (rc={rc})')
    except subprocess.TimeoutExpired:
        proc.kill()
        ok(False, 'ناظر Local در مهلت خارج نشد')
        return 1

    # ۵) نمونهٔ جدیدِ سرور بالا بیاید (spawn توسط ناظر، پس از خروج موتور)
    h = wait_health(SERVER_PORT)
    ok(h is not None and h.get('mode') == 'server', 'نمونهٔ جدیدِ سرور بالا آمد (mode=server)')

    # ۶) همان Data مشترک — دیتابیس همان است و lock همان مسیر
    lock_path = folder / 'Data' / 'engine.lock'
    if h is not None:
        ok(lock_path.exists(), 'سرور روی همان Data (engine.lock همان مسیر) کار می‌کند')
        lock = json.loads(lock_path.read_text())
        ok(lock.get('pid', 0) > 0, f'pid موتور سرور: {lock.get("pid")}')

        # توقف تمیز نمونهٔ سرور (پایان تست): SIGTERM — سرور خاموشی Graceful دارد
        # (توجه: --exit مخصوص موتور Local است؛ حالت سرور از ترِی/دکمهٔ Stop/SIGTERM خاموش می‌شود)
        subprocess.run(['kill', '-TERM', str(lock.get('pid'))], stdout=subprocess.DEVNULL,
                       stderr=subprocess.DEVNULL)
        time.sleep(2)
        h2 = wait_health(SERVER_PORT, timeout=4)
        ok(h2 is None, 'پس از SIGTERM سرور تمیز بسته شد')
        # اگر هنوز زنده بود (رقابت زمانی) به‌صورت اضطراری خاموش کن
        if h2 is not None:
            subprocess.run(['kill', '-KILL', str(lock.get('pid'))], stdout=subprocess.DEVNULL,
                           stderr=subprocess.DEVNULL)
            time.sleep(1)

    # ۷) نیت‌فایل مصرف شده
    ok(not (folder / 'Data' / 'settings' / 'local-restart.json').exists(),
       'نیت‌فایل (local-restart.json) مصرف/حذف شد')

    print()
    print(f'نتیجه: {len(passed)} PASS / {len(failed)} FAIL')
    return 1 if failed else 0


if __name__ == '__main__':
    sys.exit(main())
