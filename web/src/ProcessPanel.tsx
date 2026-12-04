import { useEffect, useMemo, useState } from "react";
import { ArrowRight, Check, CheckCircle2, ClipboardList, Hand, Hourglass, Repeat2, Save, ShieldCheck, Sparkles, X } from "lucide-react";
import type { PNode, Stage, Ticket, Workflow } from "./api";
import { checkLabel, checkDone, choicesFrom, actionText, FieldInput, fieldText, missing, missingEntry, type Choice } from "./itil";
import { typeLabel } from "./store";
import { Button, Card } from "./ui";

type Update = {
  stage?: string;
  fields?: Record<string, string>;
  take?: boolean;
  answers?: Record<string, string>;
};

/** The process of the ticket type: where the ticket is, what the stage
 * still needs, and the ways forward with their questions and actions. */
export function ProcessPanel({ ticket, wf, onUpdate }: { ticket: Ticket; wf: Workflow; onUpdate: (u: Update, msg: string) => Promise<boolean> }) {
  const cur: Stage = wf.stages.find((s) => s.key === ticket.stage) ?? wf.stages[0]!;
  const visited = new Set(ticket.history.map((h) => h.stage));
  const [answers, setAnswers] = useState<Record<string, string>>({});
  const [pending, setPending] = useState<{ node: PNode; stage: Stage; need: string[]; values: Record<string, string> } | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    setAnswers({});
    setPending(null);
  }, [ticket.stage, ticket.type]);
  const choices = useMemo(() => choicesFrom(wf, ticket), [wf, ticket]);
  const blockers = missing(wf, cur, ticket);
  const approval = cur.kind === "approval";

  const go = async (node: PNode, values: Record<string, string> = {}) => {
    const stage = wf.stages.find((s) => s.key === node.id);
    if (node.type === "stage" && stage) {
      const need = missingEntry(stage, { ...ticket.fields, ...values });
      if (need.length > 0) {
        setPending({ node, stage, need, values });
        return;
      }
    }
    setBusy(true);
    const label = node.type === "convert" ? `Convertito in ${typeLabel[node.data.to] ?? node.data.to}` : node.type === "approval" ? "Approvazione chiesta" : `Fase: ${node.data.label}`;
    const ok = await onUpdate({ stage: node.id, answers, ...(Object.keys(values).length ? { fields: values } : {}) }, label);
    setBusy(false);
    if (ok) setPending(null);
  };

  return (
    <Card className="p-5">
      <div className="flex items-center justify-between gap-2">
        <p className="text-xs font-bold uppercase tracking-wider text-slate-400">Processo {wf.label}</p>
        <span className="flex gap-1">
          {wf.custom && <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide text-emerald-700">Personalizzato</span>}
          <span
            className={`rounded-full px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide ${wf.mode === "swarming" ? "bg-amber-50 text-amber-700" : "bg-volt-50 text-volt-700"}`}
          >
            {wf.mode === "swarming" ? "Swarming" : "ITIL"}
          </span>
        </span>
      </div>
      <ol className="mt-3 space-y-0.5" aria-label="Fasi del workflow">
        {wf.stages.map((s) => {
          const here = s.key === cur.key;
          const done = !here && visited.has(s.key);
          return (
            <li
              key={s.key}
              aria-current={here ? "step" : undefined}
              className={`flex items-center gap-2.5 rounded-lg px-2 py-1 text-xs ${here ? "bg-ink-950 font-bold text-white" : done ? "font-semibold text-slate-600" : "text-slate-400"}`}
            >
              <span className={`grid h-4 w-4 shrink-0 place-items-center rounded-full ${here ? "bg-flare-500" : done ? "bg-ok/15 text-ok" : "ring-1 ring-line"}`}>
                {done && <Check size={10} strokeWidth={3} />}
              </span>
              {s.label}
            </li>
          );
        })}
      </ol>
      {cur.hint && <p className="mt-3 rounded-xl bg-canvas p-3 text-xs leading-5 text-slate-600">{cur.hint}</p>}

      {cur.checklist.length > 0 && (
        <div className="mt-3 rounded-xl ring-1 ring-line" aria-label="Controlli del triage">
          <p className="flex items-center gap-1.5 border-b border-line px-3 py-2 text-[11px] font-bold uppercase tracking-wider text-slate-500">
            <ClipboardList size={13} /> Triage
          </p>
          <ul className="space-y-1 p-3">
            {cur.checklist.map((c) => {
              const ok = checkDone(c, ticket);
              return (
                <li key={c} className={`flex items-center gap-2 text-xs ${ok ? "font-semibold text-ink-900" : "text-slate-500"}`} data-check={c} data-done={ok}>
                  <span className={`grid h-4 w-4 place-items-center rounded-full ${ok ? "bg-ok text-white" : "ring-1 ring-slate-300"}`}>{ok && <Check size={10} strokeWidth={3} />}</span>
                  {checkLabel[c]}
                  {c === "ack" && ok && <span className="ml-auto font-normal text-slate-400">{ticket.fields.acknowledgedBy}</span>}
                </li>
              );
            })}
          </ul>
          {!checkDone("ack", ticket) && (
            <div className="px-3 pb-3">
              <Button variant="secondary" className="w-full" disabled={busy} onClick={() => void onUpdate({ take: true }, "Preso in carico")}>
                <Hand size={15} /> Prendi in carico
              </Button>
            </div>
          )}
        </div>
      )}

      {approval ? (
        <p className="mt-3 flex items-start gap-2 rounded-xl bg-amber-50 p-3 text-xs leading-5 text-amber-900">
          <Hourglass size={15} className="mt-0.5 shrink-0" />
          In attesa di «{cur.label}»: il ticket prosegue da solo appena chi approva risponde, dall'email o dalle Approvazioni.
        </p>
      ) : blockers.length > 0 ? (
        <div className="mt-3 rounded-xl bg-rose-50 p-3 text-xs text-rose-800" role="status">
          <p className="font-bold">Per completare la fase servono:</p>
          <p className="mt-0.5">{blockers.join(", ")}</p>
        </div>
      ) : null}

      {pending ? (
        <EntryForm
          stage={pending.stage}
          wf={wf}
          need={pending.need}
          values={pending.values}
          busy={busy}
          onCancel={() => setPending(null)}
          onConfirm={(v) => void go(pending.node, v)}
        />
      ) : (
        !approval &&
        (choices.length > 0 ? (
          <div className="mt-3 space-y-2" aria-label="Prossimi passi">
            <p className="text-[11px] font-bold uppercase tracking-wider text-slate-400">Prossimi passi</p>
            {choices.map((c, i) => (
              <ChoiceView key={i} choice={c} wf={wf} answers={answers} setAnswer={(id, v) => setAnswers({ ...answers, [id]: v })} onPick={go} disabled={busy || blockers.length > 0} primary={i === 0} />
            ))}
          </div>
        ) : (
          <p className="mt-3 flex items-center gap-1.5 text-xs font-semibold text-slate-500">
            <CheckCircle2 size={14} className="text-ok" /> Fase finale: il processo è concluso.
          </p>
        ))
      )}
      {cur.autoCloseDays ? <p className="mt-3 text-[11px] text-slate-500">Si chiude da solo dopo {cur.autoCloseDays} giorni in questa fase.</p> : null}
    </Card>
  );
}

function Effects({ choice }: { choice: Exclude<Choice, { kind: "dead" }> }) {
  if (choice.actions.length === 0 && choice.autos.length === 0) return null;
  return (
    <p className="mt-1 flex flex-wrap gap-1 text-[11px] text-slate-500">
      {choice.autos.map((a) => (
        <span key={a.node.id} className="inline-flex items-center gap-1 rounded-full bg-violet-50 px-2 py-0.5 text-violet-700">
          <Sparkles size={10} /> {a.node.data.label} {a.yes ? "Sì" : "No"}
        </span>
      ))}
      {choice.actions.map((a) => (
        <span key={a.id} className="rounded-full bg-sky-50 px-2 py-0.5 text-sky-700">
          poi {actionText(a)}
        </span>
      ))}
    </p>
  );
}

function stopLabel(n: PNode): string {
  if (n.type === "convert") return `Converti in ${typeLabel[n.data.to] ?? n.data.to}`;
  if (n.type === "approval") return `Chiedi: ${n.data.label || "approvazione"}`;
  return n.data.label;
}

function ChoiceView({
  choice,
  wf,
  answers,
  setAnswer,
  onPick,
  disabled,
  primary,
}: {
  choice: Choice;
  wf: Workflow;
  answers: Record<string, string>;
  setAnswer: (id: string, v: string) => void;
  onPick: (n: PNode) => void;
  disabled: boolean;
  primary: boolean;
}) {
  if (choice.kind === "dead") return null;
  if (choice.kind === "stop") {
    const Icon = choice.node.type === "convert" ? Repeat2 : choice.node.type === "approval" ? ShieldCheck : ArrowRight;
    return (
      <div>
        <Effects choice={choice} />
        <button
          onClick={() => onPick(choice.node)}
          disabled={disabled}
          className={`mt-1 flex w-full items-center justify-between gap-2 rounded-xl px-3 py-2 text-left text-xs font-bold transition disabled:cursor-not-allowed disabled:opacity-50 ${
            primary ? "bg-volt-500 text-white shadow-md shadow-volt-500/25 hover:bg-volt-600" : "bg-canvas text-slate-700 hover:bg-slate-100 hover:text-ink-900"
          }`}
        >
          {stopLabel(choice.node)}
          <Icon size={14} />
        </button>
      </div>
    );
  }
  const a = answers[choice.node.id];
  return (
    <div className="rounded-xl bg-violet-50/60 p-3 ring-1 ring-violet-100" role="group" aria-label={choice.node.data.label}>
      <Effects choice={choice} />
      <p className="text-xs font-bold text-ink-950">{choice.node.data.label}</p>
      <div className="mt-2 grid grid-cols-2 gap-1.5">
        {(["yes", "no"] as const).map((v) => (
          <button
            key={v}
            aria-pressed={a === v}
            onClick={() => setAnswer(choice.node.id, v)}
            className={`rounded-lg py-1.5 text-xs font-bold transition ${
              a === v ? (v === "yes" ? "bg-emerald-500 text-white" : "bg-rose-500 text-white") : "bg-white text-slate-600 ring-1 ring-line hover:bg-slate-50"
            }`}
          >
            {v === "yes" ? "Sì" : "No"}
          </button>
        ))}
      </div>
      {a && (
        <div className="mt-2">
          <ChoiceView choice={a === "yes" ? choice.yes : choice.no} wf={wf} answers={answers} setAnswer={setAnswer} onPick={onPick} disabled={disabled} primary />
        </div>
      )}
    </div>
  );
}

function EntryForm({
  stage,
  wf,
  need,
  values,
  busy,
  onCancel,
  onConfirm,
}: {
  stage: Stage;
  wf: Workflow;
  need: string[];
  values: Record<string, string>;
  busy: boolean;
  onCancel: () => void;
  onConfirm: (v: Record<string, string>) => void;
}) {
  const [v, setV] = useState(values);
  const defs = need.map((k) => wf.fields.find((f) => f.key === k)).filter((d) => !!d);
  const ready = need.every((k) => (v[k] ?? "").trim());
  return (
    <div className="mt-3 space-y-3 rounded-xl bg-volt-50/60 p-3 ring-1 ring-volt-100" role="dialog" aria-label={`Per passare a ${stage.label}`}>
      <p className="text-xs font-bold text-ink-950">Per passare a «{stage.label}» compila:</p>
      {defs.map((d) => (
        <FieldInput key={d.key} def={d} value={v[d.key] ?? ""} required compact onChange={(x) => setV({ ...v, [d.key]: x })} />
      ))}
      <div className="flex gap-2">
        <Button variant="secondary" onClick={onCancel} aria-label="Annulla">
          <X size={14} />
        </Button>
        <Button className="flex-1" disabled={!ready || busy} onClick={() => onConfirm(v)}>
          Conferma e passa a {stage.label}
        </Button>
      </div>
    </div>
  );
}

/** The ITIL record of the ticket: the fields of the current stage first,
 * then what earlier stages collected, then every other field of the type. */
export function ItilCard({ ticket, wf, staff, onSave }: { ticket: Ticket; wf: Workflow; staff: boolean; onSave: (fields: Record<string, string>) => Promise<boolean> }) {
  const cur = wf.stages.find((s) => s.key === ticket.stage) ?? wf.stages[0]!;
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  useEffect(() => setDraft({}), [ticket.updatedAt]);
  const val = (k: string) => draft[k] ?? ticket.fields[k] ?? "";
  const now = cur.show.filter((k) => wf.fields.some((f) => f.key === k));
  const filled = wf.fields.filter((f) => !now.includes(f.key) && (ticket.fields[f.key] ?? "") !== "").map((f) => f.key);
  const rest = wf.fields.filter((f) => !now.includes(f.key) && !filled.includes(f.key)).map((f) => f.key);
  const dirty = Object.keys(draft).filter((k) => (draft[k] ?? "") !== (ticket.fields[k] ?? ""));
  const def = (k: string) => wf.fields.find((f) => f.key === k)!;
  const grid = (keys: string[]) => (
    <div className="grid gap-3 sm:grid-cols-2">
      {keys.map((k) =>
        staff ? (
          <FieldInput key={k} def={def(k)} value={val(k)} required={cur.require.includes(k)} onChange={(v) => setDraft({ ...draft, [k]: v })} />
        ) : (
          <div key={k}>
            <p className="text-xs font-semibold text-slate-500">{def(k).label}</p>
            <p className="whitespace-pre-wrap text-sm">{fieldText(def(k), ticket.fields[k] ?? "") || "—"}</p>
          </div>
        ),
      )}
    </div>
  );
  if (!staff && filled.length === 0 && now.every((k) => !ticket.fields[k])) return null;
  const save = async () => {
    setBusy(true);
    const ok = await onSave(Object.fromEntries(dirty.map((k) => [k, draft[k] ?? ""])));
    setBusy(false);
    if (ok) setDraft({});
  };
  return (
    <Card className="p-6" aria-label={`Scheda ${wf.label}`}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-xs font-bold uppercase tracking-wider text-slate-400">Scheda {wf.label}</h2>
        {staff && dirty.length > 0 && (
          <Button onClick={() => void save()} disabled={busy}>
            <Save size={15} /> {busy ? "Salvataggio…" : `Salva scheda (${dirty.length})`}
          </Button>
        )}
      </div>
      {now.length > 0 && (staff || now.some((k) => ticket.fields[k])) && (
        <section className="mt-3">
          <p className="mb-2 text-sm font-bold">Fase attuale · {cur.label}</p>
          {grid(staff ? now : now.filter((k) => ticket.fields[k]))}
        </section>
      )}
      {filled.length > 0 && (
        <section className="mt-5 border-t border-line pt-4">
          <p className="mb-2 text-sm font-bold">Raccolti nelle fasi precedenti</p>
          {grid(filled)}
        </section>
      )}
      {staff && rest.length > 0 && (
        <details className="mt-5 border-t border-line pt-4">
          <summary className="cursor-pointer text-sm font-bold text-slate-600">Altri campi {wf.label} ({rest.length})</summary>
          <div className="mt-3">{grid(rest)}</div>
        </details>
      )}
      {(ticket.fields.origin || ticket.fields.acknowledgedBy) && (
        <p className="mt-4 text-xs text-slate-500">
          {ticket.fields.acknowledgedBy && <>Preso in carico da {ticket.fields.acknowledgedBy}. </>}
          {ticket.fields.origin && <>Aperto da {ticket.fields.origin}.</>}
        </p>
      )}
    </Card>
  );
}
