import { useCallback, useEffect, useRef, useState } from "react";
import { Bell, Check, CheckCircle2, ShieldCheck, X, XCircle } from "lucide-react";
import { api, type AppNotification, type Approval } from "./api";
import { go } from "./nav";
import { Button, Card, formatDate, inputClass, timeAgo } from "./ui";

/** The request and the two answers; used in the app and on the public page. */
export function ApprovalCard({ a, decide }: { a: Approval; decide: (approve: boolean, comment: string) => Promise<void> }) {
  const [comment, setComment] = useState("");
  const [busy, setBusy] = useState<"" | "yes" | "no">("");
  const answer = async (approve: boolean) => {
    setBusy(approve ? "yes" : "no");
    try {
      await decide(approve, comment);
    } finally {
      setBusy("");
    }
  };
  return (
    <Card className="p-5">
      <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
        <span className="font-bold text-ink-950">{a.ticketKey}</span>
        {a.category && <span>· {a.category}</span>}
        <span>· chiesta {timeAgo(a.createdAt)}</span>
        {a.automation && <span>· workflow «{a.automation}»</span>}
      </div>
      <h2 className="mt-1 text-lg font-extrabold tracking-tight">{a.ticketTitle}</h2>
      <p className="text-sm text-slate-500">Richiesta di {a.requester || "un utente"}</p>
      {a.message && <p className="mt-3 rounded-xl bg-flare-50 p-3 text-sm text-ink-900 ring-1 ring-flare-100">{a.message}</p>}
      {a.description && <p className="mt-3 whitespace-pre-wrap text-sm text-slate-700">{a.description}</p>}
      {a.status === "pending" ? (
        <div className="mt-4 space-y-3">
          <label className="block text-xs font-semibold text-slate-600">
            Commento (facoltativo, obbligatorio nei fatti se respingi)
            <textarea className={`${inputClass} mt-1 min-h-20`} value={comment} onChange={(e) => setComment(e.target.value)} placeholder="Es. Ok, budget disponibile" />
          </label>
          <div className="flex flex-wrap gap-2">
            <Button onClick={() => void answer(true)} disabled={!!busy} className="!from-emerald-500 !to-teal-500 !shadow-none">
              <Check size={16} /> {busy === "yes" ? "Invio…" : "Approva"}
            </Button>
            <Button variant="secondary" onClick={() => void answer(false)} disabled={!!busy}>
              <X size={16} /> {busy === "no" ? "Invio…" : "Respingi"}
            </Button>
          </div>
        </div>
      ) : (
        <p className={`mt-4 flex items-center gap-2 rounded-xl p-3 text-sm font-semibold ${a.status === "approved" ? "bg-emerald-50 text-emerald-800" : "bg-rose-50 text-rose-800"}`}>
          {a.status === "approved" ? <CheckCircle2 size={17} /> : <XCircle size={17} />}
          {a.status === "approved" ? "Approvata" : "Respinta"} da {a.decidedBy} {a.decidedAt ? `il ${formatDate(a.decidedAt)}` : ""}
          {a.comment ? ` · «${a.comment}»` : ""}
        </p>
      )}
    </Card>
  );
}

/** #/approvazioni: the approvals asked to the signed-in person. */
export function MyApprovals({ toast }: { toast: (t: string, tone?: "ok" | "error") => void }) {
  const [list, setList] = useState<Approval[] | null>(null);
  const load = useCallback(() => api.approvals().then(setList).catch((e) => toast((e as Error).message, "error")), [toast]);
  useEffect(() => {
    void load();
  }, [load]);
  const pending = list?.filter((a) => a.status === "pending") ?? [];
  const done = list?.filter((a) => a.status !== "pending") ?? [];
  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-2xl font-extrabold tracking-tight">Approvazioni</h1>
        <p className="text-sm text-slate-500">Le richieste che i workflow ti hanno chiesto di approvare. La tua risposta fa proseguire il workflow.</p>
      </div>
      {!list && <div className="ai-shimmer h-40 rounded-2xl" />}
      {list && pending.length === 0 && <p className="rounded-2xl bg-white p-5 text-sm text-slate-500 ring-1 ring-line">Nessuna approvazione in attesa.</p>}
      {pending.map((a) => (
        <ApprovalCard
          key={a.id}
          a={a}
          decide={async (approve, comment) => {
            try {
              await api.decideApproval(a.id, { approve, comment });
              toast(approve ? "Approvata: il workflow prosegue" : "Respinta: il workflow prosegue");
              await load();
            } catch (e) {
              toast((e as Error).message, "error");
            }
          }}
        />
      ))}
      {done.length > 0 && (
        <>
          <h2 className="pt-2 text-sm font-bold uppercase tracking-[0.12em] text-slate-400">Già risposte</h2>
          {done.map((a) => (
            <ApprovalCard key={a.id} a={a} decide={async () => undefined} />
          ))}
        </>
      )}
    </div>
  );
}

/** #/approvazione/<token>: opened from the email, without signing in. */
export function PublicApproval({ token }: { token: string }) {
  const [a, setA] = useState<Approval | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    api
      .approvalByToken(token)
      .then(setA)
      .catch((e) => setError((e as Error).message === "non trovato" ? "Il link non è valido o la richiesta non esiste più." : (e as Error).message));
  }, [token]);
  return (
    <div className="min-h-screen bg-canvas px-4 py-10">
      <div className="mx-auto max-w-xl space-y-4">
        <div className="flex items-center gap-2 text-sm font-extrabold tracking-[0.18em]">
          <ShieldCheck size={20} className="text-flare-500" /> ALVEO · Approvazione
        </div>
        {error && <p className="rounded-2xl bg-rose-50 p-4 text-sm text-rose-800 ring-1 ring-rose-200">{error}</p>}
        {!a && !error && <div className="ai-shimmer h-60 rounded-2xl" />}
        {a && (
          <ApprovalCard
            a={a}
            decide={async (approve, comment) => {
              try {
                setA(await api.decideByToken(token, { approve, comment }));
                setError("");
              } catch (e) {
                setError((e as Error).message);
              }
            }}
          />
        )}
        <p className="text-center text-xs text-slate-400">Questo link vale solo per te: non inoltrarlo.</p>
      </div>
    </div>
  );
}

/** The bell in the top bar, with the latest notifications. */
export function NotificationBell() {
  const [data, setData] = useState<{ items: AppNotification[]; unread: number }>({ items: [], unread: 0 });
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const load = useCallback(() => api.notifications().then(setData).catch(() => undefined), []);
  useEffect(() => {
    void load();
    const t = window.setInterval(load, 30_000);
    return () => window.clearInterval(t);
  }, [load]);
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => !ref.current?.contains(e.target as globalThis.Node) && setOpen(false);
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);
  const visit = async (n: AppNotification) => {
    setOpen(false);
    if (!n.readAt) await api.readNotifications(n.id).catch(() => undefined);
    void load();
    if (n.link) go(n.link.replace(/^#/, ""));
  };
  return (
    <div className="relative" ref={ref}>
      <button
        type="button"
        onClick={() => {
          setOpen(!open);
          if (!open) void load();
        }}
        className="relative rounded-xl bg-white p-2 text-slate-600 ring-1 ring-line transition hover:ring-slate-300"
        aria-label={`Notifiche${data.unread ? `, ${data.unread} da leggere` : ""}`}
      >
        <Bell size={18} />
        {data.unread > 0 && (
          <span className="tabular absolute -right-1.5 -top-1.5 min-w-5 rounded-full bg-flare-500 px-1 text-center text-[11px] font-bold leading-5 text-white">{data.unread}</span>
        )}
      </button>
      {open && (
        <div className="absolute right-0 z-30 mt-2 w-[min(22rem,calc(100vw-2rem))] overflow-hidden rounded-2xl bg-white shadow-2xl ring-1 ring-line" role="dialog" aria-label="Notifiche">
          <div className="flex items-center justify-between border-b border-line px-4 py-3">
            <p className="text-sm font-bold">Notifiche</p>
            {data.unread > 0 && (
              <button type="button" className="text-xs font-semibold text-volt-600 hover:underline" onClick={() => void api.readNotifications().then(load)}>
                Segna tutte come lette
              </button>
            )}
          </div>
          {data.items.length === 0 ? (
            <p className="px-4 py-6 text-center text-sm text-slate-500">Nessuna notifica.</p>
          ) : (
            <ul className="max-h-96 divide-y divide-line overflow-y-auto">
              {data.items.map((n) => (
                <li key={n.id}>
                  <button type="button" onClick={() => void visit(n)} className={`block w-full px-4 py-3 text-left transition hover:bg-canvas ${n.readAt ? "" : "bg-flare-50/60"}`}>
                    <p className="text-sm font-semibold">{n.title}</p>
                    {n.body && <p className="line-clamp-2 text-xs text-slate-500">{n.body}</p>}
                    <p className="mt-0.5 text-[11px] text-slate-400">{timeAgo(n.createdAt)}</p>
                  </button>
                </li>
              ))}
            </ul>
          )}
          <a href="#/approvazioni" onClick={() => setOpen(false)} className="block border-t border-line px-4 py-2.5 text-center text-xs font-semibold text-volt-600 hover:bg-canvas">
            Vai alle approvazioni
          </a>
        </div>
      )}
    </div>
  );
}
