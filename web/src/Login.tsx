import { useEffect, useRef, useState, type FormEvent } from "react";
import { ArrowRight, Loader2 } from "lucide-react";
import { auth, type AuthOptions, type AuthSession } from "./api";
import { Logo } from "./App";
import { Bee, Swarm } from "./Bee";
import { Hive } from "./Hive";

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

// AI providers Alveo connects to, shown under the sign-in card. Each logo is
// used as a mask and painted white. Marks belong to their owners.
const providerLogos = Object.entries(
  import.meta.glob("./assets/providers/*.svg", { eager: true, query: "?url", import: "default" }) as Record<string, string>,
).map(([path, url]) => ({ id: path.split("/").pop()!.replace(".svg", ""), url }));
const providerNames: Record<string, string> = {
  openai: "OpenAI", anthropic: "Anthropic", gemini: "Google Gemini", mistral: "Mistral AI", deepseek: "DeepSeek",
  openrouter: "OpenRouter", groq: "Groq", fireworks_ai: "Fireworks AI", xai: "xAI", ollama: "Ollama",
};

function ProviderMarquee() {
  const row = [...providerLogos, ...providerLogos];
  return (
    <div className="mt-6">
      <p className="text-center text-[11px] font-semibold uppercase tracking-[0.16em] text-white/45">L'assistente AI funziona con</p>
      <div className="marquee mt-3" role="img" aria-label={`Compatibile con ${providerLogos.map((l) => providerNames[l.id] ?? l.id).join(", ")} e altri`}>
        <div className="marquee-track" aria-hidden>
          {[row, row].map((r, k) => (
            <div className="marquee-set" key={k}>
              {r.map((l, i) => (
                <span key={`${l.id}-${i}`} className="marquee-logo" style={{ WebkitMaskImage: `url("${l.url}")`, maskImage: `url("${l.url}")` }} />
              ))}
            </div>
          ))}
        </div>
      </div>
      <p className="mt-4 text-center text-[10.5px] leading-relaxed text-white/40">
        Nomi e loghi appartengono ai rispettivi proprietari e sono mostrati solo per indicare la compatibilità. Alveo è un progetto open source
        indipendente, non affiliato né approvato da questi fornitori.
      </p>
    </div>
  );
}

// One claim per visit, picked at random: a plain lead-in and a gradient ending.
const CLAIMS: [string, string][] = [
  ["Il problema arriva.", "Lo sciame risolve"],
  ["Il service desk che", "lavora come uno sciame"],
  ["Meno rimpalli,", "risoluzione più veloce"],
];

const field =
  "block w-full rounded-xl border-0 bg-white/[0.07] px-3.5 py-2.5 text-sm text-white ring-1 ring-inset ring-white/15 placeholder:text-white/35 transition focus:bg-white/10 focus:outline-none focus:ring-2 focus:ring-[#ffb020]";

export function Login({
  onSignedIn,
  notice,
  passwordToken,
  mfaToken,
}: {
  onSignedIn: (s: AuthSession) => void;
  notice: string;
  passwordToken?: string;
  mfaToken?: string;
}) {
  const [claim] = useState(() => CLAIMS[Math.floor(Math.random() * CLAIMS.length)]);
  const [opts, setOpts] = useState<AuthOptions | null>(null);
  const [mode, setMode] = useState<"login" | "register" | "forgot" | "set">(passwordToken ? "set" : "login");
  const [link, setLink] = useState<{ email: string; name: string; purpose: "invite" | "reset" } | null>(null);
  const [info, setInfo] = useState("");
  const [form, setForm] = useState({ name: "", organization: "", email: "", password: "" });
  const [busy, setBusy] = useState<string>("");
  // The second step: a token from the right password, and the code of the app.
  const [mfa, setMfa] = useState(mfaToken ?? "");
  const [code, setCode] = useState("");
  const [message, setMessage] = useState(notice);
  const beeRef = useRef<HTMLDivElement>(null);
  const cardRef = useRef<HTMLElement>(null);
  const [aim, setAim] = useState(0);

  useEffect(() => {
    auth.options().then(setOpts).catch(() => setOpts({ login: [], email: true, signup: false, demo: false, demoAccounts: [] }));
  }, []);
  useEffect(() => setMessage(notice), [notice]);
  useEffect(() => {
    if (!passwordToken) return;
    auth.passwordLink(passwordToken).then(setLink).catch((e) => setMessage((e as Error).message));
  }, [passwordToken]);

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
      const s = await p();
      if (s.mfa_required && s.mfa_token) {
        setMfa(s.mfa_token);
        setCode("");
        setBusy("");
        return;
      }
      onSignedIn(s);
    } catch (e) {
      setMessage((e as Error).message);
      setBusy("");
    }
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (mfa) {
      void run("email", () => auth.loginCode(mfa, code));
      return;
    }
    if (mode === "login") void run("email", () => auth.login(form.email, form.password));
    else if (mode === "register") void run("email", () => auth.register(form));
    else if (mode === "set") {
      if (form.password !== form.name) {
        setMessage("Le due password non coincidono.");
        return;
      }
      void run("email", async () => {
        const s = await auth.setPassword(passwordToken ?? "", form.password);
        history.replaceState(null, "", window.location.pathname + "#/");
        return s;
      });
    } else {
      setBusy("email");
      setMessage("");
      auth
        .forgot(form.email)
        .then((r) => setInfo(r.status))
        .catch((e) => setMessage((e as Error).message))
        .finally(() => setBusy(""));
    }
  };
  const title = mfa ? "Verifica in due passaggi" : { login: "Bentornato", register: "Crea il tuo spazio di lavoro", forgot: "Password dimenticata", set: link?.purpose === "invite" ? `Benvenuto${link?.name ? ", " + link.name.split(" ")[0] : ""}` : "Nuova password" }[mode];
  const subtitle = mfa ? "Inserisci il codice di 6 cifre dell'app di autenticazione, o un codice di recupero." : {
    login: "Accedi per gestire i ticket del tuo team.",
    register: "Diventi amministratore e inviti il tuo team quando vuoi.",
    forgot: "Ti mandiamo per email un link per sceglierne una nuova.",
    set: link ? `Scegli la password per ${link.email}.` : "Verifica del link in corso…",
  }[mode];

  const set = (k: keyof typeof form) => (e: { target: { value: string } }) => setForm({ ...form, [k]: e.target.value });

  return (
    <div className="login-bg relative min-h-screen overflow-hidden text-white">
      <div className="login-aurora pointer-events-none absolute -inset-40" aria-hidden />
      <Hive around={cardRef} />
      <Swarm anchor={beeRef} />

      <div className="relative mx-auto grid min-h-screen max-w-7xl items-center gap-6 px-4 py-8 sm:px-8 lg:grid-cols-[1.25fr_minmax(0,27rem)] lg:gap-10">
        {/* Hero */}
        <section className="relative lg:grid lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] lg:items-center lg:gap-4">
          <div className="relative z-10">
            <div className="flex items-center gap-3">
              <Logo size={40} />
              <span className="text-xl font-extrabold tracking-[0.32em]">ALVEO</span>
            </div>
            <h1 className="mt-6 max-w-xl text-4xl font-extrabold leading-[1.05] tracking-tight [text-wrap:balance] sm:text-5xl lg:text-[2.75rem] xl:text-5xl">
              {claim[0]}
              <span className="block w-fit bg-gradient-to-r from-[#ffb020] via-flare-500 to-[#ff2e7e] bg-clip-text text-transparent">
                {claim[1]}
                <span className="text-white">.</span>
              </span>
            </h1>
            <p className="mt-4 max-w-md text-[15px] leading-7 text-white/65">
              Alveo nasce per rendere la gestione dei servizi IT più collaborativa, trasparente e sostenibile. Open source, senza lock-in, dalle operations per le operations.
            </p>
          </div>
          <div ref={beeRef} className="relative mx-auto mt-4 aspect-[394/330] w-[min(86vw,22rem)] sm:w-[min(60vw,26rem)] lg:mt-0 lg:w-full lg:max-w-[28rem]">
            <div className="absolute inset-[20%] rounded-full bg-[#7a5af8]/35 blur-3xl" aria-hidden />
            <div className="bee-aim relative h-full w-full" style={{ ["--aim" as string]: `${aim}deg` }}>
              <Bee className="h-full w-full" />
            </div>
          </div>
        </section>

        {/* Sign-in card */}
        <section ref={cardRef} className="glass relative w-full min-w-0 rounded-[28px] p-6 ring-1 ring-white/15 sm:p-8">
          <h2 className="text-2xl font-extrabold tracking-tight">{title}</h2>
          <p className="mt-1 text-sm text-white/60">{subtitle}</p>

          {!mfa && opts && opts.login.length > 0 && (mode === "login" || mode === "register") && (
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

          {!mfa && opts && opts.login.length > 0 && (mode === "login" || mode === "register") && (
            <div className="my-6 flex items-center gap-3 text-[11px] font-semibold uppercase tracking-[0.16em] text-white/40">
              <span className="h-px flex-1 bg-white/15" /> oppure con email <span className="h-px flex-1 bg-white/15" />
            </div>
          )}

          <form onSubmit={submit} className={`space-y-3 ${!mfa && opts && opts.login.length > 0 && (mode === "login" || mode === "register") ? "" : "mt-6"}`}>
            {mfa && (
              <input
                className={`${field} text-center font-mono text-lg tracking-[0.3em]`}
                placeholder="123456"
                inputMode="text"
                autoComplete="one-time-code"
                autoFocus
                required
                maxLength={12}
                value={code}
                onChange={(e) => setCode(e.target.value)}
                aria-label="Codice di verifica"
              />
            )}
            {!mfa && mode === "register" && (
              <>
                <input className={field} placeholder="Nome e cognome" autoComplete="name" required value={form.name} onChange={set("name")} aria-label="Nome e cognome" />
                <input className={field} placeholder="Organizzazione" autoComplete="organization" required value={form.organization} onChange={set("organization")} aria-label="Organizzazione" />
              </>
            )}
            {!mfa && mode !== "set" && (
              <input className={field} type="email" placeholder="Email di lavoro" autoComplete="email" required value={form.email} onChange={set("email")} aria-label="Email" />
            )}
            {!mfa && mode !== "forgot" && (
              <input
                className={field}
                type="password"
                placeholder={mode === "login" ? "Password" : "Password (almeno 10 caratteri)"}
                autoComplete={mode === "login" ? "current-password" : "new-password"}
                required
                minLength={mode === "login" ? undefined : 10}
                value={form.password}
                onChange={set("password")}
                aria-label="Password"
              />
            )}
            {!mfa && mode === "set" && (
              <input
                className={field}
                type="password"
                placeholder="Ripeti la password"
                autoComplete="new-password"
                required
                minLength={10}
                value={form.name}
                onChange={set("name")}
                aria-label="Ripeti la password"
              />
            )}
            {!mfa && mode === "login" && (
              <button
                type="button"
                className="-mt-1 block text-xs font-semibold text-white/55 underline-offset-4 hover:text-white hover:underline"
                onClick={() => {
                  setMode("forgot");
                  setMessage("");
                  setInfo("");
                }}
              >
                Password dimenticata?
              </button>
            )}
            {info && (
              <p role="status" className="rounded-xl bg-emerald-400/15 px-3 py-2 text-sm text-emerald-100 ring-1 ring-emerald-300/30">
                {info}
              </p>
            )}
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
              {mfa ? "Verifica ed entra" : { login: "Accedi", register: "Crea spazio di lavoro", forgot: "Mandami il link", set: "Salva ed entra" }[mode]}
              <ArrowRight size={16} className="transition group-hover:translate-x-0.5" />
            </button>
          </form>

          {(mfa || mode === "forgot" || mode === "set") && (
            <p className="mt-4 text-center text-sm text-white/60">
              <button
                className="font-semibold text-[#ffc94d] underline-offset-4 hover:underline"
                onClick={() => {
                  setMode("login");
                  setMfa("");
                  setMessage("");
                  setInfo("");
                  if (passwordToken) history.replaceState(null, "", window.location.pathname + "#/");
                }}
              >
                Torna all'accesso
              </button>
            </p>
          )}

          {!mfa && opts?.signup && (mode === "login" || mode === "register") && (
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

          <ProviderMarquee />
          <p className="mt-6 text-center text-[11px] text-white/35">Open source · AGPL-3.0</p>
        </section>
      </div>
    </div>
  );
}
