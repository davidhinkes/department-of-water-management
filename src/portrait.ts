// Cartoon portraits drawn as SVG from a character's "look" (content.json). Style: a 1970s
// editorial illustration, flat colors with ink outlines, each bust on a colored disc.

export type Look = {
  gender?: string; age?: string; skin?: string; hair?: string; hairColor?: string;
  beard?: string; glasses?: string; hat?: string; coat?: string; coatColor?: string;
  accent?: string; extra?: string; mood?: string; build?: string;
};

const INK = "#1b1d22";

function shade(hex: string, amt: number): string {
  const n = parseInt(hex.replace("#", ""), 16);
  const f = (c: number) => Math.max(0, Math.min(255, Math.round(c + amt * 255)));
  const r = f((n >> 16) & 255), g = f((n >> 8) & 255), b = f(n & 255);
  return "#" + ((1 << 24) | (r << 16) | (g << 8) | b).toString(16).slice(1);
}

const moodBg: Record<string, string> = {
  eager: "#c9a227", jovial: "#b5523b", wry: "#5f7f8f", nervous: "#7d8a5a", amused: "#c27c55",
  tired: "#6c7a89", gruff: "#8a5a3a", blank: "#7c8288", friendly: "#6f9a8a", grand: "#7a3f5f", cheerful: "#d39a3a",
};

export function portrait(look: Look | undefined, size = 96, title = ""): string {
  const L: Required<Look> = {
    gender: "m", age: "middle", skin: "#efd3bd", hair: "short", hairColor: "#5a4030", beard: "", glasses: "",
    hat: "", coat: "suit", coatColor: "#3a3f4a", accent: "#c9a227", extra: "", mood: "friendly", build: "",
    ...(look || {}),
  } as Required<Look>;
  const heavy = L.build === "heavy";
  const hw = heavy ? 30 : 26; // head half-width
  const cx = 60, cy = 58;
  const skinS = shade(L.skin, -0.12);
  const hairS = shade(L.hairColor, -0.15);
  const coatS = shade(L.coatColor, -0.14);
  const bg = moodBg[L.mood] || "#6f8a9a";
  const p: string[] = [];

  p.push(`<defs><clipPath id="c${size}${title.length}"><circle cx="60" cy="60" r="58"/></clipPath></defs>`);
  p.push(`<circle cx="60" cy="60" r="58" fill="${bg}"/>`);
  p.push(`<g clip-path="url(#c${size}${title.length})">`);
  // light rays behind, a nod to poster art
  p.push(`<g opacity=".14" fill="#fff">${[...Array(8)].map((_, i) => `<path d="M60 60 L${60 + 90 * Math.cos(i * 0.785)} ${60 + 90 * Math.sin(i * 0.785)} L${60 + 90 * Math.cos(i * 0.785 + 0.2)} ${60 + 90 * Math.sin(i * 0.785 + 0.2)}Z"/>`).join("")}</g>`);

  // back hair (long styles) behind the neck
  if (L.hair === "long") p.push(`<path d="M${cx - hw - 4} ${cy - 6} Q${cx - hw - 8} ${cy + 40} ${cx - hw + 2} ${cy + 46} L${cx + hw - 2} ${cy + 46} Q${cx + hw + 8} ${cy + 40} ${cx + hw + 4} ${cy - 6}Z" fill="${L.hairColor}" stroke="${INK}" stroke-width="1.5"/>`);
  if (L.hair === "braid") p.push(`<path d="M${cx + hw - 4} ${cy + 4} q10 14 4 30 q-2 8 4 14" fill="none" stroke="${L.hairColor}" stroke-width="9" stroke-linecap="round"/><path d="M${cx + hw - 4} ${cy + 4} q10 14 4 30 q-2 8 4 14" fill="none" stroke="${INK}" stroke-width="1" stroke-dasharray="3 4"/>`);

  // neck and body
  p.push(`<path d="M${cx - 9} ${cy + 22} L${cx - 9} ${cy + 36} L${cx + 9} ${cy + 36} L${cx + 9} ${cy + 22}Z" fill="${skinS}" stroke="${INK}" stroke-width="1.5"/>`);
  const shW = heavy ? 52 : 46;
  const body = `M${cx - shW} 122 Q${cx - shW + 2} ${cy + 40} ${cx - 14} ${cy + 33} L${cx + 14} ${cy + 33} Q${cx + shW - 2} ${cy + 40} ${cx + shW} 122Z`;
  p.push(`<path d="${body}" fill="${L.coatColor}" stroke="${INK}" stroke-width="1.8"/>`);
  switch (L.coat) {
    case "suit":
      p.push(`<path d="M${cx - 10} ${cy + 33} L${cx} ${cy + 58} L${cx + 10} ${cy + 33}Z" fill="#f2efe6" stroke="${INK}" stroke-width="1.2"/>`);
      p.push(`<path d="M${cx - 3} ${cy + 36} L${cx + 3} ${cy + 36} L${cx + 4} ${cy + 56} L${cx} ${cy + 62} L${cx - 4} ${cy + 56}Z" fill="${L.accent}" stroke="${INK}" stroke-width="1"/>`);
      p.push(`<path d="M${cx - 14} ${cy + 33} L${cx - 4} ${cy + 66} M${cx + 14} ${cy + 33} L${cx + 4} ${cy + 66}" stroke="${coatS}" stroke-width="3"/>`);
      break;
    case "overcoat":
      p.push(`<path d="M${cx - 20} ${cy + 30} L${cx - 6} ${cy + 64} L${cx - 2} ${cy + 36}Z M${cx + 20} ${cy + 30} L${cx + 6} ${cy + 64} L${cx + 2} ${cy + 36}Z" fill="${coatS}" stroke="${INK}" stroke-width="1.3"/>`);
      p.push(`<path d="M${cx - 4} ${cy + 36} L${cx + 4} ${cy + 36} L${cx + 5} ${cy + 64} L${cx - 5} ${cy + 64}Z" fill="${L.accent}"/>`);
      break;
    case "fur":
      for (let i = -3; i <= 3; i++) p.push(`<circle cx="${cx + i * 11}" cy="${cy + 37 + Math.abs(i) * 2}" r="9" fill="${shade(L.coatColor, i % 2 ? 0.05 : -0.04)}" stroke="${INK}" stroke-width="1"/>`);
      break;
    case "sweater":
      p.push(`<path d="M${cx - 13} ${cy + 33} Q${cx} ${cy + 44} ${cx + 13} ${cy + 33}" fill="none" stroke="${L.accent}" stroke-width="5"/>`);
      for (let i = 0; i < 5; i++) p.push(`<path d="M${cx - 30 + i * 15} ${cy + 52} l5 6 l5 -6" fill="none" stroke="${L.accent}" stroke-width="2"/>`);
      break;
    case "turtleneck":
      p.push(`<rect x="${cx - 12}" y="${cy + 24}" width="24" height="12" rx="4" fill="${L.coatColor}" stroke="${INK}" stroke-width="1.3"/>`);
      break;
    case "coat":
      p.push(`<path d="M${cx - 16} ${cy + 31} L${cx} ${cy + 46} L${cx + 16} ${cy + 31}" fill="${coatS}" stroke="${INK}" stroke-width="1.3"/>`);
      p.push(`<circle cx="${cx}" cy="${cy + 54}" r="2.4" fill="${L.accent}"/><circle cx="${cx}" cy="${cy + 64}" r="2.4" fill="${L.accent}"/>`);
      break;
    case "dress":
      p.push(`<path d="M${cx - 16} ${cy + 33} Q${cx} ${cy + 50} ${cx + 16} ${cy + 33}" fill="${L.skin}" stroke="${INK}" stroke-width="1.2"/>`);
      break;
    case "plaid":
      for (let i = -4; i <= 4; i++) p.push(`<path d="M${cx + i * 12} ${cy + 34} L${cx + i * 12} 122" stroke="${L.accent}" stroke-width="2" opacity=".7"/>`);
      for (let j = 0; j < 4; j++) p.push(`<path d="M${cx - 60} ${cy + 42 + j * 10} L${cx + 60} ${cy + 42 + j * 10}" stroke="${coatS}" stroke-width="3" opacity=".8"/>`);
      p.push(`<path d="M${cx - 10} ${cy + 33} L${cx} ${cy + 50} L${cx + 10} ${cy + 33}Z" fill="#f2efe6" stroke="${INK}" stroke-width="1.2"/>`);
      break;
    case "waistcoat":
      p.push(`<path d="M${cx - 18} ${cy + 33} L${cx} ${cy + 64} L${cx + 18} ${cy + 33}Z" fill="${L.accent}" stroke="${INK}" stroke-width="1.2"/>`);
      break;
    case "apron":
      p.push(`<path d="M${cx - 18} ${cy + 46} L${cx + 18} ${cy + 46} L${cx + 22} 122 L${cx - 22} 122Z" fill="${L.accent}" stroke="${INK}" stroke-width="1.2"/>`);
      p.push(`<path d="M${cx - 12} ${cy + 33} Q${cx} ${cy + 42} ${cx + 12} ${cy + 33}" fill="none" stroke="#fff" stroke-width="3"/>`);
      break;
    case "jacket":
      p.push(`<path d="M${cx - 12} ${cy + 33} L${cx - 2} ${cy + 60} M${cx + 12} ${cy + 33} L${cx + 2} ${cy + 60}" stroke="${coatS}" stroke-width="4"/>`);
      p.push(`<path d="M${cx - 8} ${cy + 33} L${cx} ${cy + 44} L${cx + 8} ${cy + 33}Z" fill="#d8d2c4" stroke="${INK}" stroke-width="1"/>`);
      break;
  }
  if (L.extra === "bowtie") p.push(`<path d="M${cx} ${cy + 36} l-9 -5 l0 10z M${cx} ${cy + 36} l9 -5 l0 10z" fill="#8b1e1e" stroke="${INK}" stroke-width="1"/>`);
  if (L.extra === "pearls") for (let i = -4; i <= 4; i++) p.push(`<circle cx="${cx + i * 4.2}" cy="${cy + 36 + (16 - i * i) * -0.35 + 6}" r="2.2" fill="#f6f2ea" stroke="${INK}" stroke-width=".6"/>`);

  // ears and head
  p.push(`<ellipse cx="${cx - hw}" cy="${cy + 2}" rx="5" ry="8" fill="${L.skin}" stroke="${INK}" stroke-width="1.5"/>`);
  p.push(`<ellipse cx="${cx + hw}" cy="${cy + 2}" rx="5" ry="8" fill="${L.skin}" stroke="${INK}" stroke-width="1.5"/>`);
  const jaw = L.gender === "f" ? 30 : heavy ? 31 : 29;
  p.push(`<path d="M${cx - hw} ${cy - 6} Q${cx - hw} ${cy - 34} ${cx} ${cy - 34} Q${cx + hw} ${cy - 34} ${cx + hw} ${cy - 6} Q${cx + hw} ${cy + jaw} ${cx} ${cy + jaw} Q${cx - hw} ${cy + jaw} ${cx - hw} ${cy - 6}Z" fill="${L.skin}" stroke="${INK}" stroke-width="1.8"/>`);
  // cheek shading and blush
  p.push(`<path d="M${cx + hw - 6} ${cy - 4} Q${cx + hw - 2} ${cy + 18} ${cx + 8} ${cy + jaw - 2}" fill="none" stroke="${skinS}" stroke-width="4" opacity=".7"/>`);
  const blush = L.mood === "jovial" || L.mood === "cheerful" || L.mood === "eager" ? 0.45 : 0.18;
  p.push(`<circle cx="${cx - 15}" cy="${cy + 10}" r="5" fill="#d9776a" opacity="${blush}"/><circle cx="${cx + 15}" cy="${cy + 10}" r="5" fill="#d9776a" opacity="${blush}"/>`);
  if (L.age === "older") p.push(`<path d="M${cx - 12} ${cy - 20} q6 -2 12 0 q6 2 12 0 M${cx - 20} ${cy + 2} q2 4 6 5 M${cx + 20} ${cy + 2} q-2 4 -6 5" fill="none" stroke="${skinS}" stroke-width="1.3"/>`);

  // eyes and brows by mood
  const ey = cy - 4;
  const lid = L.mood === "tired" || L.mood === "blank" || L.mood === "wry";
  for (const s of [-1, 1]) {
    const ex = cx + s * 11;
    p.push(`<ellipse cx="${ex}" cy="${ey}" rx="4.6" ry="${lid ? 2.6 : 3.6}" fill="#fff" stroke="${INK}" stroke-width="1"/>`);
    p.push(`<circle cx="${ex + (L.mood === "nervous" ? s * 1.5 : 0.6)}" cy="${ey + 0.4}" r="2.1" fill="${INK}"/>`);
    if (lid) p.push(`<path d="M${ex - 5} ${ey - 1} Q${ex} ${ey - 3.5} ${ex + 5} ${ey - 1}" fill="${skinS}" stroke="${INK}" stroke-width="1.1"/>`);
    const tilt = L.mood === "gruff" ? s * 3 : L.mood === "nervous" ? -s * 3 : L.mood === "wry" && s > 0 ? -3 : 0;
    p.push(`<path d="M${ex - 6} ${ey - 8 - (tilt < 0 ? 0 : 0)} Q${ex} ${ey - 11 + tilt} ${ex + 6} ${ey - 8 + tilt}" fill="none" stroke="${shade(L.hairColor === "#bbbbbb" ? "#888888" : L.hairColor, -0.2)}" stroke-width="2.6" stroke-linecap="round"/>`);
  }
  // nose
  p.push(`<path d="M${cx - 1} ${ey + 2} Q${cx + 5} ${ey + 13} ${cx - 2} ${ey + 15}" fill="none" stroke="${INK}" stroke-width="1.4" stroke-linecap="round"/>`);
  // mouth
  const my = cy + 18;
  const mouths: Record<string, string> = {
    jovial: `<path d="M${cx - 9} ${my - 2} Q${cx} ${my + 9} ${cx + 9} ${my - 2}Z" fill="#7a2a2a" stroke="${INK}" stroke-width="1.3"/><path d="M${cx - 7} ${my - 1} L${cx + 7} ${my - 1}" stroke="#fff" stroke-width="2"/>`,
    cheerful: `<path d="M${cx - 8} ${my - 2} Q${cx} ${my + 8} ${cx + 8} ${my - 2}Z" fill="#8a2f36" stroke="${INK}" stroke-width="1.3"/>`,
    eager: `<path d="M${cx - 7} ${my - 1} Q${cx} ${my + 6} ${cx + 7} ${my - 1}" fill="none" stroke="${INK}" stroke-width="1.6"/>`,
    amused: `<path d="M${cx - 7} ${my} Q${cx} ${my + 4} ${cx + 8} ${my - 3}" fill="none" stroke="${INK}" stroke-width="1.6"/>`,
    wry: `<path d="M${cx - 6} ${my + 1} Q${cx + 2} ${my + 2} ${cx + 8} ${my - 3}" fill="none" stroke="${INK}" stroke-width="1.6"/>`,
    nervous: `<path d="M${cx - 6} ${my} q3 -2 6 0 q3 2 6 0" fill="none" stroke="${INK}" stroke-width="1.5"/>`,
    tired: `<path d="M${cx - 6} ${my + 1} Q${cx} ${my - 1} ${cx + 6} ${my + 1}" fill="none" stroke="${INK}" stroke-width="1.5"/>`,
    gruff: `<path d="M${cx - 7} ${my + 1} L${cx + 7} ${my + 1}" stroke="${INK}" stroke-width="1.8"/>`,
    blank: `<path d="M${cx - 5} ${my} L${cx + 5} ${my}" stroke="${INK}" stroke-width="1.4"/>`,
    grand: `<path d="M${cx - 6} ${my} Q${cx} ${my + 3} ${cx + 6} ${my}" fill="none" stroke="#8a2f36" stroke-width="2.6"/>`,
    friendly: `<path d="M${cx - 7} ${my - 1} Q${cx} ${my + 5} ${cx + 7} ${my - 1}" fill="none" stroke="${INK}" stroke-width="1.6"/>`,
  };
  if (L.gender === "f") p.push(`<path d="M${cx - 6} ${my} Q${cx} ${my + 4} ${cx + 6} ${my}" fill="none" stroke="#a8323e" stroke-width="3.2" stroke-linecap="round" opacity=".8"/>`);
  p.push(mouths[L.mood] || mouths.friendly);

  // facial hair
  if (L.beard === "full") p.push(`<path d="M${cx - hw + 1} ${cy} Q${cx - hw + 2} ${cy + jaw + 10} ${cx} ${cy + jaw + 12} Q${cx + hw - 2} ${cy + jaw + 10} ${cx + hw - 1} ${cy} Q${cx + 14} ${cy + 12} ${cx} ${my - 4} Q${cx - 14} ${cy + 12} ${cx - hw + 1} ${cy}Z" fill="${L.hairColor}" stroke="${INK}" stroke-width="1.4"/><path d="M${cx - 7} ${my} Q${cx} ${my + 4} ${cx + 7} ${my}" fill="none" stroke="${INK}" stroke-width="1.5"/>`);
  if (L.beard === "mustache") p.push(`<path d="M${cx - 12} ${my - 1} Q${cx - 6} ${my - 9} ${cx} ${my - 5} Q${cx + 6} ${my - 9} ${cx + 12} ${my - 1} Q${cx} ${my - 3} ${cx - 12} ${my - 1}Z" fill="${L.hairColor}" stroke="${INK}" stroke-width="1.2"/>`);
  if (L.beard === "stubble") for (let i = 0; i < 26; i++) p.push(`<circle cx="${cx - 18 + (i * 37) % 36}" cy="${my - 2 + ((i * 13) % 12)}" r=".8" fill="${INK}" opacity=".45"/>`);

  // hair on top
  const top = cy - 34;
  switch (L.hair) {
    case "short":
      p.push(`<path d="M${cx - hw - 1} ${cy - 6} Q${cx - hw - 2} ${top - 6} ${cx} ${top - 6} Q${cx + hw + 2} ${top - 6} ${cx + hw + 1} ${cy - 6} Q${cx + hw - 4} ${top + 8} ${cx} ${top + 6} Q${cx - hw + 4} ${top + 8} ${cx - hw - 1} ${cy - 6}Z" fill="${L.hairColor}" stroke="${INK}" stroke-width="1.5"/>`);
      break;
    case "side":
      p.push(`<path d="M${cx - hw - 1} ${cy - 4} Q${cx - hw - 3} ${top - 8} ${cx + 4} ${top - 6} Q${cx + hw + 3} ${top - 4} ${cx + hw + 1} ${cy - 6} Q${cx + 10} ${top + 4} ${cx - 8} ${top + 12} Q${cx - hw + 2} ${top + 14} ${cx - hw - 1} ${cy - 4}Z" fill="${L.hairColor}" stroke="${INK}" stroke-width="1.5"/><path d="M${cx - 8} ${top - 4} L${cx - 10} ${top + 6}" stroke="${hairS}" stroke-width="1.5"/>`);
      break;
    case "slick":
      p.push(`<path d="M${cx - hw} ${cy - 8} Q${cx - hw} ${top - 4} ${cx} ${top - 4} Q${cx + hw} ${top - 4} ${cx + hw} ${cy - 8} Q${cx + hw - 6} ${top + 4} ${cx} ${top + 3} Q${cx - hw + 6} ${top + 4} ${cx - hw} ${cy - 8}Z" fill="${L.hairColor}" stroke="${INK}" stroke-width="1.5"/>${[-10, 0, 10].map((d) => `<path d="M${cx + d - 8} ${top + 1} Q${cx + d} ${top - 4} ${cx + d + 10} ${top}" fill="none" stroke="#777" stroke-width="1"/>`).join("")}`);
      break;
    case "messy":
      p.push(`<path d="M${cx - hw - 2} ${cy - 4} L${cx - hw - 6} ${top + 2} L${cx - 16} ${top - 2} L${cx - 12} ${top - 10} L${cx - 2} ${top - 4} L${cx + 4} ${top - 12} L${cx + 10} ${top - 3} L${cx + 20} ${top - 8} L${cx + hw + 4} ${top + 4} L${cx + hw + 2} ${cy - 4} Q${cx + 10} ${top + 10} ${cx} ${top + 8} Q${cx - 10} ${top + 12} ${cx - hw - 2} ${cy - 4}Z" fill="${L.hairColor}" stroke="${INK}" stroke-width="1.5"/>`);
      break;
    case "bald":
      p.push(`<path d="M${cx - hw - 1} ${cy - 2} Q${cx - hw - 3} ${cy - 18} ${cx - hw + 6} ${cy - 22} L${cx - hw + 7} ${cy - 6}Z M${cx + hw + 1} ${cy - 2} Q${cx + hw + 3} ${cy - 18} ${cx + hw - 6} ${cy - 22} L${cx + hw - 7} ${cy - 6}Z" fill="${L.hairColor}" stroke="${INK}" stroke-width="1.3"/><path d="M${cx - 8} ${top + 6} q6 -3 12 0" stroke="#fff" stroke-width="2" opacity=".5" fill="none"/>`);
      break;
    case "bob":
      p.push(`<path d="M${cx - hw - 6} ${cy + 16} Q${cx - hw - 8} ${top - 10} ${cx} ${top - 8} Q${cx + hw + 8} ${top - 10} ${cx + hw + 6} ${cy + 16} L${cx + hw - 3} ${cy + 16} Q${cx + hw - 2} ${top + 10} ${cx + 4} ${top + 8} Q${cx - 14} ${top + 14} ${cx - hw + 3} ${top + 16} L${cx - hw + 3} ${cy + 16}Z" fill="${L.hairColor}" stroke="${INK}" stroke-width="1.5"/>`);
      break;
    case "long":
      p.push(`<path d="M${cx - hw - 4} ${cy + 4} Q${cx - hw - 6} ${top - 10} ${cx} ${top - 8} Q${cx + hw + 6} ${top - 10} ${cx + hw + 4} ${cy + 4} Q${cx + hw - 4} ${top + 8} ${cx} ${top + 6} Q${cx - 6} ${top + 12} ${cx - hw + 2} ${cy}Z" fill="${L.hairColor}" stroke="${INK}" stroke-width="1.5"/>`);
      break;
    case "bun":
      p.push(`<circle cx="${cx}" cy="${top - 8}" r="11" fill="${L.hairColor}" stroke="${INK}" stroke-width="1.5"/><path d="M${cx - hw - 1} ${cy - 2} Q${cx - hw - 2} ${top - 4} ${cx} ${top - 4} Q${cx + hw + 2} ${top - 4} ${cx + hw + 1} ${cy - 2} Q${cx + hw - 6} ${top + 8} ${cx} ${top + 4} Q${cx - hw + 6} ${top + 8} ${cx - hw - 1} ${cy - 2}Z" fill="${L.hairColor}" stroke="${INK}" stroke-width="1.5"/>`);
      break;
    case "updo":
      p.push(`<path d="M${cx - hw - 3} ${cy - 2} Q${cx - hw - 10} ${top - 22} ${cx} ${top - 24} Q${cx + hw + 10} ${top - 22} ${cx + hw + 3} ${cy - 2} Q${cx + hw - 6} ${top + 8} ${cx} ${top + 6} Q${cx - hw + 6} ${top + 8} ${cx - hw - 3} ${cy - 2}Z" fill="${L.hairColor}" stroke="${INK}" stroke-width="1.5"/><path d="M${cx - 14} ${top - 12} q14 -10 28 0" fill="none" stroke="${hairS}" stroke-width="1.5"/>`);
      break;
    case "braid":
      p.push(`<path d="M${cx - hw - 2} ${cy} Q${cx - hw - 4} ${top - 8} ${cx} ${top - 6} Q${cx + hw + 4} ${top - 8} ${cx + hw + 2} ${cy} Q${cx + hw - 4} ${top + 8} ${cx} ${top + 6} Q${cx - hw + 4} ${top + 8} ${cx - hw - 2} ${cy}Z" fill="${L.hairColor}" stroke="${INK}" stroke-width="1.5"/>`);
      break;
  }

  // glasses
  if (L.glasses === "round") p.push(`<g fill="rgba(255,255,255,.18)" stroke="${INK}" stroke-width="1.6"><circle cx="${cx - 11}" cy="${ey}" r="7"/><circle cx="${cx + 11}" cy="${ey}" r="7"/></g><path d="M${cx - 4} ${ey} L${cx + 4} ${ey}" stroke="${INK}" stroke-width="1.6"/>`);
  if (L.glasses === "rect") p.push(`<g fill="rgba(255,255,255,.18)" stroke="${INK}" stroke-width="2"><rect x="${cx - 19}" y="${ey - 5}" width="15" height="10" rx="2"/><rect x="${cx + 4}" y="${ey - 5}" width="15" height="10" rx="2"/></g><path d="M${cx - 4} ${ey - 1} L${cx + 4} ${ey - 1}" stroke="${INK}" stroke-width="2"/>`);

  // hats
  switch (L.hat) {
    case "ushanka":
      p.push(`<path d="M${cx - hw - 8} ${cy + 8} L${cx - hw - 8} ${cy - 14} L${cx - hw + 4} ${cy - 14} L${cx - hw + 4} ${cy + 8}Z M${cx + hw + 8} ${cy + 8} L${cx + hw + 8} ${cy - 14} L${cx + hw - 4} ${cy - 14} L${cx + hw - 4} ${cy + 8}Z" fill="#6b5a48" stroke="${INK}" stroke-width="1.4"/>`);
      p.push(`<path d="M${cx - hw - 8} ${cy - 12} Q${cx - hw - 6} ${top - 18} ${cx} ${top - 18} Q${cx + hw + 6} ${top - 18} ${cx + hw + 8} ${cy - 12}Z" fill="#7d6a55" stroke="${INK}" stroke-width="1.6"/><rect x="${cx - hw - 8}" y="${cy - 22}" width="${2 * hw + 16}" height="11" rx="4" fill="#5e4e3e" stroke="${INK}" stroke-width="1.4"/>`);
      break;
    case "fedora":
      p.push(`<ellipse cx="${cx}" cy="${top + 4}" rx="${hw + 14}" ry="6" fill="#4a4c50" stroke="${INK}" stroke-width="1.5"/><path d="M${cx - hw + 2} ${top + 3} Q${cx - hw} ${top - 18} ${cx} ${top - 16} Q${cx + hw} ${top - 18} ${cx + hw - 2} ${top + 3}Z" fill="#55585d" stroke="${INK}" stroke-width="1.5"/><path d="M${cx - 6} ${top - 16} Q${cx} ${top - 10} ${cx + 6} ${top - 16}" stroke="${INK}" fill="none"/><rect x="${cx - hw + 2}" y="${top - 4}" width="${2 * hw - 4}" height="5" fill="#2b2c2f"/>`);
      break;
    case "beret":
      p.push(`<path d="M${cx - hw - 4} ${top + 6} Q${cx - hw} ${top - 16} ${cx + 6} ${top - 14} Q${cx + hw + 10} ${top - 10} ${cx + hw + 4} ${top + 4} Q${cx} ${top + 10} ${cx - hw - 4} ${top + 6}Z" fill="#2a2a2e" stroke="${INK}" stroke-width="1.4"/><path d="M${cx + 4} ${top - 14} l2 -5" stroke="${INK}" stroke-width="2"/>`);
      break;
    case "flatcap":
      p.push(`<path d="M${cx - hw - 2} ${top + 8} Q${cx - hw} ${top - 12} ${cx + 2} ${top - 12} Q${cx + hw + 4} ${top - 10} ${cx + hw + 2} ${top + 6}Z" fill="#7a6a52" stroke="${INK}" stroke-width="1.4"/><path d="M${cx - hw + 2} ${top + 8} Q${cx} ${top + 16} ${cx + hw + 12} ${top + 8} L${cx + hw + 2} ${top + 4}Z" fill="#6a5a44" stroke="${INK}" stroke-width="1.4"/>`);
      break;
  }

  // extras
  switch (L.extra) {
    case "cigarette":
      p.push(`<path d="M${cx + 6} ${my + 1} L${cx + 24} ${my + 5}" stroke="#f5f2ea" stroke-width="3.2" stroke-linecap="round"/><path d="M${cx + 22} ${my + 4.5} L${cx + 25} ${my + 5.2}" stroke="#d2552b" stroke-width="3.2" stroke-linecap="round"/><path d="M${cx + 26} ${my} q-4 -8 2 -14 q6 -6 0 -14" fill="none" stroke="#e8e8e8" stroke-width="1.5" opacity=".75"/>`);
      break;
    case "camera":
      p.push(`<g transform="translate(${cx + 12} ${cy + 48}) rotate(-8)"><rect x="0" y="0" width="30" height="18" rx="3" fill="#2a2a2a" stroke="${INK}"/><rect x="2" y="2" width="26" height="4" fill="#bfbfbf"/><circle cx="15" cy="11" r="6.5" fill="#444" stroke="#ccc" stroke-width="1.5"/><circle cx="15" cy="11" r="3" fill="#7fa7c9"/></g><path d="M${cx - 18} ${cy + 34} L${cx + 14} ${cy + 52}" stroke="#222" stroke-width="2"/>`);
      break;
    case "pencil":
      p.push(`<path d="M${cx + hw - 2} ${cy - 10} L${cx + hw + 14} ${cy - 24}" stroke="#e0b030" stroke-width="3.4" stroke-linecap="round"/><path d="M${cx + hw + 12} ${cy - 22} L${cx + hw + 16} ${cy - 26}" stroke="${INK}" stroke-width="2"/>`);
      break;
    case "notebook":
      p.push(`<g transform="translate(${cx + 16} ${cy + 46}) rotate(10)"><rect width="22" height="28" rx="2" fill="#efe9d8" stroke="${INK}" stroke-width="1.2"/>${[6, 11, 16, 21].map((y) => `<path d="M4 ${y} L18 ${y}" stroke="#7a8aa0" stroke-width="1"/>`).join("")}</g>`);
      break;
    case "beer":
      p.push(`<g transform="translate(${cx + 20} ${cy + 46})"><rect width="18" height="26" rx="2" fill="#e8a33d" stroke="${INK}" stroke-width="1.3"/><path d="M-1 0 q4 -6 10 -2 q6 -5 10 2Z" fill="#fff8e8" stroke="${INK}" stroke-width="1"/><path d="M18 6 q8 2 0 12" fill="none" stroke="${INK}" stroke-width="2"/></g>`);
      break;
  }
  p.push(`</g><circle cx="60" cy="60" r="58" fill="none" stroke="${INK}" stroke-width="2.5"/>`);
  const t = title ? `<title>${title.replace(/[<&>"]/g, "")}</title>` : "";
  return `<svg class="portrait" viewBox="0 0 120 120" width="${size}" height="${size}" role="img" xmlns="http://www.w3.org/2000/svg">${t}${p.join("")}</svg>`;
}
