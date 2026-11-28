import type { ButtonHTMLAttributes, ReactNode } from "react";
import type { SLAState, Status, Ticket, XLABand } from "./api";

export const statusLabel: Record<Status, string> = {
  new: "Nuovo",
  in_progress: "In lavorazione",
  pending: "In attesa",
  resolved: "Risolto",
  closed: "Chiuso",
};

const slaLabel: Record<SLAState, string> = {
  ok: "In tempo",
  at_risk: "A rischio",
  breached: "Scaduto",
  paused: "In pausa",
  met: "Rispettato",
};

const slaTone: Record<SLAState, string> = {
  ok: "bg-emerald-500",
  at_risk: "bg-amber-500",
  breached: "bg-rose-600",
  paused: "bg-slate-400",
  met: "bg-emerald-600",
};

const xlaLabel: Record<XLABand, string> = {
  good: "Buona",
  warning: "Da migliorare",
  critical: "Critica",
  unknown: "Non misurata",
};

const xlaTone: Record<XLABand, string> = {
  good: "bg-emerald-50 text-emerald-800 ring-emerald-200",
  warning: "bg-amber-50 text-amber-800 ring-amber-200",
  critical: "bg-rose-50 text-rose-800 ring-rose-200",
  unknown: "bg-slate-50 text-slate-600 ring-slate-200",
};

export function Pill({ children, className = "" }: { children: ReactNode; className?: string }) {
  return (
    <span className={`inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium ring-1 ring-inset ${className}`}>
      {children}
    </span>
  );
}

export function PriorityPill({ p }: { p: number }) {
  const tone = p === 1 ? "bg-rose-50 text-rose-800 ring-rose-200" : p === 2 ? "bg-amber-50 text-amber-800 ring-amber-200" : "bg-slate-50 text-slate-700 ring-slate-200";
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
  return new Intl.DateTimeFormat("it-IT", {
    dateStyle: "medium",
    timeStyle: "short",
    timeZone: "Europe/Rome",
  }).format(new Date(iso));
}

export function SLABar({ sla, compact = false }: { sla: Ticket["sla"]; compact?: boolean }) {
  const pct = Math.min(sla.percent, 100);
  return (
    <div className={compact ? "w-44 shrink-0" : "w-full"}>
      <div className="flex items-baseline justify-between gap-2 text-xs">
        <span className="whitespace-nowrap font-medium">{slaLabel[sla.state]}</span>
        <span className="whitespace-nowrap text-slate-500 tabular-nums">
          {sla.state === "met" ? "" : sla.remainingMinutes >= 0 ? `${formatMinutes(sla.remainingMinutes)} rimasti` : `${formatMinutes(-sla.remainingMinutes)} oltre`}
        </span>
      </div>
      <div
        className="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-slate-200"
        role="progressbar"
        aria-label="Avanzamento SLA"
        aria-valuenow={sla.percent}
        aria-valuemin={0}
        aria-valuemax={100}
      >
        <div className={`h-full ${slaTone[sla.state]}`} style={{ width: `${pct}%` }} />
      </div>
      {!compact && sla.dueAt && (
        <p className="mt-1 text-xs text-slate-500">
          Scadenza {formatDate(sla.dueAt)} (orario lavorativo, festività italiane escluse)
        </p>
      )}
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

export function Button({
  children,
  variant = "primary",
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "secondary" | "ghost" }) {
  const styles = {
    primary: "bg-indigo-600 text-white hover:bg-indigo-700 disabled:bg-indigo-300",
    secondary: "bg-white text-slate-800 ring-1 ring-inset ring-slate-300 hover:bg-slate-50 disabled:text-slate-400",
    ghost: "text-slate-600 hover:bg-slate-100",
  }[variant];
  return (
    <button
      {...rest}
      className={`inline-flex items-center justify-center gap-1.5 rounded-md px-3 py-1.5 text-sm font-medium focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 ${styles} ${rest.className ?? ""}`}
    >
      {children}
    </button>
  );
}

export const inputClass =
  "block w-full rounded-md border-0 bg-white px-3 py-1.5 text-sm ring-1 ring-inset ring-slate-300 placeholder:text-slate-400 focus:ring-2 focus:ring-indigo-600";
