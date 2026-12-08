// Gentle snowfall behind everything. Light on battery: few flakes, paused when hidden.
export function startSnow(canvas: HTMLCanvasElement) {
  const ctx = canvas.getContext("2d");
  if (!ctx || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  let w = 0, hgt = 0;
  const resize = () => {
    const d = Math.min(devicePixelRatio || 1, 2);
    w = canvas.width = innerWidth * d;
    hgt = canvas.height = innerHeight * d;
  };
  resize();
  addEventListener("resize", resize);
  const flakes = Array.from({ length: 70 }, () => ({ x: Math.random(), y: Math.random(), r: 0.6 + Math.random() * 1.8, s: 0.2 + Math.random() * 0.5, p: Math.random() * 6 }));
  let last = performance.now();
  const tick = (t: number) => {
    const dt = Math.min(50, t - last) / 16;
    last = t;
    ctx.clearRect(0, 0, w, hgt);
    ctx.fillStyle = "rgba(255,255,255,0.75)";
    for (const f of flakes) {
      f.y += (f.s * dt) / hgt * 3 * (devicePixelRatio || 1);
      f.p += 0.01 * dt;
      if (f.y > 1.02) { f.y = -0.02; f.x = Math.random(); }
      const x = (f.x + Math.sin(f.p) * 0.01) * w;
      ctx.beginPath();
      ctx.arc(x, f.y * hgt, f.r * (devicePixelRatio || 1), 0, 6.283);
      ctx.fill();
    }
    if (!document.hidden) requestAnimationFrame(tick);
  };
  document.addEventListener("visibilitychange", () => { if (!document.hidden) { last = performance.now(); requestAnimationFrame(tick); } });
  requestAnimationFrame(tick);
}
