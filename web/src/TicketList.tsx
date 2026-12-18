import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { go } from "./nav";
import { Bookmark, BookmarkPlus, Building2, Tag, Users, ChevronLeft, ChevronRight, Loader2, Search, X } from "lucide-react";
import { api, type ListSort, type ListView, type SavedView, type TicketPage, type TicketType } from "./api";
import { stageOf, typeLabel, useStore } from "./store";
import { ChannelBadge, TagList, useOrganizations } from "./desk";
import { Avatar, Card, PriorityPill, SLABar, StatusPill, XLABadge, slaColor, stagger, timeAgo } from "./ui";

const views: { id: ListView; label: string }[] = [
  { id: "open", label: "Aperti" },
  { id: "attention", label: "Da attenzionare" },
  { id: "at_risk", label: "A rischio" },
  { id: "breached", label: "Scaduti" },
  { id: "unassigned", label: "Da assegnare" },
  { id: "pending", label: "In attesa" },
  { id: "done", label: "Risolti" },
  { id: "all", label: "Tutti" },
];

const sorts: { id: ListSort; label: string }[] = [
  { id: "recent", label: "Più recenti" },
  { id: "updated", label: "Aggiornati di recente" },
  { id: "priority", label: "Priorità" },
  { id: "oldest", label: "Meno recenti" },
];

const types: { id: TicketType | ""; label: string }[] = [
  { id: "", label: "Tutti i tipi" },
  { id: "incident", label: "Incident" },
  { id: "request", label: "Service request" },
  { id: "problem", label: "Problem" },
  { id: "change", label: "Change" },
];

const PAGE = 25;

type State = { view: ListView; type: TicketType | ""; q: string; sort: ListSort; offset: number; org: string; tag: string };

/** Reads the list state from the address: #/ticket?f=<view>&q=…&s=…&p=… (also the older f=q:…). */
function parse(raw: string | undefined): State {
  const p = new URLSearchParams("f=" + (raw ?? ""));
  const f = p.get("f") ?? "";
  if (f.startsWith("q:")) return { view: "all", type: "", q: f.slice(2), sort: "recent", offset: 0, org: "", tag: "" };
  const view = (views.some((v) => v.id === f) ? f : "open") as ListView;
  const sort = (sorts.some((s) => s.id === p.get("s")) ? p.get("s") : "recent") as ListSort;
  const page = Math.max(1, Number(p.get("p")) || 1);
  const type = (types.some((t) => t.id && t.id === p.get("t")) ? p.get("t") : "") as TicketType | "";
  return { view, type, q: p.get("q") ?? "", sort, offset: (page - 1) * PAGE, org: p.get("org") ?? "", tag: p.get("tag") ?? "" };
}

function hashOf(s: State) {
  const p = new URLSearchParams({ f: s.view });
  if (s.type) p.set("t", s.type);
  if (s.q.trim()) p.set("q", s.q.trim());
  if (s.org) p.set("org", s.org);
  if (s.tag) p.set("tag", s.tag);
  if (s.sort !== "recent") p.set("s", s.sort);
  if (s.offset) p.set("p", String(s.offset / PAGE + 1));
  return `#/ticket?${p.toString()}`;
}

export function TicketList({ initialFilter }: { initialFilter?: string }) {
  const { tickets, categories, toast, workflows, session } = useStore();
  const staff = session?.user.role !== "requester";
  const orgs = useOrganizations(staff);
  const [st, setSt] = useState<State>(() => parse(initialFilter));
  const [typed, setTyped] = useState(st.q);
  const [page, setPage] = useState<TicketPage | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState<SavedView[]>([]);
  const [naming, setNaming] = useState<string | null>(null);
  const [sharing, setSharing] = useState(false);
  const seq = useRef(0);

  // A new search from the top bar (or a link) replaces what is shown here.
  useEffect(() => {
    const next = parse(initialFilter);
    setSt(next);
    setTyped(next.q);
  }, [initialFilter]);

  // Searching waits for a short pause in typing, then starts from the first page.
  useEffect(() => {
    if (typed === st.q) return;
    const t = window.setTimeout(() => setSt((s) => ({ ...s, q: typed, offset: 0 })), 250);
    return () => window.clearTimeout(t);
  }, [typed, st.q]);

  // Keep the address in step, so reloading or sharing the link shows the same list.
  useEffect(() => {
    window.history.replaceState(null, "", hashOf(st));
  }, [st]);

  const load = useCallback(async (s: State) => {
    const n = ++seq.current;
    setLoading(true);
    try {
      const p = await api.page({ view: s.view, type: s.type, q: s.q.trim(), sort: s.sort, offset: s.offset, limit: PAGE, org: s.org, tag: s.tag });
      if (n !== seq.current) return;
      setPage(p);
      setError("");
    } catch (e) {
      if (n === seq.current) setError((e as Error).message);
    } finally {
      if (n === seq.current) setLoading(false);
    }
  }, []);

  // Reload on every change of the list, and whenever the shared data refreshes (every 30 s or after an edit).
  useEffect(() => {
    void load(st);
  }, [st, tickets, load]);

  useEffect(() => {
    api.views().then(setSaved).catch(() => setSaved([]));
  }, []);

  const color = useMemo(() => Object.fromEntries(categories.map((c) => [c.name, c.color])), [categories]);
  const items = page?.items ?? [];
  const total = page?.total ?? 0;
  const from = total ? st.offset + 1 : 0;
  const to = Math.min(st.offset + PAGE, total);
  const current = !st.org && !st.tag ? saved.find((v) => v.view === st.view && (v.type ?? "") === st.type && v.q === st.q.trim() && v.sort === st.sort) : undefined;

  const saveView = async (name: string) => {
    try {
      const v = await api.saveView({ name, view: st.view, type: st.type, q: st.q.trim(), sort: st.sort, shared: staff && sharing });
      setSaved((xs) => [...xs, v].sort((a, b) => a.name.localeCompare(b.name, "it")));
      setNaming(null);
      setSharing(false);
      toast(v.shared ? `Vista "${v.name}" condivisa con il team` : `Vista "${v.name}" salvata`);
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };

  const removeView = async (v: SavedView) => {
    try {
      await api.deleteView(v.id);
      setSaved((xs) => xs.filter((x) => x.id !== v.id));
      toast(`Vista "${v.name}" eliminata`);
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h1 className="text-2xl font-extrabold tracking-tight">Ticket</h1>
          <p className="text-sm text-slate-500">Incident, service request, problem e change, con SLA ed esperienza sempre in vista</p>
        </div>
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <label className="relative sm:w-72">
            <Search size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" />
            <input
              value={typed}
              type="search"
              onChange={(e) => setTyped(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  if (typed === st.q && items.length === 1) go(`/ticket/${items[0]!.id}`);
                  else setSt((s) => ({ ...s, q: typed, offset: 0 }));
                }
              }}
              placeholder="Cerca per titolo, persona, codice…"
              aria-label="Cerca nei ticket"
              className="w-full rounded-xl border-0 bg-white py-2 pl-9 pr-3 text-sm ring-1 ring-line focus:outline-none focus:ring-2 focus:ring-volt-500"
            />
          </label>
          <select
            value={st.type}
            onChange={(e) => setSt((s) => ({ ...s, type: e.target.value as TicketType | "", offset: 0 }))}
            aria-label="Tipo di ticket"
            className="rounded-xl border-0 bg-white py-2 pl-3 pr-8 text-sm ring-1 ring-line focus:outline-none focus:ring-2 focus:ring-volt-500"
          >
            {types.map((t) => (
              <option key={t.id} value={t.id}>
                {t.label}
              </option>
            ))}
          </select>
          {staff && orgs.length > 0 && (
            <select
              value={st.org}
              onChange={(e) => setSt((s) => ({ ...s, org: e.target.value, offset: 0 }))}
              aria-label="Azienda cliente"
              className="rounded-xl border-0 bg-white py-2 pl-3 pr-8 text-sm ring-1 ring-line focus:outline-none focus:ring-2 focus:ring-volt-500"
            >
              <option value="">Tutte le aziende</option>
              {orgs.map((o) => (
                <option key={o.id} value={o.name}>
                  {o.name}
                </option>
              ))}
            </select>
          )}
          <select
            value={st.sort}
            onChange={(e) => setSt((s) => ({ ...s, sort: e.target.value as ListSort, offset: 0 }))}
            aria-label="Ordina"
            className="rounded-xl border-0 bg-white py-2 pl-3 pr-8 text-sm ring-1 ring-line focus:outline-none focus:ring-2 focus:ring-volt-500"
          >
            {sorts.map((s) => (
              <option key={s.id} value={s.id}>
                {s.label}
              </option>
            ))}
          </select>
        </div>
      </div>

      <div className="-mx-1 flex gap-1.5 overflow-x-auto px-1 pb-1">
        {views.map((x) => {
          const active = x.id === st.view;
          return (
            <button
              key={x.id}
              onClick={() => setSt((s) => ({ ...s, view: x.id, offset: 0 }))}
              className={`flex shrink-0 items-center gap-2 rounded-full px-3.5 py-1.5 text-sm font-semibold transition ${
                active ? "bg-ink-950 text-white shadow-lg shadow-ink-950/20" : "bg-white text-slate-600 ring-1 ring-line hover:text-ink-900"
              }`}
            >
              {x.label}
              <span className={`tabular rounded-full px-1.5 text-[11px] ${active ? "bg-white/15" : "bg-canvas"}`}>{page?.counts[x.id] ?? "…"}</span>
            </button>
          );
        })}
      </div>

      <div className="flex flex-wrap items-center gap-1.5">
        {(
          [
            ["org", st.org, Building2],
            ["tag", st.tag, Tag],
          ] as const
        )
          .filter(([, v]) => v)
          .map(([k, v, Icon]) => (
            <span key={k} className="inline-flex items-center gap-1.5 rounded-full bg-ink-950 py-1 pl-3 pr-1 text-xs font-semibold text-white">
              <Icon size={12} /> {v}
              <button onClick={() => setSt((s) => ({ ...s, [k]: "", offset: 0 }))} className="rounded-full p-0.5 hover:bg-white/15" aria-label={`Togli il filtro ${v}`}>
                <X size={12} />
              </button>
            </span>
          ))}
        {saved.map((v) => (
          <span
            key={v.id}
            className={`group inline-flex items-center rounded-full text-xs font-semibold ring-1 transition ${
              current?.id === v.id ? "bg-volt-500 text-white ring-volt-500" : "bg-white text-slate-600 ring-line hover:text-ink-900"
            }`}
          >
            <button
              onClick={() => {
                setSt({ view: v.view, type: v.type ?? "", q: v.q, sort: v.sort, offset: 0, org: "", tag: "" });
                setTyped(v.q);
              }}
              className="inline-flex items-center gap-1.5 py-1 pl-3 pr-1.5"
              title={v.shared ? `Vista del team "${v.name}"` : `Apri la vista "${v.name}"`}
            >
              {v.shared ? <Users size={12} aria-label="del team" /> : <Bookmark size={12} />}
              {v.name}
            </button>
            {v.mine !== false ? (
              <button onClick={() => void removeView(v)} className="rounded-full p-1 pr-2 opacity-60 hover:opacity-100" aria-label={`Elimina la vista ${v.name}`}>
                <X size={12} />
              </button>
            ) : (
              <span className="pr-2" />
            )}
          </span>
        ))}
        {naming === null ? (
          !current && (
            <button
              onClick={() => setNaming("")}
              className="inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-semibold border border-dashed border-volt-400/50 text-volt-600 hover:bg-volt-50"
            >
              <BookmarkPlus size={13} /> Salva questa vista
            </button>
          )
        ) : (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (naming.trim()) void saveView(naming.trim());
            }}
            className="inline-flex items-center gap-1.5"
          >
            <input
              autoFocus
              value={naming}
              maxLength={60}
              onChange={(e) => setNaming(e.target.value)}
              onKeyDown={(e) => e.key === "Escape" && setNaming(null)}
              placeholder="Nome della vista"
              aria-label="Nome della vista"
              className="w-44 rounded-full border-0 bg-white px-3 py-1 text-xs ring-1 ring-volt-400 focus:outline-none focus:ring-2 focus:ring-volt-500"
            />
            {staff && (
              <label className="inline-flex cursor-pointer items-center gap-1 text-xs font-semibold text-slate-600">
                <input type="checkbox" checked={sharing} onChange={(e) => setSharing(e.target.checked)} className="accent-[var(--color-volt-500)]" />
                Condividi con il team
              </label>
            )}
            <button type="submit" className="rounded-full bg-volt-500 px-3 py-1 text-xs font-bold text-white hover:bg-volt-600">
              Salva
            </button>
            <button type="button" onClick={() => setNaming(null)} className="rounded-full px-2 py-1 text-xs font-semibold text-slate-500 hover:text-ink-900">
              Annulla
            </button>
          </form>
        )}
      </div>

      <Card className="overflow-hidden">
        {page === null && !error ? (
          <div className="space-y-2 p-4">
            {[0, 1, 2, 3].map((i) => (
              <div key={i} className="ai-shimmer h-16 rounded-xl" />
            ))}
          </div>
        ) : error ? (
          <p className="p-10 text-center text-sm text-breach">{error}</p>
        ) : items.length === 0 ? (
          <p className="p-10 text-center text-sm text-slate-500">{st.q.trim() ? "Nessun ticket trovato con questa ricerca." : "Nessun ticket con questo filtro."}</p>
        ) : (
          <ul className={`divide-y divide-line/70 transition-opacity ${loading ? "opacity-60" : ""}`}>
            {items.map((t, i) => (
              <li key={t.id} className="animate-rise" style={stagger(Math.min(i, 12), 35)}>
                <a href={`#/ticket/${t.id}`} className="group relative flex flex-col gap-3 px-4 py-3.5 transition hover:bg-canvas/70 md:flex-row md:items-center md:gap-4 md:px-5">
                  <span className="absolute inset-y-0 left-0 w-1 transition-all group-hover:w-1.5" style={{ background: slaColor[t.sla.state] }} />
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2 text-[11px] text-slate-500">
                      <span className="tabular font-semibold text-slate-600">{t.key}</span>
                      <PriorityPill p={t.priority} />
                      <StatusPill s={t.status} label={stageOf(workflows, t)?.label} />
                      {t.type !== "incident" && <span className="font-semibold text-slate-600">{typeLabel[t.type]}</span>}
                      <span className="inline-flex items-center gap-1">
                        <span className="h-2 w-2 rounded-full" style={{ background: color[t.category] ?? "#8a92b2" }} />
                        {t.category}
                      </span>
                      <span>· {timeAgo(t.createdAt)}</span>
                      <ChannelBadge channel={t.channel} />
                      {staff && <TagList tags={t.tags ?? []} />}
                    </div>
                    <p className="mt-1 truncate text-[15px] font-semibold group-hover:text-volt-600">{t.title}</p>
                    <p className="truncate text-xs text-slate-500">
                      {t.requester}
                      {t.organization && ` · ${t.organization}`}
                    </p>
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
        {total > 0 && (
          <div className="flex items-center justify-between gap-3 border-t border-line/70 px-4 py-2.5 text-xs text-slate-500 md:px-5">
            <span className="tabular inline-flex items-center gap-2">
              {loading && <Loader2 size={13} className="animate-spin" />}
              {from}–{to} di {total}
            </span>
            <div className="flex items-center gap-1">
              <button
                onClick={() => setSt((s) => ({ ...s, offset: Math.max(0, s.offset - PAGE) }))}
                disabled={st.offset === 0}
                className="inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-semibold ring-1 ring-line transition hover:bg-canvas disabled:opacity-40"
              >
                <ChevronLeft size={14} /> Precedenti
              </button>
              <button
                onClick={() => setSt((s) => ({ ...s, offset: s.offset + PAGE }))}
                disabled={to >= total}
                className="inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 font-semibold ring-1 ring-line transition hover:bg-canvas disabled:opacity-40"
              >
                Successivi <ChevronRight size={14} />
              </button>
            </div>
          </div>
        )}
      </Card>
    </div>
  );
}
