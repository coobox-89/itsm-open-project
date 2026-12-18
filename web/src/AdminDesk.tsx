import { useEffect, useMemo, useState, type ReactNode } from "react";
import { CheckCircle2, Loader2, Pencil, Plus, RefreshCw, Trash2, XCircle } from "lucide-react";
import { api, type CannedResponse, type ChecklistTemplate, type InboundEntry, type Macro, type MacroActions, type Mailbox, type MailFilter, type Organization, type Signature } from "./api";
import { Section, Toggle } from "./Admin";
import { describeMacro, forgetOrganizations, OrganizationSelect } from "./desk";
import { useStore } from "./store";
import { Button, inputClass, stagger, timeAgo } from "./ui";

// Console admin: customer companies, canned responses, macros,
// signatures and incoming email.

const csv = (s: string) => s.split(",").map((x) => x.trim()).filter(Boolean);

export function Field({ label, hint, children, wide }: { label: string; hint?: string; children: ReactNode; wide?: boolean }) {
  return (
    <label className={`block text-sm font-semibold ${wide ? "sm:col-span-2" : ""}`}>
      {label}
      <div className="mt-1.5">{children}</div>
      {hint && <span className="mt-1 block text-xs font-normal text-slate-400">{hint}</span>}
    </label>
  );
}

export function EditBox({ children, onCancel, onSave, busy }: { children: ReactNode; onCancel: () => void; onSave: () => void; busy?: boolean }) {
  return (
    <div className="mb-5 grid animate-rise gap-3 rounded-2xl bg-canvas p-4 ring-1 ring-line sm:grid-cols-2">
      {children}
      <div className="flex justify-end gap-2 sm:col-span-2">
        <Button variant="ghost" onClick={onCancel}>
          Annulla
        </Button>
        <Button onClick={onSave} disabled={busy}>
          Salva
        </Button>
      </div>
    </div>
  );
}

export function RowActions({ onEdit, onDelete }: { onEdit: () => void; onDelete: () => void }) {
  return (
    <div className="flex shrink-0 gap-1">
      <button className="rounded-lg p-1.5 text-slate-400 hover:bg-canvas hover:text-ink-900" aria-label="Modifica" onClick={onEdit}>
        <Pencil size={15} />
      </button>
      <button className="rounded-lg p-1.5 text-slate-400 hover:bg-rose-50 hover:text-breach" aria-label="Elimina" onClick={onDelete}>
        <Trash2 size={15} />
      </button>
    </div>
  );
}

/** Loads a list and gives a way to reload it after a change. */
export function useList<T>(load: () => Promise<T[]>) {
  const [list, setList] = useState<T[] | null>(null);
  const reload = () => load().then(setList).catch(() => setList([]));
  useEffect(() => {
    void reload();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  return [list, reload] as const;
}

export function useAction() {
  const { toast } = useStore();
  const [busy, setBusy] = useState(false);
  const run = async (p: () => Promise<unknown>, ok: string) => {
    setBusy(true);
    try {
      await p();
      toast(ok);
      return true;
    } catch (e) {
      toast((e as Error).message, "error");
      return false;
    } finally {
      setBusy(false);
    }
  };
  return [busy, run] as const;
}

// ---------------------------------------------------------------- companies

export function Companies() {
  const { refreshMeta } = useStore();
  const [list, reload] = useList(api.adminOrganizations);
  const [edit, setEdit] = useState<(Partial<Organization> & { domainsText?: string }) | null>(null);
  const [busy, run] = useAction();

  const save = async () => {
    if (!edit) return;
    const o = {
      name: edit.name ?? "",
      domains: csv(edit.domainsText ?? edit.domains?.join(", ") ?? ""),
      vat: edit.vat ?? "",
      phone: edit.phone ?? "",
      notes: edit.notes ?? "",
      active: edit.active ?? true,
    };
    if (await run(() => api.saveOrganization(o, edit.id), edit.id ? "Azienda aggiornata" : "Azienda aggiunta")) {
      setEdit(null);
      forgetOrganizations();
      void reload();
      void refreshMeta();
    }
  };
  const remove = async (o: Organization) => {
    if (!window.confirm(`Eliminare ${o.name}?`)) return;
    if (await run(() => api.deleteOrganization(o.id), "Azienda eliminata")) {
      forgetOrganizations();
      void reload();
    }
  };

  return (
    <Section
      title="Aziende clienti"
      hint="Le aziende per cui lavora il service desk. Un ticket prende l'azienda del richiedente dalla rubrica o, se manca, dal dominio della sua email; si filtra e si cerca per azienda."
    >
      <div className="mb-4 flex justify-end">
        <Button onClick={() => setEdit({ active: true })}>
          <Plus size={16} /> Aggiungi azienda
        </Button>
      </div>
      {edit && (
        <EditBox onCancel={() => setEdit(null)} onSave={save} busy={busy}>
          <Field label="Ragione sociale">
            <input className={inputClass} value={edit.name ?? ""} onChange={(e) => setEdit({ ...edit, name: e.target.value })} />
          </Field>
          <Field label="Domini email" hint="Separati da virgola, per esempio rossi.it, rossi.com">
            <input className={inputClass} value={edit.domainsText ?? edit.domains?.join(", ") ?? ""} onChange={(e) => setEdit({ ...edit, domainsText: e.target.value })} />
          </Field>
          <Field label="Partita IVA">
            <input className={inputClass} value={edit.vat ?? ""} onChange={(e) => setEdit({ ...edit, vat: e.target.value })} />
          </Field>
          <Field label="Telefono">
            <input className={inputClass} value={edit.phone ?? ""} onChange={(e) => setEdit({ ...edit, phone: e.target.value })} />
          </Field>
          <Field label="Note per il service desk" wide>
            <textarea rows={2} className={inputClass} value={edit.notes ?? ""} onChange={(e) => setEdit({ ...edit, notes: e.target.value })} />
          </Field>
          <div className="sm:col-span-2">
            <Toggle on={edit.active ?? true} onChange={(v) => setEdit({ ...edit, active: v })} label="Attiva" hint="Un'azienda spenta non si sceglie più sui nuovi ticket." />
          </div>
        </EditBox>
      )}
      {!list ? (
        <div className="ai-shimmer h-32 rounded-xl" />
      ) : list.length === 0 ? (
        <p className="text-sm text-slate-500">Nessuna azienda. Aggiungi la prima: i ticket dei suoi richiedenti la troveranno da soli.</p>
      ) : (
        <ul className="divide-y divide-line">
          {list.map((o, i) => (
            <li key={o.id} className={`flex animate-rise items-center gap-3 py-3 ${o.active ? "" : "opacity-50"}`} style={stagger(i, 40)}>
              <div className="min-w-0 flex-1">
                <p className="font-bold">{o.name}</p>
                <p className="truncate text-xs text-slate-500">
                  {o.domains.length ? o.domains.map((d) => "@" + d).join(" · ") : "nessun dominio"}
                  {o.vat && ` · P.IVA ${o.vat}`}
                  {o.slaPlan && ` · SLA ${o.slaPlan}`}
                </p>
              </div>
              <span className="text-xs text-slate-500">{o.people} persone</span>
              <a href={`#/ticket?f=open&org=${encodeURIComponent(o.name)}`} className="rounded-full bg-flare-50 px-2.5 py-1 text-[11px] font-bold text-flare-700 hover:underline">
                {o.open} aperti
              </a>
              <RowActions onEdit={() => setEdit(o)} onDelete={() => remove(o)} />
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}

// ------------------------------------------------- responses, macros, signatures

const placeholders = "{{requester.name}}, {{ticket.key}}, {{ticket.title}}, {{ticket.organization}}, {{agent.name}}";

export function DeskTools() {
  return (
    <>
      <Responses />
      <Macros />
      <Signatures />
      <Checklists />
      <RenameTag />
    </>
  );
}

function Responses() {
  const [list, reload] = useList(api.adminResponses);
  const [edit, setEdit] = useState<Partial<CannedResponse> | null>(null);
  const [busy, run] = useAction();
  const save = async () => {
    if (!edit) return;
    const r = { name: edit.name ?? "", keyword: edit.keyword ?? "", body: edit.body ?? "", active: edit.active ?? true };
    if (await run(() => api.saveResponse(r, edit.id), "Risposta salvata")) {
      setEdit(null);
      void reload();
    }
  };
  return (
    <Section title="Risposte pronte" hint={`Testi che gli agenti inseriscono con un clic o scrivendo ::parola nella risposta. Segnaposto: ${placeholders}.`}>
      <div className="mb-4 flex justify-end">
        <Button onClick={() => setEdit({ active: true })}>
          <Plus size={16} /> Nuova risposta
        </Button>
      </div>
      {edit && (
        <EditBox onCancel={() => setEdit(null)} onSave={save} busy={busy}>
          <Field label="Nome">
            <input className={inputClass} value={edit.name ?? ""} onChange={(e) => setEdit({ ...edit, name: e.target.value })} />
          </Field>
          <Field label="Parola rapida" hint="Senza spazi: ::reset inserisce la risposta.">
            <input className={inputClass} value={edit.keyword ?? ""} onChange={(e) => setEdit({ ...edit, keyword: e.target.value })} />
          </Field>
          <Field label="Testo" wide>
            <textarea rows={5} className={inputClass} value={edit.body ?? ""} onChange={(e) => setEdit({ ...edit, body: e.target.value })} />
          </Field>
          <div className="sm:col-span-2">
            <Toggle on={edit.active ?? true} onChange={(v) => setEdit({ ...edit, active: v })} label="Attiva" />
          </div>
        </EditBox>
      )}
      <SimpleList
        list={list}
        empty="Nessuna risposta pronta."
        title={(r) => (
          <>
            {r.name} {r.keyword && <kbd className="ml-1 rounded bg-canvas px-1.5 text-[10px] font-semibold text-slate-500">::{r.keyword}</kbd>}
          </>
        )}
        sub={(r) => r.body}
        active={(r) => r.active}
        onEdit={setEdit}
        onDelete={async (r) => window.confirm(`Eliminare "${r.name}"?`) && (await run(() => api.deleteResponse(r.id), "Risposta eliminata")) && void reload()}
      />
    </Section>
  );
}

function SimpleList<T extends { id: string }>({
  list,
  empty,
  title,
  sub,
  active,
  onEdit,
  onDelete,
}: {
  list: T[] | null;
  empty: string;
  title: (x: T) => ReactNode;
  sub: (x: T) => ReactNode;
  active?: (x: T) => boolean;
  onEdit: (x: T) => void;
  onDelete: (x: T) => void;
}) {
  if (!list) return <div className="ai-shimmer h-24 rounded-xl" />;
  if (list.length === 0) return <p className="text-sm text-slate-500">{empty}</p>;
  return (
    <ul className="divide-y divide-line">
      {list.map((x, i) => (
        <li key={x.id} className={`flex animate-rise items-center gap-3 py-3 ${active && !active(x) ? "opacity-50" : ""}`} style={stagger(i, 40)}>
          <div className="min-w-0 flex-1">
            <p className="text-sm font-bold">{title(x)}</p>
            <p className="truncate text-xs text-slate-500">{sub(x)}</p>
          </div>
          <RowActions onEdit={() => onEdit(x)} onDelete={() => onDelete(x)} />
        </li>
      ))}
    </ul>
  );
}

type MacroEdit = Partial<Macro> & { addText?: string; removeText?: string };

function Macros() {
  const { categories, people, workflows } = useStore();
  const [list, reload] = useList(api.adminMacros);
  const [edit, setEdit] = useState<MacroEdit | null>(null);
  const [busy, run] = useAction();
  const stages = useMemo(() => {
    const seen = new Map<string, string>();
    for (const w of workflows?.items ?? []) for (const s of w.stages) if (!seen.has(s.key)) seen.set(s.key, s.label);
    return [...seen];
  }, [workflows]);
  const a: MacroActions = edit?.actions ?? {};
  const setA = (p: Partial<MacroActions>) => edit && setEdit({ ...edit, actions: { ...a, ...p } });

  const save = async () => {
    if (!edit) return;
    const actions: MacroActions = {
      ...a,
      addTags: csv(edit.addText ?? a.addTags?.join(", ") ?? ""),
      removeTags: csv(edit.removeText ?? a.removeTags?.join(", ") ?? ""),
    };
    if (await run(() => api.saveMacro({ name: edit.name ?? "", active: edit.active ?? true, actions }, edit.id), "Macro salvata")) {
      setEdit(null);
      void reload();
    }
  };
  return (
    <Section title="Macro" hint="Un clic dal ticket cambia più cose insieme: fase, priorità, categoria, assegnatario e tag, e può rispondere o lasciare una nota." i={1}>
      <div className="mb-4 flex justify-end">
        <Button onClick={() => setEdit({ active: true, actions: {} })}>
          <Plus size={16} /> Nuova macro
        </Button>
      </div>
      {edit && (
        <EditBox onCancel={() => setEdit(null)} onSave={save} busy={busy}>
          <Field label="Nome" wide>
            <input className={inputClass} value={edit.name ?? ""} onChange={(e) => setEdit({ ...edit, name: e.target.value })} />
          </Field>
          <Field label="Porta alla fase" hint="Solo se il processo del ticket lo consente.">
            <select className={inputClass} value={a.stage ?? ""} onChange={(e) => setA({ stage: e.target.value || undefined })}>
              <option value="">— non cambia</option>
              {stages.map(([k, l]) => (
                <option key={k} value={k}>
                  {l}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Priorità">
            <select className={inputClass} value={a.priority ?? 0} onChange={(e) => setA({ priority: Number(e.target.value) || undefined })}>
              <option value={0}>— non cambia</option>
              {[1, 2, 3, 4].map((p) => (
                <option key={p} value={p}>
                  P{p}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Categoria">
            <select className={inputClass} value={a.category ?? ""} onChange={(e) => setA({ category: e.target.value || undefined })}>
              <option value="">— non cambia</option>
              {categories
                .filter((c) => c.active)
                .map((c) => (
                  <option key={c.id}>{c.name}</option>
                ))}
            </select>
          </Field>
          <Field label="Assegna a">
            <select className={inputClass} value={a.assignee ?? ""} onChange={(e) => setA({ assignee: e.target.value || undefined })}>
              <option value="">— non cambia</option>
              <option value="me">Chi applica la macro</option>
              {people
                .filter((p) => p.active && p.role !== "requester")
                .map((p) => (
                  <option key={p.id}>{p.name}</option>
                ))}
            </select>
          </Field>
          <Field label="Aggiunge i tag" hint="Separati da virgola">
            <input className={inputClass} value={edit.addText ?? a.addTags?.join(", ") ?? ""} onChange={(e) => setEdit({ ...edit, addText: e.target.value })} />
          </Field>
          <Field label="Toglie i tag" hint="Separati da virgola">
            <input className={inputClass} value={edit.removeText ?? a.removeTags?.join(", ") ?? ""} onChange={(e) => setEdit({ ...edit, removeText: e.target.value })} />
          </Field>
          <Field label="Risposta al richiedente" hint={`Segnaposto: ${placeholders}`} wide>
            <textarea rows={3} className={inputClass} value={a.reply ?? ""} onChange={(e) => setA({ reply: e.target.value || undefined })} />
          </Field>
          <Field label="Nota interna" wide>
            <textarea rows={2} className={inputClass} value={a.note ?? ""} onChange={(e) => setA({ note: e.target.value || undefined })} />
          </Field>
          <div className="sm:col-span-2">
            <Toggle on={edit.active ?? true} onChange={(v) => setEdit({ ...edit, active: v })} label="Attiva" />
          </div>
        </EditBox>
      )}
      <SimpleList
        list={list}
        empty="Nessuna macro."
        title={(m) => m.name}
        sub={describeMacro}
        active={(m) => m.active}
        onEdit={setEdit}
        onDelete={async (m) => window.confirm(`Eliminare "${m.name}"?`) && (await run(() => api.deleteMacro(m.id), "Macro eliminata")) && void reload()}
      />
    </Section>
  );
}

function Signatures() {
  const { people } = useStore();
  const [list, reload] = useList(api.signatures);
  const [edit, setEdit] = useState<Partial<Signature> | null>(null);
  const [busy, run] = useAction();
  const teams = useMemo(() => [...new Set(people.map((p) => p.team).filter(Boolean))].sort(), [people]);
  const save = async () => {
    if (!edit) return;
    if (await run(() => api.saveSignature({ team: edit.team ?? "", body: edit.body ?? "" }, edit.id), "Firma salvata")) {
      setEdit(null);
      void reload();
    }
  };
  return (
    <Section
      title="Firme"
      hint="Si aggiungono alle risposte degli agenti. Vale la firma del team dell'agente, altrimenti quella generale. Segnaposto: {{agent.name}}, {{agent.email}}, {{agent.team}}."
      i={2}
    >
      <div className="mb-4 flex justify-end">
        <Button onClick={() => setEdit({ team: "" })}>
          <Plus size={16} /> Nuova firma
        </Button>
      </div>
      {edit && (
        <EditBox onCancel={() => setEdit(null)} onSave={save} busy={busy}>
          <Field label="Team" wide>
            <select className={inputClass} value={edit.team ?? ""} onChange={(e) => setEdit({ ...edit, team: e.target.value })}>
              <option value="">Generale (tutti i team)</option>
              {teams.map((t) => (
                <option key={t}>{t}</option>
              ))}
            </select>
          </Field>
          <Field label="Testo" wide>
            <textarea rows={4} className={inputClass} value={edit.body ?? ""} onChange={(e) => setEdit({ ...edit, body: e.target.value })} />
          </Field>
        </EditBox>
      )}
      <SimpleList
        list={list}
        empty="Nessuna firma."
        title={(s) => s.team || "Generale"}
        sub={(s) => s.body}
        onEdit={setEdit}
        onDelete={async (s) => window.confirm("Eliminare la firma?") && (await run(() => api.deleteSignature(s.id), "Firma eliminata")) && void reload()}
      />
    </Section>
  );
}

const typeWord: Record<string, string> = { "": "Tutti i tipi", incident: "Incident", request: "Service request", problem: "Problem", change: "Change" };

function Checklists() {
  const { categories } = useStore();
  const [list, reload] = useList(api.checklistTemplates);
  const [edit, setEdit] = useState<(Partial<ChecklistTemplate> & { text?: string }) | null>(null);
  const [busy, run] = useAction();
  const save = async () => {
    if (!edit) return;
    const c = {
      name: edit.name ?? "",
      ticketType: edit.ticketType ?? "",
      category: edit.category ?? "",
      items: (edit.text ?? edit.items?.join("\n") ?? "").split("\n"),
      auto: edit.auto ?? false,
    };
    if (await run(() => api.saveChecklistTemplate(c, edit.id), "Modello salvato")) {
      setEdit(null);
      void reload();
    }
  };
  return (
    <Section
      title="Modelli di checklist"
      hint="I passi che si ripetono (un nuovo dipendente, un cambio pianificato). Si aggiungono al ticket con un clic, oppure da soli ai nuovi ticket del tipo e della categoria scelti."
      i={3}
    >
      <div className="mb-4 flex justify-end">
        <Button onClick={() => setEdit({ ticketType: "", auto: false })}>
          <Plus size={16} /> Nuovo modello
        </Button>
      </div>
      {edit && (
        <EditBox onCancel={() => setEdit(null)} onSave={save} busy={busy}>
          <Field label="Nome" wide>
            <input className={inputClass} value={edit.name ?? ""} onChange={(e) => setEdit({ ...edit, name: e.target.value })} placeholder="Arrivo di un nuovo dipendente" />
          </Field>
          <Field label="Tipo di ticket">
            <select className={inputClass} value={edit.ticketType ?? ""} onChange={(e) => setEdit({ ...edit, ticketType: e.target.value as ChecklistTemplate["ticketType"] })}>
              {Object.entries(typeWord).map(([v, l]) => (
                <option key={v} value={v}>
                  {l}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Categoria">
            <select className={inputClass} value={edit.category ?? ""} onChange={(e) => setEdit({ ...edit, category: e.target.value })}>
              <option value="">Tutte le categorie</option>
              {categories.map((c) => (
                <option key={c.id}>{c.name}</option>
              ))}
            </select>
          </Field>
          <Field label="Punti" hint="Uno per riga, fino a 100." wide>
            <textarea rows={6} className={inputClass} value={edit.text ?? edit.items?.join("\n") ?? ""} onChange={(e) => setEdit({ ...edit, text: e.target.value })} />
          </Field>
          <div className="sm:col-span-2">
            <Toggle on={edit.auto ?? false} onChange={(v) => setEdit({ ...edit, auto: v })} label="Aggiungi da solo ai nuovi ticket" hint="Ogni ticket nuovo del tipo e della categoria scelti parte con questa checklist." />
          </div>
        </EditBox>
      )}
      <SimpleList
        list={list}
        empty="Nessun modello."
        title={(c) => c.name}
        sub={(c) => `${c.items.length} punti · ${typeWord[c.ticketType]}${c.category ? " · " + c.category : ""}${c.auto ? " · automatico" : ""}`}
        onEdit={setEdit}
        onDelete={async (c) => window.confirm("Eliminare il modello? Le checklist già sui ticket restano.") && (await run(() => api.deleteChecklistTemplate(c.id), "Modello eliminato")) && void reload()}
      />
    </Section>
  );
}

function RenameTag() {
  const [tags, setTags] = useState<{ name: string; count: number }[]>([]);
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [busy, run] = useAction();
  const load = () => api.tags().then(setTags).catch(() => undefined);
  useEffect(() => {
    void load();
  }, []);
  return (
    <Section title="Tag" hint="I tag nascono dai ticket. Qui puoi rinominarne uno o unirlo a un altro su tutti i ticket." i={4}>
      {tags.length > 0 && (
        <div className="mb-4 flex flex-wrap gap-1.5">
          {tags.map((t) => (
            <button key={t.name} onClick={() => setFrom(t.name)} className="rounded-full bg-volt-50 px-2.5 py-1 text-xs font-semibold text-volt-700 hover:ring-1 hover:ring-volt-200">
              #{t.name} <span className="text-volt-400">{t.count}</span>
            </button>
          ))}
        </div>
      )}
      <form
        className="flex flex-wrap items-end gap-2"
        onSubmit={async (e) => {
          e.preventDefault();
          if (await run(() => api.renameTag(from, to), `#${from} ora è #${to}`)) {
            setFrom("");
            setTo("");
            void load();
          }
        }}
      >
        <Field label="Tag">
          <input className={inputClass} value={from} onChange={(e) => setFrom(e.target.value)} />
        </Field>
        <Field label="Diventa">
          <input className={inputClass} value={to} onChange={(e) => setTo(e.target.value)} />
        </Field>
        <Button type="submit" disabled={busy || !from.trim() || !to.trim()}>
          Rinomina
        </Button>
      </form>
    </Section>
  );
}

// ------------------------------------------------------------- incoming email

type BoxEdit = Partial<Mailbox>;

const blankBox: BoxEdit = { kind: "imap", tls: true, port: 993, folder: "INBOX", ticketType: "incident", addSenders: true, active: true };

export function MailIn() {
  const { categories } = useStore();
  const [data, setData] = useState<{ items: Mailbox[]; encryption: boolean } | null>(null);
  const [edit, setEdit] = useState<BoxEdit | null>(null);
  const [busy, run] = useAction();
  const [checking, setChecking] = useState("");
  const [result, setResult] = useState<Record<string, { ok: boolean; message: string }>>({});
  const [log, setLog] = useState<InboundEntry[] | null>(null);
  const load = () => {
    api.mailboxes().then(setData).catch(() => setData({ items: [], encryption: false }));
    api.inbound().then(setLog).catch(() => setLog([]));
  };
  useEffect(load, []);

  const save = async () => {
    if (!edit) return;
    const m = {
      name: edit.name ?? "",
      kind: edit.kind ?? "imap",
      host: edit.host ?? "",
      port: edit.port ?? 0,
      tls: edit.tls ?? true,
      username: edit.username ?? "",
      folder: edit.folder ?? "",
      msTenant: edit.msTenant ?? "",
      msClientId: edit.msClientId ?? "",
      ticketType: edit.ticketType ?? "incident",
      category: edit.category ?? "",
      addSenders: edit.addSenders ?? true,
      active: edit.active ?? true,
      secret: edit.secret ?? "",
    };
    if (await run(() => api.saveMailbox(m, edit.id), "Casella salvata")) {
      setEdit(null);
      load();
    }
  };
  const check = async (m: Mailbox) => {
    setChecking(m.id);
    try {
      const r = await api.checkMailbox(m.id);
      setResult((x) => ({ ...x, [m.id]: r }));
    } catch (e) {
      setResult((x) => ({ ...x, [m.id]: { ok: false, message: (e as Error).message } }));
    } finally {
      setChecking("");
      load();
    }
  };
  const ms = edit?.kind === "microsoft";

  return (
    <>
      <Section
        title="Posta in arrivo"
        hint="Alveo legge queste caselle ogni due minuti: un messaggio nuovo apre un ticket, una risposta con il codice del ticket nell'oggetto si aggiunge alla conversazione. Risposte automatiche e messaggi già letti non entrano."
      >
        {data && !data.encryption && (
          <p className="mb-4 rounded-xl bg-amber-50 p-3 text-sm text-amber-800 ring-1 ring-amber-100">
            Le password delle caselle si salvano cifrate: imposta ITSM_ENCRYPTION_KEY sul server per poterle aggiungere.
          </p>
        )}
        <div className="mb-4 flex justify-end">
          <Button onClick={() => setEdit({ ...blankBox })}>
            <Plus size={16} /> Aggiungi casella
          </Button>
        </div>
        {edit && (
          <EditBox onCancel={() => setEdit(null)} onSave={save} busy={busy}>
            <Field label="Nome">
              <input className={inputClass} value={edit.name ?? ""} onChange={(e) => setEdit({ ...edit, name: e.target.value })} placeholder="Assistenza" />
            </Field>
            <Field label="Tipo">
              <select
                className={inputClass}
                value={edit.kind}
                onChange={(e) => setEdit({ ...edit, kind: e.target.value as Mailbox["kind"], ...(e.target.value === "imap" ? { port: 993, tls: true } : {}) })}
              >
                <option value="imap">IMAP (qualsiasi provider)</option>
                <option value="microsoft">Microsoft 365 (Graph)</option>
              </select>
            </Field>
            {!ms && (
              <>
                <Field label="Server IMAP">
                  <input className={inputClass} value={edit.host ?? ""} onChange={(e) => setEdit({ ...edit, host: e.target.value })} placeholder="imap.provider.it" />
                </Field>
                <Field label="Porta" hint="993 con TLS, 143 con STARTTLS">
                  <input type="number" className={inputClass} value={edit.port ?? 993} onChange={(e) => setEdit({ ...edit, port: Number(e.target.value) })} />
                </Field>
              </>
            )}
            {ms && (
              <>
                <Field label="ID tenant (directory)" hint="Da Microsoft Entra → Panoramica">
                  <input className={inputClass} value={edit.msTenant ?? ""} onChange={(e) => setEdit({ ...edit, msTenant: e.target.value })} />
                </Field>
                <Field label="ID applicazione (client)" hint="App registrata con il permesso Mail.ReadWrite di tipo applicazione">
                  <input className={inputClass} value={edit.msClientId ?? ""} onChange={(e) => setEdit({ ...edit, msClientId: e.target.value })} />
                </Field>
              </>
            )}
            <Field label={ms ? "Casella (indirizzo)" : "Utente"}>
              <input className={inputClass} value={edit.username ?? ""} onChange={(e) => setEdit({ ...edit, username: e.target.value })} placeholder="assistenza@azienda.it" />
            </Field>
            <Field label={ms ? "Segreto client" : "Password"} hint={edit.hasSecret ? "Già salvata: lascia vuoto per non cambiarla." : "Si salva cifrata e non si rilegge."}>
              <input type="password" autoComplete="new-password" className={inputClass} value={edit.secret ?? ""} onChange={(e) => setEdit({ ...edit, secret: e.target.value })} />
            </Field>
            <Field label="Cartella">
              <input className={inputClass} value={edit.folder ?? ""} onChange={(e) => setEdit({ ...edit, folder: e.target.value })} placeholder={ms ? "inbox" : "INBOX"} />
            </Field>
            <Field label="I nuovi messaggi aprono">
              <select className={inputClass} value={edit.ticketType} onChange={(e) => setEdit({ ...edit, ticketType: e.target.value as Mailbox["ticketType"] })}>
                <option value="incident">Incident</option>
                <option value="request">Service request</option>
              </select>
            </Field>
            <Field label="Categoria iniziale">
              <select className={inputClass} value={edit.category ?? ""} onChange={(e) => setEdit({ ...edit, category: e.target.value })}>
                <option value="">— la sceglie il triage</option>
                {categories
                  .filter((c) => c.active)
                  .map((c) => (
                    <option key={c.id}>{c.name}</option>
                  ))}
              </select>
            </Field>
            <div className="space-y-1 sm:col-span-2">
              {!ms && <Toggle on={edit.tls ?? true} onChange={(v) => setEdit({ ...edit, tls: v, port: v ? 993 : 143 })} label="Connessione cifrata (TLS)" hint="Spento usa STARTTLS sulla porta 143." />}
              <Toggle
                on={edit.addSenders ?? true}
                onChange={(v) => setEdit({ ...edit, addSenders: v })}
                label="Aggiungi i mittenti alla rubrica"
                hint="Chi scrive per la prima volta entra come richiedente, con l'azienda del suo dominio. Non riceve un accesso finché non lo inviti."
              />
              <Toggle on={edit.active ?? true} onChange={(v) => setEdit({ ...edit, active: v })} label="Attiva" />
            </div>
          </EditBox>
        )}
        {!data ? (
          <div className="ai-shimmer h-32 rounded-xl" />
        ) : data.items.length === 0 ? (
          <p className="text-sm text-slate-500">Nessuna casella. Aggiungi l'indirizzo a cui i clienti scrivono per aprire richieste.</p>
        ) : (
          <ul className="divide-y divide-line">
            {data.items.map((m, i) => (
              <li key={m.id} className={`animate-rise py-3 ${m.active ? "" : "opacity-50"}`} style={stagger(i, 40)}>
                <div className="flex flex-wrap items-center gap-3">
                  <div className="min-w-0 flex-1">
                    <p className="font-bold">
                      {m.name} <span className="ml-1 rounded-md bg-canvas px-1.5 py-0.5 text-[10px] font-bold uppercase text-slate-500">{m.kind === "microsoft" ? "Microsoft 365" : "IMAP"}</span>
                    </p>
                    <p className="truncate text-xs text-slate-500">
                      {m.username} · {m.imported} messaggi importati
                      {m.lastCheckAt ? ` · letta ${timeAgo(m.lastCheckAt)}` : " · mai letta"}
                    </p>
                    {m.lastError && <p className="mt-1 text-xs text-rose-700">Ultimo errore: {m.lastError}</p>}
                  </div>
                  <Button variant="ghost" onClick={() => check(m)} disabled={checking === m.id}>
                    {checking === m.id ? <Loader2 size={15} className="animate-spin" /> : <RefreshCw size={15} />} Verifica e leggi
                  </Button>
                  <RowActions
                    onEdit={() => setEdit({ ...m, secret: "" })}
                    onDelete={async () => window.confirm(`Eliminare la casella ${m.name}?`) && (await run(() => api.deleteMailbox(m.id), "Casella eliminata")) && load()}
                  />
                </div>
                {result[m.id] && (
                  <p className={`mt-2 flex items-center gap-1.5 text-xs font-semibold ${result[m.id]!.ok ? "text-emerald-700" : "text-rose-700"}`} role="status">
                    {result[m.id]!.ok ? <CheckCircle2 size={14} /> : <XCircle size={14} />} {result[m.id]!.message}
                  </p>
                )}
              </li>
            ))}
          </ul>
        )}
      </Section>
      <Filters />
      <Section title="Ultimi messaggi letti" hint="Cosa è successo a ogni email: ticket aperto, risposta aggiunta, ignorata o non riuscita." i={2}>
        {!log ? (
          <div className="ai-shimmer h-24 rounded-xl" />
        ) : log.length === 0 ? (
          <p className="text-sm text-slate-500">Ancora nessun messaggio.</p>
        ) : (
          <ul className="divide-y divide-line">
            {log.map((e) => (
              <li key={e.id} className="flex flex-wrap items-center gap-2 py-2.5 text-sm">
                <span className={`rounded-full px-2 py-0.5 text-[11px] font-semibold ${outcome[e.outcome][1]}`}>{outcome[e.outcome][0]}</span>
                <span className="min-w-0 flex-1 truncate font-semibold">{e.subject || "(senza oggetto)"}</span>
                {e.ticketId && (
                  <a href={`#/ticket/${e.ticketId}`} className="text-xs font-semibold text-volt-600 hover:underline">
                    {e.ticketKey}
                  </a>
                )}
                <span className="text-xs text-slate-500">
                  da {e.sender} · {timeAgo(e.receivedAt)}
                </span>
                {e.note && <p className="w-full text-xs text-slate-500">{e.note}</p>}
              </li>
            ))}
          </ul>
        )}
      </Section>
    </>
  );
}

const outcome: Record<InboundEntry["outcome"], [string, string]> = {
  created: ["Ticket aperto", "bg-emerald-50 text-emerald-700"],
  appended: ["Risposta aggiunta", "bg-volt-50 text-volt-700"],
  ignored: ["Ignorata", "bg-slate-100 text-slate-600"],
  failed: ["Non riuscita", "bg-rose-50 text-rose-700"],
};

const fieldLabel: Record<MailFilter["field"], string> = { from: "Mittente", to: "Destinatario", subject: "Oggetto", body: "Testo" };
const opLabel: Record<MailFilter["op"], string> = { contains: "contiene", not_contains: "non contiene", equals: "è uguale a", ends_with: "finisce con" };

type FilterEdit = Partial<MailFilter> & { tagsText?: string };

function Filters() {
  const { categories, people } = useStore();
  const [list, reload] = useList(api.mailFilters);
  const [edit, setEdit] = useState<FilterEdit | null>(null);
  const [busy, run] = useAction();
  const save = async () => {
    if (!edit) return;
    const f = {
      name: edit.name ?? "",
      position: edit.position ?? (list?.length ?? 0) + 1,
      field: edit.field ?? "subject",
      op: edit.op ?? "contains",
      value: edit.value ?? "",
      ignore: edit.ignore ?? false,
      setType: edit.setType ?? "",
      setCategory: edit.setCategory ?? "",
      setPriority: edit.setPriority ?? 0,
      setAssignee: edit.setAssignee ?? "",
      setOrganization: edit.setOrganization ?? "",
      addTags: csv(edit.tagsText ?? edit.addTags?.join(", ") ?? ""),
      active: edit.active ?? true,
    };
    if (await run(() => api.saveMailFilter(f, edit.id), "Filtro salvato")) {
      setEdit(null);
      void reload();
    }
  };
  return (
    <Section title="Filtri" hint="Si applicano in ordine ai messaggi nuovi: possono ignorarli oppure impostare tipo, categoria, priorità, assegnatario, azienda e tag del ticket." i={1}>
      <div className="mb-4 flex justify-end">
        <Button onClick={() => setEdit({ field: "subject", op: "contains", active: true })}>
          <Plus size={16} /> Nuovo filtro
        </Button>
      </div>
      {edit && (
        <EditBox onCancel={() => setEdit(null)} onSave={save} busy={busy}>
          <Field label="Nome" wide>
            <input className={inputClass} value={edit.name ?? ""} onChange={(e) => setEdit({ ...edit, name: e.target.value })} />
          </Field>
          <Field label="Se">
            <div className="flex gap-2">
              <select className={inputClass} value={edit.field} onChange={(e) => setEdit({ ...edit, field: e.target.value as MailFilter["field"] })}>
                {Object.entries(fieldLabel).map(([k, l]) => (
                  <option key={k} value={k}>
                    {l}
                  </option>
                ))}
              </select>
              <select className={inputClass} value={edit.op} onChange={(e) => setEdit({ ...edit, op: e.target.value as MailFilter["op"] })}>
                {Object.entries(opLabel).map(([k, l]) => (
                  <option key={k} value={k}>
                    {l}
                  </option>
                ))}
              </select>
            </div>
          </Field>
          <Field label="Valore">
            <input className={inputClass} value={edit.value ?? ""} onChange={(e) => setEdit({ ...edit, value: e.target.value })} />
          </Field>
          <div className="sm:col-span-2">
            <Toggle on={edit.ignore ?? false} onChange={(v) => setEdit({ ...edit, ignore: v })} label="Ignora il messaggio" hint="Non apre ticket: utile per newsletter e notifiche di sistema." />
          </div>
          {!edit.ignore && (
            <>
              <Field label="Tipo">
                <select className={inputClass} value={edit.setType ?? ""} onChange={(e) => setEdit({ ...edit, setType: e.target.value as MailFilter["setType"] })}>
                  <option value="">— quello della casella</option>
                  <option value="incident">Incident</option>
                  <option value="request">Service request</option>
                </select>
              </Field>
              <Field label="Categoria">
                <select className={inputClass} value={edit.setCategory ?? ""} onChange={(e) => setEdit({ ...edit, setCategory: e.target.value })}>
                  <option value="">— non cambia</option>
                  {categories
                    .filter((c) => c.active)
                    .map((c) => (
                      <option key={c.id}>{c.name}</option>
                    ))}
                </select>
              </Field>
              <Field label="Priorità">
                <select className={inputClass} value={edit.setPriority ?? 0} onChange={(e) => setEdit({ ...edit, setPriority: Number(e.target.value) })}>
                  <option value={0}>— non cambia</option>
                  {[1, 2, 3, 4].map((p) => (
                    <option key={p} value={p}>
                      P{p}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="Assegna a">
                <select className={inputClass} value={edit.setAssignee ?? ""} onChange={(e) => setEdit({ ...edit, setAssignee: e.target.value })}>
                  <option value="">— nessuno</option>
                  {people
                    .filter((p) => p.active && p.role !== "requester")
                    .map((p) => (
                      <option key={p.id}>{p.name}</option>
                    ))}
                </select>
              </Field>
              <div>
                <OrganizationSelect value={edit.setOrganization ?? ""} onChange={(v) => setEdit({ ...edit, setOrganization: v })} />
              </div>
              <Field label="Aggiunge i tag" hint="Separati da virgola">
                <input className={inputClass} value={edit.tagsText ?? edit.addTags?.join(", ") ?? ""} onChange={(e) => setEdit({ ...edit, tagsText: e.target.value })} />
              </Field>
            </>
          )}
          <div className="sm:col-span-2">
            <Toggle on={edit.active ?? true} onChange={(v) => setEdit({ ...edit, active: v })} label="Attivo" />
          </div>
        </EditBox>
      )}
      <SimpleList
        list={list}
        empty="Nessun filtro: ogni messaggio apre un ticket con le impostazioni della casella."
        title={(f) => f.name}
        sub={(f) => `${fieldLabel[f.field]} ${opLabel[f.op]} "${f.value}" → ${f.ignore ? "ignora" : [f.setCategory, f.setPriority ? `P${f.setPriority}` : "", f.setAssignee, f.setOrganization, ...f.addTags.map((t) => "#" + t)].filter(Boolean).join(" · ") || "nessun cambio"}`}
        active={(f) => f.active}
        onEdit={setEdit}
        onDelete={async (f) => window.confirm(`Eliminare il filtro "${f.name}"?`) && (await run(() => api.deleteMailFilter(f.id), "Filtro eliminato")) && void reload()}
      />
    </Section>
  );
}
