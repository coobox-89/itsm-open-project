export type SLAState = "ok" | "at_risk" | "breached" | "paused" | "met";
export type XLABand = "good" | "warning" | "critical" | "unknown";
export type Status = "new" | "in_progress" | "pending" | "resolved" | "closed";
export type Role = "admin" | "agent" | "requester";
export type TicketType = "incident" | "request" | "problem" | "change";
export type WorkflowMode = "itil" | "swarming";

export interface Stage {
  key: string;
  label: string;
  status: Status;
  hint: string;
  next: string[];
  swarm?: boolean;
  kind?: "triage" | "swarm" | "approval";
  show: string[];
  require: string[];
  entry: string[];
  checklist: string[];
  auto?: boolean;
  autoCloseDays?: number;
}
export type FieldKind = "text" | "textarea" | "select" | "bool" | "number" | "date" | "datetime" | "group" | "person" | "ticket" | "tickets" | "system";
export interface FieldDef {
  key: string;
  label: string;
  kind: FieldKind;
  help?: string;
  mode?: WorkflowMode;
  options?: { value: string; label: string; approval?: boolean }[];
}
export type PNodeType = "start" | "stage" | "decision" | "approval" | "email" | "notify" | "assign" | "set_field" | "note" | "convert" | "create_ticket";
export interface PNode {
  id: string;
  type: PNodeType;
  position: { x: number; y: number };
  data: Record<string, string>;
}
export interface PEdge {
  id: string;
  source: string;
  sourceHandle?: string;
  target: string;
}
export interface ProcessGraph {
  nodes: PNode[];
  edges: PEdge[];
}
export interface Workflow {
  type: TicketType;
  label: string;
  prefix: string;
  mode: WorkflowMode;
  stages: Stage[];
  fields: FieldDef[];
  custom: boolean;
  graph: ProcessGraph;
}
export interface Workflows {
  mode: WorkflowMode;
  items: Workflow[];
}

export interface Ticket {
  id: string;
  key: string;
  type: TicketType;
  title: string;
  description: string;
  requester: string;
  category: string;
  priority: number;
  status: Status;
  stage: string;
  swarm: string[];
  fields: Record<string, string>;
  assignee: string;
  reopened: number;
  createdAt: string;
  updatedAt: string;
  resolvedAt?: string;
  history: { status: Status; stage?: string; label?: string; at: string }[];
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
  user: { id?: string; name: string; email?: string; role?: Role };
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
  manager: string;
  open: number;
  /** Administrators only: whether the person can sign in. */
  access?: "active" | "invited" | "none";
  lastLoginAt?: string;
}

export interface Settings {
  organization: string;
  hours: { timezone: string; start: string; end: string; workdays: number[]; nationalHolidays: boolean };
  sla: { p1: number; p2: number; p3: number; p4: number };
  xla: { csat: number; ces: number; sentiment: number; reopenPenalty: number; good: number; warning: number };
  assistant: { enabled: boolean; redaction: boolean; humanReview: boolean; suggestOnNew: boolean };
  workflow: WorkflowMode;
  notifications?: { muteRequester: boolean; muteAgents: boolean };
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

export interface Workspace {
  id: string;
  name: string;
  role: Role;
}

export interface Me {
  id: string;
  name: string;
  email: string;
  emailVerified: boolean;
  role: Role;
  tenantId: string;
  organization: string;
  workspaces: Workspace[];
  demo: boolean;
}

export interface AuthSession {
  access_token: string;
  expires_in: number;
  user: Me;
}

export interface AuthOptions {
  login: string[];
  email: boolean;
  signup: boolean;
  demo: boolean;
  demoAccounts: { Role: Role; Name: string; Email: string }[];
}

export type NodeType = "trigger" | "condition" | "approval" | "email" | "notify" | "set_stage" | "set_field" | "assign" | "note";
export interface FlowNode {
  id: string;
  type: NodeType;
  position: { x: number; y: number };
  data: Record<string, string>;
}
export interface FlowEdge {
  id: string;
  source: string;
  sourceHandle?: string;
  target: string;
}
export interface FlowGraph {
  nodes: FlowNode[];
  edges: FlowEdge[];
}
export interface Automation {
  id: string;
  name: string;
  enabled: boolean;
  graph: FlowGraph;
  createdAt: string;
  updatedAt: string;
  runs: number;
  waiting: number;
}
export interface AutomationTemplate {
  key: string;
  name: string;
  description: string;
  graph: FlowGraph;
}
export interface RunLog {
  at: string;
  node: string;
  label: string;
  ok: boolean;
  message: string;
}
export interface AutomationRun {
  id: string;
  automationId: string;
  automation: string;
  ticketId: string;
  ticketKey: string;
  status: "running" | "waiting" | "done" | "failed";
  node: string;
  log: RunLog[];
  startedAt: string;
  updatedAt: string;
}
export interface Approval {
  id: string;
  ticketId: string;
  ticketKey: string;
  ticketTitle: string;
  description: string;
  requester: string;
  category: string;
  automation: string;
  approverName: string;
  approverEmail: string;
  message: string;
  status: "pending" | "approved" | "rejected";
  comment: string;
  decidedBy: string;
  createdAt: string;
  decidedAt?: string;
}
export interface AppNotification {
  id: string;
  title: string;
  body: string;
  link: string;
  readAt?: string;
  createdAt: string;
}
export interface OutboundEmail {
  id: string;
  ticketId?: string;
  recipient: string;
  subject: string;
  body: string;
  status: "queued" | "sent" | "stored" | "failed";
  error?: string;
  createdAt: string;
  sentAt?: string;
}

// The session token lives in sessionStorage: it ends with the tab and is
// never sent automatically, so there is nothing to forge cross-site.
const TOKEN_KEY = "alveo_token";
const EXPIRY_KEY = "alveo_token_expires_at";

export function loadToken(): string {
  try {
    const token = sessionStorage.getItem(TOKEN_KEY) || "";
    const exp = Number(sessionStorage.getItem(EXPIRY_KEY) || 0);
    if (!token || (exp && Date.now() >= exp)) {
      clearToken();
      return "";
    }
    return token;
  } catch {
    return "";
  }
}

export function saveToken(token: string, expiresIn: number) {
  try {
    sessionStorage.setItem(TOKEN_KEY, token);
    sessionStorage.setItem(EXPIRY_KEY, String(Date.now() + expiresIn * 1000));
  } catch {
    /* storage unavailable: the session lasts until reload */
  }
  memToken = token;
}

export function clearToken() {
  memToken = "";
  try {
    sessionStorage.removeItem(TOKEN_KEY);
    sessionStorage.removeItem(EXPIRY_KEY);
  } catch {
    /* ignore */
  }
}

let memToken = "";

/** Fired when the server rejects the session: the app goes back to the sign-in page. */
export const SESSION_EXPIRED = "alveo:session-expired";
/** Fired after the person signs out. */
export const SIGNED_OUT = "alveo:signed-out";

export async function signOut() {
  try {
    await call<void>("POST", "/auth/logout");
  } catch {
    /* the token is dropped anyway */
  }
  clearToken();
  window.dispatchEvent(new Event(SIGNED_OUT));
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = body === undefined ? {} : { "Content-Type": "application/json" };
  const token = loadToken() || memToken;
  if (token) headers.Authorization = `Bearer ${token}`;
  const res = await fetch(`/api/v1${path}`, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (res.status === 401 && token && !path.startsWith("/auth/login")) {
    clearToken();
    window.dispatchEvent(new Event(SESSION_EXPIRED));
  }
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

export type ListView = "open" | "attention" | "at_risk" | "breached" | "unassigned" | "pending" | "done" | "all";
export type ListSort = "recent" | "oldest" | "updated" | "priority";
export interface ListQuery {
  view?: ListView;
  type?: TicketType | "";
  q?: string;
  sort?: ListSort;
  offset?: number;
  limit?: number;
}
export interface TicketPage {
  items: Ticket[];
  total: number;
  offset: number;
  limit: number;
  counts: Record<ListView, number>;
  openByType: Record<TicketType, number>;
}
export interface SavedView {
  id: string;
  name: string;
  view: ListView;
  type: TicketType | "";
  q: string;
  sort: ListSort;
  createdAt: string;
}

function qs(q: ListQuery) {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(q)) if (v !== undefined && v !== "") p.set(k, String(v));
  return p.toString();
}
type CategoryInput = Pick<Category, "name" | "description" | "color" | "active">;
type PersonInput = Pick<Person, "name" | "email" | "role" | "team" | "skills" | "active" | "manager">;

export const auth = {
  options: () => call<AuthOptions>("GET", "/auth/providers"),
  login: (email: string, password: string) => call<AuthSession>("POST", "/auth/login", { email, password }),
  register: (r: { name: string; email: string; password: string; organization: string }) => call<AuthSession>("POST", "/auth/register", r),
  demo: (role: Role) => call<AuthSession>("POST", "/auth/demo", { role }),
  me: () => call<Me>("GET", "/auth/me"),
  logout: () => call<void>("POST", "/auth/logout"),
  switchTo: (tenantId: string) => call<AuthSession>("POST", "/auth/switch", { tenantId }),
  forgot: (email: string) => call<{ status: string }>("POST", "/auth/password/forgot", { email }),
  passwordLink: (token: string) => call<{ email: string; name: string; purpose: "invite" | "reset" }>("GET", `/auth/password/${encodeURIComponent(token)}`),
  setPassword: (token: string, password: string) => call<AuthSession>("POST", `/auth/password/${encodeURIComponent(token)}`, { password }),
};

export interface CountBy {
  name: string;
  count: number;
}

export interface Stats {
  open: number;
  done: number;
  ok: number;
  atRisk: number;
  breached: number;
  paused: number;
  compliance: number | null;
  xla: number | null;
  byCategory: CountBy[];
  byAssignee: CountBy[];
  byType: Record<string, number>;
  urgent: Ticket[];
}

export const api = {
  session: () => call<Session>("GET", "/session"),
  stats: () => call<Stats>("GET", "/stats"),
  list: () => call<TicketPage>("GET", "/tickets?view=all&limit=200").then((r) => r.items),
  page: (q: ListQuery) => call<TicketPage>("GET", `/tickets?${qs(q)}`),
  views: () => call<Items<SavedView>>("GET", "/views").then((r) => r.items),
  saveView: (v: Pick<SavedView, "name" | "view" | "type" | "q" | "sort">) => call<SavedView>("POST", "/views", v),
  deleteView: (id: string) => call<void>("DELETE", `/views/${id}`),
  get: (id: string) => call<Ticket>("GET", `/tickets/${id}`),
  create: (t: {
    type: string;
    title: string;
    description: string;
    requester: string;
    category?: string;
    priority?: number;
    assignee?: string;
    fields?: Record<string, string>;
  }) => call<Ticket>("POST", "/tickets", t),
  update: (
    id: string,
    u: {
      stage?: string;
      status?: Status;
      priority?: number;
      category?: string;
      assignee?: string;
      fields?: Record<string, string>;
      take?: boolean;
      answers?: Record<string, string>;
    },
  ) => call<Ticket>("PATCH", `/tickets/${id}`, u),
  workflows: (preview?: WorkflowMode) => call<Workflows>("GET", `/workflows${preview ? `?preview=${preview}` : ""}`),
  joinSwarm: (id: string, member: string) => call<Ticket>("POST", `/tickets/${id}/swarm`, { member }),
  leaveSwarm: (id: string, member: string) => call<Ticket>("DELETE", `/tickets/${id}/swarm?member=${encodeURIComponent(member)}`),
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
  invitePerson: (id: string) => call<{ link: string; email: string; delivery: string }>("POST", `/admin/people/${id}/invite`),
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
  process: (type: TicketType, mode: WorkflowMode) => call<Workflow>("GET", `/admin/processes/${type}?mode=${mode}`),
  saveProcess: (type: TicketType, mode: WorkflowMode, graph: ProcessGraph) => call<Workflow>("PUT", `/admin/processes/${type}?mode=${mode}`, { graph }),
  resetProcess: (type: TicketType, mode: WorkflowMode) => call<Workflow>("DELETE", `/admin/processes/${type}?mode=${mode}`),
  automations: () => call<Items<Automation>>("GET", "/admin/automations").then((r) => r.items),
  automationTemplates: () => call<Items<AutomationTemplate>>("GET", "/admin/automations/templates").then((r) => r.items),
  saveAutomation: (a: { name: string; enabled: boolean; graph: FlowGraph }, id?: string) =>
    id ? call<Automation>("PUT", `/admin/automations/${id}`, a) : call<Automation>("POST", "/admin/automations", a),
  deleteAutomation: (id: string) => call<void>("DELETE", `/admin/automations/${id}`),
  automationRuns: (id: string) => call<Items<AutomationRun>>("GET", `/admin/automations/${id}/runs?limit=30`).then((r) => r.items),
  ticketAutomations: (id: string) => call<{ runs: AutomationRun[]; approvals: Approval[] }>("GET", `/tickets/${id}/automations`),
  outbox: () => call<{ items: OutboundEmail[]; smtp: boolean }>("GET", "/admin/outbox"),
  approvals: () => call<Items<Approval>>("GET", "/approvals").then((r) => r.items),
  decideApproval: (id: string, d: { approve: boolean; comment: string }) => call<Approval>("POST", `/approvals/${id}/decision`, d),
  approvalByToken: (token: string) => call<Approval>("GET", `/approvals/token/${encodeURIComponent(token)}`),
  decideByToken: (token: string, d: { approve: boolean; comment: string }) =>
    call<Approval>("POST", `/approvals/token/${encodeURIComponent(token)}/decision`, d),
  notifications: () => call<{ items: AppNotification[]; unread: number }>("GET", "/notifications"),
  readNotifications: (id = "") => call<void>("POST", "/notifications/read", { id }),
};
