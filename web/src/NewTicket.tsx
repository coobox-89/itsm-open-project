import { useState, type FormEvent } from "react";
import { api, type Ticket } from "./api";
import { Button, inputClass } from "./ui";

export function NewTicket({ onCreated, onCancel }: { onCreated: (t: Ticket) => void; onCancel: () => void }) {
  const [form, setForm] = useState({ type: "incident", title: "", description: "", requester: "" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      onCreated(await api.create(form));
    } catch (err) {
      setError((err as Error).message);
      setBusy(false);
    }
  };

  const set = (k: keyof typeof form) => (e: { target: { value: string } }) => setForm({ ...form, [k]: e.target.value });

  return (
    <form onSubmit={submit} className="mx-auto max-w-2xl space-y-4 rounded-lg bg-white p-6 ring-1 ring-slate-200">
      <h1 className="text-xl font-semibold">Nuovo ticket</h1>
      <fieldset className="flex gap-4 text-sm">
        <legend className="mb-1 text-sm font-medium">Tipo</legend>
        {[
          ["incident", "Incidente (qualcosa non funziona)"],
          ["request", "Richiesta (mi serve qualcosa)"],
        ].map(([v, l]) => (
          <label key={v} className="flex items-center gap-2">
            <input type="radio" name="type" value={v} checked={form.type === v} onChange={set("type")} />
            {l}
          </label>
        ))}
      </fieldset>
      <label className="block text-sm font-medium">
        Titolo
        <input required maxLength={300} className={`${inputClass} mt-1`} value={form.title} onChange={set("title")} />
      </label>
      <label className="block text-sm font-medium">
        Richiedente
        <input className={`${inputClass} mt-1`} value={form.requester} onChange={set("requester")} />
      </label>
      <label className="block text-sm font-medium">
        Descrizione
        <textarea rows={6} className={`${inputClass} mt-1`} value={form.description} onChange={set("description")} />
      </label>
      {error && <p className="rounded-md bg-rose-50 p-3 text-sm text-rose-800">{error}</p>}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="secondary" onClick={onCancel}>
          Annulla
        </Button>
        <Button type="submit" disabled={busy}>
          {busy ? "Creazione…" : "Crea ticket"}
        </Button>
      </div>
    </form>
  );
}
