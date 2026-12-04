import { useEffect, useState } from "react";
import { AlertTriangle, BookOpen, Boxes, FilePlus2, Link2, MessageSquarePlus, Plus, Sparkles, X } from "lucide-react";
import { assets, kb, links, type Article, type AssetRef, type Ticket, type TicketKnowledge, type TicketLinks } from "./api";
import { WarrantyPill, assetCategory, ciType } from "./catalog";
import { CIIcon, CIPicker } from "./Cmdb";
import { go } from "./nav";
import { useStore } from "./store";
import { Button, Card, inputClass } from "./ui";

/** Event that puts text in the reply box of the ticket. */
export const COMPOSE = "alveo:compose";

function AssetPicker({ onPick, exclude }: { onPick: (a: AssetRef) => void; exclude: string[] }) {
  const [q, setQ] = useState("");
  const [items, setItems] = useState<AssetRef[]>([]);
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (!open) return;
    let live = true;
    const t = window.setTimeout(() => {
      assets
        .list({ q: q.trim(), limit: 8 })
        .then((p) => live && setItems(p.items.filter((a) => !exclude.includes(a.id))))
        .catch(() => live && setItems([]));
    }, 150);
    return () => {
      live = false;
      window.clearTimeout(t);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [q, open]);
  return (
    <div className="relative">
      <input
        value={q}
        onChange={(e) => (setQ(e.target.value), setOpen(true))}
        onFocus={() => setOpen(true)}
        onBlur={() => window.setTimeout(() => setOpen(false), 150)}
        placeholder="Cerca un asset per codice, seriale, persona…"
        aria-label="Asset da collegare"
        className={inputClass}
      />
      {open && items.length > 0 && (
        <ul className="absolute z-30 mt-1 max-h-64 w-full overflow-y-auto rounded-xl bg-white p-1 shadow-xl ring-1 ring-line" role="listbox">
          {items.map((a) => {
            const Icon = assetCategory(a.category).icon;
            return (
              <li key={a.id}>
                <button
                  type="button"
                  role="option"
                  aria-selected={false}
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => (onPick(a), setQ(""), setOpen(false))}
                  className="flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-sm hover:bg-canvas"
                >
                  <Icon size={14} className="shrink-0 text-slate-500" />
                  <span className="min-w-0 flex-1 truncate">
                    <b className="tabular">{a.tag}</b> · {a.name}
                  </span>
                  <span className="shrink-0 truncate text-[11px] text-slate-500">{a.assignedTo}</span>
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}

/** Configuration items and assets of a ticket, with the impact of the fault. */
export function ConfigPanel({ ticket }: { ticket: Ticket }) {
  const { toast } = useStore();
  const [data, setData] = useState<TicketLinks | null>(null);
  const [adding, setAdding] = useState<"" | "ci" | "asset">("");
  useEffect(() => {
    links.get(ticket.id).then(setData).catch(() => setData(null));
  }, [ticket.id, ticket.updatedAt]);
  if (!data) return null;

  const run = async (p: Promise<TicketLinks>, msg: string) => {
    try {
      setData(await p);
      setAdding("");
      toast(msg);
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };

  return (
    <Card className="space-y-3 p-5" aria-label="Configuration item e asset">
      <div className="flex items-center justify-between">
        <p className="text-xs font-bold uppercase tracking-wider text-slate-400">CMDB e asset</p>
        <Boxes size={14} className="text-slate-400" />
      </div>
      {data.cis.length === 0 && data.assets.length === 0 && <p className="rounded-xl bg-canvas p-3 text-xs text-slate-500">Nessun elemento collegato: indica cosa è guasto per vedere l'impatto.</p>}
      {data.cis.map((c) => (
        <div key={c.id} className="rounded-xl bg-canvas p-3">
          <div className="flex items-center gap-2">
            <CIIcon type={c.type} size={12} />
            <a href={`#/cmdb/${c.id}`} className="min-w-0 flex-1 truncate text-sm font-bold hover:text-volt-600">
              {c.name}
            </a>
            <button onClick={() => void run(links.remove(ticket.id, "ci", c.id), `${c.name} scollegato`)} className="rounded p-0.5 text-slate-400 hover:text-breach" aria-label={`Scollega ${c.name}`}>
              <X size={14} />
            </button>
          </div>
          <p className="mt-1 text-[11px] text-slate-500">
            {ciType(c.type).label}
            {c.supportGroup && ` · ${c.supportGroup}`} · collegato da {c.linkedBy}
          </p>
          {(c.services.length > 0 || c.impacted > 0) && (
            <p className="mt-2 flex items-start gap-1.5 text-xs font-semibold text-flare-700">
              <AlertTriangle size={13} className="mt-px shrink-0" />
              <span>
                Impatta {c.impacted} elementi{c.services.length > 0 && <> · servizi: {c.services.join(", ")}</>}
              </span>
            </p>
          )}
          {c.otherOpen > 0 && (
            <a href={`#/cmdb/${c.id}`} className="mt-1 block text-xs font-semibold text-volt-600 hover:underline">
              Altri {c.otherOpen} ticket aperti su questo elemento: possibile problem
            </a>
          )}
        </div>
      ))}
      {data.assets.map((a) => {
        const Icon = assetCategory(a.category).icon;
        return (
          <div key={a.id} className="flex items-center gap-2 rounded-xl bg-canvas p-3">
            <Icon size={16} className="shrink-0 text-slate-500" />
            <a href={`#/asset/${a.id}`} className="min-w-0 flex-1 truncate text-sm hover:text-volt-600">
              <b className="tabular">{a.tag}</b> · {a.name}
            </a>
            <WarrantyPill w={a.warranty} />
            <button onClick={() => void run(links.remove(ticket.id, "asset", a.id), `${a.tag} scollegato`)} className="rounded p-0.5 text-slate-400 hover:text-breach" aria-label={`Scollega ${a.tag}`}>
              <X size={14} />
            </button>
          </div>
        );
      })}
      {data.requesterAssets.length > 0 && (
        <div>
          <p className="mb-1.5 text-[11px] font-semibold text-slate-500">Dispositivi di {ticket.requester}</p>
          <div className="flex flex-wrap gap-1.5">
            {data.requesterAssets.map((a) => (
              <button
                key={a.id}
                onClick={() => void run(links.add(ticket.id, "asset", a.id), `${a.tag} collegato`)}
                className="inline-flex items-center gap-1 rounded-full bg-white px-2.5 py-1 text-xs font-semibold ring-1 ring-line hover:ring-volt-400"
                title={`Collega ${a.name}`}
              >
                <Plus size={12} /> {a.tag} · {a.name}
              </button>
            ))}
          </div>
        </div>
      )}
      {adding === "ci" && <CIPicker onPick={(c) => void run(links.add(ticket.id, "ci", c.id), `${c.name} collegato`)} exclude={data.cis.map((c) => c.id)} />}
      {adding === "asset" && <AssetPicker onPick={(a) => void run(links.add(ticket.id, "asset", a.id), `${a.tag} collegato`)} exclude={data.assets.map((a) => a.id)} />}
      <div className="flex gap-2">
        <Button variant="secondary" className="flex-1 px-2 text-xs" onClick={() => setAdding(adding === "ci" ? "" : "ci")}>
          <Link2 size={14} /> Collega CI
        </Button>
        <Button variant="secondary" className="flex-1 px-2 text-xs" onClick={() => setAdding(adding === "asset" ? "" : "asset")}>
          <Link2 size={14} /> Collega asset
        </Button>
      </div>
    </Card>
  );
}

function ArticleRow({ a, children }: { a: Article; children?: React.ReactNode }) {
  return (
    <li className="rounded-xl bg-canvas p-3">
      <a href={`#/kb/${a.id}`} className="block">
        <span className="tabular text-[11px] font-bold text-slate-500">{a.key}</span>
        <span className="block text-sm font-semibold hover:text-volt-600">{a.title}</span>
        {a.summary && <span className="mt-0.5 line-clamp-2 block text-xs text-slate-600">{a.summary}</span>}
      </a>
      {children && <div className="mt-2 flex flex-wrap gap-1.5">{children}</div>}
    </li>
  );
}

const chip = "inline-flex items-center gap-1 rounded-full bg-white px-2.5 py-1 text-[11px] font-bold ring-1 ring-line transition hover:ring-volt-400";

/** Articles linked to the ticket and the ones that may solve it. */
export function KnowledgePanel({ ticket, staff }: { ticket: Ticket; staff: boolean }) {
  const { toast } = useStore();
  const [k, setK] = useState<TicketKnowledge | null>(null);
  useEffect(() => {
    kb.forTicket(ticket.id).then(setK).catch(() => setK(null));
  }, [ticket.id, ticket.updatedAt]);
  if (!k) return null;
  const done = ticket.status === "resolved" || ticket.status === "closed";

  if (!staff) {
    const all = [...k.linked, ...k.suggested];
    if (all.length === 0) return null;
    return (
      <Card className="p-5" aria-label="Articoli utili">
        <p className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-400">
          <BookOpen size={14} /> Potrebbero aiutarti
        </p>
        <ul className="mt-3 space-y-2">
          {all.map((a) => (
            <ArticleRow key={a.id} a={a} />
          ))}
        </ul>
      </Card>
    );
  }

  const run = async (p: Promise<TicketKnowledge>, msg: string) => {
    try {
      setK(await p);
      toast(msg);
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };
  const use = async (a: Article) => {
    try {
      const full = await kb.get(a.id);
      const text = a.audience === "public" ? `${full.summary || full.title}\n\nTrova la guida completa nella knowledge base: ${full.key} · ${full.title}.` : full.summary || full.body.slice(0, 600);
      window.dispatchEvent(new CustomEvent(COMPOSE, { detail: { text, kind: a.audience === "public" ? "reply" : "note" } }));
      if (!k.linked.some((x) => x.id === a.id)) setK(await kb.link(ticket.id, a.id));
      toast(`${a.key} nel testo della ${a.audience === "public" ? "risposta" : "nota"}`);
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };

  return (
    <Card className="p-5" aria-label="Knowledge base">
      <div className="flex items-center justify-between gap-2">
        <p className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-400">
          <BookOpen size={14} /> Knowledge base
        </p>
        <button onClick={() => go(`/kb/nuovo?ticket=${ticket.id}`)} className="inline-flex items-center gap-1 text-xs font-bold text-volt-600 hover:underline">
          <FilePlus2 size={13} /> {done ? "Scrivi la soluzione come articolo" : "Nuovo articolo dal ticket"}
        </button>
      </div>
      {k.linked.length > 0 && (
        <>
          <p className="mt-3 text-[11px] font-semibold text-slate-500">Collegati al ticket</p>
          <ul className="mt-1.5 space-y-2">
            {k.linked.map((a) => (
              <ArticleRow key={a.id} a={a}>
                <button className={chip} onClick={() => void use(a)}>
                  <MessageSquarePlus size={12} /> Usa nella {a.audience === "public" ? "risposta" : "nota"}
                </button>
                <button className={chip} onClick={() => void run(kb.unlink(ticket.id, a.id), `${a.key} scollegato`)}>
                  <X size={12} /> Scollega
                </button>
              </ArticleRow>
            ))}
          </ul>
        </>
      )}
      <p className="mt-3 flex items-center gap-1 text-[11px] font-semibold text-slate-500">
        <Sparkles size={12} className="text-volt-500" /> Suggeriti dal testo del ticket
      </p>
      {k.suggested.length === 0 ? (
        <p className="mt-1.5 rounded-xl bg-canvas p-3 text-xs text-slate-500">Nessun articolo pubblicato somiglia a questo ticket.</p>
      ) : (
        <ul className="mt-1.5 space-y-2">
          {k.suggested.map((a) => (
            <ArticleRow key={a.id} a={a}>
              <button className={chip} onClick={() => void use(a)}>
                <MessageSquarePlus size={12} /> Usa nella {a.audience === "public" ? "risposta" : "nota"}
              </button>
              <button className={chip} onClick={() => void run(kb.link(ticket.id, a.id), `${a.key} collegato`)}>
                <Link2 size={12} /> Collega
              </button>
            </ArticleRow>
          ))}
        </ul>
      )}
    </Card>
  );
}

/** Devices of a requester, shown while they open a ticket. */
export function useMyAssets(enabled: boolean) {
  const [items, setItems] = useState<AssetRef[]>([]);
  useEffect(() => {
    if (!enabled) return;
    assets.mine().then(setItems).catch(() => setItems([]));
  }, [enabled]);
  return items;
}

/** Articles that may answer what the person is typing, before the ticket exists. */
export function Deflection({ text, category }: { text: string; category: string }) {
  const [items, setItems] = useState<Article[]>([]);
  useEffect(() => {
    const words = text.trim().split(/\s+/).filter((w) => w.length > 2);
    if (words.length < 2) {
      setItems([]);
      return;
    }
    let live = true;
    const t = window.setTimeout(() => {
      kb.suggest(text, category, 3)
        .then((r) => live && setItems(r))
        .catch(() => live && setItems([]));
    }, 400);
    return () => {
      live = false;
      window.clearTimeout(t);
    };
  }, [text, category]);
  if (items.length === 0) return null;
  return (
    <Card className="animate-rise border-l-4 border-volt-500 p-5" aria-label="Soluzioni suggerite">
      <p className="flex items-center gap-1.5 text-sm font-bold">
        <Sparkles size={16} className="text-volt-500" /> Forse la soluzione c'è già
      </p>
      <ul className="mt-3 space-y-2">
        {items.map((a) => (
          <li key={a.id}>
            <a href={`#/kb/${a.id}`} target="_blank" rel="noreferrer" className="block rounded-xl bg-canvas p-3 hover:bg-volt-50/60">
              <span className="block text-sm font-semibold">{a.title}</span>
              {a.summary && <span className="mt-0.5 line-clamp-2 block text-xs text-slate-600">{a.summary}</span>}
            </a>
          </li>
        ))}
      </ul>
      <p className="mt-2 text-[11px] text-slate-500">Gli articoli si aprono in una nuova scheda: il ticket che stai scrivendo resta qui.</p>
    </Card>
  );
}

