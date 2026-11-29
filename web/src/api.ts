export type SLAState = "ok" | "at_risk" | "breached" | "paused" | "met";
export type XLABand = "good" | "warning" | "critical" | "unknown";
export type Status = "new" | "in_progress" | "pending" | "resolved" | "closed";
export type Role = "admin" | "agent" | "requester";

export interface Ticket {
  id: string;
  key: string;
  type: "incident" | "request";
  title: string;
  description: string;
  requester: string;
  category: string;
  priority: number;
  status: Status;
  assignee: string;
  reopened: number;
  createdAt: string;
  updatedAt: string;
  resolvedAt?: string;
  history: { status: Status; at: string }[];
  comments?: Comment[];
  sla: {
    state: SLAState;
    targetMinutes: number;
    elapsedMinutes: number;
    remainingMinutes: number;
    percent: number;
    dueAt?: string;
  };
  xla: { score: number | null; band: XLABand; measured: number };
  survey?: { csat?: number; ces?: number; comment: string };
}

export interface Comment {
  id: string;
  author: string;
  kind: "reply" | "note";
  body: string;
  createdAt: string;
}

export interface Suggestion {
  interactionId: string;
  suggestion: {
    summary: string;
    category: string;
    priority: number;
    draft: string;
    why: string;
    sentiment: number;
  };
  meta: {
    provider: string;
    model: string;
    promptVersion: string;
    redactions: number;
    latencyMs: number;
    fallback: boolean;
  };
  warning?: string;
}

export interface Session {
  authenticated: boolean;
  devMode: boolean;
  demo?: boolean;
  user: { name: string; role?: Role };
  organization?: string;
  aiEnabled: boolean;
  assistantEnabled?: boolean;
  suggestOnNew?: boolean;
}

export interface Category {
  id: string;
  name: string;
  description: string;
  color: string;
  active: boolean;
  tickets: number;
}

export interface Person {
  id: string;
  name: string;
  email: string;
  role: Role;
  team: string;
  skills: string[];
  active: boolean;
  open: number;
}

export interface Settings {
  organization: string;
  hours: { timezone: string; start: string; end: string; workdays: number[]; nationalHolidays: boolean };
  sla: { p1: number; p2: number; p3: number; p4: number };
  xla: { csat: number; ces: number; sentiment: number; reopenPenalty: number; good: number; warning: number };
  assistant: { enabled: boolean; redaction: boolean; humanReview: boolean; suggestOnNew: boolean };
  updatedAt?: string;
}

export interface AuditEvent {
  id: number;
  actor: string;
  action: string;
  entity: string;
  entityId: string;
  data: Record<string, unknown>;
  at: string;
  hash: string;
}

export interface SystemInfo {
  version: string;
  aiProvider: string;
  aiModel: string;
  aiEnabled: boolean;
  providers: string[];
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(`/api/v1${path}`, {
    method,
    headers: body === undefined ? {} : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!res.ok) {
    let msg = `Errore ${res.status}`;
    try {
      msg = (await res.json()).error ?? msg;
    } catch {
      /* body was not JSON */
    }
    throw new Error(msg);
  }
  return res.status === 204 ? (undefined as T) : res.json();
}

type Items<T> = { items: T[] };
type CategoryInput = Pick<Category, "name" | "description" | "color" | "active">;
type PersonInput = Pick<Person, "name" | "email" | "role" | "team" | "skills" | "active">;

export const api = {
  session: () => call<Session>("GET", "/session"),
  list: () => call<Items<Ticket>>("GET", "/tickets?limit=200").then((r) => r.items),
  get: (id: string) => call<Ticket>("GET", `/tickets/${id}`),
  create: (t: { type: string; title: string; description: string; requester: string; category?: string; priority?: number; assignee?: string }) =>
    call<Ticket>("POST", "/tickets", t),
  update: (id: string, u: { status?: Status; priority?: number; category?: string; assignee?: string }) =>
    call<Ticket>("PATCH", `/tickets/${id}`, u),
  suggest: (id: string) => call<Suggestion>("POST", `/tickets/${id}/suggestions`),
  decide: (interactionId: string, decision: "accepted" | "edited" | "discarded") =>
    call<void>("POST", `/ai-interactions/${interactionId}/decision`, { decision }),
  comment: (id: string, c: { kind: "reply" | "note"; body: string }) => call<Ticket>("POST", `/tickets/${id}/comments`, c),
  survey: (id: string, s: { csat?: number; ces?: number; comment: string }) => call<Ticket>("POST", `/tickets/${id}/survey`, s),

  categories: () => call<Items<Category>>("GET", "/categories").then((r) => r.items),
  people: () => call<Items<Person>>("GET", "/people").then((r) => r.items),

  settings: () => call<Settings>("GET", "/admin/settings"),
  saveSettings: (s: Settings) => call<Settings>("PUT", "/admin/settings", s),
  saveCategory: (c: CategoryInput, id?: string) =>
    id ? call<Category>("PUT", `/admin/categories/${id}`, c) : call<Category>("POST", "/admin/categories", c),
  deleteCategory: (id: string) => call<void>("DELETE", `/admin/categories/${id}`),
  savePerson: (p: PersonInput, id?: string) => (id ? call<Person>("PUT", `/admin/people/${id}`, p) : call<Person>("POST", "/admin/people", p)),
  audit: () => call<Items<AuditEvent>>("GET", "/admin/audit?limit=80").then((r) => r.items),
  system: () => call<SystemInfo>("GET", "/admin/system"),
};
