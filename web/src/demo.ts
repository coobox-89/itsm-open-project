// In-browser demo backend: same contract as the Go API, fictional data kept in
// localStorage. Enabled at build time with VITE_DEMO=true, used for the public
// preview that runs without a server or a database.
import type { Session, Status, Suggestion, Ticket } from "./api";

type Stored = Omit<Ticket, "key" | "sla" | "xla"> & {
  number: number;
  sentiment?: number;
  history: { status: Status; at: string }[];
};
type DB = { next: { INC: number; REQ: number }; tickets: Stored[]; interactions: Record<string, { ticketId: string; s: Suggestion["suggestion"] }> };

const STORAGE_KEY = "itsm-demo-v1";
const TZ = "Europe/Rome";
const POLICY: Record<number, number> = { 1: 240, 2: 480, 3: 1620, 4: 2700 };

// ---- business calendar: Mon-Fri 09:00-18:00 Europe/Rome, Italian holidays ----

function romeParts(d: Date) {
  const p = new Intl.DateTimeFormat("en-GB", {
    timeZone: TZ, year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", weekday: "short", hourCycle: "h23",
  }).formatToParts(d);
  const g = (t: string) => p.find((x) => x.type === t)!.value;
  return { y: +g("year"), m: +g("month"), d: +g("day"), h: +g("hour"), min: +g("minute"), wd: g("weekday") };
}

function easter(y: number) {
  const a = y % 19, b = Math.floor(y / 100), c = y % 100, d = Math.floor(b / 4), e = b % 4;
  const f = Math.floor((b + 8) / 25), g = Math.floor((b - f + 1) / 3), h = (19 * a + b - d - g + 15) % 30;
  const i = Math.floor(c / 4), k = c % 4, l = (32 + 2 * e + 2 * i - h - k) % 7, m = Math.floor((a + 11 * h + 22 * l) / 451);
  return new Date(Date.UTC(y, Math.floor((h + l - 7 * m + 114) / 31) - 1, ((h + l - 7 * m + 114) % 31) + 1));
}

function isHoliday(y: number, m: number, d: number) {
  const fixed = [[1, 1], [1, 6], [4, 25], [5, 1], [6, 2], [8, 15], [11, 1], [12, 8], [12, 25], [12, 26]];
  if (fixed.some(([fm, fd]) => fm === m && fd === d)) return true;
  const em = easter(y);
  em.setUTCDate(em.getUTCDate() + 1);
  return em.getUTCMonth() + 1 === m && em.getUTCDate() === d;
}

function isBusinessMinute(d: Date) {
  const p = romeParts(d);
  if (p.wd === "Sat" || p.wd === "Sun" || isHoliday(p.y, p.m, p.d)) return false;
  const mm = p.h * 60 + p.min;
  return mm >= 540 && mm < 1080;
}

// Counted in 15-minute steps: precise enough for a demo and cheap in the browser.
const STEP = 15 * 60_000;
function businessMinutes(from: number, to: number) {
  let n = 0;
  for (let t = from; t < to; t += STEP) if (isBusinessMinute(new Date(t))) n += Math.min(STEP, to - t) / 60_000;
  return Math.round(n);
}
function addBusinessMinutes(from: number, minutes: number) {
  let t = from;
  let left = minutes;
  for (let guard = 0; left > 0 && guard < 200_000; guard++, t += STEP) {
    if (isBusinessMinute(new Date(t))) left -= 15;
  }
  return t + left * 60_000;
}

// ---- SLA / XLA, mirroring internal/sla and internal/xla ----

function decorate(s: Stored): Ticket {
  const now = Date.now();
  const opened = Date.parse(s.createdAt);
  const resolved = s.resolvedAt ? Date.parse(s.resolvedAt) : 0;
  const end = resolved || now;
  let paused = 0;
  let pausedNow = false;
  let open: number | null = null;
  for (const ev of s.history) {
    const at = Date.parse(ev.at);
    if (ev.status === "pending" && open === null) open = at;
    else if (ev.status !== "pending" && open !== null) {
      paused += businessMinutes(open, Math.min(at, end));
      open = null;
    }
  }
  if (open !== null) {
    paused += businessMinutes(open, end);
    pausedNow = !resolved;
  }
  const target = POLICY[s.priority];
  const elapsed = Math.max(0, businessMinutes(opened, end) - paused);
  const state =
    resolved && elapsed <= target ? "met" : elapsed > target ? "breached" : pausedNow ? "paused" : elapsed >= 0.8 * target ? "at_risk" : "ok";

  const parts: [number, number][] = [];
  if (s.survey?.csat) parts.push([((s.survey.csat - 1) / 4) * 100, 0.5]);
  if (s.survey?.ces) parts.push([((7 - s.survey.ces) / 6) * 100, 0.3]);
  if (s.sentiment !== undefined) parts.push([((s.sentiment + 1) / 2) * 100, 0.2]);
  let xla: Ticket["xla"] = { score: null, band: "unknown", measured: 0 };
  if (parts.length) {
    const w = parts.reduce((a, [, wt]) => a + wt, 0);
    const raw = parts.reduce((a, [v, wt]) => a + v * wt, 0) / w - s.reopened * 10;
    const score = Math.round(Math.max(0, Math.min(100, raw)) * 10) / 10;
    xla = { score, band: score >= 80 ? "good" : score >= 65 ? "warning" : "critical", measured: parts.length };
  }

  const { number: _n, sentiment: _s, history: _h, ...rest } = s;
  return {
    ...rest,
    key: `${s.type === "request" ? "REQ" : "INC"}-${s.number}`,
    sla: {
      state,
      targetMinutes: target,
      elapsedMinutes: elapsed,
      remainingMinutes: target - elapsed,
      percent: Math.floor((elapsed * 100) / target),
      dueAt: pausedNow ? undefined : new Date(addBusinessMinutes(opened, target + paused)).toISOString(),
    },
    xla,
  };
}

// ---- assistant: same local rules as internal/ai/heuristic.go ----

const RULES: [string, string[]][] = [
  ["Rete e VPN", ["vpn", "rete", "wifi", "wi-fi", "connession", "internet", "firewall"]],
  ["Email e collaborazione", ["email", "e-mail", "posta", "outlook", "teams", "calendario"]],
  ["Stampanti", ["stampant", "toner", "scanner"]],
  ["Accessi e account", ["password", "accesso", "account", "login", "bloccat", "mfa"]],
  ["Postazioni di lavoro", ["pc", "portatile", "laptop", "monitor", "mouse", "tastiera", "notebook"]],
  ["Applicazioni", ["gestionale", "erp", "crm", "applicazione", "software", "programma"]],
];
const any = (t: string, ...w: string[]) => w.some((x) => t.includes(x));
const word = (t: string, w: string) => new RegExp(`(^|[^a-z0-9])${w.replace(/[-]/g, "\\-")}`).test(t);

function heuristic(t: Stored): Suggestion["suggestion"] {
  const text = `${t.title} ${t.description}`.toLowerCase();
  let category = "Altro";
  let why = "nessuna parola chiave riconosciuta";
  for (const [c, words] of RULES) {
    const w = words.find((x) => word(text, x));
    if (w) {
      category = c;
      why = `parola chiave "${w}"`;
      break;
    }
  }
  let priority = 3;
  if (any(text, "tutti", "colleghi", "intera sede", "tutto l'ufficio", "bloccati", "fermo", "down", "non funziona niente")) {
    priority = 2;
    why += "; impatto su più persone";
  } else if (any(text, "urgente") && !any(text, "non urgente")) {
    priority = 2;
    why += "; segnalato come urgente";
  } else if (any(text, "quando potete", "non urgente", "richiesta", "vorrei")) {
    priority = 4;
    why += "; richiesta non urgente";
  }
  if (any(text, "produzione ferma", "data breach", "ransomware", "violazione")) {
    priority = 1;
    why += "; possibile incidente critico";
  }
  let sentiment = any(text, "urgente", "ancora", "di nuovo", "inaccettabile", "!!!") ? -0.5 : 0;
  if (any(text, "grazie", "cortesemente", "per favore")) sentiment += 0.3;
  const d = t.description.trim();
  const cut = d.search(/[.!?\n]/);
  const summary = !d ? t.title.trim() : cut > 0 && cut < 220 ? d.slice(0, cut + 1) : d.length > 220 ? d.slice(0, 217) + "..." : d;
  return {
    summary,
    category,
    priority,
    draft: `Buongiorno,\nabbiamo preso in carico la sua segnalazione "${t.title.trim()}" e la aggiorneremo appena avremo novità.\nIl service desk`,
    why: `Regole locali senza AI: ${why}.`,
    sentiment,
  };
}

// ---- storage and seed ----

const ago = (min: number) => new Date(Date.now() - min * 60_000).toISOString();

function seed(): DB {
  const mk = (n: number, type: "incident" | "request", title: string, requester: string, description: string, ageMin: number, extra: Partial<Stored> = {}): Stored => ({
    id: crypto.randomUUID(), number: n, type, title, description, requester, category: "Altro", priority: 3,
    status: "new", reopened: 0, createdAt: ago(ageMin), updatedAt: ago(ageMin), history: [{ status: "new", at: ago(ageMin) }], ...extra,
  });
  const resolvedAt = ago(60 * 20);
  return {
    next: { INC: 1006, REQ: 1003 },
    interactions: {},
    tickets: [
      mk(1005, "incident", "La VPN non si connette da stamattina", "Anna Rossi",
        "Buongiorno, da stamattina io e due colleghi non riusciamo a collegarci alla VPN: errore di autenticazione. Ieri sera abbiamo cambiato la password. Potete aiutarci? Urgente, grazie.", 90),
      mk(1002, "request", "Nuovo laptop per assunzione del 2 dicembre", "Marco Verdi",
        "Vorrei richiedere un portatile per la nuova collega che inizia il 2 dicembre, con Office e accesso al gestionale.", 60 * 30,
        { category: "Postazioni di lavoro", priority: 4, status: "in_progress" }),
      mk(1004, "incident", "La stampante del secondo piano stampa pagine bianche", "Luigi Neri",
        "Dopo aver cambiato il toner la stampante esce solo bianca.", 60 * 52, { category: "Stampanti", priority: 2, status: "in_progress" }),
      mk(1003, "incident", "Outlook chiede la password di continuo", "Giulia Bianchi",
        "Da lunedì Outlook mi chiede la password ogni mezz'ora. Ho già riavviato il PC.", 60 * 75,
        { category: "Email e collaborazione", status: "pending" }),
      mk(1001, "incident", "Monitor esterno non rilevato dopo l'aggiornamento", "Paolo Gallo",
        "Dopo l'aggiornamento di Windows il secondo monitor non viene più rilevato.", 60 * 100,
        { category: "Postazioni di lavoro", status: "resolved", resolvedAt, updatedAt: resolvedAt, survey: { csat: 5, ces: 2, comment: "Risolto in fretta, grazie!" }, sentiment: 0.3 }),
    ],
  };
}

// The seeded pending and resolved tickets need their status history.
function fixHistory(db: DB) {
  for (const t of db.tickets) {
    if (t.history.length > 1 || t.status === "new") continue;
    const opened = Date.parse(t.createdAt);
    if (t.status !== "in_progress") t.history.push({ status: "in_progress", at: new Date(opened + 30 * 60_000).toISOString() });
    if (t.status === "in_progress") t.history.push({ status: "in_progress", at: new Date(opened + 20 * 60_000).toISOString() });
    if (t.status === "pending") t.history.push({ status: "pending", at: ago(60 * 20) });
    if (t.status === "resolved") t.history.push({ status: "resolved", at: t.resolvedAt! });
  }
  return db;
}

let memory: DB | null = null;
function load(): DB {
  if (memory) return memory;
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (raw) return (memory = JSON.parse(raw));
  } catch {
    /* storage unavailable: keep data in memory */
  }
  return (memory = fixHistory(seed()));
}
function save(db: DB) {
  memory = db;
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(db));
  } catch {
    /* storage unavailable */
  }
}
export function resetDemo() {
  memory = null;
  try {
    localStorage.removeItem(STORAGE_KEY);
  } catch {
    /* storage unavailable */
  }
}

const wait = <T,>(v: T) => new Promise<T>((r) => setTimeout(() => r(v), 150));
function find(db: DB, id: string) {
  const t = db.tickets.find((x) => x.id === id);
  if (!t) throw new Error("ticket non trovato");
  return t;
}

export const demoApi = {
  session: () => wait<Session>({ authenticated: true, devMode: false, demo: true, user: { name: "Agente demo" }, aiEnabled: false }),
  list: () => wait(load().tickets.slice().sort((a, b) => b.createdAt.localeCompare(a.createdAt)).map(decorate)),
  get: async (id: string) => wait(decorate(find(load(), id))),
  create: async (in_: { type: string; title: string; description: string; requester: string }) => {
    const title = in_.title.trim();
    if (!title || title.length > 300) throw new Error("il titolo è obbligatorio (massimo 300 caratteri)");
    const db = load();
    const type = in_.type === "request" ? "request" : "incident";
    const k = type === "request" ? "REQ" : "INC";
    const now = new Date().toISOString();
    const t: Stored = {
      id: crypto.randomUUID(), number: db.next[k]++, type, title, description: in_.description, requester: in_.requester,
      category: "Altro", priority: 3, status: "new", reopened: 0, createdAt: now, updatedAt: now, history: [{ status: "new", at: now }],
    };
    db.tickets.push(t);
    save(db);
    return wait(decorate(t));
  },
  update: async (id: string, u: { status?: Status; priority?: number; category?: string }) => {
    const db = load();
    const t = find(db, id);
    const now = new Date().toISOString();
    if (u.status && u.status !== t.status) {
      const closed = (s: Status) => s === "resolved" || s === "closed";
      if (closed(t.status) && !closed(u.status)) t.reopened++;
      t.resolvedAt = closed(u.status) ? (t.resolvedAt ?? now) : undefined;
      t.status = u.status;
      t.history.push({ status: u.status, at: now });
    }
    if (u.priority) t.priority = u.priority;
    if (u.category) t.category = u.category;
    t.updatedAt = now;
    save(db);
    return wait(decorate(t));
  },
  suggest: async (id: string) => {
    const db = load();
    const t = find(db, id);
    const s = heuristic(t);
    const interactionId = crypto.randomUUID();
    db.interactions[interactionId] = { ticketId: id, s };
    t.sentiment = s.sentiment;
    save(db);
    return new Promise<Suggestion>((r) =>
      setTimeout(() => r({ interactionId, suggestion: s, meta: { provider: "none", model: "heuristic", promptVersion: "demo", redactions: 0, latencyMs: 4, fallback: true } }), 500),
    );
  },
  decide: async (interactionId: string, decision: "accepted" | "edited" | "discarded") => {
    const db = load();
    const it = db.interactions[interactionId];
    if (it && decision !== "discarded") {
      const t = find(db, it.ticketId);
      t.category = it.s.category;
      t.priority = it.s.priority;
      t.updatedAt = new Date().toISOString();
    }
    save(db);
    return wait(undefined as void);
  },
  survey: async (id: string, s: { csat?: number; ces?: number; comment: string }) => {
    if (!s.csat && !s.ces) throw new Error("indica almeno CSAT o CES");
    const db = load();
    const t = find(db, id);
    t.survey = s;
    save(db);
    return wait(decorate(t));
  },
};
