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
  organization: string;
  /** The SLA plan of the company's contract, when the SLA follows it. */
  slaPlan?: string;
  tags: string[];
  channel: "web" | "email" | "event";
  mergedInto?: string;
  links?: TicketLink[];
  attachments?: Attachment[];
  timeSpent?: number;
  followers?: string[];
  checklist?: ChecklistItem[];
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
  channel?: "web" | "email" | "event";
  attachments?: Attachment[];
}

export interface Attachment {
  id: string;
  name: string;
  contentType: string;
  size: number;
  inline?: boolean;
  pending?: boolean;
  uploadedBy: string;
  commentId?: string;
  createdAt: string;
}

export interface TicketLink {
  id: string;
  key: string;
  title: string;
  status: Status;
  kind: "related" | "parent" | "child";
}

export interface Organization {
  id: string;
  name: string;
  domains: string[];
  vat: string;
  phone: string;
  notes: string;
  active: boolean;
  people: number;
  open: number;
  /** The SLA plan of the company's contract, set from the plan. */
  slaPlan?: string;
}

export type CustomKind = "text" | "textarea" | "select" | "bool" | "number" | "date";

export interface CustomField {
  id: string;
  key: string;
  label: string;
  kind: CustomKind;
  help: string;
  options: { value: string; label: string }[];
  ticketTypes: TicketType[];
  position: number;
  active: boolean;
  updatedAt: string;
}

export interface SLAPlan {
  id: string;
  name: string;
  contract: string;
  hours: Settings["hours"];
  targets: Settings["sla"];
  closedDates: string[];
  validUntil: string;
  organizations: string[];
}

export type ReportBy = "team" | "assignee" | "organization" | "category" | "type";

export interface ReportRow {
  group: string;
  opened: number;
  resolved: number;
  open: number;
  breached: number;
  avgHours: number;
  minutes: number;
}

export interface CannedResponse {
  id: string;
  name: string;
  keyword: string;
  body: string;
  active: boolean;
  updatedAt?: string;
}

export interface MacroActions {
  stage?: string;
  priority?: number;
  category?: string;
  assignee?: string;
  addTags?: string[];
  removeTags?: string[];
  reply?: string;
  note?: string;
}

export interface Macro {
  id: string;
  name: string;
  actions: MacroActions;
  active: boolean;
  updatedAt?: string;
}

export interface Signature {
  id: string;
  team: string;
  body: string;
  updatedAt?: string;
}

export interface Mailbox {
  id: string;
  name: string;
  kind: "imap" | "microsoft";
  host: string;
  port: number;
  tls: boolean;
  username: string;
  folder: string;
  msTenant: string;
  msClientId: string;
  ticketType: "incident" | "request";
  category: string;
  addSenders: boolean;
  active: boolean;
  secret?: string;
  hasSecret: boolean;
  lastCheckAt?: string;
  lastError: string;
  imported: number;
}

export interface MailFilter {
  id: string;
  name: string;
  position: number;
  field: "from" | "to" | "subject" | "body";
  op: "contains" | "not_contains" | "equals" | "ends_with";
  value: string;
  ignore: boolean;
  setType: "" | "incident" | "request";
  setCategory: string;
  setPriority: number;
  setAssignee: string;
  setOrganization: string;
  addTags: string[];
  active: boolean;
}

export interface InboundEntry {
  id: string;
  mailbox: string;
  sender: string;
  subject: string;
  ticketId?: string;
  ticketKey?: string;
  outcome: "created" | "appended" | "ignored" | "failed";
  note: string;
  receivedAt: string;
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
  organization: string;
  open: number;
  /** Administrators only: whether the person can sign in. */
  access?: "active" | "invited" | "none";
  lastLoginAt?: string;
  twoFactor?: boolean;
}

export interface Settings {
  organization: string;
  hours: { timezone: string; start: string; end: string; workdays: number[]; nationalHolidays: boolean };
  sla: { p1: number; p2: number; p3: number; p4: number };
  xla: { csat: number; ces: number; sentiment: number; reopenPenalty: number; good: number; warning: number };
  assistant: { enabled: boolean; redaction: boolean; humanReview: boolean; suggestOnNew: boolean };
  workflow: WorkflowMode;
  notifications?: { muteRequester: boolean; muteAgents: boolean };
  retention?: { closedTickets: number; mailLog: number };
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
  twoFactor?: boolean;
}

export interface AuthSession {
  access_token: string;
  expires_in: number;
  user: Me;
  /** The password was right: the code of the authenticator app is needed. */
  mfa_required?: boolean;
  mfa_token?: string;
}

export interface AuthOptions {
  login: string[];
  email: boolean;
  signup: boolean;
  demo: boolean;
  demoAccounts: { Role: Role; Name: string; Email: string }[];
}

export type NodeType = "trigger" | "condition" | "approval" | "email" | "notify" | "set_stage" | "set_field" | "assign" | "note" | "ai" | "ai_decision";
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
  const form = body instanceof FormData;
  const headers: Record<string, string> = body === undefined || form ? {} : { "Content-Type": "application/json" };
  const token = loadToken() || memToken;
  if (token) headers.Authorization = `Bearer ${token}`;
  const res = await fetch(`/api/v1${path}`, {
    method,
    headers,
    body: body === undefined ? undefined : form ? (body as FormData) : JSON.stringify(body),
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
  org?: string;
  tag?: string;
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
  /** Shown to the whole service desk. */
  shared?: boolean;
  /** The person's own view, which they can delete. */
  mine?: boolean;
  createdAt: string;
}

function qs(q: ListQuery) {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(q)) if (v !== undefined && v !== "") p.set(k, String(v));
  return p.toString();
}
type CategoryInput = Pick<Category, "name" | "description" | "color" | "active">;
type PersonInput = Pick<Person, "name" | "email" | "role" | "team" | "skills" | "active" | "manager" | "organization">;
type Without<T> = Omit<T, "id" | "updatedAt">;

/** Downloads a file of a ticket with the session token and returns a local URL for it. */
export async function fileURL(id: string): Promise<string> {
  const token = loadToken() || memToken;
  const res = await fetch(`/api/v1/attachments/${id}`, { headers: token ? { Authorization: `Bearer ${token}` } : {} });
  if (!res.ok) throw new Error(res.status === 404 ? "File non trovato" : `Errore ${res.status}`);
  return URL.createObjectURL(await res.blob());
}

/** Downloads a file of the API (a report, an export) with the session token. */
export async function download(path: string): Promise<void> {
  const token = loadToken() || memToken;
  const res = await fetch(`/api/v1${path}`, { headers: token ? { Authorization: `Bearer ${token}` } : {} });
  if (!res.ok) {
    const body = await res.json().catch(() => null);
    throw new Error(body?.error ?? `Errore ${res.status}`);
  }
  const name = /filename="([^"]+)"/.exec(res.headers.get("Content-Disposition") ?? "")?.[1] ?? "alveo";
  const url = URL.createObjectURL(await res.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 30_000);
}

/** Minutes as "1 h 30 min". */
export function formatWork(m: number) {
  const h = Math.floor(m / 60);
  const r = m % 60;
  return h ? (r ? `${h} h ${r} min` : `${h} h`) : `${r} min`;
}

export function formatSize(n: number) {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`;
  return `${(n / 1024 / 1024).toFixed(1).replace(".", ",")} MB`;
}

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
  loginCode: (token: string, code: string) => call<AuthSession>("POST", "/auth/login/mfa", { token, code }),
  twoFactor: () => call<{ enabled: boolean; recoveryCodesLeft: number; available: boolean }>("GET", "/auth/2fa"),
  twoFactorSetup: () => call<{ secret: string; uri: string; qr: string }>("POST", "/auth/2fa/setup"),
  twoFactorEnable: (code: string) => call<{ recoveryCodes: string[] }>("POST", "/auth/2fa/enable", { code }),
  twoFactorDisable: (code: string) => call<void>("POST", "/auth/2fa/disable", { code }),
};

export interface ChecklistItem {
  id: string;
  text: string;
  done: boolean;
  doneBy?: string;
  doneAt?: string;
}
export interface ChecklistTemplate {
  id: string;
  name: string;
  ticketType: "" | "incident" | "request" | "problem" | "change";
  category: string;
  items: string[];
  auto: boolean;
  updatedAt?: string;
}
export interface SimilarTicket {
  id: string;
  key: string;
  title: string;
  status: Status;
  resolution?: string;
  resolvedAt?: string;
  score: number;
}
export interface Viewer {
  person: string;
  editing: boolean;
  seenAt: string;
}

export interface TimeEntry {
  id: string;
  ticketId: string;
  person: string;
  minutes: number;
  billable: boolean;
  workDate: string;
  note: string;
  createdAt: string;
}
export interface TimeRow {
  ticketId: string;
  ticketKey: string;
  title: string;
  organization: string;
  person: string;
  minutes: number;
  billable: number;
}
export interface Webhook {
  id: string;
  name: string;
  url: string;
  events: string[];
  active: boolean;
  lastStatus: number;
  lastError: string;
  lastAt?: string;
  secret?: string;
}
export interface WebhookDelivery {
  id: string;
  event: string;
  ticketKey: string;
  status: number;
  error: string;
  durationMs: number;
  createdAt: string;
}
export interface APIToken {
  id: string;
  name: string;
  prefix: string;
  role: "agent" | "admin";
  createdBy: string;
  createdAt: string;
  expiresAt?: string;
  lastUsedAt?: string;
  token?: string;
}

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
  saveView: (v: Pick<SavedView, "name" | "view" | "type" | "q" | "sort" | "shared">) => call<SavedView>("POST", "/views", v),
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
    organization?: string;
    tags?: string[];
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
      organization?: string;
      tags?: string[];
      addTags?: string[];
    },
  ) => call<Ticket>("PATCH", `/tickets/${id}`, u),
  workflows: (preview?: WorkflowMode) => call<Workflows>("GET", `/workflows${preview ? `?preview=${preview}` : ""}`),
  joinSwarm: (id: string, member: string) => call<Ticket>("POST", `/tickets/${id}/swarm`, { member }),
  leaveSwarm: (id: string, member: string) => call<Ticket>("DELETE", `/tickets/${id}/swarm?member=${encodeURIComponent(member)}`),
  suggest: (id: string) => call<Suggestion>("POST", `/tickets/${id}/suggestions`),
  decide: (interactionId: string, decision: "accepted" | "edited" | "discarded") =>
    call<void>("POST", `/ai-interactions/${interactionId}/decision`, { decision }),
  comment: (id: string, c: { kind: "reply" | "note"; body: string; attachments?: string[] }) => call<Ticket>("POST", `/tickets/${id}/comments`, c),
  upload: (ticketId: string, file: File, pending = false) => {
    const f = new FormData();
    f.append("file", file);
    return call<Attachment>("POST", `/tickets/${ticketId}/attachments${pending ? "?pending=true" : ""}`, f);
  },
  deleteFile: (id: string) => call<void>("DELETE", `/attachments/${id}`),
  organizations: () => call<Items<Organization>>("GET", "/organizations").then((r) => r.items),
  tags: () => call<Items<{ name: string; count: number }>>("GET", "/tags").then((r) => r.items),
  link: (id: string, key: string, kind: TicketLink["kind"]) => call<Ticket>("POST", `/tickets/${id}/links`, { key, kind }),
  unlink: (id: string, other: string) => call<Ticket>("DELETE", `/tickets/${id}/links/${other}`),
  merge: (id: string, into: string) => call<Ticket>("POST", `/tickets/${id}/merge`, { into }),
  responses: () => call<Items<CannedResponse>>("GET", "/responses").then((r) => r.items),
  macros: () => call<Items<Macro>>("GET", "/macros").then((r) => r.items),
  applyMacro: (id: string, macro: string) => call<Ticket>("POST", `/tickets/${id}/macros/${macro}`),
  signature: () => call<{ body: string }>("GET", "/signature").then((r) => r.body),
  adminOrganizations: () => call<Items<Organization>>("GET", "/admin/organizations").then((r) => r.items),
  saveOrganization: (o: Omit<Organization, "id" | "people" | "open">, id?: string) =>
    id ? call<Organization>("PUT", `/admin/organizations/${id}`, o) : call<Organization>("POST", "/admin/organizations", o),
  deleteOrganization: (id: string) => call<void>("DELETE", `/admin/organizations/${id}`),
  renameTag: (from: string, to: string) => call<{ tickets: number }>("PUT", "/admin/tags", { from, to }),
  adminResponses: () => call<Items<CannedResponse>>("GET", "/admin/responses").then((r) => r.items),
  saveResponse: (x: Without<CannedResponse>, id?: string) => (id ? call<CannedResponse>("PUT", `/admin/responses/${id}`, x) : call<CannedResponse>("POST", "/admin/responses", x)),
  deleteResponse: (id: string) => call<void>("DELETE", `/admin/responses/${id}`),
  adminMacros: () => call<Items<Macro>>("GET", "/admin/macros").then((r) => r.items),
  saveMacro: (x: Without<Macro>, id?: string) => (id ? call<Macro>("PUT", `/admin/macros/${id}`, x) : call<Macro>("POST", "/admin/macros", x)),
  deleteMacro: (id: string) => call<void>("DELETE", `/admin/macros/${id}`),
  signatures: () => call<Items<Signature>>("GET", "/admin/signatures").then((r) => r.items),
  saveSignature: (x: Without<Signature>, id?: string) => (id ? call<Signature>("PUT", `/admin/signatures/${id}`, x) : call<Signature>("POST", "/admin/signatures", x)),
  deleteSignature: (id: string) => call<void>("DELETE", `/admin/signatures/${id}`),
  mailboxes: () => call<{ items: Mailbox[]; encryption: boolean }>("GET", "/admin/mailboxes"),
  saveMailbox: (m: Omit<Mailbox, "id" | "hasSecret" | "lastCheckAt" | "lastError" | "imported">, id?: string) =>
    id ? call<Mailbox>("PUT", `/admin/mailboxes/${id}`, m) : call<Mailbox>("POST", "/admin/mailboxes", m),
  deleteMailbox: (id: string) => call<void>("DELETE", `/admin/mailboxes/${id}`),
  checkMailbox: (id: string) => call<{ ok: boolean; imported: number; message: string }>("POST", `/admin/mailboxes/${id}/check`),
  mailFilters: () => call<Items<MailFilter>>("GET", "/admin/mail-filters").then((r) => r.items),
  saveMailFilter: (f: Omit<MailFilter, "id">, id?: string) => (id ? call<MailFilter>("PUT", `/admin/mail-filters/${id}`, f) : call<MailFilter>("POST", "/admin/mail-filters", f)),
  deleteMailFilter: (id: string) => call<void>("DELETE", `/admin/mail-filters/${id}`),
  inbound: () => call<Items<InboundEntry>>("GET", "/admin/inbound").then((r) => r.items),
  rewrite: (id: string, action: string, text: string) => call<{ text: string }>("POST", `/tickets/${id}/ai/rewrite`, { action, text }).then((r) => r.text),
  summarize: (id: string) => call<{ summary: string }>("POST", `/tickets/${id}/ai/summary`).then((r) => r.summary),
  similar: (id: string) => call<{ items: SimilarTicket[]; method: "semantic" | "text" }>("GET", `/tickets/${id}/similar`),
  follow: (id: string, on: boolean) => call<{ followers: string[] }>("POST", `/tickets/${id}/follow`, { on }).then((r) => r.followers),
  presence: (id: string, editing: boolean) => call<{ viewers: Viewer[] }>("POST", `/tickets/${id}/presence`, { editing }).then((r) => r.viewers),
  leave: (id: string) => call<void>("DELETE", `/tickets/${id}/presence`),
  addChecklist: (id: string, items: string[]) => call<Items<ChecklistItem>>("POST", `/tickets/${id}/checklist`, { items }).then((r) => r.items),
  applyChecklist: (id: string, template: string) => call<Items<ChecklistItem>>("POST", `/tickets/${id}/checklist/templates/${template}`).then((r) => r.items),
  checkItem: (id: string, done: boolean) => call<ChecklistItem>("PATCH", `/checklist/${id}`, { done }),
  deleteItem: (id: string) => call<void>("DELETE", `/checklist/${id}`),
  checklistTemplates: () => call<Items<ChecklistTemplate>>("GET", "/checklist-templates").then((r) => r.items),
  saveChecklistTemplate: (c: Omit<ChecklistTemplate, "id" | "updatedAt">, id?: string) =>
    id ? call<ChecklistTemplate>("PUT", `/admin/checklist-templates/${id}`, c) : call<ChecklistTemplate>("POST", "/admin/checklist-templates", c),
  deleteChecklistTemplate: (id: string) => call<void>("DELETE", `/admin/checklist-templates/${id}`),
  timeEntries: (id: string) => call<{ items: TimeEntry[]; total: number }>("GET", `/tickets/${id}/time`),
  addTime: (id: string, t: { minutes: number; billable?: boolean; workDate?: string; note?: string }) => call<TimeEntry>("POST", `/tickets/${id}/time`, t),
  deleteTime: (id: string) => call<void>("DELETE", `/time/${id}`),
  timeReport: (q: { from?: string; to?: string; org?: string; person?: string }) =>
    call<{ items: TimeRow[]; from: string; to: string; total: number; billable: number }>("GET", `/reports/time?${qs(q as ListQuery)}`),
  timeReportCSV: (q: { from?: string; to?: string; org?: string; person?: string }) => download(`/reports/time?${qs({ ...q, format: "csv" } as ListQuery)}`),
  ticketReport: (q: { from?: string; to?: string; by: ReportBy }) =>
    call<{ items: ReportRow[]; from: string; to: string; by: ReportBy }>("GET", `/reports/tickets?${qs(q as unknown as ListQuery)}`),
  ticketReportCSV: (q: { from?: string; to?: string; by: ReportBy }) => download(`/reports/tickets?${qs({ ...q, format: "csv" } as unknown as ListQuery)}`),
  customFields: () => call<Items<CustomField>>("GET", "/admin/custom-fields").then((r) => r.items),
  saveCustomField: (c: Omit<CustomField, "id" | "updatedAt">, id?: string) =>
    id ? call<CustomField>("PUT", `/admin/custom-fields/${id}`, c) : call<CustomField>("POST", "/admin/custom-fields", c),
  deleteCustomField: (id: string) => call<void>("DELETE", `/admin/custom-fields/${id}`),
  slaPlans: () => call<Items<SLAPlan>>("GET", "/admin/sla-plans").then((r) => r.items),
  saveSLAPlan: (p: Omit<SLAPlan, "id">, id?: string) => (id ? call<SLAPlan>("PUT", `/admin/sla-plans/${id}`, p) : call<SLAPlan>("POST", "/admin/sla-plans", p)),
  deleteSLAPlan: (id: string) => call<void>("DELETE", `/admin/sla-plans/${id}`),
  webhooks: () => call<{ items: Webhook[]; events: string[]; encryption: boolean }>("GET", "/admin/webhooks"),
  saveWebhook: (h: Pick<Webhook, "name" | "url" | "events" | "active">, id?: string) =>
    id ? call<Webhook>("PUT", `/admin/webhooks/${id}`, h) : call<Webhook>("POST", "/admin/webhooks", h),
  deleteWebhook: (id: string) => call<void>("DELETE", `/admin/webhooks/${id}`),
  testWebhook: (id: string) => call<WebhookDelivery>("POST", `/admin/webhooks/${id}/test`),
  rotateWebhook: (id: string) => call<Webhook>("POST", `/admin/webhooks/${id}/secret`),
  webhookDeliveries: (id: string) => call<Items<WebhookDelivery>>("GET", `/admin/webhooks/${id}/deliveries`).then((r) => r.items),
  apiTokens: () => call<Items<APIToken>>("GET", "/admin/api-tokens").then((r) => r.items),
  createAPIToken: (t: { name: string; role: "agent" | "admin"; days: number }) => call<APIToken>("POST", "/admin/api-tokens", t),
  revokeAPIToken: (id: string) => call<void>("DELETE", `/admin/api-tokens/${id}`),
  exportPerson: (id: string) => download(`/admin/people/${id}/export`),
  forgetPerson: (id: string) => call<{ label: string; tickets: number; messages: number; emails: number }>("POST", `/admin/people/${id}/forget`),
  resetTwoFactor: (id: string) => call<{ wasEnabled: boolean }>("DELETE", `/admin/people/${id}/2fa`),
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

// ---- CMDB, asset e knowledge base ----

export type CIType = "service" | "application" | "server" | "database" | "network" | "storage" | "workstation" | "printer" | "cloud" | "other";
export type CIStatus = "planned" | "active" | "maintenance" | "retired";
export type Environment = "production" | "staging" | "test" | "development";
export type RelationKind = "depends_on" | "runs_on" | "hosted_on" | "uses" | "connects_to";
export type AssetCategory = "laptop" | "desktop" | "monitor" | "phone" | "tablet" | "server" | "network" | "printer" | "peripheral" | "vehicle" | "furniture" | "other";
export type AssetStatus = "ordered" | "in_stock" | "in_use" | "in_repair" | "retired" | "disposed";
export type Warranty = "valid" | "expiring" | "expired" | "none";

export interface CI {
  id: string;
  name: string;
  type: CIType;
  status: CIStatus;
  environment: Environment;
  criticality: number;
  owner: string;
  supportGroup: string;
  location: string;
  description: string;
  attributes: Record<string, string>;
  openTickets: number;
  relations: number;
  createdAt: string;
  updatedAt: string;
}
export type CIInput = Pick<CI, "name" | "type" | "status" | "environment" | "criticality" | "owner" | "supportGroup" | "location" | "description" | "attributes">;
export interface CIRef {
  id: string;
  name: string;
  type: CIType;
  status: CIStatus;
  criticality: number;
  depth?: number;
}
export interface CIRelation {
  id: string;
  kind: RelationKind;
  source: CIRef;
  target: CIRef;
}
export interface TicketRef {
  id: string;
  key: string;
  type: TicketType;
  title: string;
  status: Status;
  priority: number;
  requester: string;
  createdAt: string;
  linkedBy?: string;
}
export interface AssetRef {
  id: string;
  tag: string;
  name: string;
  category: AssetCategory;
  status: AssetStatus;
  assignedTo: string;
  warranty: Warranty;
}
export interface CIDetail extends Omit<CI, "relations"> {
  relations: CIRelation[];
  impacted: CIRef[];
  dependsOn: CIRef[];
  tickets: TicketRef[];
  assets: AssetRef[];
}
export interface CIPage {
  items: CI[];
  total: number;
  byType: Partial<Record<CIType, number>>;
}
export interface Asset {
  id: string;
  tag: string;
  name: string;
  category: AssetCategory;
  status: AssetStatus;
  manufacturer: string;
  model: string;
  serial: string;
  assignedTo: string;
  location: string;
  supplier: string;
  purchaseDate: string;
  cost: number | null;
  warrantyEnd: string;
  ciId: string;
  notes: string;
  ciName: string;
  warranty: Warranty;
  openTickets: number;
  createdAt: string;
  updatedAt: string;
}
export type AssetInput = Omit<Asset, "id" | "ciName" | "warranty" | "openTickets" | "createdAt" | "updatedAt">;
export interface AssetDetail extends Asset {
  events: { actor: string; action: string; detail: string; at: string }[];
  tickets: TicketRef[];
}
export interface AssetStats {
  total: number;
  inUse: number;
  inStock: number;
  inRepair: number;
  retired: number;
  warrantyExpiring: number;
  warrantyExpired: number;
  value: number;
}
export interface AssetPage {
  items: Asset[];
  total: number;
  stats: AssetStats;
}
export interface TicketLinks {
  cis: (CIRef & { environment: Environment; supportGroup: string; owner: string; linkedBy: string; otherOpen: number; impacted: number; services: string[] })[];
  assets: (AssetRef & { linkedBy: string })[];
  requesterAssets: AssetRef[];
}
export type ArticleStatus = "draft" | "published" | "archived";
export interface Article {
  id: string;
  key: string;
  title: string;
  summary: string;
  body: string;
  category: string;
  tags: string[];
  status: ArticleStatus;
  audience: "internal" | "public";
  reviewAt: string;
  author: string;
  version: number;
  views: number;
  helpful: number;
  notHelpful: number;
  tickets: number;
  createdAt: string;
  updatedAt: string;
  publishedAt?: string;
  score?: number;
}
export type ArticleInput = Pick<Article, "title" | "summary" | "body" | "category" | "tags" | "status" | "audience" | "reviewAt"> & { ticketId?: string };
export interface ArticleDetail extends Article {
  versions: { version: number; title: string; author: string; at: string }[];
  linkedTickets: TicketRef[];
  myVote: "" | "helpful" | "not_helpful";
}
export interface ArticlePage {
  items: Article[];
  total: number;
  counts: { draft: number; published: number; archived: number; review: number };
}
export interface TicketKnowledge {
  linked: Article[];
  suggested: Article[];
}

function query(q: Record<string, string | number | boolean | undefined>) {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(q)) if (v !== undefined && v !== "" && v !== false) p.set(k, String(v));
  const s = p.toString();
  return s ? `?${s}` : "";
}

export const cmdb = {
  list: (q: { q?: string; type?: string; status?: string; limit?: number; offset?: number } = {}) => call<CIPage>("GET", `/cmdb/cis${query(q)}`),
  get: (id: string) => call<CIDetail>("GET", `/cmdb/cis/${id}`),
  save: (c: CIInput, id?: string) => (id ? call<CIDetail>("PUT", `/cmdb/cis/${id}`, c) : call<CIDetail>("POST", "/cmdb/cis", c)),
  remove: (id: string) => call<void>("DELETE", `/cmdb/cis/${id}`),
  relate: (r: { source: string; target: string; kind: RelationKind }) => call<CIRelation>("POST", "/cmdb/relations", r),
  unrelate: (id: string) => call<void>("DELETE", `/cmdb/relations/${id}`),
};

export const assets = {
  list: (q: { q?: string; category?: string; status?: string; assignedTo?: string; warranty?: string; limit?: number; offset?: number } = {}) =>
    call<AssetPage>("GET", `/assets${query(q)}`),
  get: (id: string) => call<AssetDetail>("GET", `/assets/${id}`),
  save: (a: AssetInput, id?: string) => (id ? call<AssetDetail>("PUT", `/assets/${id}`, a) : call<AssetDetail>("POST", "/assets", a)),
  remove: (id: string) => call<void>("DELETE", `/assets/${id}`),
  mine: () => call<Items<AssetRef>>("GET", "/me/assets").then((r) => r.items),
};

export const links = {
  get: (ticketId: string) => call<TicketLinks>("GET", `/tickets/${ticketId}/cmdb`),
  add: (ticketId: string, kind: "ci" | "asset", id: string) => call<TicketLinks>("POST", `/tickets/${ticketId}/cmdb`, { kind, id }),
  remove: (ticketId: string, kind: "ci" | "asset", id: string) => call<TicketLinks>("DELETE", `/tickets/${ticketId}/cmdb/${kind}/${id}`),
};

export const kb = {
  list: (q: { q?: string; status?: string; category?: string; review?: boolean; limit?: number; offset?: number } = {}) =>
    call<ArticlePage>("GET", `/kb/articles${query(q)}`),
  get: (id: string) => call<ArticleDetail>("GET", `/kb/articles/${id}`),
  save: (a: ArticleInput, id?: string) => (id ? call<ArticleDetail>("PUT", `/kb/articles/${id}`, a) : call<ArticleDetail>("POST", "/kb/articles", a)),
  remove: (id: string) => call<void>("DELETE", `/kb/articles/${id}`),
  vote: (id: string, helpful: boolean) => call<Article>("POST", `/kb/articles/${id}/vote`, { helpful }),
  suggest: (q: string, category?: string, limit = 4) => call<Items<Article>>("GET", `/kb/suggest${query({ q, category, limit })}`).then((r) => r.items),
  forTicket: (ticketId: string) => call<TicketKnowledge>("GET", `/tickets/${ticketId}/knowledge`),
  link: (ticketId: string, articleId: string) => call<TicketKnowledge>("POST", `/tickets/${ticketId}/knowledge`, { articleId }),
  unlink: (ticketId: string, articleId: string) => call<TicketKnowledge>("DELETE", `/tickets/${ticketId}/knowledge/${articleId}`),
};
