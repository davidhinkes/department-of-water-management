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
};
type Person = {
  id: string; label: string; look: Look; name?: string; descriptor: string; role?: string; file?: string[];
  learned?: string[]; notes?: string[]; asset: boolean; met: boolean; lines: Line[];
};
type View = {
  name: string; day: number; slot: number; when: string; date: string; week: number; weeks: number;
  budget: number; staff: number; places: { id: string; name: string }[];
  scene?: { kind: string; name: string; desc: string; present: PersonRef[] };
  assistant: Line[]; plans: Plan[]; people: Person[]; cables: { when: string; text: string }[];
  requirements: { id: string; title: string; detail: string; got: number; of: number }[];
  interrogation?: { lines: Line[]; answers: number; active: boolean; outcome?: string };
  over: boolean; end?: { reason: string; grade: string; score: number; lines: string[] };
  notices?: string[]; watched: boolean;
};

const SLOTS = ["Morning", "Afternoon", "Evening", "Night"];
const app = document.getElementById("app")!;
let gameId = localStorage.getItem("dwm.game") || "";
let view: View | null = null;
let tab: "town" | "desk" | "calendar" | "files" | "hq" = "town";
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

async function act(a: Record<string, string>, thinking = "") {
  if (busy) return;
  busy = true;
  if (thinking) showThinking(thinking);
  try {
    const j = await api(`/api/games/${gameId}/act`, a);
    view = j.view;
    render();
    for (const n of view?.notices || []) toast(n);
  } catch (e) {
    toast((e as Error).message, true);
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

function composer(placeholder: string, send: (text: string) => void): HTMLElement {
  const ta = h("textarea", { rows: 2, placeholder, enterkeyhint: "send" }) as HTMLTextAreaElement;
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
  return h("div", { class: "composer" }, ta, h("button", { class: "send", onclick: go, "aria-label": "Send" }, "Say"));
}

function scrollDown(el: HTMLElement) {
  requestAnimationFrame(() => (el.scrollTop = el.scrollHeight));
}

// ---------- screens ----------

function render() {
  app.replaceChildren();
  if (!view) return title();
  if (view.interrogation) return interrogation(view);
  if (view.over) return ending(view);
  if (talkingTo && view.scene?.present?.some((p) => p.id === talkingTo)) return conversation(view);
  talkingTo = "";

  app.append(topbar(view));
  const main = h("main", { class: "main" });
  app.append(main);
  ({ town, desk, calendar, files, hq } as Record<string, (v: View, m: HTMLElement) => void>)[tab](view, main);
  app.append(tabs(view));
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
  app.append(
    h("div", { class: "title" },
      h("div", { class: "stamp" }, "Helsinki · 1977"),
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

function topbar(v: View) {
  return h("header", { class: "topbar" },
    h("div", { class: "when" }, h("div", { class: "date" }, v.date), h("div", { class: "slot slot" + v.slot }, SLOTS[v.slot], h("span", { class: "week" }, ` · week ${v.week} of ${v.weeks}`))),
    h("div", { class: "purse" }, h("div", {}, "$" + v.budget.toLocaleString()), h("div", { class: "staff" }, `${v.staff} staff`)),
  );
}

function tabs(v: View) {
  const pending = v.plans.filter((p) => p.now && (p.status === "confirmed" || p.status === "invited")).length;
  const proposed = v.plans.filter((p) => p.status === "proposed").length;
  const item = (id: typeof tab, label: string, badge = 0) =>
    h("button", { class: "tab" + (tab === id ? " on" : ""), onclick: () => { tab = id; openFile = ""; render(); } }, label, badge ? h("span", { class: "badge" }, String(badge)) : null);
  return h("nav", { class: "tabs" }, item("town", v.scene ? "Scene" : "Town", pending), item("desk", "Peg"), item("calendar", "Calendar", proposed), item("files", "Files"), item("hq", "Cables"));
}

// --- town / scene ---

function town(v: View, m: HTMLElement) {
  if (v.scene) return scene(v, m);
  m.append(h("h2", { class: "section" }, `Where to, this ${SLOTS[v.slot].toLowerCase()}?`));
  const now = v.plans.filter((p) => p.now && (p.status === "confirmed" || p.status === "invited"));
  for (const p of now) {
    m.append(h("button", { class: "card event-now", onclick: () => act({ action: "attend", plan: p.id }, "On your way…") },
      h("div", { class: "kicker" }, p.kind === "invitation" ? `Invitation · ${p.host}` : p.kind === "meeting" ? "Your meeting" : "Your event"),
      h("div", { class: "card-title" }, p.title),
      h("div", { class: "card-body" }, p.venue),
      p.assessment ? h("div", { class: "assess" + (/front|KGB/.test(p.assessment) ? " warn" : "") }, p.assessment) : null,
      h("div", { class: "go" }, "Go →")));
  }
  const grid = h("div", { class: "places" });
  for (const p of v.places) {
    grid.append(h("button", { class: "place", onclick: () => act({ action: "goto", place: p.id }, "On your way…") }, svg(placeArt(p.id, v.slot)), h("span", {}, p.name)));
  }
  m.append(grid);
  m.append(h("button", { class: "ghost wide", onclick: () => act({ action: "wait" }) }, `Stay at your desk until ${SLOTS[(v.slot + 1) % 4].toLowerCase()}`));
  if (v.watched) m.append(h("p", { class: "hint" }, "A gray Saab has been parked across the street for days."));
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
  m.append(h("button", { class: "ghost wide", onclick: () => act({ action: "leave" }, "Collecting your coat…") }, "Leave"));
}

function lineView(l: Line, them: string) {
  const mine = l.speaker === "you";
  return h("div", { class: "line " + (mine ? "mine" : "theirs") }, h("div", { class: "who" }, mine ? "You" : them), h("div", { class: "text" }, l.text));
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
    box.append(lineView(l, them));
  }
  return box;
}

function dayLabel(day: number, slot: number) {
  const d = new Date(Date.UTC(1977, 0, 3 + day));
  return d.toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: "short", timeZone: "UTC" }) + " · " + SLOTS[slot].toLowerCase();
}

function conversation(v: View) {
  const ref = v.scene!.present.find((p) => p.id === talkingTo)!;
  const person = v.people.find((p) => p.id === talkingTo);
  const lines = person?.lines || [];
  const box = transcriptEl(lines, ref.label);
  if (!lines.length) box.append(h("p", { class: "empty" }, person?.met ? "" : "You haven't spoken before."));
  app.append(
    h("div", { class: "convo" },
      h("header", { class: "convo-head" },
        h("button", { class: "back", onclick: () => { talkingTo = ""; render(); } }, "←"),
        svg(portrait(ref.look, 56, ref.label)),
        h("div", {}, h("div", { class: "cname" }, ref.label), h("div", { class: "cwhere" }, v.scene!.name))),
      box,
      composer("Say something…", (text) => act({ action: "talk", char: talkingTo, text }, `${ref.label} considers…`)),
    ),
  );
  scrollDown(box);
}

// --- Peg ---

function desk(v: View, m: HTMLElement) {
  m.classList.add("chat");
  m.append(h("div", { class: "desk-head" }, h("div", { class: "peg" }, svg(portrait({ gender: "f", age: "middle", skin: "#f3d9c6", hair: "bob", hairColor: "#9a4a2a", coat: "turtleneck", coatColor: "#2d4a6b", mood: "wry", glasses: "rect" }, 56, "Peg")), h("div", {}, h("div", { class: "cname" }, "Peg Halloran"), h("div", { class: "cwhere" }, "Logistics. Books anything, asks no questions.")))));
  const box = h("div", { class: "transcript" });
  for (const l of v.assistant) box.append(h("div", { class: "line " + (l.speaker === "you" ? "mine" : "theirs") }, h("div", { class: "who" }, l.speaker === "you" ? "You" : "Peg"), h("div", { class: "text" }, l.text)));
  for (const p of v.plans.filter((p) => p.status === "proposed")) box.append(planCard(p));
  m.append(box);
  m.append(composer("Ask Peg to set something up…", (text) => act({ action: "assistant", text }, "Peg is on the phone…")));
  scrollDown(box);
}

function planCard(p: Plan) {
  const tags = [p.discreet && "discreet", p.illicit && "off the books", p.size].filter(Boolean) as string[];
  return h("div", { class: "plan " + p.status },
    h("div", { class: "kicker" }, p.kind === "meeting" ? "Meeting" : p.kind === "invitation" ? `Invitation · ${p.host}` : "Event"),
    h("div", { class: "card-title" }, p.title),
    h("div", { class: "card-when" }, p.when),
    h("div", { class: "card-body" }, p.venue),
    p.assessment ? h("div", { class: "assess" + (/front|KGB/.test(p.assessment) ? " warn" : "") }, p.assessment) : null,
    p.kind !== "invitation" ? h("div", { class: "chips" }, ...tags.map((t) => h("span", { class: "chip" }, t)), h("span", { class: "chip cost" }, "$" + p.cost)) : null,
    p.attendee_names?.length ? h("div", { class: "card-body small" }, "Came: " + p.attendee_names.join(", ")) : null,
    p.status === "proposed" ? h("div", { class: "row" }, h("button", { class: "primary", onclick: () => act({ action: "confirm", plan: p.id }) }, "Confirm"), h("button", { class: "ghost", onclick: () => act({ action: "cancel", plan: p.id }) }, "Scrap it")) : null,
    p.status === "confirmed" && !p.now ? h("button", { class: "ghost small", onclick: () => confirm("Cancel? You get half the money back.") && act({ action: "cancel", plan: p.id }) }, "Cancel") : null,
  );
}

// --- calendar ---

function calendar(v: View, m: HTMLElement) {
  m.append(h("h2", { class: "section" }, "The calendar"));
  const upcoming = v.plans.filter((p) => ["proposed", "confirmed", "invited"].includes(p.status) && (p.day > v.day || (p.day === v.day && p.slot >= v.slot))).sort((a, b) => a.day - b.day || a.slot - b.slot);
  if (!upcoming.length) m.append(h("p", { class: "empty" }, "Nothing booked. Ask Peg to set something up."));
  for (const p of upcoming) m.append(planCard(p));
  const past = v.plans.filter((p) => ["done", "missed"].includes(p.status)).sort((a, b) => b.day - a.day || b.slot - a.slot);
  if (past.length) {
    m.append(h("h3", { class: "section small" }, "Past"));
    for (const p of past) m.append(h("div", { class: "past" }, h("span", {}, p.title), h("span", { class: "muted" }, `${p.when} · ${p.status === "done" ? "attended" : "missed"}`)));
  }
}

// --- files ---

function files(v: View, m: HTMLElement) {
  const p = v.people.find((x) => x.id === openFile);
  if (p) return fileView(p, m);
  m.append(h("h2", { class: "section" }, "Files"));
  m.append(h("p", { class: "hint" }, "HQ's files on people you know of, and your own on people you've met."));
  const grid = h("div", { class: "filelist" });
  for (const x of v.people) {
    grid.append(h("button", { class: "fileitem", onclick: () => { openFile = x.id; render(); } },
      svg(portrait(x.look, 52, x.label)),
      h("div", {}, h("div", { class: "fname" }, x.label), h("div", { class: "frole" }, x.role || (x.name ? x.descriptor : "Identity unknown")), x.asset ? h("span", { class: "tag asset" }, "asset") : null, !x.met ? h("span", { class: "tag" }, "not met") : null)));
  }
  m.append(grid);
}

function fileView(p: Person, m: HTMLElement) {
  const noteBox = h("textarea", { rows: 2, placeholder: "Add a note to this file…" }) as HTMLTextAreaElement;
  m.append(
    h("button", { class: "back-link", onclick: () => { openFile = ""; render(); } }, "← All files"),
    h("div", { class: "dossier" },
      h("div", { class: "dossier-head" }, svg(portrait(p.look, 96, p.label)), h("div", {}, h("div", { class: "fname big" }, p.name || "Name unknown"), h("div", { class: "frole" }, p.role || p.descriptor), p.asset ? h("span", { class: "tag asset" }, "your asset") : null)),
      p.file?.length ? h("div", { class: "fsec" }, h("h4", {}, "HQ file"), ...p.file.map((f) => h("p", { class: "typed" }, f))) : null,
      p.learned?.length ? h("div", { class: "fsec" }, h("h4", {}, "What you've learned"), ...p.learned.map((f) => h("p", { class: "typed" }, f))) : null,
      h("div", { class: "fsec" }, h("h4", {}, "Your notes"), ...(p.notes || []).map((n) => h("p", { class: "note" }, n)), noteBox, h("button", { class: "ghost small", onclick: () => noteBox.value.trim() && act({ action: "note", char: p.id, text: noteBox.value }) }, "Add note")),
      p.lines.length ? h("div", { class: "fsec" }, h("h4", {}, "Conversations"), transcriptEl(p.lines, p.label)) : null,
    ),
  );
}

// --- HQ ---

function hq(v: View, m: HTMLElement) {
  m.append(h("h2", { class: "section" }, "Requirements from Langley"));
  for (const r of v.requirements) {
    const pct = Math.round((100 * r.got) / Math.max(1, r.of));
    m.append(h("div", { class: "req" }, h("div", { class: "req-title" }, r.title), h("div", { class: "req-detail" }, r.detail), h("div", { class: "bar" }, h("span", { style: `width:${pct}%` })), h("div", { class: "muted small" }, pct ? `${pct}% reported` : "Nothing yet")));
  }
  m.append(h("h2", { class: "section" }, "Cables"));
  for (const c of v.cables) m.append(h("div", { class: "cable" }, h("div", { class: "cable-head" }, "FROM: HQ  ·  " + c.when.toUpperCase()), h("div", {}, c.text)));
}

// --- interrogation and ending ---

function interrogation(v: View) {
  const i = v.interrogation!;
  const box = h("div", { class: "transcript" });
  for (const l of i.lines) {
    if (l.speaker === "narrator") box.append(h("p", { class: "narration" }, l.text));
    else box.append(h("div", { class: "line " + (l.speaker === "you" ? "mine" : "theirs") }, h("div", { class: "who" }, l.speaker === "you" ? "You" : "The inspector"), h("div", { class: "text" }, l.text)));
  }
  app.append(h("div", { class: "convo interro" },
    h("header", { class: "convo-head" }, h("div", {}, h("div", { class: "cname" }, "Ratakatu 12"), h("div", { class: "cwhere" }, "Security Police headquarters"))),
    box,
    i.active ? composer("Your answer…", (text) => act({ action: "answer", text }, "The inspector writes something down…")) : h("div", { class: "composer" }, h("button", { class: "primary wide", onclick: () => act({ action: "close_interrogation" }) }, i.outcome === "expelled" ? "Read the cable" : "Back to work")),
  ));
  scrollDown(box);
}

function ending(v: View) {
  const e = v.end!;
  app.append(h("div", { class: "title ending" },
    h("div", { class: "stamp" }, e.reason === "expelled" ? "Persona non grata" : "Quarterly review"),
    h("h1", {}, h("span", { class: "water" }, e.grade.toUpperCase())),
    h("p", { class: "lede" }, v.cables[0]?.text || ""),
    h("div", { class: "score" }, `Score ${e.score}`),
    h("ul", { class: "scorelines" }, ...e.lines.map((l) => h("li", {}, l))),
    h("button", { class: "primary", onclick: () => { localStorage.removeItem("dwm.game"); gameId = ""; view = null; render(); } }, "A new posting"),
    svg(skyline()),
  ));
}

startSnow(document.getElementById("snow") as HTMLCanvasElement);
if (gameId) load();
else render();
