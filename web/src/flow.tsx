import { Bell, Bot, BrainCircuit, CheckCircle2, Clock3, Flag, GitBranch, Mail, SlidersHorizontal, StickyNote, UserCheck, UserPlus, XCircle, Zap, type LucideIcon } from "lucide-react";
import type { AutomationRun, NodeType } from "./api";
import { formatDate, timeAgo } from "./ui";

// The steps of the workflow editor and the history of their runs. Kept apart
// from the canvas so that pages showing runs do not load the editor.

type Data = Record<string, string>;

interface Meta {
  label: string;
  icon: LucideIcon;
  tone: string;
  hint: string;
  outs?: { id: string; label: string; color: string }[];
  defaults: Data;
}

export const nodeMeta: Record<NodeType, Meta> = {
  trigger: { label: "Avvio", icon: Zap, tone: "bg-amber-500", hint: "Quando parte il workflow", defaults: { event: "created" } },
  condition: {
    label: "Condizione",
    icon: GitBranch,
    tone: "bg-violet-500",
    hint: "Se… allora, altrimenti",
    outs: [
      { id: "yes", label: "Sì", color: "#12b76a" },
      { id: "no", label: "No", color: "#f04438" },
    ],
    defaults: { field: "priority", op: "lte", value: "2" },
  },
  approval: {
    label: "Approvazione",
    icon: UserCheck,
    tone: "bg-flare-500",
    hint: "Chiede il via libera via email e notifica",
    outs: [
      { id: "approved", label: "Approvata", color: "#12b76a" },
      { id: "rejected", label: "Respinta", color: "#f04438" },
    ],
    defaults: { approverName: "", approverEmail: "", message: "" },
  },
  email: { label: "Invia email", icon: Mail, tone: "bg-volt-500", hint: "Al richiedente, all'assegnatario o a un indirizzo", defaults: { to: "requester", subject: "", body: "" } },
  notify: { label: "Notifica", icon: Bell, tone: "bg-sky-500", hint: "Messaggio nella campanella di Alveo", defaults: { to: "assignee", message: "" } },
  set_stage: { label: "Cambia fase", icon: Flag, tone: "bg-emerald-500", hint: "Sposta il ticket nel suo workflow", defaults: { stage: "" } },
  set_field: { label: "Cambia campo", icon: SlidersHorizontal, tone: "bg-teal-500", hint: "Priorità o categoria", defaults: { field: "priority", value: "2" } },
  assign: { label: "Assegna", icon: UserPlus, tone: "bg-indigo-500", hint: "A un agente del service desk", defaults: { assignee: "" } },
  note: { label: "Nota interna", icon: StickyNote, tone: "bg-slate-500", hint: "Scrive una nota sul ticket", defaults: { body: "" } },
  ai: { label: "Agente AI", icon: Bot, tone: "bg-gradient-to-br from-volt-500 to-[#7a5af8]", hint: "L'assistente classifica, riassume o risponde", defaults: { task: "triage", instructions: "" } },
  ai_decision: {
    label: "Decisione AI",
    icon: BrainCircuit,
    tone: "bg-gradient-to-br from-[#7a5af8] to-[#ff2e7e]",
    hint: "L'assistente risponde sì o no a una domanda",
    outs: [
      { id: "yes", label: "Sì", color: "#12b76a" },
      { id: "no", label: "No", color: "#f04438" },
    ],
    defaults: { question: "", instructions: "" },
  },
};

export const aiTasks: Record<string, string> = {
  triage: "Classifica: categoria e priorità",
  summary: "Riassunto in una nota interna",
  draft: "Bozza di risposta in una nota interna",
  reply: "Risposta inviata al richiedente",
  ask: "Istruzioni libere: risultato in una nota",
};

const runTone = {
  waiting: { label: "In attesa", icon: Clock3, cls: "bg-amber-50 text-amber-800 ring-amber-200" },
  running: { label: "In corso", icon: Clock3, cls: "bg-volt-50 text-volt-700 ring-volt-100" },
  done: { label: "Completata", icon: CheckCircle2, cls: "bg-emerald-50 text-emerald-700 ring-emerald-200" },
  failed: { label: "Con errori", icon: XCircle, cls: "bg-rose-50 text-rose-700 ring-rose-200" },
} as const;

export function RunList({ runs, showAutomation = false }: { runs: AutomationRun[]; showAutomation?: boolean }) {
  return (
    <ul className="divide-y divide-line">
      {runs.map((r) => {
        const t = runTone[r.status];
        const Icon = t.icon;
        return (
          <li key={r.id} className="py-3">
            <details>
              <summary className="flex cursor-pointer list-none flex-wrap items-center gap-2 text-sm">
                <span className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-semibold ring-1 ${t.cls}`}>
                  <Icon size={12} /> {t.label}
                </span>
                {showAutomation ? <span className="font-semibold">{r.automation}</span> : <a href={`#/ticket/${r.ticketId}`} className="font-semibold text-volt-600 hover:underline">{r.ticketKey}</a>}
                <span className="text-xs text-slate-500">{timeAgo(r.startedAt)}</span>
                <span className="ml-auto text-xs text-slate-400">{r.log.length} passi</span>
              </summary>
              <ol className="mt-2 space-y-1 border-l-2 border-line pl-3">
                {r.log.map((e, i) => (
                  <li key={i} className="text-xs">
                    <span className={e.ok ? "text-emerald-600" : "text-rose-600"}>{e.ok ? "✓" : "✕"}</span> <span className="font-semibold">{e.label}</span>{" "}
                    <span className="text-slate-500">{e.message}</span> <span className="text-slate-400">· {formatDate(e.at)}</span>
                  </li>
                ))}
              </ol>
            </details>
          </li>
        );
      })}
    </ul>
  );
}

