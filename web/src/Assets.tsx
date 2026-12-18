import { useEffect, useRef, useState, type FormEvent } from "react";
import { AlertTriangle, ArrowLeft, Euro, HardDrive, History, Package, Pencil, Plus, ShieldAlert, Trash2, UserCheck, Wrench } from "lucide-react";
import { assets, type AssetDetail, type AssetInput, type AssetPage, type AssetStatus } from "./api";
import { CIIcon, CIPicker } from "./Cmdb";
import { AssetStatusPill, WarrantyPill, assetCategories, assetCategory, assetStatusLabel, day, euro, hashParams } from "./catalog";
import { go } from "./nav";
import { Chips, Fact, Labeled, Loading, PageHeader, Pager, SearchBox, SectionTitle, TicketRefs, selectClass } from "./records";
import { useStore } from "./store";
import { Avatar, Button, Card, CountUp, formatDate, inputClass, stagger } from "./ui";

const PAGE = 25;

export function Assets({ sub }: { sub: string }) {
  const [id, action] = sub.split("?")[0]!.split("/");
  if (!id) return <AssetList />;
  if (id === "nuovo") return <AssetForm />;
  if (action === "modifica") return <AssetForm id={id} />;
  return <AssetView id={id} />;
}

type Filter = "" | AssetStatus | "expiring" | "expired";

function AssetList() {
  const [typed, setTyped] = useState(hashParams().get("q") ?? "");
  const [q, setQ] = useState(typed);
  const [filter, setFilter] = useState<Filter>((hashParams().get("f") as Filter) ?? "");
  const [category, setCategory] = useState("");
  const [offset, setOffset] = useState(0);
  const [page, setPage] = useState<AssetPage | null>(null);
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
    const warranty = filter === "expiring" || filter === "expired" ? filter : "";
    const status = warranty ? "" : filter;
    assets
      .list({ q: q.trim(), status, warranty, category, limit: PAGE, offset })
      .then((p) => n === seq.current && (setPage(p), setError("")))
      .catch((e: Error) => n === seq.current && setError(e.message))
      .finally(() => n === seq.current && setLoading(false));
  }, [q, filter, category, offset]);

  const s = page?.stats;
  const tiles = [
    { label: "Asset attivi", value: s ? s.total - s.retired : 0, icon: Package, tone: "from-volt-500 to-[#7a5af8]", f: "" as Filter },
    { label: "In uso", value: s?.inUse ?? 0, icon: UserCheck, tone: "from-emerald-500 to-[#0ea5e9]", f: "in_use" as Filter },
    { label: "In magazzino", value: s?.inStock ?? 0, icon: HardDrive, tone: "from-slate-500 to-slate-700", f: "in_stock" as Filter },
    { label: "Garanzia in scadenza", value: s?.warrantyExpiring ?? 0, icon: ShieldAlert, tone: "from-amber-500 to-[#f97316]", f: "expiring" as Filter },
  ];
  return (
    <div className="space-y-5">
      <PageHeader title="Asset" subtitle="Registro di dispositivi e apparati: assegnazioni, garanzie e ciclo di vita">
        <SearchBox value={typed} onChange={setTyped} placeholder="Codice, seriale, persona, modello…" label="Cerca negli asset" />
        <select value={category} onChange={(e) => (setCategory(e.target.value), setOffset(0))} aria-label="Categoria" className={selectClass}>
          <option value="">Tutte le categorie</option>
          {assetCategories.map((c) => (
            <option key={c.id} value={c.id}>
              {c.label}
            </option>
          ))}
        </select>
        <Button onClick={() => go("/asset/nuovo")}>
          <Plus size={16} /> Nuovo asset
        </Button>
      </PageHeader>

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
        {tiles.map((t, i) => {
          const Icon = t.icon;
          return (
            <button
              key={t.label}
              onClick={() => (setFilter(t.f), setOffset(0))}
              className={`animate-rise rounded-2xl bg-white p-4 text-left ring-1 transition hover:-translate-y-0.5 ${filter === t.f && t.f ? "ring-2 ring-ink-950" : "ring-line"}`}
              style={stagger(i)}
            >
              <span className={`grid h-9 w-9 place-items-center rounded-xl bg-gradient-to-br text-white ${t.tone}`}>
                <Icon size={18} />
              </span>
              <p className="mt-3 text-2xl font-extrabold">
                <CountUp value={t.value} />
              </p>
              <p className="text-xs font-semibold text-slate-500">{t.label}</p>
            </button>
          );
        })}
        <div className="animate-rise rounded-2xl bg-ink-950 p-4 text-white" style={stagger(4)}>
          <span className="grid h-9 w-9 place-items-center rounded-xl bg-white/10">
            <Euro size={18} />
          </span>
          <p className="mt-3 text-2xl font-extrabold">{euro(s?.value ?? 0)}</p>
          <p className="text-xs font-semibold text-ink-300">Valore d'acquisto degli asset attivi</p>
        </div>
      </div>

      <Chips
        items={[
          { id: "" as Filter, label: "Tutti", count: s?.total },
          ...(["ordered", "in_stock", "in_use", "in_repair", "retired", "disposed"] as AssetStatus[]).map((k) => ({ id: k as Filter, label: assetStatusLabel[k] })),
          { id: "expiring" as Filter, label: "Garanzia in scadenza", count: s?.warrantyExpiring },
          { id: "expired" as Filter, label: "Garanzia scaduta", count: s?.warrantyExpired },
        ]}
        value={filter}
        onChange={(v) => (setFilter(v), setOffset(0))}
      />

      <Card className="overflow-hidden">
        {page === null && !error ? (
          <Loading />
        ) : error ? (
          <p className="p-10 text-center text-sm text-breach">{error}</p>
        ) : page!.items.length === 0 ? (
          <p className="p-10 text-center text-sm text-slate-500">{q || filter || category ? "Nessun asset con questi filtri." : "Il registro è vuoto: registra il primo asset."}</p>
        ) : (
          <ul className={`divide-y divide-line/70 transition-opacity ${loading ? "opacity-60" : ""}`}>
            {page!.items.map((a, i) => {
              const Icon = assetCategory(a.category).icon;
              return (
                <li key={a.id} className="animate-rise" style={stagger(Math.min(i, 12), 30)}>
                  <a href={`#/asset/${a.id}`} className="group flex flex-col gap-2 px-4 py-3 transition hover:bg-canvas/70 md:flex-row md:items-center md:gap-4 md:px-5">
                    <div className="flex min-w-0 flex-1 items-center gap-3">
                      <span className="grid h-9 w-9 shrink-0 place-items-center rounded-xl bg-canvas text-slate-600">
                        <Icon size={18} />
                      </span>
                      <div className="min-w-0">
                        <p className="truncate text-[15px] font-semibold group-hover:text-volt-600">
                          <span className="tabular text-slate-500">{a.tag}</span> · {a.name}
                        </p>
                        <p className="truncate text-xs text-slate-500">
                          {[a.manufacturer && a.model ? `${a.manufacturer} ${a.model}` : a.model, a.serial && `S/N ${a.serial}`, a.location].filter(Boolean).join(" · ")}
                        </p>
                      </div>
                    </div>
                    <div className="flex flex-wrap items-center gap-2 md:justify-end">
                      {a.assignedTo && (
                        <span className="inline-flex items-center gap-1.5 text-xs font-medium text-slate-600">
                          <Avatar name={a.assignedTo} size={22} /> {a.assignedTo}
                        </span>
                      )}
                      {a.openTickets > 0 && <span className="rounded-full bg-flare-50 px-2 py-0.5 text-[11px] font-bold text-flare-700 ring-1 ring-flare-100">{a.openTickets} ticket</span>}
                      <WarrantyPill w={a.warranty} />
                      <AssetStatusPill s={a.status} />
                    </div>
                  </a>
                </li>
              );
            })}
          </ul>
        )}
        <Pager offset={offset} size={PAGE} total={page?.total ?? 0} loading={loading} onPage={setOffset} />
      </Card>
    </div>
  );
}

const toInput = (a: AssetDetail): AssetInput => ({
  tag: a.tag,
  name: a.name,
  category: a.category,
  status: a.status,
  manufacturer: a.manufacturer,
  model: a.model,
  serial: a.serial,
  assignedTo: a.assignedTo,
  location: a.location,
  supplier: a.supplier,
  purchaseDate: a.purchaseDate,
  cost: a.cost,
  warrantyEnd: a.warrantyEnd,
  ciId: a.ciId,
  notes: a.notes,
});

function AssetView({ id }: { id: string }) {
  const { session, toast, people } = useStore();
  const [a, setA] = useState<AssetDetail | null>(null);
  const [error, setError] = useState("");
  const [assignee, setAssignee] = useState("");
  useEffect(() => {
    assets.get(id).then(setA).catch((e: Error) => setError(e.message));
  }, [id]);
  if (error) return <p className="rounded-xl bg-rose-50 p-4 text-sm text-rose-800">{error}</p>;
  if (!a) return <div className="ai-shimmer h-96 rounded-3xl" />;
  const Icon = assetCategory(a.category).icon;

  const change = async (patch: Partial<AssetInput>, msg: string) => {
    try {
      setA(await assets.save({ ...toInput(a), ...patch }, a.id));
      toast(msg);
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };
  const remove = async () => {
    if (!window.confirm(`Eliminare ${a.tag}? Usalo solo per un asset registrato per errore: gli altri si dismettono, così lo storico resta.`)) return;
    try {
      await assets.remove(a.id);
      toast(`${a.tag} eliminato`);
      go("/asset");
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };
  const active = a.status !== "retired" && a.status !== "disposed";

  return (
    <div className="space-y-5">
      <button onClick={() => go("/asset")} className="inline-flex items-center gap-1.5 text-sm font-semibold text-slate-500 hover:text-ink-900">
        <ArrowLeft size={16} /> Asset
      </button>
      <Card className="relative overflow-hidden p-6">
        <div className="absolute inset-x-0 top-0 h-1.5 bg-gradient-to-r from-volt-500 to-[#7a5af8]" />
        <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
          <div className="flex min-w-0 items-start gap-4">
            <span className="grid h-12 w-12 shrink-0 place-items-center rounded-2xl bg-canvas text-slate-600">
              <Icon size={24} />
            </span>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
                <span className="tabular font-bold text-slate-600">{a.tag}</span>
                <span className="font-semibold">{assetCategory(a.category).label}</span>
                <AssetStatusPill s={a.status} />
                <WarrantyPill w={a.warranty} />
              </div>
              <h1 className="mt-1 text-2xl font-extrabold tracking-tight">{a.name}</h1>
              <p className="mt-1 text-sm text-slate-600">{[a.manufacturer, a.model].filter(Boolean).join(" ")}{a.serial && ` · S/N ${a.serial}`}</p>
            </div>
          </div>
          <div className="flex shrink-0 gap-2">
            <Button variant="secondary" onClick={() => go(`/asset/${a.id}/modifica`)}>
              <Pencil size={15} /> Modifica
            </Button>
            {session?.user.role === "admin" && (
              <Button variant="ghost" onClick={() => void remove()} aria-label="Elimina asset">
                <Trash2 size={15} />
              </Button>
            )}
          </div>
        </div>
      </Card>

      <div className="grid gap-5 lg:grid-cols-[1fr_22rem]">
        <div className="space-y-5">
          <Card className="p-6">
            <SectionTitle>Dettagli</SectionTitle>
            <dl className="mt-3 grid grid-cols-2 gap-2 md:grid-cols-3">
              <Fact label="Assegnato a">{a.assignedTo}</Fact>
              <Fact label="Sede">{a.location}</Fact>
              <Fact label="Fornitore">{a.supplier}</Fact>
              <Fact label="Acquistato il">{day(a.purchaseDate)}</Fact>
              <Fact label="Costo">{a.cost !== null ? euro(a.cost) : ""}</Fact>
              <Fact label="Garanzia fino al">{day(a.warrantyEnd)}</Fact>
            </dl>
            {a.ciId && (
              <a href={`#/cmdb/${a.ciId}`} className="mt-3 flex items-center gap-2 rounded-xl bg-canvas p-3 text-sm hover:bg-slate-100">
                <CIIcon type="server" size={12} />
                <span>
                  Nella CMDB come <b>{a.ciName}</b>
                </span>
              </a>
            )}
            {a.notes && <p className="mt-3 whitespace-pre-wrap rounded-xl bg-amber-50/60 p-3 text-sm text-slate-700">{a.notes}</p>}
          </Card>
          <Card className="p-6">
            <SectionTitle>Ticket collegati</SectionTitle>
            <TicketRefs items={a.tickets} empty="Nessun ticket collegato a questo asset." />
          </Card>
        </div>
        <aside className="space-y-5">
          {active && (
            <Card className="space-y-3 p-5">
              <SectionTitle>Azioni</SectionTitle>
              {a.assignedTo ? (
                <Button variant="secondary" className="w-full" onClick={() => void change({ assignedTo: "" }, `${a.tag} restituito e in magazzino`)}>
                  <Package size={15} /> Restituito da {a.assignedTo.split(" ")[0]}
                </Button>
              ) : (
                <form
                  className="flex gap-2"
                  onSubmit={(e) => {
                    e.preventDefault();
                    if (assignee.trim()) void change({ assignedTo: assignee.trim() }, `${a.tag} assegnato a ${assignee.trim()}`);
                  }}
                >
                  <input list="asset-people" value={assignee} onChange={(e) => setAssignee(e.target.value)} placeholder="Assegna a…" aria-label="Assegna a" className={inputClass} />
                  <datalist id="asset-people">
                    {people.filter((p) => p.active).map((p) => <option key={p.id} value={p.name} />)}
                  </datalist>
                  <Button type="submit" disabled={!assignee.trim()} aria-label="Assegna" title="Assegna">
                    <UserCheck size={15} />
                  </Button>
                </form>
              )}
              {a.status !== "in_repair" ? (
                <Button variant="secondary" className="w-full" onClick={() => void change({ status: "in_repair" }, `${a.tag} in riparazione`)}>
                  <Wrench size={15} /> Manda in riparazione
                </Button>
              ) : (
                <Button variant="secondary" className="w-full" onClick={() => void change({ status: a.assignedTo ? "in_use" : "in_stock" }, `${a.tag} rientrato dalla riparazione`)}>
                  <Wrench size={15} /> Rientrato dalla riparazione
                </Button>
              )}
              <Button variant="ghost" className="w-full" onClick={() => void change({ status: "retired" }, `${a.tag} dismesso`)}>
                <AlertTriangle size={15} /> Dismetti
              </Button>
            </Card>
          )}
          {!active && a.status === "retired" && (
            <Card className="p-5">
              <Button variant="secondary" className="w-full" onClick={() => void change({ status: "disposed" }, `${a.tag} smaltito`)}>
                Segna come smaltito
              </Button>
            </Card>
          )}
          <Card className="p-5">
            <SectionTitle right={<History size={14} className="text-slate-400" />}>Storico</SectionTitle>
            <ol className="mt-3 space-y-3 border-l-2 border-line pl-4">
              {a.events.map((e, i) => (
                <li key={i} className="relative text-sm">
                  <span className="absolute -left-[1.4rem] top-1.5 h-2.5 w-2.5 rounded-full bg-volt-500 ring-2 ring-white" />
                  <p className="font-semibold">{e.detail}</p>
                  <p className="text-[11px] text-slate-500">
                    {formatDate(e.at)} · {e.actor}
                  </p>
                </li>
              ))}
            </ol>
          </Card>
        </aside>
      </div>
    </div>
  );
}

const emptyAsset: AssetInput = {
  tag: "",
  name: "",
  category: "laptop",
  status: "in_stock",
  manufacturer: "",
  model: "",
  serial: "",
  assignedTo: "",
  location: "",
  supplier: "",
  purchaseDate: "",
  cost: null,
  warrantyEnd: "",
  ciId: "",
  notes: "",
};

function AssetForm({ id }: { id?: string }) {
  const { people, toast } = useStore();
  const [f, setF] = useState<AssetInput | null>(id ? null : emptyAsset);
  const [ciName, setCiName] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!id) return;
    assets
      .get(id)
      .then((a) => {
        setF(toInput(a));
        setCiName(a.ciName);
      })
      .catch((e: Error) => toast(e.message, "error"));
  }, [id, toast]);
  if (!f) return <div className="ai-shimmer h-96 rounded-3xl" />;
  const set = <K extends keyof AssetInput>(k: K, v: AssetInput[K]) => setF({ ...f, [k]: v });
  const text = (k: keyof AssetInput, max = 200) => ({ maxLength: max, className: inputClass, value: (f[k] as string) ?? "", onChange: (e: { target: { value: string } }) => set(k, e.target.value as never) });

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const saved = await assets.save(f, id);
      toast(id ? `${saved.tag} aggiornato` : `${saved.tag} registrato`);
      go(`/asset/${saved.id}`);
    } catch (err) {
      toast((err as Error).message, "error");
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="mx-auto max-w-3xl space-y-5">
      <div>
        <h1 className="text-2xl font-extrabold tracking-tight">{id ? `Modifica ${f.tag}` : "Nuovo asset"}</h1>
        <p className="text-sm text-slate-500">Assegnare l'asset a una persona lo mette in uso, restituirlo lo riporta in magazzino; i cambi finiscono nello storico.</p>
      </div>
      <Card className="space-y-4 p-6">
        <div className="grid gap-4 sm:grid-cols-2">
          <Labeled label="Nome">
            <input required {...text("name", 160)} placeholder="Es. Dell Latitude 7440" />
          </Labeled>
          <Labeled label="Codice asset" hint="Vuoto per assegnarlo in automatico (AST-00001)">
            <input {...text("tag", 60)} />
          </Labeled>
          <Labeled label="Categoria">
            <select className={inputClass} value={f.category} onChange={(e) => set("category", e.target.value as AssetInput["category"])}>
              {assetCategories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.label}
                </option>
              ))}
            </select>
          </Labeled>
          <Labeled label="Stato">
            <select className={inputClass} value={f.status} onChange={(e) => set("status", e.target.value as AssetStatus)}>
              {Object.entries(assetStatusLabel).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
          </Labeled>
          <Labeled label="Produttore">
            <input {...text("manufacturer")} />
          </Labeled>
          <Labeled label="Modello">
            <input {...text("model")} />
          </Labeled>
          <Labeled label="Numero di serie">
            <input {...text("serial")} />
          </Labeled>
          <Labeled label="Assegnato a">
            <input list="asset-form-people" {...text("assignedTo")} />
            <datalist id="asset-form-people">
              {people.filter((p) => p.active).map((p) => <option key={p.id} value={p.name} />)}
            </datalist>
          </Labeled>
          <Labeled label="Sede">
            <input {...text("location")} />
          </Labeled>
          <Labeled label="Fornitore">
            <input {...text("supplier")} />
          </Labeled>
        </div>
      </Card>
      <Card className="space-y-4 p-6">
        <h2 className="text-base font-bold">Acquisto, garanzia e CMDB</h2>
        <div className="grid gap-4 sm:grid-cols-3">
          <Labeled label="Data di acquisto">
            <input type="date" className={inputClass} value={f.purchaseDate} onChange={(e) => set("purchaseDate", e.target.value)} />
          </Labeled>
          <Labeled label="Costo (€)">
            <input
              type="number"
              min={0}
              step="0.01"
              className={inputClass}
              value={f.cost ?? ""}
              onChange={(e) => set("cost", e.target.value === "" ? null : Number(e.target.value))}
            />
          </Labeled>
          <Labeled label="Fine garanzia">
            <input type="date" className={inputClass} value={f.warrantyEnd} onChange={(e) => set("warrantyEnd", e.target.value)} />
          </Labeled>
        </div>
        <div className="text-sm font-semibold">
          Configuration item
          <div className="mt-1.5 flex items-center gap-2">
            {f.ciId ? (
              <span className="inline-flex items-center gap-2 rounded-xl bg-canvas px-3 py-2 text-sm">
                {ciName}
                <button type="button" className="text-xs font-semibold text-slate-500 hover:text-breach" onClick={() => (set("ciId", ""), setCiName(""))}>
                  Scollega
                </button>
              </span>
            ) : (
              <div className="flex-1">
                <CIPicker onPick={(c) => (set("ciId", c.id), setCiName(c.name))} label="Configuration item dell'asset" placeholder="Collega un server, un apparato, una stampante…" />
              </div>
            )}
          </div>
        </div>
        <Labeled label="Note">
          <textarea rows={3} maxLength={5000} className={inputClass} value={f.notes} onChange={(e) => set("notes", e.target.value)} />
        </Labeled>
      </Card>
      <div className="flex justify-end gap-2">
        <Button type="button" variant="secondary" onClick={() => go(id ? `/asset/${id}` : "/asset")}>
          Annulla
        </Button>
        <Button type="submit" disabled={busy}>
          {busy ? "Salvataggio…" : id ? "Salva modifiche" : "Registra"}
        </Button>
      </div>
    </form>
  );
}
