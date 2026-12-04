import { useEffect, useRef, useState, type ButtonHTMLAttributes, type CSSProperties, type HTMLAttributes, type ReactNode } from "react";
import type { SLAState, Status, Ticket, XLABand } from "./api";

export const statusLabel: Record<Status, string> = {
  new: "Nuovo",
  in_progress: "In lavorazione",
  pending: "In attesa",
  resolved: "Risolto",
  closed: "Chiuso",
};

const statusTone: Record<Status, string> = {
  new: "bg-volt-50 text-volt-700 ring-volt-100",
  in_progress: "bg-flare-50 text-flare-700 ring-flare-100",
  pending: "bg-slate-100 text-slate-600 ring-slate-200",
  resolved: "bg-emerald-50 text-emerald-700 ring-emerald-100",
  closed: "bg-slate-100 text-slate-500 ring-slate-200",
};

export const slaLabel: Record<SLAState, string> = {
  ok: "In tempo",
  at_risk: "A rischio",
  breached: "Scaduto",
  paused: "In pausa",
  met: "Rispettato",
};

export const slaColor: Record<SLAState, string> = {
  ok: "var(--color-ok)",
  at_risk: "var(--color-risk)",
  breached: "var(--color-breach)",
  paused: "var(--color-pause)",
  met: "var(--color-ok)",
};

export const xlaLabel: Record<XLABand, string> = {
  good: "Buona",
  warning: "Da migliorare",
  critical: "Critica",
  unknown: "Non misurata",
};

const xlaTone: Record<XLABand, string> = {
  good: "bg-emerald-50 text-emerald-700 ring-emerald-200",
  warning: "bg-amber-50 text-amber-700 ring-amber-200",
  critical: "bg-rose-50 text-rose-700 ring-rose-200",
  unknown: "bg-slate-50 text-slate-500 ring-slate-200",
};

/** Staggered entrance: index → inline style for the `animate-rise` class. */
export const stagger = (i: number, step = 45): CSSProperties => ({ animationDelay: `${i * step}ms` });

/** True after the first paint, so CSS transitions can animate from zero. */
export function useMounted(delay = 30) {
  const [m, setM] = useState(false);
  useEffect(() => {
    const t = window.setTimeout(() => setM(true), delay);
    return () => window.clearTimeout(t);
  }, [delay]);
  return m;
}

export function CountUp({ value, decimals = 0, duration = 900 }: { value: number; decimals?: number; duration?: number }) {
  const [v, setV] = useState(0);
  const from = useRef(0);
  useEffect(() => {
    const start = performance.now();
    const a = from.current;
    let raf = 0;
    const tick = (now: number) => {
      const p = Math.min(1, (now - start) / duration);
      const e = 1 - Math.pow(1 - p, 3);
      setV(a + (value - a) * e);
      if (p < 1) raf = requestAnimationFrame(tick);
      else from.current = value;
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [value, duration]);
  return <span className="tabular">{v.toFixed(decimals)}</span>;
}

export function Pill({ children, className = "" }: { children: ReactNode; className?: string }) {
  return (
    <span className={`inline-flex items-center gap-1 whitespace-nowrap rounded-full px-2 py-0.5 text-[11px] font-semibold ring-1 ring-inset ${className}`}>
      {children}
    </span>
  );
}

export function StatusPill({ s, label }: { s: Status; label?: string }) {
  return <Pill className={statusTone[s]}>{label || statusLabel[s]}</Pill>;
}

export function PriorityPill({ p }: { p: number }) {
  const tone =
    p === 1
      ? "bg-breach text-white ring-breach"
      : p === 2
        ? "bg-flare-500 text-white ring-flare-500"
        : p === 3
          ? "bg-volt-50 text-volt-700 ring-volt-100"
          : "bg-slate-100 text-slate-600 ring-slate-200";
  return <Pill className={tone}>P{p}</Pill>;
}

export function formatMinutes(m: number): string {
  const sign = m < 0 ? "-" : "";
  const a = Math.abs(m);
  const h = Math.floor(a / 60);
  const min = a % 60;
  return h > 0 ? `${sign}${h} h ${min.toString().padStart(2, "0")} min` : `${sign}${min} min`;
}

export function formatDate(iso?: string): string {
  if (!iso) return "";
  return new Intl.DateTimeFormat("it-IT", { dateStyle: "medium", timeStyle: "short", timeZone: "Europe/Rome" }).format(new Date(iso));
}

export function timeAgo(iso: string): string {
  const m = Math.round((Date.now() - Date.parse(iso)) / 60_000);
  if (m < 1) return "adesso";
  if (m < 60) return `${m} min fa`;
  const h = Math.round(m / 60);
  if (h < 24) return `${h} h fa`;
  const d = Math.round(h / 24);
  return d === 1 ? "ieri" : `${d} giorni fa`;
}

function slaRemaining(sla: Ticket["sla"]) {
  if (sla.state === "met") return "Obiettivo raggiunto";
  return sla.remainingMinutes >= 0 ? `${formatMinutes(sla.remainingMinutes)} rimasti` : `${formatMinutes(-sla.remainingMinutes)} oltre`;
}

export function SLABar({ sla, compact = false }: { sla: Ticket["sla"]; compact?: boolean }) {
  const mounted = useMounted();
  const pct = sla.state === "met" ? 100 : Math.min(sla.percent, 100);
  return (
    <div className={compact ? "w-48 shrink-0" : "w-full"}>
      <div className={`flex items-baseline justify-between gap-2 ${compact ? "text-[11px]" : "text-xs"}`}>
        <span className="flex items-center gap-1.5 whitespace-nowrap font-semibold">
          <span
            className={`h-2 w-2 rounded-full ${sla.state === "breached" ? "animate-pulse-ring" : ""}`}
            style={{ background: slaColor[sla.state] }}
          />
          {slaLabel[sla.state]}
        </span>
        <span className="tabular whitespace-nowrap text-slate-500">{slaRemaining(sla)}</span>
      </div>
      <div
        className="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-slate-200/80"
        role="progressbar"
        aria-label="Avanzamento SLA"
        aria-valuenow={sla.percent}
        aria-valuemin={0}
        aria-valuemax={100}
      >
        <div
          className="h-full rounded-full transition-[width] duration-1000 ease-out"
          style={{ width: mounted ? `${pct}%` : "0%", background: slaColor[sla.state] }}
        />
      </div>
      {!compact && sla.dueAt && <p className="mt-2 text-xs text-slate-500">Scadenza {formatDate(sla.dueAt)} · orario lavorativo, festività italiane escluse</p>}
    </div>
  );
}

/** Circular gauge used for SLA consumption and XLA scores. */
export function Ring({
  value,
  color,
  size = 120,
  stroke = 10,
  children,
}: {
  value: number;
  color: string;
  size?: number;
  stroke?: number;
  children?: ReactNode;
}) {
  const mounted = useMounted(60);
  const r = (size - stroke) / 2;
  const c = 2 * Math.PI * r;
  const v = Math.max(0, Math.min(100, value));
  return (
    <div className="relative grid place-items-center" style={{ width: size, height: size }}>
      <svg width={size} height={size} className="-rotate-90">
        <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke="#e7e9f3" strokeWidth={stroke} />
        <circle
          cx={size / 2}
          cy={size / 2}
          r={r}
          fill="none"
          stroke={color}
          strokeWidth={stroke}
          strokeLinecap="round"
          strokeDasharray={c}
          strokeDashoffset={mounted ? c * (1 - v / 100) : c}
          style={{ transition: "stroke-dashoffset 1.2s cubic-bezier(.2,.8,.2,1)" }}
        />
      </svg>
      <div className="absolute inset-0 grid place-items-center text-center">{children}</div>
    </div>
  );
}

export function XLABadge({ xla }: { xla: Ticket["xla"] }) {
  return (
    <Pill className={xlaTone[xla.band]}>
      XLA {xla.score === null ? "–" : Math.round(xla.score)} · {xlaLabel[xla.band]}
    </Pill>
  );
}

const people: Record<string, string> = {};
const palette = ["#ff5b2e", "#3d5afe", "#12b76a", "#ff2e7e", "#f79009", "#7a5af8", "#06aed4"];
export function Avatar({ name, size = 32 }: { name: string; size?: number }) {
  const initials = (name || "?")
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((p) => p[0]!.toUpperCase())
    .join("");
  if (!people[name]) {
    let h = 0;
    for (const ch of name) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
    people[name] = palette[h % palette.length]!;
  }
  return (
    <span
      className="grid shrink-0 place-items-center rounded-full font-bold text-white ring-2 ring-white"
      style={{ width: size, height: size, fontSize: size * 0.38, background: people[name] }}
      aria-hidden
    >
      {initials}
    </span>
  );
}

export function Card({ children, className = "", style, ...rest }: { children: ReactNode; className?: string; style?: CSSProperties } & Omit<HTMLAttributes<HTMLElement>, "className" | "style" | "children">) {
  return (
    <section {...rest} className={`min-w-0 rounded-2xl bg-white shadow-[0_1px_2px_rgb(14_19_36/0.04),0_8px_24px_-12px_rgb(14_19_36/0.12)] ring-1 ring-line ${className}`} style={style}>
      {children}
    </section>
  );
}

export function Button({
  children,
  variant = "primary",
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "secondary" | "ghost" | "ai" }) {
  const styles = {
    primary:
      "bg-gradient-to-br from-flare-500 to-[#ff2e7e] text-white shadow-[0_8px_20px_-8px_rgb(255_91_46/0.7)] hover:shadow-[0_10px_26px_-8px_rgb(255_91_46/0.85)] hover:-translate-y-px disabled:opacity-50",
    ai: "bg-gradient-to-br from-volt-500 to-[#7a5af8] text-white shadow-[0_8px_20px_-8px_rgb(61_90_254/0.7)] hover:-translate-y-px disabled:opacity-60",
    secondary: "bg-white text-ink-900 ring-1 ring-inset ring-line hover:bg-slate-50 hover:ring-slate-300 disabled:text-slate-400",
    ghost: "text-slate-600 hover:bg-slate-100",
  }[variant];
  return (
    <button
      {...rest}
      className={`inline-flex items-center justify-center gap-2 rounded-xl px-4 py-2 text-sm font-semibold transition-all duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-volt-500 active:translate-y-0 active:scale-[0.98] ${styles} ${rest.className ?? ""}`}
    >
      {children}
    </button>
  );
}

export const inputClass =
  "block w-full rounded-xl border-0 bg-white px-3.5 py-2.5 text-sm ring-1 ring-inset ring-line placeholder:text-slate-400 transition focus:ring-2 focus:ring-volt-500 focus:outline-none";
