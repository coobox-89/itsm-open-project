import { useEffect, useMemo, useRef, useState, type RefObject } from "react";

/* Background honeycomb, built around the sign-in card: small cells grow
   outwards from the card's edges, dense on the right of the page and thinning
   towards the mascot, with a wavy rim around the card and only a few faint cells
   behind its glass edge, so the form stays easy to read. Cells take the colours of the page gradient (blue, violet, magenta,
   orange), each with a little light and depth.

   Kept light on purpose: one canvas, drawn frame by frame only while the hive
   builds (under a second), then left still. No DOM node per cell, no filters,
   nothing that runs after the build-up. Reduced motion draws it at once. */

const R = 24, GAP = 2.5, POP = 0.32, BUILD = 0.85;
const STOPS: [number, [number, number, number]][] = [
  [0, [61, 90, 254]],
  [0.35, [122, 90, 248]],
  [0.62, [255, 46, 126]],
  [0.85, [255, 122, 26]],
  [1, [255, 176, 32]],
];

function mix(t: number): [number, number, number] {
  t = Math.min(1, Math.max(0, t));
  for (let i = 1; i < STOPS.length; i++) {
    const [b, cb] = STOPS[i];
    const [a, ca] = STOPS[i - 1];
    if (t <= b) {
      const k = (t - a) / (b - a);
      return [0, 1, 2].map((j) => Math.round(ca[j] + (cb[j] - ca[j]) * k)) as [number, number, number];
    }
  }
  return STOPS[STOPS.length - 1][1];
}

function hexPath(r: number) {
  const p = new Path2D();
  for (let k = 0; k < 6; k++) {
    const a = (Math.PI / 3) * k - Math.PI / 2;
    if (k) p.lineTo(r * Math.cos(a), r * Math.sin(a));
    else p.moveTo(r * Math.cos(a), r * Math.sin(a));
  }
  p.closePath();
  return p;
}

type Box = { w: number; h: number; card: { l: number; t: number; r: number; b: number } | null };

export function Hive({ around }: { around: RefObject<HTMLElement | null> }) {
  const [box, setBox] = useState<Box>({ w: 0, h: 0, card: null });

  useEffect(() => {
    const measure = () => {
      const el = around.current;
      const host = el?.offsetParent?.closest(".login-bg") as HTMLElement | null;
      const w = host?.clientWidth ?? window.innerWidth;
      const h = host?.scrollHeight ?? window.innerHeight;
      if (!el || !host) return setBox({ w, h, card: null });
      const c = el.getBoundingClientRect(), p = host.getBoundingClientRect();
      setBox({ w, h, card: { l: c.left - p.left, t: c.top - p.top, r: c.right - p.left, b: c.bottom - p.top } });
    };
    measure();
    const ro = new ResizeObserver(measure);
    if (around.current) ro.observe(around.current);
    window.addEventListener("resize", measure);
    return () => {
      ro.disconnect();
      window.removeEventListener("resize", measure);
    };
  }, [around]);

  const cells = useMemo(() => {
    const { w: W, h: H, card } = box;
    if (!W || !H) return [];
    let s = 29;
    const rnd = () => ((s = (s * 16807) % 2147483647) - 1) / 2147483646;
    const cw = Math.sqrt(3) * R;
    const c = card ?? { l: W * 0.62, t: H * 0.15, r: W * 0.9, b: H * 0.85 };
    const narrow = W < 1024;
    const out: { x: number; y: number; fill: string; o: number; d: number; lit: number }[] = [];
    const ghosts: { x: number; y: number; d: number }[] = [];
    for (let row = -1; row * R * 1.5 < H + R; row++) {
      for (let col = -1; col * cw < W + cw; col++) {
        const x = col * cw + (row % 2 ? cw / 2 : 0), y = row * R * 1.5;
        // Distance from the card's edge (0 on the border, negative inside).
        const dx = Math.max(c.l - x, 0, x - c.r), dy = Math.max(c.t - y, 0, y - c.b);
        const dist = Math.hypot(dx, dy);
        const sd = dist > 0 ? dist : -Math.min(x - c.l, c.r - x, y - c.t, c.b - y);
        // An organic, wavy rim instead of a rectangle: the hive reaches the card
        // in places and keeps away elsewhere.
        const n = 0.5 + 0.5 * (Math.sin(x / 53 + y / 71) * 0.6 + Math.sin(x / 23 - y / 31) * 0.4);
        const rim = -6 + n * 52;
        if (sd < rim) {
          // A few faint cells behind the glass near its edge, never across the fields.
          if (sd > -46 && rnd() < 0.2) ghosts.push({ x, y, d: 0.3 + rnd() * 0.5 });
          continue;
        }
        // Solid to the right of the card's left edge, scattered beyond a wavy frontier.
        const reach = narrow ? 150 : 260 + Math.sin(y / 90) * 50 + Math.sin(y / 37) * 22;
        const left = x < c.l ? c.l - x : 0;
        const depth = narrow ? 1 - dist / reach : 1 - left / reach;
        const keep = depth > 0.6 ? rnd() > 0.22 : depth > 0 ? rnd() < depth * 1.1 : false;
        if (!keep) continue;
        const t = 0.12 + (y / H) * 0.62 + ((W - x) / W) * 0.2 + (rnd() - 0.5) * 0.14;
        const [r, g, b] = mix(t);
        const lit = rnd();
        const k = 0.4 + lit * 0.5;
        out.push({
          x, y,
          fill: `rgb(${Math.round(r * k)},${Math.round(g * k)},${Math.round(b * k)})`,
          o: 0.5 + Math.min(1, depth) * 0.25 + lit * 0.2,
          d: 0, // set below
          lit,
        });
      }
    }
    for (const g of ghosts) {
      const lit = rnd();
      const [r, gg, b] = mix(0.12 + (g.y / H) * 0.62 + ((W - g.x) / W) * 0.2);
      out.push({ x: g.x, y: g.y, fill: `rgb(${r},${gg},${b})`, o: 0.22 + lit * 0.14, d: g.d, lit: lit * 0.3 });
    }
    // Build-up from right to left that speeds up: a few single cells first,
    // then more and more at once until the whole structure is in place.
    const order = out.map((o, i) => ({ i, k: Math.min(o.x, W - cw) + (rnd() - 0.5) * 160 })).sort((a, b) => b.k - a.k);
    const N = order.length, FIRST = 4;
    order.forEach(({ i }, rank) => {
      out[i].d = rank < FIRST ? rank * 0.07 : FIRST * 0.07 + (BUILD - FIRST * 0.07) * Math.pow((rank - FIRST) / Math.max(1, N - FIRST), 0.5);
    });
    return out;
  }, [box]);

  const canvas = useRef<HTMLCanvasElement>(null);
  const built = useRef(false);
  useEffect(() => {
    const cv = canvas.current, ctx = cv?.getContext("2d");
    if (!cv || !ctx || !cells.length) return;
    const dpr = Math.min(2, window.devicePixelRatio || 1);
    cv.width = Math.round(box.w * dpr);
    cv.height = Math.round(box.h * dpr);
    const inner = hexPath(R - GAP), rim = hexPath(R - GAP - 2);
    // Shared bevel: light from the top, shade at the bottom.
    const bevel = ctx.createLinearGradient(0, -R, R * 0.6, R);
    bevel.addColorStop(0, "rgba(255,255,255,0.3)");
    bevel.addColorStop(0.45, "rgba(255,255,255,0.04)");
    bevel.addColorStop(1, "rgba(5,6,26,0.35)");
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    const end = Math.max(...cells.map((c) => c.d)) + POP;
    let raf = 0, t0 = 0;
    const draw = (t: number) => {
      ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.clearRect(0, 0, cv.width, cv.height);
      for (const c of cells) {
        const p = Math.min(1, Math.max(0, (t - c.d) / POP));
        if (p <= 0) continue;
        // Ease out with a small overshoot; each cell slides in from the right.
        const q = p - 1, e = 1 + 2.2 * q * q * q + 1.2 * q * q;
        const sc = 0.3 + 0.7 * e, rot = (-Math.PI / 6) * (1 - p), cos = Math.cos(rot) * sc * dpr, sin = Math.sin(rot) * sc * dpr;
        ctx.setTransform(cos, sin, -sin, cos, (c.x + 28 * (1 - p)) * dpr, c.y * dpr);
        const a = Math.min(1, p / 0.6);
        ctx.globalAlpha = c.o * a;
        ctx.fillStyle = c.fill;
        ctx.fill(inner);
        ctx.globalAlpha = a;
        ctx.fillStyle = bevel;
        ctx.fill(inner);
        ctx.globalAlpha = (0.06 + c.lit * 0.14) * a;
        ctx.strokeStyle = "#fff";
        ctx.stroke(rim);
      }
      ctx.globalAlpha = 1;
    };
    // Animate once; later redraws (resize, card size) are instant.
    if (reduce || built.current) {
      draw(end);
      return;
    }
    const tick = (now: number) => {
      if (!t0) t0 = now;
      const t = (now - t0) / 1000;
      draw(t);
      if (t < end) raf = requestAnimationFrame(tick);
      else built.current = true;
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [cells, box.w, box.h]);

  if (!box.w) return null;
  return <canvas ref={canvas} className="pointer-events-none absolute left-0 top-0" style={{ width: box.w, height: box.h }} aria-hidden />;
}
