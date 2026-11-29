import { useEffect, useMemo, useState } from "react";
import { go } from "./nav";
import { Search } from "lucide-react";
import type { Ticket } from "./api";
import { matches } from "./Search";
import { isOpen, useStore } from "./store";
import { Avatar, Card, PriorityPill, SLABar, StatusPill, XLABadge, slaColor, stagger, timeAgo } from "./ui";

const filters: { id: string; label: string; test: (t: Ticket) => boolean }[] = [
  { id: "open", label: "Aperti", test: isOpen },
  { id: "attention", label: "Da attenzionare", test: (t) => isOpen(t) && (t.sla.state === "at_risk" || t.sla.state === "breached") },
  { id: "at_risk", label: "A rischio", test: (t) => isOpen(t) && t.sla.state === "at_risk" },
  { id: "breached", label: "Scaduti", test: (t) => isOpen(t) && t.sla.state === "breached" },
  { id: "unassigned", label: "Da assegnare", test: (t) => isOpen(t) && !t.assignee },
  { id: "pending", label: "In attesa", test: (t) => t.status === "pending" },
  { id: "done", label: "Risolti", test: (t) => !isOpen(t) },
  { id: "all", label: "Tutti", test: () => true },
];

export function TicketList({ initialFilter }: { initialFilter?: string }) {
  const { tickets, categories } = useStore();
  const q0 = initialFilter?.startsWith("q:") ? decodeURIComponent(initialFilter.slice(2)) : "";
  const [filter, setFilter] = useState(q0 ? "all" : (initialFilter ?? "open"));
  const [q, setQ] = useState(q0);

  // A new search from the top bar replaces whatever was typed here.
  useEffect(() => {
    setQ(q0);
    if (q0) setFilter("all");
  }, [q0]);

  // Keep the address in step with the field, so reloading or searching again starts from what is shown.
  const type = (v: string) => {
    setQ(v);
    const h = v.trim() ? `#/ticket?f=q:${encodeURIComponent(v.trim())}` : "#/ticket";
    window.history.replaceState(null, "", h);
  };

  const color = useMemo(() => Object.fromEntries(categories.map((c) => [c.name, c.color])), [categories]);
  const f = filters.find((x) => x.id === filter) ?? filters[0]!;
  const needle = q.trim();
  const items = (tickets ?? []).filter(f.test).filter((t) => !needle || matches(needle, t.key, t.title, t.requester, t.assignee, t.category, t.description));

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h1 className="text-2xl font-extrabold tracking-tight">Ticket</h1>
          <p className="text-sm text-slate-500">Incidenti e richieste, con SLA ed esperienza sempre in vista</p>
        </div>
        <label className="relative sm:w-72">
          <Search size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" />
          <input
            value={q}
            type="search"
            onChange={(e) => type(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                if (items.length === 1) go(`/ticket/${items[0]!.id}`);
              }
            }}
            placeholder="Filtra per titolo, persona, codice…"
            className="w-full rounded-xl border-0 bg-white py-2 pl-9 pr-3 text-sm ring-1 ring-line focus:outline-none focus:ring-2 focus:ring-volt-500"
          />
        </label>
      </div>

      <div className="-mx-1 flex gap-1.5 overflow-x-auto px-1 pb-1">
        {filters.map((x) => {
          const n = (tickets ?? []).filter(x.test).filter((t) => !needle || matches(needle, t.key, t.title, t.requester, t.assignee, t.category, t.description)).length;
          const active = x.id === filter;
          return (
            <button
              key={x.id}
              onClick={() => setFilter(x.id)}
              className={`flex shrink-0 items-center gap-2 rounded-full px-3.5 py-1.5 text-sm font-semibold transition ${
                active ? "bg-ink-950 text-white shadow-lg shadow-ink-950/20" : "bg-white text-slate-600 ring-1 ring-line hover:text-ink-900"
              }`}
            >
              {x.label}
              <span className={`tabular rounded-full px-1.5 text-[11px] ${active ? "bg-white/15" : "bg-canvas"}`}>{n}</span>
            </button>
          );
        })}
      </div>

      <Card className="overflow-hidden">
        {tickets === null ? (
          <div className="space-y-2 p-4">
            {[0, 1, 2, 3].map((i) => (
              <div key={i} className="ai-shimmer h-16 rounded-xl" />
            ))}
          </div>
        ) : items.length === 0 ? (
          <p className="p-10 text-center text-sm text-slate-500">Nessun ticket con questo filtro.</p>
        ) : (
          <ul className="divide-y divide-line/70">
            {items.map((t, i) => (
              <li key={t.id} className="animate-rise" style={stagger(Math.min(i, 12), 35)}>
                <a href={`#/ticket/${t.id}`} className="group relative flex flex-col gap-3 px-4 py-3.5 transition hover:bg-canvas/70 md:flex-row md:items-center md:gap-4 md:px-5">
                  <span className="absolute inset-y-0 left-0 w-1 transition-all group-hover:w-1.5" style={{ background: slaColor[t.sla.state] }} />
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2 text-[11px] text-slate-500">
                      <span className="tabular font-semibold text-slate-600">{t.key}</span>
                      <PriorityPill p={t.priority} />
                      <StatusPill s={t.status} />
                      <span className="inline-flex items-center gap-1">
                        <span className="h-2 w-2 rounded-full" style={{ background: color[t.category] ?? "#8a92b2" }} />
                        {t.category}
                      </span>
                      <span>· {timeAgo(t.createdAt)}</span>
                    </div>
                    <p className="mt-1 truncate text-[15px] font-semibold group-hover:text-volt-600">{t.title}</p>
                    <p className="truncate text-xs text-slate-500">{t.requester}</p>
                  </div>
                  <div className="flex items-center gap-4">
                    <div className="flex w-32 items-center gap-2">
                      {t.assignee ? (
                        <>
                          <Avatar name={t.assignee} size={26} />
                          <span className="truncate text-xs font-medium text-slate-600">{t.assignee.split(" ")[0]}</span>
                        </>
                      ) : (
                        <span className="rounded-full bg-flare-50 px-2 py-0.5 text-[11px] font-bold text-flare-700 ring-1 ring-flare-100">Da assegnare</span>
                      )}
                    </div>
                    <div className="hidden w-36 xl:block">
                      <XLABadge xla={t.xla} />
                    </div>
                    <SLABar sla={t.sla} compact />
                  </div>
                </a>
              </li>
            ))}
          </ul>
        )}
      </Card>
    </div>
  );
}
