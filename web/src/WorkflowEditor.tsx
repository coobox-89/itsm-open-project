import { useCallback, useEffect, useMemo, useState, type DragEvent, type ReactNode } from "react";
import {
  Background,
  BackgroundVariant,
  Controls,
  Handle,
  MarkerType,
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
import { ArrowLeft, Trash2 } from "lucide-react";
import { api, type AutomationRun, type FlowGraph, type NodeType } from "./api";
import { RunList, aiTasks, nodeMeta } from "./flow";
import { go } from "./nav";
import { typeLabel, useStore } from "./store";
import { Button, Card, inputClass } from "./ui";

type Data = Record<string, string>;
type FNode = Node<Data, NodeType>;

const palette: NodeType[] = ["condition", "approval", "email", "notify", "set_stage", "set_field", "assign", "note", "ai", "ai_decision"];

const fieldLabel: Record<string, string> = { type: "Tipo", priority: "Priorità", category: "Categoria", requester: "Richiedente", title: "Titolo", stage: "Fase" };
const opLabel = (field: string, op: string, value: string) => {
  if (field === "priority") return ({ eq: `è P${value}`, neq: `non è P${value}`, lte: `è P${value} o più urgente`, gte: `è P${value} o meno urgente` } as Record<string, string>)[op] ?? "";
  return ({ eq: "è", neq: "non è", contains: "contiene" } as Record<string, string>)[op] ?? "";
};
const who = (v: string) => (v === "requester" ? "al richiedente" : v === "assignee" ? "all'assegnatario" : v ? `a ${v}` : "");

function useStageLabels() {
  const { workflows } = useStore();
  return useMemo(() => {
    const m: Record<string, string> = {};
    for (const w of workflows?.items ?? []) for (const s of w.stages) m[s.key] ??= s.label;
    return m;
  }, [workflows]);
}

function summary(type: NodeType, d: Data, stages: Record<string, string>): string {
  switch (type) {
    case "trigger": {
      const what = d.ticketType ? typeLabel[d.ticketType] : "ticket";
      const base =
        d.event === "stage_changed"
          ? `Un ${what} passa ${d.stage ? `a «${stages[d.stage] ?? d.stage}»` : "di fase"}`
          : d.event === "assigned"
            ? `Un ${what} viene assegnato`
            : d.event === "commented"
              ? `Arriva una risposta ${d.from === "requester" ? "del richiedente" : d.from === "agent" ? "del service desk" : ""} su un ${what}`
              : d.event === "sla_at_risk"
                ? `Lo SLA di un ${what} è a rischio`
                : d.event === "sla_breached"
                  ? `Lo SLA di un ${what} scade`
                  : d.event === "idle"
                    ? `Un ${what} aperto resta fermo ${d.hours || "?"} ore${d.stage ? ` in «${stages[d.stage] ?? d.stage}»` : ""}`
                    : `Si apre un ${what}`;
      return base + (d.category ? ` · ${d.category}` : "");
    }
    case "condition": {
      const v = d.field === "type" ? typeLabel[d.value ?? ""] ?? d.value : d.field === "stage" ? stages[d.value ?? ""] ?? d.value : d.value;
      return `${fieldLabel[d.field ?? ""] ?? "?"} ${opLabel(d.field ?? "", d.op ?? "", d.value ?? "")}${d.field === "priority" ? "" : ` «${v ?? ""}»`}`;
    }
    case "approval":
      return d.approverEmail ? `Chiede a ${d.approverName || d.approverEmail}` : "Scegli chi approva";
    case "email":
      return d.subject ? `«${d.subject}» ${who(d.to ?? "")}` : "Scrivi oggetto e testo";
    case "notify":
      return d.message ? `${who(d.to ?? "")}: ${d.message}` : "Scrivi il messaggio";
    case "set_stage":
      return d.stage ? `Passa a «${stages[d.stage] ?? d.stage}»` : "Scegli la fase";
    case "set_field":
      return d.field === "category" ? `Categoria: ${d.value || "?"}` : `Priorità: P${d.value || "?"}`;
    case "assign":
      return d.assignee ? `A ${d.assignee}` : "Scegli l'agente";
    case "note":
      return d.body || "Scrivi la nota";
    case "ai":
      return aiTasks[d.task ?? ""] ?? "Scegli il compito";
    case "ai_decision":
      return d.question ? `«${d.question}»` : "Scrivi la domanda";
  }
}

function FlowCard({ type, data, selected }: NodeProps<FNode>) {
  const m = nodeMeta[type];
  const stages = useStageLabels();
  const Icon = m.icon;
  return (
    <div
      className={`w-60 rounded-2xl bg-white text-left shadow-[0_10px_30px_-16px_rgb(14_19_36/0.45)] ring-1 transition ${selected ? "ring-2 ring-ink-950" : "ring-line"}`}
      data-testid={`node-${type}`}
    >
      {type !== "trigger" && <Handle type="target" position={Position.Top} className="!h-3 !w-3 !border-2 !border-white !bg-ink-700" />}
      <div className="flex items-center gap-2.5 px-3 pt-3">
        <span className={`grid h-8 w-8 shrink-0 place-items-center rounded-xl text-white ${m.tone}`}>
          <Icon size={16} />
        </span>
        <div className="min-w-0">
          <p className="text-[10px] font-bold uppercase tracking-[0.12em] text-slate-400">{m.label}</p>
          <p className="truncate text-sm font-bold text-ink-950">{data.label || m.label}</p>
        </div>
      </div>
      <p className="line-clamp-2 px-3 pb-3 pt-1.5 text-xs leading-5 text-slate-500">{summary(type, data, stages)}</p>
      {m.outs ? (
        <div className="flex justify-between border-t border-line px-3 py-1.5 text-[10px] font-bold uppercase tracking-wide">
          {m.outs.map((o) => (
            <span key={o.id} style={{ color: o.color }}>
              {o.label}
            </span>
          ))}
        </div>
      ) : null}
      {m.outs ? (
        m.outs.map((o, i) => (
          <Handle
            key={o.id}
            id={o.id}
            type="source"
            position={Position.Bottom}
            style={{ left: i === 0 ? "22%" : "78%", background: o.color }}
            className="!h-3 !w-3 !border-2 !border-white"
          />
        ))
      ) : (
        <Handle type="source" position={Position.Bottom} className="!h-3 !w-3 !border-2 !border-white !bg-ink-700" />
      )}
    </div>
  );
}

const nodeTypes = Object.fromEntries((Object.keys(nodeMeta) as NodeType[]).map((t) => [t, FlowCard]));

const branchOf = (type: string | undefined, handle: string | null | undefined) => nodeMeta[type as NodeType]?.outs?.find((o) => o.id === handle);

function styleEdge(e: Edge, nodes: FNode[]): Edge {
  const src = nodes.find((n) => n.id === e.source);
  const b = branchOf(src?.type, e.sourceHandle);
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

function toFlow(g: FlowGraph): { nodes: FNode[]; edges: Edge[] } {
  const nodes: FNode[] = g.nodes.map((n) => ({ id: n.id, type: n.type, position: n.position, data: { ...n.data }, deletable: n.type !== "trigger" }));
  return { nodes, edges: g.edges.map((e) => styleEdge({ id: e.id, source: e.source, target: e.target, sourceHandle: e.sourceHandle || null }, nodes)) };
}

function toGraph(nodes: FNode[], edges: Edge[]): FlowGraph {
  return {
    nodes: nodes.map((n) => ({ id: n.id, type: n.type as NodeType, position: { x: Math.round(n.position.x), y: Math.round(n.position.y) }, data: n.data })),
    edges: edges.map((e) => ({ id: e.id, source: e.source, target: e.target, ...(e.sourceHandle ? { sourceHandle: e.sourceHandle } : {}) })),
  };
}

export const emptyGraph = (): FlowGraph => ({
  nodes: [{ id: "start", type: "trigger", position: { x: 0, y: 0 }, data: { label: "Avvio", event: "created" } }],
  edges: [],
});

let seq = 0;
const newId = (t: string) => `${t}-${Date.now().toString(36)}${(seq++).toString(36)}`;

export function WorkflowEditor({ id }: { id: string }) {
  return (
    <ReactFlowProvider>
      <Editor id={id} />
    </ReactFlowProvider>
  );
}

function Editor({ id }: { id: string }) {
  const { toast } = useStore();
  const isNew = id === "nuovo" || id.startsWith("nuovo?");
  const [loaded, setLoaded] = useState(false);
  const [autoId, setAutoId] = useState(isNew ? "" : id);
  const [name, setName] = useState("");
  const [enabled, setEnabled] = useState(false);
  const [nodes, setNodes, onNodesChange] = useNodesState<FNode>([]);
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>([]);
  const [saved, setSaved] = useState("");
  const [busy, setBusy] = useState(false);
  const [runs, setRuns] = useState<AutomationRun[] | null>(null);
  const flow = useReactFlow();

  const load = useCallback(
    (n: string, en: boolean, g: FlowGraph) => {
      const f = toFlow(g);
      setName(n);
      setEnabled(en);
      setNodes(f.nodes);
      setEdges(f.edges);
      setSaved(JSON.stringify({ n, en, g: toGraph(f.nodes, f.edges) }));
      setLoaded(true);
      window.setTimeout(() => flow.fitView({ padding: 0.2, maxZoom: 1 }), 50);
    },
    [flow, setEdges, setNodes],
  );

  useEffect(() => {
    if (isNew) {
      const tpl = new URLSearchParams(id.split("?")[1] ?? "").get("modello");
      if (tpl) {
        api
          .automationTemplates()
          .then((ts) => {
            const t = ts.find((x) => x.key === tpl);
            load(t?.name ?? "", false, t?.graph ?? emptyGraph());
          })
          .catch((e) => toast((e as Error).message, "error"));
      } else load("", false, emptyGraph());
      return;
    }
    api
      .automations()
      .then((list) => {
        const a = list.find((x) => x.id === id);
        if (!a) {
          toast("Workflow non trovato", "error");
          go("/admin/workflow");
          return;
        }
        load(a.name, a.enabled, a.graph);
      })
      .catch((e) => toast((e as Error).message, "error"));
    api.automationRuns(id).then(setRuns).catch(() => setRuns([]));
  }, [id, isNew, load, toast]);

  const graph = toGraph(nodes, edges);
  const dirty = loaded && JSON.stringify({ n: name, en: enabled, g: graph }) !== saved;
  const selected = nodes.find((n) => n.selected);

  const onConnect = useCallback(
    (c: Connection) =>
      setEdges((es) => {
        // One link per exit: a new connection replaces the old one.
        const kept = es.filter((e) => !(e.source === c.source && (e.sourceHandle ?? null) === (c.sourceHandle ?? null) && e.target === c.target));
        return addEdge(styleEdge({ ...c, id: newId("e") }, nodes), kept);
      }),
    [nodes, setEdges],
  );

  const isValidConnection = useCallback(
    (c: Connection | Edge) => c.source !== c.target && nodes.find((n) => n.id === c.target)?.type !== "trigger",
    [nodes],
  );

  const add = (type: NodeType, at?: { x: number; y: number }) => {
    const from = !at ? selected ?? nodes[nodes.length - 1] : undefined;
    const position = at ?? (from ? { x: from.position.x, y: from.position.y + 170 } : { x: 0, y: 0 });
    const n: FNode = { id: newId(type), type, position, data: { label: nodeMeta[type].label, ...nodeMeta[type].defaults }, selected: true };
    setNodes((ns) => [...ns.map((x) => ({ ...x, selected: false })), n]);
    if (from) {
      // Link the new step after the selected one, on its first free exit.
      const outs = nodeMeta[from.type as NodeType].outs;
      const used = edges.filter((e) => e.source === from.id).map((e) => e.sourceHandle ?? null);
      const handle = outs ? outs.map((o) => o.id).find((h) => !used.includes(h)) : used.length === 0 ? null : undefined;
      if (handle !== undefined) setEdges((es) => [...es, styleEdge({ id: newId("e"), source: from.id, target: n.id, sourceHandle: handle }, [...nodes, n])]);
    }
  };

  const onDrop = (e: DragEvent) => {
    e.preventDefault();
    const type = e.dataTransfer.getData("application/alveo-node") as NodeType;
    if (!nodeMeta[type]) return;
    add(type, flow.screenToFlowPosition({ x: e.clientX - 120, y: e.clientY - 30 }));
  };

  const patch = (nid: string, d: Data) => setNodes((ns) => ns.map((n) => (n.id === nid ? { ...n, data: { ...n.data, ...d } } : n)));
  const remove = (nid: string) => {
    setNodes((ns) => ns.filter((n) => n.id !== nid));
    setEdges((es) => es.filter((e) => e.source !== nid && e.target !== nid));
  };

  const save = async (en = enabled) => {
    setBusy(true);
    try {
      const a = await api.saveAutomation({ name, enabled: en, graph }, autoId || undefined);
      setEnabled(a.enabled);
      setSaved(JSON.stringify({ n: a.name, en: a.enabled, g: graph }));
      toast(a.enabled ? "Workflow salvato e attivo" : "Bozza salvata");
      if (!autoId) {
        setAutoId(a.id);
        history.replaceState(null, "", `#/admin/workflow/${a.id}`);
        setRuns([]);
      }
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy(false);
    }
  };

  const del = async () => {
    if (!autoId) return go("/admin/workflow");
    try {
      await api.deleteAutomation(autoId);
      toast("Workflow eliminato");
      go("/admin/workflow");
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };

  return (
    <div className="space-y-4">
      <Card className="flex flex-wrap items-center gap-3 p-3">
        <a href="#/admin/workflow" className="rounded-xl p-2 text-slate-500 hover:bg-canvas" aria-label="Torna ai workflow">
          <ArrowLeft size={18} />
        </a>
        <input
          className={`${inputClass} min-w-0 flex-1 font-bold sm:max-w-sm`}
          placeholder="Nome del workflow, es. Richiesta asset aziendale"
          aria-label="Nome del workflow"
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <label className="flex items-center gap-2 text-sm font-semibold">
          <button
            type="button"
            role="switch"
            aria-checked={enabled}
            aria-label="Attivo"
            onClick={() => setEnabled(!enabled)}
            className={`relative h-6 w-11 shrink-0 rounded-full transition ${enabled ? "bg-gradient-to-r from-emerald-500 to-teal-500" : "bg-slate-300"}`}
          >
            <span className={`absolute top-0.5 h-5 w-5 rounded-full bg-white shadow transition-all ${enabled ? "left-[22px]" : "left-0.5"}`} />
          </button>
          {enabled ? "Attivo" : "Bozza"}
        </label>
        <div className="ml-auto flex gap-2">
          <Button variant="ghost" onClick={() => void del()} aria-label="Elimina workflow">
            <Trash2 size={16} />
          </Button>
          <Button onClick={() => void save()} disabled={busy || !loaded || (!dirty && !!autoId)}>
            {busy ? "Salvataggio…" : dirty || !autoId ? "Salva workflow" : "Salvato"}
          </Button>
        </div>
      </Card>

      <div className="grid gap-4 xl:grid-cols-[11rem_1fr_20rem]">
        <Card className="p-3">
          <p className="px-1 pb-2 text-[10px] font-bold uppercase tracking-[0.14em] text-slate-400">Aggiungi un passo</p>
          <div className="flex gap-2 overflow-x-auto pb-1 xl:flex-col xl:overflow-visible">
            {palette.map((t) => {
              const m = nodeMeta[t];
              const Icon = m.icon;
              return (
                <button
                  key={t}
                  type="button"
                  draggable
                  onDragStart={(e) => {
                    e.dataTransfer.setData("application/alveo-node", t);
                    e.dataTransfer.effectAllowed = "move";
                  }}
                  onClick={() => add(t)}
                  title={m.hint}
                  className="flex shrink-0 items-center gap-2 rounded-xl bg-canvas px-2.5 py-2 text-left text-xs font-semibold ring-1 ring-line transition hover:bg-white hover:ring-slate-300"
                >
                  <span className={`grid h-6 w-6 place-items-center rounded-lg text-white ${m.tone}`}>
                    <Icon size={13} />
                  </span>
                  {m.label}
                </button>
              );
            })}
          </div>
          <p className="mt-3 hidden px-1 text-[11px] leading-4 text-slate-400 xl:block">
            Trascina un passo sulla tela o cliccalo per aggiungerlo dopo quello selezionato. Collega le uscite tirando dai pallini.
          </p>
        </Card>

        <Card className="relative h-[68vh] min-h-[420px] overflow-hidden">
          <div className="h-full w-full" onDragOver={(e) => e.preventDefault()} onDrop={onDrop} aria-label="Tela del workflow">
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
              minZoom={0.3}
              maxZoom={1.5}
            >
              <Background variant={BackgroundVariant.Dots} gap={18} size={1.4} color="#d5d9e8" />
              <Controls showInteractive={false} />
            </ReactFlow>
          </div>
        </Card>

        <Card className="p-4">
          {selected ? (
            <Properties key={selected.id} node={selected} patch={(d) => patch(selected.id, d)} remove={() => remove(selected.id)} nodes={nodes} />
          ) : (
            <div className="text-sm text-slate-500">
              <p className="font-bold text-ink-950">Seleziona un passo</p>
              <p className="mt-1">Clicca un nodo della tela per configurarlo. Ogni passo fa davvero quello che dice: le email partono, le approvazioni aspettano la risposta.</p>
              <Placeholders />
            </div>
          )}
        </Card>
      </div>

      {autoId && <Runs runs={runs} />}
    </div>
  );
}

function Placeholders() {
  return (
    <div className="mt-4 rounded-xl bg-canvas p-3 text-xs leading-5">
      <p className="font-semibold text-ink-950">Campi da inserire nei testi</p>
      <p className="mt-1 text-slate-500">
        {["ticket.key", "ticket.title", "ticket.requester", "ticket.category", "ticket.priority", "ticket.link", "approval.decision", "approval.comment", "approval.by", "ai.answer"].map((k) => (
          <code key={k} className="mr-1 inline-block rounded bg-white px-1 ring-1 ring-line">{`{{${k}}}`}</code>
        ))}
      </p>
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

function Recipient({ value, onChange, label }: { value: string; onChange: (v: string) => void; label: string }) {
  const kind = value === "requester" || value === "assignee" ? value : "address";
  return (
    <Field label={label}>
      <select className={inputClass} value={kind} onChange={(e) => onChange(e.target.value === "address" ? "" : e.target.value)}>
        <option value="requester">Richiedente del ticket</option>
        <option value="assignee">Assegnatario del ticket</option>
        <option value="address">Un indirizzo email</option>
      </select>
      {kind === "address" && (
        <input className={`${inputClass} mt-2`} type="email" placeholder="nome@azienda.it" value={value} onChange={(e) => onChange(e.target.value)} />
      )}
    </Field>
  );
}

function Properties({ node, patch, remove, nodes }: { node: FNode; patch: (d: Data) => void; remove: () => void; nodes: FNode[] }) {
  const { categories, people, workflows } = useStore();
  const d = node.data;
  const type = node.type as NodeType;
  const m = nodeMeta[type];
  const trigger = nodes.find((n) => n.type === "trigger");
  const ticketType = trigger?.data.ticketType ?? "";
  const stageOptions = useMemo(() => {
    const ws = (workflows?.items ?? []).filter((w) => !ticketType || w.type === ticketType);
    const seen = new Map<string, string>();
    for (const w of ws) for (const s of w.stages) if (!seen.has(s.key)) seen.set(s.key, ticketType ? s.label : `${s.label}`);
    return [...seen.entries()];
  }, [workflows, ticketType]);
  const agents = people.filter((p) => p.active && p.role !== "requester");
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
  const prios: [string, string][] = [
    ["1", "P1 · critica"],
    ["2", "P2 · alta"],
    ["3", "P3 · media"],
    ["4", "P4 · bassa"],
  ];
  const types: [string, string][] = Object.entries(typeLabel);
  const cats: [string, string][] = categories.filter((c) => c.active).map((c) => [c.name, c.name]);

  let body: ReactNode = null;
  switch (type) {
    case "trigger":
      body = (
        <>
          {select("event", "Quando", [
            ["created", "Si apre un ticket"],
            ["stage_changed", "Un ticket cambia fase"],
            ["assigned", "Un ticket viene assegnato"],
            ["commented", "Arriva una risposta sul ticket"],
            ["sla_at_risk", "Lo SLA diventa a rischio"],
            ["sla_breached", "Lo SLA scade"],
            ["idle", "Un ticket resta fermo per un tempo"],
          ])}
          {d.event === "idle" &&
            text("hours", "Dopo quante ore senza attività", "48", "Ore di calendario. Riparte a ogni nuova modifica del ticket: utile per solleciti al richiedente, escalation, chiusura automatica.")}
          {d.event === "commented" &&
            select("from", "Da chi", [
              ["", "Da chiunque"],
              ["requester", "Dal richiedente"],
              ["agent", "Dal service desk"],
            ])}
          {select("ticketType", "Tipo di ticket", [["", "Qualsiasi tipo"], ...types])}
          {select("category", "Categoria", [["", "Qualsiasi categoria"], ...cats])}
          {d.event === "stage_changed" && select("stage", "Nuova fase", [["", "Qualsiasi fase"], ...stageOptions])}
          {d.event === "idle" && select("stage", "Solo nella fase", [["", "Qualsiasi fase aperta"], ...stageOptions])}
        </>
      );
      break;
    case "condition": {
      const f = d.field ?? "priority";
      const ops: [string, string][] =
        f === "priority"
          ? [
              ["lte", "è almeno (più urgente o uguale)"],
              ["gte", "è al massimo (meno urgente o uguale)"],
              ["eq", "è uguale a"],
              ["neq", "è diversa da"],
            ]
          : [
              ["eq", "è"],
              ["neq", "non è"],
              ...(f === "title" || f === "requester" ? ([["contains", "contiene"]] as [string, string][]) : []),
            ];
      body = (
        <>
          <Field label="Se il campo">
            <select
              className={inputClass}
              value={f}
              onChange={(e) => {
                const nf = e.target.value;
                patch({ field: nf, op: nf === "priority" ? "lte" : "eq", value: nf === "priority" ? "2" : nf === "type" ? "request" : nf === "category" ? cats[0]?.[0] ?? "" : "" });
              }}
            >
              {Object.entries(fieldLabel).map(([v, l]) => (
                <option key={v} value={v}>
                  {l}
                </option>
              ))}
            </select>
          </Field>
          {select("op", "Confronto", ops)}
          {f === "priority"
            ? select("value", "Valore", prios)
            : f === "type"
              ? select("value", "Valore", types)
              : f === "category"
                ? select("value", "Valore", cats)
                : f === "stage"
                  ? select("value", "Valore", stageOptions)
                  : text("value", "Valore", f === "requester" ? "Es. Anna Rossi" : "Es. laptop")}
          <p className="text-xs text-slate-500">Collega l'uscita verde (Sì) e quella rossa (No) ai passi successivi.</p>
        </>
      );
      break;
    }
    case "approval":
      body = (
        <>
          <Field label="Scegli dalla rubrica">
            <select
              className={inputClass}
              value={people.find((p) => p.email.toLowerCase() === (d.approverEmail ?? "").toLowerCase())?.id ?? ""}
              onChange={(e) => {
                const p = people.find((x) => x.id === e.target.value);
                if (p) patch({ approverName: p.name, approverEmail: p.email });
              }}
            >
              <option value="">Un'altra persona</option>
              {people
                .filter((p) => p.active)
                .map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name} · {p.team || p.email}
                  </option>
                ))}
            </select>
          </Field>
          {text("approverName", "Nome di chi approva", "Es. Giulia Ferri")}
          {text("approverEmail", "Email di chi approva", "manager@azienda.it", "Riceve un'email con il link per approvare e una notifica in Alveo.")}
          {area("message", "Messaggio", "Es. {{ticket.requester}} chiede un nuovo portatile. Approvi?")}
          <p className="text-xs text-slate-500">Il workflow attende la risposta e continua dall'uscita Approvata o Respinta.</p>
        </>
      );
      break;
    case "email":
      body = (
        <>
          <Recipient label="Destinatario" value={d.to ?? ""} onChange={(v) => patch({ to: v })} />
          {text("subject", "Oggetto", "Es. {{ticket.key}} approvata")}
          {area("body", "Testo", "Es. La tua richiesta è stata approvata da {{approval.by}}.")}
        </>
      );
      break;
    case "notify":
      body = (
        <>
          <Recipient label="Destinatario" value={d.to ?? ""} onChange={(v) => patch({ to: v })} />
          {area("message", "Messaggio", "Es. Nuova richiesta {{ticket.key}} da evadere")}
        </>
      );
      break;
    case "set_stage":
      body = select("stage", "Nuova fase", [["", "Scegli…"], ...stageOptions], ticketType ? undefined : "Scegli il tipo di ticket nell'avvio per vedere solo le sue fasi. Il passaggio deve essere consentito dal workflow.");
      break;
    case "set_field":
      body = (
        <>
          <Field label="Campo">
            <select className={inputClass} value={d.field ?? "priority"} onChange={(e) => patch({ field: e.target.value, value: e.target.value === "priority" ? "2" : cats[0]?.[0] ?? "" })}>
              <option value="priority">Priorità</option>
              <option value="category">Categoria</option>
            </select>
          </Field>
          {d.field === "category" ? select("value", "Nuova categoria", cats) : select("value", "Nuova priorità", prios)}
        </>
      );
      break;
    case "assign":
      body = select("assignee", "Agente", [["", "Scegli…"], ...agents.map((p): [string, string] => [p.name, `${p.name}${p.team ? ` · ${p.team}` : ""}`])]);
      break;
    case "note":
      body = area("body", "Testo della nota", "Es. Approvazione chiesta a {{approval.by}}");
      break;
    case "ai":
      body = (
        <>
          {select("task", "Compito", Object.entries(aiTasks))}
          {area("instructions", d.task === "ask" ? "Istruzioni" : "Istruzioni aggiuntive (facoltative)", d.task === "ask" ? "Es. Elenca i passi già provati dal richiedente" : "Es. Dai del lei e cita il codice del ticket")}
          <p className="rounded-xl bg-volt-50 p-3 text-xs text-volt-800">
            Usa il provider AI configurato in Console admin; verso i provider esterni i dati personali sono mascherati. Il risultato è anche in {"{{ai.answer}}"} per i passi successivi.
            {d.task === "reply" && " Attenzione: la risposta parte al richiedente senza revisione."}
          </p>
        </>
      );
      break;
    case "ai_decision":
      body = (
        <>
          {text("question", "Domanda", "Es. Il guasto blocca più persone?")}
          {area("instructions", "Istruzioni aggiuntive (facoltative)", "Es. Considera bloccante anche un singolo dirigente")}
          <p className="rounded-xl bg-volt-50 p-3 text-xs text-volt-800">Il flusso prosegue sull'uscita Sì o No secondo la risposta; il motivo è in {"{{ai.answer}}"}.</p>
        </>
      );
      break;
  }

  const Icon = m.icon;
  return (
    <div className="space-y-3">
      <div className="flex items-center gap-2.5">
        <span className={`grid h-9 w-9 place-items-center rounded-xl text-white ${m.tone}`}>
          <Icon size={17} />
        </span>
        <div>
          <p className="font-bold">{m.label}</p>
          <p className="text-xs text-slate-500">{m.hint}</p>
        </div>
      </div>
      {text("label", "Nome del passo")}
      {body}
      {type !== "trigger" && (
        <Button variant="secondary" className="w-full" onClick={remove}>
          <Trash2 size={15} /> Elimina passo
        </Button>
      )}
      <Placeholders />
    </div>
  );
}

function Runs({ runs }: { runs: AutomationRun[] | null }) {
  return (
    <Card className="p-5">
      <h2 className="text-base font-bold">Esecuzioni</h2>
      <p className="text-sm text-slate-500">Ogni volta che il workflow parte su un ticket, con l'esito di ogni passo.</p>
      {!runs ? <div className="ai-shimmer mt-4 h-20 rounded-xl" /> : runs.length === 0 ? <p className="mt-4 text-sm text-slate-500">Ancora nessuna esecuzione.</p> : <RunList runs={runs} />}
    </Card>
  );
}
