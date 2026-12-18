import { useRef, useState, type FormEvent } from "react";
import { AlertTriangle, ArrowRight, FileText, GitPullRequestArrow, PackagePlus, Paperclip, Search, ShieldCheck, Sparkles, X } from "lucide-react";
import { api, formatSize, links } from "./api";
import { OrganizationSelect, TagEditor } from "./desk";
import { Deflection, useMyAssets } from "./TicketModules";
import { FieldInput, matrix } from "./itil";
import { go } from "./nav";
import { useStore, workflowOf } from "./store";
import { Button, Card, inputClass } from "./ui";

// Fields of the service desk that requesters do not fill.
const staffOnly = new Set(["channel", "ci", "group", "level", "swarmType", "skills", "changeAuthority", "approvalRequired"]);

export function NewTicket() {
  const { categories, people, setTicket, toast, refreshMeta, session, workflows } = useStore();
  const staff = session?.user.role !== "requester";
  const [form, setForm] = useState({ type: new URLSearchParams(window.location.hash.split("?")[1] ?? "").get("type") === "request" ? "request" : "incident", title: "", description: "", requester: "", category: "", priority: 3, assignee: "" });
  const [fields, setFields] = useState<Record<string, string>>({});
  const [organization, setOrganization] = useState("");
  const [tags, setTags] = useState<string[]>([]);
  const [files, setFiles] = useState<File[]>([]);
  const picker = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  // Requesters say which of their devices is involved; agents link it from the ticket.
  const mine = useMyAssets(!staff);
  const [device, setDevice] = useState("");
  const wf = workflowOf(workflows, form.type);
  const first = wf?.stages[0];
  const shown = (first?.show ?? []).filter((k) => staff || !staffOnly.has(k));
  const defs = shown.map((k) => wf?.fields.find((f) => f.key === k)).filter((d) => !!d);
  const im = Number(fields.impact || 0);
  const ur = Number(fields.urgency || 0);
  const computed = im && ur && (form.type === "incident" || form.type === "problem") ? matrix(im, ur) : 0;
  const item = wf?.fields.find((f) => f.key === "catalogItem")?.options?.find((o) => o.value === fields.catalogItem);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const own = Object.fromEntries(Object.entries(fields).filter(([k, v]) => v && shown.includes(k)));
      if (!staff && wf?.fields.some((f) => f.key === "channel")) own.channel = "portal";
      let t = await api.create({ ...form, category: form.category || undefined, fields: own, ...(staff ? { organization, tags } : {}) });
      if (device) {
        try {
          await links.add(t.id, "asset", device);
        } catch (err) {
          toast((err as Error).message, "error");
        }
      }
      // The files go up once the ticket exists; one that fails does not stop the others.
      let failed = 0;
      for (const f of files) await api.upload(t.id, f).catch(() => failed++);
      if (files.length) t = await api.get(t.id);
      if (failed) toast(`${failed} file non caricati`, "error");
      setTicket(t);
      void refreshMeta();
      toast(`${t.key} creato`);
      go(`/ticket/${t.id}`);
    } catch (err) {
      toast((err as Error).message, "error");
      setBusy(false);
    }
  };

  const set = (k: keyof typeof form) => (e: { target: { value: string } }) =>
    setForm({ ...form, [k]: k === "priority" ? Number(e.target.value) : e.target.value });

  const types = [
    { v: "incident", label: "Incident", hint: "Qualcosa non funziona", icon: AlertTriangle, tone: "from-flare-500 to-[#ff2e7e]" },
    { v: "request", label: "Service request", hint: "Mi serve qualcosa", icon: PackagePlus, tone: "from-volt-500 to-[#7a5af8]" },
    // Problems and changes are opened by IT, not by requesters.
    ...(staff
      ? [
          { v: "problem", label: "Problem", hint: "Causa di incident ricorrenti", icon: Search, tone: "from-amber-500 to-[#f97316]" },
          { v: "change", label: "Change", hint: "Modifica pianificata e approvata", icon: GitPullRequestArrow, tone: "from-emerald-500 to-[#0ea5e9]" },
        ]
      : []),
  ];

  return (
    <form onSubmit={submit} className="mx-auto max-w-3xl space-y-5">
      <div>
        <h1 className="text-2xl font-extrabold tracking-tight">Nuovo ticket</h1>
        <p className="text-sm text-slate-500">Lascia vuoti categoria e priorità: l'assistente te le suggerisce dopo.</p>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        {types.map((t) => {
          const active = form.type === t.v;
          const Icon = t.icon;
          return (
            <button
              type="button"
              key={t.v}
              onClick={() => {
                setForm({ ...form, type: t.v });
                setFields({});
              }}
              className={`flex items-center gap-3 rounded-2xl p-4 text-left transition duration-300 ${
                active ? "bg-white shadow-[0_18px_40px_-22px_rgb(14_19_36/0.45)] ring-2 ring-ink-950" : "bg-white/60 ring-1 ring-line hover:bg-white"
              }`}
            >
              <span className={`grid h-11 w-11 place-items-center rounded-xl bg-gradient-to-br text-white transition ${t.tone} ${active ? "scale-110" : "opacity-60"}`}>
                <Icon size={20} />
              </span>
              <span>
                <span className="block font-bold">{t.label}</span>
                <span className="text-xs text-slate-500">{t.hint}</span>
              </span>
            </button>
          );
        })}
      </div>
      <Card className="space-y-4 p-6">
        <label className="block text-sm font-semibold">
          Titolo
          <input required maxLength={300} placeholder="Es. La VPN non si connette" className={`${inputClass} mt-1.5`} value={form.title} onChange={set("title")} />
        </label>
        <label className="block text-sm font-semibold">
          Descrizione
          <textarea rows={5} placeholder="Cosa succede, da quando, chi è coinvolto…" className={`${inputClass} mt-1.5`} value={form.description} onChange={set("description")} />
        </label>
        <div>
          <input
            ref={picker}
            type="file"
            multiple
            hidden
            aria-label="Scegli file da allegare"
            onChange={(e) => {
              const picked = Array.from(e.target.files ?? []);
              const big = picked.filter((f) => f.size > 15 * 1024 * 1024);
              if (big.length) toast(`${big.map((f) => f.name).join(", ")}: oltre 15 MB`, "error");
              setFiles((fs) => [...fs, ...picked.filter((f) => f.size <= 15 * 1024 * 1024)]);
              e.target.value = "";
            }}
          />
          <div className="flex flex-wrap items-center gap-1.5">
            {files.map((f, i) => (
              <span key={i} className="inline-flex items-center gap-1.5 rounded-xl bg-canvas py-1 pl-2 pr-1 text-xs">
                <FileText size={14} className="text-volt-500" />
                <span className="max-w-48 truncate font-semibold">{f.name}</span>
                <span className="text-slate-400">{formatSize(f.size)}</span>
                <button type="button" className="rounded-md p-0.5 text-slate-400 hover:text-breach" aria-label={`Togli ${f.name}`} onClick={() => setFiles((fs) => fs.filter((_, j) => j !== i))}>
                  <X size={12} />
                </button>
              </span>
            ))}
            <button
              type="button"
              onClick={() => picker.current?.click()}
              className="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-xs font-semibold text-slate-600 ring-1 ring-line transition hover:bg-canvas hover:text-ink-900"
            >
              <Paperclip size={14} /> Allega file, screenshot o log
            </button>
          </div>
        </div>
        <div className="grid gap-4 sm:grid-cols-2">
          {staff && <label className="block text-sm font-semibold">
            Richiedente
            <input list="requesters" className={`${inputClass} mt-1.5`} value={form.requester} onChange={set("requester")} />
            <datalist id="requesters">
              {people.map((p) => (
                <option key={p.id} value={p.name} />
              ))}
            </datalist>
          </label>}
          <label className="block text-sm font-semibold">
            Categoria
            <select className={`${inputClass} mt-1.5`} value={form.category} onChange={set("category")}>
              <option value="">Da definire</option>
              {categories
                .filter((c) => c.active)
                .map((c) => (
                  <option key={c.id}>{c.name}</option>
                ))}
            </select>
          </label>
          {computed ? (
            <div className="block text-sm font-semibold">
              Priorità
              <p className="mt-1.5 rounded-xl bg-canvas px-3 py-2.5 text-sm" data-testid="computed-priority">
                <b>P{computed}</b> <span className="font-normal text-slate-500">· calcolata da impatto e urgenza (matrice ITIL)</span>
              </p>
            </div>
          ) : (
            <label className="block text-sm font-semibold">
              Priorità
              <select className={`${inputClass} mt-1.5`} value={form.priority} onChange={set("priority")}>
                <option value={1}>P1 · Critica</option>
                <option value={2}>P2 · Alta</option>
                <option value={3}>P3 · Media</option>
                <option value={4}>P4 · Bassa</option>
              </select>
            </label>
          )}
          {!staff && mine.length > 0 && (
            <label className="block text-sm font-semibold">
              Dispositivo interessato
              <select className={`${inputClass} mt-1.5`} value={device} onChange={(e) => setDevice(e.target.value)}>
                <option value="">Nessuno in particolare</option>
                {mine.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name} · {a.tag}
                  </option>
                ))}
              </select>
            </label>
          )}
          {staff && <label className="block text-sm font-semibold">
            Assegna a
            <select className={`${inputClass} mt-1.5`} value={form.assignee} onChange={set("assignee")}>
              <option value="">Nessuno per ora</option>
              {people
                .filter((p) => p.role !== "requester" && p.active)
                .map((p) => (
                  <option key={p.id} value={p.name}>
                    {p.name} · {p.team}
                  </option>
                ))}
            </select>
          </label>}
          {staff && (
            <div className="text-sm">
              <OrganizationSelect value={organization} onChange={setOrganization} label="Azienda (vuoto: dal richiedente)" />
            </div>
          )}
          {staff && (
            <div className="text-sm">
              <p className="mb-2 text-xs font-bold uppercase tracking-wider text-slate-400">Tag</p>
              <TagEditor tags={tags} onChange={setTags} />
            </div>
          )}
        </div>
      </Card>
      <Deflection text={`${form.title} ${form.description}`} category={form.category} />
      {wf && first && defs.length > 0 && (
        <Card className="space-y-4 p-6" aria-label={`Scheda ${wf.label}`}>
          <div className="flex flex-wrap items-start justify-between gap-2">
            <div>
              <h2 className="text-base font-bold">Scheda {wf.label} · {first.label}</h2>
              <p className="text-xs text-slate-500">
                I campi li decide il processo {wf.label}
                {wf.mode === "swarming" ? " (modello Swarming)" : " (ITIL base)"}. Quelli con * servono per far proseguire il ticket.
              </p>
            </div>
            <p className="flex flex-wrap items-center gap-1 text-[11px] font-semibold text-slate-500" aria-label="Fasi del processo">
              {wf.stages
                .filter((s) => s.kind !== "approval")
                .slice(0, 5)
                .map((s, i) => (
                  <span key={s.key} className="inline-flex items-center gap-1">
                    {i > 0 && <ArrowRight size={11} />}
                    {s.label}
                  </span>
                ))}
            </p>
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            {defs.map((d) => (
              <FieldInput
                key={d.key}
                def={d}
                value={fields[d.key] ?? ""}
                required={first.require.includes(d.key)}
                onChange={(v) => setFields({ ...fields, [d.key]: v })}
              />
            ))}
          </div>
          {item && (
            <p className={`flex items-center gap-2 rounded-xl p-3 text-xs ${item.approval ? "bg-amber-50 text-amber-800" : "bg-emerald-50 text-emerald-800"}`}>
              <ShieldCheck size={14} />
              {item.approval ? "Questa richiesta va al responsabile per l'approvazione prima dell'evasione." : "Questa richiesta non richiede approvazione: va subito al service desk."}
            </p>
          )}
        </Card>
      )}
      <div className="flex items-center justify-between gap-3">
        <p className="hidden items-center gap-1.5 text-xs text-slate-500 sm:inline-flex">
          <Sparkles size={14} className="text-volt-500" /> Lo SLA parte subito, sull'orario lavorativo configurato.
        </p>
        <div className="ml-auto flex gap-2">
          <Button type="button" variant="secondary" onClick={() => go("/ticket")}>
            Annulla
          </Button>
          <Button type="submit" disabled={busy}>
            {busy ? "Creazione…" : "Crea ticket"}
          </Button>
        </div>
      </div>
    </form>
  );
}
