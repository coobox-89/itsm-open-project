import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Building2, ChevronDown, Combine, FileText, Image as ImageIcon, Link2, Loader2, Mail, MessageSquareQuote, Paperclip, Plus, Siren, Tag, X, Zap } from "lucide-react";
import { api, fileURL, formatSize, type Attachment, type CannedResponse, type Macro, type Organization, type Ticket, type TicketLink } from "./api";
import { go } from "./nav";
import { useStore } from "./store";
import { Card, StatusPill, inputClass } from "./ui";

// Help desk tools on the ticket page: files, tags, company, links,
// merging, macros and canned responses.

/** True once the session is known and belongs to the service desk. */
export function useIsStaff() {
  const { session } = useStore();
  return !!session && session.user.role !== "requester";
}

let orgCache: Promise<Organization[]> | null = null;
/** The customer companies, loaded once per page view. */
export function useOrganizations(enabled = true) {
  const [list, setList] = useState<Organization[]>([]);
  const staff = useIsStaff();
  useEffect(() => {
    if (!enabled || !staff) return;
    orgCache ??= api.organizations().catch(() => []);
    void orgCache.then(setList);
  }, [enabled, staff]);
  return list;
}
export const forgetOrganizations = () => {
  orgCache = null;
};

const isImage = (a: Attachment) => /^image\/(png|jpe?g|gif|webp)$/.test(a.contentType);

function Thumb({ a }: { a: Attachment }) {
  const [src, setSrc] = useState("");
  useEffect(() => {
    let url = "";
    let live = true;
    fileURL(a.id)
      .then((u) => {
        url = u;
        if (live) setSrc(u);
      })
      .catch(() => undefined);
    return () => {
      live = false;
      if (url) URL.revokeObjectURL(url);
    };
  }, [a.id]);
  return src ? <img src={src} alt="" className="h-full w-full object-cover" /> : <ImageIcon size={16} className="text-slate-400" />;
}

/** A file: images show a preview, a click opens or downloads it. */
export function FileChip({ a, onRemove, busy }: { a: Attachment; onRemove?: () => void; busy?: boolean }) {
  const { toast } = useStore();
  const [preview, setPreview] = useState("");
  const open = async () => {
    try {
      const url = await fileURL(a.id);
      if (isImage(a)) {
        setPreview(url);
        return;
      }
      const link = document.createElement("a");
      link.href = url;
      link.download = a.name;
      document.body.appendChild(link);
      link.click();
      link.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 30_000);
    } catch (e) {
      toast((e as Error).message, "error");
    }
  };
  return (
    <>
      <span className="group inline-flex max-w-full items-center gap-2 rounded-xl bg-white py-1 pl-1 pr-2 text-xs ring-1 ring-line transition hover:ring-slate-300" data-file={a.name}>
        <button type="button" onClick={() => void open()} className="flex min-w-0 items-center gap-2 text-left" title={`Apri ${a.name}`}>
          <span className="grid h-8 w-8 shrink-0 place-items-center overflow-hidden rounded-lg bg-canvas">
            {busy ? <Loader2 size={15} className="animate-spin text-slate-400" /> : isImage(a) ? <Thumb a={a} /> : <FileText size={16} className="text-volt-500" />}
          </span>
          <span className="min-w-0">
            <span className="block truncate font-semibold text-ink-900">{a.name}</span>
            <span className="block text-[10px] text-slate-400">{formatSize(a.size)}</span>
          </span>
        </button>
        {onRemove && (
          <button type="button" onClick={onRemove} className="rounded-md p-1 text-slate-400 hover:bg-rose-50 hover:text-breach" aria-label={`Togli ${a.name}`}>
            <X size={13} />
          </button>
        )}
      </span>
      {preview && (
        <div className="fixed inset-0 z-50 grid place-items-center bg-ink-950/80 p-4 backdrop-blur" onClick={() => (URL.revokeObjectURL(preview), setPreview(""))} role="dialog" aria-label={a.name}>
          <img src={preview} alt={a.name} className="max-h-[85vh] max-w-full rounded-2xl shadow-2xl" />
          <p className="mt-3 text-sm font-semibold text-white">{a.name}</p>
        </div>
      )}
    </>
  );
}

export function FileList({ files }: { files?: Attachment[] }) {
  if (!files || files.length === 0) return null;
  return (
    <div className="mt-2 flex flex-wrap gap-1.5">
      {files.map((a) => (
        <FileChip key={a.id} a={a} />
      ))}
    </div>
  );
}

/** A button that picks files and uploads them one by one. */
export function AttachButton({ ticketId, pending, onUploaded, children }: { ticketId: string; pending: boolean; onUploaded: (a: Attachment) => void; children?: ReactNode }) {
  const { toast } = useStore();
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(0);
  const upload = async (files: FileList | null) => {
    if (!files) return;
    for (const f of Array.from(files)) {
      if (f.size > 15 * 1024 * 1024) {
        toast(`${f.name} supera i 15 MB`, "error");
        continue;
      }
      setBusy((n) => n + 1);
      try {
        onUploaded(await api.upload(ticketId, f, pending));
      } catch (e) {
        toast((e as Error).message, "error");
      } finally {
        setBusy((n) => n - 1);
      }
    }
    if (input.current) input.current.value = "";
  };
  return (
    <>
      <input ref={input} type="file" multiple hidden onChange={(e) => void upload(e.target.files)} aria-label="Scegli file da allegare" />
      <button
        type="button"
        onClick={() => input.current?.click()}
        className="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-xs font-semibold text-slate-600 ring-1 ring-line transition hover:bg-canvas hover:text-ink-900"
      >
        {busy > 0 ? <Loader2 size={14} className="animate-spin" /> : <Paperclip size={14} />}
        {children ?? "Allega"}
      </button>
    </>
  );
}

/** Tags as chips, with suggestions from the tags in use. */
export function TagEditor({ tags, onChange }: { tags: string[]; onChange: (tags: string[]) => void }) {
  const [text, setText] = useState("");
  const [known, setKnown] = useState<string[]>([]);
  const [focus, setFocus] = useState(false);
  const staff = useIsStaff();
  useEffect(() => {
    if (!staff) return;
    api
      .tags()
      .then((l) => setKnown(l.map((x) => x.name)))
      .catch(() => setKnown([]));
  }, [staff]);
  const lower = tags.map((t) => t.toLowerCase());
  const hints = useMemo(
    () => known.filter((k) => !lower.includes(k.toLowerCase()) && k.toLowerCase().includes(text.trim().toLowerCase())).slice(0, 6),
    [known, lower, text],
  );
  const add = (t: string) => {
    const v = t.trim().replace(/[,;]/g, " ");
    if (!v || lower.includes(v.toLowerCase())) return setText("");
    onChange([...tags, v]);
    setText("");
  };
  return (
    <div className="relative">
      <div className="flex flex-wrap items-center gap-1.5 rounded-xl bg-white p-1.5 ring-1 ring-inset ring-line focus-within:ring-2 focus-within:ring-volt-500">
        {tags.map((t) => (
          <span key={t} className="inline-flex items-center gap-1 rounded-lg bg-volt-50 py-0.5 pl-2 pr-1 text-xs font-semibold text-volt-700">
            #{t}
            <button type="button" onClick={() => onChange(tags.filter((x) => x !== t))} className="rounded p-0.5 hover:bg-volt-100" aria-label={`Togli il tag ${t}`}>
              <X size={11} />
            </button>
          </span>
        ))}
        <input
          value={text}
          onChange={(e) => setText(e.target.value)}
          onFocus={() => setFocus(true)}
          onBlur={() => window.setTimeout(() => setFocus(false), 150)}
          onKeyDown={(e) => {
            if (e.key === "Enter" || e.key === ",") {
              e.preventDefault();
              add(text);
            } else if (e.key === "Backspace" && !text && tags.length) onChange(tags.slice(0, -1));
          }}
          placeholder={tags.length ? "" : "Aggiungi tag…"}
          aria-label="Nuovo tag"
          className="min-w-24 flex-1 border-0 bg-transparent px-1 py-0.5 text-sm focus:outline-none"
        />
      </div>
      {focus && hints.length > 0 && (
        <ul className="absolute z-20 mt-1 w-full overflow-hidden rounded-xl bg-white py-1 text-sm shadow-xl ring-1 ring-line">
          {hints.map((h) => (
            <li key={h}>
              <button type="button" onMouseDown={(e) => e.preventDefault()} onClick={() => add(h)} className="block w-full px-3 py-1.5 text-left hover:bg-canvas">
                #{h}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

/** Company of the ticket: a list of the customer companies. */
export function OrganizationSelect({ value, onChange, label = "Azienda cliente" }: { value: string; onChange: (v: string) => void; label?: string }) {
  const orgs = useOrganizations();
  return (
    <label className="block">
      <span className="mb-2 flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-400">
        <Building2 size={12} /> {label}
      </span>
      <select className={inputClass} value={value} onChange={(e) => onChange(e.target.value)} aria-label={label}>
        <option value="">Nessuna</option>
        {orgs
          .filter((o) => o.active || o.name === value)
          .map((o) => (
            <option key={o.id} value={o.name}>
              {o.name}
            </option>
          ))}
        {value && !orgs.some((o) => o.name === value) && <option value={value}>{value}</option>}
      </select>
    </label>
  );
}

const linkWord: Record<TicketLink["kind"], string> = { related: "Collegato", parent: "Padre", child: "Figlio" };

/** Links to other tickets, and the merge of a duplicate. */
export function LinksCard({ ticket, onChange }: { ticket: Ticket; onChange: (p: Promise<Ticket>, msg: string) => Promise<boolean> }) {
  const [key, setKey] = useState("");
  const [kind, setKind] = useState<TicketLink["kind"]>("related");
  const [merge, setMerge] = useState(false);
  const [into, setInto] = useState("");
  const links = ticket.links ?? [];
  const done = ticket.status === "closed" || !!ticket.mergedInto;
  return (
    <Card className="p-5">
      <p className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-400">
        <Link2 size={13} /> Ticket collegati
      </p>
      {links.length === 0 ? (
        <p className="mt-2 text-xs text-slate-500">Nessun collegamento. Collega duplicati, cause e attività figlie.</p>
      ) : (
        <ul className="mt-3 space-y-1.5" aria-label="Ticket collegati">
          {links.map((l) => (
            <li key={l.id} className="group flex items-center gap-2 rounded-xl bg-canvas px-2.5 py-2 text-sm">
              <span className="rounded-md bg-white px-1.5 py-0.5 text-[10px] font-bold uppercase text-slate-500 ring-1 ring-line">{linkWord[l.kind]}</span>
              <a href={`#/ticket/${l.id}`} className="min-w-0 flex-1 truncate">
                <span className="tabular font-bold text-slate-600">{l.key}</span> <span className="text-slate-700">{l.title}</span>
              </a>
              <StatusPill s={l.status} />
              <button onClick={() => void onChange(api.unlink(ticket.id, l.id), `Collegamento con ${l.key} tolto`)} className="rounded p-1 text-slate-400 hover:text-breach" aria-label={`Scollega ${l.key}`}>
                <X size={13} />
              </button>
            </li>
          ))}
        </ul>
      )}
      <form
        className="mt-3 flex gap-1.5"
        onSubmit={async (e) => {
          e.preventDefault();
          if (key.trim() && (await onChange(api.link(ticket.id, key.trim(), kind), `Collegato a ${key.trim().toUpperCase()}`))) setKey("");
        }}
      >
        <select value={kind} onChange={(e) => setKind(e.target.value as TicketLink["kind"])} aria-label="Tipo di collegamento" className="rounded-xl border-0 bg-white px-2 text-xs ring-1 ring-line">
          <option value="related">Collegato</option>
          <option value="parent">Padre di questo</option>
          <option value="child">Figlio di questo</option>
        </select>
        <input value={key} onChange={(e) => setKey(e.target.value)} placeholder="INC-12" aria-label="Codice del ticket da collegare" className={`${inputClass} !py-1.5`} />
        <button type="submit" className="rounded-xl bg-ink-950 px-3 text-xs font-bold text-white hover:bg-ink-900" aria-label="Collega">
          <Plus size={14} />
        </button>
      </form>
      {!done &&
        (merge ? (
          <form
            className="mt-3 animate-rise rounded-xl bg-amber-50 p-3 ring-1 ring-amber-200"
            onSubmit={async (e) => {
              e.preventDefault();
              const target = into.trim().toUpperCase();
              if (!target) return;
              const ok = await onChange(api.merge(ticket.id, target), `Unito a ${target}`);
              if (ok) go(`/ticket/${target}`);
            }}
          >
            <p className="text-xs font-semibold text-amber-900">Questo è un duplicato? Messaggi, file e collegamenti passano al ticket indicato e questo si chiude.</p>
            <div className="mt-2 flex gap-1.5">
              <input autoFocus value={into} onChange={(e) => setInto(e.target.value)} placeholder="Unisci a… (es. INC-12)" aria-label="Ticket in cui unire" className={`${inputClass} !py-1.5`} />
              <button type="submit" className="rounded-xl bg-amber-500 px-3 text-xs font-bold text-white hover:bg-amber-600">
                Unisci
              </button>
              <button type="button" onClick={() => setMerge(false)} className="px-1 text-xs font-semibold text-amber-800">
                Annulla
              </button>
            </div>
          </form>
        ) : (
          <button onClick={() => setMerge(true)} className="mt-3 inline-flex items-center gap-1.5 text-xs font-semibold text-slate-500 hover:text-ink-900">
            <Combine size={13} /> Unisci a un altro ticket
          </button>
        ))}
    </Card>
  );
}

/** Macros: one click changes several things of the ticket. */
export function MacroMenu({ ticket, onApply }: { ticket: Ticket; onApply: (p: Promise<Ticket>, msg: string) => Promise<boolean> }) {
  const [open, setOpen] = useState(false);
  const [list, setList] = useState<Macro[] | null>(null);
  useEffect(() => {
    if (open && list === null) api.macros().then(setList).catch(() => setList([]));
  }, [open, list]);
  return (
    <div className="relative">
      <button
        onClick={() => setOpen((o) => !o)}
        className="inline-flex items-center gap-1.5 rounded-xl bg-white px-3 py-2 text-xs font-bold text-ink-900 ring-1 ring-line transition hover:ring-slate-300"
        aria-expanded={open}
      >
        <Zap size={14} className="text-flare-500" /> Macro <ChevronDown size={13} />
      </button>
      {open && (
        <div className="absolute right-0 z-30 mt-1.5 w-72 overflow-hidden rounded-2xl bg-white shadow-2xl ring-1 ring-line">
          {list === null ? (
            <div className="ai-shimmer m-2 h-16 rounded-xl" />
          ) : list.length === 0 ? (
            <p className="p-4 text-xs text-slate-500">Nessuna macro. Gli amministratori le creano in Console admin → Risposte e macro.</p>
          ) : (
            <ul className="max-h-80 overflow-y-auto py-1">
              {list.map((m) => (
                <li key={m.id}>
                  <button
                    className="block w-full px-4 py-2.5 text-left hover:bg-canvas"
                    onClick={async () => {
                      setOpen(false);
                      await onApply(api.applyMacro(ticket.id, m.id), `Macro "${m.name}" applicata`);
                    }}
                  >
                    <span className="block text-sm font-semibold">{m.name}</span>
                    <span className="block truncate text-[11px] text-slate-500">{describeMacro(m)}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  );
}

export function describeMacro(m: Macro) {
  const a = m.actions;
  const parts: string[] = [];
  if (a.reply) parts.push("risponde");
  if (a.note) parts.push("nota");
  if (a.stage) parts.push(`fase ${a.stage}`);
  if (a.priority) parts.push(`P${a.priority}`);
  if (a.category) parts.push(a.category);
  if (a.assignee) parts.push(a.assignee === "me" ? "assegna a me" : `a ${a.assignee}`);
  if (a.addTags?.length) parts.push(a.addTags.map((t) => "#" + t).join(" "));
  if (a.removeTags?.length) parts.push("toglie " + a.removeTags.map((t) => "#" + t).join(" "));
  return parts.join(" · ");
}

/** Fills the placeholders of a canned response for this ticket. */
export function fillResponse(body: string, t: Ticket, agent: string) {
  const first = t.requester.split(/\s+/)[0] ?? "";
  const name = first && !first.includes("@") ? first : t.requester;
  return body
    .replaceAll("{{ticket.key}}", t.key)
    .replaceAll("{{ticket.title}}", t.title)
    .replaceAll("{{ticket.requester}}", t.requester)
    .replaceAll("{{requester.name}}", name)
    .replaceAll("{{ticket.organization}}", t.organization)
    .replaceAll("{{agent.name}}", agent);
}

let responseCache: Promise<CannedResponse[]> | null = null;
export function useResponses(enabled: boolean) {
  const [list, setList] = useState<CannedResponse[]>([]);
  const staff = useIsStaff();
  useEffect(() => {
    if (!enabled || !staff) return;
    responseCache ??= api.responses().catch(() => []);
    void responseCache.then(setList);
  }, [enabled, staff]);
  return list;
}

/** The canned responses, searchable, for the editor. */
export function ResponsePicker({ list, onPick }: { list: CannedResponse[]; onPick: (r: CannedResponse) => void }) {
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const shown = list.filter((r) => (r.name + " " + r.keyword + " " + r.body).toLowerCase().includes(q.toLowerCase())).slice(0, 8);
  return (
    <div className="relative">
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        className="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-xs font-semibold text-slate-600 ring-1 ring-line transition hover:bg-canvas hover:text-ink-900"
        aria-expanded={open}
      >
        <MessageSquareQuote size={14} /> Risposte pronte
      </button>
      {open && (
        <div className="absolute bottom-full left-0 z-30 mb-1.5 w-80 overflow-hidden rounded-2xl bg-white shadow-2xl ring-1 ring-line">
          <input autoFocus value={q} onChange={(e) => setQ(e.target.value)} placeholder="Cerca una risposta…" aria-label="Cerca una risposta pronta" className="w-full border-b border-line px-4 py-2.5 text-sm focus:outline-none" />
          {list.length === 0 ? (
            <p className="p-4 text-xs text-slate-500">Nessuna risposta pronta. Gli amministratori le creano in Console admin → Risposte e macro.</p>
          ) : (
            <ul className="max-h-72 overflow-y-auto py-1">
              {shown.map((r) => (
                <li key={r.id}>
                  <button
                    type="button"
                    className="block w-full px-4 py-2 text-left hover:bg-canvas"
                    onClick={() => {
                      onPick(r);
                      setOpen(false);
                      setQ("");
                    }}
                  >
                    <span className="flex items-center justify-between gap-2 text-sm font-semibold">
                      {r.name}
                      {r.keyword && <kbd className="rounded bg-canvas px-1.5 text-[10px] text-slate-500">::{r.keyword}</kbd>}
                    </span>
                    <span className="block truncate text-[11px] text-slate-500">{r.body}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  );
}

/** Where a message came from, when it is not the app. */
export function ChannelBadge({ channel }: { channel?: string }) {
  if (channel === "event")
    return (
      <span className="inline-flex items-center gap-1 rounded-full bg-rose-50 px-1.5 py-px text-[10px] font-bold text-rose-700 ring-1 ring-rose-100">
        <Siren size={10} /> allarme
      </span>
    );
  if (channel !== "email") return null;
  return (
    <span className="inline-flex items-center gap-1 rounded-full bg-sky-50 px-1.5 py-px text-[10px] font-bold text-sky-700 ring-1 ring-sky-100">
      <Mail size={10} /> email
    </span>
  );
}

export function TagList({ tags }: { tags: string[] }) {
  if (!tags.length) return null;
  return (
    <>
      {tags.map((t) => (
        <span key={t} className="inline-flex items-center gap-0.5 rounded-full bg-volt-50 px-1.5 py-px text-[10px] font-semibold text-volt-700">
          <Tag size={9} />
          {t}
        </span>
      ))}
    </>
  );
}

