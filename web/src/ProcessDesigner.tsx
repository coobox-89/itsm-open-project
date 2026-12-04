import { useCallback, useEffect, useMemo, useState, type DragEvent, type ReactNode } from "react";
import {
  Background,
  BackgroundVariant,
  Controls,
  Handle,
  MarkerType,
  MiniMap,
  Position,
  ReactFlow,
  ReactFlowProvider,
  addEdge,
  useEdgesState,
  useNodesState,
  useReactFlow,
  type Connection,
  type Edge,
  type Node,
  type NodeProps,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import {
  ArrowLeft,
  Bell,
  ClipboardList,
  FilePlus2,
  Flag,
  GitBranch,
  Hexagon,
  LogIn,
  Mail,
  Repeat2,
  RotateCcw,
  SlidersHorizontal,
  StickyNote,
  Trash2,
  UserCheck,
  UserPlus,
  type LucideIcon,
} from "lucide-react";
import { api, type FieldDef, type PNodeType, type ProcessGraph, type TicketType, type Workflow, type WorkflowMode } from "./api";
import { checkLabel } from "./itil";
import { typeLabel, useStore } from "./store";
import { Button, Card, inputClass } from "./ui";

type Data = Record<string, string>;
type FNode = Node<Data, PNodeType>;

interface Meta {
  label: string;
  icon: LucideIcon;
  tone: string;
  outs?: { id: string; label: string; color: string }[];
}

const meta: Record<PNodeType, Meta> = {
  start: { label: "Ingresso", icon: LogIn, tone: "bg-amber-500" },
  stage: { label: "Fase", icon: Flag, tone: "bg-emerald-500" },
  decision: {
    label: "Condizione",
    icon: GitBranch,
    tone: "bg-violet-500",
    outs: [
      { id: "yes", label: "Sì", color: "#12b76a" },
      { id: "no", label: "No", color: "#f04438" },
    ],
  },
  approval: {
    label: "Approvazione",
    icon: UserCheck,
    tone: "bg-flare-500",
    outs: [
      { id: "approved", label: "Approvata", color: "#12b76a" },
      { id: "rejected", label: "Respinta", color: "#f04438" },
    ],
  },
  email: { label: "Email", icon: Mail, tone: "bg-volt-500" },
  notify: { label: "Notifica", icon: Bell, tone: "bg-sky-500" },
  assign: { label: "Assegna", icon: UserPlus, tone: "bg-indigo-500" },
  set_field: { label: "Imposta campo", icon: SlidersHorizontal, tone: "bg-teal-500" },
  note: { label: "Nota interna", icon: StickyNote, tone: "bg-slate-500" },
  convert: { label: "Converti", icon: Repeat2, tone: "bg-orange-500" },
  create_ticket: { label: "Apri ticket collegato", icon: FilePlus2, tone: "bg-cyan-600" },
};

const statusName: Record<string, string> = { new: "Nuovo", in_progress: "In lavorazione", pending: "In attesa (SLA in pausa)", resolved: "Risolto", closed: "Chiuso" };

interface Preset {
  label: string;
  type: PNodeType;
  data: Data;
  hint: string;
}

const triageChecks = (t: TicketType) => (t === "incident" || t === "problem" ? "ack,category,priority,assignee" : "ack,category,assignee");

/** The ready blocks of the palette, configured for the ticket type. */
function presets(t: TicketType, mode: WorkflowMode): { title: string; items: Preset[] }[] {
  const stage = (label: string, status: string, hint: string, extra: Data = {}): Preset => ({ label, type: "stage", hint, data: { label, status, hint, ...extra } });
  const ask = (label: string, hint: string): Preset => ({ label, type: "decision", hint, data: { label, mode: "manual" } });
  const auto = (label: string, field: string, op: string, value: string, hint: string): Preset => ({ label, type: "decision", hint, data: { label, mode: "auto", field, op, value } });
  const resolved: Record<TicketType, Data> = {
    incident: { entry: "resolutionCode,resolution", autoCloseDays: "3" },
    request: { entry: "resolutionCode,fulfillmentNotes", autoCloseDays: "3" },
    problem: { entry: "resolution", show: "resolution,lessons" },
    change: { show: "outcome,pir", require: "outcome,pir" },
  };
  const group: Data = mode === "itil" ? { show: "group", require: "group" } : { show: t === "change" ? "" : "skills" };
  const stages: Preset[] = [
    stage("Registrazione", "new", "Il ticket viene registrato con i dati iniziali"),
    stage("Triage", "in_progress", "Presa in carico, categorizzazione, prioritizzazione e assegnazione", { checklist: triageChecks(t), ...group }),
  ];
  if (t === "incident")
    stages.push(
      stage("Diagnosi", "in_progress", "Diagnosi iniziale del service desk", { show: "symptoms,workaround", require: "symptoms" }),
      stage("Procedura major incident", "in_progress", "Team di crisi e comunicazioni frequenti", { show: "affectedUsers,symptoms,workaround" }),
      ...(mode === "itil" ? [stage("Escalation 2° / 3° livello", "in_progress", "Escalation funzionale agli specialisti", { show: "level,group", entry: "escalationReason" })] : []),
      stage("Investigazione e diagnosi", "in_progress", "Analisi approfondita fino alla soluzione", { show: "symptoms,workaround,problem" }),
    );
  if (t === "request") stages.push(stage("Evasione", "in_progress", "Il gruppo di supporto evade la richiesta", { show: "fulfillmentNotes,neededBy" }));
  if (t === "problem")
    stages.push(
      stage("Analisi delle cause", "in_progress", "Ricerca della causa radice", { show: "rcaMethod,rootCause,workaround", require: "rcaMethod,rootCause" }),
      stage("Errore noto", "in_progress", "Causa nota e workaround nel KEDB", { show: "workaround,knownError", entry: "workaround" }),
      stage("In attesa del change", "pending", "La soluzione passa dal change collegato", { show: "change" }),
    );
  if (t === "change")
    stages.push(
      stage("Valutazione", "in_progress", "Impatto, rischio, piani di implementazione e rollback", {
        show: "impact,risk,implementationPlan,rollbackPlan,testPlan,downtime",
        require: "risk,implementationPlan,rollbackPlan",
      }),
      stage("Pianificato", "in_progress", "Approvato e pianificato nella finestra", { show: "plannedStart,plannedEnd,implementer", entry: "plannedStart,plannedEnd" }),
      stage("In implementazione", "in_progress", "Change in corso secondo il piano", { show: "implementer,rollbackPlan" }),
    );
  if (mode === "swarming") stages.push(stage("Nello sciame", "in_progress", "Lo sciame lavora il ticket insieme, guidato da un owner", { kind: "swarm" }));
  stages.push(
    stage("In attesa", "pending", "In attesa del richiedente o di terzi: SLA in pausa"),
    stage(t === "change" ? "Revisione" : "Risoluzione", t === "change" ? "in_progress" : "resolved", "Esito e conferma", resolved[t]),
    stage("Chiusura", "closed", "Ticket chiuso"),
    stage("Respinto", "closed", "Non approvato"),
    stage("Fase personalizzata", "in_progress", ""),
  );
  const conds: Preset[] = [];
  if (t === "incident")
    conds.push(
      ask("È una service request?", "L'agente risponde in triage"),
      auto("È un major incident?", "major", "eq", "yes", "Automatica: impatto e urgenza alti"),
      ask("Serve un'escalation funzionale?", "Verso 2° o 3° livello"),
      ask("Servono più informazioni?", "Dal richiedente o da terzi"),
    );
  if (t === "request") conds.push(auto("Richiede approvazione?", "approvalRequired", "eq", "yes", "Automatica: dipende dall'elemento del catalogo"));
  if (t === "problem") conds.push(ask("C'è un workaround?", "Diventa errore noto"), ask("Serve un change per la soluzione?", "Apre il change"));
  if (t === "change")
    conds.push(
      auto("È un change standard?", "changeType", "eq", "standard", "Automatica: pre-approvato"),
      auto("È un change di emergenza?", "changeType", "eq", "emergency", "Automatica: va all'ECAB"),
      auto("Il rischio è alto?", "risk", "eq", "high", "Automatica"),
    );
  conds.push(auto("Priorità critica o alta?", "priority", "lte", "2", "Automatica: P1 o P2"), ask("Domanda all'agente", "Sì o No, risponde chi lavora il ticket"));
  const convertTo = t === "request" ? "incident" : "request";
  const actions: Preset[] = [
    { label: "Approvazione del manager", type: "approval", hint: "Email con link e notifica; il ticket aspetta la risposta", data: { label: "Approvazione del responsabile", approver: "manager", message: "{{ticket.requester}} chiede: {{ticket.title}}. Approvi?" } },
    { label: "Email", type: "email", hint: "Al richiedente, all'assegnatario o a un indirizzo", data: { label: "Email al richiedente", to: "requester", subject: "Aggiornamento su {{ticket.key}}", body: "{{ticket.title}}\n\n{{ticket.link}}" } },
    { label: "Notifica", type: "notify", hint: "Nella campanella di Alveo", data: { label: "Notifica", to: "assignee", message: "{{ticket.key}} richiede attenzione" } },
    { label: "Assegna", type: "assign", hint: "A un agente o a un gruppo", data: { label: "Assegna", assignee: "", group: "" } },
    { label: "Imposta campo", type: "set_field", hint: "Priorità, categoria o un campo ITIL", data: { label: "Imposta campo", field: "priority", value: "2" } },
    { label: "Nota interna", type: "note", hint: "Scrive una nota sul ticket", data: { label: "Nota interna", body: "" } },
    { label: `Converti in ${typeLabel[convertTo]}`, type: "convert", hint: "Il ticket passa al processo dell'altro tipo", data: { label: `Evasione come ${typeLabel[convertTo]}`, to: convertTo } },
    {
      label: t === "problem" ? "Apri il change" : "Apri ticket collegato",
      type: "create_ticket",
      hint: "Crea un ticket collegato a questo",
      data:
        t === "problem"
          ? { label: "Apri il change", ticketType: "change", title: "Soluzione definitiva per {{ticket.key}}: {{ticket.title}}", linkField: "change", backField: "problem" }
          : t === "incident"
            ? { label: "Apri il problem", ticketType: "problem", title: "Causa di {{ticket.key}}: {{ticket.title}}", linkField: "problem", backField: "incidents" }
            : { label: "Apri ticket collegato", ticketType: "incident", title: "Collegato a {{ticket.key}}" },
    },
  ];
  return [
    { title: "Fasi", items: stages },
    { title: "Condizioni Sì / No", items: conds },
    { title: "Azioni", items: actions },
  ];
}

const coreFields: [string, string][] = [
  ["priority", "Priorità"],
  ["category", "Categoria"],
  ["requester", "Richiedente"],
  ["assignee", "Assegnatario"],
  ["title", "Titolo"],
];

const opNames: [string, string][] = [
  ["eq", "è uguale a"],
  ["neq", "è diverso da"],
  ["lte", "è minore o uguale a"],
  ["gte", "è maggiore o uguale a"],
  ["contains", "contiene"],
  ["empty", "è vuoto"],
  ["notempty", "è compilato"],
];

const list = (s?: string) => (s ?? "").split(",").map((x) => x.trim()).filter(Boolean);
const who = (v: string) =>
  v === "requester" ? "il richiedente" : v === "assignee" ? "l'assegnatario" : v === "admin" ? "il primo amministratore" : v === "manager" ? "il responsabile del richiedente" : v === "agents" ? "tutti gli agenti" : v?.startsWith("field:") ? `la persona del campo ${v.slice(6)}` : v || "?";

function summary(type: PNodeType, d: Data, fields: FieldDef[]): string {
  const fl = (k: string) => fields.find((f) => f.key === k)?.label ?? coreFields.find(([c]) => c === k)?.[1] ?? k;
  switch (type) {
    case "start":
      return "Il ticket entra nel processo da portale, email, telefono o evento";
    case "stage": {
      const parts = [statusName[d.status] ?? "?"];
      if (list(d.checklist).length) parts.push(`${list(d.checklist).length} controlli di triage`);
      const n = new Set([...list(d.show), ...list(d.require), ...list(d.entry)]).size;
      if (n) parts.push(`${n} campi`);
      if (d.autoCloseDays) parts.push(`chiude dopo ${d.autoCloseDays} gg`);
      if (d.auto === "yes") parts.push("prosegue da sola");
      return parts.join(" · ");
    }
    case "decision":
      return d.mode === "auto" ? `Automatica: ${fl(d.field)} ${opNames.find(([o]) => o === d.op)?.[1] ?? ""} ${d.value ?? ""}` : "Risponde l'agente";
    case "approval":
      return `Chiede a ${who(d.approver)}`;
    case "email":
      return `A ${who(d.to)}: «${d.subject ?? ""}»`;
    case "notify":
      return `A ${who(d.to)}`;
    case "assign":
      return [d.assignee && `a ${d.assignee}`, d.group && `gruppo ${d.group}`].filter(Boolean).join(", ") || "Scegli agente o gruppo";
    case "set_field":
      return `${fl(d.field)} = ${d.value ?? ""}`;
    case "note":
      return d.body || "Scrivi la nota";
    case "convert":
      return `Diventa ${typeLabel[d.to] ?? "?"} e segue il suo processo`;
    case "create_ticket":
      return `Apre un ${typeLabel[d.ticketType] ?? "ticket"} collegato`;
  }
}

function PCard({ type, data, selected }: NodeProps<FNode>) {
  const { fieldsCtx } = useDesigner();
  const m = meta[type];
  let Icon = m.icon;
  if (type === "stage" && list(data.checklist).length) Icon = ClipboardList;
  if (type === "stage" && data.kind === "swarm") Icon = Hexagon;
  const decision = type === "decision";
  return (
    <div
      className={`w-64 rounded-2xl bg-white text-left shadow-[0_10px_30px_-16px_rgb(14_19_36/0.45)] ring-1 transition ${selected ? "ring-2 ring-ink-950" : decision ? "ring-violet-200" : "ring-line"} ${
        type === "stage" && data.status === "closed" ? "bg-slate-50" : ""
      }`}
      data-testid={`pnode-${type}`}
    >
      {type !== "start" && <Handle type="target" position={Position.Top} className="!h-3 !w-3 !border-2 !border-white !bg-ink-700" />}
      <div className="flex items-center gap-2.5 px-3 pt-3">
        <span className={`grid h-8 w-8 shrink-0 place-items-center text-white ${m.tone} ${decision ? "rotate-45 rounded-md" : "rounded-xl"}`}>
          <Icon size={16} className={decision ? "-rotate-45" : ""} />
        </span>
        <div className="min-w-0">
          <p className="text-[10px] font-bold uppercase tracking-[0.12em] text-slate-400">
            {type === "stage" && list(data.checklist).length ? "Triage" : type === "stage" && data.kind === "swarm" ? "Sciame" : m.label}
          </p>
          <p className="truncate text-sm font-bold text-ink-950">{data.label || m.label}</p>
        </div>
      </div>
      <p className="line-clamp-2 px-3 pb-3 pt-1.5 text-xs leading-5 text-slate-500">{summary(type, data, fieldsCtx)}</p>
      {m.outs ? (
        <>
          <div className="flex justify-between border-t border-line px-3 py-1.5 text-[10px] font-bold uppercase tracking-wide">
            {m.outs.map((o) => (
              <span key={o.id} style={{ color: o.color }}>
                {o.label}
              </span>
            ))}
          </div>
          {m.outs.map((o, i) => (
            <Handle key={o.id} id={o.id} type="source" position={Position.Bottom} style={{ left: i === 0 ? "22%" : "78%", background: o.color }} className="!h-3 !w-3 !border-2 !border-white" />
          ))}
        </>
      ) : type === "convert" ? null : (
        <Handle type="source" position={Position.Bottom} className="!h-3 !w-3 !border-2 !border-white !bg-ink-700" />
      )}
    </div>
  );
}

// The field definitions reach the node cards through a module-level value:
// React Flow renders nodes outside this component's props.
let fieldsCtxValue: FieldDef[] = [];
const useDesigner = () => ({ fieldsCtx: fieldsCtxValue });

const nodeTypes = Object.fromEntries((Object.keys(meta) as PNodeType[]).map((t) => [t, PCard]));

function styleEdge(e: Edge, nodes: FNode[]): Edge {
  const src = nodes.find((n) => n.id === e.source);
  const b = meta[src?.type as PNodeType]?.outs?.find((o) => o.id === e.sourceHandle);
  const color = b?.color ?? "#8a92b2";
  return {
    ...e,
    type: "smoothstep",
    label: b?.label,
    labelStyle: { fill: color, fontWeight: 700, fontSize: 11 },
    labelBgStyle: { fill: "#fff" },
    style: { stroke: color, strokeWidth: 2 },
    markerEnd: { type: MarkerType.ArrowClosed, color },
  };
}

function toFlow(g: ProcessGraph): { nodes: FNode[]; edges: Edge[] } {
  const nodes: FNode[] = g.nodes.map((n) => ({ id: n.id, type: n.type, position: n.position, data: { ...n.data }, deletable: n.type !== "start" }));
  return { nodes, edges: g.edges.map((e) => styleEdge({ id: e.id, source: e.source, target: e.target, sourceHandle: e.sourceHandle || null }, nodes)) };
}

function toGraph(nodes: FNode[], edges: Edge[]): ProcessGraph {
  return {
    nodes: nodes.map((n) => ({ id: n.id, type: n.type as PNodeType, position: { x: Math.round(n.position.x), y: Math.round(n.position.y) }, data: n.data })),
    edges: edges.map((e) => ({ id: e.id, source: e.source, target: e.target, ...(e.sourceHandle ? { sourceHandle: e.sourceHandle } : {}) })),
  };
}

let seq = 0;
const newId = (t: string) => `${t === "stage" || t === "approval" || t === "convert" ? "f" : "n"}_${Date.now().toString(36)}${(seq++).toString(36)}`;

const types: TicketType[] = ["incident", "request", "problem", "change"];

export function ProcessDesigner({ type, mode }: { type: TicketType; mode: WorkflowMode }) {
  return (
    <ReactFlowProvider>
      <Designer key={`${type}-${mode}`} type={type} mode={mode} />
    </ReactFlowProvider>
  );
}

function Designer({ type, mode }: { type: TicketType; mode: WorkflowMode }) {
  const { toast, refreshMeta, workflows } = useStore();
  const [wf, setWf] = useState<Workflow | null>(null);
  const [nodes, setNodes, onNodesChange] = useNodesState<FNode>([]);
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>([]);
  const [saved, setSaved] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [confirmReset, setConfirmReset] = useState(false);
  const flow = useReactFlow();
  fieldsCtxValue = wf?.fields ?? [];

  const load = useCallback(
    (w: Workflow) => {
      const f = toFlow(w.graph);
      setWf(w);
      setNodes(f.nodes);
      setEdges(f.edges);
      setSaved(JSON.stringify(toGraph(f.nodes, f.edges)));
      setError("");
      window.setTimeout(() => flow.fitView({ padding: 0.15, maxZoom: 0.9 }), 60);
    },
    [flow, setEdges, setNodes],
  );

  useEffect(() => {
    api
      .process(type, mode)
      .then(load)
      .catch((e) => toast((e as Error).message, "error"));
  }, [type, mode, load, toast]);

  const graph = toGraph(nodes, edges);
  const dirty = !!wf && JSON.stringify(graph) !== saved;
  const selected = nodes.find((n) => n.selected);
  const groups = useMemo(() => presets(type, mode), [type, mode]);

  const onConnect = useCallback(
    (c: Connection) =>
      setEdges((es) => {
        // One link per exit of a condition or approval: a new one replaces it.
        const src = nodes.find((n) => n.id === c.source);
        const branched = !!meta[src?.type as PNodeType]?.outs;
        const kept = es.filter((e) => !(e.source === c.source && branched && (e.sourceHandle ?? null) === (c.sourceHandle ?? null)) && !(e.source === c.source && e.target === c.target && (e.sourceHandle ?? null) === (c.sourceHandle ?? null)));
        const single = src && src.type !== "stage" && !branched;
        return addEdge(styleEdge({ ...c, id: newId("e") }, nodes), single ? kept.filter((e) => e.source !== c.source) : kept);
      }),
    [nodes, setEdges],
  );

  const isValidConnection = useCallback((c: Connection | Edge) => c.source !== c.target && nodes.find((n) => n.id === c.target)?.type !== "start", [nodes]);

  const add = (p: Preset, at?: { x: number; y: number }) => {
    const from = !at ? selected : undefined;
    const position = at ?? (from ? { x: from.position.x, y: from.position.y + 160 } : { x: 0, y: (nodes.reduce((m, n) => Math.max(m, n.position.y), 0) || 0) + 160 });
    const n: FNode = { id: newId(p.type), type: p.type, position, data: { ...p.data }, selected: true };
    setNodes((ns) => [...ns.map((x) => ({ ...x, selected: false })), n]);
    if (from && from.type !== "convert") {
      const outs = meta[from.type as PNodeType].outs;
      const used = edges.filter((e) => e.source === from.id).map((e) => e.sourceHandle ?? null);
      const handle = outs ? outs.map((o) => o.id).find((h) => !used.includes(h)) : from.type === "stage" || used.length === 0 ? null : undefined;
      if (handle !== undefined) setEdges((es) => [...es, styleEdge({ id: newId("e"), source: from.id, target: n.id, sourceHandle: handle }, [...nodes, n])]);
    }
  };

  const onDrop = (e: DragEvent) => {
    e.preventDefault();
    const raw = e.dataTransfer.getData("application/alveo-block");
    if (!raw) return;
    const [g, i] = raw.split(":").map(Number);
    const p = groups[g]?.items[i];
    if (p) add(p, flow.screenToFlowPosition({ x: e.clientX - 128, y: e.clientY - 30 }));
  };

  const patch = (nid: string, d: Data) => setNodes((ns) => ns.map((n) => (n.id === nid ? { ...n, data: { ...n.data, ...d } } : n)));
  const remove = (nid: string) => {
    setNodes((ns) => ns.filter((n) => n.id !== nid));
    setEdges((es) => es.filter((e) => e.source !== nid && e.target !== nid));
  };

  const save = async () => {
    setBusy(true);
    try {
      const w = await api.saveProcess(type, mode, graph);
      setWf(w);
      setSaved(JSON.stringify(graph));
      setError("");
      toast("Processo salvato: fasi, form e passaggi dei ticket aggiornati");
      void refreshMeta();
    } catch (e) {
      setError((e as Error).message);
      toast((e as Error).message, "error");
    } finally {
      setBusy(false);
    }
  };

  const reset = async () => {
    setConfirmReset(false);
    try {
      load(await api.resetProcess(type, mode));
      toast("Processo ITIL predefinito ripristinato");
      void refreshMeta();
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };

  const active = workflows?.mode === mode;
  return (
    <div className="space-y-4">
      <Card className="flex flex-wrap items-center gap-3 p-3">
        <a href="#/admin/workflow" className="rounded-xl p-2 text-slate-500 hover:bg-canvas" aria-label="Torna ai workflow">
          <ArrowLeft size={18} />
        </a>
        <div className="min-w-0">
          <h1 className="text-lg font-extrabold tracking-tight">Processo {typeLabel[type]}</h1>
          <p className="text-xs text-slate-500">
            {mode === "itil" ? "ITIL base" : "Swarming"} · {wf?.custom ? "personalizzato" : "predefinito ITIL"}
            {!active && " · modello non attivo: si applica quando lo attivi"}
          </p>
        </div>
        <nav className="flex flex-wrap gap-1 rounded-xl bg-canvas p-1 text-xs font-bold" aria-label="Tipo di ticket">
          {types.map((t) => (
            <a
              key={t}
              href={`#/admin/workflow/processo/${t}/${mode}`}
              aria-current={t === type ? "page" : undefined}
              className={`rounded-lg px-2.5 py-1.5 ${t === type ? "bg-white text-ink-950 shadow-sm" : "text-slate-500 hover:text-ink-900"}`}
            >
              {typeLabel[t]}
            </a>
          ))}
        </nav>
        <nav className="flex gap-1 rounded-xl bg-canvas p-1 text-xs font-bold" aria-label="Modello">
          {(["itil", "swarming"] as const).map((m) => (
            <a
              key={m}
              href={`#/admin/workflow/processo/${type}/${m}`}
              aria-current={m === mode ? "page" : undefined}
              className={`rounded-lg px-2.5 py-1.5 ${m === mode ? "bg-white text-ink-950 shadow-sm" : "text-slate-500 hover:text-ink-900"}`}
            >
              {m === "itil" ? "ITIL base" : "Swarming"}
            </a>
          ))}
        </nav>
        <div className="ml-auto flex gap-2">
          {confirmReset ? (
            <Button variant="secondary" onClick={() => void reset()}>
              <RotateCcw size={15} /> Conferma ripristino
            </Button>
          ) : (
            <Button variant="ghost" onClick={() => setConfirmReset(true)} disabled={!wf}>
              <RotateCcw size={15} /> Ripristina predefinito
            </Button>
          )}
          <Button onClick={() => void save()} disabled={busy || !wf || !dirty}>
            {busy ? "Salvataggio…" : dirty ? "Salva processo" : "Salvato"}
          </Button>
        </div>
      </Card>
      {error && (
        <p className="rounded-xl bg-rose-50 p-3 text-sm font-semibold text-rose-800" role="alert">
          {error}
        </p>
      )}

      <div className="grid gap-4 xl:grid-cols-[13rem_1fr_22rem]">
        <Card className="max-h-[78vh] overflow-y-auto p-3">
          {groups.map((g, gi) => (
            <div key={g.title} className="mb-3">
              <p className="px-1 pb-2 text-[10px] font-bold uppercase tracking-[0.14em] text-slate-400">{g.title}</p>
              <div className="flex gap-2 overflow-x-auto pb-1 xl:flex-col xl:overflow-visible">
                {g.items.map((p, i) => {
                  const m = meta[p.type];
                  const Icon = p.type === "stage" && p.data.checklist ? ClipboardList : p.type === "stage" && p.data.kind === "swarm" ? Hexagon : m.icon;
                  return (
                    <button
                      key={p.label}
                      type="button"
                      draggable
                      onDragStart={(e) => {
                        e.dataTransfer.setData("application/alveo-block", `${gi}:${i}`);
                        e.dataTransfer.effectAllowed = "move";
                      }}
                      onClick={() => add(p)}
                      title={p.hint}
                      className="flex shrink-0 items-center gap-2 rounded-xl bg-canvas px-2.5 py-2 text-left text-xs font-semibold ring-1 ring-line transition hover:bg-white hover:ring-slate-300"
                    >
                      <span className={`grid h-6 w-6 shrink-0 place-items-center rounded-lg text-white ${m.tone}`}>
                        <Icon size={13} />
                      </span>
                      {p.label}
                    </button>
                  );
                })}
              </div>
            </div>
          ))}
          <p className="hidden px-1 text-[11px] leading-4 text-slate-400 xl:block">
            Trascina un blocco sulla tela o cliccalo per aggiungerlo dopo quello selezionato. Collega le uscite tirando dai pallini; Canc elimina.
          </p>
        </Card>

        <Card className="relative h-[78vh] min-h-[460px] overflow-hidden">
          <div className="h-full w-full" onDragOver={(e) => e.preventDefault()} onDrop={onDrop} aria-label="Tela del processo">
            <ReactFlow
              nodes={nodes}
              edges={edges}
              nodeTypes={nodeTypes}
              onNodesChange={onNodesChange}
              onEdgesChange={onEdgesChange}
              onConnect={onConnect}
              isValidConnection={isValidConnection}
              deleteKeyCode={["Backspace", "Delete"]}
              proOptions={{ hideAttribution: true }}
              minZoom={0.2}
              maxZoom={1.5}
            >
              <Background variant={BackgroundVariant.Dots} gap={18} size={1.4} color="#d5d9e8" />
              <Controls showInteractive={false} />
              <MiniMap pannable zoomable className="!hidden md:!block" />
            </ReactFlow>
          </div>
        </Card>

        <Card className="max-h-[78vh] overflow-y-auto p-4">
          {selected && wf ? (
            <Properties key={selected.id} node={selected} wf={wf} patch={(d) => patch(selected.id, d)} remove={() => remove(selected.id)} />
          ) : (
            wf && <FormPreview wf={wf} nodes={nodes} edges={edges} />
          )}
        </Card>
      </div>
    </div>
  );
}

/** What the process makes of the forms, recomputed as the drawing changes. */
function FormPreview({ wf, nodes, edges }: { wf: Workflow; nodes: FNode[]; edges: Edge[] }) {
  const label = (k: string) => wf.fields.find((f) => f.key === k)?.label ?? k;
  const startEdge = edges.find((e) => nodes.find((n) => n.id === e.source)?.type === "start");
  const first = nodes.find((n) => n.id === startEdge?.target);
  const stages = nodes.filter((n) => n.type === "stage").sort((a, b) => a.position.y - b.position.y || a.position.x - b.position.x);
  return (
    <div className="space-y-4 text-sm">
      <div>
        <p className="font-bold text-ink-950">Effetto sui form</p>
        <p className="mt-1 text-xs text-slate-500">Seleziona un blocco per configurarlo. Qui sotto, quello che il processo chiede nei form dei ticket {wf.label}.</p>
      </div>
      <div className="rounded-xl bg-volt-50/60 p-3 ring-1 ring-volt-100" aria-label="Form di apertura">
        <p className="text-[11px] font-bold uppercase tracking-wider text-volt-700">Form di apertura · {first?.data.label ?? "collega l'ingresso"}</p>
        <p className="mt-1 text-xs">{first ? list(first.data.show).map(label).join(", ") || "Solo titolo e descrizione" : "—"}</p>
      </div>
      <ul className="space-y-2">
        {stages.map((s) => {
          const req = list(s.data.require);
          const entry = list(s.data.entry);
          const show = list(s.data.show).filter((k) => !req.includes(k) && !entry.includes(k));
          return (
            <li key={s.id} className="rounded-xl bg-canvas p-3 text-xs">
              <p className="font-bold">{s.data.label}</p>
              {list(s.data.checklist).length > 0 && <p className="mt-0.5 text-slate-600">Triage: {list(s.data.checklist).map((c) => checkLabel[c]).join(", ")}</p>}
              {entry.length > 0 && <p className="mt-0.5 text-flare-600">Per entrare: {entry.map(label).join(", ")}</p>}
              {req.length > 0 && <p className="mt-0.5 text-rose-700">Per completare: {req.map(label).join(", ")}</p>}
              {show.length > 0 && <p className="mt-0.5 text-slate-500">Mostra: {show.map(label).join(", ")}</p>}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

function Field({ label, children, hint }: { label: string; children: ReactNode; hint?: string }) {
  return (
    <label className="block text-xs font-semibold text-slate-600">
      {label}
      <div className="mt-1">{children}</div>
      {hint && <span className="mt-1 block font-normal text-slate-400">{hint}</span>}
    </label>
  );
}

function Person({ value, onChange, label, extra = [] }: { value: string; onChange: (v: string) => void; label: string; extra?: [string, string][] }) {
  const { people } = useStore();
  const fixed: [string, string][] = [["requester", "Richiedente del ticket"], ["assignee", "Assegnatario del ticket"], ["manager", "Responsabile del richiedente (dalla rubrica)"], ["admin", "Primo amministratore"], ...extra];
  const known = fixed.some(([v]) => v === value);
  const kind = known ? value : "address";
  return (
    <Field label={label}>
      <select className={inputClass} value={kind} onChange={(e) => onChange(e.target.value === "address" ? "" : e.target.value)}>
        {fixed.map(([v, l]) => (
          <option key={v} value={v}>
            {l}
          </option>
        ))}
        <option value="address">Una persona o un indirizzo</option>
      </select>
      {kind === "address" && (
        <>
          <input className={`${inputClass} mt-2`} list="designer-people" type="email" placeholder="nome@azienda.it" value={value} onChange={(e) => onChange(e.target.value)} />
          <datalist id="designer-people">
            {people.filter((p) => p.active).map((p) => (
              <option key={p.id} value={p.email}>
                {p.name}
              </option>
            ))}
          </datalist>
        </>
      )}
    </Field>
  );
}

function Properties({ node, wf, patch, remove }: { node: FNode; wf: Workflow; patch: (d: Data) => void; remove: () => void }) {
  const { categories, people } = useStore();
  const d = node.data;
  const type = node.type as PNodeType;
  const m = meta[type];
  const Icon = m.icon;
  const text = (k: string, label: string, placeholder = "", hint?: string) => (
    <Field label={label} hint={hint}>
      <input className={inputClass} placeholder={placeholder} value={d[k] ?? ""} onChange={(e) => patch({ [k]: e.target.value })} />
    </Field>
  );
  const area = (k: string, label: string, placeholder = "") => (
    <Field label={label}>
      <textarea className={`${inputClass} min-h-24`} placeholder={placeholder} value={d[k] ?? ""} onChange={(e) => patch({ [k]: e.target.value })} />
    </Field>
  );
  const select = (k: string, label: string, opts: [string, string][], hint?: string) => (
    <Field label={label} hint={hint}>
      <select className={inputClass} value={d[k] ?? ""} onChange={(e) => patch({ [k]: e.target.value })}>
        {opts.map(([v, l]) => (
          <option key={v} value={v}>
            {l}
          </option>
        ))}
      </select>
    </Field>
  );
  const fieldOpts: [string, string][] = [...coreFields, ...wf.fields.map((f) => [f.key, f.label] as [string, string])];
  const valueInput = (fieldKey: string, k = "value") => {
    const def = wf.fields.find((f) => f.key === fieldKey);
    if (fieldKey === "priority")
      return select(k, "Valore", [
        ["1", "P1 · critica"],
        ["2", "P2 · alta"],
        ["3", "P3 · media"],
        ["4", "P4 · bassa"],
      ]);
    if (fieldKey === "category") return select(k, "Valore", [["", "—"], ...categories.filter((c) => c.active).map((c) => [c.name, c.name] as [string, string])]);
    if (def?.kind === "select") return select(k, "Valore", [["", "—"], ...(def.options ?? []).map((o) => [o.value, o.label] as [string, string])]);
    if (def?.kind === "bool")
      return select(k, "Valore", [
        ["yes", "Sì"],
        ["no", "No"],
      ]);
    return text(k, "Valore");
  };

  let body: ReactNode = null;
  switch (type) {
    case "start":
      body = <p className="text-xs text-slate-500">Il punto da cui ogni ticket {wf.label} entra nel processo. Collegalo alla prima fase: i suoi campi formano il form di apertura.</p>;
      break;
    case "stage": {
      const show = list(d.show);
      const req = list(d.require);
      const entry = list(d.entry);
      const toggle = (k: string, key: "show" | "require" | "entry") => {
        const cur = list(d[key]);
        patch({ [key]: (cur.includes(k) ? cur.filter((x) => x !== k) : [...cur, k]).join(",") });
      };
      const checks = list(d.checklist);
      body = (
        <>
          {select("status", "Stato del ciclo di vita", Object.entries(statusName), "Guida lo SLA: «In attesa» lo mette in pausa, risolto e chiuso lo fermano")}
          {text("hint", "Istruzioni per gli agenti")}
          {select("kind", "Tipo di fase", [
            ["", "Normale"],
            ["swarm", "Sciame: owner ed esperti insieme"],
          ])}
          <Field label="Controlli di triage" hint="Il ticket lascia la fase solo quando sono tutti fatti">
            <div className="grid grid-cols-2 gap-1">
              {Object.entries(checkLabel)
                .filter(([c]) => c !== "priority" || wf.fields.some((f) => f.key === "impact"))
                .map(([c, l]) => (
                  <label key={c} className="flex items-center gap-1.5 font-normal">
                    <input type="checkbox" checked={checks.includes(c)} onChange={() => patch({ checklist: (checks.includes(c) ? checks.filter((x) => x !== c) : [...checks, c]).join(",") })} />
                    {l.replace(" (impatto e urgenza)", "")}
                  </label>
                ))}
            </div>
          </Field>
          <div className="grid grid-cols-2 gap-2">
            {select("auto", "Avanzamento", [
              ["", "Lo decide l'agente"],
              ["yes", "Prosegue da sola quando è completa"],
            ])}
            {text("autoCloseDays", "Chiusura automatica (giorni)", "es. 3")}
          </div>
          <div>
            <p className="text-xs font-semibold text-slate-600">Campi ITIL della fase</p>
            <table className="mt-1 w-full text-[11px]" aria-label="Campi della fase">
              <thead>
                <tr className="text-left text-slate-400">
                  <th className="py-1 font-semibold">Campo</th>
                  <th className="w-10 text-center font-semibold" title="Mostrato nella fase">Vedi</th>
                  <th className="w-10 text-center font-semibold" title="Obbligatorio per entrare nella fase">Entra</th>
                  <th className="w-10 text-center font-semibold" title="Obbligatorio per completare la fase">Esce</th>
                </tr>
              </thead>
              <tbody>
                {wf.fields.map((f) => (
                  <tr key={f.key} className="border-t border-line">
                    <td className="py-1 pr-1">{f.label}</td>
                    {(["show", "entry", "require"] as const).map((k) => (
                      <td key={k} className="text-center">
                        <input
                          type="checkbox"
                          aria-label={`${f.label}: ${k === "show" ? "mostra" : k === "entry" ? "per entrare" : "per completare"}`}
                          checked={(k === "show" ? show : k === "entry" ? entry : req).includes(f.key)}
                          onChange={() => toggle(f.key, k)}
                        />
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      );
      break;
    }
    case "decision": {
      const f = d.field ?? "priority";
      body = (
        <>
          {select("mode", "Chi risponde", [
            ["manual", "L'agente, con Sì o No sul ticket"],
            ["auto", "Il sistema, verificando un campo"],
          ])}
          {d.mode === "auto" && (
            <>
              {select("field", "Campo", fieldOpts)}
              {select("op", "Confronto", opNames)}
              {d.op !== "empty" && d.op !== "notempty" && valueInput(f)}
            </>
          )}
        </>
      );
      break;
    }
    case "approval":
      body = (
        <>
          <Person label="Chi approva" value={d.approver ?? ""} onChange={(v) => patch({ approver: v })} extra={wf.fields.filter((x) => x.kind === "person").map((x) => [`field:${x.key}`, `Persona del campo «${x.label}»`])} />
          {area("message", "Messaggio a chi approva")}
          <p className="text-xs text-slate-500">Parte un'email con il link per rispondere senza accedere e una notifica in Alveo. Il ticket resta in attesa con lo SLA in pausa.</p>
        </>
      );
      break;
    case "email":
      body = (
        <>
          <Person label="Destinatario" value={d.to ?? ""} onChange={(v) => patch({ to: v })} />
          {text("subject", "Oggetto")}
          {area("body", "Testo")}
        </>
      );
      break;
    case "notify":
      body = (
        <>
          <Person label="Destinatario" value={d.to ?? ""} onChange={(v) => patch({ to: v })} extra={[["agents", "Tutti gli agenti"]]} />
          {area("message", "Messaggio")}
        </>
      );
      break;
    case "assign":
      body = (
        <>
          {select("assignee", "Agente", [["", "—"], ...people.filter((p) => p.active && p.role !== "requester").map((p) => [p.name, `${p.name} · ${p.team}`] as [string, string])])}
          {wf.fields.some((x) => x.key === "group") &&
            select("group", "Gruppo", [["", "—"], ...[...new Set(people.filter((p) => p.active && p.team && p.role !== "requester").map((p) => p.team))].map((t) => [t, t] as [string, string])])}
        </>
      );
      break;
    case "set_field":
      body = (
        <>
          {select("field", "Campo", fieldOpts.filter(([k]) => !["requester", "assignee", "title"].includes(k)))}
          {valueInput(d.field ?? "priority")}
        </>
      );
      break;
    case "note":
      body = area("body", "Testo della nota");
      break;
    case "convert":
      body = (
        <>
          {select(
            "to",
            "Diventa",
            types.filter((t) => t !== wf.type).map((t) => [t, typeLabel[t]] as [string, string]),
          )}
          <p className="text-xs text-slate-500">Il ticket mantiene numero, storia e dati e continua nel processo del nuovo tipo, dalla sua prima fase.</p>
        </>
      );
      break;
    case "create_ticket": {
      const links = wf.fields.filter((x) => x.kind === "ticket" || x.kind === "tickets");
      body = (
        <>
          {select("ticketType", "Tipo da aprire", types.map((t) => [t, typeLabel[t]] as [string, string]))}
          {text("title", "Titolo", "", "Puoi usare {{ticket.key}} e {{ticket.title}}")}
          {select("linkField", "Salva il codice nel campo", [["", "—"], ...links.map((x) => [x.key, x.label] as [string, string])])}
        </>
      );
      break;
    }
  }
  return (
    <div className="space-y-4">
      <div className="flex items-center gap-2.5">
        <span className={`grid h-9 w-9 place-items-center rounded-xl text-white ${m.tone}`}>
          <Icon size={17} />
        </span>
        <div>
          <p className="font-bold text-ink-950">{m.label}</p>
          <p className="text-xs text-slate-500">{summary(type, d, wf.fields)}</p>
        </div>
      </div>
      {text("label", type === "decision" ? "Domanda" : "Nome del blocco")}
      {body}
      {type !== "start" && (
        <Button variant="secondary" className="w-full" onClick={remove}>
          <Trash2 size={15} /> Elimina blocco
        </Button>
      )}
      {(type === "email" || type === "notify" || type === "approval" || type === "note") && (
        <p className="rounded-xl bg-canvas p-3 text-[11px] leading-5 text-slate-500">
          Nei testi: {"{{ticket.key}} {{ticket.title}} {{ticket.requester}} {{ticket.priority}} {{ticket.link}} {{approval.by}} {{approval.comment}}"}
        </p>
      )}
    </div>
  );
}
