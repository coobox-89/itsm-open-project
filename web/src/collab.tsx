import { useEffect, useRef, useState } from "react";
import { Bell, BellOff, CheckSquare, Eye, ListChecks, PenLine, Plus, Trash2 } from "lucide-react";
import { api, type ChecklistItem, type ChecklistTemplate, type Viewer } from "./api";
import { useStore } from "./store";
import { Avatar, Card, inputClass } from "./ui";

// Working together on a ticket: who else has it open, following it,
// mentions in messages and the checklist.

/** Tells the server the ticket is open (and whether we are writing) and
 * returns the other people on it. */
export function usePresence(ticketId: string, editing: boolean, enabled: boolean) {
  const [viewers, setViewers] = useState<Viewer[]>([]);
  const editingRef = useRef(editing);
  editingRef.current = editing;
  const beat = useRef<() => void>(() => undefined);
  useEffect(() => {
    if (!enabled) return;
    let live = true;
    beat.current = () => {
      if (document.hidden) return;
      api
        .presence(ticketId, editingRef.current)
        .then((v) => live && setViewers(v))
        .catch(() => undefined);
    };
    beat.current();
    const timer = window.setInterval(() => beat.current(), 15_000);
    return () => {
      live = false;
      window.clearInterval(timer);
      void api.leave(ticketId).catch(() => undefined);
    };
  }, [ticketId, enabled]);
  // Starting or stopping to write is told at once.
  useEffect(() => {
    if (enabled) beat.current();
  }, [editing, enabled]);
  return viewers;
}

export function PresenceBar({ viewers }: { viewers: Viewer[] }) {
  if (viewers.length === 0) return null;
  const writing = viewers.filter((v) => v.editing);
  const names = (l: Viewer[]) => l.map((v) => v.person).join(", ");
  return (
    <div role="status" className={`flex animate-rise items-center gap-3 rounded-2xl px-4 py-2.5 text-sm ring-1 ${writing.length ? "bg-amber-50 text-amber-900 ring-amber-200" : "bg-volt-50 text-volt-800 ring-volt-100"}`}>
      <div className="flex -space-x-2">
        {viewers.slice(0, 3).map((v) => (
          <span key={v.person} className="rounded-full ring-2 ring-white">
            <Avatar name={v.person} size={24} />
          </span>
        ))}
      </div>
      {writing.length ? (
        <p className="flex items-center gap-1.5">
          <PenLine size={15} /> <b>{names(writing)}</b> sta scrivendo su questo ticket: controlla prima di rispondere.
        </p>
      ) : (
        <p className="flex items-center gap-1.5">
          <Eye size={15} /> Anche <b>{names(viewers)}</b> sta guardando questo ticket.
        </p>
      )}
    </div>
  );
}

export function FollowButton({ ticketId, followers, me, onChange }: { ticketId: string; followers: string[]; me: string; onChange: (f: string[]) => void }) {
  const { toast } = useStore();
  const on = followers.some((f) => f.toLowerCase() === me.toLowerCase());
  const others = followers.filter((f) => f.toLowerCase() !== me.toLowerCase());
  return (
    <button
      onClick={async () => {
        try {
          onChange(await api.follow(ticketId, !on));
          toast(on ? "Non segui più il ticket" : "Segui il ticket: ti avvisiamo a ogni novità");
        } catch (e) {
          toast((e as Error).message, "error");
        }
      }}
      aria-pressed={on}
      title={followers.length ? `Lo seguono: ${followers.join(", ")}` : "Ricevi una notifica a ogni messaggio e cambio di fase"}
      className={`inline-flex items-center gap-1.5 rounded-xl px-3 py-2 text-xs font-bold ring-1 transition ${on ? "bg-volt-50 text-volt-700 ring-volt-200" : "bg-white text-slate-600 ring-line hover:ring-slate-300"}`}
    >
      {on ? <BellOff size={14} /> : <Bell size={14} />}
      {on ? "Smetti di seguire" : "Segui"}
      {others.length > 0 && <span className="tabular rounded-full bg-canvas px-1.5 text-[10px] text-slate-500">+{others.length}</span>}
    </button>
  );
}

/** The @name being typed at the end of the text, if any. */
export function mentionQuery(text: string): string | null {
  const m = /(^|\s)@([\p{L}' -]{0,30})$/u.exec(text);
  if (!m) return null;
  const q = m[2]!;
  return q.includes("  ") ? null : q;
}

/** Suggests the people of the service desk while an @name is typed. */
export function MentionList({ text, onPick }: { text: string; onPick: (text: string) => void }) {
  const { people } = useStore();
  const q = mentionQuery(text);
  if (q === null) return null;
  const list = people
    .filter((p) => p.active && p.role !== "requester" && p.name.toLowerCase().includes(q.trim().toLowerCase()))
    .slice(0, 5);
  if (list.length === 0) return null;
  return (
    <ul role="listbox" aria-label="Persone da menzionare" className="mt-1 w-fit animate-rise overflow-hidden rounded-xl bg-white py-1 text-sm shadow-lg ring-1 ring-line">
      {list.map((p) => (
        <li key={p.id}>
          <button
            type="button"
            role="option"
            aria-selected={false}
            className="flex w-full items-center gap-2 px-3 py-1.5 text-left hover:bg-canvas"
            onClick={() => onPick(text.slice(0, text.length - q.length) + p.name + " ")}
          >
            <Avatar name={p.name} size={20} /> {p.name}
            {p.team && <span className="text-xs text-slate-400">{p.team}</span>}
          </button>
        </li>
      ))}
    </ul>
  );
}

export function ChecklistCard({ ticketId, items, onChange }: { ticketId: string; items: ChecklistItem[]; onChange: (items: ChecklistItem[]) => void }) {
  const { toast } = useStore();
  const [text, setText] = useState("");
  const [templates, setTemplates] = useState<ChecklistTemplate[] | null>(null);
  const done = items.filter((i) => i.done).length;
  const act = async (p: () => Promise<ChecklistItem[]>) => {
    try {
      onChange(await p());
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };
  return (
    <Card className="p-5">
      <div className="flex items-center justify-between">
        <p className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-400">
          <ListChecks size={13} /> Checklist
        </p>
        {items.length > 0 && (
          <span className="tabular text-xs font-bold text-slate-500" aria-label="Punti fatti">
            {done}/{items.length}
          </span>
        )}
      </div>
      {items.length > 0 && (
        <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-canvas">
          <div className="h-full rounded-full bg-gradient-to-r from-ok to-emerald-400 transition-all" style={{ width: `${(done / items.length) * 100}%` }} />
        </div>
      )}
      <ul className="mt-3 space-y-1" aria-label="Checklist">
        {items.map((i) => (
          <li key={i.id} className="group flex items-start gap-2 rounded-lg px-1 py-1 text-sm hover:bg-canvas">
            <input
              type="checkbox"
              className="mt-0.5 accent-[var(--color-ok)]"
              checked={i.done}
              aria-label={i.text}
              onChange={(e) => {
                // The tick shows at once; the server's answer adds who and when.
                const done = e.target.checked;
                const optimistic = items.map((x) => (x.id === i.id ? { ...x, done } : x));
                onChange(optimistic);
                api
                  .checkItem(i.id, done)
                  .then((c) => onChange(optimistic.map((x) => (x.id === c.id ? c : x))))
                  .catch((err) => {
                    onChange(items);
                    toast((err as Error).message, "error");
                  });
              }}
            />
            <span className={`min-w-0 flex-1 ${i.done ? "text-slate-400 line-through" : ""}`} title={i.done && i.doneBy ? `Fatto da ${i.doneBy}` : undefined}>
              {i.text}
            </span>
            <button
              className="rounded p-0.5 text-slate-300 opacity-0 hover:text-breach group-hover:opacity-100 focus:opacity-100"
              aria-label={`Togli ${i.text}`}
              onClick={() =>
                void act(async () => {
                  await api.deleteItem(i.id);
                  return items.filter((x) => x.id !== i.id);
                })
              }
            >
              <Trash2 size={13} />
            </button>
          </li>
        ))}
      </ul>
      <form
        className="mt-2 flex gap-1.5"
        onSubmit={async (e) => {
          e.preventDefault();
          if (!text.trim()) return;
          await act(() => api.addChecklist(ticketId, text.split("\n")));
          setText("");
        }}
      >
        <input value={text} onChange={(e) => setText(e.target.value)} placeholder="Aggiungi un punto" aria-label="Nuovo punto della checklist" className={`${inputClass} !py-1.5`} />
        <button type="submit" className="rounded-xl bg-ink-950 px-3 text-xs font-bold text-white hover:bg-ink-900" aria-label="Aggiungi il punto">
          <Plus size={14} />
        </button>
      </form>
      {templates === null ? (
        <button
          className="mt-2 inline-flex items-center gap-1.5 text-xs font-semibold text-slate-500 hover:text-ink-900"
          onClick={() =>
            api
              .checklistTemplates()
              .then(setTemplates)
              .catch(() => setTemplates([]))
          }
        >
          <CheckSquare size={13} /> Usa un modello
        </button>
      ) : templates.length === 0 ? (
        <p className="mt-2 text-xs text-slate-400">Nessun modello: li crei in Console admin → Risposte e macro.</p>
      ) : (
        <select
          className={`${inputClass} mt-2 !py-1.5 text-xs`}
          aria-label="Modello di checklist"
          value=""
          onChange={(e) => {
            const id = e.target.value;
            if (id) void act(() => api.applyChecklist(ticketId, id)).then(() => setTemplates(null));
          }}
        >
          <option value="">Scegli un modello…</option>
          {templates.map((t) => (
            <option key={t.id} value={t.id}>
              {t.name} ({t.items.length} punti)
            </option>
          ))}
        </select>
      )}
    </Card>
  );
}
