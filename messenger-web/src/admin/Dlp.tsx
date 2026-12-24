// Data loss prevention: what the rules found, looked over, and the rules
// themselves.
import { useState } from "react";

import { sayCant, sayWhy } from "./adminCalls";
import { callMethod, list } from "./adminCalls";
import { AT, ChannelWordsOf } from "../channelMark";
import { Confirm, Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { useLive } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";

type Conditions = { kinds?: string[]; words?: string[]; patterns?: string[]; direct?: boolean };
type Rule = { id: string; name: string; conditions: Conditions; action: "alert" | "warn" | "tombstone"; notice?: string; is_enabled: boolean; alerts: number };
// What each action is called.
const ACTIONS: Record<Rule["action"], Word> = { alert: "dlpAlertOnly", warn: "dlpWarn", tombstone: "dlpHide" };
type Alert = {
  id: string; rule: string; user?: string; found: string; text?: string; action: string;
  channel?: string; channel_name?: string; channel_kind?: string; date_created: number; date_resolved: number;
  // The file or the canvas it was found in, and where a hidden file opens for administrators.
  file?: { id: string; title: string; name: string; kind: "file" | "canvas"; url_private_download?: string };
};

const KINDS: [string, Word][] = [["card", "dlpCard"], ["korean_id", "dlpKoreanId"], ["us_ssn", "dlpSsn"], ["iban", "dlpIban"], ["email", "dlpEmail"], ["aws_key", "dlpAws"], ["secret_key", "dlpSecret"]];
// What an alert is of: how it is seen while hidden, and deleted.
const SEEN: Record<string, Word> = { message: "dlpSeeWhole", file: "dlpSeeFile", canvas: "dlpSeeCanvas" };
const DROP: Record<string, Word> = { message: "dlpDelete", file: "dlpDeleteFile", canvas: "dlpDeleteCanvas" };
const DONE: Record<string, Word> = { restore: "dlpRestored", delete: "dlpDeleted", dismiss: "dlpDismissed" };

export default function Dlp(props: AdminShared) {
  const { t, names } = props;
  const [tab, setTab] = useState<"alerts" | "rules">("alerts");
  const [editing, setEditing] = useState<Rule | "new" | null>(null);
  const [dropping, setDropping] = useState<Rule | null>(null);
  const alerts = useRead<Alert>("alerts", async (cursor) => {
    const answer = await callMethod("admin.dlp.alerts.list", cursor ? { cursor } : {});
    return answer.ok ? { items: list<Alert>(answer, "alerts") ?? [], next: String((answer.response_metadata as { next_cursor?: string })?.next_cursor ?? "") } : { why: answer.error };
  });
  const rules = useRead<Rule>("rules", async () => {
    const answer = await callMethod("admin.dlp.rules.list");
    return answer.ok ? { items: list<Rule>(answer, "rules") ?? [], next: "" } : { why: answer.error };
  });
  useLive((event) => {
    if (event.type === "dlp_alert") (alerts.reload(), rules.reload());
  });
  const day = (at: number) => new Intl.DateTimeFormat(props.language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(at * 1000));
  const run = async (method: string, args: Record<string, string>) => {
    const answer = await callMethod(method, args);
    if (!answer.ok && answer.error === "alerts_waiting") sayCant(t("dlpAlertsWaiting"));
    else if (!answer.ok) sayWhy(answer.error);
    (alerts.reload(), rules.reload());
    return answer.ok;
  };
  const answer = (one: Alert, action: string, word: Word) => <button type="button" className="m-plain m-small" onClick={() => void run("admin.dlp.alerts.resolve", { alert_id: one.id, action })}>{t(word)}</button>;
  return (
    <>
      <AdminHead title={t("adminDlp")} help={t("adminDlpHelp")}><button type="button" className="m-green" onClick={() => setEditing("new")}>{t("dlpNew")}</button></AdminHead>
      <div className="m-tabs" role="tablist">
        {(["alerts", "rules"] as const).map((id) => <button key={id} type="button" role="tab" className="m-tab" aria-selected={tab === id} onClick={() => setTab(id)}>{t(id === "alerts" ? "dlpAlerts" : "dlpRules")}</button>)}
      </div>
      <div className="m-admin-table">
        {tab === "alerts" ? (
          <table>
            <thead><tr><th>{t("logWhen")}</th><th>{t("dlpRule")}</th><th>{t("logWho")}</th><th>{t("dlpWhere")}</th><th>{t("dlpFound")}</th><th /></tr></thead>
            <tbody>
              {alerts.items.map((one) => (
                <tr key={one.id} className={one.date_resolved ? "m-admin-gone" : undefined}>
                  <td>{day(one.date_created)}</td>
                  <td>{one.rule}</td>
                  <td>{one.user ? (names[one.user] ?? one.user) : ""}</td>
                  <td>{one.channel_kind === "im" || one.channel_kind === "mpim" ? t("directMessages") : one.channel_name
                    ? <ChannelWordsOf id={one.channel ?? ""} said={`#${AT}`} name={one.channel_name} known={one.channel_kind === "private"} /> : ""}</td>
                  <td>
                    {one.found}
                    {one.file && <div className="m-dim">{one.file.title || one.file.name}</div>}
                    {one.text && <details><summary>{t(SEEN[one.file?.kind ?? "message"]!)}</summary>{one.text}</details>}
                    {one.file?.url_private_download && <div><a href={one.file.url_private_download} download={one.file.name}>{t("dlpSeeFile")}</a></div>}
                  </td>
                  <td>
                    {one.date_resolved ? t(DONE[one.action] ?? "dlpDismissed") : (
                      <span className="m-app-buttons">
                        {one.action === "tombstone" ? answer(one, "restore", "dlpRestore") : answer(one, "dismiss", "dlpDismiss")}
                        {answer(one, "delete", DROP[one.file?.kind ?? "message"]!)}
                      </span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <table>
            <thead><tr><th>{t("holdName")}</th><th>{t("dlpAction")}</th><th>{t("dlpAlerts")}</th><th /></tr></thead>
            <tbody>
              {rules.items.map((one) => (
                <tr key={one.id} className={one.is_enabled ? undefined : "m-admin-gone"}>
                  <td>{one.name}{!one.is_enabled && <small className="m-dim"> {t("dlpOff")}</small>}</td>
                  <td>{t(ACTIONS[one.action] ?? "dlpAlertOnly")}</td>
                  <td>{one.alerts || ""}</td>
                  <td>
                    <span className="m-app-buttons">
                      <button type="button" className="m-plain m-small" onClick={() => setEditing(one)}>{t("edit")}</button>
                      <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={() => setDropping(one)}><I.Trash size={16} /></button>
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <ReadEnd t={t} read={tab === "alerts" ? alerts : rules} words={t(tab === "alerts" ? "dlpAlertsFailed" : "dlpRulesFailed")} />
        {tab === "alerts" && alerts.known && alerts.items.length === 0 && <p className="m-empty">{t("dlpNoAlerts")}</p>}
        {tab === "rules" && rules.known && rules.items.length === 0 && <p className="m-empty">{t("dlpNoRules")}</p>}
      </div>
      {editing && <RuleWindow {...props} rule={editing === "new" ? undefined : editing} onClose={() => setEditing(null)} onSaved={() => (setEditing(null), setTab("rules"), rules.reload())} />}
      {dropping && <Confirm t={t} danger title={t("dlpDropAsk", { name: dropping.name })} help={t("dlpDropHelp")} yes={t("delete")}
        onClose={() => setDropping(null)} onYes={() => (setDropping(null), void run("admin.dlp.rules.remove", { rule_id: dropping.id }))} />}
    </>
  );
}

const lines = (text: string) => text.split("\n").map((line) => line.trim()).filter(Boolean);

function RuleWindow(props: AdminShared & { rule?: Rule; onClose: () => void; onSaved: () => void }) {
  const { t, rule } = props;
  const was = rule?.conditions ?? {};
  const [name, setName] = useState(rule?.name ?? "");
  const [kinds, setKinds] = useState(was.kinds ?? []);
  const [words, setWords] = useState((was.words ?? []).join("\n"));
  const [patterns, setPatterns] = useState((was.patterns ?? []).join("\n"));
  const [direct, setDirect] = useState(Boolean(was.direct));
  const [action, setAction] = useState<Rule["action"]>(rule?.action ?? "alert");
  const [notice, setNotice] = useState(rule?.notice ?? "");
  const [on, setOn] = useState(rule?.is_enabled ?? true);
  const [why, setWhy] = useState("");
  const ready = name.trim() && (kinds.length > 0 || lines(words).length > 0 || lines(patterns).length > 0);
  const save = async () => {
    const answer = await callMethod("admin.dlp.rules.set", {
      ...(rule ? { rule_id: rule.id } : {}), name: name.trim(), action, ...(action === "warn" ? { notice: notice.trim() } : {}), is_enabled: String(on),
      conditions: JSON.stringify({ kinds, words: lines(words), patterns: lines(patterns), direct }),
    });
    if (answer.ok) props.onSaved();
    else setWhy(answer.error === "invalid_conditions" ? t("dlpBadPattern") : whyWords(t, answer.error));
  };
  return (
    <Over onClose={props.onClose}>
      <form className="m-modal m-channel-rules" role="dialog" aria-label={t(rule ? "edit" : "dlpNew")} onClick={(event) => event.stopPropagation()} onSubmit={(event) => (event.preventDefault(), void save())}>
        <div className="m-dialog-head">
          <h2>{rule ? rule.name : t("dlpNew")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        {why && <p className="m-kit-wrong" role="alert">{why}</p>}
        <label className="m-app-field"><span>{t("holdName")}</span><input autoFocus maxLength={100} value={name} onChange={(event) => setName(event.target.value)} /></label>
        <fieldset className="m-kit-options m-dlp-kinds">
          <legend>{t("dlpLooksFor")}</legend>
          {KINDS.map(([id, word]) => (
            <label key={id}>
              <input type="checkbox" checked={kinds.includes(id)}
                onChange={(event) => setKinds(event.target.checked ? [...kinds, id] : kinds.filter((one) => one !== id))} />
              <span>{t(word)}</span>
            </label>
          ))}
        </fieldset>
        <label className="m-app-field"><span>{t("dlpWords")}</span><textarea className="m-app-manifest" rows={2} value={words} onChange={(event) => setWords(event.target.value)} /></label>
        <label className="m-app-field"><span>{t("dlpPatterns")}</span><textarea className="m-app-manifest" rows={2} spellCheck={false} value={patterns} onChange={(event) => setPatterns(event.target.value)} /></label>
        <fieldset className="m-kit-options">
          <legend>{t("dlpWhen")}</legend>
          <label><input type="radio" name="action" checked={action === "alert"} onChange={() => setAction("alert")} /><span>{t("dlpAlertOnly")}</span></label>
          <label><input type="radio" name="action" checked={action === "warn"} onChange={() => setAction("warn")} /><span>{t("dlpWarn")}<small>{t("dlpWarnHelp")}</small></span></label>
          <label><input type="radio" name="action" checked={action === "tombstone"} onChange={() => setAction("tombstone")} /><span>{t("dlpHide")}<small>{t("dlpHideHelp")}</small></span></label>
        </fieldset>
        {action === "warn" && (
          <label className="m-app-field">
            <span>{t("dlpNotice")}</span>
            <textarea className="m-app-manifest" rows={3} maxLength={1000} placeholder={t("dlpNoticeDefault")} value={notice} onChange={(event) => setNotice(event.target.value)} />
          </label>
        )}
        <div className="m-kit-options">
          <label><input type="checkbox" checked={direct} onChange={(event) => setDirect(event.target.checked)} /><span>{t("dlpDirect")}</span></label>
          <label><input type="checkbox" checked={on} onChange={(event) => setOn(event.target.checked)} /><span>{t("dlpOn")}</span></label>
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!ready}>{t("save")}</button>
        </div>
      </form>
    </Over>
  );
}
