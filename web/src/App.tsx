import { useEffect, useState } from "react";
import {
  BookOpen,
  Boxes,
  CheckCircle2,
  FileSignature,
  LayoutDashboard,
  Menu,
  Network,
  Plus,
  Search,
  Settings2,
  Sparkles,
  Ticket as TicketIcon,
  Truck,
  X,
  XCircle,
  type LucideIcon,
} from "lucide-react";
import { Admin } from "./Admin";
import { Dashboard } from "./Dashboard";
import { NewTicket } from "./NewTicket";
import { TicketDetail } from "./TicketDetail";
import { TicketList } from "./TicketList";
import { useStore } from "./store";
import { Avatar, Button } from "./ui";

type View =
  | { name: "dashboard" }
  | { name: "tickets"; filter?: string }
  | { name: "new" }
  | { name: "ticket"; id: string }
  | { name: "admin"; tab?: string };

function viewFromHash(): View {
  const h = window.location.hash.replace(/^#\/?/, "");
  if (h === "nuovo") return { name: "new" };
  if (h.startsWith("ticket/")) return { name: "ticket", id: h.slice(7) };
  if (h === "ticket" || h.startsWith("ticket?")) return { name: "tickets", filter: h.split("?f=")[1] };
  if (h.startsWith("admin")) return { name: "admin", tab: h.split("/")[1] };
  return { name: "dashboard" };
}

export const go = (hash: string) => {
  window.location.hash = hash;
};

const nav: { label: string; icon: LucideIcon; hash?: string; match?: View["name"][]; soon?: boolean }[] = [
  { label: "Panoramica", icon: LayoutDashboard, hash: "/", match: ["dashboard"] },
  { label: "Ticket", icon: TicketIcon, hash: "/ticket", match: ["tickets", "ticket", "new"] },
  { label: "Knowledge base", icon: BookOpen, soon: true },
  { label: "CMDB", icon: Network, soon: true },
  { label: "Asset", icon: Boxes, soon: true },
  { label: "Contratti", icon: FileSignature, soon: true },
  { label: "Fornitori", icon: Truck, soon: true },
];

export function Logo({ size = 30 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 32 32" aria-hidden>
      <defs>
        <linearGradient id="lg" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#ff5b2e" />
          <stop offset="0.55" stopColor="#ff2e7e" />
          <stop offset="1" stopColor="#3d5afe" />
        </linearGradient>
      </defs>
      <rect width="32" height="32" rx="9" fill="url(#lg)" />
      <path d="M7 17h4l2.5-6 4 11 2.5-5H25" fill="none" stroke="#fff" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}

export default function App() {
  const [view, setView] = useState<View>(viewFromHash);
  const [menu, setMenu] = useState(false);
  const { session, toasts, error } = useStore();

  useEffect(() => {
    const on = () => {
      setView(viewFromHash());
      setMenu(false);
      window.scrollTo({ top: 0 });
    };
    window.addEventListener("hashchange", on);
    return () => window.removeEventListener("hashchange", on);
  }, []);

  const key = view.name + ("id" in view ? view.id : "") + ("tab" in view ? (view.tab ?? "") : "");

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
            <p className="text-[15px] font-extrabold tracking-tight text-white">ITSM Open</p>
            <p className="text-[11px] text-ink-400">{session?.organization || "Service management"}</p>
          </div>
          <button className="ml-auto rounded-lg p-1 text-ink-400 hover:text-white lg:hidden" onClick={() => setMenu(false)} aria-label="Chiudi menu">
            <X size={18} />
          </button>
        </div>
        <nav className="relative flex-1 space-y-0.5 px-3">
          <p className="px-3 pb-1 pt-3 text-[10px] font-bold uppercase tracking-[0.14em] text-ink-400/70">Lavoro</p>
          {nav.map((n) => {
            const active = n.match?.includes(view.name);
            const Icon = n.icon;
            return (
              <a
                key={n.label}
                href={n.hash ? `#${n.hash}` : undefined}
                aria-disabled={n.soon}
                className={`group relative flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium transition ${
                  active ? "bg-white/10 text-white" : n.soon ? "cursor-default text-ink-400/60" : "hover:bg-white/5 hover:text-white"
                }`}
              >
                {active && <span className="absolute inset-y-2 left-0 w-1 rounded-full bg-gradient-to-b from-flare-500 to-[#ff2e7e]" />}
                <Icon size={18} className={active ? "text-flare-400" : ""} />
                {n.label}
                {n.soon && <span className="ml-auto rounded-md bg-white/5 px-1.5 py-0.5 text-[10px] font-semibold text-ink-400">presto</span>}
              </a>
            );
          })}
          <p className="px-3 pb-1 pt-5 text-[10px] font-bold uppercase tracking-[0.14em] text-ink-400/70">Configurazione</p>
          <a
            href="#/admin"
            className={`relative flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium transition ${
              view.name === "admin" ? "bg-white/10 text-white" : "hover:bg-white/5 hover:text-white"
            }`}
          >
            {view.name === "admin" && <span className="absolute inset-y-2 left-0 w-1 rounded-full bg-gradient-to-b from-volt-400 to-[#7a5af8]" />}
            <Settings2 size={18} className={view.name === "admin" ? "text-volt-400" : ""} />
            Console admin
          </a>
        </nav>
        <div className="relative m-3 rounded-2xl bg-white/5 p-3">
          <div className="flex items-center gap-3">
            <Avatar name={session?.user.name ?? "?"} size={34} />
            <div className="min-w-0 leading-tight">
              <p className="truncate text-sm font-semibold text-white">{session?.user.name}</p>
              <p className="text-[11px] text-ink-400">{session?.user.role === "admin" ? "Amministratore" : "Agente"}</p>
            </div>
          </div>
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
          <label className="relative hidden max-w-md flex-1 sm:block">
            <Search size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" />
            <input
              placeholder="Cerca ticket, persone, categorie…"
              className="w-full rounded-xl border-0 bg-white py-2 pl-9 pr-14 text-sm ring-1 ring-line transition placeholder:text-slate-400 focus:outline-none focus:ring-2 focus:ring-volt-500"
              onKeyDown={(e) => {
                if (e.key === "Enter") go(`/ticket?f=q:${encodeURIComponent((e.target as HTMLInputElement).value)}`);
              }}
            />
            <kbd className="absolute right-3 top-1/2 -translate-y-1/2 rounded-md border border-line bg-canvas px-1.5 text-[10px] font-semibold text-slate-400">Invio</kbd>
          </label>
          <div className="ml-auto flex items-center gap-2">
            <span className="hidden items-center gap-1.5 rounded-full bg-white px-3 py-1.5 text-xs font-semibold text-volt-600 ring-1 ring-line md:inline-flex">
              <Sparkles size={14} /> Assistente {session?.assistantEnabled === false ? "spento" : "attivo"}
            </span>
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
          {view.name === "admin" && <Admin tab={view.tab} />}
        </div>
      </main>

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
