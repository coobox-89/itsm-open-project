import { useEffect, useRef } from "react";

/* The Alveo mascot: a determined cartoon bee charging forward, fist first,
   with the sting ready. Every animated part is its own group so the motion
   (hover, wing beat, sting retract and strike, the violet mesh light running
   to the tip and the glint) can be timed on one shared 4.2 s cycle in CSS. */

// Honeycomb mesh used by the violet light on the abdomen.
const MESH = (() => {
  const r = 11, w = Math.sqrt(3) * r, out: string[] = [];
  for (let row = 0; row < 26; row++) {
    for (let col = 0; col < 12; col++) {
      const cx = 150 + col * w + (row % 2 ? w / 2 : 0), cy = 330 + row * r * 1.5;
      const pts = Array.from({ length: 6 }, (_, k) => {
        const a = (Math.PI / 3) * k + Math.PI / 6;
        return `${(cx + r * Math.cos(a)).toFixed(1)},${(cy + r * Math.sin(a)).toFixed(1)}`;
      });
      out.push(`M${pts.join("L")}Z`);
    }
  }
  return out.join("");
})();

const ABDOMEN = "M196,372 C176,430 196,512 250,588 C262,604 276,604 286,588 C334,512 346,430 318,368 C290,342 222,342 196,372Z";
const STING = "M254,582 L268,668 L284,582Z";

export function Bee({ className = "" }: { className?: string }) {
  return (
    <svg viewBox="40 0 480 730" className={className} overflow="visible" role="img" aria-label="La mascotte di Alveo: un'ape decisa che carica con il pugno avanti, pronta a pungere">
      <defs>
        <linearGradient id="a-face" x1="0.2" y1="0" x2="0.8" y2="1">
          <stop offset="0" stopColor="#ffe066" />
          <stop offset="0.55" stopColor="#ffc22e" />
          <stop offset="1" stopColor="#ff8f1f" />
        </linearGradient>
        <linearGradient id="a-orange" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#ffd03a" />
          <stop offset="1" stopColor="#ff7a1a" />
        </linearGradient>
        <radialGradient id="a-navy" cx="0.35" cy="0.3" r="0.85">
          <stop offset="0" stopColor="#3a3f8f" />
          <stop offset="0.55" stopColor="#1e2160" />
          <stop offset="1" stopColor="#0d0f33" />
        </radialGradient>
        <radialGradient id="a-iris" cx="0.4" cy="0.35" r="0.7">
          <stop offset="0" stopColor="#9fc2ff" />
          <stop offset="0.6" stopColor="#3d5afe" />
          <stop offset="1" stopColor="#1b237a" />
        </radialGradient>
        <linearGradient id="a-wing" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#e9e4ff" stopOpacity="0.95" />
          <stop offset="0.6" stopColor="#a99bff" stopOpacity="0.6" />
          <stop offset="1" stopColor="#7a5af8" stopOpacity="0.35" />
        </linearGradient>
        <linearGradient id="a-sting" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#ff9a1f" />
          <stop offset="0.6" stopColor="#ffd36b" />
          <stop offset="1" stopColor="#fffbe8" />
        </linearGradient>
        <linearGradient id="a-swoosh" x1="0" y1="1" x2="1" y2="0">
          <stop offset="0" stopColor="#ff7a1a" stopOpacity="0" />
          <stop offset="0.35" stopColor="#ff8a1f" />
          <stop offset="0.7" stopColor="#ff2e7e" stopOpacity="0.8" />
          <stop offset="1" stopColor="#7a5af8" stopOpacity="0" />
        </linearGradient>
        <linearGradient id="a-band" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#fff" stopOpacity="0" />
          <stop offset="0.5" stopColor="#fff" />
          <stop offset="1" stopColor="#fff" stopOpacity="0" />
        </linearGradient>
        <radialGradient id="a-glint" cx="0.5" cy="0.5" r="0.5">
          <stop offset="0" stopColor="#ffffff" />
          <stop offset="0.3" stopColor="#e4d8ff" stopOpacity="0.95" />
          <stop offset="0.65" stopColor="#8b5cf6" stopOpacity="0.45" />
          <stop offset="1" stopColor="#7a5af8" stopOpacity="0" />
        </radialGradient>
        <clipPath id="a-abd">
          <path d={ABDOMEN} />
        </clipPath>
        <clipPath id="a-tail">
          <path d={ABDOMEN} />
          <path d={STING} />
        </clipPath>
        {/* The light: a soft band that travels from the waist to the tip. */}
        <mask id="a-sweep" maskUnits="userSpaceOnUse" x="100" y="300" width="300" height="420">
          <rect className="bee-band" x="100" y="220" width="300" height="150" fill="url(#a-band)" />
        </mask>
        <filter id="a-glow" x="-50%" y="-50%" width="200%" height="200%">
          <feGaussianBlur stdDeviation="4" result="b" />
          <feMerge>
            <feMergeNode in="b" />
            <feMergeNode in="SourceGraphic" />
          </feMerge>
        </filter>
        <filter id="a-blur" x="-50%" y="-50%" width="200%" height="200%">
          <feGaussianBlur stdDeviation="8" />
        </filter>
        <filter id="a-shadow" x="-20%" y="-20%" width="140%" height="140%">
          <feDropShadow dx="0" dy="6" stdDeviation="6" floodColor="#05061a" floodOpacity="0.45" />
        </filter>
      </defs>

      {/* Speed swoosh behind the bee */}
      <path className="bee-swoosh" d="M44,640 C52,500 140,380 300,322 C200,392 128,500 112,640Z" fill="url(#a-swoosh)" opacity="0.9" />
      <path className="bee-swoosh bee-swoosh-2" d="M110,676 C118,560 180,456 290,400 C214,468 170,560 162,676Z" fill="#7a5af8" opacity="0.5" />

      <g className="bee-lunge">
        <g className="bee-body">
        <g filter="url(#a-shadow)">
          {/* Wings */}
          <g className="bee-wing" style={{ transformOrigin: "250px 250px" }}>
            <ellipse cx="200" cy="140" rx="62" ry="118" transform="rotate(-32 200 140)" fill="url(#a-wing)" stroke="#ffffff" strokeOpacity="0.8" strokeWidth="3" />
            <path d="M232,236 C214,182 196,120 168,64" fill="none" stroke="#ffffff" strokeOpacity="0.5" strokeWidth="2.5" strokeLinecap="round" />
          </g>
          <g className="bee-wing bee-wing-back" style={{ transformOrigin: "240px 270px" }}>
            <ellipse cx="150" cy="222" rx="48" ry="92" transform="rotate(-62 150 222)" fill="url(#a-wing)" stroke="#ffffff" strokeOpacity="0.7" strokeWidth="3" />
            <path d="M226,262 C190,246 140,222 92,196" fill="none" stroke="#ffffff" strokeOpacity="0.45" strokeWidth="2.5" strokeLinecap="round" />
          </g>

          {/* Sting: drawn under the abdomen so it can withdraw into it */}
          <g className="bee-sting">
            <path d={STING} fill="url(#a-sting)" stroke="#ff8a1f" strokeWidth="2" strokeLinejoin="round" />
            <path d="M266,600 L268,650" stroke="#fff" strokeOpacity="0.85" strokeWidth="3" strokeLinecap="round" />
          </g>

          {/* Abdomen with stripes */}
          <path d={ABDOMEN} fill="url(#a-orange)" />
          <g clipPath="url(#a-abd)" fill="url(#a-navy)">
            <path d="M150,392 Q260,430 370,388 L370,426 Q260,470 150,430Z" />
            <path d="M150,462 Q260,500 370,458 L370,494 Q260,538 150,498Z" />
            <path d="M150,530 Q260,566 370,526 L370,556 Q260,598 150,562Z" />
            <ellipse cx="226" cy="440" rx="14" ry="70" fill="#fff" opacity="0.22" transform="rotate(-12 226 440)" />
          </g>
          <path d={ABDOMEN} fill="none" stroke="#0d0f33" strokeWidth="5" strokeLinejoin="round" />

          {/* Violet mesh light running to the tip */}
          <g clipPath="url(#a-tail)">
            <g mask="url(#a-sweep)">
              <rect x="100" y="300" width="300" height="400" fill="#8b5cf6" opacity="0.5" />
              <path d={MESH} fill="none" stroke="#e4dcff" strokeWidth="2.6" filter="url(#a-glow)" />
            </g>
          </g>

          {/* Thorax */}
          <ellipse cx="258" cy="334" rx="88" ry="70" transform="rotate(-18 258 334)" fill="url(#a-navy)" stroke="#0d0f33" strokeWidth="5" />
          <path d="M184,312 C220,286 290,270 334,282 L338,302 C294,294 228,306 192,334Z" fill="url(#a-orange)" />

          {/* Back arm and fist */}
          <path d="M318,350 C350,366 384,372 404,364" fill="none" stroke="#1e2160" strokeWidth="22" strokeLinecap="round" />
          <g transform="translate(418 358) rotate(-10)">
            <rect x="-30" y="-27" width="60" height="54" rx="22" fill="url(#a-navy)" stroke="#0d0f33" strokeWidth="4" />
            <path d="M-10,-24 V2 M6,-24 V2 M20,-20 V2" stroke="#5a60c0" strokeOpacity="0.8" strokeWidth="3" strokeLinecap="round" />
          </g>

          {/* Antennae */}
          <g className="bee-antennae" style={{ transformOrigin: "336px 120px" }} fill="none" stroke="#1e2160" strokeWidth="9" strokeLinecap="round">
            <path d="M300,116 C288,76 262,48 234,44" />
            <path d="M372,112 C386,74 410,50 440,52" />
            <circle cx="230" cy="44" r="15" fill="url(#a-orange)" stroke="#0d0f33" strokeWidth="4" />
            <circle cx="444" cy="52" r="15" fill="url(#a-orange)" stroke="#0d0f33" strokeWidth="4" />
          </g>

          {/* Head */}
          <circle cx="334" cy="214" r="110" fill="url(#a-navy)" stroke="#0d0f33" strokeWidth="5" />
          <path d="M248,170 C280,120 380,112 428,158" fill="none" stroke="url(#a-orange)" strokeWidth="18" strokeLinecap="round" />
          <ellipse cx="350" cy="244" rx="90" ry="76" fill="url(#a-face)" />
          <ellipse cx="318" cy="198" rx="40" ry="14" fill="#fff" opacity="0.35" transform="rotate(-12 318 198)" />

          {/* Eyes, under angry brows */}
          <g className="bee-eyes">
            <ellipse cx="306" cy="236" rx="30" ry="33" fill="#fff" stroke="#0d0f33" strokeWidth="5" />
            <ellipse cx="392" cy="232" rx="28" ry="31" fill="#fff" stroke="#0d0f33" strokeWidth="5" />
            <circle cx="316" cy="244" r="17" fill="url(#a-iris)" />
            <circle cx="398" cy="240" r="16" fill="url(#a-iris)" />
            <circle cx="318" cy="246" r="8" fill="#0d0f33" />
            <circle cx="400" cy="242" r="7.5" fill="#0d0f33" />
            <circle cx="311" cy="238" r="4.5" fill="#fff" />
            <circle cx="393" cy="234" r="4" fill="#fff" />
          </g>
          <path d="M266,196 L344,226 L340,246 L262,214Z" fill="#0d0f33" />
          <path d="M360,226 L432,192 L438,210 L364,246Z" fill="#0d0f33" />

          {/* Determined grin */}
          <path d="M314,284 Q356,306 404,276 Q402,306 362,314 Q326,314 314,284Z" fill="#1a1440" />
          <path d="M318,286 Q356,304 400,280 L398,290 Q358,310 322,296Z" fill="#fff" />
          <path d="M404,276 Q410,272 414,266" fill="none" stroke="#0d0f33" strokeWidth="4" strokeLinecap="round" />

          {/* Front arm and fist, punching towards the viewer */}
          <g className="bee-punch">
            <path d="M226,348 C200,330 186,312 180,294" fill="none" stroke="#1e2160" strokeWidth="26" strokeLinecap="round" />
            <ellipse cx="186" cy="308" rx="34" ry="12" fill="url(#a-orange)" transform="rotate(-50 186 308)" />
            <g transform="translate(166 262) rotate(-18)">
              <rect x="-50" y="-46" width="100" height="92" rx="36" fill="url(#a-navy)" stroke="#0d0f33" strokeWidth="5" />
              <path d="M-26,-40 V6 M-2,-42 V6 M22,-38 V6" stroke="#6a70d8" strokeOpacity="0.7" strokeWidth="4" strokeLinecap="round" />
              <path d="M-44,10 C-20,24 20,24 44,8" fill="none" stroke="#0d0f33" strokeWidth="4" strokeLinecap="round" />
              <ellipse cx="-14" cy="-26" rx="20" ry="9" fill="#fff" opacity="0.25" />
            </g>
          </g>
        </g>

          {/* White and violet glint on the tip, moving with the sting */}
        <g className="bee-sting">
          <g transform="translate(268 668)">
            <g className="bee-glint">
              <circle r="64" fill="url(#a-glint)" />
              <path d="M0,-52 C2,-8 8,-2 52,0 C8,2 2,8 0,52 C-2,8 -8,2 -52,0 C-8,-2 -2,-8 0,-52Z" fill="#fff" filter="url(#a-glow)" />
              <path d="M0,-24 C1,-4 4,-1 24,0 C4,1 1,4 0,24 C-1,4 -4,1 -24,0 C-4,-1 -1,-4 0,-24Z" fill="#ddd0ff" transform="rotate(45)" />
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
