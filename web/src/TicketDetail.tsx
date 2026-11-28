import { useEffect, useState, type FormEvent } from "react";
import { api, type Status, type Suggestion, type Ticket } from "./api";
import { Button, PriorityPill, SLABar, XLABadge, formatDate, inputClass, statusLabel } from "./ui";

const nextStatuses: Status[] = ["new", "in_progress", "pending", "resolved", "closed"];

export function TicketDetail({ id, aiEnabled, onBack }: { id: string; aiEnabled: boolean; onBack: () => void }) {
  const [t, setT] = useState<Ticket | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    api.get(id).then(setT).catch((e: Error) => setError(e.message));
  }, [id]);

  const run = async (p: Promise<Ticket>) => {
    setError("");
    try {
      setT(await p);
    } catch (e) {
      setError((e as Error).message);
    }
  };

  if (error && !t) return <p className="rounded-md bg-rose-50 p-3 text-sm text-rose-800">{error}</p>;
  if (!t) return <p className="text-sm text-slate-500">Caricamento…</p>;

  return (
    <div className="space-y-4">
      <button onClick={onBack} className="text-sm text-indigo-700 hover:underline">
        ← Tutti i ticket
      </button>
      <div className="grid gap-4 lg:grid-cols-[1fr_22rem]">
        <article className="space-y-4 rounded-lg bg-white p-6 ring-1 ring-slate-200">
          <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
            <span className="font-mono">{t.key}</span>
            <PriorityPill p={t.priority} />
            <span>{t.type === "incident" ? "Incidente" : "Richiesta"}</span>
            <span>· {t.category}</span>
          </div>
          <h1 className="text-xl font-semibold">{t.title}</h1>
          <p className="text-sm text-slate-500">
            {t.requester || "Richiedente non indicato"} · aperto il {formatDate(t.createdAt)}
          </p>
          <p className="whitespace-pre-wrap text-sm leading-6">{t.description || "Nessuna descrizione."}</p>
          {error && <p className="rounded-md bg-rose-50 p-3 text-sm text-rose-800">{error}</p>}
          <SuggestionCard ticket={t} aiEnabled={aiEnabled} onApplied={() => run(api.get(t.id))} />
        </article>

        <aside className="space-y-4">
          <section className="space-y-3 rounded-lg bg-white p-4 ring-1 ring-slate-200">
            <h2 className="text-sm font-semibold">Stato</h2>
            <select
              aria-label="Stato del ticket"
              className={inputClass}
              value={t.status}
              onChange={(e) => run(api.update(t.id, { status: e.target.value as Status }))}
            >
              {nextStatuses.map((s) => (
                <option key={s} value={s}>
                  {statusLabel[s]}
                </option>
              ))}
            </select>
            <label className="block text-sm">
              Priorità
              <select
                className={`${inputClass} mt-1`}
                value={t.priority}
                onChange={(e) => run(api.update(t.id, { priority: Number(e.target.value) }))}
              >
                {[1, 2, 3, 4].map((p) => (
                  <option key={p} value={p}>
                    P{p}
                  </option>
                ))}
              </select>
            </label>
          </section>
          <section className="space-y-2 rounded-lg bg-white p-4 ring-1 ring-slate-200">
            <h2 className="text-sm font-semibold">SLA di risoluzione</h2>
            <SLABar sla={t.sla} />
            {t.status === "pending" && <p className="text-xs text-slate-500">Il tempo è fermo mentre si attende il richiedente.</p>}
          </section>
          <section className="space-y-2 rounded-lg bg-white p-4 ring-1 ring-slate-200">
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-semibold">Esperienza (XLA)</h2>
              <XLABadge xla={t.xla} />
            </div>
            <p className="text-xs text-slate-500">
              Calcolata su soddisfazione, sforzo percepito e tono dei messaggi. Segnali disponibili: {t.xla.measured} di 3.
            </p>
            {t.status === "resolved" || t.status === "closed" ? (
              <SurveyForm ticket={t} onSubmit={(s) => run(api.survey(t.id, s))} />
            ) : (
              <p className="text-xs text-slate-500">Il questionario si apre quando il ticket è risolto.</p>
            )}
          </section>
        </aside>
      </div>
    </div>
  );
}

function SuggestionCard({ ticket, aiEnabled, onApplied }: { ticket: Ticket; aiEnabled: boolean; onApplied: () => void }) {
  const [s, setS] = useState<Suggestion | null>(null);
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState("");
  const [error, setError] = useState("");

  const ask = async () => {
    setBusy(true);
    setError("");
    setDone("");
    try {
      const r = await api.suggest(ticket.id);
      setS(r);
      setDraft(r.suggestion.draft);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const decide = async (d: "accepted" | "discarded") => {
    if (!s) return;
    const decision = d === "accepted" && draft !== s.suggestion.draft ? "edited" : d;
    try {
      await api.decide(s.interactionId, decision);
      setDone(d === "accepted" ? "Suggerimento applicato: priorità e categoria aggiornate." : "Suggerimento scartato.");
      setS(null);
      if (d === "accepted") onApplied();
    } catch (e) {
      setError((e as Error).message);
    }
  };

  return (
    <section className="rounded-lg border border-indigo-100 bg-indigo-50/50 p-4">
      <div className="flex items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold">Assistente</h2>
          <p className="text-xs text-slate-600">
            {aiEnabled ? "Suggerimento generato dal modello configurato; i dati personali vengono mascherati." : "Nessun modello configurato: si usano regole locali."}
          </p>
        </div>
        <Button variant="secondary" onClick={ask} disabled={busy}>
          {busy ? "Analisi…" : s ? "Rigenera" : "Suggerisci"}
        </Button>
      </div>
      {error && <p className="mt-3 text-sm text-rose-800">{error}</p>}
      {done && <p className="mt-3 text-sm text-emerald-800">{done}</p>}
      {s && (
        <div className="mt-4 space-y-3 text-sm">
          {s.warning && <p className="rounded bg-amber-100 p-2 text-xs text-amber-900">{s.warning}</p>}
          <dl className="grid grid-cols-[7rem_1fr] gap-x-3 gap-y-1">
            <dt className="text-slate-500">Sintesi</dt>
            <dd>{s.suggestion.summary}</dd>
            <dt className="text-slate-500">Categoria</dt>
            <dd>{s.suggestion.category}</dd>
            <dt className="text-slate-500">Priorità</dt>
            <dd>P{s.suggestion.priority}</dd>
            <dt className="text-slate-500">Perché</dt>
            <dd className="text-slate-700">{s.suggestion.why}</dd>
          </dl>
          <label className="block">
            <span className="text-slate-500">Bozza di risposta (modificabile)</span>
            <textarea rows={5} className={`${inputClass} mt-1`} value={draft} onChange={(e) => setDraft(e.target.value)} />
          </label>
          <p className="text-xs text-slate-500">
            {s.meta.fallback ? "Regole locali" : `${s.meta.provider} · ${s.meta.model}`} · {s.meta.redactions} dati mascherati · {s.meta.latencyMs} ms
          </p>
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={() => decide("discarded")}>
              Scarta
            </Button>
            <Button onClick={() => decide("accepted")}>Accetta</Button>
          </div>
        </div>
      )}
    </section>
  );
}

function SurveyForm({ ticket, onSubmit }: { ticket: Ticket; onSubmit: (s: { csat?: number; ces?: number; comment: string }) => void }) {
  const [csat, setCsat] = useState<number | undefined>(ticket.survey?.csat);
  const [ces, setCes] = useState<number | undefined>(ticket.survey?.ces);
  const [comment, setComment] = useState(ticket.survey?.comment ?? "");

  const submit = (e: FormEvent) => {
    e.preventDefault();
    onSubmit({ csat, ces, comment });
  };

  return (
    <form onSubmit={submit} className="space-y-3 border-t border-slate-100 pt-3 text-sm">
      <Scale label="Quanto è soddisfatto?" max={5} value={csat} onChange={setCsat} low="Per nulla" high="Molto" />
      <Scale label="Quanto è stato facile risolvere?" max={7} value={ces} onChange={setCes} low="Facile" high="Difficile" />
      <textarea
        rows={2}
        placeholder="Commento (facoltativo)"
        className={inputClass}
        value={comment}
        onChange={(e) => setComment(e.target.value)}
      />
      <Button type="submit" variant="secondary" disabled={csat === undefined && ces === undefined}>
        {ticket.survey ? "Aggiorna risposta" : "Invia risposta"}
      </Button>
    </form>
  );
}

function Scale({
  label,
  max,
  value,
  onChange,
  low,
  high,
}: {
  label: string;
  max: number;
  value?: number;
  onChange: (v: number) => void;
  low: string;
  high: string;
}) {
  return (
    <fieldset>
      <legend className="mb-1">{label}</legend>
      <div className="flex gap-1">
        {Array.from({ length: max }, (_, i) => i + 1).map((n) => (
          <button
            type="button"
            key={n}
            aria-pressed={value === n}
            onClick={() => onChange(n)}
            className={`h-8 w-8 rounded-md text-sm ring-1 ring-inset ${value === n ? "bg-indigo-600 text-white ring-indigo-600" : "bg-white ring-slate-300 hover:bg-slate-50"}`}
          >
            {n}
          </button>
        ))}
      </div>
      <div className="mt-0.5 flex justify-between text-xs text-slate-500" style={{ width: `${max * 2.25}rem` }}>
        <span>{low}</span>
        <span>{high}</span>
      </div>
    </fieldset>
  );
}
