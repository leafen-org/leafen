// A column's window, as Slack's: a new one's is a small window under the
// list's + — "필드 유형" chosen from a dropdown (the info fields last, under
// their own head), then its name and its settings; a select's choices and
// their colors, a number's decimals, a rating's sign — the same for one
// there, in a window of its own.
import { useState } from "react";

import { Over } from "../Confirm";
import * as I from "../icons";
import { Catch, Under } from "../Under";
import type { Word, Words } from "../words";
import { HOLDS, many, type Choice, type Column, type Options } from "./model";

// The kinds in Slack's order, each with its word and sign.
export const KINDS: [string, Word, typeof I.Thread][] = [
  ["text", "fieldText", I.Formatting],
  ["number", "fieldNumber", I.Hash],
  ["select", "fieldSelect", I.Caret],
  ["date", "fieldDate", I.Calendar],
  ["user", "fieldPerson", I.Person],
  ["attachment", "fieldFile", I.Files],
  ["checkbox", "fieldCheckbox", I.Checklist],
  ["email", "fieldEmail", I.Envelope],
  ["phone", "fieldPhone", I.Phone],
  ["channel", "fieldChannel", I.Hash],
  ["rating", "fieldRating", I.Star],
  ["message", "fieldMessage", I.Thread],
  ["link", "fieldLink", I.LinkIcon],
  ["vote", "fieldVote", I.CheckCircle],
  ["canvas", "fieldCanvas", I.Canvas],
  ["created_time", "fieldCreatedTime", I.Clock],
  ["last_edited_time", "fieldEditedTime", I.Clock],
  ["created_by", "fieldCreatedBy", I.Person],
  ["last_edited_by", "fieldEditedBy", I.Person],
];
// The kinds Slack's dropdown puts under "정보 필드", and what it calls them there.
const INFO: Record<string, Word> = { created_time: "fieldCreatedTime", last_edited_time: "fieldEditedTime", created_by: "fieldCreatedByPick", last_edited_by: "fieldEditedByPick" };
export const iconOf = (column: Column) =>
  column.type === "todo_completed"
    ? I.CheckCircle
    : column.type.startsWith("todo_a") || column.type === "assignee"
      ? I.Person
      : column.type.includes("date") ? I.Calendar : (KINDS.find(([kind]) => kind === column.type)?.[2] ?? (column.type === "multi_select" ? I.Caret : I.Formatting));
const COLORS = ["gray", "red", "orange", "yellow", "green", "cyan", "blue", "indigo", "purple", "pink", "brown"];

export function FieldDialog(props: { t: Words; column?: Column; anchored?: boolean; onClose: () => void; onSave: (column: Partial<Column>) => Promise<boolean> }) {
  const { t, column } = props;
  const [type, setType] = useState(column?.type ?? "");
  const [name, setName] = useState(column?.name ?? "");
  const [options, setOptions] = useState<Options>(column?.options ?? {});
  const [choices, setChoices] = useState<Choice[]>(column?.options?.choices ?? [{ value: "", label: "", color: "gray" }]);
  const [going, setGoing] = useState(false);
  const holds = HOLDS[type];
  const several = many({ ...(column as Column), type, options });
  const save = async () => {
    if (!type) return;
    setGoing(true);
    const kept: Options = { ...options };
    if (holds === "select") kept.choices = choices.filter((choice) => choice.label.trim());
    const went = await props.onSave({ ...(column ? { id: column.id } : {}), type, name: name.trim() || t(KINDS.find(([kind]) => kind === type)?.[1] ?? "fieldText"), options: kept });
    setGoing(false);
    if (went) props.onClose();
  };
  const title = t(column ? "editField" : "newField");
  const body = (
    <>
      <strong className="m-field-label">{t("fieldKind")}</strong>
      <KindPick t={t} type={type} fixed={Boolean(column)} onPick={setType} />
      {type && (
        <>
          <div className="m-menu-line" role="separator" />
          <label className="m-field-name">
            <strong className="m-field-label">{t("fieldName")}</strong>
            <input
              autoFocus
              maxLength={255}
              value={name}
              placeholder={t("fieldNameOptional")}
              onChange={(event) => setName(event.target.value)}
              onKeyDown={(event) => event.key === "Enter" && !event.nativeEvent.isComposing && void save()}
            />
          </label>
            {holds === "select" && (
              <div className="m-field-choices">
                <strong>{t("choicesWord")}</strong>
                {choices.map((choice, at) => {
                  const set = (next: Partial<Choice>) => setChoices((now) => now.map((one, index) => (index === at ? { ...one, ...next } : one)));
                  return (
                    <div key={choice.value || `new${at}`}>
                      <select className="m-choice" data-color={choice.color ?? "gray"} value={choice.color ?? "gray"} aria-label={t("colorWord")} onChange={(event) => set({ color: event.target.value })}>
                        {COLORS.map((color) => <option key={color} value={color}>{t(`color_${color}` as Word)}</option>)}
                      </select>
                      <input value={choice.label} maxLength={255} aria-label={t("choicesWord")} placeholder={t("choicePlaceholder", { at: at + 1 })} onChange={(event) => set({ label: event.target.value })} />
                      <button type="button" className="m-icon-button" aria-label={t("delete")} onClick={() => setChoices((now) => now.filter((_, index) => index !== at))}><I.Close size={14} /></button>
                    </div>
                  );
                })}
                <button
                  type="button"
                  className="m-plain m-small"
                  disabled={choices.length >= 100}
                  onClick={() => setChoices((now) => [...now, { value: "", label: "", color: COLORS[now.length % COLORS.length] }])}
                ><I.Plus size={14} /> {t("addChoice")}</button>
              </div>
            )}
            {["select", "user", "channel"].includes(holds ?? "") && type !== "multi_select" && (
              <label className="m-field-check">
                <input type="checkbox" checked={several} onChange={(event) => setOptions((now) => ({ ...now, format: holds === "select" ? (event.target.checked ? "multi_select" : "single_select") : event.target.checked ? "multi_entity" : "single_entity" }))} />
                {t("severalValues")}
              </label>
            )}
            {holds === "user" && (
              <label className="m-field-check">
                <input type="checkbox" checked={options.notify_users ?? type.includes("assignee")} onChange={(event) => setOptions((now) => ({ ...now, notify_users: event.target.checked }))} />
                {t("notifyNamed")}
              </label>
            )}
            {type === "number" && (
              <label className="m-field-name">
                {t("decimals")}
                <select value={options.precision ?? ""} onChange={(event) => setOptions((now) => ({ ...now, precision: event.target.value === "" ? undefined : Number(event.target.value) }))}>
                  <option value="">{t("decimalsAsTyped")}</option>
                  {[0, 1, 2, 3, 4].map((count) => <option key={count} value={count}>{count}</option>)}
                </select>
              </label>
            )}
            {holds === "date" && (
              <label className="m-field-name">
                {t("dateFormat")}
                <select value={options.date_format ?? "default"} onChange={(event) => setOptions((now) => ({ ...now, date_format: event.target.value }))}>
                  <option value="default">{t("dateFormatDefault")}</option>
                  {["YYYY/MM/DD", "DD/MM/YYYY", "MM/DD/YYYY", "MMMM DD, YYYY"].map((format) => <option key={format} value={format}>{format}</option>)}
                </select>
              </label>
            )}
            {type === "rating" && (
              <label className="m-field-name">
                {t("mostStars")}
                <select value={options.max ?? 5} onChange={(event) => setOptions((now) => ({ ...now, max: Number(event.target.value) }))}>
                  {[3, 4, 5, 6, 7, 8, 9, 10].map((count) => <option key={count} value={count}>{count}</option>)}
                </select>
              </label>
            )}
        </>
      )}
      <div className="m-modal-buttons">
        <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
        <button type="button" className="m-green" disabled={going || !type} onClick={() => void save()}>{t("save")}</button>
      </div>
    </>
  );
  if (props.anchored)
    return (
      <Under label={title} onClose={props.onClose} plain>
        <div className="m-field-pop">{body}</div>
      </Under>
    );
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-field-dialog" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        {body}
      </div>
    </Over>
  );
}

/** "필드 유형": a dropdown of the kinds, each with its sign, "--옵션 선택--"
 * until one is chosen; the kind of a field there is shown, not changed. */
function KindPick(props: { t: Words; type: string; fixed: boolean; onPick: (type: string) => void }) {
  const { t } = props;
  const [open, setOpen] = useState(false);
  const chosen = KINDS.find(([kind]) => kind === props.type);
  const line = ([kind, word, Icon]: (typeof KINDS)[number]) => (
    <button key={kind} type="button" role="option" aria-selected={kind === props.type} onClick={() => (setOpen(false), props.onPick(kind))}>
      <Icon size={16} /> <span>{t(INFO[kind] ?? word)}</span>
    </button>
  );
  return (
    <span className="m-menu-holder m-field-kind">
      <button type="button" className="m-field-kind-button" disabled={props.fixed} aria-haspopup="listbox" aria-expanded={open} onClick={() => setOpen(!open)}>
        {chosen ? (<>{(() => { const Icon = chosen[2]; return <Icon size={16} />; })()}<span>{t(chosen[1])}</span></>) : <span>{t("pickOptionDashed")}</span>}
        <I.Caret size={14} />
      </button>
      {open && <Catch onClose={() => setOpen(false)} />}
      {open && (
        <div className="m-menu m-field-kinds" role="listbox" aria-label={t("fieldKind")}>
          {KINDS.filter(([kind]) => !INFO[kind]).map(line)}
          <div className="m-menu-line" role="separator" />
          <div className="m-menu-group">{t("infoFields")}</div>
          {KINDS.filter(([kind]) => INFO[kind]).map(line)}
        </div>
      )}
    </span>
  );
}
