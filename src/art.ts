// Hand-drawn SVG scenery: the Helsinki skyline in winter, and small vignettes for each place.

const SKY = [
  ["#3b5a7a", "#9fb3c4"], // morning: pale winter light
  ["#5c6f86", "#d9a46a"], // afternoon: the sun already setting
  ["#0f1d2e", "#2b3f58"], // evening
  ["#060b14", "#121f33"], // night
];

export function skyline(): string {
  const win = (x: number, y: number) => `<rect x="${x}" y="${y}" width="3" height="4" fill="#f2b552" opacity="${0.5 + ((x * 7 + y) % 5) / 10}"/>`;
  const windows: string[] = [];
  for (let i = 0; i < 40; i++) windows.push(win(20 + ((i * 53) % 360), 170 + ((i * 17) % 22)));
  return `<svg class="skyline" viewBox="0 0 400 230" preserveAspectRatio="xMidYMax slice" xmlns="http://www.w3.org/2000/svg">
  <defs>
    <linearGradient id="sk" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#0b1622" stop-opacity="0"/><stop offset="1" stop-color="#1a2c44"/></linearGradient>
    <linearGradient id="ice" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#2a4560"/><stop offset="1" stop-color="#0b1622"/></linearGradient>
  </defs>
  <rect width="400" height="230" fill="url(#sk)"/>
  <circle cx="330" cy="58" r="16" fill="#f3ecd8" opacity=".85"/>
  <!-- Uspenski cathedral: red brick, golden onion domes -->
  <g transform="translate(250 92)">
    <rect x="0" y="50" width="70" height="56" fill="#5a2a24"/>
    <rect x="26" y="20" width="18" height="40" fill="#5a2a24"/>
    <path d="M24 22 Q35 -4 46 22Z" fill="#c9a227"/><path d="M35 -6 L35 4" stroke="#c9a227" stroke-width="1.5"/>
    <rect x="4" y="38" width="10" height="16" fill="#5a2a24"/><path d="M3 40 Q9 26 15 40Z" fill="#c9a227"/>
    <rect x="56" y="38" width="10" height="16" fill="#5a2a24"/><path d="M55 40 Q61 26 67 40Z" fill="#c9a227"/>
    ${[8, 20, 32, 44, 56].map((x) => `<rect x="${x}" y="64" width="4" height="9" fill="#f2b552" opacity=".8"/>`).join("")}
  </g>
  <!-- Helsinki Cathedral: white, green domes, on its hill -->
  <g transform="translate(70 70)">
    <rect x="0" y="62" width="110" height="60" fill="#e9edf0"/>
    <rect x="30" y="34" width="50" height="34" fill="#e9edf0"/>
    <path d="M28 36 Q55 -6 82 36Z" fill="#5f8f7a" stroke="#3e6656" stroke-width="1"/>
    <rect x="50" y="2" width="10" height="8" fill="#5f8f7a"/><path d="M55 -6 L55 4" stroke="#c9a227" stroke-width="1.5"/>
    ${[4, 94].map((x) => `<rect x="${x}" y="48" width="12" height="16" fill="#e9edf0"/><path d="M${x - 1} 50 Q${x + 6} 34 ${x + 13} 50Z" fill="#5f8f7a"/>`).join("")}
    <path d="M38 62 L55 50 L72 62Z" fill="#dfe4e8"/>
    ${[40, 46, 52, 58, 64, 70].map((x) => `<rect x="${x}" y="64" width="2.5" height="22" fill="#c4ccd2"/>`).join("")}
    <path d="M-30 122 L140 122 L120 104 L-10 104Z" fill="#cfd8df"/>
  </g>
  <!-- Railway station clock tower -->
  <g transform="translate(200 64)">
    <rect x="0" y="0" width="16" height="110" fill="#8c8a7e"/>
    <circle cx="8" cy="16" r="5" fill="#f3ecd8"/><path d="M8 16 L8 12 M8 16 L11 17" stroke="#333" stroke-width="1"/>
    <path d="M-2 0 L8 -12 L18 0Z" fill="#5e7a6c"/>
  </g>
  <!-- low town -->
  <path d="M0 170 L30 170 L30 160 L60 160 L60 172 L190 172 L190 160 L240 160 L240 170 L400 166 L400 200 L0 200Z" fill="#14243a"/>
  ${windows.join("")}
  <!-- frozen harbor -->
  <rect x="0" y="198" width="400" height="32" fill="url(#ice)"/>
  <path d="M0 204 L120 202 M150 210 L300 207 M40 218 L220 216 M260 222 L400 219" stroke="#9fb3c4" stroke-width=".6" opacity=".5"/>
  <!-- an icebreaker -->
  <g transform="translate(300 190)"><path d="M0 8 L46 8 L40 16 L6 16Z" fill="#1d2a3a"/><rect x="14" y="0" width="16" height="8" fill="#e9edf0"/><rect x="20" y="-6" width="4" height="6" fill="#c0392b"/></g>
</svg>`;
}

export function placeArt(id: string, slot: number): string {
  const [top, bottom] = SKY[slot] || SKY[2];
  const lit = slot >= 1 ? 1 : 0.5;
  const g = `<defs><linearGradient id="g${id}${slot}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="${top}"/><stop offset="1" stop-color="${bottom}"/></linearGradient></defs><rect width="160" height="100" fill="url(#g${id}${slot})"/>`;
  const snow = `<path d="M0 88 Q40 82 80 88 T160 86 L160 100 L0 100Z" fill="#e9eef2"/>`;
  let body = "";
  switch (id) {
    case "office":
      body = `<rect x="24" y="30" width="112" height="60" fill="#d8d2c2" stroke="#1b1d22" stroke-width="1.2"/>
        <rect x="24" y="24" width="112" height="8" fill="#bdb6a4" stroke="#1b1d22" stroke-width="1.2"/>
        ${[34, 58, 82, 106].map((x) => `<rect x="${x}" y="42" width="14" height="18" fill="#f2b552" opacity="${lit}" stroke="#1b1d22"/>`).join("")}
        <rect x="70" y="66" width="20" height="24" fill="#4a3a2a" stroke="#1b1d22"/>
        <path d="M120 6 L120 24" stroke="#1b1d22" stroke-width="1.5"/><rect x="120" y="6" width="16" height="10" fill="#b22234"/><rect x="120" y="6" width="7" height="5" fill="#3c3b6e"/>
        <path d="M44 62 q2 6 0 10" stroke="#7fb2d9" stroke-width="2" fill="none"/><rect x="38" y="72" width="12" height="10" fill="#8a8f96" stroke="#1b1d22"/>`;
      break;
    case "torni":
      body = `<rect x="60" y="8" width="40" height="82" fill="#b07a4a" stroke="#1b1d22" stroke-width="1.2"/>
        <rect x="56" y="6" width="48" height="10" fill="#8a5a34" stroke="#1b1d22" stroke-width="1.2"/>
        ${[22, 34, 46, 58, 70].flatMap((y) => [66, 78, 90].map((x) => `<rect x="${x}" y="${y}" width="6" height="7" fill="#f2b552" opacity="${y === 22 ? 1 : lit * 0.8}"/>`)).join("")}
        <rect x="20" y="58" width="36" height="32" fill="#6b5a4a" stroke="#1b1d22"/><rect x="104" y="52" width="40" height="38" fill="#5a4a3a" stroke="#1b1d22"/>
        <text x="80" y="5" font-family="Cormorant SC, serif" font-size="6" fill="#f2b552" text-anchor="middle">TORNI</text>`;
      break;
    case "ekberg":
      body = `<rect x="18" y="20" width="124" height="70" fill="#e4d6bc" stroke="#1b1d22" stroke-width="1.2"/>
        <path d="M14 20 L146 20 L140 32 L20 32Z" fill="#2e5a44" stroke="#1b1d22"/>
        ${[20, 40, 60, 80, 100, 120].map((x) => `<path d="M${x} 32 l10 0 l-5 6Z" fill="#2e5a44"/>`).join("")}
        <rect x="28" y="44" width="48" height="34" fill="#f2b552" opacity="${0.6 + lit * 0.3}" stroke="#1b1d22"/>
        <circle cx="40" cy="70" r="5" fill="#c98a4a"/><circle cx="54" cy="70" r="5" fill="#d9a35a"/><path d="M60 66 l10 0 l-2 8 l-6 0Z" fill="#f6f2ea"/>
        <rect x="92" y="44" width="22" height="46" fill="#4a3424" stroke="#1b1d22"/>
        <text x="80" y="29" font-family="Cormorant SC, serif" font-size="7" fill="#f3ecd8" text-anchor="middle" letter-spacing="2">EKBERG</text>`;
      break;
    default:
      body = `<rect x="30" y="34" width="100" height="56" fill="#cfc6b4" stroke="#1b1d22"/>${[42, 66, 90, 114].map((x) => `<rect x="${x - 4}" y="46" width="12" height="16" fill="#f2b552" opacity="${lit}"/>`).join("")}`;
  }
  const flakes = [...Array(14)].map((_, i) => `<circle cx="${(i * 37) % 160}" cy="${(i * 23) % 80}" r="${i % 3 ? 0.8 : 1.3}" fill="#fff" opacity=".8"/>`).join("");
  return `<svg viewBox="0 0 160 100" xmlns="http://www.w3.org/2000/svg">${g}${body}${snow}${flakes}</svg>`;
}
