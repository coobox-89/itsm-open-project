import { useMemo } from "react";

/* Background honeycomb: it grows from the right edge and thins out towards
   the centre, the cells taking the colours of the page gradient (blue,
   violet, magenta, orange) with some light and depth on each one. */

const W = 1600, H = 1000, R = 44, GAP = 4;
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

export function Hive() {
  const cells = useMemo(() => {
    let s = 29;
    const rnd = () => ((s = (s * 16807) % 2147483647) - 1) / 2147483646;
    const w = Math.sqrt(3) * R, out: { x: number; y: number; c: string; o: number; d: number; pulse: boolean; lit: number }[] = [];
    for (let row = -1; row * R * 1.5 < H + R; row++) {
      for (let col = -1; col * w < W + w; col++) {
        const x = col * w + (row % 2 ? w / 2 : 0), y = row * R * 1.5;
        // Density: solid on the right, scattered at the frontier, none on the left.
        const edge = 880 + Math.sin(y / 140) * 90 + Math.sin(y / 53) * 40;
        const depth = (x - edge) / 260;
        const keep = depth > 0.55 ? rnd() > 0.07 : depth > -0.35 ? rnd() < 0.25 + depth * 0.7 : false;
        if (!keep) continue;
        // Colour follows the diagonal of the page gradient, with a little jitter.
        const t = 0.15 + (y / H) * 0.62 + ((W - x) / W) * 0.18 + (rnd() - 0.5) * 0.16;
        const [r, g, b] = mix(t);
        const lit = rnd();
        const k = 0.42 + lit * 0.5;
        out.push({
          x, y,
          c: `rgb(${Math.round(r * k)},${Math.round(g * k)},${Math.round(b * k)})`,
          o: Math.min(1, 0.55 + Math.max(0, depth) * 0.25 + lit * 0.2),
          d: Math.max(0, (W - x) / W) * 1.6 + rnd() * 0.35,
          pulse: rnd() < 0.12,
          lit,
        });
      }
    }
    return out;
  }, []);

  return (
    <svg className="pointer-events-none absolute inset-0 h-full w-full opacity-60 sm:opacity-100" viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="xMaxYMid slice" aria-hidden>
      <defs>
        <linearGradient id="hive-bevel" x1="0" y1="0" x2="0.3" y2="1">
          <stop offset="0" stopColor="#ffffff" stopOpacity="0.28" />
          <stop offset="0.45" stopColor="#ffffff" stopOpacity="0.04" />
          <stop offset="1" stopColor="#05061a" stopOpacity="0.35" />
        </linearGradient>
        <linearGradient id="hive-fade" x1="0" y1="0" x2="1" y2="0">
          <stop offset="0" stopColor="#fff" stopOpacity="0" />
          <stop offset="0.5" stopColor="#fff" stopOpacity="0.55" />
          <stop offset="0.75" stopColor="#fff" />
        </linearGradient>
        <mask id="hive-mask" maskUnits="userSpaceOnUse" x="0" y="0" width={W} height={H}>
          <rect width={W} height={H} fill="url(#hive-fade)" />
        </mask>
        <filter id="hive-glow" x="-50%" y="-50%" width="200%" height="200%">
          <feGaussianBlur stdDeviation="6" />
        </filter>
      </defs>
      <g mask="url(#hive-mask)">
        {cells.map((c, i) => (
          <g key={i} className="hive-cell" style={{ animationDelay: `${c.d.toFixed(2)}s`, transformOrigin: `${c.x.toFixed(0)}px ${c.y.toFixed(0)}px` }}>
            <polygon points={hex(c.x, c.y, R - GAP)} fill={c.c} opacity={c.o} />
            <polygon points={hex(c.x, c.y, R - GAP)} fill="url(#hive-bevel)" />
            <polygon points={hex(c.x, c.y - 1, R - GAP - 3)} fill="none" stroke="#ffffff" strokeOpacity={0.08 + c.lit * 0.14} strokeWidth="1.5" />
            {c.pulse && (
              <polygon
                className="hive-pulse"
                points={hex(c.x, c.y, R - GAP)}
                fill={c.c.replace(/\d+/g, (v) => String(Math.min(255, Number(v) * 2)))}
                filter="url(#hive-glow)"
                style={{ animationDelay: `${(2 + c.d * 3).toFixed(2)}s` }}
              />
            )}
          </g>
        ))}
      </g>
    </svg>
  );
}
