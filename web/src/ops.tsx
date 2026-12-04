import { useEffect, useState, type FormEvent } from "react";
import { Clock, Copy, Download, KeyRound, Loader2, Plus, ShieldCheck, ShieldOff, Trash2 } from "lucide-react";
import { api, auth, formatWork, type ReportBy, type ReportRow, type TimeEntry, type TimeRow } from "./api";
import { useStore } from "./store";
import { Button, Card, inputClass, stagger } from "./ui";

// The time worked on a ticket, the time report, and the account security page.

const today = () => new Date().toISOString().slice(0, 10);
const monthStart = () => today().slice(0, 8) + "01";

/** Reads "1h30", "1:30", "90", "1,5h" or "45m" as minutes; 0 when unreadable. */
export function parseWork(s: string): number {
  const v = s.trim().toLowerCase().replace(",", ".");
  let m = /^(\d+):(\d{1,2})$/.exec(v);
  if (m) return Number(m[1]) * 60 + Number(m[2]);
  m = /^(\d+)\s*h\s*(?:(\d+)\s*(?:m|min)?)?$/.exec(v);
  if (m) return Number(m[1]) * 60 + Number(m[2] ?? 0);
  m = /^(\d+(?:\.\d+)?)\s*h$/.exec(v);
  if (m) return Math.round(Number(m[1]) * 60);
  m = /^(\d+)\s*(?:m|min)?$/.exec(v);
  if (m) return Number(m[1]);
  return 0;
}

/** The time worked on a ticket, in the sidebar of the detail. */
export function TimeCard({ ticketId, onChange }: { ticketId: string; onChange?: (total: number) => void }) {
  const { toast, session } = useStore();
  const [list, setList] = useState<TimeEntry[] | null>(null);
  const [total, setTotal] = useState(0);
  const [open, setOpen] = useState(false);
  const [form, setForm] = useState({ work: "", note: "", billable: true, workDate: today() });
  const [busy, setBusy] = useState(false);

  const load = () =>
    api
      .timeEntries(ticketId)
      .then((r) => {
        setList(r.items);
        setTotal(r.total);
        onChange?.(r.total);
      })
      .catch(() => setList([]));
  useEffect(() => {
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ticketId]);

  const add = async (e: FormEvent) => {
    e.preventDefault();
    const minutes = parseWork(form.work);
    if (minutes < 1) {
      toast("Scrivi il tempo, per esempio 45m, 1h30 o 2h", "error");
      return;
    }
    setBusy(true);
    try {
      await api.addTime(ticketId, { minutes, billable: form.billable, workDate: form.workDate, note: form.note });
      toast(`${formatWork(minutes)} registrati`);
      setForm({ work: "", note: "", billable: form.billable, workDate: today() });
      setOpen(false);
      await load();
    } catch (err) {
      toast((err as Error).message, "error");
    } finally {
      setBusy(false);
    }
  };

  const remove = async (id: string) => {
    try {
      await api.deleteTime(id);
      await load();
    } catch (err) {
      toast((err as Error).message, "error");
    }
  };

  const me = session?.user.name;
  const admin = session?.user.role === "admin";
  return (
    <Card className="p-5">
      <div className="flex items-center justify-between">
        <p className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-400">
          <Clock size={13} /> Tempo lavorato
        </p>
        <span className="tabular text-sm font-bold text-ink-900" aria-label="Tempo totale">
          {formatWork(total)}
        </span>
      </div>
      {list && list.length > 0 && (
        <ul className="mt-3 space-y-1.5" aria-label="Tempo registrato">
          {list.slice(0, 6).map((e) => (
            <li key={e.id} className="group flex items-start gap-2 rounded-xl bg-canvas px-2.5 py-2 text-xs">
              <span className="tabular shrink-0 font-bold text-ink-900">{formatWork(e.minutes)}</span>
              <span className="min-w-0 flex-1 text-slate-600">
                {e.person} · {new Date(e.workDate).toLocaleDateString("it-IT", { day: "numeric", month: "short" })}
                {!e.billable && <span className="ml-1 rounded bg-white px-1 text-[10px] font-semibold text-slate-400 ring-1 ring-line">non fatturabile</span>}
                {e.note && <span className="block truncate text-slate-400">{e.note}</span>}
              </span>
              {(admin || e.person === me) && (
                <button onClick={() => void remove(e.id)} className="rounded p-0.5 text-slate-300 opacity-0 transition hover:text-breach group-hover:opacity-100 focus:opacity-100" aria-label="Elimina la registrazione">
                  <Trash2 size={13} />
                </button>
              )}
            </li>
          ))}
          {list.length > 6 && <li className="px-1 text-[11px] text-slate-400">e altre {list.length - 6} registrazioni</li>}
        </ul>
      )}
      {open ? (
        <form onSubmit={add} className="mt-3 grid animate-rise gap-2">
          <div className="flex gap-2">
            <input autoFocus value={form.work} onChange={(e) => setForm({ ...form, work: e.target.value })} placeholder="1h30" aria-label="Tempo lavorato" className={`${inputClass} !py-1.5`} />
            <input type="date" value={form.workDate} max={today()} onChange={(e) => setForm({ ...form, workDate: e.target.value })} aria-label="Giorno" className={`${inputClass} !py-1.5`} />
          </div>
          <input value={form.note} maxLength={500} onChange={(e) => setForm({ ...form, note: e.target.value })} placeholder="Cosa hai fatto (facoltativo)" aria-label="Nota" className={`${inputClass} !py-1.5`} />
          <label className="flex items-center gap-2 text-xs text-slate-600">
            <input type="checkbox" checked={form.billable} onChange={(e) => setForm({ ...form, billable: e.target.checked })} /> Fatturabile
          </label>
          <div className="flex justify-end gap-2">
            <Button variant="ghost" type="button" onClick={() => setOpen(false)} className="!px-3 !py-1.5 text-xs">
              Annulla
            </Button>
            <Button type="submit" disabled={busy} className="!px-3 !py-1.5 text-xs">
              Registra
            </Button>
          </div>
        </form>
      ) : (
        <button onClick={() => setOpen(true)} className="mt-3 inline-flex items-center gap-1.5 text-xs font-semibold text-slate-500 hover:text-ink-900">
          <Plus size={13} /> Registra tempo
        </button>
      )}
    </Card>
  );
}

/** The time worked in a period, by ticket and person, with the CSV. */
export function TimeReport() {
  const { toast } = useStore();
  const [q, setQ] = useState({ from: monthStart(), to: today(), org: "", person: "" });
  const [data, setData] = useState<{ items: TimeRow[]; total: number; billable: number } | null>(null);
  const [busy, setBusy] = useState(false);

  const load = () => {
    setBusy(true);
    api
      .timeReport(q)
      .then(setData)
      .catch((e) => toast((e as Error).message, "error"))
      .finally(() => setBusy(false));
  };
  useEffect(load, []); // eslint-disable-line react-hooks/exhaustive-deps

  const people = data ? Object.entries(data.items.reduce<Record<string, number>>((a, r) => ({ ...a, [r.person]: (a[r.person] ?? 0) + r.minutes }), {})).sort((a, b) => b[1] - a[1]) : [];
  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-2xl font-extrabold tracking-tight">Tempo lavorato</h1>
        <p className="mt-1 text-sm text-slate-500">Le ore registrate sui ticket, per azienda e persona. Scarica il CSV per la fatturazione.</p>
      </div>
      <Card className="p-4">
        <form
          className="grid gap-3 sm:grid-cols-[repeat(4,minmax(0,1fr))_auto_auto] sm:items-end"
          onSubmit={(e) => {
            e.preventDefault();
            load();
          }}
        >
          <label className="text-xs font-semibold text-slate-500">
            Dal
            <input type="date" value={q.from} onChange={(e) => setQ({ ...q, from: e.target.value })} className={`${inputClass} mt-1`} />
          </label>
          <label className="text-xs font-semibold text-slate-500">
            Al
            <input type="date" value={q.to} onChange={(e) => setQ({ ...q, to: e.target.value })} className={`${inputClass} mt-1`} />
          </label>
          <label className="text-xs font-semibold text-slate-500">
            Azienda
            <input value={q.org} onChange={(e) => setQ({ ...q, org: e.target.value })} placeholder="Tutte" className={`${inputClass} mt-1`} />
          </label>
          <label className="text-xs font-semibold text-slate-500">
            Persona
            <input value={q.person} onChange={(e) => setQ({ ...q, person: e.target.value })} placeholder="Tutte" className={`${inputClass} mt-1`} />
          </label>
          <Button type="submit" disabled={busy}>
            {busy && <Loader2 size={15} className="animate-spin" />} Aggiorna
          </Button>
          <Button type="button" variant="secondary" onClick={() => api.timeReportCSV(q).catch((e) => toast((e as Error).message, "error"))}>
            <Download size={15} /> CSV
          </Button>
        </form>
      </Card>
      {data && (
        <div className="grid gap-4 sm:grid-cols-3">
          <Card className="p-5">
            <p className="text-xs font-bold uppercase tracking-wider text-slate-400">Totale</p>
            <p className="tabular mt-1 text-2xl font-extrabold">{formatWork(data.total)}</p>
          </Card>
          <Card className="p-5">
            <p className="text-xs font-bold uppercase tracking-wider text-slate-400">Fatturabile</p>
            <p className="tabular mt-1 text-2xl font-extrabold text-flare-600">{formatWork(data.billable)}</p>
          </Card>
          <Card className="p-5">
            <p className="text-xs font-bold uppercase tracking-wider text-slate-400">Per persona</p>
            <ul className="mt-1 space-y-0.5 text-sm">
              {people.slice(0, 4).map(([p, m]) => (
                <li key={p} className="flex justify-between gap-2">
                  <span className="truncate">{p}</span> <span className="tabular font-semibold">{formatWork(m)}</span>
                </li>
              ))}
              {people.length === 0 && <li className="text-slate-400">Nessuno</li>}
            </ul>
          </Card>
        </div>
      )}
      {data && (
        <Card className="overflow-x-auto">
          {data.items.length === 0 ? (
            <p className="p-6 text-sm text-slate-500">Nessun tempo registrato nel periodo.</p>
          ) : (
            <table className="w-full text-sm" aria-label="Tempo per ticket">
              <thead className="text-left text-xs uppercase tracking-wider text-slate-400">
                <tr>
                  <th className="px-4 py-3">Ticket</th>
                  <th className="px-4 py-3">Azienda</th>
                  <th className="px-4 py-3">Persona</th>
                  <th className="px-4 py-3 text-right">Tempo</th>
                  <th className="px-4 py-3 text-right">Fatturabile</th>
                </tr>
              </thead>
              <tbody>
                {data.items.map((r, i) => (
                  <tr key={r.ticketId + r.person} className="animate-rise border-t border-line" style={stagger(i, 20)}>
                    <td className="px-4 py-2.5">
                      <a href={`#/ticket/${r.ticketId}`} className="font-semibold hover:underline">
                        <span className="tabular text-slate-500">{r.ticketKey}</span> {r.title}
                      </a>
                    </td>
                    <td className="px-4 py-2.5 text-slate-600">{r.organization || "—"}</td>
                    <td className="px-4 py-2.5 text-slate-600">{r.person}</td>
                    <td className="tabular px-4 py-2.5 text-right font-semibold">{formatWork(r.minutes)}</td>
                    <td className="tabular px-4 py-2.5 text-right text-slate-600">{formatWork(r.billable)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Card>
      )}
    </div>
  );
}

const groupings: { id: ReportBy; label: string; head: string }[] = [
  { id: "team", label: "Team", head: "Team" },
  { id: "assignee", label: "Persona", head: "Assegnatario" },
  { id: "organization", label: "Azienda", head: "Azienda" },
  { id: "category", label: "Categoria", head: "Categoria" },
  { id: "type", label: "Tipo", head: "Tipo" },
];
const typeLabel: Record<string, string> = { incident: "Incident", request: "Service request", problem: "Problem", change: "Change" };

/** The team report: tickets of a period by team, person, company,
 * category or type. */
export function TicketReport() {
  const { toast } = useStore();
  const [q, setQ] = useState<{ from: string; to: string; by: ReportBy }>({ from: monthStart(), to: today(), by: "team" });
  const [rows, setRows] = useState<ReportRow[] | null>(null);
  const [busy, setBusy] = useState(false);
  const load = (next = q) => {
    setBusy(true);
    api
      .ticketReport(next)
      .then((r) => setRows(r.items))
      .catch((e) => toast((e as Error).message, "error"))
      .finally(() => setBusy(false));
  };
  useEffect(load, []); // eslint-disable-line react-hooks/exhaustive-deps
  const head = groupings.find((g) => g.id === q.by)!.head;
  const sum = (k: keyof ReportRow) => (rows ?? []).reduce((a, r) => a + (r[k] as number), 0);
  const max = Math.max(1, ...(rows ?? []).map((r) => r.opened + r.open));
  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-2xl font-extrabold tracking-tight">Report del service desk</h1>
        <p className="mt-1 text-sm text-slate-500">Ticket aperti, risolti, ancora aperti e fuori SLA nel periodo, con il tempo lavorato. Il CSV si apre in Excel.</p>
      </div>
      <Card className="p-4">
        <form
          className="grid gap-3 sm:grid-cols-[repeat(2,minmax(0,1fr))_auto_auto] sm:items-end"
          onSubmit={(e) => {
            e.preventDefault();
            load();
          }}
        >
          <label className="text-xs font-semibold text-slate-500">
            Dal
            <input type="date" value={q.from} onChange={(e) => setQ({ ...q, from: e.target.value })} className={`${inputClass} mt-1`} />
          </label>
          <label className="text-xs font-semibold text-slate-500">
            Al
            <input type="date" value={q.to} onChange={(e) => setQ({ ...q, to: e.target.value })} className={`${inputClass} mt-1`} />
          </label>
          <Button type="submit" disabled={busy}>
            {busy && <Loader2 size={15} className="animate-spin" />} Aggiorna
          </Button>
          <Button type="button" variant="secondary" onClick={() => api.ticketReportCSV(q).catch((e) => toast((e as Error).message, "error"))}>
            <Download size={15} /> CSV
          </Button>
        </form>
        <div className="mt-3 flex flex-wrap gap-1.5" role="group" aria-label="Raggruppa per">
          {groupings.map((g) => (
            <button
              key={g.id}
              type="button"
              aria-pressed={q.by === g.id}
              onClick={() => {
                const next = { ...q, by: g.id };
                setQ(next);
                load(next);
              }}
              className={`rounded-full px-3 py-1 text-xs font-bold ring-1 transition ${q.by === g.id ? "bg-ink-950 text-white ring-ink-950" : "bg-white text-slate-600 ring-line hover:text-ink-900"}`}
            >
              {g.label}
            </button>
          ))}
        </div>
      </Card>
      {rows && (
        <div className="grid gap-4 sm:grid-cols-4">
          {(
            [
              ["Aperti", sum("opened"), ""],
              ["Risolti", sum("resolved"), "text-ok"],
              ["Ancora aperti", sum("open"), "text-flare-600"],
              ["Fuori SLA", sum("breached"), "text-breach"],
            ] as const
          ).map(([l, v, c]) => (
            <Card key={l} className="p-5">
              <p className="text-xs font-bold uppercase tracking-wider text-slate-400">{l}</p>
              <p className={`tabular mt-1 text-2xl font-extrabold ${c}`}>{v}</p>
            </Card>
          ))}
        </div>
      )}
      {rows && (
        <Card className="overflow-x-auto">
          {rows.length === 0 ? (
            <p className="p-6 text-sm text-slate-500">Nessun ticket nel periodo.</p>
          ) : (
            <table className="w-full text-sm" aria-label="Ticket per gruppo">
              <thead className="text-left text-xs uppercase tracking-wider text-slate-400">
                <tr>
                  <th className="px-4 py-3">{head}</th>
                  <th className="px-4 py-3 text-right">Aperti</th>
                  <th className="px-4 py-3 text-right">Risolti</th>
                  <th className="px-4 py-3 text-right">Ancora aperti</th>
                  <th className="px-4 py-3 text-right">Fuori SLA</th>
                  <th className="px-4 py-3 text-right">Risoluzione media</th>
                  <th className="px-4 py-3 text-right">Tempo lavorato</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((r, i) => (
                  <tr key={r.group} className="animate-rise border-t border-line" style={stagger(i, 20)}>
                    <td className="px-4 py-2.5">
                      <p className="font-semibold">{(q.by === "type" ? typeLabel[r.group] : r.group) || <span className="text-slate-400">Nessuno</span>}</p>
                      <div className="mt-1 h-1 w-full max-w-48 overflow-hidden rounded-full bg-canvas">
                        <div className="h-full rounded-full bg-volt-500" style={{ width: `${((r.opened + r.open) / max) * 100}%` }} />
                      </div>
                    </td>
                    <td className="tabular px-4 py-2.5 text-right font-semibold">{r.opened}</td>
                    <td className="tabular px-4 py-2.5 text-right">{r.resolved}</td>
                    <td className="tabular px-4 py-2.5 text-right">{r.open}</td>
                    <td className={`tabular px-4 py-2.5 text-right ${r.breached ? "font-bold text-breach" : "text-slate-400"}`}>{r.breached}</td>
                    <td className="tabular px-4 py-2.5 text-right text-slate-600">{r.resolved ? `${r.avgHours.toLocaleString("it-IT")} h` : "—"}</td>
                    <td className="tabular px-4 py-2.5 text-right text-slate-600">{r.minutes ? formatWork(r.minutes) : "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Card>
      )}
    </div>
  );
}

/** Account security: the two-step verification with an authenticator app. */
export function Account() {
  const { toast, session } = useStore();
  const [state, setState] = useState<{ enabled: boolean; recoveryCodesLeft: number; available: boolean } | null>(null);
  const [setup, setSetup] = useState<{ secret: string; qr: string } | null>(null);
  const [codes, setCodes] = useState<string[]>([]);
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);

  const load = () => auth.twoFactor().then(setState).catch((e) => toast((e as Error).message, "error"));
  useEffect(() => {
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const run = async (p: () => Promise<void>) => {
    setBusy(true);
    try {
      await p();
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="mx-auto max-w-2xl space-y-5">
      <div>
        <h1 className="text-2xl font-extrabold tracking-tight">Il tuo account</h1>
        <p className="mt-1 text-sm text-slate-500">
          {session?.user.name} · {session?.user.email}
        </p>
      </div>
      <Card className="p-6">
        <div className="flex items-start gap-4">
          <span className={`grid h-11 w-11 shrink-0 place-items-center rounded-2xl ${state?.enabled ? "bg-emerald-50 text-ok" : "bg-canvas text-slate-400"}`}>
            {state?.enabled ? <ShieldCheck size={22} /> : <ShieldOff size={22} />}
          </span>
          <div className="min-w-0 flex-1">
            <h2 className="font-bold">Verifica in due passaggi</h2>
            <p className="mt-0.5 text-sm text-slate-500">
              Oltre alla password, all'accesso chiediamo un codice dell'app di autenticazione sul telefono (per esempio Aegis, FreeOTP, Google o Microsoft
              Authenticator).
            </p>
            {state && !state.available && <p className="mt-3 rounded-xl bg-amber-50 p-3 text-sm text-amber-900 ring-1 ring-amber-200">Sul server manca la chiave di cifratura: chiedi all'amministratore di configurarla.</p>}
            {state?.enabled && (
              <p className="mt-3 text-sm">
                <span className="font-semibold text-ok">Attiva.</span> Codici di recupero rimasti: <b className="tabular">{state.recoveryCodesLeft}</b>
              </p>
            )}
          </div>
        </div>

        {codes.length > 0 && (
          <div className="mt-5 animate-rise rounded-2xl bg-ink-950 p-5 text-white">
            <p className="font-bold">Salva i codici di recupero</p>
            <p className="mt-1 text-sm text-white/60">Ognuno vale una volta, se perdi il telefono. Non li mostreremo più.</p>
            <ul className="mt-3 grid grid-cols-2 gap-2 font-mono text-sm" aria-label="Codici di recupero">
              {codes.map((c) => (
                <li key={c} className="rounded-lg bg-white/10 px-3 py-1.5 text-center">
                  {c}
                </li>
              ))}
            </ul>
            <div className="mt-4 flex gap-2">
              <Button variant="secondary" onClick={() => void navigator.clipboard?.writeText(codes.join("\n")).then(() => toast("Codici copiati"))}>
                <Copy size={15} /> Copia
              </Button>
              <Button variant="ghost" className="!text-white/70 hover:!bg-white/10" onClick={() => setCodes([])}>
                Li ho salvati
              </Button>
            </div>
          </div>
        )}

        {state?.available && !state.enabled && !setup && (
          <Button className="mt-5" disabled={busy} onClick={() => void run(async () => setSetup(await auth.twoFactorSetup()))}>
            <KeyRound size={15} /> Attiva la verifica
          </Button>
        )}

        {setup && (
          <form
            className="mt-5 grid animate-rise gap-4 rounded-2xl bg-canvas p-5 ring-1 ring-line sm:grid-cols-[auto_1fr]"
            onSubmit={(e) => {
              e.preventDefault();
              void run(async () => {
                const r = await auth.twoFactorEnable(code);
                setCodes(r.recoveryCodes);
                setSetup(null);
                setCode("");
                toast("Verifica in due passaggi attiva");
                await load();
              });
            }}
          >
            {setup.qr && <img src={setup.qr} alt="Codice QR da inquadrare con l'app" className="h-44 w-44 rounded-xl bg-white p-2 ring-1 ring-line" />}
            <div className="space-y-3">
              <p className="text-sm">1. Inquadra il codice QR con l'app, oppure scrivi questa chiave:</p>
              <code className="block break-all rounded-lg bg-white px-3 py-2 font-mono text-xs ring-1 ring-line" aria-label="Chiave segreta">
                {setup.secret.replace(/(.{4})/g, "$1 ").trim()}
              </code>
              <p className="text-sm">2. Scrivi il codice di 6 cifre che mostra l'app.</p>
              <div className="flex gap-2">
                <input value={code} onChange={(e) => setCode(e.target.value)} inputMode="numeric" autoComplete="one-time-code" maxLength={7} placeholder="123456" aria-label="Codice dell'app" className={`${inputClass} font-mono tracking-widest`} required />
                <Button type="submit" disabled={busy}>
                  Conferma
                </Button>
              </div>
              <button type="button" className="text-xs font-semibold text-slate-500 hover:text-ink-900" onClick={() => setSetup(null)}>
                Annulla
              </button>
            </div>
          </form>
        )}

        {state?.enabled && codes.length === 0 && (
          <form
            className="mt-5 flex flex-wrap items-center gap-2 border-t border-line pt-5"
            onSubmit={(e) => {
              e.preventDefault();
              void run(async () => {
                await auth.twoFactorDisable(code);
                setCode("");
                toast("Verifica in due passaggi disattivata");
                await load();
              });
            }}
          >
            <input value={code} onChange={(e) => setCode(e.target.value)} placeholder="Codice dell'app o di recupero" aria-label="Codice per disattivare" className={`${inputClass} max-w-xs`} required />
            <Button type="submit" variant="secondary" disabled={busy}>
              Disattiva
            </Button>
          </form>
        )}
      </Card>
    </div>
  );
}
