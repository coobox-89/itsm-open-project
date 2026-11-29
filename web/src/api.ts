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
  aiSource: "tenant" | "installation" | "none";
  secretsReady: boolean;
  installAI: string;
  installAIModel: string;
}

export interface AIProviderInfo {
  id: string;
  label: string;
  short: string;
  tint: string;
  tag: string;
  blurb: string;
  cost: string;
  keyUrl: string;
  site: string;
  keyPrefix: string;
  steps: string[];
  suggestions: string[];
  requiresKey: boolean;
  requiresBaseUrl: boolean;
  selfHosted: boolean;
}

export interface AIConnection {
  id: string;
  provider: string;
  providerLabel: string;
  label: string;
  keyHint: string;
  hasKey: boolean;
  baseUrl: string;
  model: string;
  active: boolean;
  createdAt: string;
  updatedAt: string;
  lastTestAt: string | null;
  lastTestOk: boolean | null;
  lastTestMsg: string;
}

export interface AIConnectionInput {
  provider: string;
  label: string;
  apiKey: string;
  clearKey?: boolean;
  baseUrl: string;
  model: string;
  active: boolean;
}

export interface AITestResult {
  ok: boolean;
  message: string;
  latencyMs: number;
  connection: AIConnection;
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
  aiProviders: () => call<Items<AIProviderInfo>>("GET", "/admin/ai/providers").then((r) => r.items),
  aiConnections: () => call<Items<AIConnection>>("GET", "/admin/ai/connections").then((r) => r.items),
  saveAIConnection: (c: AIConnectionInput, id?: string) =>
    id ? call<AIConnection>("PUT", `/admin/ai/connections/${id}`, c) : call<AIConnection>("POST", "/admin/ai/connections", c),
  deleteAIConnection: (id: string) => call<void>("DELETE", `/admin/ai/connections/${id}`),
  testAIConnection: (id: string) => call<AITestResult>("POST", `/admin/ai/connections/${id}/test`),
  activateAI: (id: string) => call<Items<AIConnection>>("POST", "/admin/ai/active", { id }).then((r) => r.items),
};
