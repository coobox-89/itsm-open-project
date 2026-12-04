import { useState } from "react";
import { CalendarClock, Plus, Siren } from "lucide-react";
import { api, type CustomField, type CustomKind, type SLAPlan, type TicketType } from "./api";
import { Section, Toggle } from "./Admin";
import { EditBox, Field, RowActions, useAction, useList } from "./AdminDesk";
import { useOrganizations } from "./desk";
import { Button, formatMinutes, inputClass, stagger } from "./ui";

// Console admin: fields of the tenant's own, SLA plans of the customer
// contracts and the alarms of monitoring systems.

const kindWord: Record<CustomKind, string> = {
  text: "Testo breve",
  textarea: "Testo lungo",
  select: "Elenco di scelte",
  bool: "Sì o no",
  number: "Numero intero",
  date: "Data",
};

const typeNames: Record<TicketType, string> = { incident: "Incident", request: "Service request", problem: "Problem", change: "Change" };

type FieldEdit = Partial<CustomField> & { optionsText?: string };

export function CustomFields() {
  const [list, reload] = useList(api.customFields);
  const [edit, setEdit] = useState<FieldEdit | null>(null);
  const [busy, run] = useAction();
  const save = async () => {
    if (!edit) return;
    const options = (edit.optionsText ?? edit.options?.map((o) => (o.value === o.label ? o.label : `${o.value} = ${o.label}`)).join("\n") ?? "")
      .split("\n")
      .map((l) => l.trim())
      .filter(Boolean)
      .map((l) => {
        const [v, ...rest] = l.split("=");
        return rest.length ? { value: v!.trim(), label: rest.join("=").trim() } : { value: l, label: l };
      });
    const c = {
      key: edit.key ?? "",
      label: edit.label ?? "",
      kind: edit.kind ?? "text",
      help: edit.help ?? "",
      options: edit.kind === "select" ? options : [],
      ticketTypes: edit.ticketTypes ?? [],
      position: edit.position ?? (list?.length ?? 0) * 10,
      active: edit.active ?? true,
    };
    if (await run(() => api.saveCustomField(c, edit.id), "Campo salvato: lo trovi nei moduli dei ticket")) {
      setEdit(null);
      void reload();
    }
  };
  const types = edit?.ticketTypes ?? [];
  return (
    <Section
      title="Campi personalizzati"
      hint="I dati che servono solo a voi (reparto, codice cespite, numero d'ordine). Compaiono nei moduli dei ticket dopo i campi ITIL e passano a webhook e API."
    >
      <div className="mb-4 flex justify-end">
        <Button onClick={() => setEdit({ kind: "text", active: true, ticketTypes: [] })}>
          <Plus size={16} /> Nuovo campo
        </Button>
      </div>
      {edit && (
        <EditBox onCancel={() => setEdit(null)} onSave={save} busy={busy}>
          <Field label="Nome del campo">
            <input className={inputClass} value={edit.label ?? ""} onChange={(e) => setEdit({ ...edit, label: e.target.value })} placeholder="Reparto" />
          </Field>
          <Field label="Tipo di campo">
            <select className={inputClass} value={edit.kind ?? "text"} onChange={(e) => setEdit({ ...edit, kind: e.target.value as CustomKind })}>
              {Object.entries(kindWord).map(([v, l]) => (
                <option key={v} value={v}>
                  {l}
                </option>
              ))}
            </select>
          </Field>
          {edit.kind === "select" && (
            <Field label="Scelte" hint="Una per riga. Per un codice diverso dal testo: amm = Amministrazione." wide>
              <textarea
                rows={4}
                className={inputClass}
                value={edit.optionsText ?? edit.options?.map((o) => (o.value === o.label ? o.label : `${o.value} = ${o.label}`)).join("\n") ?? ""}
                onChange={(e) => setEdit({ ...edit, optionsText: e.target.value })}
              />
            </Field>
          )}
          <Field label="Aiuto" hint="Una riga sotto il campo, facoltativa." wide>
            <input className={inputClass} value={edit.help ?? ""} onChange={(e) => setEdit({ ...edit, help: e.target.value })} />
          </Field>
          <div className="sm:col-span-2">
            <p className="text-sm font-semibold">Tipi di ticket</p>
            <div className="mt-1.5 flex flex-wrap gap-1.5" role="group" aria-label="Tipi di ticket">
              {(Object.keys(typeNames) as TicketType[]).map((t) => {
                const on = types.includes(t);
                return (
                  <button
                    key={t}
                    type="button"
                    aria-pressed={on}
                    onClick={() => setEdit({ ...edit, ticketTypes: on ? types.filter((x) => x !== t) : [...types, t] })}
                    className={`rounded-full px-3 py-1 text-xs font-bold ring-1 transition ${on ? "bg-ink-950 text-white ring-ink-950" : "bg-white text-slate-600 ring-line hover:text-ink-900"}`}
                  >
                    {typeNames[t]}
                  </button>
                );
              })}
            </div>
            <p className="mt-1 text-xs text-slate-400">Nessuno scelto: il campo vale per tutti i tipi.</p>
          </div>
          <div className="sm:col-span-2">
            <Toggle on={edit.active ?? true} onChange={(v) => setEdit({ ...edit, active: v })} label="Attivo" hint="Spento, sparisce dai moduli; i valori già scritti restano sui ticket." />
          </div>
        </EditBox>
      )}
      {!list ? (
        <div className="ai-shimmer h-24 rounded-xl" />
      ) : list.length === 0 ? (
        <p className="text-sm text-slate-500">Nessun campo personalizzato.</p>
      ) : (
        <ul className="divide-y divide-line">
          {list.map((c, i) => (
            <li key={c.id} className={`flex animate-rise items-center gap-3 py-3 ${c.active ? "" : "opacity-50"}`} style={stagger(i, 40)}>
              <div className="min-w-0 flex-1">
                <p className="text-sm font-bold">
                  {c.label} <code className="ml-1 rounded bg-canvas px-1.5 py-0.5 font-mono text-[11px] font-semibold text-slate-500">{c.key}</code>
                </p>
                <p className="truncate text-xs text-slate-500">
                  {kindWord[c.kind]}
                  {c.kind === "select" ? ` (${c.options.length} scelte)` : ""} · {c.ticketTypes.length ? c.ticketTypes.map((t) => typeNames[t]).join(", ") : "Tutti i tipi"}
                </p>
              </div>
              <RowActions
                onEdit={() => setEdit(c)}
                onDelete={async () =>
                  window.confirm(`Eliminare il campo ${c.label}? I valori già scritti restano sui ticket.`) && (await run(() => api.deleteCustomField(c.id), "Campo eliminato")) && void reload()
                }
              />
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}

const days = ["Lun", "Mar", "Mer", "Gio", "Ven", "Sab", "Dom"];

const blankPlan = (): Omit<SLAPlan, "id"> => ({
  name: "",
  contract: "",
  hours: { timezone: "Europe/Rome", start: "08:00", end: "20:00", workdays: [1, 2, 3, 4, 5, 6], nationalHolidays: true },
  targets: { p1: 120, p2: 240, p3: 480, p4: 960 },
  closedDates: [],
  validUntil: "",
  organizations: [],
});

type PlanEdit = Omit<SLAPlan, "id"> & { id?: string; datesText?: string };

export function SLAPlans() {
  const [list, reload] = useList(api.slaPlans);
  const orgs = useOrganizations(true);
  const [edit, setEdit] = useState<PlanEdit | null>(null);
  const [busy, run] = useAction();
  const save = async () => {
    if (!edit) return;
    const { id, datesText, ...p } = edit;
    const closedDates = (datesText ?? edit.closedDates.join(", ")).split(/[\s,;]+/).filter(Boolean);
    if (await run(() => api.saveSLAPlan({ ...p, closedDates }, id), "Piano salvato: lo SLA delle sue aziende è ricalcolato")) {
      setEdit(null);
      void reload();
    }
  };
  const h = edit?.hours;
  const toggle = <T,>(xs: T[], x: T) => (xs.includes(x) ? xs.filter((y) => y !== x) : [...xs, x]);
  return (
    <Section
      title="Piani SLA per contratto"
      hint="Un cliente con un contratto diverso (H24, sabato compreso, obiettivi più stretti) ha il suo calendario. I ticket delle aziende sul piano si misurano su quello, gli altri sull'orario generale."
      i={2}
    >
      <div className="mb-4 flex justify-end">
        <Button onClick={() => setEdit(blankPlan())}>
          <CalendarClock size={16} /> Nuovo piano
        </Button>
      </div>
      {edit && h && (
        <EditBox onCancel={() => setEdit(null)} onSave={save} busy={busy}>
          <Field label="Nome del piano">
            <input className={inputClass} value={edit.name} onChange={(e) => setEdit({ ...edit, name: e.target.value })} placeholder="Gold H12" />
          </Field>
          <Field label="Contratto" hint="Riferimento facoltativo, es. il numero del contratto.">
            <input className={inputClass} value={edit.contract} onChange={(e) => setEdit({ ...edit, contract: e.target.value })} />
          </Field>
          <div className="sm:col-span-2">
            <p className="text-sm font-semibold">Giorni di servizio</p>
            <div className="mt-1.5 flex flex-wrap gap-1.5" role="group" aria-label="Giorni di servizio">
              {days.map((d, i) => {
                const on = h.workdays.includes(i + 1);
                return (
                  <button
                    key={d}
                    type="button"
                    aria-pressed={on}
                    onClick={() => setEdit({ ...edit, hours: { ...h, workdays: toggle(h.workdays, i + 1).sort() } })}
                    className={`h-9 w-12 rounded-xl text-xs font-bold transition ${on ? "bg-ink-950 text-white" : "bg-white text-slate-400 ring-1 ring-line hover:text-ink-900"}`}
                  >
                    {d}
                  </button>
                );
              })}
            </div>
          </div>
          <Field label="Apertura">
            <input type="time" className={inputClass} value={h.start} onChange={(e) => setEdit({ ...edit, hours: { ...h, start: e.target.value } })} />
          </Field>
          <Field label="Chiusura">
            <input type="time" className={inputClass} value={h.end} onChange={(e) => setEdit({ ...edit, hours: { ...h, end: e.target.value } })} />
          </Field>
          {(["p1", "p2", "p3", "p4"] as const).map((k) => (
            <Field key={k} label={`Obiettivo ${k.toUpperCase()} (ore lavorative)`}>
              <input
                type="number"
                min={0.25}
                step={0.25}
                className={inputClass}
                value={edit.targets[k] / 60}
                onChange={(e) => setEdit({ ...edit, targets: { ...edit.targets, [k]: Math.round(Number(e.target.value) * 60) } })}
              />
            </Field>
          ))}
          <Field label="Giorni di chiusura" hint="Date AAAA-MM-GG separate da virgola, es. ponti e chiusure aziendali.">
            <input className={inputClass} value={edit.datesText ?? edit.closedDates.join(", ")} onChange={(e) => setEdit({ ...edit, datesText: e.target.value })} placeholder="2026-12-24, 2026-12-31" />
          </Field>
          <Field label="Valido fino al" hint="Dopo la scadenza vale l'orario generale.">
            <input type="date" className={inputClass} value={edit.validUntil} onChange={(e) => setEdit({ ...edit, validUntil: e.target.value })} />
          </Field>
          <div className="sm:col-span-2">
            <Toggle on={h.nationalHolidays} onChange={(v) => setEdit({ ...edit, hours: { ...h, nationalHolidays: v } })} label="Escludi le festività nazionali italiane" />
          </div>
          <div className="sm:col-span-2">
            <p className="text-sm font-semibold">Aziende sul piano</p>
            {orgs.length === 0 ? (
              <p className="mt-1 text-xs text-slate-400">Nessuna azienda in rubrica: aggiungile in Aziende clienti.</p>
            ) : (
              <div className="mt-1.5 flex flex-wrap gap-1.5" role="group" aria-label="Aziende sul piano">
                {orgs.map((o) => {
                  const on = edit.organizations.includes(o.name);
                  return (
                    <button
                      key={o.id}
                      type="button"
                      aria-pressed={on}
                      onClick={() => setEdit({ ...edit, organizations: toggle(edit.organizations, o.name) })}
                      className={`rounded-full px-3 py-1 text-xs font-bold ring-1 transition ${on ? "bg-volt-500 text-white ring-volt-500" : "bg-white text-slate-600 ring-line hover:text-ink-900"}`}
                    >
                      {o.name}
                    </button>
                  );
                })}
              </div>
            )}
          </div>
        </EditBox>
      )}
      {!list ? (
        <div className="ai-shimmer h-24 rounded-xl" />
      ) : list.length === 0 ? (
        <p className="text-sm text-slate-500">Nessun piano: tutti i ticket seguono l'orario generale.</p>
      ) : (
        <ul className="divide-y divide-line">
          {list.map((p, i) => (
            <li key={p.id} className="flex animate-rise items-center gap-3 py-3" style={stagger(i, 40)}>
              <div className="min-w-0 flex-1">
                <p className="text-sm font-bold">
                  {p.name}
                  {p.contract && <span className="ml-1.5 text-xs font-semibold text-slate-400">{p.contract}</span>}
                </p>
                <p className="truncate text-xs text-slate-500">
                  {p.hours.workdays.map((d) => days[d - 1]).join(" ")} {p.hours.start}–{p.hours.end} · P1 {formatMinutes(p.targets.p1)} · {p.organizations.length ? p.organizations.join(", ") : "nessuna azienda"}
                  {p.validUntil && ` · fino al ${new Date(p.validUntil).toLocaleDateString("it-IT")}`}
                </p>
              </div>
              <RowActions
                onEdit={() => setEdit({ ...p })}
                onDelete={async () =>
                  window.confirm(`Eliminare il piano ${p.name}? Le sue aziende tornano all'orario generale.`) && (await run(() => api.deleteSLAPlan(p.id), "Piano eliminato")) && void reload()
                }
              />
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}

/** How a monitoring system opens and closes incidents. */
export function Alarms() {
  const url = `${window.location.origin}/api/v1/alarms`;
  return (
    <Section
      title="Allarmi dal monitoraggio"
      hint="Zabbix, Prometheus Alertmanager, Nagios, PRTG o uno script mandano qui i loro allarmi con un token API. Il primo apre un incident, le ripetizioni aggiungono una nota allo stesso ticket, il rientro lo risolve."
      i={2}
    >
      <div className="rounded-2xl bg-rose-50 p-4 text-sm text-rose-900 ring-1 ring-rose-100">
        <p className="flex items-center gap-1.5 font-bold">
          <Siren size={15} /> Indirizzo per gli allarmi
        </p>
        <code className="mt-2 block break-all rounded-lg bg-white px-3 py-2 font-mono text-xs ring-1 ring-rose-100" aria-label="Indirizzo per gli allarmi">
          {url}
        </code>
        <p className="mt-3 text-rose-800">Formato semplice, oppure quello di Alertmanager così com'è:</p>
        <pre className="mt-2 overflow-x-auto rounded-lg bg-white px-3 py-2 font-mono text-[11px] leading-relaxed ring-1 ring-rose-100">{`{ "key": "web01/disco", "state": "firing",
  "title": "Disco quasi pieno su web01",
  "severity": "critical", "ci": "web01",
  "service": "Sito web", "source": "Zabbix" }`}</pre>
        <p className="mt-2 text-xs text-rose-800">
          La gravità critical apre un P1, warning un P3 e info un P4. Con state «resolved» e la stessa chiave il ticket si chiude da solo.
        </p>
      </div>
    </Section>
  );
}
