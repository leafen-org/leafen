// The window of what starts a workflow ("이벤트 선택"): the kinds, then what
// the one chosen asks — when, where, by which emoji, words or list. A start the
// workflow had is kept with "저장", "트리거 변경" beside it (dim once the
// workflow was published); closed changed, it asks first.
import { useId, useState } from "react";
import { endsValue, pasteAsValues, takesValues, typedValues, valuesSoFar } from "@leafen/shared-web/typedValues";

import { DateField, TimeField } from "../Calendar";
import { useChipPick } from "../chipPick";
import { Confirm, Over } from "../Confirm";
import { EmojiFace } from "../EmojiFace";
import { GuideLink } from "../guide";
import * as I from "../icons";
import { sentences, type Word, type Words } from "../words";
import { useKnown } from "./context";
import { EmojiField, FilePick } from "./fields";
import { PeoplePicker } from "../PeoplePicker";
import { useZoneChoices } from "../zoneList";
import type { Trigger } from "./model";
import { emojisOf, firstStart } from "./startWords";
import { EVERY } from "./triggers";
import { RequiredHere, Said, useMark, useRequired } from "./required";
import { WebhookAsks } from "./WebhookAsks";

// The kinds, with a line under those that have one in the list.
export const STARTS: [NonNullable<Trigger["type"]>, Word, Word | null, typeof I.Thread][] = [
  ["list_item", "wfStartList", null, I.ListTable],
  ["joined", "wfStartJoined", null, I.PersonPlus],
  ["webhook", "wfStartWebhook", "wfStartWebhookAbout", I.LinkIcon],
  ["reaction", "wfStartReaction", "wfStartReactionAbout", I.Smile],
  ["schedule", "wfStartSchedule", null, I.Clock],
  ["keyword", "wfStartKeyword", "wfStartKeywordAbout", I.Thread],
  ["link", "wfStartLink", "wfStartLinkAbout", I.Play],
];
/** The kinds as the list shows them: by their names, in the order of the screen's language — the
 * link's last in Korean, where its name begins with the service's own (Latin letters come after
 * Hangul). */
export function startsListed(t: Words, language: string): typeof STARTS {
  const order = new Intl.Collator(language || undefined);
  const sorted = [...STARTS].sort(([, one], [, other]) => order.compare(t(one), t(other)));
  return language.startsWith("ko") ? [...sorted.filter(([type]) => type !== "link"), ...sorted.filter(([type]) => type === "link")] : sorted;
}
// What a kind's own window says over what it asks, where it says something: the
// others go straight to their fields.
const HEADS: Partial<Record<NonNullable<Trigger["type"]>, Word>> = { webhook: "wfStartWebhookHead", schedule: "wfStartScheduleHead", keyword: "wfStartKeywordHead" };
const DAYS = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"];

const two = (part: number) => String(part).padStart(2, "0");
/** A day and a clock as a start keeps them, by the clock of its own time zone. */
const startsAt = (at: Date) => `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}T${two(at.getHours())}:${two(at.getMinutes())}`;
const tomorrow = () => {
  const at = new Date(Date.now() + 86400000);
  return startsAt(new Date(at.getFullYear(), at.getMonth(), at.getDate(), 8, 0));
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
  // Its web request address can't be opened: the server started over without its settings key.
  webhookUnread?: boolean;
  // Makes its web request address anew, the one before starting it no more.
  onNewWebhook?: () => Promise<void>;
  link?: string;
  onClose: () => void;
  onSave: (trigger: Trigger) => void;
}) {
  const { t, language } = useKnown();
  const [trigger, setTrigger] = useState<Trigger>(props.trigger);
  const [find, setFind] = useState("");
  // Closing what was changed asks first, as a step's window does; going back to the kinds doesn't.
  const [leaving, setLeaving] = useState(false);
  // A web request's variable being set up and not yet kept holds the window's button.
  const [held, setHeld] = useState(false);
  const kind = STARTS.find(([type]) => type === trigger.type);
  const head = trigger.type && HEADS[trigger.type];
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
            {kind && !kept && <button type="button" className="m-icon-button" aria-label={t("stepBack")} title={t("stepBack")} onClick={() => setTrigger({})}><I.CaretLeft size={20} /></button>}
            <h2>{title}</h2>
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={close}><I.Close size={18} /></button>
          </div>
          {!kind ? (
            <div className="m-wf-kinds m-wf-starts">
              <input autoFocus value={find} placeholder={t("wfFindStart")} aria-label={t("wfFindStart")} onChange={(event) => setFind(event.target.value)} />
              {startsListed(t, language).filter(([, word]) => t(word).toLowerCase().includes(wanted)).map(([type, word, about, Icon]) => {
                // The kind it starts by now, checked and not chosen again.
                const now = type === props.trigger.type;
                return (
                  <button key={type} type="button" aria-disabled={now || undefined} onClick={() => !now && setTrigger(begun(type))}>
                    <span className="m-wf-mark"><Icon size={18} /></span>
                    <span><strong>{t(word)}</strong>{about && <small>{t(about)}</small>}</span>
                    {now ? <I.Check size={14} /> : <I.Plus size={14} />}
                  </button>
                );
              })}
            </div>
          ) : (
            <>
              <div className="m-wf-step-body" onFocus={need.touch}>
                {head && (
                  <p className="m-wf-step-head">
                    {t(head)}
                    {trigger.type === "webhook" && <> <GuideLink to="workflows">{t("wfLearnBasics")}</GuideLink></>}
                  </p>
                )}
                <RequiredHere marks={need.marks}>
                  <Asks trigger={trigger} webhook={props.webhook} webhookUnread={props.webhookUnread} onNewWebhook={props.onNewWebhook} link={props.link} set={set} onHeld={setHeld} />
                </RequiredHere>
              </div>
              <div className="m-modal-buttons">
                {had && <ChangeStart t={t} fixed={props.fixed} onChange={() => setTrigger({})} />}
                <button type="button" className="m-plain" onClick={close}>{t("cancel")}</button>
                <button
                  type="button"
                  className="m-green"
                  aria-disabled={need.dim || held || undefined}
                  onClick={() => !held && need.press() && props.onSave({ ...trigger, ...(trigger.groups ? { groups: trigger.groups.filter((group) => group.length > 0) } : {}) })}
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

/** "트리거 변경" at the left of the buttons, back to the kinds without asking; once the workflow
 * was published it is dim, and says why over it as the pointer or focus comes. */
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
export function Asks(props: {
  trigger: Trigger; webhook?: string; webhookUnread?: boolean; onNewWebhook?: () => Promise<void>; link?: string; set: (next: Partial<Trigger>) => void;
  onHeld?: (held: boolean) => void;
}) {
  const known = useKnown();
  const { t } = known;
  const { trigger, set } = props;
  const zones = useZoneChoices(trigger.tz ?? "UTC", known.language);
  // Each field it can't do without, marked where it stands (an emoji marked by nothing said).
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
      const at = firstStart(trigger) ?? new Date(tomorrow());
      return (
        <>
          <div className="m-wf-field" {...marked("start")}>
            <span>{t("wfStartTime")}</span>
            <div className="m-wf-row m-wf-when">
              <DateField t={t} language={known.language} label={t("wfStartTime")} icon value={at}
                onPick={(day) => set({ start: startsAt(new Date(day.getFullYear(), day.getMonth(), day.getDate(), at.getHours(), at.getMinutes())) })} />
              <TimeField t={t} language={known.language} label={t("timeWord")} value={at} step={15} typed onPick={(next) => set({ start: startsAt(next) })} />
            </div>
            {said("start")}
          </div>
          <label className="m-wf-field">
            <span>{t("timeZone")}</span>
            {/* The names of them, by their offsets, as a profile's time zone lists them. */}
            <select value={trigger.tz} onChange={(event) => set({ tz: event.target.value })}>
              {zones.map((zone) => <option key={zone.value} value={zone.value}>{zone.label}</option>)}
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
      return (
        <WebhookAsks variables={trigger.variables ?? []} address={props.webhook} unread={props.webhookUnread} onRenew={props.onNewWebhook}
          onChange={(variables) => set({ variables })} onHeld={props.onHeld} />
      );
    case "reaction":
      return (
        <>
          <ReactionEmojis emojis={emojisOf(trigger)} onChange={([emoji = "", ...emojis]) => set({ emoji, emojis: emojis.length ? emojis : undefined })} />
          {channels}
          <label className="m-wf-once">
            <span>{t("wfOnceAMessage")}<small>{t("wfOnceAMessageHelp")}</small></span>
            <span className="m-big-switch"><input type="checkbox" role="switch" checked={trigger.once ?? false} onChange={(event) => set({ once: event.target.checked || undefined })} /></span>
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
          {!props.link && <small className="m-dim">{t("wfLinkComes")}</small>}
          <small className="m-dim">{sentences(t, [t("wfLinkHelp"), t("wfLinkFound")])}</small>
        </div>
      );
  }
  return null;
}

// The most emojis whose reactions start one (the server's MostEmojis).
const MOST_EMOJIS = 20;

/** The emojis whose reactions start it, each on its line with its name and a way to take it out, and one more added under them. */
function ReactionEmojis(props: { emojis: string[]; onChange: (emojis: string[]) => void }) {
  const { t } = useKnown();
  const { emojis } = props;
  return (
    <div className="m-wf-field">
      <span>{t("wfReactionWord")}</span>
      {emojis.map((name) => (
        <span key={name} className="m-wf-emoji-line">
          <EmojiFace name={name} /> <span>:{name}:</span>
          <button type="button" className="m-icon-button" aria-label={t("removeOne", { name: `:${name}:` })} onClick={() => props.onChange(emojis.filter((one) => one !== name))}><I.Trash size={16} /></button>
        </span>
      ))}
      {emojis.length < MOST_EMOJIS && <EmojiField label={t("wfReactionWord")} value="" onPick={(name) => !emojis.includes(name) && props.onChange([...emojis, name])} />}
    </div>
  );
}

function Keywords(props: { words: string[]; onChange: (words: string[]) => void; onRemove?: () => void }) {
  const { t } = useKnown();
  const [typed, setTyped] = useState("");
  const keep = (words: string[]) => {
    const fresh = words.filter((word, at) => !props.words.includes(word) && words.indexOf(word) === at);
    if (fresh.length) props.onChange([...props.words, ...fresh]);
  };
  // A comma ends a keyword, typed or among those pasted.
  const type = (text: string) => {
    if (!endsValue(text)) return setTyped(text);
    const { ended, typing } = valuesSoFar(text);
    keep(ended);
    setTyped(typing);
  };
  const add = () => (keep(typedValues(typed)), setTyped(""));
  const chips = useChipPick(props.words.length, (at) => props.onChange(props.words.filter((_, other) => other !== at)));
  return (
    <div className="m-picker-box m-wf-keywords">
      {props.words.map((word, at) => (
        <span key={word} className="m-chip" {...chips.chip(at)}>
          {word}
          <button type="button" aria-label={t("removeOne", { name: word })} onClick={() => props.onChange(props.words.filter((one) => one !== word))}><I.Close size={12} /></button>
        </span>
      ))}
      <input
        value={typed}
        aria-label={t("wfKeyword")}
        placeholder={props.words.length ? "" : t("wfKeywordPlaceholder")}
        {...takesValues(type, setTyped)}
        onPaste={pasteAsValues}
        {...chips.words}
        onBlur={() => (chips.leave(), add())}
        onKeyDown={(event) => {
          if (chips.keys(event) || event.nativeEvent.isComposing || event.key !== "Enter") return;
          event.preventDefault();
          add();
        }}
      />
      {props.onRemove && <button type="button" className="m-icon-button" aria-label={t("delete")} onClick={props.onRemove}><I.Close size={14} /></button>}
    </div>
  );
}
