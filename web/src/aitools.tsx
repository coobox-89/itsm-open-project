import { useEffect, useRef, useState } from "react";
import { Copy, Loader2, Sparkles, Undo2, Wand2 } from "lucide-react";
import { api, type SimilarTicket } from "./api";
import { useStore } from "./store";
import { Card, StatusPill } from "./ui";

// The assistant on the ticket page: writing tools in the editor, the
// summary of the conversation and similar tickets.

const actions: [string, string][] = [
  ["improve", "Migliora il testo"],
  ["fix", "Correggi ortografia e grammatica"],
  ["shorter", "Rendi più breve"],
  ["formal", "Tono più formale"],
  ["friendly", "Tono più cordiale"],
  ["en", "Traduci in inglese"],
  ["de", "Traduci in tedesco"],
  ["fr", "Traduci in francese"],
  ["es", "Traduci in spagnolo"],
  ["it", "Traduci in italiano"],
];

/** A menu of writing tools on the text of the editor, with undo. */
export function WriteTools({ ticketId, text, onText }: { ticketId: string; text: string; onText: (t: string) => void }) {
  const { toast, session } = useStore();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState("");
  const [before, setBefore] = useState<string | null>(null);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => !ref.current?.contains(e.target as Node) && setOpen(false);
    window.addEventListener("mousedown", close);
    return () => window.removeEventListener("mousedown", close);
  }, [open]);
  if (session?.assistantEnabled === false) return null;
  const run = async (action: string, label: string) => {
    setOpen(false);
    setBusy(label);
    try {
      const out = await api.rewrite(ticketId, action, text);
      setBefore(text);
      onText(out);
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy("");
    }
  };
  return (
    <div ref={ref} className="relative inline-flex items-center gap-1">
      <button
        type="button"
        disabled={!text.trim() || !!busy}
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
        className="inline-flex items-center gap-1.5 rounded-xl px-2.5 py-1.5 text-xs font-semibold text-volt-600 ring-1 ring-volt-100 transition hover:bg-volt-50 disabled:opacity-40"
      >
        {busy ? <Loader2 size={14} className="animate-spin" /> : <Wand2 size={14} />} {busy || "Scrivi con l'AI"}
      </button>
      {before !== null && !busy && (
        <button
          type="button"
          onClick={() => {
            onText(before);
            setBefore(null);
          }}
          className="inline-flex items-center gap-1 rounded-lg px-2 py-1.5 text-xs font-semibold text-slate-500 hover:text-ink-900"
        >
          <Undo2 size={13} /> Annulla
        </button>
      )}
      {open && (
        <ul role="menu" aria-label="Strumenti di scrittura" className="absolute bottom-full left-0 z-20 mb-1 w-60 animate-rise overflow-hidden rounded-xl bg-white py-1 text-sm shadow-xl ring-1 ring-line">
          {actions.map(([a, l]) => (
            <li key={a}>
              <button type="button" role="menuitem" className="w-full px-3 py-1.5 text-left hover:bg-canvas" onClick={() => void run(a, l)}>
                {l}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

/** The summary of the conversation and the tickets that look like this one. */
export function AssistCard({ ticketId, version }: { ticketId: string; version: string }) {
  const { toast, session } = useStore();
  const [summary, setSummary] = useState("");
  const [busy, setBusy] = useState(false);
  const [similar, setSimilar] = useState<{ items: SimilarTicket[]; method: string } | null>(null);
  useEffect(() => {
    let live = true;
    api
      .similar(ticketId)
      .then((r) => live && setSimilar(r))
      .catch(() => live && setSimilar({ items: [], method: "text" }));
    return () => {
      live = false;
    };
  }, [ticketId, version]);
  const off = session?.assistantEnabled === false;
  return (
    <Card className="p-5">
      <p className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-400">
        <Sparkles size={13} className="text-volt-500" /> Ticket simili
      </p>
      {!similar ? (
        <div className="ai-shimmer mt-3 h-14 rounded-xl" />
      ) : similar.items.length === 0 ? (
        <p className="mt-2 text-xs text-slate-500">Nessun ticket simile.</p>
      ) : (
        <ul className="mt-3 space-y-1.5" aria-label="Ticket simili">
          {similar.items.map((s) => (
            <li key={s.id} className="rounded-xl bg-canvas px-2.5 py-2 text-sm">
              <a href={`#/ticket/${s.id}`} className="flex items-center gap-2">
                <span className="tabular shrink-0 font-bold text-slate-600">{s.key}</span>
                <span className="min-w-0 flex-1 truncate">{s.title}</span>
                <StatusPill s={s.status} />
              </a>
              {s.resolution && <p className="mt-1 line-clamp-2 text-xs text-slate-500">Soluzione: {s.resolution}</p>}
            </li>
          ))}
        </ul>
      )}
      {similar && similar.items.length > 0 && <p className="mt-2 text-[11px] text-slate-400">{similar.method === "semantic" ? "Per significato (embedding)" : "Per parole in comune"}</p>}
      {!off && (
        <div className="mt-4 border-t border-line pt-4">
          {summary ? (
            <div className="animate-rise">
              <p className="whitespace-pre-wrap text-sm leading-6 text-slate-700">{summary}</p>
              <button className="mt-2 inline-flex items-center gap-1.5 text-xs font-semibold text-slate-500 hover:text-ink-900" onClick={() => void navigator.clipboard?.writeText(summary).then(() => toast("Riassunto copiato"))}>
                <Copy size={13} /> Copia
              </button>
            </div>
          ) : (
            <button
              disabled={busy}
              className="inline-flex items-center gap-1.5 text-xs font-semibold text-volt-600 hover:text-volt-700 disabled:opacity-50"
              onClick={async () => {
                setBusy(true);
                try {
                  setSummary(await api.summarize(ticketId));
                } catch (e) {
                  toast((e as Error).message, "error");
                } finally {
                  setBusy(false);
                }
              }}
            >
              {busy ? <Loader2 size={13} className="animate-spin" /> : <Wand2 size={13} />} Riassumi la conversazione
            </button>
          )}
        </div>
      )}
    </Card>
  );
}
