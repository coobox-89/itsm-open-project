import { useEffect, useRef } from "react";
import ape from "./assets/alveo/ape.webp";
import apePungiglione from "./assets/alveo/ape-pungiglione.webp";

/* The Alveo mascot, from the approved artwork. Two layers cut from it:
   the bee and the sting on its own (so it can withdraw and strike); the
   violet mesh light is clipped to the traced abdomen, behind the fists. Coordinates are the artwork's
   pixels; the files are 3× for sharp rendering. One 4.2 s cycle in CSS. */

// Honeycomb mesh for the violet light, over the abdomen and the sting.
const MESH = (() => {
  const r = 5.5, w = Math.sqrt(3) * r, out: string[] = [];
  for (let row = 0; row < 30; row++) {
    for (let col = 0; col < 14; col++) {
      const cx = 200 + col * w + (row % 2 ? w / 2 : 0), cy = 214 + row * r * 1.5;
      const pts = Array.from({ length: 6 }, (_, k) => {
        const a = (Math.PI / 3) * k + Math.PI / 6;
        return `${(cx + r * Math.cos(a)).toFixed(1)},${(cy + r * Math.sin(a)).toFixed(1)}`;
      });
      out.push(`M${pts.join("L")}Z`);
    }
  }
  return out.join("");
})();

const TIP = { x: 288.5, y: 358 };

export function Bee({ className = "" }: { className?: string }) {
  return (
    <svg viewBox="18 34 394 330" className={className} overflow="visible" role="img" aria-label="La mascotte di Alveo: un'ape decisa che carica con il pugno avanti, pronta a pungere">
      <defs>
        <mask id="a-sweep" maskUnits="userSpaceOnUse" x="0" y="150" width="420" height="260">
          <rect className="bee-band" x="150" y="170" width="200" height="56" fill="url(#a-band)" />
        </mask>
        {/* The abdomen alone, traced on the artwork: the light never crosses the fists */}
        <clipPath id="a-body">
          <path d="M253.7,218.7 L268.3,216.7 L285.0,222.7 L295.0,232.7 L299.0,246.0 L300.3,262.7 L298.7,279.3 L295.0,292.7 L290.0,304.3 L285.0,314.3 L275.7,321.3 L263.3,325.3 L250.0,321.3 L238.3,314.7 L226.7,304.7 L216.3,294.0 L207.7,282.0 L203.7,269.3 L205.0,263.3 L212.3,258.0 L221.0,253.3 L232.3,250.3 L243.7,246.7 L250.3,240.0 L252.7,229.3Z" />
        </clipPath>
        {/* Region below the socket: a withdrawing sting disappears into the body */}
        <clipPath id="a-socket">
          <path d="M246,298 L262,291 L280,293 L298,302 L340,330 L340,410 L200,410 L236,318Z" />
        </clipPath>
        <linearGradient id="a-band" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#fff" stopOpacity="0" />
          <stop offset="0.5" stopColor="#fff" />
          <stop offset="1" stopColor="#fff" stopOpacity="0" />
        </linearGradient>
        <linearGradient id="a-sting-light" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#c4b5fd" stopOpacity="0" />
          <stop offset="0.6" stopColor="#c4b5fd" />
          <stop offset="1" stopColor="#ffffff" />
        </linearGradient>
        <radialGradient id="a-glint" cx="0.5" cy="0.5" r="0.5">
          <stop offset="0" stopColor="#ffffff" />
          <stop offset="0.3" stopColor="#e4d8ff" stopOpacity="0.95" />
          <stop offset="0.65" stopColor="#8b5cf6" stopOpacity="0.45" />
          <stop offset="1" stopColor="#7a5af8" stopOpacity="0" />
        </radialGradient>
        <filter id="a-glow" x="-50%" y="-50%" width="200%" height="200%">
          <feGaussianBlur stdDeviation="1.6" result="b" />
          <feMerge>
            <feMergeNode in="b" />
            <feMergeNode in="SourceGraphic" />
          </feMerge>
        </filter>
        <filter id="a-soft" x="-50%" y="-50%" width="200%" height="200%">
          <feGaussianBlur stdDeviation="2.5" />
        </filter>
      </defs>

      <g className="bee-lunge">
        <g className="bee-body">
          <image href={ape} x="24.67" y="40.67" width="380.67" height="319.33" />

          {/* The sting, withdrawing into its socket and striking */}
          <g clipPath="url(#a-socket)">
            <g className="bee-sting">
              <image href={apePungiglione} x="250.33" y="293.33" width="40.67" height="66" />
              <path className="bee-sting-light" d="M268,300 L288.5,358" stroke="url(#a-sting-light)" strokeWidth="5" strokeLinecap="round" filter="url(#a-soft)" />
            </g>
          </g>

          {/* Violet mesh light running down the abdomen */}
          <g clipPath="url(#a-body)">
            <g mask="url(#a-sweep)">
              <rect x="150" y="200" width="200" height="180" fill="#8b5cf6" opacity="0.55" />
              <path d={MESH} fill="none" stroke="#e9e2ff" strokeWidth="1.1" filter="url(#a-glow)" />
            </g>
          </g>

          {/* White and violet glint on the tip, moving with the sting */}
          <g className="bee-sting">
            <g transform={`translate(${TIP.x} ${TIP.y})`}>
              <g className="bee-glint">
                <circle r="30" fill="url(#a-glint)" />
                <path d="M0,-26 C1,-4 4,-1 26,0 C4,1 1,4 0,26 C-1,4 -4,1 -26,0 C-4,-1 -1,-4 0,-26Z" fill="#fff" filter="url(#a-glow)" />
                <path d="M0,-12 C0.5,-2 2,-0.5 12,0 C2,0.5 0.5,2 0,12 C-0.5,2 -2,0.5 -12,0 C-2,-0.5 -0.5,-2 0,-12Z" fill="#ddd0ff" transform="rotate(45)" />
              </g>
            </g>
          </g>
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
