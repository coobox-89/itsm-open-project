import { useEffect, useRef } from "react";

/* The Alveo mascot: a bee in attack pose, abdomen curled under the body so
   the sting points forward. The abdomen is generated along a Bézier "spine",
   which also carries the light that runs from the tail to the sting tip. */

type Pt = [number, number];
const P0: Pt = [270, 300];
const P1: Pt = [168, 352];
const P2: Pt = [200, 478];
const P3: Pt = [318, 494];

function bez(t: number): Pt {
  const u = 1 - t;
  const a = u * u * u, b = 3 * u * u * t, c = 3 * u * t * t, d = t * t * t;
  return [a * P0[0] + b * P1[0] + c * P2[0] + d * P3[0], a * P0[1] + b * P1[1] + c * P2[1] + d * P3[1]];
}

function tangent(t: number): Pt {
  const u = 1 - t;
  const x = 3 * u * u * (P1[0] - P0[0]) + 6 * u * t * (P2[0] - P1[0]) + 3 * t * t * (P3[0] - P2[0]);
  const y = 3 * u * u * (P1[1] - P0[1]) + 6 * u * t * (P2[1] - P1[1]) + 3 * t * t * (P3[1] - P2[1]);
  const l = Math.hypot(x, y) || 1;
  return [x / l, y / l];
}

// Half-width of the abdomen: full near the waist, tapering to the sting.
function width(t: number) {
  const swell = 0.66 + 0.34 * Math.sin((Math.min(1, t / 0.32) * Math.PI) / 2);
  return 6 + 50 * Math.pow(1 - t, 0.62) * swell;
}

function side(t: number, s: 1 | -1): Pt {
  const p = bez(t), [dx, dy] = tangent(t), w = width(t);
  return [p[0] - dy * w * s, p[1] + dx * w * s];
}

const f = (p: Pt) => `${p[0].toFixed(1)},${p[1].toFixed(1)}`;

// Control point that bows a cross-section towards the tip, so stripes read as rings.
function bow(t: number): Pt {
  const p = bez(t), d = tangent(t), w = width(t) * 0.42;
  return [p[0] + d[0] * w, p[1] + d[1] * w];
}

function band(a: number, b: number, steps = 28) {
  const fwd: Pt[] = [], back: Pt[] = [];
  for (let i = 0; i <= steps; i++) {
    const t = a + ((b - a) * i) / steps;
    fwd.push(side(t, 1));
    back.push(side(t, -1));
  }
  back.reverse();
  return `M${fwd.map(f).join("L")}Q${f(bow(b))} ${f(back[0])}L${back.slice(1).map(f).join("L")}Q${f(bow(a))} ${f(fwd[0])}Z`;
}

function line(fn: (t: number) => Pt, a: number, b: number, steps = 40) {
  const pts: Pt[] = [];
  for (let i = 0; i <= steps; i++) pts.push(fn(a + ((b - a) * i) / steps));
  return `M${pts.map(f).join("L")}`;
}

const ABDOMEN = band(0, 1, 60);
// Specular highlight on the outer curve of the abdomen.
const SHEEN = line((t) => {
  const p = bez(t), [dx, dy] = tangent(t), w = width(t) * 0.5;
  return [p[0] - dy * w, p[1] + dx * w];
}, 0.08, 0.8);
const STRIPES = [
  [0.16, 0.29],
  [0.4, 0.52],
  [0.63, 0.73],
  [0.82, 0.9],
].map(([a, b]) => band(a, b));

const tip = bez(1);
const dir = tangent(1);
const nrm: Pt = [-dir[1], dir[0]];
const STING_TIP: Pt = [tip[0] + dir[0] * 74, tip[1] + dir[1] * 74];
const STING = `M${f([tip[0] + nrm[0] * 7, tip[1] + nrm[1] * 7])}Q${f([tip[0] + dir[0] * 40 + nrm[0] * 3, tip[1] + dir[1] * 40 + nrm[1] * 3])} ${f(STING_TIP)}Q${f([
  tip[0] + dir[0] * 40 - nrm[0] * 3,
  tip[1] + dir[1] * 40 - nrm[1] * 3,
])} ${f([tip[0] - nrm[0] * 7, tip[1] - nrm[1] * 7])}Z`;

// The light path: along the spine, then on to the very tip of the sting.
const SPINE = (() => {
  const pts: Pt[] = [];
  for (let i = 0; i <= 40; i++) pts.push(bez(0.04 + (0.96 * i) / 40));
  pts.push(STING_TIP);
  return `M${pts.map(f).join("L")}`;
})();

// Fuzz around the thorax, from a fixed seed so it never changes between renders.
const FUZZ = (() => {
  let s = 11;
  const r = () => ((s = (s * 16807) % 2147483647) - 1) / 2147483646;
  const out: { x1: number; y1: number; x2: number; y2: number; o: number }[] = [];
  for (let i = 0; i < 70; i++) {
    const a = (i / 70) * Math.PI * 2 + r() * 0.08;
    const rx = 74, ry = 64, rot = (-14 * Math.PI) / 180;
    const ex = Math.cos(a) * rx, ey = Math.sin(a) * ry;
    const x = 318 + ex * Math.cos(rot) - ey * Math.sin(rot);
    const y = 262 + ex * Math.sin(rot) + ey * Math.cos(rot);
    const len = 5 + r() * 9;
    const ox = Math.cos(a + rot), oy = Math.sin(a + rot);
    out.push({ x1: x - ox * 3, y1: y - oy * 3, x2: x + ox * len, y2: y + oy * len, o: 0.35 + r() * 0.5 });
  }
  return out;
})();

export const BEE_STING_TIP = STING_TIP;

export function Bee({ className = "" }: { className?: string }) {
  return (
    <svg viewBox="80 40 470 540" className={className} role="img" aria-label="La mascotte di Alveo: un'ape pronta a pungere">
      <defs>
        <radialGradient id="b-thorax" cx="0.42" cy="0.3" r="0.78">
          <stop offset="0" stopColor="#ffe08a" />
          <stop offset="0.38" stopColor="#ffb020" />
          <stop offset="0.75" stopColor="#f2711c" />
          <stop offset="1" stopColor="#7c2d12" />
        </radialGradient>
        <linearGradient id="b-abdomen" x1="0.1" y1="0" x2="0.8" y2="1">
          <stop offset="0" stopColor="#ffc53d" />
          <stop offset="0.5" stopColor="#ff9a1f" />
          <stop offset="1" stopColor="#d9480f" />
        </linearGradient>
        <linearGradient id="b-stripe" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#1b2140" />
          <stop offset="1" stopColor="#080b17" />
        </linearGradient>
        <linearGradient id="b-rim" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#7a5af8" />
          <stop offset="0.5" stopColor="#ff2e7e" />
          <stop offset="1" stopColor="#3d5afe" />
        </linearGradient>
        <radialGradient id="b-head" cx="0.4" cy="0.3" r="0.8">
          <stop offset="0" stopColor="#3a4170" />
          <stop offset="0.6" stopColor="#151a33" />
          <stop offset="1" stopColor="#05070f" />
        </radialGradient>
        <radialGradient id="b-eye" cx="0.35" cy="0.3" r="0.9">
          <stop offset="0" stopColor="#9fb0ff" />
          <stop offset="0.35" stopColor="#3d5afe" />
          <stop offset="0.75" stopColor="#1a1f4d" />
          <stop offset="1" stopColor="#07091a" />
        </radialGradient>
        <linearGradient id="b-wing" x1="1" y1="1" x2="0" y2="0">
          <stop offset="0" stopColor="#ffffff" stopOpacity="0.55" />
          <stop offset="0.45" stopColor="#9fb0ff" stopOpacity="0.28" />
          <stop offset="1" stopColor="#ff2e7e" stopOpacity="0.16" />
        </linearGradient>
        <linearGradient id="b-sting" x1="0" y1="0" x2="1" y2="0">
          <stop offset="0" stopColor="#1b2140" />
          <stop offset="0.7" stopColor="#4b5590" />
          <stop offset="1" stopColor="#e6ebff" />
        </linearGradient>
        <linearGradient id="b-sweep" x1="0" y1="0" x2="1" y2="0">
          <stop offset="0" stopColor="#fff7d6" stopOpacity="0" />
          <stop offset="0.5" stopColor="#ffffff" />
          <stop offset="1" stopColor="#fff7d6" stopOpacity="0" />
        </linearGradient>
        <radialGradient id="b-glint" cx="0.5" cy="0.5" r="0.5">
          <stop offset="0" stopColor="#ffffff" />
          <stop offset="0.25" stopColor="#fff1c2" stopOpacity="0.9" />
          <stop offset="1" stopColor="#ff2e7e" stopOpacity="0" />
        </radialGradient>
        <clipPath id="b-tail">
          <path d={ABDOMEN} />
          <path d={STING} />
        </clipPath>
        <filter id="b-soft" x="-20%" y="-20%" width="140%" height="140%">
          <feGaussianBlur stdDeviation="5" />
        </filter>
        <filter id="b-glow" x="-100%" y="-100%" width="300%" height="300%">
          <feGaussianBlur stdDeviation="3" result="b" />
          <feMerge>
            <feMergeNode in="b" />
            <feMergeNode in="SourceGraphic" />
          </feMerge>
        </filter>
      </defs>

      <g className="bee-body">
        {/* Hind wings (behind the body) */}
        <g className="bee-wing bee-wing-back" style={{ transformOrigin: "298px 214px" }}>
          <path d="M296,214 C250,168 176,160 150,196 C134,222 214,246 296,214Z" fill="url(#b-wing)" stroke="#dfe5ff" strokeOpacity="0.45" strokeWidth="1.5" />
        </g>

        {/* Legs */}
        <g fill="none" stroke="#0b0f22" strokeLinecap="round" strokeLinejoin="round">
          <path d="M338,312 L368,352 L410,366" strokeWidth="7" />
          <path d="M410,366 L432,372" strokeWidth="4" />
          <path d="M306,322 L304,372 L338,402" strokeWidth="7" />
          <path d="M338,402 L352,416" strokeWidth="4" />
          <path d="M276,314 L240,350 L246,398" strokeWidth="6" />
        </g>

        {/* Abdomen, curled forward */}
        <path d={ABDOMEN} fill="url(#b-abdomen)" />
        {STRIPES.map((d, i) => (
          <path key={i} d={d} fill="url(#b-stripe)" />
        ))}
        <g clipPath="url(#b-tail)">
          <path d={ABDOMEN} fill="none" stroke="#2a0a00" strokeOpacity="0.5" strokeWidth="34" filter="url(#b-soft)" />
          <path d={SHEEN} fill="none" stroke="#fff3c4" strokeOpacity="0.45" strokeWidth="9" strokeLinecap="round" filter="url(#b-soft)" />
        </g>
        <path d={ABDOMEN} fill="none" stroke="url(#b-rim)" strokeWidth="5" strokeOpacity="0.85" clipPath="url(#b-tail)" />
        <path d={STING} fill="url(#b-sting)" />

        {/* Light running from the tail to the sting */}
        <g clipPath="url(#b-tail)">
          <path d={SPINE} className="bee-sweep" pathLength={100} fill="none" stroke="#fff6d8" strokeWidth="60" strokeLinecap="round" filter="url(#b-soft)" opacity="0.75" />
          <path d={SPINE} className="bee-sweep" pathLength={100} fill="none" stroke="#ffffff" strokeWidth="10" strokeLinecap="round" filter="url(#b-soft)" />
        </g>

        {/* Thorax with fuzz */}
        <g stroke="#ffc94d" strokeLinecap="round" strokeWidth="2.2">
          {FUZZ.map((h, i) => (
            <line key={i} x1={h.x1} y1={h.y1} x2={h.x2} y2={h.y2} strokeOpacity={h.o} />
          ))}
        </g>
        <ellipse cx="318" cy="262" rx="74" ry="64" transform="rotate(-14 318 262)" fill="url(#b-thorax)" />
        <path d="M262,236 C292,214 344,208 372,226" fill="none" stroke="#1b2140" strokeOpacity="0.55" strokeWidth="9" strokeLinecap="round" />
        <ellipse cx="300" cy="234" rx="26" ry="12" transform="rotate(-20 300 234)" fill="#fff6d8" opacity="0.35" />

        {/* Head */}
        <circle cx="408" cy="222" r="47" fill="url(#b-head)" />
        <circle cx="408" cy="222" r="47" fill="none" stroke="url(#b-rim)" strokeWidth="3" strokeOpacity="0.7" />
        <ellipse cx="424" cy="210" rx="22" ry="31" transform="rotate(-18 424 210)" fill="url(#b-eye)" />
        <ellipse cx="431" cy="196" rx="6.5" ry="4.5" transform="rotate(-30 431 196)" fill="#fff" opacity="0.9" />
        <circle cx="418" cy="224" r="2.4" fill="#fff" opacity="0.55" />
        <path d="M440,252 C452,258 456,268 448,276" fill="none" stroke="#05070f" strokeWidth="5" strokeLinecap="round" />

        {/* Antennae */}
        <g className="bee-antennae" style={{ transformOrigin: "412px 182px" }} fill="none" stroke="#0b0f22" strokeLinecap="round" strokeWidth="4.5">
          <path d="M422,182 C432,146 458,120 492,118" />
          <path d="M404,180 C406,142 424,112 452,100" />
          <circle cx="494" cy="118" r="6" fill="#0b0f22" />
          <circle cx="454" cy="99" r="6" fill="#0b0f22" />
        </g>

        {/* Fore wings (in front) */}
        <g className="bee-wing" style={{ transformOrigin: "304px 206px" }}>
          <path
            d="M304,206 C276,118 206,58 146,80 C102,98 140,176 304,206Z"
            fill="url(#b-wing)"
            stroke="#eef1ff"
            strokeOpacity="0.6"
            strokeWidth="1.6"
          />
          <path d="M300,200 C258,150 206,112 160,98 M294,204 C246,180 196,164 150,150 M282,196 C240,130 214,104 196,84" fill="none" stroke="#ffffff" strokeOpacity="0.35" strokeWidth="1.2" />
        </g>
      </g>

      {/* Star glint on the tip of the sting */}
      <g transform={`translate(${STING_TIP[0].toFixed(1)} ${STING_TIP[1].toFixed(1)})`}>
        <g className="bee-glint">
          <circle r="34" fill="url(#b-glint)" opacity="0.8" />
          <path d="M0,-40 C2,-6 6,-2 40,0 C6,2 2,6 0,40 C-2,6 -6,2 -40,0 C-6,-2 -2,-6 0,-40Z" fill="#fff" filter="url(#b-glow)" />
          <path d="M0,-18 C1,-3 3,-1 18,0 C3,1 1,3 0,18 C-1,3 -3,1 -18,0 C-3,-1 -1,-3 0,-18Z" fill="#fff" transform="rotate(45)" opacity="0.85" />
        </g>
      </g>
    </svg>
  );
}

/* The swarm: tiny, soft, barely recognisable bees circling the protagonist
   on drifting orbits. Drawn on a canvas so hundreds of them stay smooth. */
export function Swarm({ anchor }: { anchor: React.RefObject<HTMLElement | null> }) {
  const ref = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const c = ref.current;
    if (!c) return;
    const ctx = c.getContext("2d");
    if (!ctx) return;
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    let raf = 0;
    let w = 0, h = 0, dpr = 1;
    let cx = 0, cy = 0, scale = 1;
    const pointer = { x: 0, y: 0 };
    // Mostly honey tones, a few warm pink and violet glints from the background.
    const tints = ["255,190,70", "255,176,40", "255,214,120", "255,190,70", "255,150,60", "255,110,120", "190,170,255"];
    let seed = 7;
    const rnd = () => ((seed = (seed * 16807) % 2147483647) - 1) / 2147483646;
    const N = window.innerWidth < 700 ? 90 : 190;
    const bees = Array.from({ length: N }, () => {
      const z = rnd();
      return {
        phase: rnd() * Math.PI * 2,
        speed: (0.18 + rnd() * 0.35) * (rnd() < 0.5 ? 1 : -1) * 0.6 + 0.12,
        radius: 0.62 + Math.pow(rnd(), 1.6) * 1.05,
        tilt: (rnd() - 0.5) * 0.7,
        squash: 0.32 + rnd() * 0.28,
        wobble: rnd() * 10,
        z,
        size: 0.9 + z * 2.2,
        tint: tints[Math.floor(rnd() * tints.length)],
        x: 0,
        y: 0,
        vx: 0,
        vy: 0,
        init: false,
      };
    });

    const measure = () => {
      dpr = Math.min(2, window.devicePixelRatio || 1);
      w = c.clientWidth;
      h = c.clientHeight;
      c.width = w * dpr;
      c.height = h * dpr;
      const a = anchor.current?.getBoundingClientRect();
      const ca = c.getBoundingClientRect();
      if (a) {
        cx = a.left - ca.left + a.width * 0.52;
        cy = a.top - ca.top + a.height * 0.5;
        scale = Math.max(120, a.width * 0.55);
      } else {
        cx = w * 0.35;
        cy = h * 0.5;
        scale = Math.min(w, h) * 0.35;
      }
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(c);
    if (anchor.current) ro.observe(anchor.current);
    const onMove = (e: PointerEvent) => {
      pointer.x = e.clientX / window.innerWidth - 0.5;
      pointer.y = e.clientY / window.innerHeight - 0.5;
    };
    window.addEventListener("pointermove", onMove);

    let last = performance.now();
    const frame = (now: number) => {
      const dt = Math.min(0.05, (now - last) / 1000);
      last = now;
      const t = now / 1000;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, w, h);
      ctx.globalCompositeOperation = "lighter";
      // The whole swarm breathes and drifts slowly around the bee.
      const gx = cx + Math.sin(t * 0.21) * scale * 0.12;
      const gy = cy + Math.cos(t * 0.17) * scale * 0.08;
      const spin = t * 0.05;
      for (const b of bees) {
        b.phase += b.speed * dt * (1 + 0.25 * Math.sin(t * 0.4 + b.wobble));
        const r = scale * b.radius * (1 + 0.08 * Math.sin(t * 0.7 + b.wobble));
        const ox = Math.cos(b.phase) * r, oy = Math.sin(b.phase) * r * b.squash;
        const a = b.tilt + spin;
        const px = pointer.x * 40 * (b.z - 0.3), py = pointer.y * 28 * (b.z - 0.3);
        const tx = gx + ox * Math.cos(a) - oy * Math.sin(a) + Math.sin(t * 3 + b.wobble) * 6 + px;
        const ty = gy + ox * Math.sin(a) + oy * Math.cos(a) + Math.cos(t * 2.6 + b.wobble) * 5 + py;
        if (!b.init) {
          b.x = tx;
          b.y = ty;
          b.init = true;
        }
        // Spring towards the moving target: velocity gives each bee a heading.
        b.vx += (tx - b.x) * 6 * dt;
        b.vy += (ty - b.y) * 6 * dt;
        b.vx *= 0.9;
        b.vy *= 0.9;
        b.x += b.vx * dt * 10;
        b.y += b.vy * dt * 10;
        const sp = Math.hypot(b.vx, b.vy) || 1;
        const hx = b.vx / sp, hy = b.vy / sp;
        const alpha = 0.14 + b.z * 0.46;
        const s = b.size;
        // Motion streak
        const trail = Math.min(26, 6 + sp * 0.18) * (0.6 + b.z);
        const g = ctx.createLinearGradient(b.x, b.y, b.x - hx * trail, b.y - hy * trail);
        g.addColorStop(0, `rgba(${b.tint},${alpha * 0.7})`);
        g.addColorStop(1, `rgba(${b.tint},0)`);
        ctx.strokeStyle = g;
        ctx.lineWidth = s * 0.9;
        ctx.lineCap = "round";
        ctx.beginPath();
        ctx.moveTo(b.x, b.y);
        ctx.lineTo(b.x - hx * trail, b.y - hy * trail);
        ctx.stroke();
        // Body, with a soft halo so it reads as a blur rather than a dot
        ctx.fillStyle = `rgba(${b.tint},${alpha * 0.22})`;
        ctx.beginPath();
        ctx.ellipse(b.x, b.y, s * 3.2, s * 2.2, Math.atan2(hy, hx), 0, Math.PI * 2);
        ctx.fill();
        ctx.fillStyle = `rgba(${b.tint},${alpha})`;
        ctx.beginPath();
        ctx.ellipse(b.x, b.y, s * 1.5, s, Math.atan2(hy, hx), 0, Math.PI * 2);
        ctx.fill();
        // Flickering wings, just a shimmer
        const flap = 0.5 + 0.5 * Math.sin(t * 60 + b.wobble * 7);
        ctx.fillStyle = `rgba(220,228,255,${alpha * 0.45 * flap})`;
        ctx.beginPath();
        ctx.ellipse(b.x - hy * s * 1.2, b.y + hx * s * 1.2, s * 1.1, s * 0.55, Math.atan2(hy, hx) + 0.6, 0, Math.PI * 2);
        ctx.ellipse(b.x + hy * s * 1.2, b.y - hx * s * 1.2, s * 1.1, s * 0.55, Math.atan2(hy, hx) - 0.6, 0, Math.PI * 2);
        ctx.fill();
      }
      if (!reduce) raf = requestAnimationFrame(frame);
    };
    raf = requestAnimationFrame(frame);
    return () => {
      cancelAnimationFrame(raf);
      ro.disconnect();
      window.removeEventListener("pointermove", onMove);
    };
  }, [anchor]);
  return <canvas ref={ref} className="pointer-events-none absolute inset-0 h-full w-full" aria-hidden />;
}
