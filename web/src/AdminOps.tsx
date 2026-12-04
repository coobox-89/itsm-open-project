import { useState } from "react";
import { Activity, Copy, KeyRound, Plus, RefreshCw, Send, Trash2 } from "lucide-react";
import { api, type APIToken, type Settings, type Webhook, type WebhookDelivery } from "./api";
import { Section, Toggle } from "./Admin";
import { EditBox, Field, RowActions, useAction, useList } from "./AdminDesk";
import { useStore } from "./store";
import { Button, inputClass, stagger, timeAgo } from "./ui";

// Console admin: webhooks and API tokens for other systems, and how long
// the records are kept.

const eventLabel: Record<string, string> = {
  created: "Ticket aperto",
  stage_changed: "Cambio di fase",
  assigned: "Assegnazione",
  commented: "Nuovo messaggio",
  sla_at_risk: "SLA a rischio",
  sla_breached: "SLA scaduto",
};

/** A secret or a token shown once, to copy now. */
function ShownOnce({ label, value, onClose }: { label: string; value: string; onClose: () => void }) {
  const { toast } = useStore();
  return (
    <div className="mb-5 animate-rise rounded-2xl bg-ink-950 p-4 text-white" role="status">
      <p className="text-sm font-bold">{label}</p>
      <p className="mt-0.5 text-xs text-white/60">Copialo ora: non lo mostreremo più.</p>
      <div className="mt-2 flex gap-2">
        <input readOnly value={value} onFocus={(e) => e.target.select()} aria-label={label} className="block w-full rounded-xl bg-white/10 px-3 py-2 font-mono text-xs text-white ring-1 ring-white/15" />
        <Button variant="secondary" onClick={() => void navigator.clipboard?.writeText(value).then(() => toast("Copiato"))}>
          <Copy size={15} /> Copia
        </Button>
        <Button variant="ghost" className="!text-white/70 hover:!bg-white/10" onClick={onClose}>
          Chiudi
        </Button>
      </div>
    </div>
  );
}

function statusTone(code: number, err: string) {
  if (!code && !err) return "bg-canvas text-slate-500";
  return code >= 200 && code < 300 ? "bg-emerald-50 text-emerald-700" : "bg-rose-50 text-rose-700";
}

function Webhooks() {
  const [data, setData] = useState<{ events: string[]; encryption: boolean } | null>(null);
  const [list, reload] = useList(() =>
    api.webhooks().then((r) => {
      setData({ events: r.events, encryption: r.encryption });
      return r.items;
    }),
  );
  const [edit, setEdit] = useState<Partial<Webhook> | null>(null);
  const [secret, setSecret] = useState("");
  const [log, setLog] = useState<{ id: string; items: WebhookDelivery[] } | null>(null);
  const [busy, run] = useAction();
  const events = data?.events ?? Object.keys(eventLabel);

  const save = () =>
    run(async () => {
      const h = await api.saveWebhook({ name: edit?.name ?? "", url: edit?.url ?? "", events: edit?.events ?? [], active: edit?.active ?? true }, edit?.id);
      if (h.secret) setSecret(h.secret);
      setEdit(null);
      await reload();
    }, edit?.id ? "Webhook aggiornato" : "Webhook creato");

  return (
    <Section
      title="Webhook"
      hint="Alveo avvisa altri sistemi (chat, CRM, automazioni) quando succede qualcosa a un ticket: una chiamata POST in JSON, firmata con HMAC-SHA256 nell'intestazione X-Alveo-Signature."
    >
      {data && !data.encryption && <p className="mb-4 rounded-xl bg-amber-50 p-3 text-sm text-amber-900 ring-1 ring-amber-200">Per i webhook serve la chiave di cifratura del server (ITSM_ENCRYPTION_KEY).</p>}
      {secret && <ShownOnce label="Segreto per verificare la firma" value={secret} onClose={() => setSecret("")} />}
      <div className="mb-4 flex justify-end">
        <Button onClick={() => setEdit({ active: true, events: [...events] })} disabled={data?.encryption === false}>
          <Plus size={16} /> Nuovo webhook
        </Button>
      </div>
      {edit && (
        <EditBox onCancel={() => setEdit(null)} onSave={() => void save()} busy={busy}>
          <Field label="Nome">
            <input className={inputClass} value={edit.name ?? ""} onChange={(e) => setEdit({ ...edit, name: e.target.value })} placeholder="Canale del team" />
          </Field>
          <Field label="Indirizzo (https)">
            <input className={inputClass} value={edit.url ?? ""} onChange={(e) => setEdit({ ...edit, url: e.target.value })} placeholder="https://esempio.it/alveo" />
          </Field>
          <div className="text-sm font-semibold sm:col-span-2" role="group" aria-label="Eventi">
            Eventi
            <div className="mt-1.5 flex flex-wrap gap-2">
              {events.map((ev) => {
                const on = edit.events?.includes(ev) ?? false;
                return (
                  <button
                    type="button"
                    key={ev}
                    aria-pressed={on}
                    onClick={() => setEdit({ ...edit, events: on ? edit.events?.filter((x) => x !== ev) : [...(edit.events ?? []), ev] })}
                    className={`rounded-full px-3 py-1 text-xs font-semibold ring-1 transition ${on ? "bg-volt-50 text-volt-700 ring-volt-200" : "bg-white text-slate-500 ring-line"}`}
                  >
                    {eventLabel[ev] ?? ev}
                  </button>
                );
              })}
            </div>
          </div>
          <div className="sm:col-span-2">
            <Toggle on={edit.active ?? true} onChange={(v) => setEdit({ ...edit, active: v })} label="Attivo" />
          </div>
        </EditBox>
      )}
      {list && list.length === 0 && !edit && <p className="text-sm text-slate-500">Nessun webhook.</p>}
      <ul className="space-y-2">
        {list?.map((h, i) => (
          <li key={h.id} className="animate-rise rounded-2xl ring-1 ring-line" style={stagger(i)}>
            <div className="flex flex-wrap items-center gap-3 p-3">
              <div className="min-w-0 flex-1">
                <p className="font-bold">
                  {h.name} {!h.active && <span className="ml-1 rounded bg-canvas px-1.5 text-[10px] font-semibold text-slate-500">spento</span>}
                </p>
                <p className="truncate font-mono text-xs text-slate-500">{h.url}</p>
                <p className="mt-1 text-[11px] text-slate-400">{h.events.map((e) => eventLabel[e] ?? e).join(" · ")}</p>
              </div>
              <span className={`rounded-full px-2 py-0.5 text-[11px] font-bold ${statusTone(h.lastStatus, h.lastError)}`} title={h.lastError}>
                {h.lastAt ? `${h.lastStatus || "errore"} · ${timeAgo(h.lastAt)}` : "mai chiamato"}
              </span>
              <div className="flex shrink-0 gap-1">
                <button
                  className="rounded-lg p-1.5 text-slate-400 hover:bg-canvas hover:text-ink-900"
                  aria-label={`Prova ${h.name}`}
                  title="Manda una chiamata di prova"
                  onClick={() =>
                    void run(async () => {
                      const d = await api.testWebhook(h.id);
                      await reload();
                      if (d.error) throw new Error(`Prova non riuscita: ${d.error}`);
                    }, "Prova consegnata")
                  }
                >
                  <Send size={15} />
                </button>
                <button
                  className="rounded-lg p-1.5 text-slate-400 hover:bg-canvas hover:text-ink-900"
                  aria-label={`Consegne di ${h.name}`}
                  title="Ultime consegne"
                  onClick={async () => setLog(log?.id === h.id ? null : { id: h.id, items: await api.webhookDeliveries(h.id).catch(() => []) })}
                >
                  <Activity size={15} />
                </button>
                <button
                  className="rounded-lg p-1.5 text-slate-400 hover:bg-canvas hover:text-ink-900"
                  aria-label={`Rinnova il segreto di ${h.name}`}
                  title="Rinnova il segreto"
                  onClick={() =>
                    void run(async () => {
                      const r = await api.rotateWebhook(h.id);
                      if (r.secret) setSecret(r.secret);
                    }, "Segreto rinnovato")
                  }
                >
                  <RefreshCw size={15} />
                </button>
                <RowActions onEdit={() => setEdit(h)} onDelete={() => void run(async () => { await api.deleteWebhook(h.id); await reload(); }, "Webhook eliminato")} />
              </div>
            </div>
            {log?.id === h.id && (
              <div className="border-t border-line px-3 py-2">
                {log.items.length === 0 ? (
                  <p className="text-xs text-slate-500">Nessuna consegna.</p>
                ) : (
                  <table className="w-full text-xs" aria-label="Ultime consegne">
                    <tbody>
                      {log.items.slice(0, 20).map((d) => (
                        <tr key={d.id} className="border-t border-line/60 first:border-0">
                          <td className="py-1.5">{eventLabel[d.event] ?? d.event}</td>
                          <td className="py-1.5 text-slate-500">{d.ticketKey}</td>
                          <td className="py-1.5">
                            <span className={`rounded-full px-1.5 font-bold ${statusTone(d.status, d.error)}`} title={d.error}>
                              {d.status || "errore"}
                            </span>
                          </td>
                          <td className="tabular py-1.5 text-right text-slate-500">{d.durationMs} ms</td>
                          <td className="py-1.5 text-right text-slate-400">{timeAgo(d.createdAt)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>
            )}
          </li>
        ))}
      </ul>
    </Section>
  );
}

function Tokens() {
  const [list, reload] = useList(api.apiTokens);
  const [edit, setEdit] = useState<{ name: string; role: "agent" | "admin"; days: number } | null>(null);
  const [shown, setShown] = useState<APIToken | null>(null);
  const [busy, run] = useAction();
  return (
    <Section title="Token API" hint="Per monitoraggio, RMM e script: chiamano le API con «Authorization: Bearer alv_…», con il ruolo di agente o amministratore. Il token si vede una volta sola.">
      {shown?.token && <ShownOnce label={`Token «${shown.name}»`} value={shown.token} onClose={() => setShown(null)} />}
      <div className="mb-4 rounded-2xl bg-volt-50 p-4 text-sm text-volt-900 ring-1 ring-volt-100">
        <p className="font-bold">Server MCP per assistenti e agenti AI</p>
        <p className="mt-1 text-volt-800">
          Collega un client compatibile con il Model Context Protocol all'indirizzo qui sotto, con un token come intestazione «Authorization: Bearer». Potrà cercare e leggere ticket,
          trovare ticket simili e articoli, aprire ticket, scrivere note e cambiare fase, con il ruolo del token.
        </p>
        <code className="mt-2 block break-all rounded-lg bg-white px-3 py-2 font-mono text-xs ring-1 ring-volt-100" aria-label="Indirizzo del server MCP">
          {window.location.origin}/api/v1/mcp
        </code>
      </div>
      <div className="mb-4 flex justify-end">
        <Button onClick={() => setEdit({ name: "", role: "agent", days: 365 })}>
          <KeyRound size={16} /> Nuovo token
        </Button>
      </div>
      {edit && (
        <EditBox
          onCancel={() => setEdit(null)}
          busy={busy}
          onSave={() =>
            void run(async () => {
              setShown(await api.createAPIToken(edit));
              setEdit(null);
              await reload();
            }, "Token creato")
          }
        >
          <Field label="Nome" hint="Il sistema che lo usa: comparirà come autore delle modifiche.">
            <input className={inputClass} value={edit.name} onChange={(e) => setEdit({ ...edit, name: e.target.value })} placeholder="Monitoraggio" />
          </Field>
          <Field label="Ruolo">
            <select className={inputClass} value={edit.role} onChange={(e) => setEdit({ ...edit, role: e.target.value as "agent" | "admin" })}>
              <option value="agent">Agente</option>
              <option value="admin">Amministratore</option>
            </select>
          </Field>
          <Field label="Scadenza">
            <select className={inputClass} value={edit.days} onChange={(e) => setEdit({ ...edit, days: Number(e.target.value) })}>
              <option value={30}>30 giorni</option>
              <option value={90}>90 giorni</option>
              <option value={365}>1 anno</option>
              <option value={730}>2 anni</option>
              <option value={0}>Nessuna</option>
            </select>
          </Field>
        </EditBox>
      )}
      {list && list.length === 0 && !edit && <p className="text-sm text-slate-500">Nessun token attivo.</p>}
      <ul className="divide-y divide-line/70">
        {list?.map((t, i) => (
          <li key={t.id} className="flex animate-rise flex-wrap items-center gap-3 py-3" style={stagger(i)}>
            <div className="min-w-0 flex-1">
              <p className="font-bold">
                {t.name} <span className="ml-1 font-mono text-xs font-normal text-slate-400">{t.prefix}…</span>
              </p>
              <p className="text-xs text-slate-500">
                {t.role === "admin" ? "Amministratore" : "Agente"} · creato da {t.createdBy} {timeAgo(t.createdAt)} ·{" "}
                {t.expiresAt ? `scade il ${new Date(t.expiresAt).toLocaleDateString("it-IT")}` : "non scade"} · {t.lastUsedAt ? `usato ${timeAgo(t.lastUsedAt)}` : "mai usato"}
              </p>
            </div>
            <Button variant="ghost" onClick={() => void run(async () => { await api.revokeAPIToken(t.id); await reload(); }, "Token revocato")} aria-label={`Revoca ${t.name}`}>
              <Trash2 size={15} /> Revoca
            </Button>
          </li>
        ))}
      </ul>
    </Section>
  );
}

export function Integrations() {
  return (
    <>
      <Webhooks />
      <Tokens />
    </>
  );
}

const keepOptions = [
  [0, "Per sempre"],
  [90, "3 mesi"],
  [180, "6 mesi"],
  [365, "1 anno"],
  [730, "2 anni"],
  [1825, "5 anni"],
  [3650, "10 anni"],
] as const;

function KeepSelect({ value, onChange, label }: { value: number; onChange: (v: number) => void; label: string }) {
  const known = keepOptions.some(([d]) => d === value);
  return (
    <select aria-label={label} className={inputClass} value={value} onChange={(e) => onChange(Number(e.target.value))}>
      {!known && <option value={value}>{value} giorni</option>}
      {keepOptions.map(([d, l]) => (
        <option key={d} value={d}>
          {l}
        </option>
      ))}
    </select>
  );
}

export function Privacy({ s, set }: { s: Settings; set: (s: Settings) => void }) {
  const r = s.retention ?? { closedTickets: 0, mailLog: 0 };
  const put = (k: keyof typeof r) => (v: number) => set({ ...s, retention: { ...r, [k]: v } });
  return (
    <>
      <Section title="Conservazione dei dati" hint="Alveo elimina da solo, ogni ora, i dati più vecchi del periodo scelto. L'eliminazione resta nel registro attività.">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Ticket chiusi" hint="Contati dall'ultima modifica, con messaggi, file e tempo registrato.">
            <KeepSelect label="Conserva i ticket chiusi" value={r.closedTickets} onChange={put("closedTickets")} />
          </Field>
          <Field label="Registro delle email" hint="Email inviate e ricevute dalla casella del service desk.">
            <KeepSelect label="Conserva il registro delle email" value={r.mailLog} onChange={put("mailLog")} />
          </Field>
        </div>
      </Section>
      <Section title="Diritti delle persone" i={1}>
        <ul className="space-y-2 text-sm text-slate-600">
          <li>
            <b className="text-ink-900">Accesso e portabilità.</b> Da <a href="#/admin/persone" className="font-semibold text-volt-600 hover:underline">Persone e ruoli</a> scarichi in JSON
            tutto ciò che Alveo conserva su una persona: ticket, messaggi, tempo ed email.
          </li>
          <li>
            <b className="text-ink-900">Oblio.</b> Sempre da lì cancelli una persona: nome ed email diventano un'etichetta anonima ovunque e i ticket restano per le statistiche.
          </li>
        </ul>
      </Section>
    </>
  );
}
