import { useState, type FormEvent } from "react";
import { AlertTriangle, GitPullRequestArrow, PackagePlus, Search, Sparkles } from "lucide-react";
import { api } from "./api";
import { go } from "./nav";
import { useStore } from "./store";
import { Button, Card, inputClass } from "./ui";

export function NewTicket() {
  const { categories, people, setTicket, toast, refreshMeta, session } = useStore();
  const staff = session?.user.role !== "requester";
  const [form, setForm] = useState({ type: "incident", title: "", description: "", requester: "", category: "", priority: 3, assignee: "" });
  const [busy, setBusy] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const t = await api.create({ ...form, category: form.category || undefined });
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
              onClick={() => setForm({ ...form, type: t.v })}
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
          <label className="block text-sm font-semibold">
            Priorità
            <select className={`${inputClass} mt-1.5`} value={form.priority} onChange={set("priority")}>
              <option value={1}>P1 · Critica</option>
              <option value={2}>P2 · Alta</option>
              <option value={3}>P3 · Media</option>
              <option value={4}>P4 · Bassa</option>
            </select>
          </label>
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
        </div>
      </Card>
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
