// What starts a workflow ("이벤트 선택"), as Slack's window: the kinds, then
// what the one chosen asks — when, where, by which emoji, words or list. A
// start the workflow had is kept with "저장", "트리거 변경" beside it (dim
// once the workflow was published); closed changed, it asks first.
import { useId, useState } from "react";

import { Confirm, Over } from "../Confirm";
import * as I from "../icons";
import type { Word, Words } from "../words";
import { useKnown } from "./context";
import { EmojiField, FilePick } from "./fields";
import { PeoplePicker } from "../PeoplePicker";
import { zoneChoices } from "../zoneList";
import type { Trigger, Variable } from "./model";
import { RequiredHere, Said, useMark, useRequired } from "./required";

export const STARTS: [NonNullable<Trigger["type"]>, Word, Word, typeof I.Thread][] = [
  ["list_item", "wfStartList", "wfStartListAbout", I.ListTable],
  ["joined", "wfStartJoined", "wfStartJoinedAbout", I.PersonPlus],
  ["webhook", "wfStartWebhook", "wfStartWebhookAbout", I.LinkIcon],
  ["reaction", "wfStartReaction", "wfStartReactionAbout", I.Smile],
  ["schedule", "wfStartSchedule", "wfStartScheduleAbout", I.Clock],
  ["keyword", "wfStartKeyword", "wfStartKeywordAbout", I.Thread],
  ["link", "wfStartLink", "wfStartLinkAbout", I.Play],
];
export const EVERY: [string, Word][] = [["once", "wfOnce"], ["daily", "wfDaily"], ["weekdays", "wfWeekdays"], ["weekly", "wfWeekly"], ["monthly", "wfMonthly"], ["yearly", "wfYearly"]];
const DAYS = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"];

const tomorrow = () => {
  const at = new Date(Date.now() + 86400000);
  return `${at.getFullYear()}-${String(at.getMonth() + 1).padStart(2, "0")}-${String(at.getDate()).padStart(2, "0")}T08:00`;
};
const begun = (type: Trigger["type"]): Trigger => ({
  type,
  ...(type === "schedule" ? { start: tomorrow(), tz: Intl.DateTimeFormat().resolvedOptions().timeZone, every: "once" } : {}),
  ...(type === "webhook" ? { variables: [] } : {}),
  ...(type === "reaction" || type === "keyword" || type === "joined" ? { channels: [] } : {}),
  ...(type === "keyword" ? { groups: [[]] } : {}),
  ...(type === "list_item" ? { on: "updated" } : {}),
});
/** What a start asks that is left empty, by the name its window marks. */
export function missingOf(trigger: Trigger): string[] {
  const channels = trigger.channels?.length ? [] : ["channels"];
  switch (trigger.type) {
    case "schedule":
      return trigger.start ? [] : ["start"];
    case "reaction":
      return [...(trigger.emoji ? [] : ["emoji"]), ...channels];
    case "keyword":
      return [...channels, ...(trigger.groups?.some((group) => group.length > 0) ? [] : ["groups"])];
    case "joined":
      return channels;
    case "list_item":
      return trigger.list ? [] : ["list"];
    case "webhook":
      return (trigger.variables ?? []).every((one) => one.key) ? [] : ["variables"];
  }
  return [];
}
/** Whether a start has all it asks. */
export const ready = (trigger: Trigger): boolean => missingOf(trigger).length === 0;

export function TriggerDialog(props: {
  trigger: Trigger;
  // Whether how it starts is fixed: the workflow was published (the server keeps it so, too).
  fixed?: boolean;
  webhook?: string;
  link?: string;
  onClose: () => void;
  onSave: (trigger: Trigger) => void;
}) {
  const { t } = useKnown();
  const [trigger, setTrigger] = useState<Trigger>(props.trigger);
  const [find, setFind] = useState("");
  // Closing what was changed asks first, as Slack's window (and a step's) does; going back to the kinds doesn't.
  const [leaving, setLeaving] = useState(false);
  const kind = STARTS.find(([type]) => type === trigger.type);
  const title = kind ? t(kind[1]) : t("wfPickEvent");
  const set = (next: Partial<Trigger>) => setTrigger((now) => ({ ...now, ...next }));
  const wanted = find.trim().toLowerCase();
  // A start the workflow had; one kept is that start, one chosen here begins as its kind does.
  const had = Boolean(props.trigger.type);
  const kept = had && trigger.type === props.trigger.type;
  const changed = JSON.stringify(trigger) !== JSON.stringify(kept ? props.trigger : begun(trigger.type));
  const close = () => (changed ? setLeaving(true) : props.onClose());
  const need = useRequired(trigger.type ?? "", missingOf(trigger), kept, { changed });
  return (
    <>
      <Over onClose={close}>
        <div className={kind ? "m-modal m-wf-step" : "m-modal m-wf-steps"} role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
          <div className="m-dialog-head">
            {kind && !kept && <button type="button" className="m-icon-button" aria-label={t("stepBack")} title={t("stepBack")} onClick={() => setTrigger({})}><I.ArrowLeft size={16} /></button>}
            <h2>{title}</h2>
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={close}><I.Close size={18} /></button>
          </div>
          {!kind ? (
            <div className="m-wf-kinds m-wf-starts">
              <input autoFocus value={find} placeholder={t("wfFindStart")} aria-label={t("wfFindStart")} onChange={(event) => setFind(event.target.value)} />
              {STARTS.filter(([, word]) => t(word).toLowerCase().includes(wanted)).map(([type, word, about, Icon]) => {
                // The kind it starts by now, checked and not chosen again (Slack's).
                const now = type === props.trigger.type;
                return (
                  <button key={type} type="button" aria-disabled={now || undefined} onClick={() => !now && setTrigger(begun(type))}>
                    <span className="m-wf-mark"><Icon size={18} /></span>
                    <span><strong>{t(word)}</strong><small>{t(about)}</small></span>
                    {now ? <I.Check size={14} /> : <I.CaretRight size={12} />}
                  </button>
                );
              })}
            </div>
          ) : (
            <>
              <div className="m-wf-step-body" onFocus={need.touch}>
                <p className="m-dim">{t(kind[2])}</p>
                <RequiredHere marks={need.marks}>
                  <Asks trigger={trigger} webhook={props.webhook} link={props.link} set={set} />
                </RequiredHere>
              </div>
              <div className="m-modal-buttons">
                {had && <ChangeStart t={t} fixed={props.fixed} onChange={() => setTrigger({})} />}
                <button type="button" className="m-plain" onClick={close}>{t("cancel")}</button>
                <button
                  type="button"
                  className="m-green"
                  aria-disabled={need.dim || undefined}
                  onClick={() => need.press() && props.onSave({ ...trigger, ...(trigger.groups ? { groups: trigger.groups.filter((group) => group.length > 0) } : {}) })}
                >{t(kept ? "save" : "wfContinue")}</button>
              </div>
            </>
          )}
        </div>
      </Over>
      {leaving && (
        <Confirm t={t} title={t("wfDiscardChanges")} help={t("wfDiscardHelp")} no={t("wfKeepEditing")} yes={t("wfCloseAndDiscard")} danger
          onClose={() => setLeaving(false)} onYes={props.onClose} />
      )}
    </>
  );
}

/** Slack's "트리거 변경" at the left of the buttons, back to the kinds without asking; once the
 * workflow was published it is dim, and says why over it as the pointer or focus comes. */
function ChangeStart(props: { t: Words; fixed?: boolean; onChange: () => void }) {
  const why = useId();
  return (
    <span className="m-wf-change-start">
      <button type="button" className="m-link-button m-plain-weight" aria-disabled={props.fixed || undefined} aria-describedby={props.fixed ? why : undefined}
        onClick={() => !props.fixed && props.onChange()}>{props.t("wfChangeTrigger")}</button>
      {props.fixed && <span id={why} role="tooltip" className="m-wf-fixed-tip">{props.t("why_trigger_fixed")}</span>}
    </span>
  );
}

/** What a start asks, its fields (a template's setup asks them too). */
export function Asks(props: { trigger: Trigger; webhook?: string; link?: string; set: (next: Partial<Trigger>) => void }) {
  const known = useKnown();
  const { t } = known;
  const { trigger, set } = props;
  // Each field it can't do without, marked where it stands (an emoji marked by nothing said, as Slack's).
  const empty = missingOf(trigger);
  const marks = { channels: useMark("channels", empty.includes("channels")), start: useMark("start", empty.includes("start")),
    groups: useMark("groups", empty.includes("groups")), list: useMark("list", empty.includes("list")) };
  const marked = (name: keyof typeof marks) => ({ "aria-invalid": marks[name].said || undefined, ref: marks[name].ref, onBlur: marks[name].onBlur });
  const said = (name: keyof typeof marks) => marks[name].said && <Said t={t} />;
  const channels = (
    <div className="m-wf-field" {...marked("channels")}>
      <span>{t("channels")}</span>
      <PeoplePicker t={t} label={t("channels")} placeholder={t("wfPickChannel")} choices={known.channels} picked={trigger.channels ?? []}
        most={20} tooMany={t("wfMostChannels", { count: 20 })} onPick={(ids) => set({ channels: ids })} />
      {said("channels")}
    </div>
  );
  switch (trigger.type) {
    case "schedule": {
      const [day = "", clock = "08:00"] = (trigger.start ?? "").split("T");
      return (
        <>
          <div className="m-wf-row">
            <label className="m-wf-field" {...marked("start")}>
              <span>{t("wfStartTime")}</span><input type="date" value={day} onChange={(event) => set({ start: event.target.value ? `${event.target.value}T${clock}` : "" })} />{said("start")}
            </label>
            <label className="m-wf-field"><span>{t("timeWord")}</span><input type="time" value={clock} onChange={(event) => set({ start: `${day}T${event.target.value || "08:00"}` })} /></label>
          </div>
          <label className="m-wf-field">
            <span>{t("timeZone")}</span>
            {/* Slack's names of them, by their offsets, as a profile's time zone lists them. */}
            <select value={trigger.tz} onChange={(event) => set({ tz: event.target.value })}>
              {zoneChoices(trigger.tz ?? "UTC", known.language).map((zone) => <option key={zone.value} value={zone.value}>{zone.label}</option>)}
            </select>
          </label>
          <label className="m-wf-field">
            <span>{t("wfHowOften")}</span>
            <select value={trigger.every ?? "once"} onChange={(event) => set({ every: event.target.value, days: undefined })}>
              {EVERY.map(([every, word]) => <option key={every} value={every}>{t(word)}</option>)}
            </select>
          </label>
          {trigger.every === "weekly" && (
            <div className="m-wf-days" role="group" aria-label={t("wfOnDays")}>
              {DAYS.map((one) => (
                <button
                  key={one}
                  type="button"
                  aria-pressed={trigger.days?.includes(one) ?? false}
                  onClick={() => set({ days: trigger.days?.includes(one) ? trigger.days.filter((other) => other !== one) : [...(trigger.days ?? []), one] })}
                >{t(`day_${one}` as Word)}</button>
              ))}
            </div>
          )}
        </>
      );
    }
    case "webhook":
      return <WebhookAsks variables={trigger.variables ?? []} address={props.webhook} onChange={(variables) => set({ variables })} />;
    case "reaction":
      return (
        <>
          <div className="m-wf-field"><span>{t("wfReactionWord")}</span><EmojiField label={t("wfReactionWord")} value={trigger.emoji ?? ""} onPick={(emoji) => set({ emoji })} /></div>
          {channels}
          <label className="m-wf-check">
            <input type="checkbox" checked={trigger.once ?? false} onChange={(event) => set({ once: event.target.checked || undefined })} />
            <span>{t("wfOnceAMessage")}<small>{t("wfOnceAMessageHelp")}</small></span>
          </label>
        </>
      );
    case "keyword":
      return (
        <>
          {channels}
          <div className="m-wf-field" {...marked("groups")}>
            <span>{t("wfKeywordGroups")}</span>
            <small className="m-dim">{t("wfKeywordHelp")}</small>
            {(trigger.groups ?? [[]]).map((group, at, all) => (
              <Keywords
                key={at}
                words={group}
                onChange={(words) => set({ groups: all.map((one, index) => (index === at ? words : one)) })}
                onRemove={all.length > 1 ? () => set({ groups: all.filter((_, index) => index !== at) }) : undefined}
              />
            ))}
            {said("groups")}
            <button type="button" className="m-plain m-small" onClick={() => set({ groups: [...(trigger.groups ?? []), []] })}><I.Plus size={14} /> {t("wfAddGroup")}</button>
          </div>
        </>
      );
    case "joined":
      return channels;
    case "list_item": {
      const columns = known.columns[trigger.list ?? ""] ?? [];
      const column = columns.find((one) => one.id === trigger.column);
      return (
        <>
          <div className="m-wf-field" {...marked("list")}>
            <span>{t("wfPickList")}</span>
            <FilePick
              kind="list"
              label={t("wfPickList")}
              placeholder={t("wfPickList")}
              value={trigger.list ?? ""}
              onPick={(list) => (known.wantList(list), set({ list, column: undefined, equals: undefined }))}
            />
            {said("list")}
          </div>
          <label className="m-wf-field">
            <span>{t("wfWhenWord")}</span>
            <select value={trigger.on ?? "updated"} onChange={(event) => set({ on: event.target.value })}>
              <option value="updated">{t("wfItemUpdated")}</option>
              <option value="created">{t("wfItemCreated")}</option>
              <option value="">{t("wfItemEither")}</option>
            </select>
          </label>
          <label className="m-wf-field">
            <span>{t("wfColumnSet")}</span>
            <select value={trigger.column ?? ""} onChange={(event) => set({ column: event.target.value || undefined, equals: undefined })}>
              <option value="">{t("wfAnyColumn")}</option>
              {columns.map((one) => <option key={one.id} value={one.id}>{one.name}</option>)}
            </select>
          </label>
          {column && (
            <label className="m-wf-field">
              <span>{t("wfSetTo")}</span>
              {column.options?.choices ? (
                <select value={trigger.equals ?? ""} onChange={(event) => set({ equals: event.target.value || undefined })}>
                  <option value="">{t("wfAnyValue")}</option>
                  {column.options.choices.map((choice) => <option key={choice.value} value={choice.label}>{choice.label}</option>)}
                </select>
              ) : (
                <input value={trigger.equals ?? ""} placeholder={t("wfAnyValue")} onChange={(event) => set({ equals: event.target.value || undefined })} />
              )}
            </label>
          )}
        </>
      );
    }
    case "link":
      return (
        <div className="m-wf-field">
          <span>{t(props.link ? "wfLinkWord" : "wfLinkSample")}</span>
          <input readOnly value={props.link ?? `${window.location.origin}/messenger/shortcuts/Ft…`} onFocus={(event) => event.target.select()} />
          <small className="m-dim">{t("wfLinkHelp")}</small>
        </div>
      );
  }
  return null;
}

function Keywords(props: { words: string[]; onChange: (words: string[]) => void; onRemove?: () => void }) {
  const { t } = useKnown();
  const [typed, setTyped] = useState("");
  const add = () => {
    const word = typed.trim();
    if (word && !props.words.includes(word)) props.onChange([...props.words, word]);
    setTyped("");
  };
  return (
    <div className="m-picker-box m-wf-keywords">
      {props.words.map((word) => (
        <span key={word} className="m-chip">{word}<button type="button" aria-label={t("removeOne", { name: word })} onClick={() => props.onChange(props.words.filter((one) => one !== word))}><I.Close size={12} /></button></span>
      ))}
      <input
        value={typed}
        aria-label={t("wfKeyword")}
        placeholder={props.words.length ? "" : t("wfKeywordPlaceholder")}
        onChange={(event) => setTyped(event.target.value)}
        onBlur={add}
        onKeyDown={(event) => {
          if (event.nativeEvent.isComposing) return;
          if (event.key === "Enter" || event.key === ",") {
            event.preventDefault();
            add();
          } else if (event.key === "Backspace" && !typed) props.onChange(props.words.slice(0, -1));
        }}
      />
      {props.onRemove && <button type="button" className="m-icon-button" aria-label={t("delete")} onClick={props.onRemove}><I.Close size={14} /></button>}
    </div>
  );
}

const TYPES: [string, Word][] = [["text", "wfTypeText"], ["user", "wfTypeUser"], ["channel", "wfTypeChannel"], ["number", "wfTypeNumber"], ["boolean", "wfTypeBoolean"]];

function WebhookAsks(props: { variables: Variable[]; address?: string; onChange: (variables: Variable[]) => void }) {
  const { t } = useKnown();
  const { variables } = props;
  const mark = useMark("variables", !variables.every((one) => one.key));
  const set = (at: number, next: Partial<Variable>) => props.onChange(variables.map((one, index) => (index === at ? { ...one, ...next } : one)));
  const sample = Object.fromEntries(variables.map((one) => [one.key || "…", one.type === "number" ? 1 : one.type === "boolean" ? true : one.type === "user" ? "U0123456789" : one.type === "channel" ? "C0123456789" : t("wfSampleText")]));
  return (
    <>
      <div className="m-wf-field" aria-invalid={mark.said || undefined} ref={mark.ref} onBlur={mark.onBlur}>
        <span>{t("wfDataVariables")}</span>
        {variables.map((variable, at) => (
          <div key={at} className="m-wf-variable">
            <input value={variable.key} maxLength={60} placeholder="key" aria-label={t("wfKey")} onChange={(event) => set(at, { key: event.target.value.replace(/[^a-zA-Z0-9_-]/g, "_") })} />
            <select value={variable.type} aria-label={t("wfKind")} onChange={(event) => set(at, { type: event.target.value })}>
              {TYPES.map(([type, word]) => <option key={type} value={type}>{t(word)}</option>)}
            </select>
            <button type="button" className="m-icon-button" aria-label={t("delete")} onClick={() => props.onChange(variables.filter((_, index) => index !== at))}><I.Close size={14} /></button>
          </div>
        ))}
        {mark.said && <Said t={t} />}
        <button type="button" className="m-plain m-small" disabled={variables.length >= 20} onClick={() => props.onChange([...variables, { key: "", type: "text" }])}><I.Plus size={14} /> {t("wfAddVariable")}</button>
      </div>
      {variables.length > 0 && <div className="m-wf-field"><span>{t("wfSampleBody")}</span><pre className="m-rt-pre">{JSON.stringify(sample, null, 2)}</pre></div>}
      <p className="m-wf-note"><I.Info size={16} /> {t("wfKeepAddress")}</p>
      <div className="m-wf-field">
        <span>{t("wfWebAddress")}</span>
        {props.address ? <input readOnly value={props.address} onFocus={(event) => event.target.select()} /> : <small className="m-dim">{t("wfAddressLater")}</small>}
      </div>
    </>
  );
}
