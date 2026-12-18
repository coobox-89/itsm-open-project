import { useEffect, useRef, useState, type FormEvent } from "react";
import { ArrowLeft, Bot, Building2, Clock, Combine, Crown, Hexagon, Lock, Paperclip, MessageSquare, Send, ShieldCheck, Sparkles, Star, UserPlus, UserRound, Wand2, X } from "lucide-react";
import { api, type Approval, type Attachment, type AutomationRun, type Person, type Suggestion, type Ticket } from "./api";
import { TimeCard } from "./ops";
import { AssistCard, WriteTools } from "./aitools";
import { ChecklistCard, FollowButton, MentionList, PresenceBar, usePresence } from "./collab";
import { AttachButton, ChannelBadge, FileChip, FileList, LinksCard, MacroMenu, OrganizationSelect, ResponsePicker, TagEditor, TagList, fillResponse, useIsStaff, useResponses } from "./desk";
import { RunList } from "./flow";
import { ItilCard, ProcessPanel } from "./ProcessPanel";
import { COMPOSE, ConfigPanel, KnowledgePanel } from "./TicketModules";
import { go } from "./nav";
import { stageOf, typeLabel, useStore, workflowOf } from "./store";
import {
  Avatar,
  Button,
  Card,
  PriorityPill,
  Ring,
  StatusPill,
  formatDate,
  formatMinutes,
  inputClass,
  slaColor,
  slaLabel,
  stagger,
  statusLabel,
  timeAgo,
  xlaLabel,
} from "./ui";

const xlaColor = { good: "var(--color-ok)", warning: "var(--color-risk)", critical: "var(--color-breach)", unknown: "#c4c9db" };

export function TicketDetail({ id }: { id: string }) {
  const { setTicket, toast, people, categories, session, refreshMeta, workflows } = useStore();
  const [t, setT] = useState<Ticket | null>(null);
  const [error, setError] = useState("");
  const [typing, setTyping] = useState(false);
  const viewers = usePresence(t?.id ?? "", typing, !!t && session?.user.role !== "requester");

  useEffect(() => {
    api.get(id).then(setT).catch((e: Error) => setError(e.message));
  }, [id]);

  const run = async (p: Promise<Ticket>, msg?: string) => {
    try {
      const nt = await p;
      setT(nt);
      setTicket(nt);
      if (msg) toast(msg);
      void refreshMeta();
      return true;
    } catch (e) {
      toast((e as Error).message, "error");
      return false;
    }
  };

  if (error) return <p className="rounded-xl bg-rose-50 p-4 text-sm text-rose-800">{error}</p>;
  if (!t) return <div className="ai-shimmer h-96 rounded-3xl" />;

  const agents = people.filter((p) => p.role !== "requester" && p.active);
  const staff = session?.user.role !== "requester";
  const catColor = categories.find((c) => c.name === t.category)?.color ?? "#8a92b2";
  const slaPct = t.sla.state === "met" ? 100 : Math.min(100, t.sla.percent);
  const wf = workflowOf(workflows, t.type);
  const stage = stageOf(workflows, t);
  const swarming = workflows?.mode === "swarming" && !!wf?.stages.some((s) => s.swarm);

  return (
    <div className="space-y-5">
      <button onClick={() => go("/ticket")} className="inline-flex items-center gap-1.5 text-sm font-semibold text-slate-500 hover:text-ink-900">
        <ArrowLeft size={16} /> Tutti i ticket
      </button>

      {/* Header */}
      <Card className="relative overflow-hidden p-6">
        <div className="absolute inset-x-0 top-0 h-1.5" style={{ background: `linear-gradient(90deg, ${slaColor[t.sla.state]}, ${catColor})` }} />
        <div className="flex flex-col gap-5 lg:flex-row lg:items-start lg:justify-between">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
              <span className="tabular font-bold text-slate-600">{t.key}</span>
              <PriorityPill p={t.priority} />
              <StatusPill s={t.status} label={stage?.label} />
              <span className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 font-semibold" style={{ background: `${catColor}18`, color: catColor }}>
                <span className="h-1.5 w-1.5 rounded-full" style={{ background: catColor }} />
                {t.category}
              </span>
              <span className="font-semibold">{typeLabel[t.type]}</span>
              <ChannelBadge channel={t.channel} />
              {staff && <TagList tags={t.tags ?? []} />}
            </div>
            <h1 className="mt-2 text-2xl font-extrabold tracking-tight [text-wrap:balance]">{t.title}</h1>
            <div className="mt-3 flex items-center gap-2 text-sm text-slate-500">
              <Avatar name={t.requester || "?"} size={26} />
              <span className="font-semibold text-ink-900">{t.requester || "Richiedente non indicato"}</span>
              {t.organization && (
                <span className="inline-flex items-center gap-1 font-semibold text-slate-600">
                  · <Building2 size={13} /> {t.organization}
                </span>
              )}
              <span>· aperto {timeAgo(t.createdAt)}</span>
            </div>
            {t.mergedInto && (
              <p className="mt-3 inline-flex items-center gap-1.5 rounded-xl bg-amber-50 px-3 py-2 text-xs font-semibold text-amber-800 ring-1 ring-amber-100">
                <Combine size={14} /> Unito a{" "}
                <a className="underline" href={`#/ticket/${t.mergedInto}`}>
                  {t.mergedInto}
                </a>
                : la conversazione continua lì.
              </p>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-3 sm:gap-5 lg:shrink-0">
            {staff && <FollowButton ticketId={t.id} followers={t.followers ?? []} me={session?.user.name ?? ""} onChange={(followers) => setT({ ...t, followers })} />}
            {staff && !t.mergedInto && <MacroMenu ticket={t} onApply={run} />}
            <Ring value={slaPct} color={slaColor[t.sla.state]} size={96} stroke={9}>
              <div>
                <p className="text-lg font-extrabold leading-none">{t.sla.state === "met" ? "✓" : `${Math.min(999, t.sla.percent)}%`}</p>
                <p className="mt-1 text-[10px] font-bold uppercase tracking-wide text-slate-500">SLA</p>
              </div>
            </Ring>
            <Ring value={t.xla.score ?? 0} color={xlaColor[t.xla.band]} size={96} stroke={9}>
              <div>
                <p className="text-lg font-extrabold leading-none">{t.xla.score === null ? "–" : Math.round(t.xla.score)}</p>
                <p className="mt-1 text-[10px] font-bold uppercase tracking-wide text-slate-500">XLA</p>
              </div>
            </Ring>
          </div>
        </div>
      </Card>

      {staff && <PresenceBar viewers={viewers} />}

      <div className="grid grid-cols-1 gap-5 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <div className="min-w-0 space-y-5">
          <Card className="p-6">
            <h2 className="text-xs font-bold uppercase tracking-wider text-slate-400">Descrizione</h2>
            <p className="mt-2 whitespace-pre-wrap text-[15px] leading-7">{t.description || "Nessuna descrizione."}</p>
            {(t.attachments?.length ?? 0) > 0 && (
              <div className="mt-4 border-t border-line pt-3">
                <p className="mb-1 flex items-center gap-1.5 text-[11px] font-bold uppercase tracking-wider text-slate-400">
                  <Paperclip size={12} /> File del ticket
                </p>
                <div className="flex flex-wrap gap-1.5">
                  {t.attachments!.map((a) => (
                    <FileChip key={a.id} a={a} />
                  ))}
                </div>
              </div>
            )}
          </Card>

          {wf && <ItilCard ticket={t} wf={wf} staff={staff} onSave={(fields) => run(api.update(t.id, { fields }), "Scheda aggiornata")} />}

          {staff && session?.assistantEnabled !== false && (
            <Assistant
              ticket={t}
              aiEnabled={session?.aiEnabled ?? false}
              auto={!!session?.suggestOnNew && t.status === "new"}
              onApplied={(nt) => run(Promise.resolve(nt))}
            />
          )}

          <KnowledgePanel ticket={t} staff={staff} />

          {!t.mergedInto && <Composer ticket={t} staff={staff} me={session?.user.name ?? ""} onSent={(nt) => run(Promise.resolve(nt))} onTyping={setTyping} />}
          <Activity ticket={t} />
        </div>

        <aside className="space-y-5">
          {!staff && (
            <Card className="space-y-3 p-5">
              <p className="text-xs font-bold uppercase tracking-wider text-slate-400">La tua richiesta</p>
              <div className="flex items-center justify-between text-sm">
                <span className="text-slate-500">Stato</span>
                <StatusPill s={t.status} label={stage?.label} />
              </div>
              <div className="flex items-center justify-between text-sm">
                <span className="text-slate-500">Priorità</span>
                <PriorityPill p={t.priority} />
              </div>
              <div className="flex items-center justify-between gap-3 text-sm">
                <span className="text-slate-500">Seguito da</span>
                <span className="truncate font-semibold">{t.assignee || "In assegnazione"}</span>
              </div>
            </Card>
          )}
          {staff && wf && <ProcessPanel ticket={t} wf={wf} onUpdate={(u, msg) => run(api.update(t.id, u), msg)} />}
          {staff && <ConfigPanel ticket={t} />}
          {staff && <AutomationPanel ticketId={t.id} version={t.updatedAt} />}
          {staff && swarming && (
            <SwarmPanel
              ticket={t}
              me={session?.user.name ?? ""}
              agents={agents}
              onJoin={(m) => run(api.joinSwarm(t.id, m), `${m} è entrato nello sciame`)}
              onLeave={(m) => run(api.leaveSwarm(t.id, m), `${m} è uscito dallo sciame`)}
              onOwn={(m) => run(api.update(t.id, { assignee: m }), `${m} guida lo sciame`)}
            />
          )}
          {staff && <Card className="space-y-4 p-5">
            <div>
              <p className="mb-2 text-xs font-bold uppercase tracking-wider text-slate-400">Priorità</p>
              <div className="grid grid-cols-4 gap-1.5">
                {[1, 2, 3, 4].map((p) => (
                  <button
                    key={p}
                    onClick={() => p !== t.priority && run(api.update(t.id, { priority: p }), `Priorità P${p}`)}
                    className={`rounded-xl py-2 text-xs font-extrabold transition ${
                      p === t.priority
                        ? p === 1
                          ? "bg-breach text-white"
                          : p === 2
                            ? "bg-flare-500 text-white"
                            : "bg-volt-500 text-white"
                        : "bg-canvas text-slate-600 hover:bg-slate-100"
                    }`}
                  >
                    P{p}
                  </button>
                ))}
              </div>
            </div>
            <label className="block">
              <span className="mb-2 block text-xs font-bold uppercase tracking-wider text-slate-400">{swarming ? "Owner dello sciame" : "Assegnato a"}</span>
              <div className="flex items-center gap-2">
                {t.assignee ? <Avatar name={t.assignee} size={36} /> : <span className="grid h-9 w-9 place-items-center rounded-full bg-canvas text-slate-400"><UserRound size={18} /></span>}
                <select
                  aria-label={swarming ? "Owner dello sciame" : "Assegnato a"}
                  className={inputClass}
                  value={t.assignee}
                  onChange={(e) => run(api.update(t.id, { assignee: e.target.value }), e.target.value ? `Assegnato a ${e.target.value}` : "Assegnazione rimossa")}
                >
                  <option value="">Nessuno</option>
                  {agents.map((a) => (
                    <option key={a.id} value={a.name}>
                      {a.name} · {a.team}
                    </option>
                  ))}
                </select>
              </div>
            </label>
            <label className="block">
              <span className="mb-2 block text-xs font-bold uppercase tracking-wider text-slate-400">Categoria</span>
              <select className={inputClass} value={t.category} onChange={(e) => run(api.update(t.id, { category: e.target.value }), "Categoria aggiornata")}>
                {categories
                  .filter((c) => c.active || c.name === t.category)
                  .map((c) => (
                    <option key={c.id}>{c.name}</option>
                  ))}
                {!categories.some((c) => c.name === t.category) && <option>{t.category}</option>}
              </select>
            </label>
            <OrganizationSelect value={t.organization ?? ""} onChange={(v) => run(api.update(t.id, { organization: v }), v ? `Azienda: ${v}` : "Azienda rimossa")} />
            <div>
              <p className="mb-2 text-xs font-bold uppercase tracking-wider text-slate-400">Tag</p>
              <TagEditor tags={t.tags ?? []} onChange={(tags) => run(api.update(t.id, { tags }), "Tag aggiornati")} />
            </div>
          </Card>}
          {staff && <LinksCard ticket={t} onChange={run} />}
          {staff && <AssistCard ticketId={t.id} version={t.updatedAt} />}
          {staff && <ChecklistCard ticketId={t.id} items={t.checklist ?? []} onChange={(checklist) => setT({ ...t, checklist })} />}
          {staff && <TimeCard ticketId={t.id} />}

          <Card className="p-5">
            <div className="flex items-center justify-between">
              <p className="text-xs font-bold uppercase tracking-wider text-slate-400">SLA di risoluzione</p>
              <span className="inline-flex items-center gap-1 text-xs font-bold" style={{ color: slaColor[t.sla.state] }}>
                <Clock size={13} /> {slaLabel[t.sla.state]}
              </span>
            </div>
            <dl className="mt-3 grid grid-cols-2 gap-3 text-sm">
              <div className="rounded-xl bg-canvas p-3">
                <dt className="text-[11px] font-semibold text-slate-500">Obiettivo</dt>
                <dd className="tabular font-bold">{formatMinutes(t.sla.targetMinutes)}</dd>
              </div>
              <div className="rounded-xl bg-canvas p-3">
                <dt className="text-[11px] font-semibold text-slate-500">{t.sla.remainingMinutes >= 0 ? "Rimanente" : "Oltre"}</dt>
                <dd className="tabular font-bold">{formatMinutes(Math.abs(t.sla.remainingMinutes))}</dd>
              </div>
            </dl>
            {t.sla.dueAt && t.sla.state !== "met" && <p className="mt-3 text-xs text-slate-500">Scadenza {formatDate(t.sla.dueAt)}, orario lavorativo e festività escluse.</p>}
            {t.slaPlan && (
              <p className="mt-2 text-xs text-slate-500" aria-label="Piano SLA">
                Calendario del contratto: <b className="text-ink-900">{t.slaPlan}</b> ({t.organization})
              </p>
            )}
            {t.status === "pending" && <p className="mt-2 text-xs font-semibold text-slate-500">Orologio fermo: {stage?.label.toLowerCase() ?? "in attesa"}.</p>}
          </Card>

          <Card className="p-5">
            <div className="flex items-center justify-between">
              <p className="text-xs font-bold uppercase tracking-wider text-slate-400">Esperienza (XLA)</p>
              <span className="text-xs font-bold" style={{ color: xlaColor[t.xla.band] }}>
                {xlaLabel[t.xla.band]}
              </span>
            </div>
            <p className="mt-2 text-xs text-slate-500">Soddisfazione, sforzo percepito e tono dei messaggi: {t.xla.measured} segnali su 3.</p>
            {t.status === "resolved" || t.status === "closed" ? (
              <SurveyForm ticket={t} onSubmit={(s) => run(api.survey(t.id, s), "Grazie, risposta registrata")} />
            ) : (
              <p className="mt-3 rounded-xl bg-canvas p-3 text-xs text-slate-500">Il questionario si apre quando il ticket è risolto.</p>
            )}
          </Card>
        </aside>
      </div>
    </div>
  );
}

function useTypewriter(text: string, speed = 12) {
  const [out, setOut] = useState("");
  useEffect(() => {
    setOut("");
    if (!text) return;
    let i = 0;
    const t = window.setInterval(() => {
      i += 2;
      setOut(text.slice(0, i));
      if (i >= text.length) window.clearInterval(t);
    }, speed);
    return () => window.clearInterval(t);
  }, [text, speed]);
  return out;
}

function Composer({ ticket, staff, me, onSent, onTyping }: { ticket: Ticket; staff: boolean; me: string; onSent: (t: Ticket) => void; onTyping?: (on: boolean) => void }) {
  const { toast } = useStore();
  const [kind, setKind] = useState<"reply" | "note">("reply");
  const [body, setBody] = useState("");
  const writing = body.trim() !== "";
  useEffect(() => onTyping?.(writing), [writing, onTyping]);
  const [busy, setBusy] = useState(false);
  const [files, setFiles] = useState<Attachment[]>([]);
  const responses = useResponses(staff);
  const [signature, setSignature] = useState("");
  const [sign, setSign] = useState(true);
  const known = useIsStaff();
  useEffect(() => {
    if (staff && known) api.signature().then(setSignature).catch(() => undefined);
  }, [staff, known]);
  const signed = staff && kind === "reply" && sign && signature.trim() !== "";
  const insert = (text: string) => setBody((b) => (b.trim() ? `${b.replace(/\s+$/, "")}\n\n${text}` : text));
  // "::parola" followed by a space or a new line becomes the canned response.
  const expand = (v: string) => {
    const m = /(^|\s)::([a-z0-9_-]+)([ \n])$/i.exec(v);
    const r = m && responses.find((x) => x.keyword === m[2]!.toLowerCase());
    if (!m || !r) return setBody(v);
    setBody(v.slice(0, v.length - m[2]!.length - 3) + fillResponse(r.body, ticket, me) + m[3]);
  };
  const removeFile = async (a: Attachment) => {
    setFiles((fs) => fs.filter((x) => x.id !== a.id));
    await api.deleteFile(a.id).catch(() => undefined);
  };
  const box = useRef<HTMLTextAreaElement>(null);
  // A knowledge article chosen in the side panel lands here, ready to edit.
  useEffect(() => {
    const on = (e: Event) => {
      const d = (e as CustomEvent<{ text: string; kind: "reply" | "note" }>).detail;
      if (staff) setKind(d.kind);
      setBody((b) => (b.trim() ? `${b.trimEnd()}\n\n${d.text}` : d.text));
      box.current?.focus();
      box.current?.scrollIntoView({ behavior: "smooth", block: "center" });
    };
    window.addEventListener(COMPOSE, on);
    return () => window.removeEventListener(COMPOSE, on);
  }, [staff]);
  const send = async () => {
    if (!body.trim() && files.length === 0) return;
    setBusy(true);
    try {
      const text = signed && body.trim() ? `${body.trim()}\n\n${signature}` : body;
      onSent(await api.comment(ticket.id, { kind, body: text, attachments: files.map((f) => f.id) }));
      setBody("");
      setFiles([]);
      toast(!staff ? "Messaggio inviato" : kind === "reply" ? "Risposta inviata al richiedente" : "Nota interna salvata");
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy(false);
    }
  };
  return (
    <Card className="p-5">
      {staff && <div className="mb-3 inline-flex rounded-xl bg-canvas p-1 text-xs font-bold">
        {(
          [
            ["reply", "Risposta al richiedente", MessageSquare],
            ["note", "Nota interna", Lock],
          ] as const
        ).map(([k, l, Icon]) => (
          <button
            key={k}
            onClick={() => setKind(k)}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 transition ${kind === k ? "bg-white text-ink-950 shadow-sm" : "text-slate-500 hover:text-ink-900"}`}
          >
            <Icon size={14} /> {l}
          </button>
        ))}
      </div>}
      <textarea
        ref={box}
        rows={3}
        value={body}
        onChange={(e) => (staff ? expand(e.target.value) : setBody(e.target.value))}
        onKeyDown={(e) => {
          if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) void send();
        }}
        placeholder={!staff ? "Scrivi al service desk…" : kind === "reply" ? `Scrivi a ${ticket.requester || "richiedente"}…` : "Visibile solo agli agenti…"}
        className={`${inputClass} ${kind === "note" ? "bg-amber-50/60" : ""}`}
        aria-label={kind === "reply" ? "Risposta" : "Nota interna"}
      />
      {staff && (
        <MentionList
          text={body}
          onPick={(v) => {
            setBody(v);
            box.current?.focus();
          }}
        />
      )}
      {files.length > 0 && (
        <div className="mt-2 flex flex-wrap gap-1.5">
          {files.map((a) => (
            <FileChip key={a.id} a={a} onRemove={() => void removeFile(a)} />
          ))}
        </div>
      )}
      {signed && (
        <p className="mt-2 whitespace-pre-wrap border-l-2 border-line pl-3 text-xs text-slate-400">{signature}</p>
      )}
      <div className="mt-3 flex flex-wrap items-center gap-2">
        <AttachButton ticketId={ticket.id} pending onUploaded={(a) => setFiles((fs) => [...fs, a])} />
        {staff && <ResponsePicker list={responses} onPick={(r) => insert(fillResponse(r.body, ticket, me))} />}
        {staff && <WriteTools ticketId={ticket.id} text={body} onText={setBody} />}
        {staff && kind === "reply" && signature.trim() && (
          <label className="inline-flex items-center gap-1.5 text-xs font-semibold text-slate-500">
            <input type="checkbox" checked={sign} onChange={(e) => setSign(e.target.checked)} /> Firma
          </label>
        )}
      </div>
      <div className="mt-3 flex items-center justify-between gap-3">
        <p className="text-[11px] text-slate-500">{staff && kind === "reply" && ticket.status === "new" ? "La prima risposta prende in carico il ticket." : staff ? "Ctrl + Invio per inviare · ::parola inserisce una risposta pronta · @nome avvisa un collega" : "Ctrl + Invio per inviare"}</p>
        <Button onClick={send} disabled={busy || (!body.trim() && files.length === 0)}>
          <Send size={15} /> {!staff ? "Invia" : kind === "reply" ? "Invia risposta" : "Salva nota"}
        </Button>
      </div>
    </Card>
  );
}

/** What the custom workflows did on this ticket, and who still has to approve. */
function AutomationPanel({ ticketId, version }: { ticketId: string; version: string }) {
  const [data, setData] = useState<{ runs: AutomationRun[]; approvals: Approval[] } | null>(null);
  useEffect(() => {
    let live = true;
    api
      .ticketAutomations(ticketId)
      .then((d) => live && setData(d))
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [ticketId, version]);
  if (!data || (data.runs.length === 0 && data.approvals.length === 0)) return null;
  const tone = { pending: "bg-amber-50 text-amber-800", approved: "bg-emerald-50 text-emerald-700", rejected: "bg-rose-50 text-rose-700" };
  const word = { pending: "In attesa", approved: "Approvata", rejected: "Respinta" };
  return (
    <Card className="p-5">
      <p className="text-xs font-bold uppercase tracking-wider text-slate-400">Esecuzioni del processo e delle automazioni</p>
      {data.approvals.length > 0 && (
        <ul className="mt-3 space-y-2">
          {data.approvals.map((a) => (
            <li key={a.id} className="rounded-xl bg-canvas p-3 text-sm">
              <div className="flex items-center justify-between gap-2">
                <span className="flex items-center gap-1.5 font-semibold">
                  <ShieldCheck size={15} className="text-flare-500" /> Approvazione
                </span>
                <span className={`rounded-full px-2 py-0.5 text-[11px] font-semibold ${tone[a.status]}`}>{word[a.status]}</span>
              </div>
              <p className="mt-1 text-xs text-slate-500">
                {a.status === "pending" ? `Chiesta a ${a.approverName || a.approverEmail} ${timeAgo(a.createdAt)}` : `${word[a.status]} da ${a.decidedBy}${a.comment ? `: «${a.comment}»` : ""}`}
              </p>
            </li>
          ))}
        </ul>
      )}
      <RunList runs={data.runs} showAutomation />
    </Card>
  );
}

function SwarmPanel({
  ticket,
  me,
  agents,
  onJoin,
  onLeave,
  onOwn,
}: {
  ticket: Ticket;
  me: string;
  agents: Person[];
  onJoin: (member: string) => void;
  onLeave: (member: string) => void;
  onOwn: (member: string) => void;
}) {
  const done = ticket.status === "resolved" || ticket.status === "closed";
  const inSwarm = (n: string) => n === ticket.assignee || ticket.swarm.includes(n);
  const free = agents.filter((a) => !inSwarm(a.name));
  return (
    <Card className="relative overflow-hidden p-5">
      <div className="flex items-center gap-2">
        <Hexagon size={15} className="text-amber-500" />
        <p className="text-xs font-bold uppercase tracking-wider text-slate-400">Sciame</p>
      </div>
      <p className="mt-1.5 text-xs leading-5 text-slate-500">Niente livelli: gli esperti lavorano insieme e l'owner guida fino alla risoluzione.</p>
      <ul className="mt-3 space-y-1.5" aria-label="Membri dello sciame">
        {ticket.assignee ? (
          <li data-member className="flex items-center gap-2 text-sm">
            <Avatar name={ticket.assignee} size={26} />
            <span className="min-w-0 flex-1 truncate font-semibold">{ticket.assignee}</span>
            <span className="inline-flex items-center gap-1 rounded-full bg-amber-50 px-2 py-0.5 text-[10px] font-bold text-amber-700">
              <Crown size={11} /> Owner
            </span>
          </li>
        ) : (
          <li className="flex items-center justify-between gap-2 rounded-xl bg-amber-50/70 p-2 text-xs text-amber-900">
            <span>Lo sciame non ha ancora un owner.</span>
            {me && !done && (
              <button onClick={() => onOwn(me)} className="inline-flex shrink-0 items-center gap-1 rounded-lg bg-white px-2 py-1 font-bold text-amber-800 ring-1 ring-amber-200 hover:bg-amber-100">
                <Crown size={12} /> Guida tu
              </button>
            )}
          </li>
        )}
        {ticket.swarm.map((m) => (
          <li key={m} data-member className="flex items-center gap-2 text-sm">
            <Avatar name={m} size={26} />
            <span className="min-w-0 flex-1 truncate">{m}</span>
            <button onClick={() => onLeave(m)} aria-label={`Togli ${m} dallo sciame`} className="rounded-full p-1 text-slate-400 hover:bg-canvas hover:text-ink-900">
              <X size={13} />
            </button>
          </li>
        ))}
      </ul>
      {!done && (
        <div className="mt-3 space-y-2">
          {me && !inSwarm(me) && (
            <button onClick={() => onJoin(me)} className="flex w-full items-center justify-center gap-1.5 rounded-xl bg-amber-500 px-3 py-2 text-xs font-bold text-white shadow-md shadow-amber-500/25 hover:bg-amber-600">
              <UserPlus size={14} /> Unisciti allo sciame
            </button>
          )}
          {free.length > 0 && (
            <select
              value=""
              onChange={(e) => e.target.value && onJoin(e.target.value)}
              aria-label="Coinvolgi un esperto"
              className={inputClass}
            >
              <option value="">Coinvolgi un esperto…</option>
              {free.map((a) => (
                <option key={a.id} value={a.name}>
                  {a.name}
                  {a.skills?.length ? ` · ${a.skills.slice(0, 3).join(", ")}` : a.team ? ` · ${a.team}` : ""}
                </option>
              ))}
            </select>
          )}
        </div>
      )}
    </Card>
  );
}

function Activity({ ticket }: { ticket: Ticket }) {
  const stageName = (h: Ticket["history"][number]) => h.label || statusLabel[h.status];
  type Item = { at: string; kind: "status" | "reply" | "note"; title: string; body?: string; author?: string; files?: Attachment[]; channel?: string };
  const items: Item[] = [
    ...ticket.history.map<Item>((h, i) => ({ at: h.at, kind: "status", title: i === 0 ? "Ticket aperto" : `Fase: ${stageName(h)}` })),
    ...(ticket.comments ?? []).map<Item>((c) => ({
      at: c.createdAt,
      kind: c.kind,
      title: c.kind === "reply" ? "Risposta al richiedente" : "Nota interna",
      body: c.body,
      author: c.author,
      files: c.attachments,
      channel: c.channel,
    })),
  ].sort((a, b) => b.at.localeCompare(a.at));
  return (
    <Card className="p-6">
      <h2 className="mb-4 text-xs font-bold uppercase tracking-wider text-slate-400">Attività</h2>
      <ol className="space-y-4">
        {items.map((it, i) => (
          <li key={i} className="animate-rise flex gap-3" style={stagger(Math.min(i, 10), 60)}>
            {it.author ? (
              <Avatar name={it.author} size={30} />
            ) : (
              <span className="grid h-[30px] w-[30px] shrink-0 place-items-center rounded-full bg-canvas">
                <span className="h-2.5 w-2.5 rounded-full" style={{ background: i === 0 ? "var(--color-flare-500)" : "#c4c9db" }} />
              </span>
            )}
            <div className="min-w-0 flex-1">
              <p className="text-sm">
                {it.author && <span className="font-semibold">{it.author} · </span>}
                <span className={it.kind === "note" ? "font-semibold text-amber-700" : it.kind === "reply" ? "font-semibold text-volt-600" : "font-semibold"}>{it.title}</span>
                <span className="text-xs text-slate-400"> · {formatDate(it.at)}</span> <ChannelBadge channel={it.channel} />
              </p>
              {it.body && (
                <p className={`mt-1.5 whitespace-pre-wrap rounded-xl p-3 text-sm leading-6 ${it.kind === "note" ? "bg-amber-50 text-amber-950" : "bg-canvas"}`}>{it.body}</p>
              )}
              <FileList files={it.files} />
            </div>
          </li>
        ))}
      </ol>
    </Card>
  );
}

function Assistant({ ticket, aiEnabled, auto, onApplied }: { ticket: Ticket; aiEnabled: boolean; auto: boolean; onApplied: (t: Ticket) => void }) {
  const { toast } = useStore();
  const [s, setS] = useState<Suggestion | null>(null);
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const typed = useTypewriter(s?.suggestion.draft ?? "");
  const typing = !!s && typed.length < s.suggestion.draft.length;
  const edited = useRef(false);

  useEffect(() => {
    if (!edited.current) setDraft(typed);
  }, [typed]);

  const started = useRef(false);
  useEffect(() => {
    if (auto && !started.current) {
      started.current = true;
      void ask();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [auto]);

  const ask = async () => {
    setBusy(true);
    setS(null);
    edited.current = false;
    try {
      const [r] = await Promise.all([api.suggest(ticket.id), new Promise((ok) => setTimeout(ok, 900))]);
      setS(r as Suggestion);
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy(false);
    }
  };

  const decide = async (d: "accepted" | "discarded", send = false) => {
    if (!s) return;
    const decision = d === "accepted" && draft !== s.suggestion.draft ? "edited" : d;
    try {
      await api.decide(s.interactionId, decision);
      setS(null);
      if (d === "accepted") {
        if (send && draft.trim()) {
          onApplied(await api.comment(ticket.id, { kind: "reply", body: draft }));
          toast("Triage applicato e risposta inviata", "ai");
        } else {
          onApplied(await api.get(ticket.id));
          toast("Suggerimento applicato: categoria e priorità aggiornate", "ai");
        }
      } else toast("Suggerimento scartato");
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };

  return (
    <section className="ai-border relative overflow-hidden rounded-2xl p-6 shadow-[0_20px_50px_-30px_rgb(61_90_254/0.6)]">
      <div className="pointer-events-none absolute -right-20 -top-20 h-48 w-48 rounded-full bg-volt-500/10 blur-3xl" />
      <div className="relative flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-3">
          <span className="grid h-10 w-10 place-items-center rounded-xl bg-gradient-to-br from-volt-500 to-[#7a5af8] text-white shadow-md">
            <Bot size={20} />
          </span>
          <div>
            <h2 className="font-bold">Assistente</h2>
            <p className="text-xs text-slate-500">
              {aiEnabled ? "Modello configurato, dati personali mascherati" : "Regole locali, nessun dato esce dall'installazione"}
            </p>
          </div>
        </div>
        <Button variant="ai" onClick={ask} disabled={busy}>
          <Wand2 size={16} className={busy ? "animate-spin" : ""} />
          {busy ? "Analizzo…" : s ? "Rigenera" : "Suggerisci triage e risposta"}
        </Button>
      </div>

      {busy && (
        <div className="relative mt-5 space-y-2">
          <div className="ai-shimmer h-4 w-3/4 rounded-full" />
          <div className="ai-shimmer h-4 w-1/2 rounded-full" />
          <div className="ai-shimmer h-20 rounded-xl" />
        </div>
      )}

      {s && (
        <div className="relative mt-5 space-y-4">
          {s.warning && <p className="rounded-xl bg-amber-50 p-3 text-xs text-amber-900">{s.warning}</p>}
          <p className="animate-rise text-[15px] font-medium leading-relaxed">{s.suggestion.summary}</p>
          <div className="grid gap-2 sm:grid-cols-3">
            {[
              ["Categoria", s.suggestion.category],
              ["Priorità", `P${s.suggestion.priority}`],
              ["Tono", s.suggestion.sentiment < -0.2 ? "Teso" : s.suggestion.sentiment > 0.2 ? "Positivo" : "Neutro"],
            ].map(([k, v], i) => (
              <div key={k} className="animate-pop rounded-xl bg-volt-50 p-3" style={stagger(i + 1, 120)}>
                <p className="text-[11px] font-bold uppercase tracking-wide text-volt-600">{k}</p>
                <p className="font-bold">{v}</p>
              </div>
            ))}
          </div>
          <p className="flex items-start gap-1.5 text-xs text-slate-500">
            <Sparkles size={13} className="mt-0.5 shrink-0 text-volt-500" /> {s.suggestion.why}
          </p>
          <label className="block">
            <span className="text-xs font-bold uppercase tracking-wider text-slate-400">Bozza di risposta</span>
            <textarea
              rows={5}
              className={`${inputClass} mt-1.5 font-medium`}
              value={draft}
              onChange={(e) => {
                edited.current = true;
                setDraft(e.target.value);
              }}
            />
          </label>
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <p className="inline-flex items-center gap-1.5 text-[11px] text-slate-500">
              <ShieldCheck size={13} className="text-ok" />
              {s.meta.fallback ? "Regole locali" : `${s.meta.provider} · ${s.meta.model}`} · {s.meta.redactions} dati mascherati · {s.meta.latencyMs} ms · registrato nel log AI
            </p>
            <div className="flex flex-wrap gap-2">
              <Button variant="ghost" onClick={() => decide("discarded")}>
                <X size={15} /> Scarta
              </Button>
              <Button variant="secondary" onClick={() => decide("accepted")} disabled={typing}>
                Applica solo il triage
              </Button>
              <Button variant="ai" onClick={() => decide("accepted", true)} disabled={typing}>
                <Send size={15} /> Applica e invia risposta
              </Button>
            </div>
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
  const [hover, setHover] = useState(0);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    onSubmit({ csat, ces, comment });
  };

  return (
    <form onSubmit={submit} className="mt-4 space-y-4 border-t border-line pt-4 text-sm">
      <fieldset>
        <legend className="mb-1.5 font-semibold">Quanto è soddisfatto?</legend>
        <div className="flex gap-1" onMouseLeave={() => setHover(0)}>
          {[1, 2, 3, 4, 5].map((n) => (
            <button type="button" key={n} aria-label={`${n} su 5`} aria-pressed={csat === n} onMouseEnter={() => setHover(n)} onClick={() => setCsat(n)} className="transition hover:scale-110">
              <Star size={26} className={(hover || csat || 0) >= n ? "fill-[#f79009] text-[#f79009]" : "text-slate-300"} />
            </button>
          ))}
        </div>
      </fieldset>
      <fieldset>
        <legend className="mb-1.5 font-semibold">Quanto è stato facile?</legend>
        <div className="flex gap-1">
          {[1, 2, 3, 4, 5, 6, 7].map((n) => (
            <button
              type="button"
              key={n}
              aria-pressed={ces === n}
              onClick={() => setCes(n)}
              className={`h-8 flex-1 rounded-lg text-xs font-bold transition ${ces === n ? "bg-ink-950 text-white" : "bg-canvas text-slate-600 hover:bg-slate-100"}`}
            >
              {n}
            </button>
          ))}
        </div>
        <div className="mt-1 flex justify-between text-[11px] text-slate-500">
          <span>Facilissimo</span>
          <span>Molto difficile</span>
        </div>
      </fieldset>
      <textarea rows={2} placeholder="Commento (facoltativo)" className={inputClass} value={comment} onChange={(e) => setComment(e.target.value)} />
      <Button type="submit" variant="secondary" disabled={csat === undefined && ces === undefined} className="w-full">
        {ticket.survey ? "Aggiorna risposta" : "Invia risposta"}
      </Button>
    </form>
  );
}
