import { Fragment, useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { ArrowLeft, BookOpen, Eye, Globe2, History, Lock, Pencil, Plus, ThumbsDown, ThumbsUp, Trash2 } from "lucide-react";
import { api, kb, type Article, type ArticleDetail, type ArticleInput, type ArticlePage, type ArticleStatus } from "./api";
import { day, hashParams } from "./catalog";
import { go } from "./nav";
import { Chips, Labeled, Loading, PageHeader, Pager, SearchBox, SectionTitle, TicketRefs, selectClass } from "./records";
import { useStore } from "./store";
import { Button, Card, Pill, formatDate, inputClass, stagger, timeAgo } from "./ui";

const PAGE = 20;

export function Knowledge({ sub }: { sub: string }) {
  const [id, action] = sub.split("?")[0]!.split("/");
  if (!id) return <ArticleList />;
  if (id === "nuovo") return <ArticleForm />;
  if (action === "modifica") return <ArticleForm id={id} />;
  return <ArticleView id={id} />;
}

const statusLabel: Record<ArticleStatus, string> = { draft: "Bozza", published: "Pubblicato", archived: "Archiviato" };
export function ArticleStatusPill({ s }: { s: ArticleStatus }) {
  const tone = s === "published" ? "bg-emerald-50 text-emerald-700 ring-emerald-100" : s === "draft" ? "bg-amber-50 text-amber-700 ring-amber-200" : "bg-slate-100 text-slate-500 ring-slate-200";
  return <Pill className={tone}>{statusLabel[s]}</Pill>;
}
export function AudiencePill({ a }: { a: Article["audience"] }) {
  return a === "public" ? (
    <Pill className="bg-volt-50 text-volt-700 ring-volt-100">
      <Globe2 size={11} /> Pubblico
    </Pill>
  ) : (
    <Pill className="bg-slate-100 text-slate-600 ring-slate-200">
      <Lock size={11} /> Interno
    </Pill>
  );
}

const useful = (a: Pick<Article, "helpful" | "notHelpful">) => (a.helpful + a.notHelpful ? Math.round((a.helpful / (a.helpful + a.notHelpful)) * 100) : null);

type Tab = "published" | "draft" | "archived" | "review" | "";

function ArticleList() {
  const { session, categories } = useStore();
  const staff = session?.user.role !== "requester";
  const [typed, setTyped] = useState(hashParams().get("q") ?? "");
  const [q, setQ] = useState(typed);
  const [tab, setTab] = useState<Tab>(staff ? "published" : "");
  const [category, setCategory] = useState("");
  const [offset, setOffset] = useState(0);
  const [page, setPage] = useState<ArticlePage | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const seq = useRef(0);

  useEffect(() => {
    const t = window.setTimeout(() => (setQ(typed), setOffset(0)), 250);
    return () => window.clearTimeout(t);
  }, [typed]);

  useEffect(() => {
    const n = ++seq.current;
    setLoading(true);
    kb.list({ q: q.trim(), status: tab === "review" ? "" : tab, review: tab === "review", category, limit: PAGE, offset })
      .then((p) => n === seq.current && (setPage(p), setError("")))
      .catch((e: Error) => n === seq.current && setError(e.message))
      .finally(() => n === seq.current && setLoading(false));
  }, [q, tab, category, offset]);

  const c = page?.counts;
  return (
    <div className="space-y-5">
      <PageHeader title="Knowledge base" subtitle={staff ? "Soluzioni ed errori noti, suggeriti sui ticket e ai richiedenti" : "Guide e soluzioni pronte del service desk"}>
        <SearchBox value={typed} onChange={setTyped} placeholder="Cerca una soluzione…" label="Cerca nella knowledge base" />
        <select value={category} onChange={(e) => (setCategory(e.target.value), setOffset(0))} aria-label="Categoria" className={selectClass}>
          <option value="">Tutte le categorie</option>
          {categories.map((x) => (
            <option key={x.id}>{x.name}</option>
          ))}
        </select>
        {staff && (
          <Button onClick={() => go("/kb/nuovo")}>
            <Plus size={16} /> Nuovo articolo
          </Button>
        )}
      </PageHeader>
      {staff && (
        <Chips
          items={[
            { id: "published" as Tab, label: "Pubblicati", count: c?.published },
            { id: "draft" as Tab, label: "Bozze", count: c?.draft },
            { id: "review" as Tab, label: "Da rivedere", count: c?.review },
            { id: "archived" as Tab, label: "Archiviati", count: c?.archived },
            { id: "" as Tab, label: "Tutti" },
          ]}
          value={tab}
          onChange={(v) => (setTab(v), setOffset(0))}
        />
      )}
      <Card className="overflow-hidden">
        {page === null && !error ? (
          <Loading />
        ) : error ? (
          <p className="p-10 text-center text-sm text-breach">{error}</p>
        ) : page!.items.length === 0 ? (
          <div className="p-10 text-center text-sm text-slate-500">
            <BookOpen className="mx-auto mb-2 text-slate-300" size={32} />
            {q ? `Nessun articolo per “${q}”.` : staff ? "Nessun articolo in questa vista." : "Non ci sono ancora guide pubblicate."}
          </div>
        ) : (
          <ul className={`divide-y divide-line/70 transition-opacity ${loading ? "opacity-60" : ""}`}>
            {page!.items.map((a, i) => (
              <li key={a.id} className="animate-rise" style={stagger(Math.min(i, 12), 30)}>
                <a href={`#/kb/${a.id}`} className="group flex flex-col gap-2 px-4 py-3.5 transition hover:bg-canvas/70 md:flex-row md:items-center md:gap-4 md:px-5">
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2 text-[11px] text-slate-500">
                      <span className="tabular font-semibold text-slate-600">{a.key}</span>
                      {staff && <ArticleStatusPill s={a.status} />}
                      {staff && <AudiencePill a={a.audience} />}
                      {a.category && <span className="font-semibold">{a.category}</span>}
                      <span>· aggiornato {timeAgo(a.updatedAt)}</span>
                    </div>
                    <p className="mt-1 truncate text-[15px] font-semibold group-hover:text-volt-600">{a.title}</p>
                    {a.summary && <p className="line-clamp-1 text-xs text-slate-500">{a.summary}</p>}
                  </div>
                  <div className="flex items-center gap-3 text-[11px] font-semibold text-slate-500">
                    <span className="inline-flex items-center gap-1">
                      <Eye size={13} /> {a.views}
                    </span>
                    {useful(a) !== null && (
                      <span className="inline-flex items-center gap-1 text-emerald-700">
                        <ThumbsUp size={13} /> {useful(a)}%
                      </span>
                    )}
                    {staff && a.tickets > 0 && <span>{a.tickets} ticket</span>}
                  </div>
                </a>
              </li>
            ))}
          </ul>
        )}
        <Pager offset={offset} size={PAGE} total={page?.total ?? 0} loading={loading} onPage={setOffset} />
      </Card>
    </div>
  );
}

/** Renders article text: blank lines split blocks, "1." and "·"/"-" lines become lists, a short first line before a list is a heading. */
export function ArticleBody({ text }: { text: string }) {
  const blocks = text.split(/\n\s*\n/).map((b) => b.split("\n").filter((l) => l.trim()));
  const out: ReactNode[] = [];
  blocks.forEach((lines, bi) => {
    if (lines.length === 0) return;
    const isOl = (l: string) => /^\s*\d+[.)]\s+/.test(l);
    const isUl = (l: string) => /^\s*[·•\-*]\s+/.test(l);
    let start = 0;
    if (lines.length > 1 && lines[0]!.length <= 60 && !/[.:;!?]$/.test(lines[0]!.trim()) && (isOl(lines[1]!) || isUl(lines[1]!))) {
      out.push(<h3 key={`h${bi}`} className="mt-5 text-base font-bold">{lines[0]}</h3>);
      start = 1;
    }
    const rest = lines.slice(start);
    if (rest.every(isOl)) {
      out.push(
        <ol key={`o${bi}`} className="mt-2 list-decimal space-y-1.5 pl-6">
          {rest.map((l, i) => <li key={i}>{l.replace(/^\s*\d+[.)]\s+/, "")}</li>)}
        </ol>,
      );
    } else if (rest.every(isUl)) {
      out.push(
        <ul key={`u${bi}`} className="mt-2 list-disc space-y-1.5 pl-6">
          {rest.map((l, i) => <li key={i}>{l.replace(/^\s*[·•\-*]\s+/, "")}</li>)}
        </ul>,
      );
    } else {
      out.push(
        <p key={`p${bi}`} className="mt-3">
          {rest.map((l, i) => (
            <Fragment key={i}>
              {i > 0 && <br />}
              {l}
            </Fragment>
          ))}
        </p>,
      );
    }
  });
  return <div className="text-[15px] leading-7 text-slate-800">{out}</div>;
}

function ArticleView({ id }: { id: string }) {
  const { session, toast } = useStore();
  const staff = session?.user.role !== "requester";
  const [a, setA] = useState<ArticleDetail | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    kb.get(id).then(setA).catch((e: Error) => setError(e.message));
  }, [id]);
  if (error) return <p className="rounded-xl bg-rose-50 p-4 text-sm text-rose-800">{error}</p>;
  if (!a) return <div className="ai-shimmer h-96 rounded-3xl" />;

  const vote = async (helpful: boolean) => {
    try {
      const v = await kb.vote(a.id, helpful);
      setA({ ...a, helpful: v.helpful, notHelpful: v.notHelpful, myVote: helpful ? "helpful" : "not_helpful" });
      toast(helpful ? "Grazie, felici che ti sia stato utile" : "Grazie, lo miglioreremo");
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };
  const save = async (patch: Partial<ArticleInput>, msg: string) => {
    try {
      setA(await kb.save({ title: a.title, summary: a.summary, body: a.body, category: a.category, tags: a.tags, status: a.status, audience: a.audience, reviewAt: a.reviewAt, ...patch }, a.id));
      toast(msg);
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };
  const remove = async () => {
    if (!window.confirm(`Eliminare ${a.key} e le sue versioni? Per toglierlo dalla ricerca basta archiviarlo.`)) return;
    try {
      await kb.remove(a.id);
      toast(`${a.key} eliminato`);
      go("/kb");
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };
  const pct = useful(a);

  return (
    <div className="space-y-5">
      <button onClick={() => go("/kb")} className="inline-flex items-center gap-1.5 text-sm font-semibold text-slate-500 hover:text-ink-900">
        <ArrowLeft size={16} /> Knowledge base
      </button>
      <div className="grid gap-5 lg:grid-cols-[1fr_20rem]">
        <Card className="p-6 sm:p-8">
          <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
            <span className="tabular font-bold text-slate-600">{a.key}</span>
            {staff && <ArticleStatusPill s={a.status} />}
            {staff && <AudiencePill a={a.audience} />}
            {a.category && <span className="font-semibold">{a.category}</span>}
          </div>
          <h1 className="mt-2 text-2xl font-extrabold tracking-tight [text-wrap:balance]">{a.title}</h1>
          {a.summary && <p className="mt-3 rounded-xl bg-volt-50/60 p-4 text-[15px] font-medium text-ink-900">{a.summary}</p>}
          <ArticleBody text={a.body} />
          {a.tags.length > 0 && (
            <div className="mt-6 flex flex-wrap gap-1.5">
              {a.tags.map((t) => (
                <a key={t} href={`#/kb?q=${encodeURIComponent(t)}`} className="rounded-full bg-canvas px-2.5 py-0.5 text-xs font-semibold text-slate-600 hover:text-volt-600">
                  #{t}
                </a>
              ))}
            </div>
          )}
          {a.status === "published" && (
            <div className="mt-8 flex flex-wrap items-center gap-3 rounded-2xl bg-canvas p-4">
              <p className="text-sm font-semibold">Questo articolo ti è stato utile?</p>
              <div className="flex gap-2">
                <Button variant={a.myVote === "helpful" ? "primary" : "secondary"} onClick={() => void vote(true)} aria-pressed={a.myVote === "helpful"}>
                  <ThumbsUp size={15} /> Sì
                </Button>
                <Button variant={a.myVote === "not_helpful" ? "primary" : "secondary"} onClick={() => void vote(false)} aria-pressed={a.myVote === "not_helpful"}>
                  <ThumbsDown size={15} /> No
                </Button>
              </div>
              {!staff && (
                <a href="#/nuovo" className="ml-auto text-sm font-semibold text-volt-600 hover:underline">
                  Non hai risolto? Apri un ticket
                </a>
              )}
            </div>
          )}
        </Card>
        <aside className="space-y-5">
          <Card className="space-y-3 p-5">
            <SectionTitle>Articolo</SectionTitle>
            <dl className="space-y-2 text-sm">
              <div className="flex justify-between gap-2">
                <dt className="text-slate-500">Visualizzazioni</dt>
                <dd className="tabular font-semibold">{a.views}</dd>
              </div>
              <div className="flex justify-between gap-2">
                <dt className="text-slate-500">Utile per</dt>
                <dd className="tabular font-semibold">{pct === null ? "nessun voto" : `${pct}% (${a.helpful + a.notHelpful} voti)`}</dd>
              </div>
              <div className="flex justify-between gap-2">
                <dt className="text-slate-500">Aggiornato</dt>
                <dd className="font-semibold">{formatDate(a.updatedAt)}</dd>
              </div>
              {staff && (
                <>
                  <div className="flex justify-between gap-2">
                    <dt className="text-slate-500">Autore</dt>
                    <dd className="font-semibold">{a.author}</dd>
                  </div>
                  <div className="flex justify-between gap-2">
                    <dt className="text-slate-500">Versione</dt>
                    <dd className="font-semibold">{a.version}</dd>
                  </div>
                  {a.reviewAt && (
                    <div className="flex justify-between gap-2">
                      <dt className="text-slate-500">Da rivedere il</dt>
                      <dd className={`font-semibold ${a.reviewAt <= new Date().toISOString().slice(0, 10) ? "text-breach" : ""}`}>{day(a.reviewAt)}</dd>
                    </div>
                  )}
                </>
              )}
            </dl>
            {staff && (
              <div className="flex flex-wrap gap-2 pt-1">
                <Button variant="secondary" onClick={() => go(`/kb/${a.id}/modifica`)}>
                  <Pencil size={15} /> Modifica
                </Button>
                {a.status === "draft" && <Button onClick={() => void save({ status: "published" }, `${a.key} pubblicato`)}>Pubblica</Button>}
                {a.status === "published" && (
                  <Button variant="ghost" onClick={() => void save({ status: "archived" }, `${a.key} archiviato`)}>
                    Archivia
                  </Button>
                )}
                {a.status === "archived" && <Button variant="secondary" onClick={() => void save({ status: "published" }, `${a.key} di nuovo pubblicato`)}>Ripubblica</Button>}
                {session?.user.role === "admin" && (
                  <Button variant="ghost" onClick={() => void remove()} aria-label="Elimina articolo">
                    <Trash2 size={15} />
                  </Button>
                )}
              </div>
            )}
          </Card>
          {staff && (
            <Card className="p-5">
              <SectionTitle>Ticket risolti con questo articolo</SectionTitle>
              <TicketRefs items={a.linkedTickets} empty="Nessun ticket collegato." />
            </Card>
          )}
          {staff && a.versions.length > 0 && (
            <Card className="p-5">
              <SectionTitle right={<History size={14} className="text-slate-400" />}>Versioni</SectionTitle>
              <ol className="mt-3 space-y-2 text-sm">
                {a.versions.map((v) => (
                  <li key={v.version} className="flex items-baseline gap-2">
                    <span className="tabular w-8 shrink-0 text-xs font-bold text-slate-500">v{v.version}</span>
                    <span className="min-w-0">
                      <span className="block truncate font-medium">{v.title}</span>
                      <span className="text-[11px] text-slate-500">
                        {v.author} · {formatDate(v.at)}
                      </span>
                    </span>
                  </li>
                ))}
              </ol>
            </Card>
          )}
        </aside>
      </div>
    </div>
  );
}

const emptyArticle: ArticleInput = { title: "", summary: "", body: "", category: "", tags: [], status: "draft", audience: "internal", reviewAt: "" };

function ArticleForm({ id }: { id?: string }) {
  const { categories, toast } = useStore();
  const [f, setF] = useState<ArticleInput | null>(id ? null : emptyArticle);
  const [tags, setTags] = useState("");
  const [from, setFrom] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (id) {
      kb.get(id)
        .then((a) => {
          setF({ title: a.title, summary: a.summary, body: a.body, category: a.category, tags: a.tags, status: a.status, audience: a.audience, reviewAt: a.reviewAt });
          setTags(a.tags.join(", "));
        })
        .catch((e: Error) => toast(e.message, "error"));
      return;
    }
    // Written from a ticket: start from what the ticket says about the fault and its fix.
    const ticketId = hashParams().get("ticket");
    if (!ticketId) return;
    api
      .get(ticketId)
      .then((t) => {
        const fl = t.fields;
        const parts = [
          fl.symptoms && `Sintomo\n${fl.symptoms}`,
          fl.rootCause && `Causa\n${fl.rootCause}`,
          fl.workaround && `Soluzione temporanea\n${fl.workaround}`,
          (fl.resolution || fl.fulfillmentNotes) && `Soluzione\n${fl.resolution || fl.fulfillmentNotes}`,
        ].filter(Boolean);
        setF({
          ...emptyArticle,
          title: t.title,
          summary: fl.resolution || fl.workaround || "",
          body: parts.length ? parts.join("\n\n") : t.description,
          category: t.category,
          audience: t.type === "problem" ? "internal" : "public",
          ticketId: t.id,
        });
        setFrom(t.key);
      })
      .catch((e: Error) => toast(e.message, "error"));
  }, [id, toast]);

  if (!f) return <div className="ai-shimmer h-96 rounded-3xl" />;
  const set = <K extends keyof ArticleInput>(k: K, v: ArticleInput[K]) => setF({ ...f, [k]: v });

  const submit = async (status: ArticleStatus) => {
    setBusy(true);
    try {
      const saved = await kb.save({ ...f, status, tags: tags.split(",").map((t) => t.trim()).filter(Boolean) }, id);
      toast(status === "published" ? `${saved.key} pubblicato` : `${saved.key} salvato`);
      go(`/kb/${saved.id}`);
    } catch (err) {
      toast((err as Error).message, "error");
      setBusy(false);
    }
  };

  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        void submit(f.status === "archived" ? "archived" : "published");
      }}
      className="mx-auto max-w-3xl space-y-5"
    >
      <div>
        <h1 className="text-2xl font-extrabold tracking-tight">{id ? "Modifica articolo" : "Nuovo articolo"}</h1>
        <p className="text-sm text-slate-500">
          {from ? `Scritto a partire da ${from}: l'articolo resterà collegato al ticket.` : "Una soluzione chiara oggi evita il prossimo ticket. Ogni modifica del testo salva una nuova versione."}
        </p>
      </div>
      <Card className="space-y-4 p-6">
        <Labeled label="Titolo" hint="Scrivilo come lo cercherebbe chi ha il problema">
          <input required maxLength={200} className={inputClass} value={f.title} onChange={(e) => set("title", e.target.value)} />
        </Labeled>
        <Labeled label="In breve" hint="Una o due frasi: compaiono nei suggerimenti e nei risultati di ricerca">
          <textarea rows={2} maxLength={600} className={inputClass} value={f.summary} onChange={(e) => set("summary", e.target.value)} />
        </Labeled>
        <Labeled label="Testo" hint="Righe che iniziano con 1. 2. 3. diventano passaggi numerati, con · o - un elenco puntato">
          <textarea rows={14} maxLength={100000} className={`${inputClass} font-[inherit] leading-6`} value={f.body} onChange={(e) => set("body", e.target.value)} />
        </Labeled>
      </Card>
      <Card className="grid gap-4 p-6 sm:grid-cols-2">
        <Labeled label="Categoria">
          <select className={inputClass} value={f.category} onChange={(e) => set("category", e.target.value)}>
            <option value="">Nessuna</option>
            {categories.map((c) => (
              <option key={c.id}>{c.name}</option>
            ))}
          </select>
        </Labeled>
        <Labeled label="Visibilità">
          <select className={inputClass} value={f.audience} onChange={(e) => set("audience", e.target.value as ArticleInput["audience"])}>
            <option value="internal">Interno · solo service desk</option>
            <option value="public">Pubblico · anche i richiedenti</option>
          </select>
        </Labeled>
        <Labeled label="Etichette" hint="Separate da virgole, es. vpn, password">
          <input className={inputClass} value={tags} onChange={(e) => setTags(e.target.value)} />
        </Labeled>
        <Labeled label="Da rivedere il" hint="L'articolo comparirà tra quelli da rivedere">
          <input type="date" className={inputClass} value={f.reviewAt} onChange={(e) => set("reviewAt", e.target.value)} />
        </Labeled>
      </Card>
      {f.body && (
        <Card className="p-6">
          <SectionTitle>Anteprima</SectionTitle>
          <ArticleBody text={f.body} />
        </Card>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="secondary" onClick={() => go(id ? `/kb/${id}` : "/kb")}>
          Annulla
        </Button>
        {f.status !== "published" && (
          <Button type="button" variant="secondary" disabled={busy} onClick={() => void submit(f.status === "archived" ? "archived" : "draft")}>
            Salva {f.status === "archived" ? "" : "bozza"}
          </Button>
        )}
        <Button type="submit" disabled={busy}>
          {busy ? "Salvataggio…" : f.status === "published" ? "Salva e pubblica" : "Pubblica"}
        </Button>
      </div>
    </form>
  );
}
