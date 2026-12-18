import { useEffect, useRef, useState, type FormEvent } from "react";
import { ArrowLeft, ArrowRight, Boxes, Pencil, Plus, Trash2, X, Zap } from "lucide-react";
import { cmdb, type CI, type CIDetail, type CIInput, type CIPage, type CIRef, type CIType, type RelationKind } from "./api";
import { AssetStatusPill, CIStatusPill, CritPill, WarrantyPill, assetCategory, ciStatusLabel, ciType, ciTypes, critLabel, envLabel, relationLabel } from "./catalog";
import { go } from "./nav";
import { Chips, Fact, Labeled, Loading, PageHeader, Pager, SearchBox, SectionTitle, TicketRefs, selectClass } from "./records";
import { useStore } from "./store";
import { Button, Card, formatDate, inputClass, stagger } from "./ui";

const PAGE = 25;

export function Cmdb({ sub }: { sub: string }) {
  const [id, action] = sub.split("?")[0]!.split("/");
  if (!id) return <CIList />;
  if (id === "nuovo") return <CIForm />;
  if (action === "modifica") return <CIForm id={id} />;
  return <CIView id={id} />;
}

export function CIIcon({ type, size = 18 }: { type: CIType; size?: number }) {
  const t = ciType(type);
  const Icon = t.icon;
  return (
    <span className="grid shrink-0 place-items-center rounded-xl text-white" style={{ background: t.color, width: size + 16, height: size + 16 }} aria-hidden>
      <Icon size={size} />
    </span>
  );
}

function CIList() {
  const [q, setQ] = useState("");
  const [typed, setTyped] = useState("");
  const [type, setType] = useState<CIType | "">("");
  const [status, setStatus] = useState("");
  const [offset, setOffset] = useState(0);
  const [page, setPage] = useState<CIPage | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const seq = useRef(0);

  useEffect(() => {
    const t = window.setTimeout(() => {
      setQ(typed);
      setOffset(0);
    }, 250);
    return () => window.clearTimeout(t);
  }, [typed]);

  useEffect(() => {
    const n = ++seq.current;
    setLoading(true);
    cmdb
      .list({ q: q.trim(), type, status, limit: PAGE, offset })
      .then((p) => n === seq.current && (setPage(p), setError("")))
      .catch((e: Error) => n === seq.current && setError(e.message))
      .finally(() => n === seq.current && setLoading(false));
  }, [q, type, status, offset]);

  const all = Object.values(page?.byType ?? {}).reduce((a, b) => a + (b ?? 0), 0);
  return (
    <div className="space-y-5">
      <PageHeader title="CMDB" subtitle="Configuration item, relazioni e impatto dei guasti sui servizi">
        <SearchBox value={typed} onChange={setTyped} placeholder="Nome, IP, owner, sede…" label="Cerca nella CMDB" />
        <select value={status} onChange={(e) => (setStatus(e.target.value), setOffset(0))} aria-label="Stato" className={selectClass}>
          <option value="">Tutti gli stati</option>
          {Object.entries(ciStatusLabel).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </select>
        <Button onClick={() => go("/cmdb/nuovo")}>
          <Plus size={16} /> Nuovo CI
        </Button>
      </PageHeader>
      <Chips
        items={[{ id: "" as CIType | "", label: "Tutti", count: all }, ...ciTypes.filter((t) => page?.byType[t.id] || t.id === type).map((t) => ({ id: t.id, label: t.label, count: page?.byType[t.id] ?? 0 }))]}
        value={type}
        onChange={(v) => (setType(v), setOffset(0))}
      />
      <Card className="overflow-hidden">
        {page === null && !error ? (
          <Loading />
        ) : error ? (
          <p className="p-10 text-center text-sm text-breach">{error}</p>
        ) : page!.items.length === 0 ? (
          <div className="p-10 text-center text-sm text-slate-500">
            <Boxes className="mx-auto mb-2 text-slate-300" size={32} />
            {q || type || status ? "Nessun configuration item con questi filtri." : "La CMDB è vuota: registra il primo servizio o server."}
          </div>
        ) : (
          <ul className={`divide-y divide-line/70 transition-opacity ${loading ? "opacity-60" : ""}`}>
            {page!.items.map((c, i) => (
              <li key={c.id} className="animate-rise" style={stagger(Math.min(i, 12), 30)}>
                <a href={`#/cmdb/${c.id}`} className="group flex flex-col gap-2 px-4 py-3 transition hover:bg-canvas/70 md:flex-row md:items-center md:gap-4 md:px-5">
                  <div className="flex min-w-0 flex-1 items-center gap-3">
                    <CIIcon type={c.type} size={16} />
                    <div className="min-w-0">
                      <p className="truncate text-[15px] font-semibold group-hover:text-volt-600">{c.name}</p>
                      <p className="truncate text-xs text-slate-500">
                        {ciType(c.type).label} · {envLabel[c.environment]}
                        {c.supportGroup && ` · ${c.supportGroup}`}
                        {c.location && ` · ${c.location}`}
                      </p>
                    </div>
                  </div>
                  <div className="flex flex-wrap items-center gap-2 md:justify-end">
                    {c.openTickets > 0 && <span className="rounded-full bg-flare-50 px-2 py-0.5 text-[11px] font-bold text-flare-700 ring-1 ring-flare-100">{c.openTickets} ticket aperti</span>}
                    <span className="text-[11px] text-slate-500">{c.relations} relazioni</span>
                    <CritPill c={c.criticality} />
                    <CIStatusPill s={c.status} />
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

/** Looks up a configuration item by name as one types. */
export function CIPicker({ onPick, exclude = [], placeholder = "Cerca un configuration item…", label = "Configuration item" }: { onPick: (c: CI) => void; exclude?: string[]; placeholder?: string; label?: string }) {
  const [q, setQ] = useState("");
  const [items, setItems] = useState<CI[]>([]);
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (!open) return;
    let live = true;
    const t = window.setTimeout(() => {
      cmdb
        .list({ q: q.trim(), limit: 8 })
        .then((p) => live && setItems(p.items.filter((c) => !exclude.includes(c.id))))
        .catch(() => live && setItems([]));
    }, 150);
    return () => {
      live = false;
      window.clearTimeout(t);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [q, open]);
  return (
    <div className="relative">
      <input
        value={q}
        onChange={(e) => (setQ(e.target.value), setOpen(true))}
        onFocus={() => setOpen(true)}
        onBlur={() => window.setTimeout(() => setOpen(false), 150)}
        placeholder={placeholder}
        aria-label={label}
        className={inputClass}
      />
      {open && items.length > 0 && (
        <ul className="absolute z-30 mt-1 max-h-64 w-full overflow-y-auto rounded-xl bg-white p-1 shadow-xl ring-1 ring-line" role="listbox">
          {items.map((c) => (
            <li key={c.id}>
              <button
                type="button"
                role="option"
                aria-selected={false}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => {
                  onPick(c);
                  setQ("");
                  setOpen(false);
                }}
                className="flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-sm hover:bg-canvas"
              >
                <CIIcon type={c.type} size={12} />
                <span className="min-w-0 flex-1 truncate font-semibold">{c.name}</span>
                <span className="shrink-0 text-[11px] text-slate-500">{ciType(c.type).label}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function CIChip({ c, tone = "" }: { c: CIRef; tone?: string }) {
  return (
    <a href={`#/cmdb/${c.id}`} className={`flex items-center gap-2 rounded-xl bg-white px-2.5 py-2 text-sm ring-1 ring-line transition hover:ring-volt-400 ${tone}`}>
      <CIIcon type={c.type} size={12} />
      <span className="min-w-0 flex-1 truncate font-semibold">{c.name}</span>
      {c.depth && c.depth > 1 && <span className="shrink-0 rounded-full bg-canvas px-1.5 text-[10px] font-bold text-slate-500">{c.depth}° liv.</span>}
    </a>
  );
}

function CIView({ id }: { id: string }) {
  const { session, toast } = useStore();
  const [c, setC] = useState<CIDetail | null>(null);
  const [error, setError] = useState("");
  const [dir, setDir] = useState<"out" | "in">("out");
  const [kind, setKind] = useState<RelationKind>("depends_on");
  const load = () => cmdb.get(id).then(setC).catch((e: Error) => setError(e.message));
  useEffect(() => {
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  if (error) return <p className="rounded-xl bg-rose-50 p-4 text-sm text-rose-800">{error}</p>;
  if (!c) return <div className="ai-shimmer h-96 rounded-3xl" />;

  const t = ciType(c.type);
  const out = c.relations.filter((r) => r.source.id === c.id);
  const inc = c.relations.filter((r) => r.target.id === c.id);
  const services = c.impacted.filter((x) => x.type === "service");

  const relate = async (other: CI) => {
    try {
      await cmdb.relate(dir === "out" ? { source: c.id, target: other.id, kind } : { source: other.id, target: c.id, kind });
      toast("Relazione aggiunta");
      void load();
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };
  const unrelate = async (rid: string) => {
    try {
      await cmdb.unrelate(rid);
      toast("Relazione rimossa");
      void load();
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };
  const remove = async () => {
    if (!window.confirm(`Eliminare ${c.name} con tutte le sue relazioni? I ticket restano, senza il collegamento.`)) return;
    try {
      await cmdb.remove(c.id);
      toast(`${c.name} eliminato`);
      go("/cmdb");
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };

  return (
    <div className="space-y-5">
      <button onClick={() => go("/cmdb")} className="inline-flex items-center gap-1.5 text-sm font-semibold text-slate-500 hover:text-ink-900">
        <ArrowLeft size={16} /> CMDB
      </button>
      <Card className="relative overflow-hidden p-6">
        <div className="absolute inset-x-0 top-0 h-1.5" style={{ background: `linear-gradient(90deg, ${t.color}, #3d5afe)` }} />
        <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
          <div className="flex min-w-0 items-start gap-4">
            <CIIcon type={c.type} size={24} />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
                <span className="font-semibold">{t.label}</span>
                <CIStatusPill s={c.status} />
                <CritPill c={c.criticality} />
                <span>{envLabel[c.environment]}</span>
              </div>
              <h1 className="mt-1 text-2xl font-extrabold tracking-tight">{c.name}</h1>
              {c.description && <p className="mt-1 max-w-2xl text-sm text-slate-600">{c.description}</p>}
            </div>
          </div>
          <div className="flex shrink-0 gap-2">
            <Button variant="secondary" onClick={() => go(`/cmdb/${c.id}/modifica`)}>
              <Pencil size={15} /> Modifica
            </Button>
            {session?.user.role === "admin" && (
              <Button variant="ghost" onClick={() => void remove()} aria-label="Elimina configuration item">
                <Trash2 size={15} />
              </Button>
            )}
          </div>
        </div>
      </Card>

      <div className="grid gap-5 lg:grid-cols-[1fr_22rem]">
        <div className="space-y-5">
          <Card className="p-6" aria-label="Analisi d'impatto">
            <SectionTitle right={<span className="inline-flex items-center gap-1 text-xs font-bold text-flare-600"><Zap size={13} /> Analisi d'impatto</span>}>Se {c.name} si guasta</SectionTitle>
            {c.impacted.length === 0 ? (
              <p className="mt-3 rounded-xl bg-canvas p-3 text-xs text-slate-500">Nessun altro elemento dipende da {c.name}: un guasto resta circoscritto.</p>
            ) : (
              <p className="mt-2 text-sm text-slate-600">
                Impatta <b>{c.impacted.length}</b> elementi
                {services.length > 0 && (
                  <>
                    , tra cui {services.length === 1 ? "il servizio" : `${services.length} servizi:`} <b>{services.map((s) => s.name).join(", ")}</b>
                  </>
                )}
                .
              </p>
            )}
            <div className="mt-4 grid items-start gap-3 md:grid-cols-[1fr_auto_1fr_auto_1fr]">
              <div className="space-y-1.5">
                <p className="text-[11px] font-bold uppercase tracking-wider text-slate-400">Dipende da</p>
                {c.dependsOn.length === 0 ? <p className="text-xs text-slate-400">Nessuna dipendenza</p> : c.dependsOn.map((x) => <CIChip key={x.id} c={x} />)}
              </div>
              <ArrowRight className="mx-auto mt-10 hidden text-slate-300 md:block" aria-hidden />
              <div className="rounded-2xl bg-ink-950 p-3 text-center text-white">
                <div className="mx-auto w-fit">
                  <CIIcon type={c.type} size={16} />
                </div>
                <p className="mt-2 truncate text-sm font-bold">{c.name}</p>
                <p className="text-[11px] text-ink-300">{c.openTickets} ticket aperti</p>
              </div>
              <ArrowRight className="mx-auto mt-10 hidden text-slate-300 md:block" aria-hidden />
              <div className="space-y-1.5">
                <p className="text-[11px] font-bold uppercase tracking-wider text-slate-400">Impatta</p>
                {c.impacted.length === 0 ? (
                  <p className="text-xs text-slate-400">Nessun impatto</p>
                ) : (
                  c.impacted.map((x) => <CIChip key={x.id} c={x} tone={x.type === "service" ? "ring-flare-200 bg-flare-50/50" : ""} />)
                )}
              </div>
            </div>
          </Card>

          <Card className="p-6">
            <SectionTitle>Relazioni dirette</SectionTitle>
            {c.relations.length === 0 && <p className="mt-3 rounded-xl bg-canvas p-3 text-xs text-slate-500">Nessuna relazione: collega {c.name} a ciò da cui dipende.</p>}
            <ul className="mt-3 space-y-1.5">
              {[...out, ...inc].map((r) => {
                const mine = r.source.id === c.id;
                const other = mine ? r.target : r.source;
                return (
                  <li key={r.id} className="flex items-center gap-2 rounded-xl bg-canvas px-3 py-2 text-sm">
                    <span className="shrink-0 text-slate-500">{c.name}</span>
                    <span className="shrink-0 font-semibold text-volt-600">{mine ? relationLabel[r.kind].out : relationLabel[r.kind].in}</span>
                    <a href={`#/cmdb/${other.id}`} className="min-w-0 truncate font-semibold hover:text-volt-600">
                      {other.name}
                    </a>
                    <span className="ml-auto hidden shrink-0 text-[11px] text-slate-500 sm:inline">{ciType(other.type).label}</span>
                    <button onClick={() => void unrelate(r.id)} className="rounded-lg p-1 text-slate-400 hover:bg-white hover:text-breach" aria-label={`Rimuovi la relazione con ${other.name}`}>
                      <X size={14} />
                    </button>
                  </li>
                );
              })}
            </ul>
            <div className="mt-4 grid gap-2 rounded-2xl border border-dashed border-line p-3 sm:grid-cols-[auto_auto_1fr]">
              <select value={dir} onChange={(e) => setDir(e.target.value as "out" | "in")} className={selectClass} aria-label="Verso della relazione">
                <option value="out">{c.name} …</option>
                <option value="in">… {c.name}</option>
              </select>
              <select value={kind} onChange={(e) => setKind(e.target.value as RelationKind)} className={selectClass} aria-label="Tipo di relazione">
                {(Object.keys(relationLabel) as RelationKind[]).map((k) => (
                  <option key={k} value={k}>
                    {dir === "out" ? relationLabel[k].out : relationLabel[k].in}
                  </option>
                ))}
              </select>
              <CIPicker onPick={(o) => void relate(o)} exclude={[c.id]} label="Elemento da collegare" placeholder="Scegli l'elemento da collegare…" />
            </div>
          </Card>

          <Card className="p-6">
            <SectionTitle>Ticket collegati</SectionTitle>
            <TicketRefs items={c.tickets} empty="Nessun ticket collegato a questo elemento." />
          </Card>
        </div>

        <aside className="space-y-5">
          <Card className="p-5">
            <SectionTitle>Dettagli</SectionTitle>
            <dl className="mt-3 grid grid-cols-2 gap-2">
              <Fact label="Owner">{c.owner}</Fact>
              <Fact label="Gruppo di supporto">{c.supportGroup}</Fact>
              <Fact label="Sede">{c.location}</Fact>
              <Fact label="Criticità">{critLabel[c.criticality]}</Fact>
              {Object.entries(c.attributes).map(([k, v]) => (
                <Fact key={k} label={k}>
                  {v}
                </Fact>
              ))}
            </dl>
            <p className="mt-3 text-[11px] text-slate-500">Aggiornato {formatDate(c.updatedAt)}</p>
          </Card>
          <Card className="p-5">
            <SectionTitle>Asset fisici</SectionTitle>
            {c.assets.length === 0 ? (
              <p className="mt-3 rounded-xl bg-canvas p-3 text-xs text-slate-500">Nessun asset collegato.</p>
            ) : (
              <ul className="mt-3 space-y-1.5">
                {c.assets.map((a) => {
                  const Icon = assetCategory(a.category).icon;
                  return (
                    <li key={a.id}>
                      <a href={`#/asset/${a.id}`} className="flex items-center gap-2 rounded-xl bg-canvas px-3 py-2 text-sm hover:bg-slate-100">
                        <Icon size={15} className="shrink-0 text-slate-500" />
                        <span className="min-w-0 flex-1 truncate">
                          <b className="tabular">{a.tag}</b> · {a.name}
                        </span>
                        <WarrantyPill w={a.warranty} />
                        <AssetStatusPill s={a.status} />
                      </a>
                    </li>
                  );
                })}
              </ul>
            )}
          </Card>
        </aside>
      </div>
    </div>
  );
}

const emptyCI: CIInput = { name: "", type: "server", status: "active", environment: "production", criticality: 3, owner: "", supportGroup: "", location: "", description: "", attributes: {} };

function CIForm({ id }: { id?: string }) {
  const { people, toast } = useStore();
  const [f, setF] = useState<CIInput | null>(id ? null : emptyCI);
  const [attrs, setAttrs] = useState<[string, string][]>([["", ""]]);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!id) return;
    cmdb
      .get(id)
      .then((c) => {
        setF({ name: c.name, type: c.type, status: c.status, environment: c.environment, criticality: c.criticality, owner: c.owner, supportGroup: c.supportGroup, location: c.location, description: c.description, attributes: c.attributes });
        setAttrs([...Object.entries(c.attributes), ["", ""]]);
      })
      .catch((e: Error) => toast(e.message, "error"));
  }, [id, toast]);
  if (!f) return <div className="ai-shimmer h-96 rounded-3xl" />;
  const teams = [...new Set(people.map((p) => p.team).filter(Boolean))].sort();
  const set = <K extends keyof CIInput>(k: K, v: CIInput[K]) => setF({ ...f, [k]: v });

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const attributes = Object.fromEntries(attrs.filter(([k]) => k.trim()).map(([k, v]) => [k.trim(), v.trim()]));
      const saved = await cmdb.save({ ...f, attributes }, id);
      toast(id ? `${saved.name} aggiornato` : `${saved.name} registrato nella CMDB`);
      go(`/cmdb/${saved.id}`);
    } catch (err) {
      toast((err as Error).message, "error");
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="mx-auto max-w-3xl space-y-5">
      <div>
        <h1 className="text-2xl font-extrabold tracking-tight">{id ? `Modifica ${f.name}` : "Nuovo configuration item"}</h1>
        <p className="text-sm text-slate-500">Un elemento dell'infrastruttura o un servizio di business, con chi lo gestisce e dove si trova.</p>
      </div>
      <Card className="space-y-4 p-6">
        <div className="grid gap-4 sm:grid-cols-2">
          <Labeled label="Nome" hint="Univoco, es. SRV-DB-01 o Gestionale">
            <input required maxLength={120} className={inputClass} value={f.name} onChange={(e) => set("name", e.target.value)} />
          </Labeled>
          <Labeled label="Tipo">
            <select className={inputClass} value={f.type} onChange={(e) => set("type", e.target.value as CIType)}>
              {ciTypes.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.label}
                </option>
              ))}
            </select>
          </Labeled>
          <Labeled label="Stato">
            <select className={inputClass} value={f.status} onChange={(e) => set("status", e.target.value as CIInput["status"])}>
              {Object.entries(ciStatusLabel).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
          </Labeled>
          <Labeled label="Ambiente">
            <select className={inputClass} value={f.environment} onChange={(e) => set("environment", e.target.value as CIInput["environment"])}>
              {Object.entries(envLabel).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
          </Labeled>
          <Labeled label="Criticità" hint="Quanto pesa un suo guasto sul business">
            <select className={inputClass} value={f.criticality} onChange={(e) => set("criticality", Number(e.target.value))}>
              {[1, 2, 3, 4].map((c) => (
                <option key={c} value={c}>
                  C{c} · {critLabel[c]}
                </option>
              ))}
            </select>
          </Labeled>
          <Labeled label="Owner">
            <input list="ci-owners" maxLength={120} className={inputClass} value={f.owner} onChange={(e) => set("owner", e.target.value)} />
            <datalist id="ci-owners">
              {people.filter((p) => p.role !== "requester").map((p) => <option key={p.id} value={p.name} />)}
            </datalist>
          </Labeled>
          <Labeled label="Gruppo di supporto">
            <input list="ci-teams" maxLength={120} className={inputClass} value={f.supportGroup} onChange={(e) => set("supportGroup", e.target.value)} />
            <datalist id="ci-teams">
              {teams.map((t) => <option key={t} value={t} />)}
            </datalist>
          </Labeled>
          <Labeled label="Sede">
            <input maxLength={200} className={inputClass} value={f.location} onChange={(e) => set("location", e.target.value)} />
          </Labeled>
        </div>
        <Labeled label="Descrizione">
          <textarea rows={3} maxLength={5000} className={inputClass} value={f.description} onChange={(e) => set("description", e.target.value)} />
        </Labeled>
      </Card>
      <Card className="space-y-3 p-6">
        <div>
          <h2 className="text-base font-bold">Attributi</h2>
          <p className="text-xs text-slate-500">Indirizzo IP, sistema operativo, versione, licenze: tutto ciò che serve a chi interviene.</p>
        </div>
        {attrs.map(([k, v], i) => (
          <div key={i} className="grid grid-cols-[1fr_1.5fr_auto] gap-2">
            <input
              placeholder="Attributo, es. IP"
              aria-label={`Nome attributo ${i + 1}`}
              className={inputClass}
              value={k}
              onChange={(e) => {
                const next = attrs.map((x, j) => (j === i ? ([e.target.value, x[1]] as [string, string]) : x));
                setAttrs(i === attrs.length - 1 && e.target.value ? [...next, ["", ""]] : next);
              }}
            />
            <input
              placeholder="Valore"
              aria-label={`Valore attributo ${i + 1}`}
              className={inputClass}
              value={v}
              onChange={(e) => setAttrs(attrs.map((x, j) => (j === i ? [x[0], e.target.value] : x)))}
            />
            <button
              type="button"
              disabled={i === attrs.length - 1}
              onClick={() => setAttrs(attrs.filter((_, j) => j !== i))}
              className="rounded-lg px-2 text-slate-400 hover:text-breach disabled:opacity-0"
              aria-label={`Rimuovi attributo ${i + 1}`}
            >
              <X size={16} />
            </button>
          </div>
        ))}
      </Card>
      <div className="flex justify-end gap-2">
        <Button type="button" variant="secondary" onClick={() => go(id ? `/cmdb/${id}` : "/cmdb")}>
          Annulla
        </Button>
        <Button type="submit" disabled={busy}>
          {busy ? "Salvataggio…" : id ? "Salva modifiche" : "Registra"}
        </Button>
      </div>
    </form>
  );
}
