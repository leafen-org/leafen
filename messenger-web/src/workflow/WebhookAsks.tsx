// What a start from a web request asks ("웹후크에서"): its data variables —
// each a line of its key with ✎, set up one at a time in a box of its key and
// data type ("변수 설정", kept with "완료", taken away with "삭제") —, the body
// a request sends as an example once there is one, how to keep its address, and
// the address once it is saved. While a variable not yet kept has a key, the
// window's button waits for it (onHeld).
import { useEffect, useState } from "react";
import { copyText } from "@leafen/shared-web/copyText";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { sayDone } from "../act";
import * as I from "../icons";
import type { Word } from "../words";
import { useKnown } from "./context";
import type { Variable } from "./model";
import "./webhook.css";

// The data types, in their order. A type kept from before (a number, true or
// false) still shows as it is where a variable has it.
const TYPES: [string, Word][] = [["text", "wfTypeText"], ["channel", "wfTypeChannelId"], ["user", "wfTypeUserId"], ["email", "wfTypeUserEmail"]];
const BEFORE: [string, Word][] = [["number", "wfTypeNumber"], ["boolean", "wfTypeBoolean"]];
// A key is letters, numbers, hyphens and underscores.
const KEY = /^[A-Za-z0-9_-]+$/;
export const MOST_VARIABLES = 20;

// The variable being set up: a new one (at null) or the one at its place.
type Editing = { at: number | null; key: string; type: string };

export function WebhookAsks(props: {
  variables: Variable[]; address?: string; unread?: boolean; onRenew?: () => Promise<void>;
  onChange: (variables: Variable[]) => void; onHeld?: (held: boolean) => void;
}) {
  const { t } = useKnown();
  const { variables, address } = props;
  const [editing, setEditing] = useState<Editing | null>(null);
  // Made anew by the server first, as a secret is: the press shows at once, the new address as it answers.
  const [renewing, setRenewing] = useState(false);
  const held = Boolean(editing && editing.at === null && editing.key);
  useEffect(() => props.onHeld?.(held), [held]);
  const renew = () => {
    if (renewing || !props.onRenew) return;
    setRenewing(true);
    void props.onRenew().finally(() => setRenewing(false));
  };
  // The variables as they read now, the one being set up as it is so far.
  const shown = editing === null ? variables
    : editing.at === null ? [...variables, { key: editing.key, type: editing.type }]
    : variables.map((one, at) => (at === editing.at ? { key: editing.key, type: editing.type } : one));
  const example = (type: string) => (type === "number" ? 1 : type === "boolean" ? true : type === "user" ? "U123456789" : type === "channel" ? "C123456789" : type === "email" ? "example@example.com" : t("wfSampleText"));
  const body = JSON.stringify(Object.fromEntries(shown.map((one) => [one.key, example(one.type)])), null, 2);
  const box = editing && (
    <VariableBox editing={editing} taken={variables.filter((_, at) => at !== editing.at).map((one) => one.key)} onEdit={setEditing}
      onDone={() => {
        const kept = { key: editing.key, type: editing.type };
        props.onChange(editing.at === null ? [...variables, kept] : variables.map((one, at) => (at === editing.at ? kept : one)));
        setEditing(null);
      }}
      onDelete={() => {
        if (editing.at !== null) props.onChange(variables.filter((_, at) => at !== editing.at));
        setEditing(null);
      }} />
  );
  return (
    <>
      <div className="m-wf-hook-variables">
        <h3>{t("wfDataVariables")}</h3>
        <p>{t("wfDataVariablesAbout")}</p>
        {variables.map((variable, at) => (editing?.at === at ? <div key={at}>{box}</div> : (
          <div key={at} className="m-wf-hook-variable">
            <span aria-hidden="true">{"{ }"}</span>
            <span>{variable.key}</span>
            <button type="button" className="m-wf-hook-edit" aria-label={t("wfEditVariable", { key: variable.key })} title={t("wfEditVariable", { key: variable.key })}
              aria-disabled={editing !== null || undefined} onClick={() => editing === null && setEditing({ at, key: variable.key, type: variable.type })}><I.Edit size={16} /></button>
          </div>
        )))}
        {editing?.at === null && box}
        {shown.length < MOST_VARIABLES && (
          <button type="button" className="m-outline m-small m-wf-hook-set" aria-disabled={editing !== null || undefined}
            onClick={() => editing === null && setEditing({ at: null, key: "", type: "text" })}>{t("wfSetUpVariables")}</button>
        )}
      </div>
      {shown.length > 0 && (
        <div className="m-wf-hook-example">
          <h3>{t("wfExampleBody")}</h3>
          <div className="m-wf-hook-body">
            <pre>{body}</pre>
            <button type="button" className="m-outline m-small" aria-label={t("wfCopyExampleBody")}
              onClick={() => void copyText(body).then((copied) => copied && sayDone(t("copied")))}>{t("copy")}</button>
          </div>
          <small><JsonOnly /></small>
        </div>
      )}
      <p className="m-wf-note m-wf-hook-note"><I.Info size={16} /> {t("wfKeepAddress")}</p>
      <div className="m-wf-field">
        <span>{t("wfWebAddress")}</span>
        {address ? (
          <div className="m-wf-row">
            <input readOnly value={address} aria-label={t("wfWebAddress")} onFocus={(event) => event.target.select()} />
            <button type="button" className="m-plain" onClick={() => void copyText(address).then((copied) => copied && sayDone(t("linkCopied")))}>{t("copyLink")}</button>
          </div>
        ) : <p className="m-wf-hook-later">{t(props.unread ? "wfAddressUnread" : "wfAddressLater")}</p>}
        {props.onRenew && (address || props.unread) && (
          <button type="button" className="m-wf-renew" aria-busy={renewing || undefined} aria-disabled={renewing || undefined} onClick={renew}>{t("wfRenewAddress")}</button>
        )}
      </div>
    </>
  );
}

/** One variable being set up: its key, said wrong at once when it has more
 * than a key may, and its data type; "완료" keeps it once its key is one. */
function VariableBox(props: { editing: Editing; taken: string[]; onEdit: (next: Editing) => void; onDone: () => void; onDelete: () => void }) {
  const { t } = useKnown();
  const { editing } = props;
  const wrong = editing.key !== "" && !KEY.test(editing.key);
  const keeps = KEY.test(editing.key) && !props.taken.includes(editing.key);
  const types = [...TYPES, ...BEFORE.filter(([type]) => type === editing.type)];
  return (
    <div className="m-wf-hook-box">
      <label className="m-wf-field" aria-invalid={wrong || undefined}>
        <span>{t("wfKey")}</span>
        <input autoFocus value={editing.key} maxLength={60} placeholder={t("wfKeyExample")} onChange={(event) => props.onEdit({ ...editing, key: event.target.value })}
          onKeyDown={(event) => event.key === "Enter" && keeps && (event.preventDefault(), props.onDone())} />
        {wrong && <small className="m-wf-said" role="alert"><I.Warning size={14} /> {t("wfKeyRule")}</small>}
      </label>
      <label className="m-wf-field">
        <span>{t("wfDataType")}</span>
        <select value={editing.type} onChange={(event) => props.onEdit({ ...editing, type: event.target.value })}>
          {types.map(([type, word]) => <option key={type} value={type}>{t(word)}</option>)}
        </select>
      </label>
      <div className="m-wf-hook-box-buttons">
        <button type="button" className="m-red m-small-red" aria-label={editing.at === null ? t("delete") : t("wfDeleteVariable", { key: editing.key })} onClick={props.onDelete}>{t("delete")}</button>
        <button type="button" className="m-outline m-small" disabled={!keeps} onClick={props.onDone}>{t("doneWord")}</button>
      </div>
    </div>
  );
}

// "콘텐츠 유형은 application/json이어야 합니다.", its type in bold.
function JsonOnly() {
  const { t } = useKnown();
  return <>{sentencePlaces({ type: <strong>application/json</strong> }, (at) => t("wfJsonOnly", at))}</>;
}
