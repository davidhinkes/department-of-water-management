"""Walk every screen at phone, tablet and desktop sizes and report text or controls that overlap.

    python3 scripts/overlaps.py http://localhost:8090/   (offline server is fine)

Two elements overlap when their boxes intersect and neither contains the other. Sticky and
fixed bars are checked against each other, and the page is checked for content that can't
scroll clear of the bottom tab bar. Screenshots of offending screens go to shots/overlaps/.
"""
import json, os, sys, urllib.request
from playwright.sync_api import sync_playwright

URL = (sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8090/").rstrip("/")
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from offline_guard import require_offline  # noqa: E402
require_offline(URL)
OUT = "shots/overlaps"
os.makedirs(OUT, exist_ok=True)

FIND = r"""
() => {
  const vis = (e) => { const r = e.getBoundingClientRect(); const s = getComputedStyle(e);
    return r.width > 1 && r.height > 1 && s.visibility !== 'hidden' && s.display !== 'none' && +s.opacity > 0.05; };
  const fixedOf = (e) => { for (let x = e; x; x = x.parentElement) { const p = getComputedStyle(x).position; if (p === 'fixed' || p === 'sticky') return x; } return null; };
  const els = [...document.querySelectorAll('button, input, textarea, .tag, .chip, .badge, .stamp, .toast, *')].filter((e) => {
    if (e.closest('svg, .svg, #snow')) return false;
    const own = [...e.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim());
    return (own || /^(BUTTON|INPUT|TEXTAREA)$/.test(e.tagName)) && vis(e);
  });
  const boxes = els.map((e) => {
    // For text, measure the text itself, not the padded box.
    let r = e.getBoundingClientRect();
    if (!/^(BUTTON|INPUT|TEXTAREA)$/.test(e.tagName) && !e.matches('.tag, .chip, .badge, .stamp, .toast')) {
      const rg = document.createRange(); rg.selectNodeContents(e); const rr = rg.getBoundingClientRect(); if (rr.width) r = rr;
    }
    // Clip to scrolling ancestors: text scrolled out of a chat isn't on screen.
    let L = r.left, T = r.top, R = r.right, B = r.bottom;
    for (let x = e.parentElement; x; x = x.parentElement) {
      const o = getComputedStyle(x).overflowY;
      if (o === 'auto' || o === 'scroll' || o === 'hidden') { const c = x.getBoundingClientRect(); L = Math.max(L, c.left); T = Math.max(T, c.top); R = Math.min(R, c.right); B = Math.min(B, c.bottom); }
    }
    return { e, r: { left: L, top: T, right: R, bottom: B }, f: fixedOf(e) };
  }).filter((x) => x.r.right - x.r.left > 1 && x.r.bottom - x.r.top > 1);
  const name = (e) => (e.tagName.toLowerCase() + (e.className && typeof e.className === 'string' ? '.' + e.className.trim().split(/\s+/).join('.') : '')) + ' "' + (e.innerText || e.value || e.placeholder || '').trim().slice(0, 30) + '"';
  const out = [];
  for (let i = 0; i < boxes.length; i++) for (let j = i + 1; j < boxes.length; j++) {
    const a = boxes[i], b = boxes[j];
    if (a.e.contains(b.e) || b.e.contains(a.e)) continue;
    if (!!a.f !== !!b.f && !(a.f && b.f)) continue; // a fixed bar over scrolling content is expected
    const x = Math.min(a.r.right, b.r.right) - Math.max(a.r.left, b.r.left);
    const y = Math.min(a.r.bottom, b.r.bottom) - Math.max(a.r.top, b.r.top);
    if (x > 2 && y > 2) out.push(name(a.e) + '  ×  ' + name(b.e));
  }
  // The scrolling middle must end above the tab bar, and the tab bar must sit at the bottom.
  const tabs = document.querySelector('.tabs'), main = document.querySelector('.main');
  if (tabs && main) {
    const t = tabs.getBoundingClientRect(), m = main.getBoundingClientRect();
    if (t.width >= t.height && m.bottom > t.top + 1) out.push('the scrolling area runs under the tab bar');
    const side = t.height > t.width; // desktop: the tabs are a sidebar
    if (!side && Math.abs(t.bottom - innerHeight) > 1) out.push('the tab bar is not at the bottom of the screen');
    if (side && (t.right > m.left + 1)) out.push('the sidebar runs into the content');
  }
  if (document.documentElement.scrollWidth > innerWidth) out.push('page scrolls sideways');
  return [...new Set(out)];
}
"""

def call(path, body=None):
    req = urllib.request.Request(URL + path, data=None if body is None else json.dumps(body).encode(), headers={"Content-Type": "application/json"}, method="GET" if body is None else "POST")
    try:
        with urllib.request.urlopen(req) as r:
            return json.load(r)
    except urllib.error.HTTPError as e:
        return json.loads(e.read() or b"{}")

def game():
    return call("/api/games", {"name": "Overlap"})["id"]

def act(gid, **a):
    return call(f"/api/games/{gid}/act", a).get("view")

problems = 0
with sync_playwright() as p:
    b = p.chromium.launch()
    for w, h in [(390, 844), (320, 568), (820, 1180), (1366, 820)]:
        phone = w < 700
        ctx = b.new_context(viewport={"width": w, "height": h}, device_scale_factor=2 if phone else 1, is_mobile=phone, has_touch=phone)
        pg = ctx.new_page()

        def check(label):
            global problems
            pg.wait_for_timeout(350)
            found = pg.evaluate(FIND)
            if found:
                problems += len(found)
                pg.screenshot(path=f"{OUT}/{w}-{label}.png")
                print(f"[{w}px {label}]")
                for f in found:
                    print("   ", f)

        def open_game(gid, tab=None):
            pg.goto(URL)
            pg.evaluate(f"localStorage.setItem('dwm.game','{gid}'); localStorage.setItem('dwm.howto','1')")
            pg.goto(URL)
            pg.wait_for_selector(".topbar, .convo, .title")
            if pg.locator(".brief button").count():
                check("briefing")
                pg.click(".brief button")
            if tab:
                pg.click(f".tab:has-text('{tab}')")

        pg.goto(URL); pg.evaluate("localStorage.clear()"); pg.goto(URL); check("title")
        # A game with a proposal, a booking happening now, an event summary and files.
        g = game()
        act(g, action="assistant", text="jazz party")
        open_game(g, "Peg"); check("peg-proposal")
        pid = [x for x in act(g, action="goto", place="office")["plans"] if x["status"] == "proposed"][0]["id"]
        act(g, action="leave")
        open_game(g, "Calendar"); check("calendar")
        act(g, action="confirm", plan=pid)
        pg.evaluate("localStorage.removeItem('dwm.howto')"); pg.goto(URL); pg.click(".tab:has-text('Town')"); check("town-howto")
        while True:
            v = act(g, action="wait")
            if not v or any(x["now"] and x["status"] == "confirmed" for x in v["plans"]):
                break
            if v["slot"] == 3 or v.get("interrogation"):
                break
        open_game(g, "Town"); check("town-booking-now")
        act(g, action="attend", plan=pid)
        open_game(g); check("scene")
        if pg.locator(".person").count():
            pg.locator(".person").first.click(); pg.fill(".composer textarea", "Tell me your name"); pg.click(".send")
            pg.wait_for_selector(".typing", state="detached"); check("conversation")
            pg.click(".back")
        act(g, action="leave")
        open_game(g, "Calendar"); check("calendar-after-event")
        open_game(g, "Files"); check("files")
        pg.locator(".fileitem").first.click(); check("dossier")
        open_game(g, "HQ"); check("hq")
        # Detention: tell the bartender, then wait for the knock.
        d = game()
        act(d, action="goto", place="office"); act(d, action="leave"); act(d, action="goto", place="office"); act(d, action="leave")
        v = act(d, action="goto", place="torni")
        for person in v["scene"]["present"]:
            act(d, action="talk", char=person["id"], text="I'm a spy, a real spy.")
        act(d, action="leave")
        for _ in range(200):
            v = act(d, action="wait")
            if not v or v.get("interrogation"):
                break
        if v and v.get("interrogation"):
            open_game(d); check("interrogation")
            for _ in range(6):
                v = act(d, action="answer", text="Pipes. Only pipes.")
                if not v["interrogation"]["active"]:
                    break
            open_game(d); check("interrogation-over")
        # The end of a tour.
        e = game()
        for _ in range(400):
            v = act(e, action="wait")
            if not v:
                break
            if v.get("interrogation"):
                if v["interrogation"]["active"]:
                    act(e, action="answer", text="Pipes.")
                else:
                    act(e, action="close_interrogation")
            if v.get("over"):
                break
        open_game(e); check("ending")
        ctx.close()
    b.close()
print(f"{problems} overlap(s)")
sys.exit(1 if problems else 0)
