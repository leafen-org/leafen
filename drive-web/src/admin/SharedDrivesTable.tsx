// The console's table of shared drives: a box to pick each and all, the columns
// chosen in its own menu — the unit and its path, the state, when and by whom a
// drive was made, what it uses against its limit, its items against the most a
// shared drive holds, and its ID to copy —, an actions button on each row, and
// its foot that goes a page at a time.
import { useState, type ReactNode } from "react";
import { copyText } from "@leafen/shared-web/copyText";
import { endOf } from "@leafen/shared-web/readingSides";
import { formatNumber, language, t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { Menu } from "../Menu";
import type { AdminDrive } from "./adminApi";
import { pageSizes } from "./parts";
import { unitAt, unitName, type AdminData, type Notify } from "./useAdmin";

/** The columns a person may hide, in their order. */
const columns = ["unit", "status", "path", "created", "creator", "usage", "usedShare", "limit", "itemLimit", "id"] as const;
type Column = (typeof columns)[number];
const heads: Record<Column, MessageKey> = {
  unit: "admin.drive.unit", status: "admin.drive.status", path: "admin.drive.path", created: "admin.drive.created", creator: "admin.drive.creator",
  usage: "admin.drive.usage", usedShare: "admin.drive.usedShare", limit: "admin.drive.limit", itemLimit: "admin.drive.itemLimit", id: "admin.drive.id",
};
/** The columns with a help mark beside their name, and what it says. */
const helps: Partial<Record<Column, MessageKey>> = { limit: "admin.drive.limitHelp", itemLimit: "admin.drive.itemLimitHelp", id: "admin.drive.idHelp" };

/** The most items a shared drive holds, as the drive keeps it (internal/drive/v3/crowd.go). */
const driveItemsMost = 1_000_000;
const hiddenKey = "leafen:drive:admin:shared-drive-columns";

/** Bytes as the table writes them: kilobytes whole, larger units to a tenth, with a space ("0 KB", "1.0 MB"). */
export function tableBytes(bytes: number): string {
  const units = ["MB", "GB", "TB"];
  if (bytes < 1024 ** 2) return `${formatNumber(Math.round(bytes / 1024))} KB`;
  let size = bytes / 1024 ** 2;
  let unit = 0;
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024;
    unit++;
  }
  return `${formatNumber(size, { minimumFractionDigits: 1, maximumFractionDigits: 1 })} ${units[unit]}`;
}

/** When a drive was made, as the table says it: hours ago within a day, else the date and time. */
function made(time: string): string {
  const ago = Date.now() - new Date(time).getTime();
  if (ago >= 0 && ago < 3_600_000) return t("admin.drive.minutesAgo", { count: Math.max(1, Math.floor(ago / 60_000)) });
  if (ago >= 0 && ago < 86_400_000) return t("admin.drive.hoursAgo", { count: Math.floor(ago / 3_600_000) });
  return new Date(time).toLocaleString(language(), { dateStyle: "medium", timeStyle: "medium" });
}

function readHidden(): Set<Column> {
  try {
    return new Set(JSON.parse(localStorage.getItem(hiddenKey) ?? "[]") as Column[]);
  } catch {
    return new Set();
  }
}

export function SharedDrivesTable({ data, drives, picked, pick, act, notify, bar }: {
  data: AdminData; drives: AdminDrive[]; picked: Set<string>; pick: (ids: Set<string>) => void;
  act: (drive: AdminDrive, at: DOMRect) => void; notify: Notify; bar: ReactNode;
}) {
  const [hidden, setHidden] = useState(readHidden);
  const [choosing, setChoosing] = useState<{ end: number; y: number } | null>(null);
  const [size, setSize] = useState(20);
  const [page, setPage] = useState(0);
  const last = Math.max(0, Math.ceil(drives.length / size) - 1);
  const at = Math.min(page, last);
  const shown = drives.slice(at * size, at * size + size);
  const seen = columns.filter((column) => !hidden.has(column));
  const all = shown.length > 0 && shown.every((drive) => picked.has(drive.id));
  const turn = (column: Column) => {
    const next = new Set(hidden);
    if (!next.delete(column)) next.add(column);
    setHidden(next);
    localStorage.setItem(hiddenKey, JSON.stringify([...next]));
  };
  const toggle = (id: string) => {
    const next = new Set(picked);
    if (!next.delete(id)) next.add(id);
    pick(next);
  };
  const cell = (drive: AdminDrive, column: Column) => {
    switch (column) {
      case "unit": return unitName(data, unitAt(data, drive.orgUnitPath));
      case "status": return t(drive.status === "ACTIVE" ? "admin.drive.active" : "admin.drive.deleted");
      case "path": return drive.orgUnitPath;
      case "created": return made(drive.createdTime);
      case "creator": return drive.createdBy;
      case "usage": return tableBytes(drive.usageBytes);
      case "usedShare": {
        if (!drive.limitBytes) return "";
        const share = Math.round((drive.usageBytes / drive.limitBytes) * 100);
        return <span className={share >= 100 ? "error-text" : undefined}>{share}%</span>;
      }
      case "limit": return drive.limitBytes ? tableBytes(drive.limitBytes) : "-";
      case "itemLimit": return `${Math.floor((drive.itemCount / driveItemsMost) * 100)}%`;
      case "id":
        return (
          <span className="ac-copy-id">
            {drive.id}
            <button className="icon-button small" title={t("admin.drive.copyId")} aria-label={t("admin.drive.copyId")}
              onClick={() => void copyText(drive.id).then((copied) => copied && notify(t("admin.drive.idCopied")))}><Icon name="copy" size={18} /></button>
          </span>
        );
    }
  };
  return (
    <div className="ac-sd-box">
      {bar}
      <div className="ac-wide">
        <table className="ac-table ac-sd-table">
          <thead>
            <tr>
              <th className="ac-pick"><input type="checkbox" checked={all} aria-label={t("admin.drive.pickAll")} disabled={!shown.length}
                onChange={() => pick(all ? new Set() : new Set(shown.map((drive) => drive.id)))} /></th>
              <th>{t("admin.drive.name")}</th>
              {seen.map((column) => (
                <th key={column}>
                  {t(heads[column])}
                  {helps[column] && <span className="ac-help" role="img" title={t(helps[column])} aria-label={t(helps[column])}><Icon name="help" size={18} /></span>}
                </th>
              ))}
              <th className="ac-row-acts">
                <button className="icon-button small" aria-haspopup="menu" title={t("admin.drive.columns")} aria-label={t("admin.drive.columns")} onClick={(event) => {
                  const box = event.currentTarget.getBoundingClientRect();
                  setChoosing({ end: endOf(box), y: box.bottom });
                }}><Icon name="grid" size={18} /></button>
              </th>
            </tr>
          </thead>
          <tbody>
            {shown.length === 0 && <tr><td colSpan={seen.length + 3} className="muted">{t("admin.drive.none")}</td></tr>}
            {shown.map((drive) => (
              <tr key={drive.id} className={picked.has(drive.id) ? "picked" : undefined}>
                <td className="ac-pick"><input type="checkbox" checked={picked.has(drive.id)} aria-label={t("admin.drive.pick", { name: drive.name })} onChange={() => toggle(drive.id)} /></td>
                <td><span className="ac-sd-name"><Icon name="sharedDrive" size={18} />{drive.name}</span></td>
                {seen.map((column) => <td key={column}>{cell(drive, column)}</td>)}
                <td className="ac-row-acts">
                  <button className="text-button ac-act" aria-haspopup="menu" aria-label={t("admin.moreFor", { name: drive.name })}
                    onClick={(event) => act(drive, event.currentTarget.getBoundingClientRect())}>{t("admin.drive.actions")}<Icon name="drop" size={20} /></button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="ac-foot">
        <label>{t("admin.page.rows")}
          <select value={size} onChange={(event) => (setSize(Number(event.target.value)), setPage(0))}>{pageSizes.map((each) => <option key={each}>{each}</option>)}</select>
        </label>
        <span>{t("admin.page.range", { total: drives.length, from: drives.length ? at * size + 1 : 0, to: at * size + shown.length })}</span>
        <button className="icon-button small ac-first" aria-label={t("admin.page.first")} disabled={at === 0} onClick={() => setPage(0)}><Icon name="left" size={18} /></button>
        <button className="icon-button small" aria-label={t("admin.page.previous")} disabled={at === 0} onClick={() => setPage(at - 1)}><Icon name="left" size={18} /></button>
        <button className="icon-button small" aria-label={t("admin.page.next")} disabled={at >= last} onClick={() => setPage(at + 1)}><Icon name="right" size={18} /></button>
      </div>
      {choosing && <Menu end={choosing.end} y={choosing.y} onClose={() => setChoosing(null)} label={t("admin.drive.columns")}
        items={columns.map((column) => ({ label: t(heads[column]), checked: !hidden.has(column), onSelect: () => turn(column) }))} />}
    </div>
  );
}
