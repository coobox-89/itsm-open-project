import { useEffect, useState, type ReactNode } from "react";
import { AlarmClock, ArrowRight, CircleHelp, Flame, HeartHandshake, Inbox, PackagePlus, Sparkles, Wrench } from "lucide-react";
import { api, type SLAState, type Stats, type Ticket } from "./api";
import { go } from "./nav";
import { isOpen, useStore } from "./store";
import { Avatar, Card, CountUp, PriorityPill, SLABar, slaColor, slaLabel, stagger, useMounted } from "./ui";

function greeting() {
  const h = Number(new Intl.DateTimeFormat("it-IT", { hour: "numeric", hour12: false, timeZone: "Europe/Rome" }).format(new Date()));
  return h < 13 ? "Buongiorno" : h < 18 ? "Buon pomeriggio" : "Buonasera";
}

export function Dashboard() {
  const { tickets, session, categories, people } = useStore();
  const mounted = useMounted(80);
  const [stats, setStats] = useState<Stats | null>(null);
  // The overview is computed by the server over every ticket; it follows
  // the list refresh of the store.
  useEffect(() => {
    api.stats().then(setStats).catch(() => undefined);
  }, [tickets]);
  if (session?.user.role === "requester") return <RequesterHome />;
  if (!stats) return <Skeleton />;

  const urgent = stats.urgent;
  const compliance = stats.compliance ?? 100;
  const xlaAvg = stats.xla ?? 0;
  const attention = stats.atRisk + stats.breached;
  const byState: { s: SLAState; n: number }[] = [
    { s: "ok", n: stats.ok },
    { s: "at_risk", n: stats.atRisk },
    { s: "breached", n: stats.breached },
    { s: "paused", n: stats.paused },
  ];
  const color = (name: string) => categories.find((c) => c.name === name)?.color ?? "#8a92b2";
  const byCat = stats.byCategory.map((x) => ({ name: x.name, n: x.count, color: color(x.name) }));
  const maxCat = Math.max(1, ...byCat.map((x) => x.n));

  const agents = people
    .filter((p) => p.role !== "requester" && p.active)
    .map((p) => ({ ...p, open: stats.byAssignee.find((x) => x.name === p.name)?.count ?? 0 }))
    .sort((a, b) => b.open - a.open || a.name.localeCompare(b.name));
  const maxLoad = Math.max(1, ...agents.map((a) => a.open));
  const firstNew = tickets?.find((t) => t.status === "new");

  const first = session?.user.name.split(" ")[0] ?? "";

  return (
    <div className="space-y-6">
      {/* Hero */}
      <section className="relative overflow-hidden rounded-3xl bg-ink-950 px-6 py-7 text-white sm:px-8 sm:py-9">
        <div className="pointer-events-none absolute -right-10 -top-24 h-72 w-72 animate-float rounded-full bg-flare-500/40 blur-3xl" />
        <div className="pointer-events-none absolute -bottom-28 right-48 h-72 w-72 animate-float rounded-full bg-volt-500/40 blur-3xl [animation-delay:-3s]" />
        <div className="pointer-events-none absolute -bottom-20 left-1/3 h-48 w-48 animate-float rounded-full bg-[#ff2e7e]/25 blur-3xl [animation-delay:-1.5s]" />
        <div className="relative flex flex-col gap-6 md:flex-row md:items-end md:justify-between">
          <div>
            <p className="text-sm font-semibold text-ink-300">
              {greeting()}, {first}
            </p>
            <h1 className="mt-1 max-w-xl text-3xl font-extrabold leading-tight tracking-tight [text-wrap:balance] sm:text-4xl">
              {attention > 0 ? (
                <>
                  Hai <span className="text-gradient">{attention} ticket</span> {attention === 1 ? "che chiede" : "che chiedono"} attenzione adesso.
                </>
              ) : (
                <>Tutto sotto controllo: nessuno SLA a rischio.</>
              )}
            </h1>
            <p className="mt-2 text-sm text-ink-300">
              {stats.open} aperti · {stats.done} risolti · SLA e XLA calcolati in tempo reale sull'orario lavorativo
            </p>
          </div>
          <div className="flex gap-2">
            <button
              onClick={() => go("/ticket?f=attention")}
              className="inline-flex items-center gap-2 rounded-xl bg-white px-4 py-2.5 text-sm font-bold text-ink-950 transition hover:-translate-y-px hover:shadow-[0_10px_30px_-10px_rgb(255_255_255/0.6)]"
            >
              Gestisci ora <ArrowRight size={16} />
            </button>
          </div>
        </div>
      </section>

      {/* KPI */}
      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <Kpi i={0} icon={Inbox} label="Ticket aperti" value={stats.open} tone="from-volt-500 to-[#7a5af8]" onClick={() => go("/ticket?f=open")} />
        <Kpi i={1} icon={AlarmClock} label="SLA a rischio" value={stats.atRisk} tone="from-[#f79009] to-flare-500" onClick={() => go("/ticket?f=at_risk")} />
        <Kpi i={2} icon={Flame} label="SLA scaduti" value={stats.breached} tone="from-flare-500 to-breach" pulse={stats.breached > 0} onClick={() => go("/ticket?f=breached")} />
        <Kpi i={3} icon={HeartHandshake} label="Esperienza media (XLA)" value={xlaAvg} decimals={0} suffix="/100" tone="from-[#12b76a] to-[#06aed4]" />
      </div>

      <div className="grid gap-6 xl:grid-cols-[1.6fr_1fr]">
        {/* Urgent */}
        <Card className="animate-rise p-5" style={stagger(4, 60)}>
          <div className="mb-4 flex items-center justify-between">
            <div>
              <h2 className="text-base font-bold">Da gestire adesso</h2>
              <p className="text-xs text-slate-500">Ordinati per consumo dello SLA</p>
            </div>
            <a href="#/ticket" className="text-xs font-semibold text-volt-600 hover:underline">
              Tutti i ticket
            </a>
          </div>
          <ul className="space-y-2">
            {urgent.map((t, i) => (
              <UrgentRow key={t.id} t={t} i={i} />
            ))}
            {urgent.length === 0 && <li className="py-6 text-center text-sm text-slate-500">Nessun ticket aperto.</li>}
          </ul>
        </Card>

        {/* SLA donut */}
        <Card className="animate-rise p-5" style={stagger(5, 60)}>
          <h2 className="text-base font-bold">Salute degli SLA</h2>
          <p className="text-xs text-slate-500">Ticket aperti per stato</p>
          <div className="mt-4 flex items-center gap-6">
            <Donut parts={byState.map((x) => ({ value: x.n, color: slaColor[x.s] }))} mounted={mounted}>
              <p className="text-3xl font-extrabold">
                <CountUp value={compliance} />%
              </p>
              <p className="text-[11px] font-semibold text-slate-500">rispettati</p>
            </Donut>
            <ul className="flex-1 space-y-2.5 text-sm">
              {byState.map((x) => (
                <li key={x.s} className="flex items-center gap-2">
                  <span className="h-2.5 w-2.5 rounded-full" style={{ background: slaColor[x.s] }} />
                  <span className="flex-1 text-slate-600">{slaLabel[x.s]}</span>
                  <span className="tabular font-bold">{x.n}</span>
                </li>
              ))}
            </ul>
          </div>
        </Card>
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <Card className="animate-rise p-5" style={stagger(6, 60)}>
          <h2 className="text-base font-bold">Carico per categoria</h2>
          <p className="mb-4 text-xs text-slate-500">Ticket aperti</p>
          <ul className="space-y-1">
            {byCat.map((x) => (
              <li key={x.name}>
                <a href={`#/ticket?f=q:${encodeURIComponent(x.name)}`} className="-mx-2 block rounded-xl p-2 transition hover:bg-canvas">
                <div className="mb-1 flex justify-between text-sm">
                  <span className="font-medium">{x.name}</span>
                  <span className="tabular font-bold">{x.n}</span>
                </div>
                <div className="h-2.5 overflow-hidden rounded-full bg-slate-100">
                  <div
                    className="h-full rounded-full transition-[width] duration-1000 ease-out"
                    style={{ width: mounted ? `${(x.n / maxCat) * 100}%` : "0%", background: `linear-gradient(90deg, ${x.color}aa, ${x.color})` }}
                  />
                </div>
                </a>
              </li>
            ))}
            {byCat.length === 0 && <li className="text-sm text-slate-500">Nessun ticket aperto.</li>}
          </ul>
        </Card>

        <Card className="animate-rise p-5" style={stagger(7, 60)}>
          <h2 className="text-base font-bold">Squadra</h2>
          <p className="mb-4 text-xs text-slate-500">Ticket aperti assegnati</p>
          <ul className="space-y-1">
            {agents.map((a) => (
              <li key={a.id}>
                <a href={`#/ticket?f=q:${encodeURIComponent(a.name)}`} className="-mx-2 flex items-center gap-3 rounded-xl p-2 transition hover:bg-canvas">
                <Avatar name={a.name} size={34} />
                <div className="min-w-0 flex-1">
                  <div className="flex items-baseline justify-between gap-2 text-sm">
                    <span className="truncate font-semibold">
                      {a.name} <span className="text-xs font-normal text-slate-500">· {a.team}</span>
                    </span>
                    <span className="tabular font-bold">{a.open}</span>
                  </div>
                  <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-slate-100">
                    <div
                      className="h-full rounded-full bg-gradient-to-r from-volt-400 to-[#7a5af8] transition-[width] duration-1000 ease-out"
                      style={{ width: mounted ? `${(a.open / maxLoad) * 100}%` : "0%" }}
                    />
                  </div>
                </div>
                </a>
              </li>
            ))}
          </ul>
        </Card>
      </div>

      <Card className="animate-rise overflow-hidden" style={stagger(8, 60)}>
        <div className="flex flex-col gap-4 bg-gradient-to-r from-volt-50 via-white to-flare-50 p-5 sm:flex-row sm:items-center">
          <span className="grid h-12 w-12 shrink-0 place-items-center rounded-2xl bg-gradient-to-br from-volt-500 to-[#7a5af8] text-white shadow-lg">
            <Sparkles size={22} />
          </span>
          <div className="flex-1">
            <h2 className="text-base font-bold">L'assistente smista i ticket nuovi</h2>
            <p className="text-sm text-slate-600">
              Categoria, priorità e bozza di risposta in un clic, con i dati personali mascherati e la decisione finale sempre all'agente.
            </p>
          </div>
          {firstNew && (
            <button
              onClick={() => go(`/ticket/${firstNew.id}`)}
              className="inline-flex items-center gap-2 rounded-xl bg-ink-950 px-4 py-2.5 text-sm font-bold text-white transition hover:-translate-y-px"
            >
              Provalo su un ticket nuovo <ArrowRight size={16} />
            </button>
          )}
        </div>
      </Card>
    </div>
  );
}

function Kpi({
  i,
  icon: Icon,
  label,
  value,
  tone,
  decimals = 0,
  suffix,
  pulse,
  onClick,
}: {
  i: number;
  icon: typeof Inbox;
  label: string;
  value: number;
  tone: string;
  decimals?: number;
  suffix?: string;
  pulse?: boolean;
  onClick?: () => void;
}) {
  return (
    <button
      onClick={onClick}
      disabled={!onClick}
      className="group animate-rise rounded-2xl bg-white p-4 text-left ring-1 ring-line transition duration-300 enabled:hover:-translate-y-1 enabled:hover:shadow-[0_18px_40px_-20px_rgb(14_19_36/0.35)] sm:p-5"
      style={stagger(i, 70)}
    >
      <div className="flex items-start justify-between">
        <span className={`grid h-10 w-10 place-items-center rounded-xl bg-gradient-to-br text-white shadow-md ${tone} ${pulse ? "animate-pulse-ring" : ""}`}>
          <Icon size={19} />
        </span>
        {onClick && <ArrowRight size={16} className="text-slate-300 transition group-hover:translate-x-0.5 group-hover:text-slate-500" />}
      </div>
      <p className="mt-4 text-3xl font-extrabold tracking-tight sm:text-4xl">
        <CountUp value={value} decimals={decimals} />
        {suffix && <span className="text-base font-bold text-slate-400">{suffix}</span>}
      </p>
      <p className="mt-0.5 text-xs font-semibold text-slate-500">{label}</p>
    </button>
  );
}

function UrgentRow({ t, i }: { t: Ticket; i: number }) {
  return (
    <li className="animate-rise" style={stagger(i + 5, 60)}>
      <a
        href={`#/ticket/${t.id}`}
        className="group flex flex-col gap-3 rounded-xl p-3 ring-1 ring-transparent transition hover:bg-canvas hover:ring-line sm:flex-row sm:items-center"
      >
        <div className="flex min-w-0 flex-1 items-center gap-3">
          <span className="h-10 w-1 shrink-0 rounded-full" style={{ background: slaColor[t.sla.state] }} />
          <div className="min-w-0">
            <div className="flex items-center gap-2 text-[11px] text-slate-500">
              <span className="tabular font-semibold">{t.key}</span>
              <PriorityPill p={t.priority} />
              <span className="truncate">{t.category}</span>
            </div>
            <p className="truncate text-sm font-semibold group-hover:text-volt-600">{t.title}</p>
          </div>
        </div>
        <div className="flex items-center gap-3 pl-4 sm:pl-0">
          {t.assignee ? <Avatar name={t.assignee} size={26} /> : <span className="text-[11px] font-semibold text-flare-600">Da assegnare</span>}
          <SLABar sla={t.sla} compact />
        </div>
      </a>
    </li>
  );
}

function Donut({ parts, mounted, children }: { parts: { value: number; color: string }[]; mounted: boolean; children: ReactNode }) {
  const total = parts.reduce((a, p) => a + p.value, 0) || 1;
  const size = 150;
  const stroke = 16;
  const r = (size - stroke) / 2;
  const c = 2 * Math.PI * r;
  let acc = 0;
  return (
    <div className="relative shrink-0" style={{ width: size, height: size }}>
      <svg width={size} height={size} className="-rotate-90">
        <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke="#eef0f6" strokeWidth={stroke} />
        {parts.map((p, i) => {
          const len = (p.value / total) * c;
          const off = acc;
          acc += len;
          return (
            <circle
              key={i}
              cx={size / 2}
              cy={size / 2}
              r={r}
              fill="none"
              stroke={p.color}
              strokeWidth={stroke}
              strokeDasharray={`${mounted ? Math.max(0, len - 3) : 0} ${c}`}
              strokeDashoffset={-off}
              strokeLinecap="round"
              style={{ transition: `stroke-dasharray 1s cubic-bezier(.2,.8,.2,1) ${i * 120}ms` }}
            />
          );
        })}
      </svg>
      <div className="absolute inset-0 grid place-items-center text-center">
        <div>{children}</div>
      </div>
    </div>
  );
}

/** The home of a requester: open a ticket in one click and follow your own. */
function RequesterHome() {
  const { tickets, session, workflows } = useStore();
  const first = session?.user.name.split(" ")[0] ?? "";
  if (!tickets) return <Skeleton />;
  const open = tickets.filter(isOpen);
  const done = tickets.filter((t) => !isOpen(t));
  const label = (t: Ticket) => workflows?.items.find((w) => w.type === t.type)?.stages.find((s) => s.key === t.stage)?.label ?? t.stage;
  const toSurvey = done.filter((t) => t.status === "resolved" && !t.survey);
  return (
    <div className="space-y-6">
      <section className="relative overflow-hidden rounded-3xl bg-ink-950 px-6 py-7 text-white sm:px-8 sm:py-9">
        <div className="pointer-events-none absolute -right-10 -top-24 h-72 w-72 animate-float rounded-full bg-flare-500/40 blur-3xl" />
        <div className="pointer-events-none absolute -bottom-28 right-48 h-72 w-72 animate-float rounded-full bg-volt-500/40 blur-3xl [animation-delay:-3s]" />
        <div className="relative">
          <p className="text-sm font-semibold text-ink-300">
            {greeting()}, {first}
          </p>
          <h1 className="mt-1 max-w-xl text-3xl font-extrabold leading-tight tracking-tight [text-wrap:balance] sm:text-4xl">Come possiamo aiutarti?</h1>
          <p className="mt-2 text-sm text-ink-300">
            {open.length === 0 ? "Non hai richieste aperte." : `${open.length} ${open.length === 1 ? "richiesta aperta" : "richieste aperte"}: ti scriviamo a ogni aggiornamento.`}
          </p>
        </div>
      </section>

      <div className="grid gap-4 sm:grid-cols-2">
        <a href="#/nuovo?type=incident" className="group animate-rise rounded-2xl bg-white p-5 ring-1 ring-line transition hover:-translate-y-1 hover:shadow-[0_18px_40px_-20px_rgb(14_19_36/0.35)]">
          <span className="grid h-11 w-11 place-items-center rounded-xl bg-gradient-to-br from-flare-500 to-[#ff2e7e] text-white shadow-md">
            <Wrench size={20} />
          </span>
          <p className="mt-4 text-lg font-extrabold">Segnala un problema</p>
          <p className="text-sm text-slate-500">Qualcosa non funziona: PC, rete, posta, applicazioni.</p>
        </a>
        <a href="#/nuovo?type=request" className="group animate-rise rounded-2xl bg-white p-5 ring-1 ring-line transition hover:-translate-y-1 hover:shadow-[0_18px_40px_-20px_rgb(14_19_36/0.35)]" style={stagger(1, 70)}>
          <span className="grid h-11 w-11 place-items-center rounded-xl bg-gradient-to-br from-volt-500 to-[#7a5af8] text-white shadow-md">
            <PackagePlus size={20} />
          </span>
          <p className="mt-4 text-lg font-extrabold">Richiedi qualcosa</p>
          <p className="text-sm text-slate-500">Un nuovo dispositivo, un accesso, un software.</p>
        </a>
      </div>

      {toSurvey.length > 0 && (
        <Card className="animate-rise p-5">
          <h2 className="text-base font-bold">Com'è andata?</h2>
          <p className="mb-3 text-xs text-slate-500">Un minuto per dirci se siamo stati d'aiuto.</p>
          <ul className="space-y-1">
            {toSurvey.slice(0, 3).map((t) => (
              <li key={t.id}>
                <a href={`#/ticket/${t.id}`} className="-mx-2 flex items-center gap-3 rounded-xl p-2 text-sm hover:bg-canvas">
                  <HeartHandshake size={16} className="text-emerald-500" />
                  <span className="tabular font-semibold text-slate-500">{t.key}</span>
                  <span className="truncate font-semibold">{t.title}</span>
                </a>
              </li>
            ))}
          </ul>
        </Card>
      )}

      <Card className="animate-rise p-5">
        <div className="mb-3 flex items-center justify-between">
          <div>
            <h2 className="text-base font-bold">Le tue richieste</h2>
            <p className="text-xs text-slate-500">Aperte e risolte di recente</p>
          </div>
          <a href="#/ticket?f=all" className="text-xs font-semibold text-volt-600 hover:underline">
            Vedi tutte
          </a>
        </div>
        <ul className="divide-y divide-line/70">
          {[...open, ...done].slice(0, 8).map((t) => (
            <li key={t.id}>
              <a href={`#/ticket/${t.id}`} className="-mx-2 flex flex-col gap-1 rounded-xl p-2 transition hover:bg-canvas sm:flex-row sm:items-center sm:gap-3">
                <span className="tabular w-20 shrink-0 text-xs font-semibold text-slate-500">{t.key}</span>
                <span className="min-w-0 flex-1 truncate text-sm font-semibold">{t.title}</span>
                <span className={`w-fit rounded-full px-2 py-0.5 text-[11px] font-bold ${isOpen(t) ? "bg-volt-50 text-volt-700" : "bg-emerald-50 text-emerald-700"}`}>{label(t)}</span>
                <span className="text-xs text-slate-400">{t.assignee ? `con ${t.assignee}` : "in arrivo al service desk"}</span>
              </a>
            </li>
          ))}
          {tickets.length === 0 && (
            <li className="flex items-center gap-2 py-6 text-sm text-slate-500">
              <CircleHelp size={16} /> Non hai ancora aperto richieste.
            </li>
          )}
        </ul>
      </Card>
    </div>
  );
}

function Skeleton() {
  return (
    <div className="space-y-6">
      <div className="ai-shimmer h-44 rounded-3xl" />
      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <div key={i} className="ai-shimmer h-32 rounded-2xl" />
        ))}
      </div>
    </div>
  );
}

