import "./style.css";
import { portrait, Look } from "./portrait";
import { skyline, placeArt } from "./art";
import { startSnow } from "./snow";

// ---------- types (mirror server/game/view.go) ----------

type Line = { speaker: string; text: string; day: number; slot: number };
type PersonRef = { id: string; label: string; look: Look };
type Plan = {
  id: string; kind: string; title: string; day: number; slot: number; venue: string; invitees?: string[];
  size: string; discreet: boolean; illicit: boolean; tags?: string[]; cost: number; status: string;
  host?: string; assessment?: string; when: string; now: boolean; attendee_names?: string[];
  talked_names?: string[]; learned_texts?: string[]; op?: string; target_name?: string; result?: string; place?: string;
};
type Person = {
  id: string; label: string; look: Look; name?: string; descriptor: string; role?: string; file?: string[];
  learned?: string[]; details?: string[]; notes?: string[]; asset: boolean; met: boolean; lines: Line[]; mood?: string;
  encounters: { when: string; where?: string; lines: number; name?: boolean; learned?: string[]; asides?: string[] }[];
  dead?: boolean; died?: string; leverage?: boolean; habits?: string[];
};

const OPS: Record<string, string> = { dirt: "Dirt", leverage: "Leverage", tail: "Tail", smear: "Smear", wet: "Wet work", other: "Operation" };
type View = {
  name: string; day: number; slot: number; when: string; date: string; week: number; weeks: number;
  budget: number; staff: number; places: { id: string; name: string; open: boolean; hours: string; found?: boolean }[];
  scene?: { kind: string; name: string; desc: string; present: PersonRef[] };
  assistant: Line[]; plans: Plan[]; people: Person[]; cables: { when: string; text: string }[];
  requirements: { id: string; title: string; detail: string; got: number; of: number }[];
  interrogation?: { lines: Line[]; answers: number; active: boolean; outcome?: string };
  over: boolean; end?: { reason: string; grade: string; score: number; lines: string[]; missed?: string[] };
  notices?: string[]; watched: boolean; start: string; review: string; days_left: number; questions: number;
  briefing?: { day: number; date: string; today: string[]; cables: string[]; signs: string[] }; sign?: string;
};

const SLOTS = ["Morning", "Afternoon", "Evening", "Night"];
const app = document.getElementById("app")!;
let gameId = localStorage.getItem("dwm.game") || "";
let view: View | null = null;
let tab: "town" | "desk" | "calendar" | "files" | "hq" = "town";
let pending: { where: "talk" | "peg" | "answer"; text: string } | null = null; // a line on its way
let drafts: Record<string, string> = {}; // unsent text per composer, kept across renders and errors
let lastNotices: { who: string; items: string[] } | null = null;
let calView: "mine" | "invites" = "mine";
// Screens draw into `root`. Normally that's #app; for chat updates render builds off-screen and
// swaps in only the parts that changed, so the message box keeps focus and the keyboard.
let root: HTMLElement;
let lastScreen = "";
let whereError = "";
const composers: Record<string, HTMLTextAreaElement> = {};
let talkingTo = ""; // handle of the person in the open conversation
let openFile = "";
let busy = false;

// ---------- api ----------

async function api(path: string, body?: unknown): Promise<any> {
  const code = localStorage.getItem("dwm.code") || "";
  const r = await fetch(path, {
    method: body === undefined ? "GET" : "POST",
    headers: { "Content-Type": "application/json", ...(code ? { "X-Access-Code": code } : {}) },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const j = await r.json().catch(() => ({}));
  if (r.status === 401) {
    const c = prompt("Access code:");
    if (c) {
      localStorage.setItem("dwm.code", c);
      return api(path, body);
    }
  }
  if (!r.ok) throw new Error(j.error || `Error ${r.status}`);
  return j;
}

// act sends one action. Chat actions show the line at once with a typing indicator; other
// actions show a short "working" overlay. On failure the typed text stays in its box.
async function act(a: Record<string, string>, thinking = "", draftKey = "") {
  if (busy) return;
  busy = true;
  const chat = a.action === "talk" ? "talk" : a.action === "assistant" ? "peg" : a.action === "answer" ? "answer" : null;
  // A sent line leaves its box at once; it comes back only if sending fails.
  const sent = draftKey ? drafts[draftKey] : undefined;
  if (draftKey) {
    delete drafts[draftKey];
    if (composers[draftKey]) composers[draftKey].value = "";
  }
  if (chat) {
    pending = { where: chat, text: a.text };
    render();
  } else if (thinking) showThinking(thinking);
  try {
    const j = await api(`/api/games/${gameId}/act`, a);
    view = j.view;
    const notes = view?.notices || [];
    lastNotices = a.action === "talk" && notes.length ? { who: a.char, items: notes } : null;
    pending = null;
    render();
    if (a.action !== "talk") for (const n of notes) toast(n);
  } catch (e) {
    pending = null;
    // A refused destination is cleared, not put back (#4); a chat line is put back to resend.
    if (draftKey && draftKey !== "where" && sent !== undefined && !drafts[draftKey]) {
      drafts[draftKey] = sent;
      if (composers[draftKey] && !composers[draftKey].value) composers[draftKey].value = sent;
    }
    // A refused destination is explained under the box, not in a toast over it (#16).
    if (draftKey === "where") whereError = `“${sent}”: ${(e as Error).message}`;
    else toast((e as Error).message, true);
    render();
  } finally {
    busy = false;
    hideThinking();
  }
}

// ---------- helpers ----------

function h<K extends keyof HTMLElementTagNameMap>(tag: K, attrs: Record<string, any> = {}, ...kids: (Node | string | null | false | undefined)[]): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v === undefined || v === null || v === false) continue;
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "html") el.innerHTML = v; // only for our own SVG
    else el.setAttribute(k, String(v));
  }
  for (const c of kids) if (c !== null && c !== undefined && c !== false) el.append(c);
  return el;
}

function svg(markup: string): HTMLElement {
  return h("span", { class: "svg", html: markup });
}

function toast(msg: string, bad = false) {
  const t = h("div", { class: "toast" + (bad ? " bad" : "") }, msg);
  document.body.append(t);
  setTimeout(() => t.classList.add("out"), 3200);
  setTimeout(() => t.remove(), 3800);
}

let thinkingEl: HTMLElement | null = null;
function showThinking(text: string) {
  thinkingEl = h("div", { class: "thinking" }, h("span", { class: "dots" }), text);
  document.body.append(thinkingEl);
}
function hideThinking() {
  thinkingEl?.remove();
  thinkingEl = null;
}

function composer(key: string, placeholder: string, send: (text: string) => void): HTMLElement {
  const ta = h("textarea", { rows: 2, placeholder, enterkeyhint: "send" }) as HTMLTextAreaElement;
  ta.value = drafts[key] || "";
  composers[key] = ta;
  ta.addEventListener("input", () => (drafts[key] = ta.value));
  // While a reply is on its way you can keep typing; Enter waits until it arrives.
  const go = () => {
    const v = ta.value.trim();
    if (!v || busy) return;
    send(v);
  };
  ta.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      go();
    }
  });
  return h("div", { class: "composer", "data-key": key }, ta, h("button", { class: "send", onclick: go, "aria-label": "Send" }, "Say"));
}

function scrollDown(el: HTMLElement) {
  requestAnimationFrame(() => (el.scrollTop = el.scrollHeight));
}

// ---------- screens ----------

// Which chat screen is showing, if any: its message box's key.
function screenKey(): string {
  if (!view) return "";
  if (view.interrogation) return view.interrogation.active ? "answer" : "";
  if (view.over) return "";
  if (talkingTo && view.scene?.present?.some((p) => p.id === talkingTo)) return "talk:" + talkingTo;
  return tab === "desk" ? "peg" : "";
}

function render() {
  const key = screenKey();
  const live = key && key === lastScreen ? app.querySelector<HTMLElement>(`.composer[data-key="${key}"]`) : null;
  if (live) {
    // Same chat screen: rebuild off-screen and swap in everything except the message box.
    const keepBox = composers[key];
    const tmp = document.createElement("div");
    root = tmp;
    draw();
    root = app;
    composers[key] = keepBox;
    for (const sel of [".topbar", ".tabs", ".convo-head", ".desk-head", ".transcript"]) {
      const old = app.querySelector(sel), fresh = tmp.querySelector(sel);
      if (old && fresh) old.replaceWith(fresh);
    }
    const tr = app.querySelector<HTMLElement>(".transcript");
    if (tr) scrollDown(tr);
    return;
  }
  // Keep the scroll position when re-rendering the same tab, so actions don't jump to the top.
  const oldMain = app.querySelector(".main");
  const keep = oldMain && oldMain.getAttribute("data-tab") === tab ? oldMain.scrollTop : 0;
  app.replaceChildren();
  root = app;
  draw();
  lastScreen = key;
  const main = app.querySelector<HTMLElement>(".main");
  if (main && keep && tab !== "desk") main.scrollTop = keep;
  // On a computer, opening a chat puts the cursor in the box right away.
  if (key && matchMedia("(hover: hover)").matches) composers[key]?.focus({ preventScroll: true });
}

function draw() {
  // Game screens are one fixed-height column: top bar, scrolling middle, tab bar. Nothing floats.
  if (root === app) app.classList.toggle("game", !!view && !view.over && !view.interrogation);
  if (!view) return title();
  if (view.interrogation) return interrogation(view);
  if (view.over) return ending(view);
  // A conversation is a game screen like any other: the top bar and tabs (the sidebar on a
  // computer) stay put around it (#2).
  const talking = !!(talkingTo && view.scene?.present?.some((p) => p.id === talkingTo));
  if (!talking) talkingTo = "";

  maybeBriefing(view);
  root.append(topbar(view));
  const main = h("main", { class: "main", "data-tab": talking ? "talk" : tab });
  root.append(main);
  if (talking) conversation(view, main);
  else ({ town, desk, calendar, files, hq } as Record<string, (v: View, m: HTMLElement) => void>)[tab](view, main);
  root.append(tabs(view));
}

function title() {
  const input = h("input", { placeholder: "Your surname (optional)", maxlength: 40 }) as HTMLInputElement;
  const start = async () => {
    showThinking("Arranging your posting…");
    try {
      const j = await api("/api/games", { name: input.value });
      gameId = j.id;
      localStorage.setItem("dwm.game", gameId);
      view = j.view;
      tab = "desk";
      render();
    } catch (e) {
      toast((e as Error).message, true);
    } finally {
      hideThinking();
    }
  };
  root.append(
    h("div", { class: "title" },
      h("div", { class: "stamp" }, "Helsinki · 1977"),
      h("div", { class: "rating" }, "For adults: drink, smoke, vice and bad decisions"),
      h("h1", {}, h("span", { class: "dept" }, "Department of"), h("span", { class: "water" }, "Water Management")),
      h("p", { class: "lede" }, "You are the American attaché for water management, here to study Finnish pipes, runoff and lakes. You know nothing about any of it. You are, in fact, with the CIA."),
      h("div", { class: "title-actions" },
        gameId ? h("button", { class: "primary", onclick: () => load() }, "Continue your tour") : null,
        input,
        h("button", { class: gameId ? "ghost" : "primary", onclick: () => { if (!gameId || confirm("Start a new tour? Your current one stays saved on this device only until you replace it.")) start(); } }, gameId ? "Begin a new tour" : "Begin your tour"),
      ),
      svg(skyline()),
    ),
  );
}

async function load() {
  showThinking("Opening the file…");
  try {
    const j = await api(`/api/games/${gameId}`);
    view = j.view;
    render();
  } catch (e) {
    toast((e as Error).message, true);
    gameId = "";
    localStorage.removeItem("dwm.game");
    render();
  } finally {
    hideThinking();
  }
}

// The morning briefing opens once per game day, when there's something to report.
function maybeBriefing(v: View) {
  const b = v.briefing;
  const key = "dwm.brief." + gameId;
  if (!b || localStorage.getItem(key) === String(b.day) || document.querySelector(".brief")) return;
  if (!b.today.length && !b.cables.length && !b.signs.length) return;
  localStorage.setItem(key, String(b.day));
  const sec = (title: string, items: string[], cls = "") => items.length ? h("div", { class: "brief-sec " + cls }, h("h4", {}, title), ...items.map((t) => h("p", {}, t))) : null;
  const sheet = h("div", { class: "brief" },
    h("div", { class: "brief-card" },
      h("div", { class: "kicker" }, "Morning briefing"),
      h("div", { class: "card-title" }, b.date),
      sec("Today", b.today),
      sec("Cables", b.cables, "typed"),
      sec("Something's off", b.signs, "warn"),
      h("button", { class: "primary wide", onclick: () => sheet.remove() }, "Coffee, then work")));
  document.body.append(sheet);
}

function topbar(v: View) {
  const dots = h("span", { class: "dots-day", "aria-label": `${SLOTS[v.slot]}, part ${v.slot + 1} of 4` }, ...SLOTS.map((_, i) => h("i", { class: i < v.slot ? "gone" : i === v.slot ? "now" : "" })));
  return h("header", { class: "topbar" },
    h("div", { class: "when" }, h("div", { class: "date" }, v.date), h("div", { class: "slot slot" + v.slot }, dots, SLOTS[v.slot], h("span", { class: "week" }, ` · week ${v.week} of ${v.weeks}`))),
    h("div", { class: "purse" }, h("div", {}, "$" + v.budget.toLocaleString()), h("div", { class: "staff" }, `${v.staff} staff`)),
  );
}

function tabs(v: View) {
  const pending = v.plans.filter((p) => p.now && (p.status === "confirmed" || p.status === "invited")).length;
  // The calendar badge counts invitations waiting for your answer, never Peg's unconfirmed
  // proposals: nothing is booked until you confirm (#15).
  const awaiting = v.plans.filter((p) => p.status === "invited").length;
  const item = (id: typeof tab, label: string, badge = 0) =>
    h("button", { class: "tab" + (tab === id ? " on" : ""), onclick: () => { tab = id; openFile = ""; talkingTo = ""; render(); } }, label, badge ? h("span", { class: "badge" }, String(badge)) : null);
  return h("nav", { class: "tabs" }, item("town", v.scene ? "Scene" : "Town", pending), item("desk", "Peg"), item("calendar", "Calendar", awaiting), item("files", "Files"), item("hq", "HQ"));
}

// --- town / scene ---

function town(v: View, m: HTMLElement) {
  if (v.scene) return scene(v, m);
  if (!localStorage.getItem("dwm.howto")) {
    m.append(h("div", { class: "howto" },
      h("div", { class: "kicker" }, "How a day works"),
      h("p", {}, "Each day has four parts. Going somewhere uses up the part you're in; talking while you're there is free. Leave when you're done and the clock moves on."),
      h("p", {}, "Ask Peg to set up events and meetings. Other people's invitations appear on the calendar, and show up here when it's time to go."),
      h("button", { class: "ghost small", onclick: () => { localStorage.setItem("dwm.howto", "1"); render(); } }, "Got it")));
  }
  m.append(h("h2", { class: "section" }, v.slot === 3 ? "Where to, tonight?" : `Where to, this ${SLOTS[v.slot].toLowerCase()}?`));
  const now = v.plans.filter((p) => p.now && p.kind !== "operation" && (p.status === "confirmed" || p.status === "accepted"));
  const openNow = v.plans.filter((p) => p.now && p.status === "invited");
  const booked = now.find((p) => p.status === "confirmed");
  const goPlace = (id: string) => {
    if (booked && !confirm(`You have "${booked.title}" right now. Skip it?`)) return;
    act({ action: "goto", place: id }, "On your way…");
  };
  for (const p of now) {
    m.append(h("button", { class: "card event-now", onclick: () => act({ action: "attend", plan: p.id }, "On your way…") },
      h("div", { class: "kicker" }, p.kind === "invitation" ? `Invitation · ${p.host}` : p.kind === "meeting" ? "Your meeting" : "Your event"),
      h("div", { class: "card-title" }, p.title),
      h("div", { class: "card-body" }, p.venue),
      p.assessment ? h("div", { class: "assess" + (/front|KGB/.test(p.assessment) ? " warn" : "") }, p.assessment) : null,
      h("div", { class: "row go-row" }, h("span", { class: "go" }, "Go now →"))));
  }
  for (const p of openNow) {
    m.append(h("button", { class: "card event-now open-invite", onclick: () => act({ action: "attend", plan: p.id }, "On your way…") },
      h("div", { class: "kicker" }, `Happening now · ${p.host}`),
      h("div", { class: "card-title" }, p.title),
      p.assessment ? h("div", { class: "assess" + (/front|KGB/.test(p.assessment) ? " warn" : "") }, p.assessment) : null,
      h("div", { class: "row go-row" }, h("span", { class: "go" }, "Turn up uninvited →"))));
  }
  const grid = h("div", { class: "places" });
  for (const p of v.places.filter((p) => !p.found)) {
    grid.append(h("button", { class: "place" + (p.open ? "" : " closed"), disabled: !p.open, onclick: () => goPlace(p.id) },
      svg(placeArt(p.id, v.slot)), h("span", { class: "pname" }, p.name, h("small", {}, p.open ? p.hours : "Closed now"))));
  }
  m.append(grid);
  const found = v.places.filter((p) => p.found);
  if (found.length) {
    m.append(h("h3", { class: "dayhead" }, "Places you've found"));
    m.append(h("div", { class: "foundlist" }, ...found.map((p) =>
      h("button", { class: "found" + (p.open ? "" : " closed"), disabled: !p.open, onclick: () => goPlace(p.id) },
        h("span", { class: "pname" }, p.name, h("small", {}, p.open ? p.hours : "Closed now"))))));
  }
  const where = h("input", { placeholder: "A sauna, a market, a church…", maxlength: 120, enterkeyhint: "go" }) as HTMLInputElement;
  where.value = drafts["where"] || "";
  where.addEventListener("input", () => {
    drafts["where"] = where.value;
    if (whereError) { whereError = ""; app.querySelector(".where-error")?.remove(); }
  });
  const goWhere = () => {
    const t = where.value.trim();
    if (!t || busy) return;
    if (booked && !confirm(`You have "${booked.title}" right now. Skip it?`)) return;
    act({ action: "goto_somewhere", text: t }, "Finding your way…", "where");
  };
  where.addEventListener("keydown", (e) => { if (e.key === "Enter") goWhere(); });
  m.append(h("div", { class: "elsewhere" },
    h("div", { class: "kicker" }, "Somewhere else"),
    h("p", { class: "hint" }, "Name anywhere in Helsinki you could walk into. It goes on your map."),
    h("div", { class: "row" }, where, h("button", { class: "primary", onclick: goWhere }, "Go")),
    whereError ? h("p", { class: "where-error", role: "alert" }, whereError) : null));
  if (v.slot === 3) m.append(h("button", { class: "ghost wide", onclick: () => { if (!booked || confirm(`You have "${booked.title}" right now. Skip it?`)) act({ action: "wait" }); } }, "Go home to bed · on to tomorrow morning"));
  else m.append(h("p", { class: "hint" }, "Want a quiet one? Your office counts: paperwork, and sometimes a visitor."));
  if (v.sign) m.append(h("p", { class: "sign" }, v.sign));
}

function scene(v: View, m: HTMLElement) {
  const s = v.scene!;
  s.present = s.present || [];
  m.append(h("div", { class: "scene-head" }, h("div", { class: "kicker" }, s.kind === "place" ? SLOTS[v.slot] : s.kind === "meeting" ? "Meeting" : "Event"), h("h2", {}, s.name), h("p", { class: "desc" }, s.desc)));
  if (!s.present.length) m.append(h("p", { class: "empty" }, "Nobody here you'd want to talk to."));
  const grid = h("div", { class: "people" });
  for (const p of s.present) {
    const known = v.people.find((x) => x.id === p.id);
    grid.append(h("button", { class: "person", onclick: () => { talkingTo = p.id; render(); } },
      svg(portrait(p.look, 84, p.label)),
      h("span", { class: "plabel" }, p.label),
      known?.asset ? h("span", { class: "tag asset" }, "asset") : null));
  }
  m.append(grid);
  m.append(h("button", { class: "ghost wide", onclick: () => act({ action: "leave" }, "Collecting your coat…") }, `Leave · on to ${nextSlot(v)}`));
}

function nextSlot(v: View) {
  return v.slot === 3 ? "tomorrow morning" : SLOTS[v.slot + 1].toLowerCase();
}

function lineView(l: Line, them: string) {
  const mine = l.speaker === "you";
  return h("div", { class: "line " + (mine ? "mine" : "theirs") }, h("div", { class: "who" }, mine ? "You" : them), h("div", { class: "text" }, l.text));
}

function typing(text: string, who: string) {
  return [h("div", { class: "line mine" }, h("div", { class: "who" }, "You"), h("div", { class: "text" }, text)),
    h("div", { class: "line theirs" }, h("div", { class: "who" }, who), h("div", { class: "text typing" }, h("i"), h("i"), h("i")))];
}

function transcriptEl(lines: Line[], them: string) {
  const box = h("div", { class: "transcript" });
  let last = "";
  for (const l of lines) {
    const k = `${l.day}|${l.slot}`;
    if (k !== last) {
      box.append(h("div", { class: "sep" }, dayLabel(l.day, l.slot)));
      last = k;
    }
    box.append(l.speaker === "aside" ? h("p", { class: "aside" }, l.text) : lineView(l, them));
  }
  return box;
}

function dayLabel(day: number, slot: number) {
  const d = new Date((view?.start || "1977-01-03") + "T00:00:00Z");
  d.setUTCDate(d.getUTCDate() + day);
  return d.toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: "short", timeZone: "UTC" }) + " · " + SLOTS[slot].toLowerCase();
}

function conversation(v: View, m: HTMLElement) {
  m.classList.add("chat");
  const ref = v.scene!.present.find((p) => p.id === talkingTo)!;
  const person = v.people.find((p) => p.id === talkingTo);
  const lines = person?.lines || [];
  const box = transcriptEl(lines, ref.label);
  if (!lines.length && !pending) box.append(h("p", { class: "empty" }, "You haven't spoken before."));
  if (lastNotices?.who === talkingTo) box.append(h("div", { class: "notices" }, ...lastNotices.items.map((n) => h("span", { class: "notice" }, n))));
  if (pending?.where === "talk") box.append(...typing(pending.text, ref.label));
  // A meeting they've offered waits here for you to confirm or skip (#23).
  for (const p of v.plans.filter((p) => p.status === "proposed" && p.kind === "meeting" && p.place && p.invitees?.includes(talkingTo)))
    box.append(h("div", { class: "offer" }, h("div", { class: "kicker" }, "They suggest"), planCard(p)));
  m.append(
    h("header", { class: "desk-head convo-head" },
      h("button", { class: "back", onclick: () => { talkingTo = ""; render(); }, "aria-label": "Back to the room" }, "←"),
      svg(portrait(ref.look, 56, ref.label)),
      h("div", {}, h("div", { class: "cname" }, ref.label), h("div", { class: "cwhere" }, v.scene!.name))),
    box,
    composer("talk:" + talkingTo, "Say something…", (text) => act({ action: "talk", char: talkingTo, text }, "", "talk:" + talkingTo)),
  );
  scrollDown(box);
}

// --- Peg ---

function desk(v: View, m: HTMLElement) {
  m.classList.add("chat");
  m.append(h("div", { class: "desk-head" }, h("div", { class: "peg" }, svg(portrait({ gender: "f", age: "middle", skin: "#f3d9c6", hair: "bob", hairColor: "#9a4a2a", coat: "turtleneck", coatColor: "#2d4a6b", mood: "wry", glasses: "rect" }, 56, "Peg")), h("div", {}, h("div", { class: "cname" }, "Peg Halloran"), h("div", { class: "cwhere" }, "Fixer. Books anything, asks no questions.")))));
  const box = h("div", { class: "transcript" });
  for (const l of v.assistant) box.append(h("div", { class: "line " + (l.speaker === "you" ? "mine" : "theirs") }, h("div", { class: "who" }, l.speaker === "you" ? "You" : "Peg"), h("div", { class: "text" }, l.text)));
  for (const p of v.plans.filter((p) => p.status === "proposed")) box.append(planCard(p));
  if (pending?.where === "peg") box.append(...typing(pending.text, "Peg"));
  m.append(box);
  m.append(composer("peg", "Ask Peg to set something up…", (text) => act({ action: "assistant", text }, "", "peg")));
  scrollDown(box);
}

function planCard(p: Plan) {
  const tags = [p.discreet && "discreet", p.illicit && "off the books", p.size].filter(Boolean) as string[];
  return h("div", { class: "plan " + p.status },
    h("div", { class: "kicker" }, p.kind === "operation" ? `${OPS[p.op || "other"]}${p.target_name ? " · " + p.target_name : ""}` : p.kind === "meeting" ? "Meeting" : p.kind === "invitation" ? `${p.status === "accepted" ? "You're going" : "Invitation"} · ${p.host}` : "Event"),
    h("div", { class: "card-title" }, p.title),
    h("div", { class: "card-when" }, p.when),
    h("div", { class: "card-body" }, p.venue),
    p.assessment ? h("div", { class: "assess" + (/front|KGB/.test(p.assessment) ? " warn" : "") }, p.assessment) : null,
    p.kind !== "invitation" ? h("div", { class: "chips" }, ...tags.map((t) => h("span", { class: "chip" }, t)), p.cost ? h("span", { class: "chip cost" }, "$" + p.cost) : null) : null,
    p.result ? h("div", { class: "op-result" }, p.result) : null,
    p.attendee_names?.length ? h("div", { class: "card-body small" }, "Came: " + p.attendee_names.join(", "))
      : p.status === "done" && p.kind !== "invitation" && p.kind !== "operation" ? h("div", { class: "card-body small" }, "Nobody came.") : null,
    p.talked_names?.length ? h("div", { class: "card-body small" }, "You talked to: " + p.talked_names.join(", ")) : null,
    ...(p.learned_texts || []).map((t) => h("div", { class: "learned-line" }, t)),
    p.status === "proposed" ? h("div", { class: "row" }, h("button", { class: "primary", onclick: () => act({ action: "confirm", plan: p.id }) }, "Confirm"), h("button", { class: "ghost", onclick: () => act({ action: "cancel", plan: p.id }) }, "Scrap it")) : null,
    p.status === "confirmed" && !p.now ? h("button", { class: "ghost small", onclick: () => confirm("Cancel? You get half the money back.") && act({ action: "cancel", plan: p.id }) }, "Cancel") : null,
    p.status === "invited" ? h("div", { class: "row" }, h("button", { class: "primary", onclick: () => act({ action: "rsvp_yes", plan: p.id }) }, "I'll go")) : null,
    p.status === "accepted" && !p.now ? h("button", { class: "ghost small", onclick: () => act({ action: "rsvp_no", plan: p.id }) }, "Not going after all") : null,
  );
}

// --- calendar ---

function calendar(v: View, m: HTMLElement) {
  const isUpcoming = (p: Plan) => p.day > v.day || (p.day === v.day && p.slot >= v.slot);
  const invites = v.plans.filter((p) => p.status === "invited" && isUpcoming(p));
  const seg = (id: typeof calView, label: string) => h("button", { class: "seg" + (calView === id ? " on" : ""), onclick: () => { calView = id; render(); } }, label);
  m.append(h("div", { class: "segs" }, seg("mine", "My calendar"), seg("invites", `Invitations${invites.length ? ` (${invites.length})` : ""}`)));
  if (calView === "invites") return invitations(v, m, invites);
  const upcoming = v.plans.filter((p) => ["proposed", "confirmed", "accepted"].includes(p.status) && isUpcoming(p)).sort((a, b) => a.day - b.day || a.slot - b.slot);
  if (!upcoming.length) m.append(h("p", { class: "empty" }, "Nothing on your calendar. Ask Peg to set something up, or say yes to an invitation."));
  let lastDay = -1;
  for (const p of upcoming) {
    if (p.day !== lastDay) {
      lastDay = p.day;
      const label = p.day === v.day ? "Today" : p.day === v.day + 1 ? "Tomorrow" : p.when.split(",")[0];
      m.append(h("h3", { class: "dayhead" }, label));
    }
    m.append(planCard(p));
  }
  const past = v.plans.filter((p) => ["done", "missed"].includes(p.status) || (p.status === "lapsed" && p.kind !== "invitation")).sort((a, b) => b.day - a.day || b.slot - a.slot);
  if (past.length) {
    m.append(h("h3", { class: "section small" }, "Past"));
    for (const p of past) {
      if (p.status === "done") m.append(planCard(p));
      else m.append(h("div", { class: "past" }, h("span", {}, p.title), h("span", { class: "muted" }, `${p.when} · ${{ missed: "missed", lapsed: "never confirmed" }[p.status] || p.status}`)));
    }
  }
}

function invitations(v: View, m: HTMLElement, invites: Plan[]) {
  m.append(h("p", { class: "hint" }, "Events other people are hosting. They go on your calendar only if you say you'll go, though you can still turn up on the night."));
  if (!invites.length) m.append(h("p", { class: "empty" }, "No open invitations."));
  let lastDay = -1;
  for (const p of invites.sort((a, b) => a.day - b.day || a.slot - b.slot)) {
    if (p.day !== lastDay) {
      lastDay = p.day;
      m.append(h("h3", { class: "dayhead" }, p.day === v.day ? "Today" : p.day === v.day + 1 ? "Tomorrow" : p.when.split(",")[0]));
    }
    m.append(planCard(p));
  }
}

// --- files ---

function files(v: View, m: HTMLElement) {
  const p = v.people.find((x) => x.id === openFile);
  if (p) return fileView(p, m);
  m.append(h("h2", { class: "section" }, "Files"));
  const item = (x: Person) => h("button", { class: "fileitem", onclick: () => { openFile = x.id; render(); } },
    svg(portrait(x.look, 52, x.label)),
    h("div", {}, h("div", { class: "fname" }, x.label), h("div", { class: "frole" }, x.role || (x.name ? x.descriptor : "Identity unknown")),
      x.dead ? h("span", { class: "tag dead" }, "Deceased") : x.mood ? h("span", { class: "tag mood " + x.mood.replace(/ /g, "-") }, x.mood) : null));
  const met = v.people.filter((x) => x.met), hqOnly = v.people.filter((x) => !x.met);
  if (met.length) m.append(h("h3", { class: "dayhead" }, "People you've met"), h("div", { class: "filelist" }, ...met.map(item)));
  else m.append(h("p", { class: "hint" }, "You haven't met anyone yet. Your files fill in as you do."));
  if (hqOnly.length) m.append(h("h3", { class: "dayhead" }, "HQ files, not yet met"), h("div", { class: "filelist" }, ...hqOnly.map(item)));
}

function fileView(p: Person, m: HTMLElement) {
  const noteBox = h("textarea", { rows: 2, placeholder: "Add a note to this file…" }) as HTMLTextAreaElement;
  m.append(
    h("button", { class: "back-link", onclick: () => { openFile = ""; render(); } }, "← All files"),
    h("div", { class: "dossier" },
      h("div", { class: "confidential" }, "Confidential"),
      h("div", { class: "dossier-head" }, svg(portrait(p.look, 96, p.label)), h("div", {}, h("div", { class: "fname big" }, p.name || "Name unknown"), h("div", { class: "frole" }, p.role || p.descriptor), p.mood && !p.dead ? h("span", { class: "tag mood " + p.mood.replace(/ /g, "-") }, p.mood) : null)),
      p.dead ? h("div", { class: "stamp deceased" }, `Deceased · ${p.died}`) : null,
      p.leverage && !p.dead ? h("p", { class: "typed leverage" }, "We hold compromising material on this person. Pressure will work.") : null,
      p.file?.length ? h("div", { class: "fsec" }, h("h4", {}, "HQ file"), ...p.file.map((f) => h("p", { class: "typed" }, f))) : null,
      p.habits?.length ? h("div", { class: "fsec" }, h("h4", {}, "Habits (from the tail)"), ...p.habits.map((f) => h("p", { class: "typed" }, f))) : null,
      p.learned?.length ? h("div", { class: "fsec" }, h("h4", {}, "What you've learned"), ...p.learned.map((f) => h("p", { class: "typed" }, f))) : null,
      p.details?.length ? h("div", { class: "fsec" }, h("h4", {}, "Personal details"), ...p.details.map((f) => h("p", { class: "typed" }, f))) : null,
      h("div", { class: "fsec" }, h("h4", {}, "Your notes"), ...(p.notes || []).map((n) => h("p", { class: "note" }, n)), noteBox, h("button", { class: "ghost small", onclick: () => noteBox.value.trim() && act({ action: "note", char: p.id, text: noteBox.value }) }, "Add note")),
      p.encounters?.length ? h("div", { class: "fsec" }, h("h4", {}, "Contact log"),
        ...p.encounters.map((e) => h("div", { class: "encounter" },
          h("div", { class: "enc-when" }, e.when + (e.where ? " · " + e.where : "")),
          h("div", { class: "enc-what" }, `Spoke ${e.lines === 1 ? "briefly" : `at some length (${e.lines} exchanges)`}${e.name ? "; learned their name" : ""}.`),
          ...(e.learned || []).map((t) => h("div", { class: "enc-learned" }, t)),
          ...(e.asides || []).map((t) => h("div", { class: "enc-aside" }, t))))) : null,
    ),
  );
}

// --- HQ ---

function hq(v: View, m: HTMLElement) {
  m.append(h("div", { class: "review" }, h("div", { class: "kicker" }, "Quarterly review"), h("div", { class: "card-title" }, v.review), h("div", { class: "muted small" }, `${v.days_left} days left. HQ scores what you report against these requirements, plus any assets you recruit.`)));
  m.append(h("h2", { class: "section" }, "Requirements from Langley"));
  for (const r of v.requirements) {
    const pct = Math.round((100 * r.got) / Math.max(1, r.of));
    m.append(h("div", { class: "req" }, h("div", { class: "req-title" }, r.title), h("div", { class: "req-detail" }, r.detail), h("div", { class: "bar" }, h("span", { style: `width:${pct}%` })), h("div", { class: "muted small" }, pct ? `${pct}% reported` : "Nothing yet")));
  }
  m.append(h("h2", { class: "section" }, "Cables"));
  for (const c of v.cables) m.append(h("div", { class: "cable" }, h("div", { class: "cable-head" }, "FROM: HQ  ·  " + c.when.toUpperCase()), h("div", {}, c.text)));
  m.append(h("button", { class: "ghost wide", onclick: () => {
    if (!confirm("Request a new posting? This tour ends here and you start over from 3 January 1977.")) return;
    localStorage.removeItem("dwm.game");
    localStorage.removeItem("dwm.howto");
    gameId = ""; view = null; tab = "town"; talkingTo = ""; openFile = ""; drafts = {}; lastNotices = null;
    render();
  } }, "Request a new posting (start over)"));
}

// --- interrogation and ending ---

function interrogation(v: View) {
  const i = v.interrogation!;
  const box = h("div", { class: "transcript" });
  for (const l of i.lines) {
    if (l.speaker === "narrator") box.append(h("p", { class: "narration" }, l.text));
    else box.append(h("div", { class: "line " + (l.speaker === "you" ? "mine" : "theirs") }, h("div", { class: "who" }, l.speaker === "you" ? "You" : "The inspector"), h("div", { class: "text" }, l.text)));
  }
  if (pending?.where === "answer") box.append(...typing(pending.text, "The inspector"));
  root.append(h("div", { class: "convo interro" },
    h("header", { class: "convo-head" }, h("div", {}, h("div", { class: "cname" }, "Ratakatu 12"), h("div", { class: "cwhere" }, i.active ? `Security Police headquarters · question ${Math.min(i.answers + 1, v.questions + 1)} of ${v.questions + 1}` : "Security Police headquarters"))),
    box,
    i.active ? composer("answer", "Your answer…", (text) => act({ action: "answer", text }, "", "answer")) : h("div", { class: "composer" }, h("button", { class: "primary wide", onclick: () => act({ action: "close_interrogation" }) }, i.outcome === "expelled" ? "Read the cable" : "Back to work")),
  ));
  scrollDown(box);
}

function ending(v: View) {
  const e = v.end!;
  root.append(h("div", { class: "title ending" },
    h("div", { class: "stamp" }, e.reason === "expelled" ? "Persona non grata" : "Quarterly review"),
    h("h1", {}, h("span", { class: "water" }, e.grade.toUpperCase())),
    h("p", { class: "lede" }, v.cables[0]?.text || ""),
    h("div", { class: "score" }, `Score ${e.score}`),
    h("ul", { class: "scorelines" }, ...(e.lines || []).map((l) => h("li", {}, l))),
    e.missed?.length ? h("div", { class: "debrief" }, h("h3", { class: "dayhead" }, "What you missed"), ...e.missed.map((m) => h("p", {}, m))) : null,
    h("button", { class: "primary", onclick: () => { localStorage.removeItem("dwm.game"); gameId = ""; view = null; render(); } }, "A new posting"),
    svg(skyline()),
  ));
}

startSnow(document.getElementById("snow") as HTMLCanvasElement);

if (gameId) load();
else render();
