import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { ArrowRight, Headset, Loader2, ShieldCheck, UserRound } from "lucide-react";
import { auth, type AuthOptions, type AuthSession, type Role } from "./api";
import { Logo } from "./App";
import { Bee, Swarm } from "./Bee";

const providerLabel: Record<string, string> = { google: "Google", microsoft: "Microsoft", github: "GitHub" };

function ProviderIcon({ id }: { id: string }) {
  if (id === "google")
    return (
      <svg width="18" height="18" viewBox="0 0 48 48" aria-hidden>
        <path fill="#FFC107" d="M43.6 20.5H42V20H24v8h11.3C33.7 32.7 29.2 36 24 36c-6.6 0-12-5.4-12-12s5.4-12 12-12c3.1 0 5.8 1.2 7.9 3.1l5.7-5.7C34 6.1 29.3 4 24 4 12.9 4 4 12.9 4 24s8.9 20 20 20 20-8.9 20-20c0-1.3-.1-2.4-.4-3.5z" />
        <path fill="#FF3D00" d="m6.3 14.7 6.6 4.8C14.7 15.1 19 12 24 12c3.1 0 5.8 1.2 7.9 3.1l5.7-5.7C34 6.1 29.3 4 24 4 16.3 4 9.7 8.3 6.3 14.7z" />
        <path fill="#4CAF50" d="M24 44c5.2 0 9.9-2 13.4-5.2l-6.2-5.2C29.2 35.1 26.7 36 24 36c-5.2 0-9.6-3.3-11.3-8l-6.5 5C9.5 39.6 16.2 44 24 44z" />
        <path fill="#1976D2" d="M43.6 20.5H42V20H24v8h11.3c-.8 2.2-2.2 4.2-4.1 5.6l6.2 5.2C37 39.2 44 34 44 24c0-1.3-.1-2.4-.4-3.5z" />
      </svg>
    );
  if (id === "microsoft")
    return (
      <svg width="16" height="16" viewBox="0 0 22 22" aria-hidden>
        <path fill="#f25022" d="M0 0h10v10H0z" />
        <path fill="#7fba00" d="M12 0h10v10H12z" />
        <path fill="#00a4ef" d="M0 12h10v10H0z" />
        <path fill="#ffb900" d="M12 12h10v10H12z" />
      </svg>
    );
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" aria-hidden fill="currentColor">
      <path d="M12 .5C5.7.5.5 5.7.5 12c0 5.1 3.3 9.4 7.9 10.9.6.1.8-.3.8-.6v-2c-3.2.7-3.9-1.5-3.9-1.5-.5-1.3-1.3-1.7-1.3-1.7-1-.7.1-.7.1-.7 1.2.1 1.8 1.2 1.8 1.2 1 1.8 2.8 1.3 3.5 1 .1-.8.4-1.3.7-1.6-2.6-.3-5.3-1.3-5.3-5.7 0-1.3.5-2.3 1.2-3.1-.1-.3-.5-1.5.1-3.2 0 0 1-.3 3.3 1.2a11.5 11.5 0 0 1 6 0C17.3 4.7 18.3 5 18.3 5c.6 1.7.2 2.9.1 3.2.8.8 1.2 1.9 1.2 3.1 0 4.4-2.7 5.4-5.3 5.7.4.4.8 1.1.8 2.2v3.3c0 .3.2.7.8.6A11.5 11.5 0 0 0 23.5 12C23.5 5.7 18.3.5 12 .5z" />
    </svg>
  );
}

// Honeycomb cells that light up one after another behind the mascot.
const CELLS = [
  [-30, 18, "#b9a8ff"], [8, 6, "#ffb020"], [46, 18, "#b9a8ff"], [84, 6, "#ff7a1a"], [-30, 62, "#ff7a1a"],
  [84, 50, "#b9a8ff"], [122, 62, "#b9a8ff"], [-68, 40, "#b9a8ff"], [8, 94, "#b9a8ff"], [122, 18, "#ffb020"],
  [-68, 84, "#ff7a1a"], [46, 106, "#ffb020"], [84, 94, "#b9a8ff"],
] as const;

function HexGlow() {
  const r = 24, h = (p: number, q: number) =>
    Array.from({ length: 6 }, (_, k) => {
      const a = (Math.PI / 3) * k + Math.PI / 6;
      return `${(p + r * Math.cos(a)).toFixed(1)},${(q + r * Math.sin(a)).toFixed(1)}`;
    }).join(" ");
  return (
    <svg className="pointer-events-none absolute -inset-[30%] h-[160%] w-[160%]" viewBox="-110 -20 270 160" aria-hidden>
      {CELLS.map(([x, y, c], i) => (
        <polygon
          key={i}
          className="hex-cell"
          points={h(x, y)}
          fill={c}
          fillOpacity="0.07"
          stroke={c}
          strokeOpacity="0.7"
          strokeWidth="1.2"
          style={{ animationDelay: `${(i * 0.47) % 6}s`, filter: `drop-shadow(0 0 4px ${c})` }}
        />
      ))}
    </svg>
  );
}

const demoIcon: Record<Role, ReactNode> = {
  admin: <ShieldCheck size={16} />,
  agent: <Headset size={16} />,
  requester: <UserRound size={16} />,
};
const demoRole: Record<Role, string> = { admin: "Amministratore", agent: "Agente", requester: "Richiedente" };

const field =
  "block w-full rounded-xl border-0 bg-white/[0.07] px-3.5 py-2.5 text-sm text-white ring-1 ring-inset ring-white/15 placeholder:text-white/35 transition focus:bg-white/10 focus:outline-none focus:ring-2 focus:ring-[#ffb020]";

export function Login({ onSignedIn, notice }: { onSignedIn: (s: AuthSession) => void; notice: string }) {
  const [opts, setOpts] = useState<AuthOptions | null>(null);
  const [mode, setMode] = useState<"login" | "register">("login");
  const [form, setForm] = useState({ name: "", organization: "", email: "", password: "" });
  const [busy, setBusy] = useState<string>("");
  const [message, setMessage] = useState(notice);
  const beeRef = useRef<HTMLDivElement>(null);
  const [aim, setAim] = useState(0);

  useEffect(() => {
    auth.options().then(setOpts).catch(() => setOpts({ login: [], email: true, signup: false, demo: false, demoAccounts: [] }));
  }, []);
  useEffect(() => setMessage(notice), [notice]);

  // The bee turns slightly towards the pointer, sting first.
  useEffect(() => {
    const on = (e: PointerEvent) => {
      const r = beeRef.current?.getBoundingClientRect();
      if (!r) return;
      const dy = (e.clientY - (r.top + r.height / 2)) / window.innerHeight;
      setAim(Math.max(-7, Math.min(7, dy * 16)));
    };
    window.addEventListener("pointermove", on);
    return () => window.removeEventListener("pointermove", on);
  }, []);

  const run = async (key: string, p: () => Promise<AuthSession>) => {
    setBusy(key);
    setMessage("");
    try {
      onSignedIn(await p());
    } catch (e) {
      setMessage((e as Error).message);
      setBusy("");
    }
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (mode === "login") void run("email", () => auth.login(form.email, form.password));
    else void run("email", () => auth.register(form));
  };

  const set = (k: keyof typeof form) => (e: { target: { value: string } }) => setForm({ ...form, [k]: e.target.value });

  return (
    <div className="login-bg relative min-h-screen overflow-hidden text-white">
      <div className="login-aurora pointer-events-none absolute -inset-40" aria-hidden />
      <div className="login-comb pointer-events-none absolute inset-0" aria-hidden />
      <Swarm anchor={beeRef} />

      <div className="relative mx-auto grid min-h-screen max-w-7xl items-center gap-6 px-4 py-8 sm:px-8 lg:grid-cols-[1.25fr_minmax(0,27rem)] lg:gap-10">
        {/* Hero */}
        <section className="relative lg:grid lg:grid-cols-[minmax(0,1.15fr)_minmax(0,0.85fr)] lg:items-center lg:gap-4">
          <div className="relative z-10">
            <div className="flex items-center gap-3">
              <Logo size={40} />
              <span className="text-xl font-extrabold tracking-[0.32em]">ALVEO</span>
            </div>
            <h1 className="mt-6 max-w-xl text-4xl font-extrabold leading-[1.05] tracking-tight [text-wrap:balance] sm:text-5xl">
              Il service desk che{" "}
              <span className="bg-gradient-to-r from-[#ffb020] via-flare-500 to-[#ff2e7e] bg-clip-text text-transparent">punge i problemi</span>.
            </h1>
            <p className="mt-4 max-w-md text-[15px] leading-7 text-white/65">
              Ticket, SLA ed esperienza delle persone in un unico alveare. L'assistente AI lavora al tuo fianco, con il provider che scegli tu.
            </p>
          </div>
          <div ref={beeRef} className="relative mx-auto mt-4 aspect-[48/73] w-[min(56vw,17rem)] sm:w-[min(44vw,20rem)] lg:mt-0 lg:w-full lg:max-w-[22rem]">
            <HexGlow />
            <div className="absolute inset-[20%] rounded-full bg-[#7a5af8]/35 blur-3xl" aria-hidden />
            <div className="bee-aim relative h-full w-full" style={{ ["--aim" as string]: `${aim}deg` }}>
              <Bee className="h-full w-full" />
            </div>
          </div>
        </section>

        {/* Sign-in card */}
        <section className="glass relative w-full rounded-[28px] p-6 ring-1 ring-white/15 sm:p-8">
          <h2 className="text-2xl font-extrabold tracking-tight">{mode === "login" ? "Bentornato" : "Crea il tuo spazio di lavoro"}</h2>
          <p className="mt-1 text-sm text-white/60">{mode === "login" ? "Accedi per gestire i ticket del tuo team." : "Diventi amministratore e inviti il tuo team quando vuoi."}</p>

          {opts && opts.login.length > 0 && (
            <div className="mt-6 grid gap-2.5">
              {opts.login.map((p) => (
                <a
                  key={p}
                  href={`/api/v1/auth/oauth/${p}/start`}
                  onClick={() => setBusy(p)}
                  className="flex items-center justify-center gap-2.5 rounded-xl bg-white px-4 py-2.5 text-sm font-semibold text-ink-950 transition hover:-translate-y-px hover:shadow-[0_10px_30px_-12px_rgba(255,176,32,0.7)]"
                >
                  {busy === p ? <Loader2 size={18} className="animate-spin" /> : <ProviderIcon id={p} />}
                  Continua con {providerLabel[p] ?? p}
                </a>
              ))}
            </div>
          )}

          {opts && opts.login.length > 0 && (
            <div className="my-6 flex items-center gap-3 text-[11px] font-semibold uppercase tracking-[0.16em] text-white/40">
              <span className="h-px flex-1 bg-white/15" /> oppure con email <span className="h-px flex-1 bg-white/15" />
            </div>
          )}

          <form onSubmit={submit} className={`space-y-3 ${opts && opts.login.length > 0 ? "" : "mt-6"}`}>
            {mode === "register" && (
              <>
                <input className={field} placeholder="Nome e cognome" autoComplete="name" required value={form.name} onChange={set("name")} aria-label="Nome e cognome" />
                <input className={field} placeholder="Organizzazione" autoComplete="organization" required value={form.organization} onChange={set("organization")} aria-label="Organizzazione" />
              </>
            )}
            <input className={field} type="email" placeholder="Email di lavoro" autoComplete="email" required value={form.email} onChange={set("email")} aria-label="Email" />
            <input
              className={field}
              type="password"
              placeholder={mode === "login" ? "Password" : "Password (almeno 10 caratteri)"}
              autoComplete={mode === "login" ? "current-password" : "new-password"}
              required
              minLength={mode === "register" ? 10 : undefined}
              value={form.password}
              onChange={set("password")}
              aria-label="Password"
            />
            {message && (
              <p role="alert" className="rounded-xl bg-[#ff2e7e]/15 px-3 py-2 text-sm text-[#ffc2d6] ring-1 ring-[#ff2e7e]/30">
                {message}
              </p>
            )}
            <button
              type="submit"
              disabled={!!busy}
              className="group inline-flex w-full items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-[#ffb020] via-flare-500 to-[#ff2e7e] px-4 py-3 text-sm font-bold text-white shadow-[0_14px_30px_-12px_rgba(255,91,46,0.9)] transition hover:-translate-y-px disabled:opacity-60"
            >
              {busy === "email" ? <Loader2 size={18} className="animate-spin" /> : null}
              {mode === "login" ? "Accedi" : "Crea spazio di lavoro"}
              <ArrowRight size={16} className="transition group-hover:translate-x-0.5" />
            </button>
          </form>

          {opts?.signup && (
            <p className="mt-4 text-center text-sm text-white/60">
              {mode === "login" ? "Nuovo su Alveo? " : "Hai già un account? "}
              <button
                className="font-semibold text-[#ffc94d] underline-offset-4 hover:underline"
                onClick={() => {
                  setMode(mode === "login" ? "register" : "login");
                  setMessage("");
                }}
              >
                {mode === "login" ? "Crea uno spazio di lavoro" : "Accedi"}
              </button>
            </p>
          )}

          {opts?.demo && (
            <div className="mt-6 rounded-2xl bg-white/[0.06] p-4 ring-1 ring-white/10">
              <p className="text-xs font-bold uppercase tracking-[0.14em] text-white/50">Prova la demo, con dati fittizi</p>
              <div className="mt-3 grid grid-cols-3 gap-2">
                {opts.demoAccounts.map((a) => (
                  <button
                    key={a.Role}
                    onClick={() => void run(a.Role, () => auth.demo(a.Role))}
                    disabled={!!busy}
                    className="flex flex-col items-center gap-1 rounded-xl bg-white/[0.06] px-2 py-2.5 text-center ring-1 ring-white/10 transition hover:bg-white/[0.12] hover:ring-[#ffb020]/60 disabled:opacity-60"
                    title={`Entra come ${a.Name}`}
                  >
                    <span className="text-[#ffc94d]">{busy === a.Role ? <Loader2 size={16} className="animate-spin" /> : demoIcon[a.Role]}</span>
                    <span className="text-[12px] font-bold leading-tight">{demoRole[a.Role]}</span>
                    <span className="text-[10px] leading-tight text-white/50">{a.Name}</span>
                  </button>
                ))}
              </div>
            </div>
          )}
          <p className="mt-6 text-center text-[11px] text-white/35">Open source · AGPL-3.0</p>
        </section>
      </div>
    </div>
  );
}
