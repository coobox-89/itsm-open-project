import { lazy, Suspense, useEffect, useState, type ReactNode } from "react";
import { ArrowRight, Bot, Building, Building2, Download, KeyRound, ListPlus, Lock, PlugZap, UserX, MailOpen, MessageSquareText, Inbox, Sparkle, Clock, HeartHandshake, Hexagon, Layers, Pencil, Plus, ScrollText, ShieldCheck, Tags, Trash2, Users, Workflow as WorkflowIcon } from "lucide-react";
import { api, type Automation, type AutomationTemplate, type OutboundEmail, type AuditEvent, type Category, type Person, type Role, type Settings, type SystemInfo, type TicketType, type WorkflowMode, type Workflows } from "./api";
import { AIProviders } from "./AIProviders";
import { useStore } from "./store";
import { Avatar, Button, Card, formatDate, formatMinutes, inputClass, stagger, timeAgo } from "./ui";
import { nodeMeta } from "./flow";
import { OrganizationSelect } from "./desk";
import { Companies, DeskTools, MailIn } from "./AdminDesk";
import { Integrations, Privacy } from "./AdminOps";
import { Alarms, CustomFields, SLAPlans } from "./AdminService";

// The canvas library is loaded only when the editor opens.
const WorkflowEditor = lazy(() => import("./WorkflowEditor").then((m) => ({ default: m.WorkflowEditor })));
const ProcessDesigner = lazy(() => import("./ProcessDesigner").then((m) => ({ default: m.ProcessDesigner })));

const tabs = [
  { id: "generale", label: "Organizzazione", icon: Building2 },
  { id: "sla", label: "Orari e SLA", icon: Clock },
  { id: "xla", label: "Esperienza (XLA)", icon: HeartHandshake },
  { id: "workflow", label: "Workflow", icon: WorkflowIcon },
  { id: "aziende", label: "Aziende clienti", icon: Building },
  { id: "risposte", label: "Risposte e macro", icon: MessageSquareText },
  { id: "arrivo", label: "Posta in arrivo", icon: MailOpen },
  { id: "posta", label: "Posta in uscita", icon: Inbox },
  { id: "categorie", label: "Categorie", icon: Tags },
  { id: "campi", label: "Campi personalizzati", icon: ListPlus },
  { id: "persone", label: "Persone e ruoli", icon: Users },
  { id: "integrazioni", label: "Integrazioni", icon: PlugZap },
  { id: "privacy", label: "Privacy e conservazione", icon: Lock },
  { id: "assistente", label: "Assistente AI", icon: Bot },
  { id: "audit", label: "Registro attività", icon: ScrollText },
];

export function Admin({ tab = "generale", sub = "" }: { tab?: string; sub?: string }) {
  const { toast, refresh, refreshMeta } = useStore();
  const [settings, setSettings] = useState<Settings | null>(null);
  const [saved, setSaved] = useState<string>("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api.settings().then((s) => {
      setSettings(s);
      setSaved(JSON.stringify(s));
    });
  }, []);

  const dirty = settings !== null && JSON.stringify(settings) !== saved;
  const save = async () => {
    if (!settings) return;
    setBusy(true);
    try {
      const s = await api.saveSettings(settings);
      setSettings(s);
      setSaved(JSON.stringify(s));
      toast("Configurazione salvata: SLA e XLA ricalcolati");
      void refresh();
      void refreshMeta();
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy(false);
    }
  };

  const current = tabs.find((t) => t.id === tab) ?? tabs[0]!;
  const usesSettings = ["generale", "sla", "xla", "workflow", "assistente", "privacy"].includes(current.id);

  // The editor needs the whole width of the page.
  if (current.id === "workflow" && sub.startsWith("processo/")) {
    const [, type = "incident", mode] = sub.split("/");
    const m = (mode === "swarming" || mode === "itil" ? mode : settings?.workflow ?? "itil") as WorkflowMode;
    return (
      <Suspense fallback={<div className="ai-shimmer h-[70vh] rounded-2xl" />}>
        <ProcessDesigner key={`${type}/${m}`} type={type as TicketType} mode={m} />
      </Suspense>
    );
  }
  if (current.id === "workflow" && sub)
    return (
      <Suspense fallback={<div className="ai-shimmer h-[70vh] rounded-2xl" />}>
        <WorkflowEditor key={sub} id={sub} />
      </Suspense>
    );

  return (
    <div className="space-y-5">
      <div className="relative overflow-hidden rounded-3xl bg-gradient-to-br from-ink-950 via-ink-900 to-[#1b1f5e] p-6 text-white">
        <div className="pointer-events-none absolute -right-16 -top-16 h-56 w-56 animate-float rounded-full bg-volt-500/40 blur-3xl" />
        <p className="text-xs font-bold uppercase tracking-[0.16em] text-volt-400">Console admin</p>
        <h1 className="mt-1 text-2xl font-extrabold tracking-tight">Configura il service desk</h1>
        <p className="mt-1 text-sm text-ink-300">Ogni modifica è tracciata nel registro attività e applicata subito a SLA, XLA e assistente.</p>
      </div>

      <div className="grid gap-5 lg:grid-cols-[15rem_1fr]">
        <nav className="-mx-1 flex gap-1 overflow-x-auto px-1 lg:flex-col lg:overflow-visible">
          {tabs.map((t) => {
            const Icon = t.icon;
            const active = t.id === current.id;
            return (
              <a
                key={t.id}
                href={`#/admin/${t.id}`}
                className={`flex shrink-0 items-center gap-2.5 rounded-xl px-3 py-2.5 text-sm font-semibold transition ${
                  active ? "bg-white text-ink-950 shadow-[0_8px_24px_-14px_rgb(14_19_36/0.4)] ring-1 ring-line" : "text-slate-500 hover:bg-white/70 hover:text-ink-900"
                }`}
              >
                <Icon size={17} className={active ? "text-volt-500" : ""} />
                {t.label}
              </a>
            );
          })}
        </nav>

        <div className="min-w-0 space-y-5">
          {usesSettings && !settings && <div className="ai-shimmer h-72 rounded-2xl" />}
          {settings && current.id === "generale" && <General s={settings} set={setSettings} />}
          {settings && current.id === "sla" && <Hours s={settings} set={setSettings} />}
          {settings && current.id === "sla" && <SLAPlans />}
          {current.id === "campi" && <CustomFields />}
          {settings && current.id === "xla" && <Experience s={settings} set={setSettings} />}
          {settings && current.id === "workflow" && <WorkflowSettings s={settings} set={setSettings} />}
          {settings && current.id === "assistente" && <Assistant s={settings} set={setSettings} />}
          {current.id === "categorie" && <Categories />}
          {current.id === "persone" && <People />}
          {current.id === "audit" && <Audit />}
          {current.id === "posta" && <Outbox />}
          {current.id === "aziende" && <Companies />}
          {current.id === "risposte" && <DeskTools />}
          {current.id === "arrivo" && <MailIn />}
          {current.id === "integrazioni" && <Integrations />}
          {current.id === "integrazioni" && <Alarms />}
          {settings && current.id === "privacy" && <Privacy s={settings} set={setSettings} />}

          {usesSettings && settings && (
            <div
              inert={!dirty}
              aria-hidden={!dirty}
              className={`sticky bottom-4 z-10 flex items-center justify-between gap-3 rounded-2xl bg-ink-950 px-4 py-3 text-white shadow-2xl transition duration-300 ${
                dirty ? "translate-y-0 opacity-100" : "pointer-events-none translate-y-4 opacity-0"
              }`}
            >
              <p className="text-sm font-semibold">Hai modifiche non salvate</p>
              <div className="flex gap-2">
                <button className="rounded-xl px-3 py-2 text-sm font-semibold text-ink-300 hover:text-white" onClick={() => setSettings(JSON.parse(saved))}>
                  Annulla
                </button>
                <Button onClick={save} disabled={busy}>
                  {busy ? "Salvataggio…" : "Salva modifiche"}
                </Button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

type Edit = { s: Settings; set: (s: Settings) => void };

export function Section({ title, hint, children, i = 0 }: { title: string; hint?: string; children: ReactNode; i?: number }) {
  return (
    <Card className="animate-rise p-6" style={stagger(i, 70)}>
      <h2 className="text-base font-bold">{title}</h2>
      {hint && <p className="mt-0.5 text-sm text-slate-500">{hint}</p>}
      <div className="mt-5">{children}</div>
    </Card>
  );
}

export function Toggle({ on, onChange, label, hint }: { on: boolean; onChange: (v: boolean) => void; label: string; hint?: string }) {
  return (
    <label className="flex cursor-pointer items-start justify-between gap-4 rounded-xl p-3 transition hover:bg-canvas">
      <span>
        <span className="block text-sm font-semibold">{label}</span>
        {hint && <span className="text-xs text-slate-500">{hint}</span>}
      </span>
      <button
        type="button"
        role="switch"
        aria-checked={on}
        onClick={() => onChange(!on)}
        className={`relative h-6 w-11 shrink-0 rounded-full transition ${on ? "bg-gradient-to-r from-volt-500 to-[#7a5af8]" : "bg-slate-300"}`}
      >
        <span className={`absolute top-0.5 h-5 w-5 rounded-full bg-white shadow transition-all duration-300 ${on ? "left-[22px]" : "left-0.5"}`} />
      </button>
    </label>
  );
}

function General({ s, set }: Edit) {
  const [sys, setSys] = useState<SystemInfo | null>(null);
  useEffect(() => {
    api.system().then(setSys).catch(() => undefined);
  }, []);
  return (
    <>
      <Section title="Organizzazione" hint="Il nome compare nella barra laterale e nelle comunicazioni ai richiedenti.">
        <label className="block max-w-md text-sm font-semibold">
          Nome
          <input className={`${inputClass} mt-1.5`} value={s.organization} onChange={(e) => set({ ...s, organization: e.target.value })} />
        </label>
        {s.updatedAt && <p className="mt-3 text-xs text-slate-500">Ultima modifica: {formatDate(s.updatedAt)}</p>}
      </Section>
      <Section title="Comunicazioni automatiche" hint="Messaggi che Alveo manda da solo, senza workflow: i workflow si aggiungono a questi." i={1}>
        <Toggle
          on={!s.notifications?.muteRequester}
          onChange={(v) => set({ ...s, notifications: { muteAgents: !!s.notifications?.muteAgents, muteRequester: !v } })}
          label="Email ai richiedenti"
          hint="Conferma di ricezione, ogni risposta pubblica del service desk e la risoluzione con il link al questionario."
        />
        <Toggle
          on={!s.notifications?.muteAgents}
          onChange={(v) => set({ ...s, notifications: { muteRequester: !!s.notifications?.muteRequester, muteAgents: !v } })}
          label="Email agli agenti"
          hint="Ticket assegnati, risposte dei richiedenti e SLA scaduti. Le notifiche nella campanella restano sempre attive."
        />
      </Section>
      <Section title="Installazione" i={2}>
        <dl className="grid gap-3 sm:grid-cols-3">
          {[
            ["Versione", sys?.version ?? "…"],
            ["Licenza", "AGPL-3.0"],
            ["Dati", "PostgreSQL, isolamento per tenant (RLS)"],
          ].map(([k, v]) => (
            <div key={k} className="rounded-xl bg-canvas p-4">
              <dt className="text-xs font-semibold text-slate-500">{k}</dt>
              <dd className="mt-0.5 font-bold">{v}</dd>
            </div>
          ))}
        </dl>
      </Section>
    </>
  );
}

const modes = [
  {
    id: "itil",
    label: "ITIL base",
    icon: Layers,
    hint: "Triage, diagnosi di primo livello ed escalation funzionale al secondo e terzo livello. Change approvati dal CAB.",
  },
  {
    id: "swarming",
    label: "Swarming",
    icon: Hexagon,
    hint: "Niente livelli: il ticket va a uno sciame di esperti guidato da un owner. Change approvati con revisione tra pari.",
  },
] as const;

function Automations() {
  const { toast } = useStore();
  const [list, setList] = useState<Automation[] | null>(null);
  const [templates, setTemplates] = useState<AutomationTemplate[]>([]);
  useEffect(() => {
    api.automations().then(setList).catch((e) => toast((e as Error).message, "error"));
    api.automationTemplates().then(setTemplates).catch(() => undefined);
  }, [toast]);
  return (
    <Section title="Automazioni aggiuntive" hint="Regole che girano accanto ai processi: quando si apre un ticket o cambia fase, con condizioni, approvazioni, email, notifiche e modifiche al ticket." i={2}>
      <div className="flex flex-wrap gap-2">
        <Button onClick={() => (window.location.hash = "#/admin/workflow/nuovo")}>
          <Plus size={16} /> Nuovo workflow
        </Button>
        {templates.map((t) => (
          <Button key={t.key} variant="secondary" title={t.description} onClick={() => (window.location.hash = `#/admin/workflow/nuovo?modello=${t.key}`)}>
            <Sparkle size={15} className="text-flare-500" /> Da modello: {t.name}
          </Button>
        ))}
      </div>
      {!list ? (
        <div className="ai-shimmer mt-4 h-24 rounded-xl" />
      ) : list.length === 0 ? (
        <p className="mt-4 rounded-xl bg-canvas p-4 text-sm text-slate-500">Nessun workflow personalizzato. Parti da un modello o da una tela vuota.</p>
      ) : (
        <ul className="mt-4 grid gap-3 sm:grid-cols-2">
          {list.map((a) => {
            const kinds = [...new Set(a.graph.nodes.map((n) => n.type).filter((t) => t !== "trigger"))];
            return (
              <li key={a.id}>
                <a href={`#/admin/workflow/${a.id}`} className="block rounded-2xl bg-canvas p-4 ring-1 ring-line transition hover:bg-white hover:ring-slate-300">
                  <div className="flex items-center gap-2">
                    <p className="min-w-0 flex-1 truncate font-bold">{a.name}</p>
                    <span className={`rounded-full px-2 py-0.5 text-[11px] font-semibold ${a.enabled ? "bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200" : "bg-slate-100 text-slate-600"}`}>
                      {a.enabled ? "Attivo" : "Bozza"}
                    </span>
                  </div>
                  <div className="mt-2 flex flex-wrap gap-1">
                    {kinds.map((k) => {
                      const m = nodeMeta[k];
                      const Icon = m.icon;
                      return (
                        <span key={k} title={m.label} className={`grid h-6 w-6 place-items-center rounded-lg text-white ${m.tone}`}>
                          <Icon size={12} />
                        </span>
                      );
                    })}
                  </div>
                  <p className="mt-2 text-xs text-slate-500">
                    {a.runs} esecuzioni{a.waiting > 0 ? ` · ${a.waiting} in attesa di approvazione` : ""} · modificato {timeAgo(a.updatedAt)}
                  </p>
                </a>
              </li>
            );
          })}
        </ul>
      )}
    </Section>
  );
}

const emailStatus: Record<OutboundEmail["status"], [string, string]> = {
  sent: ["Inviata", "bg-emerald-50 text-emerald-700"],
  queued: ["In invio", "bg-volt-50 text-volt-700"],
  stored: ["In posta in uscita", "bg-slate-100 text-slate-600"],
  failed: ["Non inviata", "bg-rose-50 text-rose-700"],
};

function Outbox() {
  const [data, setData] = useState<{ items: OutboundEmail[]; smtp: boolean } | null>(null);
  const [open, setOpen] = useState("");
  useEffect(() => {
    api.outbox().then(setData).catch(() => setData({ items: [], smtp: false }));
  }, []);
  return (
    <Section
      title="Posta in uscita"
      hint={
        data && !data.smtp
          ? "Invio email non configurato: le email restano qui, leggibili, e non escono. Imposta ITSM_MAIL_API_KEY (Brevo o Resend) oppure ITSM_SMTP_HOST per inviarle davvero."
          : "Le email inviate dai workflow, con l'esito della consegna."
      }
    >
      {!data ? (
        <div className="ai-shimmer h-40 rounded-xl" />
      ) : data.items.length === 0 ? (
        <p className="text-sm text-slate-500">Ancora nessuna email.</p>
      ) : (
        <ul className="divide-y divide-line">
          {data.items.map((e) => {
            const [label, cls] = emailStatus[e.status];
            return (
              <li key={e.id} className="py-3">
                <button type="button" className="flex w-full flex-wrap items-center gap-2 text-left" onClick={() => setOpen(open === e.id ? "" : e.id)} aria-expanded={open === e.id}>
                  <span className={`rounded-full px-2 py-0.5 text-[11px] font-semibold ${cls}`}>{label}</span>
                  <span className="min-w-0 flex-1 truncate text-sm font-semibold">{e.subject}</span>
                  <span className="text-xs text-slate-500">
                    a {e.recipient} · {timeAgo(e.createdAt)}
                  </span>
                </button>
                {open === e.id && (
                  <div className="mt-2 rounded-xl bg-canvas p-3 text-sm">
                    <pre className="whitespace-pre-wrap break-words font-sans text-slate-700">{e.body}</pre>
                    {e.error && <p className="mt-2 text-xs text-rose-700">Errore: {e.error}</p>}
                    {e.ticketId && (
                      <a className="mt-2 inline-block text-xs font-semibold text-volt-600 hover:underline" href={`#/ticket/${e.ticketId}`}>
                        Apri il ticket
                      </a>
                    )}
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </Section>
  );
}

function WorkflowSettings({ s, set }: Edit) {
  const [preview, setPreview] = useState<Workflows | null>(null);
  useEffect(() => {
    let live = true;
    api.workflows(s.workflow).then((w) => live && setPreview(w)).catch(() => undefined);
    return () => {
      live = false;
    };
  }, [s.workflow]);
  return (
    <>
      <Section title="Modello di lavoro" hint="Sceglie quale versione dei processi è attiva per tutti i tipi di ticket, con i suoi campi e le sue fasi. I ticket aperti continuano dalla fase equivalente.">
        <div className="grid gap-3 sm:grid-cols-2" role="radiogroup" aria-label="Modello di workflow">
          {modes.map((m) => {
            const on = s.workflow === m.id;
            const Icon = m.icon;
            return (
              <button
                key={m.id}
                type="button"
                role="radio"
                aria-checked={on}
                onClick={() => set({ ...s, workflow: m.id })}
                className={`flex items-start gap-3 rounded-2xl p-4 text-left transition ${on ? "bg-white ring-2 ring-ink-950 shadow-[0_18px_40px_-22px_rgb(14_19_36/0.45)]" : "bg-canvas ring-1 ring-line hover:bg-white"}`}
              >
                <span className={`grid h-10 w-10 shrink-0 place-items-center rounded-xl text-white ${m.id === "itil" ? "bg-volt-500" : "bg-amber-500"} ${on ? "" : "opacity-60"}`}>
                  <Icon size={19} />
                </span>
                <span>
                  <span className="block font-bold">{m.label}</span>
                  <span className="text-xs leading-5 text-slate-500">{m.hint}</span>
                </span>
              </button>
            );
          })}
        </div>
      </Section>
      <Section title="Processi per tipo di ticket" hint="Ogni processo è un diagramma a blocchi: fasi, condizioni Sì/No, approvazioni, email e notifiche. Modificarlo cambia i form di apertura, la scheda del ticket e i passaggi consentiti." i={1}>
        {!preview ? (
          <div className="ai-shimmer h-40 rounded-xl" />
        ) : (
          <div className="grid gap-3 lg:grid-cols-2">
            {preview.items.map((w) => (
              <a
                key={w.type}
                href={`#/admin/workflow/processo/${w.type}/${s.workflow}`}
                aria-label={`Disegna il processo ${w.label}`}
                className="group block rounded-2xl bg-canvas p-4 ring-1 ring-line transition hover:bg-white hover:shadow-[0_18px_40px_-22px_rgb(14_19_36/0.45)]"
              >
                <div className="flex items-center justify-between gap-2">
                  <p className="text-sm font-bold">
                    {w.label} <span className="tabular text-xs font-semibold text-slate-400">{w.prefix}</span>
                    {w.custom && <span className="ml-2 rounded-full bg-volt-50 px-2 py-0.5 text-[11px] font-semibold text-volt-700">Personalizzato</span>}
                  </p>
                  <span className="inline-flex items-center gap-1 text-xs font-semibold text-volt-600 group-hover:underline">
                    <Pencil size={13} /> Disegna
                  </span>
                </div>
                <ol className="mt-3 flex flex-wrap items-center gap-1.5">
                  {w.stages
                    .filter((st) => st.kind !== "approval")
                    .map((st, i) => (
                      <li key={st.key} className="flex items-center gap-1.5" title={st.hint}>
                        {i > 0 && <ArrowRight size={12} className="text-slate-300" />}
                        <span
                          className={`rounded-full px-2.5 py-1 text-xs font-semibold ${
                            st.swarm ? "bg-amber-50 text-amber-800 ring-1 ring-amber-200" : st.status === "pending" ? "bg-slate-100 text-slate-600" : st.status === "resolved" || st.status === "closed" ? "bg-emerald-50 text-emerald-700" : "bg-white text-slate-700 ring-1 ring-line"
                          }`}
                        >
                          {st.label}
                        </span>
                      </li>
                    ))}
                </ol>
                <p className="mt-2 text-[11px] text-slate-500">{w.fields.length} campi ITIL · {w.stages.filter((st) => st.kind === "approval").length} approvazioni</p>
              </a>
            ))}
          </div>
        )}
      </Section>
      <Automations />
    </>
  );
}

const days = ["Lun", "Mar", "Mer", "Gio", "Ven", "Sab", "Dom"];
const prios = [
  { k: "p1", label: "P1 · Critica", color: "var(--color-breach)" },
  { k: "p2", label: "P2 · Alta", color: "var(--color-flare-500)" },
  { k: "p3", label: "P3 · Media", color: "var(--color-volt-500)" },
  { k: "p4", label: "P4 · Bassa", color: "#8a92b2" },
] as const;

function Hours({ s, set }: Edit) {
  const h = s.hours;
  const toggleDay = (d: number) =>
    set({ ...s, hours: { ...h, workdays: h.workdays.includes(d) ? h.workdays.filter((x) => x !== d) : [...h.workdays, d].sort() } });
  const dayLen = (() => {
    const [a, b] = [h.start, h.end].map((x) => {
      const [hh, mm] = x.split(":").map(Number);
      return (hh ?? 0) * 60 + (mm ?? 0);
    });
    return Math.max(1, (b ?? 0) - (a ?? 0));
  })();
  return (
    <>
      <Section title="Orario di servizio" hint="Gli SLA contano solo il tempo lavorativo.">
        <div className="flex flex-wrap gap-2">
          {days.map((d, i) => {
            const on = h.workdays.includes(i + 1);
            return (
              <button
                key={d}
                type="button"
                onClick={() => toggleDay(i + 1)}
                className={`h-11 w-14 rounded-xl text-sm font-bold transition duration-200 ${on ? "scale-105 bg-ink-950 text-white shadow-md" : "bg-canvas text-slate-400 hover:text-ink-900"}`}
              >
                {d}
              </button>
            );
          })}
        </div>
        <div className="mt-5 grid max-w-xl gap-4 sm:grid-cols-3">
          <label className="text-sm font-semibold">
            Apertura
            <input type="time" className={`${inputClass} mt-1.5`} value={h.start} onChange={(e) => set({ ...s, hours: { ...h, start: e.target.value } })} />
          </label>
          <label className="text-sm font-semibold">
            Chiusura
            <input type="time" className={`${inputClass} mt-1.5`} value={h.end} onChange={(e) => set({ ...s, hours: { ...h, end: e.target.value } })} />
          </label>
          <label className="text-sm font-semibold">
            Fuso orario
            <select className={`${inputClass} mt-1.5`} value={h.timezone} onChange={(e) => set({ ...s, hours: { ...h, timezone: e.target.value } })}>
              {["Europe/Rome", "Europe/Zurich", "Europe/Paris", "Europe/Berlin", "Europe/London", "UTC"].map((z) => (
                <option key={z}>{z}</option>
              ))}
            </select>
          </label>
        </div>
        <div className="mt-3 max-w-xl">
          <Toggle
            on={h.nationalHolidays}
            onChange={(v) => set({ ...s, hours: { ...h, nationalHolidays: v } })}
            label="Escludi le festività nazionali italiane"
            hint="Capodanno, Epifania, Pasquetta, 25 aprile, 1 maggio, 2 giugno, Ferragosto, Ognissanti, Immacolata, Natale, Santo Stefano"
          />
        </div>
      </Section>
      <Section title="Obiettivi di risoluzione" hint="Tempo lavorativo massimo per risolvere un ticket, per priorità." i={1}>
        <div className="space-y-5">
          {prios.map((p) => {
            const v = s.sla[p.k];
            return (
              <div key={p.k}>
                <div className="mb-2 flex items-baseline justify-between">
                  <span className="text-sm font-bold" style={{ color: p.color }}>
                    {p.label}
                  </span>
                  <span className="tabular text-sm font-extrabold">
                    {formatMinutes(v)} <span className="font-semibold text-slate-400">· {(v / dayLen).toFixed(1)} giorni lavorativi</span>
                  </span>
                </div>
                <input
                  type="range"
                  min={30}
                  max={60 * 9 * 10}
                  step={30}
                  value={v}
                  onChange={(e) => set({ ...s, sla: { ...s.sla, [p.k]: Number(e.target.value) } })}
                  className="w-full"
                  style={{ accentColor: p.color }}
                />
              </div>
            );
          })}
        </div>
      </Section>
    </>
  );
}

function Experience({ s, set }: Edit) {
  const x = s.xla;
  const total = x.csat + x.ces + x.sentiment || 1;
  const weights = [
    { k: "csat", label: "Soddisfazione (CSAT)", color: "#12b76a" },
    { k: "ces", label: "Sforzo percepito (CES)", color: "#06aed4" },
    { k: "sentiment", label: "Tono dei messaggi", color: "#7a5af8" },
  ] as const;
  return (
    <>
      <Section title="Composizione dell'indice" hint="Peso di ciascun segnale nell'indice 0-100 dell'esperienza.">
        <div className="mb-5 flex h-4 overflow-hidden rounded-full">
          {weights.map((w) => (
            <div key={w.k} className="h-full transition-all duration-500" style={{ width: `${(x[w.k] / total) * 100}%`, background: w.color }} />
          ))}
        </div>
        <div className="space-y-4">
          {weights.map((w) => (
            <div key={w.k}>
              <div className="mb-1 flex justify-between text-sm">
                <span className="font-semibold">{w.label}</span>
                <span className="tabular font-extrabold">{Math.round((x[w.k] / total) * 100)}%</span>
              </div>
              <input
                type="range"
                min={0}
                max={1}
                step={0.05}
                value={x[w.k]}
                onChange={(e) => set({ ...s, xla: { ...x, [w.k]: Number(e.target.value) } })}
                className="w-full"
                style={{ accentColor: w.color }}
              />
            </div>
          ))}
        </div>
      </Section>
      <Section title="Soglie e penalità" i={1}>
        <div className="relative mb-6 h-3 rounded-full" style={{ background: `linear-gradient(90deg, var(--color-breach) ${x.warning}%, var(--color-risk) ${x.warning}% ${x.good}%, var(--color-ok) ${x.good}%)` }} />
        <div className="grid gap-4 sm:grid-cols-3">
          {(
            [
              ["warning", "Da migliorare da", 1, 99],
              ["good", "Buona da", 1, 100],
              ["reopenPenalty", "Penalità per riapertura (punti)", 0, 50],
            ] as const
          ).map(([k, label, min, max]) => (
            <label key={k} className="text-sm font-semibold">
              {label}
              <input type="number" min={min} max={max} className={`${inputClass} mt-1.5`} value={x[k]} onChange={(e) => set({ ...s, xla: { ...x, [k]: Number(e.target.value) } })} />
            </label>
          ))}
        </div>
      </Section>
    </>
  );
}

function Assistant({ s, set }: Edit) {
  const a = s.assistant;
  return (
    <>
      <Section title="Comportamento" hint="Valgono per tutti gli agenti dell'organizzazione.">
        <div className="max-w-2xl divide-y divide-line">
          <Toggle on={a.enabled} onChange={(v) => set({ ...s, assistant: { ...a, enabled: v } })} label="Assistente attivo" hint="Suggerisce categoria, priorità e bozza di risposta." />
          <Toggle on={a.suggestOnNew} onChange={(v) => set({ ...s, assistant: { ...a, suggestOnNew: v } })} label="Suggerisci in automatico sui ticket nuovi" hint="Quando un agente apre un ticket nuovo, il triage parte da solo." />
        </div>
        <div className="mt-4 grid gap-3 sm:grid-cols-2">
          {[
            ["Dati personali sempre mascherati", "Email, telefoni, IBAN e codici fiscali vengono oscurati prima di ogni richiesta al modello."],
            ["Decisione sempre all'agente", "Nessun suggerimento si applica senza conferma, come richiesto dall'AI Act."],
          ].map(([t, d]) => (
            <div key={t} className="flex gap-3 rounded-xl bg-emerald-50/70 p-3">
              <ShieldCheck size={18} className="mt-0.5 shrink-0 text-ok" />
              <div>
                <p className="text-sm font-semibold">{t}</p>
                <p className="text-xs text-slate-600">{d}</p>
              </div>
            </div>
          ))}
        </div>
      </Section>
      <AIProviders />
    </>
  );
}

const swatches = ["#3d5afe", "#7a5af8", "#ff2e7e", "#ff5b2e", "#f79009", "#12b76a", "#06aed4", "#f04438", "#8a92b2"];

function Categories() {
  const { categories, refreshMeta, toast } = useStore();
  const [edit, setEdit] = useState<(Partial<Category> & { name: string }) | null>(null);

  const save = async () => {
    if (!edit) return;
    try {
      await api.saveCategory({ name: edit.name, description: edit.description ?? "", color: edit.color ?? "#3d5afe", active: edit.active ?? true }, edit.id);
      toast(edit.id ? "Categoria aggiornata" : "Categoria creata");
      setEdit(null);
      void refreshMeta();
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };
  const remove = async (c: Category) => {
    try {
      await api.deleteCategory(c.id);
      toast("Categoria eliminata");
      void refreshMeta();
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };

  return (
    <Section title="Categorie" hint="Servono per smistare, assegnare e misurare i ticket.">
      <div className="mb-4 flex justify-end">
        <Button onClick={() => setEdit({ name: "", color: swatches[0], active: true })}>
          <Plus size={16} /> Nuova categoria
        </Button>
      </div>
      {edit && (
        <div className="mb-5 animate-rise space-y-4 rounded-2xl bg-canvas p-4 ring-1 ring-line">
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="text-sm font-semibold">
              Nome
              <input autoFocus className={`${inputClass} mt-1.5`} value={edit.name} onChange={(e) => setEdit({ ...edit, name: e.target.value })} />
            </label>
            <label className="text-sm font-semibold">
              Descrizione
              <input className={`${inputClass} mt-1.5`} value={edit.description ?? ""} onChange={(e) => setEdit({ ...edit, description: e.target.value })} />
            </label>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {swatches.map((c) => (
              <button
                key={c}
                type="button"
                aria-label={c}
                onClick={() => setEdit({ ...edit, color: c })}
                className={`h-8 w-8 rounded-full transition ${edit.color === c ? "scale-110 ring-2 ring-ink-950 ring-offset-2" : "hover:scale-110"}`}
                style={{ background: c }}
              />
            ))}
            <div className="ml-auto flex gap-2">
              <Button variant="ghost" onClick={() => setEdit(null)}>
                Annulla
              </Button>
              <Button onClick={save}>Salva</Button>
            </div>
          </div>
        </div>
      )}
      <ul className="grid gap-3 sm:grid-cols-2">
        {categories.map((c, i) => (
          <li key={c.id} className={`animate-rise flex items-center gap-3 rounded-2xl p-4 ring-1 ring-line ${c.active ? "bg-white" : "bg-canvas opacity-60"}`} style={stagger(i, 40)}>
            <span className="grid h-10 w-10 shrink-0 place-items-center rounded-xl text-sm font-extrabold text-white" style={{ background: c.color }}>
              {c.name[0]}
            </span>
            <div className="min-w-0 flex-1">
              <p className="truncate font-bold">{c.name}</p>
              <p className="truncate text-xs text-slate-500">
                {c.tickets} ticket{c.description ? ` · ${c.description}` : ""}
              </p>
            </div>
            <button
              className="rounded-lg px-2 py-1 text-[11px] font-bold text-slate-500 ring-1 ring-line hover:text-ink-900"
              onClick={async () => {
                try {
                  await api.saveCategory({ ...c, active: !c.active }, c.id);
                  void refreshMeta();
                } catch (e) {
                  toast((e as Error).message, "error");
                }
              }}
            >
              {c.active ? "Attiva" : "Spenta"}
            </button>
            <button className="rounded-lg p-1.5 text-slate-400 hover:bg-canvas hover:text-ink-900" aria-label="Modifica" onClick={() => setEdit(c)}>
              <Pencil size={15} />
            </button>
            <button className="rounded-lg p-1.5 text-slate-400 hover:bg-rose-50 hover:text-breach" aria-label="Elimina" onClick={() => remove(c)}>
              <Trash2 size={15} />
            </button>
          </li>
        ))}
      </ul>
    </Section>
  );
}

const roleLabel: Record<Role, string> = { admin: "Amministratore", agent: "Agente", requester: "Richiedente" };
const roleTone: Record<Role, string> = {
  admin: "bg-gradient-to-r from-volt-500 to-[#7a5af8] text-white",
  agent: "bg-flare-50 text-flare-700",
  requester: "bg-slate-100 text-slate-600",
};

function People() {
  const { people, refreshMeta, toast } = useStore();
  const [edit, setEdit] = useState<(Partial<Person> & { skillsText?: string }) | null>(null);
  const [invite, setInvite] = useState<{ name: string; link: string; delivery: string } | null>(null);
  const [forget, setForget] = useState<Person | null>(null);
  const [typed, setTyped] = useState("");

  const act = async (p: () => Promise<unknown>, ok: string) => {
    try {
      await p();
      toast(ok);
      void refreshMeta();
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };

  const sendInvite = async (p: Person) => {
    try {
      const r = await api.invitePerson(p.id);
      setInvite({ name: p.name, link: r.link, delivery: r.delivery });
      toast(`Invito per ${p.name}: ${r.delivery}`);
      void refreshMeta();
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };

  const save = async () => {
    if (!edit) return;
    try {
      await api.savePerson(
        {
          name: edit.name ?? "",
          email: edit.email ?? "",
          role: edit.role ?? "agent",
          team: edit.team ?? "",
          skills: (edit.skillsText ?? edit.skills?.join(", ") ?? "").split(",").map((x) => x.trim()).filter(Boolean),
          active: edit.active ?? true,
          manager: edit.manager ?? "",
          organization: edit.role === "requester" ? edit.organization ?? "" : "",
        },
        edit.id,
      );
      toast(edit.id ? "Persona aggiornata" : "Persona aggiunta");
      setEdit(null);
      void refreshMeta();
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };

  return (
    <Section title="Persone e ruoli" hint="Chi è in rubrica ed è attivo entra in Alveo con il suo ruolo: agenti e amministratori lavorano i ticket, i richiedenti li aprono dal portale. Disattivare una persona le toglie subito l'accesso.">
      {invite && (
        <div className="mb-4 rounded-2xl bg-volt-50 p-4 text-sm ring-1 ring-volt-100" role="status">
          <p className="font-bold">Invito per {invite.name}</p>
          <p className="mt-1 text-slate-600">Email {invite.delivery}. Il link vale 7 giorni; se serve puoi anche consegnarlo tu:</p>
          <div className="mt-2 flex gap-2">
            <input readOnly className={`${inputClass} font-mono text-xs`} value={invite.link} onFocus={(e) => e.target.select()} aria-label="Link di invito" />
            <Button variant="ghost" onClick={() => { void navigator.clipboard?.writeText(invite.link); toast("Link copiato"); }}>Copia</Button>
            <Button variant="ghost" onClick={() => setInvite(null)}>Chiudi</Button>
          </div>
        </div>
      )}
      {forget && (
        <form
          className="mb-4 animate-rise rounded-2xl bg-rose-50 p-4 text-sm ring-1 ring-rose-200"
          onSubmit={async (e) => {
            e.preventDefault();
            try {
              const r = await api.forgetPerson(forget.id);
              toast(`${forget.name} cancellata: ora è «${r.label}» in ${r.tickets} ticket e ${r.messages} messaggi`);
              setForget(null);
              setTyped("");
              void refreshMeta();
            } catch (err) {
              toast((err as Error).message, "error");
            }
          }}
        >
          <p className="font-bold text-rose-900">Cancellare {forget.name} (diritto all'oblio)?</p>
          <p className="mt-1 text-rose-800">
            La persona esce dalla rubrica e perde l'accesso. Nome ed email diventano un'etichetta anonima in ticket, messaggi, tempo, approvazioni ed email; i ticket
            restano per le statistiche. Non si può annullare: scarica prima i dati se servono.
          </p>
          <div className="mt-3 flex flex-wrap gap-2">
            <input value={typed} onChange={(e) => setTyped(e.target.value)} placeholder={`Scrivi ${forget.name} per confermare`} aria-label="Conferma il nome" className={`${inputClass} max-w-xs`} />
            <Button type="submit" disabled={typed.trim() !== forget.name} className="!bg-none !bg-breach">
              Cancella definitivamente
            </Button>
            <Button type="button" variant="ghost" onClick={() => setForget(null)}>
              Annulla
            </Button>
          </div>
        </form>
      )}
      <div className="mb-4 flex justify-end">
        <Button onClick={() => setEdit({ role: "agent", active: true })}>
          <Plus size={16} /> Aggiungi persona
        </Button>
      </div>
      {edit && (
        <div className="mb-5 grid animate-rise gap-3 rounded-2xl bg-canvas p-4 ring-1 ring-line sm:grid-cols-2">
          {(
            [
              ["name", "Nome e cognome"],
              ["email", "Email"],
              ["team", "Team"],
            ] as const
          ).map(([k, l]) => (
            <label key={k} className="text-sm font-semibold">
              {l}
              <input className={`${inputClass} mt-1.5`} value={(edit[k] as string) ?? ""} onChange={(e) => setEdit({ ...edit, [k]: e.target.value })} />
            </label>
          ))}
          <label className="text-sm font-semibold">
            Ruolo
            <select className={`${inputClass} mt-1.5`} value={edit.role} onChange={(e) => setEdit({ ...edit, role: e.target.value as Role })}>
              <option value="admin">Amministratore</option>
              <option value="agent">Agente</option>
              <option value="requester">Richiedente</option>
            </select>
          </label>
          <label className="text-sm font-semibold">
            Responsabile
            <select className={`${inputClass} mt-1.5`} value={edit.manager ?? ""} onChange={(e) => setEdit({ ...edit, manager: e.target.value })}>
              <option value="">— nessuno: approva il primo amministratore</option>
              {people
                .filter((p) => p.active && p.id !== edit.id)
                .map((p) => (
                  <option key={p.id} value={p.name}>
                    {p.name}
                    {p.team ? ` · ${p.team}` : ""}
                  </option>
                ))}
            </select>
            <span className="mt-1 block text-xs font-normal text-slate-400">Approva le richieste di questa persona nei processi.</span>
          </label>
          {edit.role === "requester" && (
            <div className="sm:col-span-2">
              <OrganizationSelect value={edit.organization ?? ""} onChange={(v) => setEdit({ ...edit, organization: v })} />
            </div>
          )}
          <div className="sm:col-span-2">
            <Toggle on={edit.active ?? true} onChange={(v) => setEdit({ ...edit, active: v })} label="Account attivo" hint="Una persona attiva entra in Alveo con il suo ruolo; disattivarla le toglie l'accesso e la toglie dagli assegnatari." />
          </div>
          <label className="text-sm font-semibold sm:col-span-2">
            Competenze (separate da virgola)
            <input
              className={`${inputClass} mt-1.5`}
              value={edit.skillsText ?? edit.skills?.join(", ") ?? ""}
              onChange={(e) => setEdit({ ...edit, skillsText: e.target.value })}
            />
          </label>
          <div className="flex justify-end gap-2 sm:col-span-2">
            <Button variant="ghost" onClick={() => setEdit(null)}>
              Annulla
            </Button>
            <Button onClick={save}>Salva</Button>
          </div>
        </div>
      )}
      <div className="-mx-6 overflow-x-auto">
        <table className="w-full min-w-[640px] text-sm">
          <thead>
            <tr className="text-left text-[11px] font-bold uppercase tracking-wider text-slate-400">
              <th className="px-6 py-2">Persona</th>
              <th className="py-2">Ruolo</th>
              <th className="py-2">Team e competenze</th>
              <th className="py-2">Accesso</th>
              <th className="py-2 text-right">Aperti</th>
              <th className="px-6 py-2" />
            </tr>
          </thead>
          <tbody className="divide-y divide-line/70">
            {people.map((p, i) => (
              <tr key={p.id} className={`animate-rise ${p.active ? "" : "opacity-50"}`} style={stagger(i, 40)}>
                <td className="px-6 py-3">
                  <div className="flex items-center gap-3">
                    <Avatar name={p.name} size={34} />
                    <div>
                      <p className="font-bold">{p.name}</p>
                      <p className="text-xs text-slate-500">{p.email}</p>
                    </div>
                  </div>
                </td>
                <td className="py-3">
                  <span className={`rounded-full px-2.5 py-1 text-[11px] font-bold ${roleTone[p.role]}`}>{roleLabel[p.role]}</span>
                </td>
                <td className="py-3">
                  <p className="font-medium">{p.role === "requester" ? p.organization || "–" : p.team || "–"}</p>
                  <div className="mt-1 flex flex-wrap gap-1">
                    {p.skills.map((s) => (
                      <span key={s} className="rounded-md bg-canvas px-1.5 py-0.5 text-[10px] font-semibold text-slate-600">
                        {s}
                      </span>
                    ))}
                  </div>
                </td>
                <td className="py-3">
                  <AccessBadge p={p} onInvite={() => void sendInvite(p)} />
                </td>
                <td className="tabular py-3 text-right font-bold">{p.role === "requester" ? "–" : p.open}</td>
                <td className="whitespace-nowrap px-6 py-3 text-right">
                  {p.twoFactor && (
                    <button
                      className="rounded-lg p-1.5 text-slate-400 hover:bg-canvas hover:text-ink-900"
                      aria-label={`Azzera la verifica in due passaggi di ${p.name}`}
                      title="Azzera la verifica in due passaggi (telefono perso)"
                      onClick={() => void act(() => api.resetTwoFactor(p.id), `Verifica in due passaggi azzerata per ${p.name}`)}
                    >
                      <KeyRound size={15} />
                    </button>
                  )}
                  <button
                    className="rounded-lg p-1.5 text-slate-400 hover:bg-canvas hover:text-ink-900"
                    aria-label={`Scarica i dati di ${p.name}`}
                    title="Scarica i dati della persona (accesso e portabilità)"
                    onClick={() => void act(() => api.exportPerson(p.id), `Dati di ${p.name} scaricati`)}
                  >
                    <Download size={15} />
                  </button>
                  <button className="rounded-lg p-1.5 text-slate-400 hover:bg-canvas hover:text-ink-900" aria-label="Modifica" onClick={() => setEdit(p)}>
                    <Pencil size={15} />
                  </button>
                  <button
                    className="rounded-lg p-1.5 text-slate-400 hover:bg-rose-50 hover:text-breach"
                    aria-label={`Cancella ${p.name}`}
                    title="Cancella la persona (diritto all'oblio)"
                    onClick={() => {
                      setForget(p);
                      setTyped("");
                    }}
                  >
                    <UserX size={15} />
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Section>
  );
}

function AccessBadge({ p, onInvite }: { p: Person; onInvite: () => void }) {
  if (!p.active || p.access === "none") return <span className="text-xs text-slate-400">Nessun accesso</span>;
  return (
    <div className="flex flex-col items-start gap-1">
      {p.access === "active" ? (
        <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-bold text-emerald-700">
          Attivo{p.lastLoginAt ? ` · ${timeAgo(p.lastLoginAt)}` : ""}
          {p.twoFactor ? " · 2 passaggi" : ""}
        </span>
      ) : (
        <span className="rounded-full bg-amber-50 px-2 py-0.5 text-[11px] font-bold text-amber-700">Da invitare</span>
      )}
      <button className="text-[11px] font-semibold text-volt-600 hover:underline" onClick={onInvite}>
        {p.access === "active" ? "Reinvia link password" : "Invia invito"}
      </button>
    </div>
  );
}

const actionLabel: Record<string, string> = {
  "ticket.created": "ha aperto un ticket",
  "ticket.updated": "ha aggiornato un ticket",
  "ai.decision": "ha deciso su un suggerimento AI",
  "xla.measured": "ha risposto al questionario",
  "sla.breached": "ha rilevato uno SLA scaduto",
  "sla.at_risk": "ha segnalato uno SLA a rischio",
  "approval.approved": "ha approvato una richiesta",
  "approval.rejected": "ha respinto una richiesta",
  "ticket.commented": "ha scritto su un ticket",
  "automation.saved": "ha salvato un workflow",
  "automation.deleted": "ha eliminato un workflow",
  "process.saved": "ha salvato un processo",
  "settings.updated": "ha modificato la configurazione",
  "category.saved": "ha salvato una categoria",
  "category.deleted": "ha eliminato una categoria",
  "person.saved": "ha salvato una persona",
  "person.exported": "ha scaricato i dati di una persona",
  "person.forgotten": "ha cancellato una persona (oblio)",
  "retention.applied": "ha eliminato i dati scaduti",
  "ticket.time_added": "ha registrato del tempo",
  "ticket.time_removed": "ha tolto del tempo registrato",
  "webhook.saved": "ha salvato un webhook",
  "webhook.deleted": "ha eliminato un webhook",
  "webhook.secret_renewed": "ha rinnovato il segreto di un webhook",
  "api_token.created": "ha creato un token API",
  "api_token.revoked": "ha revocato un token API",
  "auth.2fa_enabled": "ha attivato la verifica in due passaggi",
  "auth.2fa_disabled": "ha disattivato la verifica in due passaggi",
  "auth.2fa_reset": "ha azzerato la verifica in due passaggi",
  "checklist.saved": "ha salvato un modello di checklist",
  "checklist.deleted": "ha eliminato un modello di checklist",
  "custom_field.saved": "ha salvato un campo personalizzato",
  "custom_field.deleted": "ha eliminato un campo personalizzato",
  "sla_plan.saved": "ha salvato un piano SLA",
  "sla_plan.deleted": "ha eliminato un piano SLA",
};

function Audit() {
  const [items, setItems] = useState<AuditEvent[] | null>(null);
  useEffect(() => {
    api.audit().then(setItems);
  }, []);
  return (
    <Section title="Registro attività" hint="Append-only e concatenato con hash SHA-256: ogni voce dipende dalla precedente, quindi una modifica si nota.">
      {!items ? (
        <div className="ai-shimmer h-60 rounded-xl" />
      ) : (
        <ol className="space-y-1">
          {items.map((e, i) => (
            <li key={e.id} className="animate-rise flex items-start gap-3 rounded-xl p-2.5 hover:bg-canvas" style={stagger(Math.min(i, 15), 30)}>
              <Avatar name={e.actor === "system" ? "Sistema" : e.actor === "requester" ? "Richiedente" : e.actor} size={30} />
              <div className="min-w-0 flex-1">
                <p className="text-sm">
                  <span className="font-bold">{e.actor === "system" ? "Sistema" : e.actor === "requester" ? "Richiedente" : e.actor}</span>{" "}
                  <span className="text-slate-600">{actionLabel[e.action] ?? e.action}</span>
                </p>
                <p className="truncate text-xs text-slate-500">
                  {formatDate(e.at)} · <span className="tabular">{e.hash.slice(0, 16)}…</span>
                </p>
              </div>
            </li>
          ))}
        </ol>
      )}
    </Section>
  );
}
