import { useEffect, useState } from "react";
import { BarChart3, BookOpen, Boxes, CheckCircle2, Clock, HardDrive, LayoutDashboard, LogOut, Menu, Plus, Search, Settings2, ShieldCheck, Sparkles, Ticket as TicketIcon, X, XCircle, type LucideIcon } from "lucide-react";
import { Admin } from "./Admin";
import { Assets } from "./Assets";
import { Cmdb } from "./Cmdb";
import { Knowledge } from "./Knowledge";
import { MyApprovals, NotificationBell } from "./Approvals";
import { auth, signOut, type AuthSession, type Role, type Workspace } from "./api";
import { Dashboard } from "./Dashboard";
import { go } from "./nav";
import { NewTicket } from "./NewTicket";
import { Account, TicketReport, TimeReport } from "./ops";
import { SearchPalette } from "./Search";
import { TicketDetail } from "./TicketDetail";
import { TicketList } from "./TicketList";
import { typeLabel, useStore } from "./store";
import { Avatar, Button } from "./ui";

type View =
  | { name: "dashboard" }
  | { name: "tickets"; filter?: string }
  | { name: "new" }
  | { name: "ticket"; id: string }
  | { name: "admin"; tab?: string; sub?: string }
  | { name: "approvals" }
  | { name: "cmdb"; sub: string }
  | { name: "assets"; sub: string }
  | { name: "kb"; sub: string }
  | { name: "time" }
  | { name: "report" }
  | { name: "account" };

function viewFromHash(): View {
  const h = window.location.hash.replace(/^#\/?/, "");
  if (h === "nuovo" || h.startsWith("nuovo?")) return { name: "new" };
  if (h.startsWith("ticket/")) return { name: "ticket", id: h.slice(7) };
  if (h === "ticket" || h.startsWith("ticket?")) return { name: "tickets", filter: h.split("?f=")[1] };
  if (h.startsWith("admin")) return { name: "admin", tab: h.split("/")[1], sub: h.split("/").slice(2).join("/") };
  if (h === "approvazioni") return { name: "approvals" };
  if (h === "cmdb" || h.startsWith("cmdb/") || h.startsWith("cmdb?")) return { name: "cmdb", sub: h.replace(/^cmdb\/?/, "") };
  if (h === "asset" || h.startsWith("asset/") || h.startsWith("asset?")) return { name: "assets", sub: h.replace(/^asset\/?/, "") };
  if (h === "kb" || h.startsWith("kb/") || h.startsWith("kb?")) return { name: "kb", sub: h.replace(/^kb\/?/, "") };
  if (h === "tempo") return { name: "time" };
  if (h === "report") return { name: "report" };
  if (h === "account") return { name: "account" };
  return { name: "dashboard" };
}

const nav: { label: string; icon: LucideIcon; hash: string; match: View["name"][] }[] = [
  { label: "Panoramica", icon: LayoutDashboard, hash: "/", match: ["dashboard"] },
  { label: "Ticket", icon: TicketIcon, hash: "/ticket", match: ["tickets", "ticket"] },
  { label: "Nuovo ticket", icon: Plus, hash: "/nuovo", match: ["new"] },
  { label: "Approvazioni", icon: ShieldCheck, hash: "/approvazioni", match: ["approvals"] },
];

/** Alveo mark: a honeycomb cell with the sting glint at its heart. */
export function Logo({ size = 30 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 32 32" aria-hidden>
      <defs>
        <linearGradient id="alveo-lg" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#ffb020" />
          <stop offset="0.45" stopColor="#ff5b2e" />
          <stop offset="0.75" stopColor="#ff2e7e" />
          <stop offset="1" stopColor="#3d5afe" />
        </linearGradient>
      </defs>
      <path d="M16 1.5 28.6 8.75v14.5L16 30.5 3.4 23.25V8.75Z" fill="url(#alveo-lg)" />
      <path d="M16 8.2 22.6 12v7.9L16 23.7l-6.6-3.8V12Z" fill="none" stroke="#fff" strokeOpacity=".9" strokeWidth="2" strokeLinejoin="round" />
      <path d="M16 12.6l.9 2.5 2.5.9-2.5.9-.9 2.5-.9-2.5-2.5-.9 2.5-.9Z" fill="#fff" />
    </svg>
  );
}

// Configuration and knowledge: the CMDB and the asset register are for the service desk.
const manage: { label: string; icon: LucideIcon; hash: string; match: View["name"]; staff: boolean }[] = [
  { label: "Knowledge base", icon: BookOpen, hash: "/kb", match: "kb", staff: false },
  { label: "CMDB", icon: Boxes, hash: "/cmdb", match: "cmdb", staff: true },
  { label: "Asset", icon: HardDrive, hash: "/asset", match: "assets", staff: true },
  { label: "Tempo lavorato", icon: Clock, hash: "/tempo", match: "time", staff: true },
  { label: "Report", icon: BarChart3, hash: "/report", match: "report", staff: true },
];

const roleLabel: Record<Role, string> = { admin: "Amministratore", agent: "Agente", requester: "Richiedente" };

export default function App({ onSwitched }: { onSwitched: (s: AuthSession) => void }) {
  const [view, setView] = useState<View>(viewFromHash);
  const [nav_, setNav] = useState(0);
  const [menu, setMenu] = useState(false);
  const [search, setSearch] = useState(false);
  const { session, toasts, error, toast, openByType } = useStore();
  const typeFilter = view.name === "tickets" ? new URLSearchParams("f=" + (view.filter ?? "")).get("t") : null;
  // Requesters open only incidents and service requests.
  const typeNav = (session?.user.role === "requester" ? ["incident", "request"] : ["incident", "problem", "change", "request"]).map((t) => ({
    type: t,
    label: typeLabel[t]!,
  }));
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [tenantId, setTenantId] = useState("");
  const isAdmin = session?.user.role === "admin";

  useEffect(() => {
    auth.me().then((m) => { setWorkspaces(m.workspaces); setTenantId(m.tenantId); }).catch(() => setWorkspaces([]));
  }, []);

  const switchTo = async (id: string) => {
    try {
      onSwitched(await auth.switchTo(id));
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };

  useEffect(() => {
    const on = () => {
      setView(viewFromHash());
      setNav((n) => n + 1);
      setMenu(false);
      window.scrollTo({ top: 0 });
    };
    const key = (e: KeyboardEvent) => {
      const typing = e.target instanceof HTMLElement && e.target.closest("input, textarea, select, [contenteditable]");
      if ((e.key === "k" && (e.metaKey || e.ctrlKey)) || (e.key === "/" && !typing)) {
        e.preventDefault();
        setSearch(true);
      }
    };
    window.addEventListener("hashchange", on);
    window.addEventListener("keydown", key);
    return () => {
      window.removeEventListener("hashchange", on);
      window.removeEventListener("keydown", key);
    };
  }, []);

  // Remount the page on every navigation, including a repeated search for the same text.
  const key = nav_;

  return (
    <div className="min-h-screen lg:pl-64">
      {/* Sidebar */}
      <aside
        className={`fixed inset-y-0 left-0 z-40 flex w-64 flex-col bg-ink-950 text-ink-300 transition-transform duration-300 lg:translate-x-0 ${menu ? "translate-x-0" : "-translate-x-full"}`}
      >
        <div className="pointer-events-none absolute -left-20 top-10 h-56 w-56 rounded-full bg-flare-500/20 blur-3xl" />
        <div className="pointer-events-none absolute -right-16 bottom-24 h-48 w-48 rounded-full bg-volt-500/20 blur-3xl" />
        <div className="relative flex items-center gap-3 px-5 py-5">
          <Logo />
          <div className="leading-tight">
            <p className="text-[15px] font-extrabold tracking-[0.18em] text-white">ALVEO</p>
            <p className="text-[11px] text-ink-400">{session?.organization || "Service management"}</p>
          </div>
          <button className="ml-auto rounded-lg p-1 text-ink-400 hover:text-white lg:hidden" onClick={() => setMenu(false)} aria-label="Chiudi menu">
            <X size={18} />
          </button>
        </div>
        <nav className="relative flex-1 space-y-0.5 px-3">
          <p className="px-3 pb-1 pt-3 text-[10px] font-bold uppercase tracking-[0.14em] text-ink-400/70">Lavoro</p>
          {nav.map((n) => {
            const active = n.match.includes(view.name);
            const Icon = n.icon;
            return (
              <a
                key={n.label}
                href={`#${n.hash}`}
                className={`group relative flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium transition ${
                  active ? "bg-white/10 text-white" : "hover:bg-white/5 hover:text-white"
                }`}
              >
                {active && <span className="absolute inset-y-2 left-0 w-1 rounded-full bg-gradient-to-b from-flare-500 to-[#ff2e7e]" />}
                <Icon size={18} className={active ? "text-flare-400" : ""} />
                {n.label}
              </a>
            );
          }).flatMap((el, i) =>
            nav[i]!.hash !== "/ticket"
              ? [el]
              : [
                  el,
                  <ul key="types" className="ml-[1.35rem] space-y-0.5 border-l border-white/10 pl-2.5" aria-label="Ticket aperti per tipo">
                    {typeNav.map((t) => {
                      const on = typeFilter === t.type;
                      return (
                        <li key={t.type}>
                          <a
                            href={`#/ticket?f=open&t=${t.type}`}
                            aria-current={on ? "page" : undefined}
                            className={`flex items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-[13px] transition ${on ? "bg-white/10 font-semibold text-white" : "hover:bg-white/5 hover:text-white"}`}
                          >
                            {t.label}
                            <span className="tabular min-w-6 rounded-full bg-white px-1.5 py-px text-center text-[11px] font-bold text-ink-950" aria-label={`${openByType[t.type] ?? 0} aperti`}>
                              {openByType[t.type] ?? "…"}
                            </span>
                          </a>
                        </li>
                      );
                    })}
                  </ul>,
                ],
          )}
          <p className="px-3 pb-1 pt-5 text-[10px] font-bold uppercase tracking-[0.14em] text-ink-400/70">Gestione</p>
          {manage
            .filter((m) => !m.staff || session?.user.role !== "requester")
            .map((m) => {
              const active = view.name === m.match;
              const Icon = m.icon;
              return (
                <a
                  key={m.hash}
                  href={`#${m.hash}`}
                  className={`relative flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium transition ${active ? "bg-white/10 text-white" : "hover:bg-white/5 hover:text-white"}`}
                >
                  {active && <span className="absolute inset-y-2 left-0 w-1 rounded-full bg-gradient-to-b from-flare-500 to-[#ff2e7e]" />}
                  <Icon size={18} className={active ? "text-flare-400" : ""} />
                  {m.label}
                </a>
              );
            })}
          {isAdmin && <p className="px-3 pb-1 pt-5 text-[10px] font-bold uppercase tracking-[0.14em] text-ink-400/70">Configurazione</p>}
          {isAdmin && <a
            href="#/admin"
            className={`relative flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium transition ${
              view.name === "admin" ? "bg-white/10 text-white" : "hover:bg-white/5 hover:text-white"
            }`}
          >
            {view.name === "admin" && <span className="absolute inset-y-2 left-0 w-1 rounded-full bg-gradient-to-b from-volt-400 to-[#7a5af8]" />}
            <Settings2 size={18} className={view.name === "admin" ? "text-volt-400" : ""} />
            Console admin
          </a>}
        </nav>
        <div className="relative m-3 rounded-2xl bg-white/5 p-3">
          <div className="flex items-center gap-3">
            <a href="#/account" className="flex min-w-0 items-center gap-3 rounded-lg hover:opacity-90" title="Il tuo account e la sicurezza dell'accesso">
              <Avatar name={session?.user.name ?? "?"} size={34} />
              <div className="min-w-0 leading-tight">
                <p className="truncate text-sm font-semibold text-white">{session?.user.name}</p>
                <p className="text-[11px] text-ink-400">{roleLabel[session?.user.role ?? "agent"]}</p>
              </div>
            </a>
            <button
              onClick={() => void signOut()}
              className="ml-auto rounded-lg p-1.5 text-ink-400 transition hover:bg-white/10 hover:text-white"
              aria-label="Esci"
              title="Esci"
            >
              <LogOut size={16} />
            </button>
          </div>
          {workspaces.length > 1 && (
            <select
              aria-label="Spazio di lavoro"
              className="mt-3 w-full rounded-lg border border-white/10 bg-ink-900 px-2 py-1.5 text-xs text-ink-300"
              value={tenantId}
              onChange={(e) => void switchTo(e.target.value)}
            >
              {workspaces.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.name} · {roleLabel[w.role]}
                </option>
              ))}
            </select>
          )}
          {session?.devMode && <p className="mt-2 text-[10px] leading-snug text-ink-400">Ambiente demo con dati fittizi</p>}
        </div>
      </aside>
      {menu && <div className="fixed inset-0 z-30 bg-ink-950/50 backdrop-blur-sm lg:hidden" onClick={() => setMenu(false)} />}

      {/* Top bar */}
      <header className="sticky top-0 z-20 border-b border-line/70 bg-canvas/80 backdrop-blur-xl">
        <div className="mx-auto flex max-w-7xl items-center gap-3 px-4 py-3 sm:px-6">
          <button className="rounded-lg p-1.5 hover:bg-white lg:hidden" onClick={() => setMenu(true)} aria-label="Apri menu">
            <Menu size={20} />
          </button>
          <button
            onClick={() => setSearch(true)}
            className="flex items-center gap-2 rounded-xl bg-white px-3 py-2 text-sm text-slate-400 ring-1 ring-line transition hover:ring-slate-300 sm:max-w-md sm:flex-1"
            aria-label="Cerca"
          >
            <Search size={16} />
            <span className="hidden sm:inline">Cerca ticket, articoli, CI, asset…</span>
            <kbd className="ml-auto hidden rounded-md border border-line bg-canvas px-1.5 text-[10px] font-semibold sm:inline">Ctrl K</kbd>
          </button>
          <div className="ml-auto flex items-center gap-2">
            <NotificationBell />
            {session?.user.role !== "requester" && (
              <span className="hidden items-center gap-1.5 rounded-full bg-white px-3 py-1.5 text-xs font-semibold text-volt-600 ring-1 ring-line md:inline-flex">
                <Sparkles size={14} /> Assistente {session?.assistantEnabled === false ? "spento" : "attivo"}
              </span>
            )}
            <Button onClick={() => go("/nuovo")}>
              <Plus size={16} /> Nuovo ticket
            </Button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-7xl px-4 py-6 sm:px-6">
        {error && <p className="mb-4 rounded-xl bg-rose-50 p-3 text-sm text-rose-800 ring-1 ring-rose-200">{error}</p>}
        <div key={key} className="animate-rise">
          {view.name === "dashboard" && <Dashboard />}
          {view.name === "tickets" && <TicketList initialFilter={view.filter} />}
          {view.name === "new" && <NewTicket />}
          {view.name === "ticket" && <TicketDetail id={view.id} />}
          {view.name === "approvals" && <MyApprovals toast={toast} />}
          {view.name === "kb" && <Knowledge sub={view.sub} />}
          {view.name === "time" && (session?.user.role === "requester" ? <StaffOnly /> : <TimeReport />)}
          {view.name === "report" && (session?.user.role === "requester" ? <StaffOnly /> : <TicketReport />)}
          {view.name === "account" && <Account />}
          {view.name === "cmdb" && (session?.user.role === "requester" ? <StaffOnly /> : <Cmdb sub={view.sub} />)}
          {view.name === "assets" && (session?.user.role === "requester" ? <StaffOnly /> : <Assets sub={view.sub} />)}
          {view.name === "admin" && (isAdmin ? <Admin tab={view.tab} sub={view.sub} /> : <p className="rounded-xl bg-white p-6 text-sm text-slate-600 ring-1 ring-line">La console di amministrazione è riservata agli amministratori.</p>)}
        </div>
      </main>

      <SearchPalette open={search} onClose={() => setSearch(false)} />

      <div className="pointer-events-none fixed bottom-4 right-4 z-50 flex flex-col items-end gap-2">
        {toasts.map((t) => (
          <div
            key={t.id}
            className={`pointer-events-auto flex animate-rise items-center gap-2 rounded-2xl px-4 py-3 text-sm font-semibold text-white shadow-2xl ${
              t.tone === "error" ? "bg-breach" : t.tone === "ai" ? "bg-gradient-to-r from-volt-500 to-[#7a5af8]" : "bg-ink-900"
            }`}
          >
            {t.tone === "error" ? <XCircle size={16} /> : t.tone === "ai" ? <Sparkles size={16} /> : <CheckCircle2 size={16} className="text-ok" />}
            {t.text}
          </div>
        ))}
      </div>
    </div>
  );
}

function StaffOnly() {
  return <p className="rounded-xl bg-white p-6 text-sm text-slate-600 ring-1 ring-line">Questa sezione è riservata al service desk.</p>;
}
