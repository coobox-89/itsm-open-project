import { useEffect, useMemo, useState, type RefObject } from "react";

/* Background honeycomb, built around the sign-in card: small cells grow
   outwards from the card's edges, dense on the right of the page and thinning
   towards the mascot, with a wavy rim around the card and only a few faint cells
   behind its glass edge, so the form stays easy to read. Cells take the colours of the page gradient (blue, violet, magenta,
   orange), each with a little light and depth. Drawn in screen pixels. */

const R = 21, GAP = 2.5;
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

function hex(cx: number, cy: number, r: number) {
  return Array.from({ length: 6 }, (_, k) => {
    const a = (Math.PI / 3) * k - Math.PI / 2;
    return `${(cx + r * Math.cos(a)).toFixed(1)},${(cy + r * Math.sin(a)).toFixed(1)}`;
  }).join(" ");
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
    const out: { x: number; y: number; fill: string; o: number; d: number; pulse: boolean; lit: number }[] = [];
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
          if (sd > -46 && rnd() < 0.3) ghosts.push({ x, y, d: 0.3 + rnd() * 0.5 });
          continue;
        }
        // Solid to the right of the card's left edge, scattered beyond a wavy frontier.
        const reach = narrow ? 150 : 260 + Math.sin(y / 90) * 50 + Math.sin(y / 37) * 22;
        const left = x < c.l ? c.l - x : 0;
        const depth = narrow ? 1 - dist / reach : 1 - left / reach;
        const keep = depth > 0.55 ? rnd() > 0.05 : depth > 0 ? rnd() < depth * 1.4 : false;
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
          pulse: rnd() < 0.08,
          lit,
        });
      }
    }
    for (const g of ghosts) {
      const lit = rnd();
      const [r, gg, b] = mix(0.12 + (g.y / H) * 0.62 + ((W - g.x) / W) * 0.2);
      out.push({ x: g.x, y: g.y, fill: `rgb(${r},${gg},${b})`, o: 0.22 + lit * 0.14, d: g.d, pulse: false, lit: lit * 0.3 });
    }
    // Build-up from right to left that speeds up: a few single cells first,
    // then more and more at once until the whole structure is in place.
    const order = out.map((o, i) => ({ i, k: Math.min(o.x, W - cw) + (rnd() - 0.5) * 160 })).sort((a, b) => b.k - a.k);
    const N = order.length, FIRST = 6;
    order.forEach(({ i }, rank) => {
      out[i].d = rank < FIRST ? 0.1 + rank * 0.1 : 0.1 + FIRST * 0.1 + 1.1 * Math.pow((rank - FIRST) / Math.max(1, N - FIRST), 0.45);
    });
    return out;
  }, [box]);

  if (!box.w) return null;
  return (
    <svg className="pointer-events-none absolute left-0 top-0" width={box.w} height={box.h} viewBox={`0 0 ${box.w} ${box.h}`} aria-hidden>
      <defs>
        <linearGradient id="hive-bevel" x1="0" y1="0" x2="0.3" y2="1">
          <stop offset="0" stopColor="#ffffff" stopOpacity="0.3" />
          <stop offset="0.45" stopColor="#ffffff" stopOpacity="0.04" />
          <stop offset="1" stopColor="#05061a" stopOpacity="0.35" />
        </linearGradient>
        <filter id="hive-glow" x="-50%" y="-50%" width="200%" height="200%">
          <feGaussianBlur stdDeviation="4" />
        </filter>
      </defs>
      {cells.map((c, i) => (
        <g key={i} className="hive-cell" style={{ animationDelay: `${c.d.toFixed(2)}s`, transformOrigin: `${c.x.toFixed(0)}px ${c.y.toFixed(0)}px` }}>
          <polygon points={hex(c.x, c.y, R - GAP)} fill={c.fill} opacity={c.o} />
          <polygon points={hex(c.x, c.y, R - GAP)} fill="url(#hive-bevel)" />
          <polygon points={hex(c.x, c.y - 0.5, R - GAP - 2)} fill="none" stroke="#ffffff" strokeOpacity={0.06 + c.lit * 0.14} strokeWidth="1" />
          {c.pulse && (
            <polygon
              className="hive-pulse"
              points={hex(c.x, c.y, R - GAP)}
              fill={c.fill.replace(/\d+/g, (v) => String(Math.min(255, Number(v) * 2)))}
              filter="url(#hive-glow)"
              style={{ animationDelay: `${(2 + c.d * 4).toFixed(2)}s` }}
            />
          )}
        </g>
      ))}
    </svg>
  );
}
