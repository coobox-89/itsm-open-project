import { demoApi } from "./demo";

export type SLAState = "ok" | "at_risk" | "breached" | "paused" | "met";
export type XLABand = "good" | "warning" | "critical" | "unknown";
export type Status = "new" | "in_progress" | "pending" | "resolved" | "closed";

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
  reopened: number;
  createdAt: string;
  updatedAt: string;
  resolvedAt?: string;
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
  user: { name: string };
  aiEnabled: boolean;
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

const serverApi = {
  session: () => call<Session>("GET", "/session"),
  list: () => call<{ items: Ticket[] }>("GET", "/tickets").then((r) => r.items),
  get: (id: string) => call<Ticket>("GET", `/tickets/${id}`),
  create: (t: { type: string; title: string; description: string; requester: string }) =>
    call<Ticket>("POST", "/tickets", t),
  update: (id: string, u: { status?: Status; priority?: number; category?: string }) =>
    call<Ticket>("PATCH", `/tickets/${id}`, u),
  suggest: (id: string) => call<Suggestion>("POST", `/tickets/${id}/suggestions`),
  decide: (interactionId: string, decision: "accepted" | "edited" | "discarded") =>
    call<void>("POST", `/ai-interactions/${interactionId}/decision`, { decision }),
  survey: (id: string, s: { csat?: number; ces?: number; comment: string }) =>
    call<Ticket>("POST", `/tickets/${id}/survey`, s),
};

// VITE_DEMO=true builds the static preview that runs entirely in the browser.
export const api: typeof serverApi = import.meta.env.VITE_DEMO === "true" ? demoApi : serverApi;
