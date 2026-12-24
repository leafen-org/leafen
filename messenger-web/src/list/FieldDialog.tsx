// A field's small window, under what opened it: "필드 유형" chosen from its
// kinds (the info fields last, under their own head), then its name and its
// settings — a select's choices, how many a cell may hold, a number's
// decimals, a day's format, a rating's or a vote's emoji — and the value a new
// item's cell begins with. One that tracks tasks keeps its kind and its name:
// its window has its settings alone.
import { useState } from "react";

import "./fieldDialog.css";
import { AT, ChannelWordsOf } from "../channelMark";
import { Confirm } from "../Confirm";
import { EmojiFace } from "../EmojiFace";
import { EmojiPicker } from "../EmojiPicker";
import * as I from "../icons";
import { SelectField, type Choice as Option } from "../SelectField";
import { Avatar } from "../ui";
import { Under } from "../Under";
import type { Words } from "../words";
import { ChoiceChip, useList } from "./Cell";
import { FieldChoices, withTyped } from "./FieldChoices";
import { converts, INFO, KINDS, kindOf, settingsOf } from "./fieldKinds";
import { isTask, many, words, type Choice, type Column, type Options } from "./model";

const FORMATS = ["DD/MM/YYYY", "MM/DD/YYYY", "YYYY/MM/DD", "MMMM DD, YYYY", "DD MMMM YYYY"];
const DECIMALS = [0, 1, 2, 3, 4, 5];
/** What is offered, and what the field has now where that is another. */
const withNow = (offered: number[], now?: number) => (now === undefined || offered.includes(now) ? offered : [...offered, now].sort((a, b) => a - b));

export function FieldDialog(props: {
  t: Words; column?: Column; toEnd?: boolean; onClose: () => void; onSave: (column: Partial<Column>) => Promise<boolean>;
  // One given another kind, its values turned to it; or a new one of that kind made beside it.
  onConvert?: (column: Partial<Column>) => Promise<boolean>; onAdd?: (column: Partial<Column>) => Promise<boolean>;
}) {
  const { t, column } = props;
  const [kind, setKind] = useState(column ? kindOf(column) : "");
  const [name, setName] = useState(column?.name ?? "");
  const [options, setOptions] = useState<Options>(column?.options ?? {});
  const [typed, setTyped] = useState("");
  const [going, setGoing] = useState(false);
  const [asking, setAsking] = useState<Partial<Column> | null>(null);
  const turned = column !== undefined && kind !== kindOf(column);
  const type = turned ? kind : column?.type ?? kind;
  const task = column !== undefined && isTask(column);
  const set = (next: Partial<Options>) => setOptions((now) => ({ ...now, ...next }));
  const choices = options.choices ?? [];
  const several = many({ ...(column as Column), type, options });
  // The value a new item's cell begins with, those of it there are still.
  const begins = words(options.default_value_typed?.[kind]).filter((one) => kind !== "select" || choices.some((choice) => choice.value === one)).slice(0, several ? undefined : 1);
  const went = async (change: Promise<boolean>) => {
    setAsking(null);
    setGoing(true);
    const kept = await change;
    setGoing(false);
    if (kept) props.onClose();
  };
  const save = () => {
    if (!kind || going) return;
    const kept: Options = { ...options, ...(kind === "select" ? { choices: withTyped(choices, typed) } : {}) };
    if (begins.length > 0) kept.default_value_typed = { [kind]: begins };
    else delete kept.default_value_typed;
    const next = { ...(column ? { id: column.id } : {}), type, name: name.trim() || t(KINDS.find(([one]) => one === kind)?.[1] ?? "fieldText"), options: kept };
    // Another kind can empty what the field holds: asked first, a new field offered in its place.
    if (turned) setAsking(next);
    else void went(props.onSave(next));
  };
  const kinds: Option[] = KINDS.filter(([value]) => !column || !INFO[value] || value === kindOf(column))
    .map(([value, word, Icon]) => ({ value, label: t(INFO[value] ?? word), icon: <Icon size={18} />, ...(INFO[value] ? { part: t("infoFields") } : {}) }));
  const toggle = (label: string, on: boolean, change: (on: boolean) => void) => (
    <label className="m-field-toggle"><span>{label}</span><input type="checkbox" role="switch" checked={on} onChange={(event) => change(event.target.checked)} /></label>
  );
  const picks = ["select", "user", "channel"].includes(kind);
  return (
    <>
      {/* Put away while it is asked, there again as it was where that is called off. */}
      {!asking && <Under label={t(column ? "editField" : "newField")} onClose={props.onClose} plain toEnd={props.toEnd}>
        <div className="m-field-pop">
          {!task && (
            <>
              <strong className="m-field-label">{t("fieldKind")}</strong>
              <SelectField small listLeast={260} label={t("fieldKind")} value={kind} options={kinds} placeholder={t("pickOptionDashed")} disabled={column && !(props.onConvert && converts(column))}
                onChange={(next) => (setKind(next), setOptions(column && next === kindOf(column) ? column.options ?? {} : settingsOf(next)), setTyped(""))} />
            </>
          )}
          {kind && !task && (
            <>
              <div className="m-field-pop-line" role="separator" />
              <strong className="m-field-label">{t("fieldName")}</strong>
              <input key={kind} className="m-field-input" autoFocus={kind !== "select" || Boolean(column)} maxLength={255} value={name} aria-label={t("fieldName")} placeholder={t("fieldNameOptional")}
                onChange={(event) => setName(event.target.value)}
                onKeyDown={(event) => event.key === "Enter" && !event.nativeEvent.isComposing && save()} />
            </>
          )}
          {task && picks && <strong className="m-field-label">{t("fieldFormatOf", { name: column.name })}</strong>}
          {picks && column?.type !== "multi_select" && toggle(t("severalValues"), several, (on) => set({ format: `${on ? "multi" : "single"}_${kind === "select" ? "select" : "entity"}` }))}
          {kind === "user" && toggle(t("showNames"), options.show_member_name !== false, (on) => set({ show_member_name: on }))}
          {kind === "select" && <FieldChoices t={t} choices={choices} onChoices={(next) => set({ choices: next })} typed={typed} onTyped={setTyped} here={!column} />}
          {picks && <Begins t={t} kind={kind} choices={choices} several={several} picked={begins} onPick={(next) => set({ default_value_typed: { [kind]: next } })} />}
          {kind === "number" && (
            <Setting label={t("decimals")} value={options.precision === undefined ? "" : String(options.precision)} onChange={(value) => set({ precision: value === "" ? undefined : Number(value) })}
              options={[
                // One made without a word of its decimals shows them as they were typed.
                ...(options.precision === undefined || column?.type === "number" && column.options?.precision === undefined ? [{ value: "", label: t("decimalsAsTyped") }] : []),
                ...withNow(DECIMALS, options.precision).map((count) => ({ value: String(count), label: count ? `.${"0".repeat(count)}` : t("decimalsNone") })),
              ]} />
          )}
          {kind === "date" && (
            <Setting label={t("dateFormat")} value={options.date_format ?? "default"} onChange={(value) => set({ date_format: value })}
              options={[{ value: "default", label: t("dateFormatDefault") }, ...FORMATS.map((format) => ({ value: format, label: format }))]} />
          )}
          {(kind === "rating" || kind === "vote") && <EmojiSetting t={t} emoji={options.emoji ?? (kind === "vote" ? ":+1:" : ":star:")} onEmoji={(emoji) => set({ emoji })} />}
          {kind === "rating" && (
            <div className="m-field-most">
              <Setting label={t("mostStars")} value={String(options.max ?? 5)} onChange={(value) => set({ max: Number(value) })}
                options={withNow([1, 2, 3, 4, 5], options.max).map((count) => ({ value: String(count), label: String(count) }))} />
            </div>
          )}
          <div className="m-modal-buttons">
            <button type="button" className="m-outline m-small" onClick={props.onClose}>{t("cancel")}</button>
            <button type="button" className="m-green m-small" disabled={going || !kind} onClick={save}>{t("save")}</button>
          </div>
        </div>
      </Under>}
      {asking && (
        <Confirm t={t} title={t("convertFieldTitle")} help={t("convertFieldHelp")} yes={t("convertField")} onClose={() => setAsking(null)}
          onYes={() => void went(props.onConvert!(asking))}
          aside={props.onAdd && { label: t("convertFieldAdd"), onClick: () => void went(props.onAdd!({ ...asking, id: undefined })) }} />
      )}
    </>
  );
}

function Setting(props: { label: string; value: string; options: Option[]; onChange: (value: string) => void }) {
  return (
    <>
      <strong className="m-field-label">{props.label}</strong>
      <SelectField small listLeast={0} label={props.label} value={props.value} options={props.options} onChange={props.onChange} />
    </>
  );
}

function EmojiSetting(props: { t: Words; emoji: string; onEmoji: (emoji: string) => void }) {
  const { t } = props;
  const [picking, setPicking] = useState(false);
  return (
    <>
      <strong className="m-field-label">{t("emoji")}</strong>
      <span className="m-menu-holder">
        <button type="button" className="m-field-emoji" aria-label={t("emoji")} aria-expanded={picking} onClick={() => setPicking(!picking)}><EmojiFace name={props.emoji} /></button>
        {picking && (
          <Under plain label={t("emoji")} onClose={() => setPicking(false)}>
            <EmojiPicker t={t} onPick={(name) => (props.onEmoji(`:${name.replaceAll(":", "")}:`), setPicking(false))} onClose={() => setPicking(false)} />
          </Under>
        )}
      </span>
    </>
  );
}

/** "기본값": what a new item's cell begins with — one, or as many as a cell may hold. */
function Begins(props: { t: Words; kind: string; choices: Choice[]; several: boolean; picked: string[]; onPick: (picked: string[]) => void }) {
  const list = useList();
  const { t, kind, picked } = props;
  const label = (one: string) => (kind === "select" ? props.choices.find((choice) => choice.value === one)?.label : kind === "user" ? list.named.users[one] : list.named.channels(one)) ?? one;
  const face = (one: string) => {
    const choice = props.choices.find((other) => other.value === one);
    return kind === "select" ? choice && <ChoiceChip choice={choice} /> : kind === "user" ? <Avatar name={label(one)} size={20} id={one} /> : <ChannelWordsOf id={one} said={AT} name="" />;
  };
  const all = kind === "select" ? props.choices.map((one) => one.value) : kind === "user" ? Object.keys(list.named.users) : list.channels.map((one) => one.id);
  const single = !props.several && picked[0];
  const options: Option[] = [
    ...(single ? [{ value: "", label: t("clearDefault") }] : []),
    ...all.filter((one) => !props.several || !picked.includes(one)).map((one) => ({ value: one, label: label(one), icon: kind === "select" ? undefined : face(one) })),
  ];
  return (
    <>
      <strong className="m-field-label">{t("defaultValue")}</strong>
      {props.several && picked.length > 0 && (
        <div className="m-field-begins">
          {picked.map((one) => (
            <span key={one}>{face(one)}{kind !== "select" && <span>{label(one)}</span>}
              <button type="button" className="m-icon-button" aria-label={t("removeRecipient", { name: label(one) })} onClick={() => props.onPick(picked.filter((other) => other !== one))}><I.Close size={12} /></button></span>
          ))}
        </div>
      )}
      <SelectField small search listLeast={260} label={t("defaultValue")} value={single || ""} said={single ? undefined : ""} options={options}
        onChange={(value) => props.onPick(!value ? [] : props.several ? [...picked, value] : [value])} />
    </>
  );
}
