import { useCallback, useEffect, useState } from "react";
import { api, type Session, type Ticket } from "./api";
import { resetDemo } from "./demo";
import { NewTicket } from "./NewTicket";
import { TicketDetail } from "./TicketDetail";
import { Button, PriorityPill, SLABar, XLABadge, statusLabel } from "./ui";

type View = { name: "list" } | { name: "new" } | { name: "ticket"; id: string };

function viewFromHash(): View {
  const h = window.location.hash.replace(/^#\/?/, "");
  if (h === "nuovo") return { name: "new" };
  if (h.startsWith("ticket/")) return { name: "ticket", id: h.slice(7) };
  return { name: "list" };
}

export default function App() {
  const [view, setView] = useState<View>(viewFromHash);
  const [session, setSession] = useState<Session | null>(null);

  useEffect(() => {
    const on = () => setView(viewFromHash());
    window.addEventListener("hashchange", on);
    api.session().then(setSession).catch(() => setSession(null));
    return () => window.removeEventListener("hashchange", on);
  }, []);

  const go = (hash: string) => {
    window.location.hash = hash;
  };

  return (
    <div className="min-h-screen">
      <header className="border-b border-slate-200 bg-white">
        <div className="mx-auto flex max-w-6xl items-center justify-between gap-4 px-4 py-3">
          <a href="#/" className="text-base font-semibold tracking-tight">
            ITSM <span className="font-normal text-slate-500">Service Desk</span>
          </a>
          <div className="flex items-center gap-3 text-sm text-slate-600">
            {session?.devMode && <span className="rounded bg-amber-100 px-2 py-0.5 text-xs text-amber-900">Modalità sviluppo</span>}
            <span className="hidden sm:inline">{session?.user.name}</span>
          </div>
        </div>
      </header>
      {session?.demo && (
        <div className="border-b border-amber-200 bg-amber-50">
          <p className="mx-auto max-w-6xl px-4 py-2 text-xs text-amber-900">
            Demo con dati fittizi: le modifiche restano solo in questo browser.{" "}
            <button
              className="underline"
              onClick={() => {
                resetDemo();
                window.location.hash = "/";
                window.location.reload();
              }}
            >
              Ripristina i dati di esempio
            </button>
          </p>
        </div>
      )}
      <main className="mx-auto max-w-6xl px-4 py-6">
        {session && !session.authenticated ? (
          <p className="rounded-md bg-white p-6 text-sm ring-1 ring-slate-200">
            Accesso non configurato. In sviluppo avvia il server con <code>ITSM_DEV_AUTH=true</code>.
          </p>
        ) : view.name === "new" ? (
          <NewTicket onCreated={(t) => go(`/ticket/${t.id}`)} onCancel={() => go("/")} />
        ) : view.name === "ticket" ? (
          <TicketDetail id={view.id} aiEnabled={session?.aiEnabled ?? false} onBack={() => go("/")} />
        ) : (
          <TicketList onOpen={(id) => go(`/ticket/${id}`)} onNew={() => go("/nuovo")} />
        )}
      </main>
    </div>
  );
}

function TicketList({ onOpen, onNew }: { onOpen: (id: string) => void; onNew: () => void }) {
  const [items, setItems] = useState<Ticket[] | null>(null);
  const [error, setError] = useState("");

  const load = useCallback(() => {
    api.list().then(setItems).catch((e: Error) => setError(e.message));
  }, []);
  useEffect(() => {
    load();
    const t = window.setInterval(load, 30_000);
    return () => window.clearInterval(t);
  }, [load]);

  return (
    <section>
      <div className="mb-4 flex items-center justify-between">
        <h1 className="text-xl font-semibold">Ticket</h1>
        <Button onClick={onNew}>Nuovo ticket</Button>
      </div>
      {error && <p className="mb-4 rounded-md bg-rose-50 p-3 text-sm text-rose-800">{error}</p>}
      {items === null ? (
        <p className="text-sm text-slate-500">Caricamento…</p>
      ) : items.length === 0 ? (
        <p className="rounded-md bg-white p-6 text-sm text-slate-600 ring-1 ring-slate-200">
          Nessun ticket. Creane uno o esegui <code>itsm seed</code> per i dati di esempio.
        </p>
      ) : (
        <ul className="divide-y divide-slate-200 overflow-hidden rounded-lg bg-white ring-1 ring-slate-200">
          {items.map((t) => (
            <li key={t.id}>
              <button
                onClick={() => onOpen(t.id)}
                className="flex w-full flex-col gap-2 px-4 py-3 text-left hover:bg-slate-50 sm:flex-row sm:items-center sm:gap-4"
              >
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2 text-xs text-slate-500">
                    <span className="font-mono">{t.key}</span>
                    <PriorityPill p={t.priority} />
                    <span>{statusLabel[t.status]}</span>
                    <span className="hidden sm:inline">· {t.category}</span>
                  </div>
                  <p className="mt-0.5 truncate font-medium">{t.title}</p>
                  <p className="truncate text-xs text-slate-500">{t.requester}</p>
                </div>
                <div className="flex items-center gap-3">
                  <XLABadge xla={t.xla} />
                  <SLABar sla={t.sla} compact />
                </div>
              </button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
