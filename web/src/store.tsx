import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { api, type Category, type Person, type Session, type Ticket } from "./api";

type Toast = { id: number; text: string; tone: "ok" | "error" | "ai" };

interface Store {
  session: Session | null;
  tickets: Ticket[] | null;
  categories: Category[];
  people: Person[];
  error: string;
  refresh: () => Promise<void>;
  refreshMeta: () => Promise<void>;
  toast: (text: string, tone?: Toast["tone"]) => void;
  toasts: Toast[];
  setTicket: (t: Ticket) => void;
}

const Ctx = createContext<Store | null>(null);

export function StoreProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<Session | null>(null);
  const [tickets, setTickets] = useState<Ticket[] | null>(null);
  const [categories, setCategories] = useState<Category[]>([]);
  const [people, setPeople] = useState<Person[]>([]);
  const [error, setError] = useState("");
  const [toasts, setToasts] = useState<Toast[]>([]);

  const refresh = useCallback(async () => {
    try {
      setTickets(await api.list());
      setError("");
    } catch (e) {
      setError((e as Error).message);
    }
  }, []);

  const refreshMeta = useCallback(async () => {
    try {
      const [s, c] = await Promise.all([api.session(), api.categories()]);
      setSession(s);
      setCategories(c);
      // The directory is for the service desk; requesters do not see it.
      setPeople(s.user.role === "requester" ? [] : await api.people());
    } catch (e) {
      setError((e as Error).message);
    }
  }, []);

  useEffect(() => {
    void refreshMeta();
    void refresh();
    const t = window.setInterval(refresh, 30_000);
    return () => window.clearInterval(t);
  }, [refresh, refreshMeta]);

  const toast = useCallback((text: string, tone: Toast["tone"] = "ok") => {
    const id = Date.now() + Math.random();
    setToasts((ts) => [...ts, { id, text, tone }]);
    window.setTimeout(() => setToasts((ts) => ts.filter((x) => x.id !== id)), 3800);
  }, []);

  const setTicket = useCallback((t: Ticket) => {
    setTickets((ts) => (ts ? (ts.some((x) => x.id === t.id) ? ts.map((x) => (x.id === t.id ? t : x)) : [t, ...ts]) : ts));
  }, []);

  return (
    <Ctx.Provider value={{ session, tickets, categories, people, error, refresh, refreshMeta, toast, toasts, setTicket }}>
      {children}
    </Ctx.Provider>
  );
}

export function useStore() {
  const s = useContext(Ctx);
  if (!s) throw new Error("StoreProvider missing");
  return s;
}

export const isOpen = (t: Ticket) => t.status !== "resolved" && t.status !== "closed";
