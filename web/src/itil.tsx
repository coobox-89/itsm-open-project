import { useId } from "react";
import type { FieldDef, PNode, ProcessGraph, Stage, Ticket, Workflow } from "./api";
import { useStore } from "./store";
import { inputClass } from "./ui";

// ITIL fields and process navigation shared by the new-ticket form, the
// ticket page and the process designer.

export const checkLabel: Record<string, string> = {
  ack: "Preso in carico",
  category: "Categorizzato",
  priority: "Prioritizzato (impatto e urgenza)",
  assignee: "Assegnato",
};

export function checkDone(c: string, t: Pick<Ticket, "fields" | "category" | "assignee">): boolean {
  switch (c) {
    case "ack":
      return !!t.fields.acknowledgedBy;
    case "category":
      return !!t.category && t.category !== "Altro";
    case "priority":
      return !!t.fields.impact && !!t.fields.urgency;
    case "assignee":
      return !!t.assignee;
  }
  return true;
}

const labelOf = (wf: Workflow, k: string) => wf.fields.find((f) => f.key === k)?.label ?? k;

/** What still keeps the ticket in its stage: triage checks and required fields. */
export function missing(wf: Workflow, s: Stage, t: Ticket): string[] {
  const out = s.checklist.filter((c) => !checkDone(c, t)).map((c) => checkLabel[c]);
  return out.concat(s.require.filter((k) => !(t.fields[k] ?? "").trim()).map((k) => labelOf(wf, k)));
}

export function missingEntry(s: Stage, fields: Record<string, string>): string[] {
  return s.entry.filter((k) => !(fields[k] ?? "").trim());
}

/** Mirrors the server's check of an automatic decision. */
export function evaluate(t: Ticket, field: string, op: string, value: string): boolean {
  const core: Record<string, string> = {
    type: t.type,
    priority: String(t.priority),
    category: t.category,
    requester: t.requester,
    title: t.title,
    assignee: t.assignee,
    description: t.description,
  };
  const g = (field in core ? core[field] : t.fields[field] ?? "").trim().toLowerCase();
  const v = (value ?? "").trim().toLowerCase();
  switch (op) {
    case "eq":
      return g === v;
    case "neq":
      return g !== v;
    case "contains":
      return v !== "" && g.includes(v);
    case "empty":
      return g === "";
    case "notempty":
      return g !== "";
    case "lte":
    case "gte": {
      const a = parseFloat(g);
      const b = parseFloat(v);
      if (Number.isNaN(a) || Number.isNaN(b)) return false;
      return op === "lte" ? a <= b : a >= b;
    }
  }
  return false;
}

export const isStop = (t: string) => t === "stage" || t === "approval" || t === "convert";

/** A way out of the current stage, as the agent sees it. */
export type Choice =
  | { kind: "stop"; node: PNode; actions: PNode[]; autos: { node: PNode; yes: boolean }[] }
  | { kind: "ask"; node: PNode; actions: PNode[]; autos: { node: PNode; yes: boolean }[]; yes: Choice; no: Choice }
  | { kind: "dead" };

export function explore(g: ProcessGraph, from: string, t: Ticket, depth = 0): Choice {
  const node = g.nodes.find((n) => n.id === from);
  if (!node || depth > 60) return { kind: "dead" };
  if (isStop(node.type)) return { kind: "stop", node, actions: [], autos: [] };
  const out = (h?: string) => g.edges.filter((e) => e.source === node.id && (h === undefined || e.sourceHandle === h));
  const prepend = (c: Choice, f: (c: Exclude<Choice, { kind: "dead" }>) => void): Choice => {
    if (c.kind !== "dead") f(c);
    return c;
  };
  if (node.type === "decision") {
    if (node.data.mode === "auto") {
      const yes = evaluate(t, node.data.field, node.data.op, node.data.value);
      const next = out(yes ? "yes" : "no")[0];
      if (!next) return { kind: "dead" };
      return prepend(explore(g, next.target, t, depth + 1), (c) => c.autos.unshift({ node, yes }));
    }
    const y = out("yes")[0];
    const n = out("no")[0];
    return {
      kind: "ask",
      node,
      actions: [],
      autos: [],
      yes: y ? explore(g, y.target, t, depth + 1) : { kind: "dead" },
      no: n ? explore(g, n.target, t, depth + 1) : { kind: "dead" },
    };
  }
  const next = out()[0];
  if (!next) return { kind: "dead" };
  let sim = t;
  if (node.type === "set_field" && node.data.field !== "priority" && node.data.field !== "category") {
    sim = { ...t, fields: { ...t.fields, [node.data.field]: node.data.value } };
  }
  return prepend(explore(g, next.target, sim, depth + 1), (c) => c.actions.unshift(node));
}

export function choicesFrom(wf: Workflow, t: Ticket): Choice[] {
  return wf.graph.edges
    .filter((e) => e.source === t.stage)
    .map((e) => explore(wf.graph, e.target, t))
    .filter((c) => c.kind !== "dead" && !(c.kind === "stop" && c.node.id === t.stage));
}

export const actionText = (n: PNode): string => {
  const who = (v: string) =>
    v === "requester" ? "al richiedente" : v === "assignee" ? "all'assegnatario" : v === "admin" ? "al responsabile" : v === "agents" ? "agli agenti" : v?.startsWith("field:") ? "alla persona indicata nel ticket" : `a ${v}`;
  switch (n.type) {
    case "email":
      return `email ${who(n.data.to)}`;
    case "notify":
      return `notifica ${who(n.data.to)}`;
    case "assign":
      return `assegna ${n.data.assignee ? `a ${n.data.assignee}` : ""}${n.data.group ? ` al gruppo ${n.data.group}` : ""}`;
    case "set_field":
      return `${n.data.label || "imposta un campo"}`;
    case "note":
      return "nota interna";
    case "create_ticket":
      return n.data.label || "apre un ticket collegato";
  }
  return n.data.label || n.type;
};

export function groupsOf(people: { team: string; active: boolean; role: string }[]): string[] {
  return [...new Set(people.filter((p) => p.active && p.role !== "requester" && p.team).map((p) => p.team))].sort();
}

/** One ITIL field, as an input of its kind. */
export function FieldInput({
  def,
  value,
  onChange,
  required,
  compact = false,
}: {
  def: FieldDef;
  value: string;
  onChange: (v: string) => void;
  required?: boolean;
  compact?: boolean;
}) {
  const { people } = useStore();
  const id = `f-${def.key}-${useId().replace(/:/g, "")}`;
  const cls = `${inputClass} mt-1.5`;
  let input;
  switch (def.kind) {
    case "textarea":
      input = <textarea id={id} rows={compact ? 2 : 3} className={cls} value={value} onChange={(e) => onChange(e.target.value)} />;
      break;
    case "select":
      input = (
        <select id={id} className={cls} value={value} onChange={(e) => onChange(e.target.value)}>
          <option value="">—</option>
          {def.options?.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      );
      break;
    case "bool":
      input = (
        <select id={id} className={cls} value={value} onChange={(e) => onChange(e.target.value)}>
          <option value="">—</option>
          <option value="yes">Sì</option>
          <option value="no">No</option>
        </select>
      );
      break;
    case "group":
      input = (
        <select id={id} className={cls} value={value} onChange={(e) => onChange(e.target.value)}>
          <option value="">—</option>
          {groupsOf(people).map((g) => (
            <option key={g}>{g}</option>
          ))}
          {value && !groupsOf(people).includes(value) && <option>{value}</option>}
        </select>
      );
      break;
    case "person":
      input = (
        <select id={id} className={cls} value={value} onChange={(e) => onChange(e.target.value)}>
          <option value="">—</option>
          {people
            .filter((p) => p.active && p.role !== "requester")
            .map((p) => (
              <option key={p.id} value={p.name}>
                {p.name} · {p.team}
              </option>
            ))}
          {value && !people.some((p) => p.name === value) && <option>{value}</option>}
        </select>
      );
      break;
    case "number":
      input = <input id={id} type="number" min={0} className={cls} value={value} onChange={(e) => onChange(e.target.value)} />;
      break;
    case "date":
      input = <input id={id} type="date" className={cls} value={value} onChange={(e) => onChange(e.target.value)} />;
      break;
    case "datetime":
      input = <input id={id} type="datetime-local" className={cls} value={value.slice(0, 16)} onChange={(e) => onChange(e.target.value)} />;
      break;
    default:
      input = (
        <input
          id={id}
          className={cls}
          value={value}
          placeholder={def.kind === "ticket" ? "Es. PRB-12" : def.kind === "tickets" ? "Es. INC-3, INC-8" : ""}
          onChange={(e) => onChange(e.target.value)}
        />
      );
  }
  return (
    <div className={def.kind === "textarea" && !compact ? "sm:col-span-2" : ""}>
      <label htmlFor={id} className="block text-sm font-semibold">
        {def.label}
        {required && <span className="ml-1 text-flare-500" title="Obbligatorio per proseguire">*</span>}
      </label>
      {input}
      {def.help && !compact && <p className="mt-1 text-[11px] text-slate-500">{def.help}</p>}
    </div>
  );
}

/** Shows a stored value in words. */
export function fieldText(def: FieldDef | undefined, v: string): string {
  if (!def) return v;
  if (def.kind === "bool") return v === "yes" ? "Sì" : v === "no" ? "No" : v;
  if (def.kind === "select") return def.options?.find((o) => o.value === v)?.label ?? v;
  if (def.kind === "datetime") return v.replace("T", " ").slice(0, 16);
  return v;
}

export const matrix = (impact: number, urgency: number) => {
  const s = impact + urgency;
  return s <= 2 ? 1 : s === 3 ? 2 : s === 4 ? 3 : 4;
};
