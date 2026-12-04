import { AppWindow, Box, Briefcase, Cloud, Database, HardDrive, Laptop, Monitor, Network, Printer, Server, Smartphone, Tablet, Car, Armchair, Keyboard, Cpu, type LucideIcon } from "lucide-react";
import type { AssetCategory, AssetStatus, CIStatus, CIType, Environment, RelationKind, Warranty } from "./api";
import { Pill } from "./ui";

export const ciTypes: { id: CIType; label: string; icon: LucideIcon; color: string }[] = [
  { id: "service", label: "Servizio di business", icon: Briefcase, color: "#ff5b2e" },
  { id: "application", label: "Applicazione", icon: AppWindow, color: "#7a5af8" },
  { id: "server", label: "Server", icon: Server, color: "#3d5afe" },
  { id: "database", label: "Database", icon: Database, color: "#06aed4" },
  { id: "network", label: "Rete", icon: Network, color: "#12b76a" },
  { id: "storage", label: "Storage", icon: HardDrive, color: "#0e9384" },
  { id: "workstation", label: "Postazione", icon: Monitor, color: "#f79009" },
  { id: "printer", label: "Stampante", icon: Printer, color: "#ff2e7e" },
  { id: "cloud", label: "Cloud", icon: Cloud, color: "#2e90fa" },
  { id: "other", label: "Altro", icon: Box, color: "#8a92b2" },
];
export const ciType = (t: CIType) => ciTypes.find((x) => x.id === t) ?? ciTypes[ciTypes.length - 1]!;

export const ciStatusLabel: Record<CIStatus, string> = { planned: "Pianificato", active: "Attivo", maintenance: "In manutenzione", retired: "Dismesso" };
const ciStatusTone: Record<CIStatus, string> = {
  planned: "bg-volt-50 text-volt-700 ring-volt-100",
  active: "bg-emerald-50 text-emerald-700 ring-emerald-100",
  maintenance: "bg-amber-50 text-amber-700 ring-amber-200",
  retired: "bg-slate-100 text-slate-500 ring-slate-200",
};
export const CIStatusPill = ({ s }: { s: CIStatus }) => <Pill className={ciStatusTone[s]}>{ciStatusLabel[s]}</Pill>;

export const envLabel: Record<Environment, string> = { production: "Produzione", staging: "Pre-produzione", test: "Test", development: "Sviluppo" };
export const critLabel: Record<number, string> = { 1: "Critica", 2: "Alta", 3: "Media", 4: "Bassa" };
export const CritPill = ({ c }: { c: number }) => (
  <Pill className={c === 1 ? "bg-breach text-white ring-breach" : c === 2 ? "bg-flare-500 text-white ring-flare-500" : c === 3 ? "bg-volt-50 text-volt-700 ring-volt-100" : "bg-slate-100 text-slate-600 ring-slate-200"}>
    C{c} · {critLabel[c]}
  </Pill>
);

/** How a relation reads from its source and from its target. */
export const relationLabel: Record<RelationKind, { out: string; in: string }> = {
  depends_on: { out: "dipende da", in: "è richiesto da" },
  runs_on: { out: "gira su", in: "esegue" },
  hosted_on: { out: "è ospitato su", in: "ospita" },
  uses: { out: "usa", in: "è usato da" },
  connects_to: { out: "è collegato a", in: "collega" },
};

export const assetCategories: { id: AssetCategory; label: string; icon: LucideIcon }[] = [
  { id: "laptop", label: "Portatile", icon: Laptop },
  { id: "desktop", label: "Desktop", icon: Cpu },
  { id: "monitor", label: "Monitor", icon: Monitor },
  { id: "phone", label: "Telefono", icon: Smartphone },
  { id: "tablet", label: "Tablet", icon: Tablet },
  { id: "server", label: "Server", icon: Server },
  { id: "network", label: "Apparato di rete", icon: Network },
  { id: "printer", label: "Stampante", icon: Printer },
  { id: "peripheral", label: "Periferica", icon: Keyboard },
  { id: "vehicle", label: "Veicolo", icon: Car },
  { id: "furniture", label: "Arredo", icon: Armchair },
  { id: "other", label: "Altro", icon: Box },
];
export const assetCategory = (c: AssetCategory) => assetCategories.find((x) => x.id === c) ?? assetCategories[assetCategories.length - 1]!;

export const assetStatusLabel: Record<AssetStatus, string> = {
  ordered: "Ordinato",
  in_stock: "In magazzino",
  in_use: "In uso",
  in_repair: "In riparazione",
  retired: "Dismesso",
  disposed: "Smaltito",
};
const assetStatusTone: Record<AssetStatus, string> = {
  ordered: "bg-volt-50 text-volt-700 ring-volt-100",
  in_stock: "bg-slate-100 text-slate-600 ring-slate-200",
  in_use: "bg-emerald-50 text-emerald-700 ring-emerald-100",
  in_repair: "bg-amber-50 text-amber-700 ring-amber-200",
  retired: "bg-slate-100 text-slate-500 ring-slate-200",
  disposed: "bg-slate-100 text-slate-400 ring-slate-200",
};
export const AssetStatusPill = ({ s }: { s: AssetStatus }) => <Pill className={assetStatusTone[s]}>{assetStatusLabel[s]}</Pill>;

export const warrantyLabel: Record<Warranty, string> = { valid: "In garanzia", expiring: "Garanzia in scadenza", expired: "Garanzia scaduta", none: "Garanzia non indicata" };
export const WarrantyPill = ({ w }: { w: Warranty }) =>
  w === "expiring" ? (
    <Pill className="bg-amber-50 text-amber-700 ring-amber-200">{warrantyLabel[w]}</Pill>
  ) : w === "expired" ? (
    <Pill className="bg-rose-50 text-rose-700 ring-rose-200">{warrantyLabel[w]}</Pill>
  ) : null;

export const euro = (v: number) => new Intl.NumberFormat("it-IT", { style: "currency", currency: "EUR", maximumFractionDigits: 0 }).format(v);
export const day = (iso: string) => (iso ? new Intl.DateTimeFormat("it-IT", { dateStyle: "medium" }).format(new Date(iso + "T12:00:00")) : "");

/** Reads the query string of the current hash route, e.g. #/kb/nuovo?ticket=… */
export const hashParams = () => new URLSearchParams(window.location.hash.split("?")[1] ?? "");
