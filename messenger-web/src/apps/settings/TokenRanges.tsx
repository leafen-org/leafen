// Restrict API Token Usage, on the OAuth & Permissions page: the addresses and
// ranges the app's OAuth tokens may be used from, each shown with the addresses
// it covers, added or changed one at a time in CIDR notation and saved
// together.
import { useState } from "react";

import { callMethod } from "../../api";
import { GuideLink } from "../../guide";
import * as I from "../../icons";
import { Part, type PageProps } from "./parts";

/** How many an app may list. */
const MOST = 20;

/** An address or a range in CIDR notation: IPv4, or IPv6, which a Leafen
 * server is reached over too. */
export function isRange(written: string): boolean {
  const [address, bits, more] = written.trim().split("/");
  if (more !== undefined || !address) return false;
  const v4 = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(address);
  const most = v4 ? 32 : 128;
  if (v4 ? v4.slice(1).some((part) => Number(part) > 255) : !/^[0-9a-fA-F:]+$/.test(address) || !address.includes(":") || (address.match(/::/g) ?? []).length > 1) return false;
  return bits === undefined || (/^\d{1,3}$/.test(bits) && Number(bits) <= most);
}

/** The first and last IPv4 addresses a range covers. */
export function covers(written: string): string {
  const [address, bits = "32"] = written.trim().split("/");
  const parts = address.split(".").map(Number);
  if (parts.length !== 4) return "";
  const number = parts.reduce((all, part) => all * 256 + part, 0);
  const size = 2 ** (32 - Number(bits));
  const first = Math.floor(number / size) * size;
  const dotted = (value: number) => [24, 16, 8, 0].map((shift) => Math.floor(value / 2 ** shift) % 256).join(".");
  return `${dotted(first)} - ${dotted(first + size - 1)}`;
}

export function TokenRanges(props: PageProps) {
  const { t, app } = props;
  const saved = (app as typeof app & { ip_ranges?: string[] }).ip_ranges ?? [];
  const [ranges, setRanges] = useState<string[]>(saved);
  // The one being written: at its place in the list, or -1 for a new one.
  const [editing, setEditing] = useState<{ at: number; typed: string } | null>(null);
  const [going, setGoing] = useState(false);
  const [failed, setFailed] = useState(false);
  // What is written is read as it is typed: Add waits for a range.
  const wrong = Boolean(editing && editing.typed.trim() && !isRange(editing.typed));
  const done = () => {
    if (!editing || !editing.typed.trim() || wrong) return;
    const typed = editing.typed.trim();
    setRanges(editing.at < 0 ? [...ranges, typed] : ranges.map((one, at) => (at === editing.at ? typed : one)));
    setEditing(null);
  };
  const save = async () => {
    setGoing(true);
    setFailed(false);
    const answer = await callMethod("apps.settings.update", { app_id: app.id, ip_ranges: ranges.join(",") });
    setGoing(false);
    // Refused, it says so above the part, and keeps what was written.
    if (!answer.ok) return setFailed(true);
    void props.reload();
  };
  const field = editing && (
    <div className="m-app-range-edit">
      <div className="m-app-range-field">
        <input autoFocus aria-label={t("appIpAddress")} value={editing.typed} placeholder={t("appIpPlaceholder")} aria-invalid={wrong}
          onChange={(event) => setEditing({ ...editing, typed: event.target.value })} />
        {wrong && <small className="m-app-range-wrong">{t("appIpUseCidr")}</small>}
      </div>
      <button type="button" className="m-plain m-small" aria-label={t(editing.at < 0 ? "appIpCancelAdd" : "appIpCancelEdit")} onClick={() => setEditing(null)}>{t("cancel")}</button>
      <button type="button" className="m-green m-small" disabled={!editing.typed.trim() || wrong} aria-label={t(editing.at < 0 ? "appIpAddOne" : "appIpDoneEdit")} onClick={done}>
        {t(editing.at < 0 ? "add" : "done")}
      </button>
    </div>
  );
  return (
    <>
      {failed && <p className="m-app-range-failed" role="alert"><I.Warning size={16} /> {t("appIpFailed")}</p>}
      <Part title={t("appIpRestrict")} help={<>{t("appIpRestrictHelp")} <GuideLink to="apps-and-bots">{t("appIpLearnMore")}</GuideLink></>}>
        <h3 className="m-app-ranges-head">{t("appIpAllowed")}</h3>
        {ranges.length === 0 && !editing && <p className="m-app-ranges-none">{t("appIpNone")}</p>}
        <ul className="m-app-ranges">
          {ranges.map((one, at) => (editing?.at === at ? <li key={at}>{field}</li> : (
            <li key={at}>
              <span>{one}{covers(one) && <small>{covers(one)}</small>}</span>
              <button type="button" className="m-icon-button" aria-label={t("appIpEdit")} disabled={Boolean(editing)}
                onClick={() => setEditing({ at, typed: one })}><I.Edit size={14} /></button>
              <button type="button" className="m-icon-button" aria-label={t("appIpDelete")} disabled={Boolean(editing)}
                onClick={() => setRanges(ranges.filter((_, other) => other !== at))}><I.Trash size={14} /></button>
            </li>
          )))}
          {editing?.at === -1 && <li>{field}</li>}
        </ul>
        <div className="m-app-buttons m-app-ranges-buttons">
          <button type="button" className="m-plain" disabled={Boolean(editing) || ranges.length >= MOST} onClick={() => setEditing({ at: -1, typed: "" })}>{t("appIpAdd")}</button>
          <button type="button" className="m-green" disabled={Boolean(editing) || going} onClick={() => void save()}>{t("appIpSave")}</button>
        </div>
      </Part>
    </>
  );
}
