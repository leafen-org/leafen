// A conversation's "메시지 내역" in its details' Settings, as Slack's: shown
// to whoever the workspace's retention override lets set it, with what it
// keeps now and Edit — the workspace's setting, all messages, or messages
// deleted after a period, said in the conversation once saved.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { Over } from "./Confirm";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import type { Words } from "./words";

type History = { custom: boolean; days: number; workspaceDays: number };
type Choice = "default" | "all" | "days";

export function MessageHistory(o: { t: Words; channel: string }) {
  const { t } = o;
  const [history, setHistory] = useState<History | null>(null);
  const [editing, setEditing] = useState(false);
  const load = () => {
    void callMethod("conversations.retention.info", { channel: o.channel }).then((answer) => {
      setHistory(answer.ok && answer.can_edit
        ? { custom: Boolean(answer.is_custom), days: Number(answer.duration_days) || 0, workspaceDays: Number(answer.workspace_duration_days) || 0 }
        : null);
    });
  };
  useEffect(load, [o.channel]);
  if (!history) return null;
  const said = (days: number) => (days > 0 ? t("historyDaysSaid", { count: days }) : t("historyKeptForGood"));
  return (
    <>
      <div className="m-card">
        <div className="m-card-row">
          <div>
            <strong>{t("historyRow")}</strong>
            <p>{history.custom ? said(history.days) : t("historyDefault", { when: said(history.workspaceDays) })}</p>
          </div>
          <button type="button" className="m-link-button" onClick={() => setEditing(true)}>{t("edit")}</button>
        </div>
      </div>
      {editing && (
        <Over onClose={() => setEditing(false)}>
          <HistoryDialog t={t} channel={o.channel} history={history} said={said} onClose={() => setEditing(false)}
            onSaved={() => { setEditing(false); load(); }} />
        </Over>
      )}
    </>
  );
}

function HistoryDialog(o: { t: Words; channel: string; history: History; said: (days: number) => string; onClose: () => void; onSaved: () => void }) {
  const { t, history } = o;
  const [choice, setChoice] = useState<Choice>(!history.custom ? "default" : history.days > 0 ? "days" : "all");
  const [days, setDays] = useState(history.custom && history.days > 0 ? history.days : 30);
  const [refusal, setRefusal] = useState("");
  return (
    <form
      className="m-modal m-edit-dialog"
      role="dialog"
      aria-label={t("historyTitle")}
      onClick={(event) => event.stopPropagation()}
      onSubmit={async (event) => {
        event.preventDefault();
        const args: Record<string, string> = choice === "default" ? { channel: o.channel, use_default: "true" } : { channel: o.channel, duration_days: String(choice === "all" ? 0 : days) };
        const answer = await callMethod("conversations.retention.set", args);
        if (answer.ok) o.onSaved();
        else setRefusal(whyWords(t, answer.error));
      }}
    >
      <div className="m-dialog-head">
        <h2>{t("historyTitle")}</h2>
        <button type="button" className="m-icon-button" aria-label={t("close")} onClick={o.onClose}>
          <I.Close size={18} />
        </button>
      </div>
      <p className="m-dim">{t("historyHelp")}</p>
      <div className="m-setting-choices" role="radiogroup">
        {([["default", t("historyDefault", { when: o.said(history.workspaceDays) })], ["all", t("historyKeepAll")], ["days", t("historyAfter")]] as [Choice, string][]).map(([value, label]) => (
          <label key={value}>
            <input type="radio" name="message-history" checked={choice === value} onChange={() => setChoice(value)} />
            <span><strong>{label}</strong></span>
          </label>
        ))}
      </div>
      {choice === "days" && (
        <label className="m-setting-line">
          <input type="number" min={1} max={36500} value={days} aria-label={t("historyAfter")}
            onChange={(event) => setDays(Math.max(1, Number(event.target.value) || 1))} />
          <span>{t("setRetentionDays")}</span>
        </label>
      )}
      {refusal && <p className="m-start-error">{refusal}</p>}
      <div className="m-modal-buttons">
        <button type="button" className="m-plain" onClick={o.onClose}>{t("cancel")}</button>
        <button type="submit" className="m-green">{t("historySave")}</button>
      </div>
    </form>
  );
}
