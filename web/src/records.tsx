import type { ReactNode } from "react";
import { ChevronLeft, ChevronRight, Loader2, Search } from "lucide-react";
import type { TicketRef } from "./api";
import { typeLabel } from "./store";
import { PriorityPill, StatusPill, timeAgo } from "./ui";

/** Shared building blocks of the CMDB, asset and knowledge pages. */

export function PageHeader({ title, subtitle, children }: { title: string; subtitle: string; children?: ReactNode }) {
  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
      <div>
        <h1 className="text-2xl font-extrabold tracking-tight">{title}</h1>
        <p className="text-sm text-slate-500">{subtitle}</p>
      </div>
      {children && <div className="flex flex-col gap-2 sm:flex-row sm:items-center">{children}</div>}
    </div>
  );
}

export function SearchBox({ value, onChange, placeholder, label }: { value: string; onChange: (v: string) => void; placeholder: string; label: string }) {
  return (
    <label className="relative sm:w-72">
      <Search size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" />
      <input
        value={value}
        type="search"
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        aria-label={label}
        className="w-full rounded-xl border-0 bg-white py-2 pl-9 pr-3 text-sm ring-1 ring-line focus:outline-none focus:ring-2 focus:ring-volt-500"
      />
    </label>
  );
}

export const selectClass = "rounded-xl border-0 bg-white py-2 pl-3 pr-8 text-sm ring-1 ring-line focus:outline-none focus:ring-2 focus:ring-volt-500";

export function Chips<T extends string>({ items, value, onChange }: { items: { id: T; label: string; count?: number }[]; value: T; onChange: (v: T) => void }) {
  return (
    <div className="-mx-1 flex gap-1.5 overflow-x-auto px-1 pb-1">
      {items.map((x) => {
        const active = x.id === value;
        return (
          <button
            key={x.id}
            onClick={() => onChange(x.id)}
            className={`flex shrink-0 items-center gap-2 rounded-full px-3.5 py-1.5 text-sm font-semibold transition ${
              active ? "bg-ink-950 text-white shadow-lg shadow-ink-950/20" : "bg-white text-slate-600 ring-1 ring-line hover:text-ink-900"
            }`}
          >
            {x.label}
            {x.count !== undefined && <span className={`tabular rounded-full px-1.5 text-[11px] ${active ? "bg-white/15" : "bg-canvas"}`}>{x.count}</span>}
          </button>
        );
      })}
    </div>
  );
}

export function Pager({ offset, size, total, loading, onPage }: { offset: number; size: number; total: number; loading: boolean; onPage: (offset: number) => void }) {
  if (total === 0) return null;
  const to = Math.min(offset + size, total);
  return (
    <div className="flex items-center justify-between gap-3 border-t border-line/70 px-4 py-2.5 text-xs text-slate-500 md:px-5">
      <span className="tabular inline-flex items-center gap-2">
        {loading && <Loader2 size={13} className="animate-spin" />}
        {offset + 1}–{to} di {total}
      </span>
      <div className="flex items-center gap-1">
        <button
          onClick={() => onPage(Math.max(0, offset - size))}
          disabled={offset === 0}
          className="inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-semibold ring-1 ring-line transition hover:bg-canvas disabled:opacity-40"
        >
          <ChevronLeft size={14} /> Precedenti
        </button>
        <button
          onClick={() => onPage(offset + size)}
          disabled={to >= total}
          className="inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-semibold ring-1 ring-line transition hover:bg-canvas disabled:opacity-40"
        >
          Successivi <ChevronRight size={14} />
        </button>
      </div>
    </div>
  );
}

export function Loading() {
  return (
    <div className="space-y-2 p-4">
      {[0, 1, 2, 3].map((i) => (
        <div key={i} className="ai-shimmer h-14 rounded-xl" />
      ))}
    </div>
  );
}

export function SectionTitle({ children, right }: { children: ReactNode; right?: ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-2">
      <h2 className="text-xs font-bold uppercase tracking-wider text-slate-400">{children}</h2>
      {right}
    </div>
  );
}

/** Tickets linked to a record, open ones first. */
export function TicketRefs({ items, empty }: { items: TicketRef[]; empty: string }) {
  if (items.length === 0) return <p className="mt-3 rounded-xl bg-canvas p-3 text-xs text-slate-500">{empty}</p>;
  return (
    <ul className="mt-3 divide-y divide-line/70">
      {items.map((t) => (
        <li key={t.id}>
          <a href={`#/ticket/${t.id}`} className="group flex items-center gap-3 py-2.5 text-sm">
            <span className="tabular w-16 shrink-0 text-xs font-bold text-slate-500">{t.key}</span>
            <span className="min-w-0 flex-1">
              <span className="block truncate font-semibold group-hover:text-volt-600">{t.title}</span>
              <span className="block truncate text-[11px] text-slate-500">
                {typeLabel[t.type]} · {t.requester || "senza richiedente"} · {timeAgo(t.createdAt)}
              </span>
            </span>
            <PriorityPill p={t.priority} />
            <StatusPill s={t.status} />
          </a>
        </li>
      ))}
    </ul>
  );
}

export function Labeled({ label, children, hint, className = "" }: { label: string; children: ReactNode; hint?: string; className?: string }) {
  return (
    <label className={`block text-sm font-semibold ${className}`}>
      {label}
      <span className="mt-1.5 block font-normal">{children}</span>
      {hint && <span className="mt-1 block text-[11px] font-normal text-slate-500">{hint}</span>}
    </label>
  );
}

export function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="rounded-xl bg-canvas p-3">
      <dt className="text-[11px] font-semibold text-slate-500">{label}</dt>
      <dd className="mt-0.5 break-words text-sm font-semibold">{children || <span className="font-normal text-slate-400">—</span>}</dd>
    </div>
  );
}
