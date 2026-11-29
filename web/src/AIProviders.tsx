import { useEffect, useState } from "react";
import { CheckCircle2, ExternalLink, KeyRound, Pencil, Plug, Plus, ShieldCheck, Trash2, X, XCircle, Zap } from "lucide-react";
import { api, type AIConnection, type AIConnectionInput, type AIProviderInfo, type SystemInfo } from "./api";
import { useStore } from "./store";
import { Button, Card, formatDate, inputClass, stagger } from "./ui";

export function ProviderMark({ p, size = 36 }: { p?: Pick<AIProviderInfo, "short" | "tint">; size?: number }) {
  const short = p?.short ?? "?";
  return (
    <span
      aria-hidden
      className="grid shrink-0 place-items-center rounded-xl font-extrabold text-white shadow-sm"
      style={{ width: size, height: size, background: p?.tint ?? "#8a92b2", fontSize: size * (short.length > 2 ? 0.3 : 0.36) }}
    >
      {short}
    </span>
  );
}

type Draft = AIConnectionInput & { id?: string; hasKey?: boolean; keyHint?: string };

/** Provider connections of the tenant: each with its own API key, encrypted on the server. */
export function AIProviders() {
  const { toast, refreshMeta } = useStore();
  const [catalog, setCatalog] = useState<AIProviderInfo[]>([]);
  const [conns, setConns] = useState<AIConnection[] | null>(null);
  const [sys, setSys] = useState<SystemInfo | null>(null);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [busy, setBusy] = useState("");
  const [confirmDel, setConfirmDel] = useState("");

  const load = async () => {
    const [c, s] = await Promise.all([api.aiConnections(), api.system()]);
    setConns(c);
    setSys(s);
  };
  useEffect(() => {
    api.aiProviders().then(setCatalog).catch(() => undefined);
    load().catch((e: Error) => toast(e.message, "error"));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const info = (id: string) => catalog.find((p) => p.id === id);
  const active = conns?.find((c) => c.active);

  const pick = (p: AIProviderInfo) =>
    setDraft({ provider: p.id, label: p.label, apiKey: "", baseUrl: "", model: p.suggestions[0] ?? "", active: !active });
  const edit = (c: AIConnection) =>
    setDraft({ id: c.id, provider: c.provider, label: c.label, apiKey: "", baseUrl: c.baseUrl, model: c.model, active: c.active, hasKey: c.hasKey, keyHint: c.keyHint });

  const save = async () => {
    if (!draft) return;
    setBusy("save");
    try {
      const { id, hasKey: _h, keyHint: _k, ...body } = draft;
      const c = await api.saveAIConnection(body, id);
      setDraft(null);
      await load();
      void refreshMeta();
      toast(id ? "Provider aggiornato" : `${c.providerLabel} collegato`);
      void test(c.id, true);
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy("");
    }
  };

  const test = async (id: string, quiet = false) => {
    setBusy("test:" + id);
    try {
      const r = await api.testAIConnection(id);
      setConns((cs) => cs?.map((c) => (c.id === id ? r.connection : c)) ?? null);
      if (!quiet || !r.ok) toast(r.ok ? `Connessione riuscita in ${(r.latencyMs / 1000).toFixed(1)} s` : `Prova non riuscita: ${r.message}`, r.ok ? "ok" : "error");
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy("");
    }
  };

  const activate = async (id: string) => {
    setBusy("use:" + id);
    try {
      setConns(await api.activateAI(id));
      setSys(await api.system());
      void refreshMeta();
      toast(id ? "Provider in uso per l'assistente" : "L'assistente usa le regole locali");
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy("");
    }
  };

  const remove = async (id: string) => {
    setBusy("del:" + id);
    try {
      await api.deleteAIConnection(id);
      setConfirmDel("");
      await load();
      void refreshMeta();
      toast("Provider scollegato e chiave eliminata");
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy("");
    }
  };

  const p = draft ? info(draft.provider) : undefined;

  return (
    <Card className="animate-rise p-6" style={stagger(1, 70)}>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-base font-bold">Provider e chiavi API</h2>
          <p className="mt-0.5 text-sm text-slate-500">Collega i provider con le chiavi della tua organizzazione e scegli quello che usa l'assistente.</p>
        </div>
        <div className={`rounded-xl px-3 py-2 text-xs font-semibold ${sys?.aiEnabled ? "bg-volt-50 text-volt-700 ring-1 ring-volt-100" : "bg-canvas text-slate-600"}`}>
          {sys == null
            ? "…"
            : sys.aiSource === "tenant"
              ? `In uso: ${active?.label ?? sys.aiProvider} · ${sys.aiModel}`
              : sys.aiSource === "installation"
                ? `In uso: predefinito dell'installazione · ${sys.aiModel}`
                : "In uso: regole locali, nessun modello"}
        </div>
      </div>

      {sys && !sys.secretsReady && (
        <p className="mt-4 rounded-xl bg-amber-50 p-3 text-sm text-amber-900 ring-1 ring-amber-200">
          Il server non ha una chiave di cifratura (ITSM_ENCRYPTION_KEY): si possono collegare solo provider senza chiave API.
        </p>
      )}

      {/* Connected providers */}
      <div className="mt-5 space-y-2">
        {conns === null && <div className="ai-shimmer h-16 rounded-xl" />}
        {conns?.length === 0 && !draft && (
          <p className="rounded-xl bg-canvas p-4 text-sm text-slate-600">Nessun provider collegato: l'assistente usa regole locali. Scegline uno qui sotto.</p>
        )}
        {conns?.map((c) => (
          <div key={c.id} className={`flex flex-col gap-3 rounded-xl p-3 ring-1 sm:flex-row sm:items-center ${c.active ? "bg-volt-50/50 ring-volt-100" : "ring-line"}`}>
            <div className="flex min-w-0 flex-1 items-center gap-3">
              <ProviderMark p={info(c.provider)} />
              <div className="min-w-0">
                <p className="flex flex-wrap items-center gap-2 font-semibold">
                  <span className="truncate">{c.label}</span>
                  {c.active && <span className="rounded-full bg-gradient-to-r from-volt-500 to-[#7a5af8] px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide text-white">In uso</span>}
                </p>
                <p className="truncate text-xs text-slate-500">
                  {c.providerLabel} · {c.model}
                  {c.hasKey && (
                    <>
                      {" "}
                      · <KeyRound size={11} className="inline" /> {c.keyHint}
                    </>
                  )}
                  {c.baseUrl && <> · {c.baseUrl}</>}
                </p>
                {c.lastTestAt && (
                  <p className={`mt-0.5 inline-flex items-center gap-1 text-xs font-medium ${c.lastTestOk ? "text-ok" : "text-breach"}`}>
                    {c.lastTestOk ? <CheckCircle2 size={12} /> : <XCircle size={12} />}
                    {c.lastTestOk ? "Funziona" : c.lastTestMsg} · {formatDate(c.lastTestAt)}
                  </p>
                )}
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              {confirmDel === c.id ? (
                <>
                  <span className="text-xs font-semibold text-breach">Eliminare anche la chiave?</span>
                  <Button variant="secondary" onClick={() => setConfirmDel("")}>
                    Annulla
                  </Button>
                  <Button onClick={() => remove(c.id)} disabled={busy !== ""}>
                    Elimina
                  </Button>
                </>
              ) : (
                <>
                  <Button variant="secondary" onClick={() => test(c.id)} disabled={busy !== ""}>
                    <Zap size={14} /> {busy === "test:" + c.id ? "Prova…" : "Prova"}
                  </Button>
                  {c.active ? (
                    <Button variant="ghost" onClick={() => activate("")} disabled={busy !== ""}>
                      Non usare
                    </Button>
                  ) : (
                    <Button variant="ai" onClick={() => activate(c.id)} disabled={busy !== ""}>
                      <Plug size={14} /> Usa
                    </Button>
                  )}
                  <Button variant="ghost" onClick={() => edit(c)} aria-label={`Modifica ${c.label}`}>
                    <Pencil size={14} />
                  </Button>
                  <Button variant="ghost" onClick={() => setConfirmDel(c.id)} aria-label={`Elimina ${c.label}`}>
                    <Trash2 size={14} />
                  </Button>
                </>
              )}
            </div>
          </div>
        ))}
      </div>

      {/* Form */}
      {draft && p && (
        <div className="mt-5 animate-pop rounded-2xl bg-canvas p-5 ring-1 ring-line">
          <div className="flex items-start gap-3">
            <ProviderMark p={p} size={42} />
            <div className="min-w-0 flex-1">
              <p className="font-bold">{draft.id ? `Modifica ${draft.label}` : `Collega ${p.label}`}</p>
              <p className="text-sm text-slate-600">
                {p.blurb} {p.cost}
              </p>
            </div>
            <button className="rounded-lg p-1 text-slate-400 hover:text-ink-900" onClick={() => setDraft(null)} aria-label="Chiudi">
              <X size={18} />
            </button>
          </div>
          <div className="mt-4 grid gap-5 lg:grid-cols-[1fr_280px]">
            <div className="grid gap-3 sm:grid-cols-2">
              <label className="text-sm font-semibold">
                Nome
                <input className={`${inputClass} mt-1.5`} value={draft.label} maxLength={80} onChange={(e) => setDraft({ ...draft, label: e.target.value })} />
              </label>
              <label className="text-sm font-semibold">
                Modello
                <input
                  className={`${inputClass} mt-1.5`}
                  list={`models-${p.id}`}
                  value={draft.model}
                  onChange={(e) => setDraft({ ...draft, model: e.target.value })}
                  placeholder={p.suggestions[0]}
                />
                <datalist id={`models-${p.id}`}>
                  {p.suggestions.map((m) => (
                    <option key={m} value={m} />
                  ))}
                </datalist>
              </label>
              {(p.requiresKey || p.selfHosted) && (
                <label className="text-sm font-semibold sm:col-span-2">
                  Chiave API {!p.requiresKey && <span className="font-normal text-slate-500">(se il server la richiede)</span>}
                  <input
                    className={`${inputClass} mt-1.5 font-mono`}
                    type="password"
                    autoComplete="off"
                    spellCheck={false}
                    value={draft.apiKey}
                    onChange={(e) => setDraft({ ...draft, apiKey: e.target.value })}
                    placeholder={draft.hasKey ? `Salvata (${draft.keyHint}): lascia vuoto per non cambiarla` : p.keyPrefix ? `${p.keyPrefix}…` : "Incolla la chiave"}
                    aria-label="Chiave API"
                  />
                  <span className="mt-1 flex items-center gap-1 text-xs font-normal text-slate-500">
                    <ShieldCheck size={12} className="text-ok" /> Cifrata sul server e mai più mostrata: resta visibile solo la parte finale.
                  </span>
                </label>
              )}
              {p.requiresBaseUrl && (
                <label className="text-sm font-semibold sm:col-span-2">
                  Indirizzo del server
                  <input
                    className={`${inputClass} mt-1.5`}
                    value={draft.baseUrl}
                    onChange={(e) => setDraft({ ...draft, baseUrl: e.target.value })}
                    placeholder={p.id === "ollama" ? "https://ollama.esempio.it" : "https://llm.esempio.it/v1"}
                  />
                </label>
              )}
              <label className="flex cursor-pointer items-center gap-2 text-sm font-semibold sm:col-span-2">
                <input type="checkbox" checked={draft.active} onChange={(e) => setDraft({ ...draft, active: e.target.checked })} className="h-4 w-4 accent-volt-500" />
                Usa questo provider per l'assistente
              </label>
              <div className="flex gap-2 sm:col-span-2">
                <Button onClick={save} disabled={busy !== "" || !draft.model.trim()}>
                  {busy === "save" ? "Salvataggio…" : draft.id ? "Salva" : "Collega e prova"}
                </Button>
                <Button variant="secondary" onClick={() => setDraft(null)}>
                  Annulla
                </Button>
              </div>
            </div>
            <div className="rounded-xl bg-white p-4 ring-1 ring-line">
              <p className="text-xs font-bold uppercase tracking-wider text-slate-400">{p.selfHosted ? "Come prepararlo" : "Come ottenere la chiave"}</p>
              <ol className="mt-2 space-y-2 text-sm">
                {p.steps.map((s, i) => (
                  <li key={s} className="flex gap-2">
                    <span className="grid h-5 w-5 shrink-0 place-items-center rounded-full bg-canvas text-[11px] font-bold">{i + 1}</span>
                    <span>{s}</span>
                  </li>
                ))}
              </ol>
              <a href={p.keyUrl} target="_blank" rel="noreferrer noopener" className="mt-3 inline-flex items-center gap-1 text-sm font-semibold text-volt-600 hover:underline">
                Apri {p.site} <ExternalLink size={13} />
              </a>
            </div>
          </div>
        </div>
      )}

      {/* Catalog */}
      {!draft && (
        <>
          <p className="mt-6 flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-400">
            <Plus size={13} /> Collega un provider
          </p>
          <div className="mt-2 grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
            {catalog.map((c) => (
              <button
                key={c.id}
                onClick={() => pick(c)}
                className="group flex items-start gap-3 rounded-xl p-3 text-left ring-1 ring-line transition hover:-translate-y-0.5 hover:bg-canvas hover:shadow-md"
              >
                <ProviderMark p={c} />
                <span className="min-w-0">
                  <span className="flex flex-wrap items-center gap-1.5 text-sm font-bold">
                    {c.label}
                    <span className="rounded-full bg-canvas px-1.5 py-0.5 text-[10px] font-semibold text-slate-500 group-hover:bg-white">{c.tag}</span>
                  </span>
                  <span className="line-clamp-2 text-xs text-slate-500">{c.blurb}</span>
                </span>
              </button>
            ))}
          </div>
        </>
      )}
      <p className="mt-5 inline-flex items-center gap-1.5 text-xs text-slate-500">
        <ShieldCheck size={14} className="text-ok" /> Ogni suggerimento è registrato con provider, modello, versione del prompt e decisione dell'agente.
      </p>
    </Card>
  );
}
