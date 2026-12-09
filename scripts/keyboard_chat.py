"""Chat by keyboard only: type, Enter, keep typing. The message box must keep focus.

    python3 scripts/keyboard_chat.py http://localhost:8090/   (offline server)
"""
import os
import sys

from playwright.sync_api import sync_playwright

URL = sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8090/"
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from offline_guard import require_offline  # noqa: E402

require_offline(URL)
fail = []


def focused(pg):
    return pg.evaluate("document.activeElement && document.activeElement.tagName === 'TEXTAREA'")


def chat(pg, where, n=3):
    # The tabs (the sidebar on a computer) stay visible in a chat, and the column keeps its
    # width once lines arrive (issue #2).
    if not pg.locator(".tabs").is_visible():
        fail.append(f"{where}: the tabs disappeared")
    width = pg.locator(".composer").bounding_box()["width"]
    pg.locator(".composer textarea").click()
    for i in range(n):
        pg.keyboard.type(f"Line {i} to {where}, typed without touching the mouse.")
        pg.keyboard.press("Enter")
        pg.wait_for_selector(".typing", state="detached", timeout=60_000)
        pg.wait_for_timeout(150)
        if not focused(pg):
            fail.append(f"{where}: message box lost focus after line {i}")
            pg.locator(".composer textarea").click()
    # Typing while a reply is on its way is kept, then sent with Enter.
    pg.keyboard.type("Typed while waiting")
    pg.keyboard.press("Enter")
    pg.keyboard.type(" and more")
    pg.wait_for_selector(".typing", state="detached", timeout=60_000)
    if pg.locator(".composer textarea").input_value() != " and more":
        fail.append(f"{where}: text typed while waiting was lost")
    if abs(pg.locator(".composer").bounding_box()["width"] - width) > 2:
        fail.append(f"{where}: the chat column changed width after lines arrived")
    mine = pg.locator(".line.mine").count()
    if mine < n + 1:
        fail.append(f"{where}: expected {n + 1} of your lines, saw {mine}")


with sync_playwright() as p:
    for vp, mobile in [({"width": 1366, "height": 820}, False), ({"width": 390, "height": 844}, True)]:
        b = p.chromium.launch()
        pg = b.new_page(viewport=vp, is_mobile=mobile, has_touch=mobile)
        pg.on("pageerror", lambda e: fail.append(str(e)))
        pg.goto(URL)
        pg.evaluate("localStorage.clear(); localStorage.setItem('dwm.howto','1')")
        pg.goto(URL)
        pg.click("button:has-text('Begin')")
        pg.wait_for_timeout(800)
        pg.click(".tab:has-text('Peg')")
        chat(pg, f"Peg ({vp['width']}px)")
        pg.click(".tab:has-text('Town')")
        pg.click(".place:has-text('Ekberg')")
        pg.wait_for_timeout(800)
        if pg.locator(".person").count():
            pg.locator(".person").first.click()
            pg.wait_for_timeout(300)
            chat(pg, f"a person ({vp['width']}px)")
        b.close()

if fail:
    print("FAIL", *fail, sep="\n  ")
    sys.exit(1)
print("ok: the message box keeps focus")
