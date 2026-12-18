import { useEffect, useMemo, useRef, useState } from "react";
import { ArrowRight, BookOpen, CornerDownLeft, Search as SearchIcon, Tag, Ticket as TicketIcon, User } from "lucide-react";
import { go } from "./nav";
import { api, assets, cmdb, kb, type Article, type Asset, type CI, type Ticket } from "./api";
import { assetCategory, ciType } from "./catalog";
import { stageOf, useStore } from "./store";
import { Avatar, PriorityPill, StatusPill } from "./ui";

type Hit = { id: string; group: "Ticket" | "Articoli" | "CMDB" | "Asset" | "Persone" | "Categorie"; hash: string; render: () => React.ReactNode };

/** Lowercase and strip accents so "attivita" finds "attività". */
export const norm = (s: string) => s.normalize("NFD").replace(/\p{Diacritic}/gu, "").toLowerCase();

export function matches(needle: string, ...fields: (string | undefined)[]) {
  const words = norm(needle).split(/\s+/).filter(Boolean);
  const hay = norm(fields.filter(Boolean).join(" "));
  return words.every((w) => hay.includes(w));
}

export function SearchPalette({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { people, categories, workflows, session } = useStore();
  const staff = session?.user.role !== "requester";
  const [q, setQ] = useState("");
  // Tickets are searched on the server, so every ticket is found, not only the ones loaded.
  const [found, setFound] = useState<{ q: string; items: Ticket[]; articles: Article[]; cis: CI[]; assets: Asset[] }>({ q: "", items: [], articles: [], cis: [], assets: [] });

  useEffect(() => {
    const needle = q.trim();
    if (!needle) return;
    let live = true;
    const t = window.setTimeout(() => {
      const none = Promise.resolve({ items: [] as never[] });
      Promise.all([
        api.page({ view: "all", q: needle, limit: 6 }).catch(() => ({ items: [] as Ticket[] })),
        kb.list({ q: needle, limit: 4 }).catch(() => ({ items: [] as Article[] })),
        staff ? cmdb.list({ q: needle, limit: 4 }).catch(() => ({ items: [] as CI[] })) : none,
        staff ? assets.list({ q: needle, limit: 4 }).catch(() => ({ items: [] as Asset[] })) : none,
      ]).then(([t, a, c, s]) => live && setFound({ q: needle, items: t.items, articles: a.items, cis: c.items, assets: s.items }));
    }, 150);
    return () => {
      live = false;
      window.clearTimeout(t);
    };
  }, [q, staff]);
  const [sel, setSel] = useState(0);
  const input = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!open) {
      setQ("");
      setSel(0);
    }
  }, [open]);

  const hits = useMemo<Hit[]>(() => {
    const needle = q.trim();
    if (!needle) return [];
    const ts = (found.q === needle ? found.items : [])
      .map<Hit>((t) => ({
        id: `t${t.id}`,
        group: "Ticket",
        hash: `/ticket/${t.id}`,
        render: () => (
          <>
            <TicketIcon size={16} className="shrink-0 text-slate-400" />
            <span className="tabular shrink-0 text-xs font-bold text-slate-500">{t.key}</span>
            <span className="min-w-0 flex-1 truncate font-medium">{t.title}</span>
            <PriorityPill p={t.priority} />
            <span className="hidden sm:inline">
              <StatusPill s={t.status} label={stageOf(workflows, t)?.label} />
            </span>
          </>
        ),
      }));
    const here = found.q === needle;
    const as = (here ? found.articles : []).map<Hit>((a) => ({
      id: `a${a.id}`,
      group: "Articoli",
      hash: `/kb/${a.id}`,
      render: () => (
        <>
          <BookOpen size={16} className="shrink-0 text-slate-400" />
          <span className="tabular shrink-0 text-xs font-bold text-slate-500">{a.key}</span>
          <span className="min-w-0 flex-1 truncate font-medium">{a.title}</span>
        </>
      ),
    }));
    const cs2 = (here ? found.cis : []).map<Hit>((c) => {
      const Icon = ciType(c.type).icon;
      return {
        id: `ci${c.id}`,
        group: "CMDB",
        hash: `/cmdb/${c.id}`,
        render: () => (
          <>
            <Icon size={16} className="shrink-0" style={{ color: ciType(c.type).color }} />
            <span className="min-w-0 flex-1 truncate font-medium">{c.name}</span>
            <span className="truncate text-xs text-slate-500">{ciType(c.type).label}</span>
          </>
        ),
      };
    });
    const ss = (here ? found.assets : []).map<Hit>((a) => {
      const Icon = assetCategory(a.category).icon;
      return {
        id: `as${a.id}`,
        group: "Asset",
        hash: `/asset/${a.id}`,
        render: () => (
          <>
            <Icon size={16} className="shrink-0 text-slate-400" />
            <span className="tabular shrink-0 text-xs font-bold text-slate-500">{a.tag}</span>
            <span className="min-w-0 flex-1 truncate font-medium">{a.name}</span>
            <span className="truncate text-xs text-slate-500">{a.assignedTo}</span>
          </>
        ),
      };
    });
    const ps = people
      .filter((p) => matches(needle, p.name, p.email, p.team, p.skills.join(" ")))
      .slice(0, 4)
      .map<Hit>((p) => ({
        id: `p${p.id}`,
        group: "Persone",
        hash: p.role === "requester" ? `/ticket?f=q:${encodeURIComponent(p.name)}` : `/ticket?f=q:${encodeURIComponent(p.name)}`,
        render: () => (
          <>
            <Avatar name={p.name} size={22} />
            <span className="min-w-0 flex-1 truncate font-medium">{p.name}</span>
            <span className="truncate text-xs text-slate-500">{p.team}</span>
            <User size={14} className="text-slate-300" />
          </>
        ),
      }));
    const cs = categories
      .filter((c) => matches(needle, c.name, c.description))
      .slice(0, 4)
      .map<Hit>((c) => ({
        id: `c${c.id}`,
        group: "Categorie",
        hash: `/ticket?f=q:${encodeURIComponent(c.name)}`,
        render: () => (
          <>
            <span className="h-3 w-3 shrink-0 rounded-full" style={{ background: c.color }} />
            <span className="min-w-0 flex-1 truncate font-medium">{c.name}</span>
            <span className="text-xs text-slate-500">{c.tickets} ticket</span>
            <Tag size={14} className="text-slate-300" />
          </>
        ),
      }));
    return [...ts, ...as, ...cs2, ...ss, ...ps, ...cs];
  }, [q, found, people, categories]);

  const all = q.trim() ? [...hits, { id: "all", group: "Ticket" as const, hash: `/ticket?f=q:${encodeURIComponent(q.trim())}`, render: () => null }] : [];
  // The highlighted row must always exist in the current results, whatever the mouse hovered before.
  const cur = Math.max(0, Math.min(sel, all.length - 1));
  const pick = (h: Hit) => {
    go(h.hash);
    onClose();
  };

  if (!open) return null;
  let lastGroup = "";
  return (
    <div className="fixed inset-0 z-[60] flex items-start justify-center bg-ink-950/40 px-4 pt-[12vh] backdrop-blur-sm" onMouseDown={onClose}>
      <div
        className="w-full max-w-xl animate-pop overflow-hidden rounded-2xl bg-white shadow-[0_30px_80px_-20px_rgb(14_19_36/0.5)] ring-1 ring-line"
        onMouseDown={(e) => e.stopPropagation()}
        role="dialog"
        aria-label="Ricerca"
      >
        <label className="flex items-center gap-3 border-b border-line px-4">
          <SearchIcon size={18} className="text-slate-400" />
          <input
            ref={input}
            autoFocus
            value={q}
            onChange={(e) => {
              setQ(e.target.value);
              setSel(0);
            }}
            onKeyDown={(e) => {
              if (e.key === "Escape") onClose();
              if (e.key === "ArrowDown") {
                e.preventDefault();
                setSel(Math.min(cur + 1, all.length - 1));
              }
              if (e.key === "ArrowUp") {
                e.preventDefault();
                setSel(Math.max(cur - 1, 0));
              }
              if (e.key === "Enter") {
                e.preventDefault();
                const h = all[cur];
                if (h) pick(h);
              }
            }}
            placeholder="Cerca ticket, articoli, CI, asset, persone…"
            className="h-14 flex-1 bg-transparent text-[15px] outline-none placeholder:text-slate-400"
            aria-label="Testo da cercare"
          />
          <kbd className="rounded-md border border-line px-1.5 text-[10px] font-semibold text-slate-400">Esc</kbd>
        </label>
        <div className="max-h-[55vh] overflow-y-auto p-2">
          {!q.trim() && <p className="px-3 py-6 text-center text-sm text-slate-500">Scrivi un codice (INC-1, KB-3, AST-00001), un titolo, un CI, una persona o una categoria.</p>}
          {q.trim() && hits.length === 0 && (
            <p className="px-3 py-4 text-sm text-slate-500">{found.q === q.trim() ? `Nessun risultato per “${q.trim()}”.` : "Cerco…"}</p>
          )}
          {all.map((h, i) => {
            const header = h.id !== "all" && h.group !== lastGroup;
            lastGroup = h.group;
            return (
              <div key={h.id}>
                {header && <p className="px-3 pb-1 pt-3 text-[10px] font-bold uppercase tracking-wider text-slate-400">{h.group}</p>}
                <button
                  onMouseEnter={() => setSel(i)}
                  onClick={() => pick(h)}
                  className={`flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-left text-sm transition ${i === cur ? "bg-canvas" : ""} ${
                    h.id === "all" ? "mt-1 border-t border-line font-semibold text-volt-600" : ""
                  }`}
                >
                  {h.id === "all" ? (
                    <>
                      <ArrowRight size={16} /> Tutti i ticket che contengono “{q.trim()}”
                    </>
                  ) : (
                    h.render()
                  )}
                  {i === cur && <CornerDownLeft size={14} className="ml-auto shrink-0 text-slate-400" />}
                </button>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}
