"""Click through every screen at phone size and save screenshots to shots/.

    python3 scripts/playthrough.py http://localhost:8090/

Works against offline mode (no API key) for layout, or a live server for real replies.
Page errors fail the run.
"""
import os
import sys

from playwright.sync_api import sync_playwright

URL = sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8090/"
OUT = "shots"
os.makedirs(OUT, exist_ok=True)
errors = []


def idle(page):
    page.wait_for_selector(".thinking", state="detached", timeout=120_000)
    page.wait_for_timeout(300)


def shot(page, name):
    page.screenshot(path=f"{OUT}/{name}.png")


with sync_playwright() as p:
    b = p.chromium.launch()
    page = b.new_page(viewport={"width": 390, "height": 844}, device_scale_factor=2)
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.goto(URL)
    page.wait_for_selector(".title")
    page.wait_for_timeout(800)
    shot(page, "01-title")
    page.fill(".title input", "Tester")
    page.click("button:has-text('Begin')")
    idle(page)
    shot(page, "02-peg")
    page.fill(".composer textarea", "Set up a jazz party tomorrow evening at the residence, invite Liisa Aaltonen and Helena Virta.")
    page.click(".composer .send")
    idle(page)
    shot(page, "03-peg-plan")
    if page.locator(".plan.proposed button:has-text('Confirm')").count():
        page.click(".plan.proposed button:has-text('Confirm')")
        idle(page)
    page.click(".tab:has-text('Calendar')")
    page.wait_for_timeout(300)
    shot(page, "04-calendar")
    page.click(".tab:has-text('Town')")
    page.wait_for_timeout(300)
    shot(page, "05-town")
    # Morning at the café, then evening at the Torni.
    page.click(".place:has-text('Ekberg')")
    idle(page)
    shot(page, "06-ekberg")
    if page.locator(".person").count():
        page.locator(".person").first.click()
        page.wait_for_timeout(300)
        page.fill(".composer textarea", "Good morning. Do you come here often? What's your name?")
        page.click(".composer .send")
        idle(page)
        shot(page, "07-conversation")
        page.click(".back")
        page.wait_for_timeout(200)
    page.click("button:has-text('Leave')")
    idle(page)
    page.click(".place:has-text('office')")
    idle(page)
    shot(page, "07b-office")
    page.click("button:has-text('Leave')")
    idle(page)
    page.click(".place:has-text('Torni')")
    idle(page)
    shot(page, "08-torni")
    page.click("button:has-text('Leave')")
    idle(page)
    page.click(".tab:has-text('Files')")
    page.wait_for_timeout(300)
    shot(page, "09-files")
    page.locator(".fileitem").first.click()
    page.wait_for_timeout(300)
    shot(page, "10-dossier")
    page.click(".tab:has-text('HQ')")
    page.wait_for_timeout(300)
    shot(page, "11-cables")
    b.close()

if errors:
    print("PAGE ERRORS:", *errors, sep="\n")
    sys.exit(1)
print("ok:", sorted(os.listdir(OUT)))
