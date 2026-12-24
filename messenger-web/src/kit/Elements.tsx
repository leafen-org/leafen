// The elements of an app's blocks: its buttons and menus, and the fields
// people write and pick in.
import { useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import { Composer } from "../Composer";
import { Confirm } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { fileTarget, linkTarget } from "../mrkdwn";
import { Under } from "../Under";
import { upload } from "../useAttachments";
import { Choose } from "./Choose";
import { useKit } from "./context";
import { holds, type Element, type Option } from "./model";
import { plain, Said } from "./Words";

const LOOKS: Record<string, string> = { primary: " m-block-primary", danger: " m-block-danger" };

export function OneElement({ block, element }: { block: string; element: Element }) {
  const kind = element.type ?? "";
  if (kind === "button" || kind === "workflow_button") return <Button block={block} element={element} />;
  if (kind === "overflow") return <Overflow block={block} element={element} />;
  if (kind === "icon_button") return <Pressed block={block} element={element} label={plain(element.text) || element.accessibility_label || ""} icon={<I.Trash size={16} />} />;
  if (kind === "feedback_buttons") return <Feedback block={block} element={element} />;
  if (kind.endsWith("_select")) return <Choose block={block} element={element} />;
  if (kind === "radio_buttons" || kind === "checkboxes") return <Options block={block} element={element} />;
  if (kind === "datepicker" || kind === "timepicker" || kind === "datetimepicker") return <When block={block} element={element} />;
  if (kind === "file_input") return <FilesField block={block} element={element} />;
  if (kind === "rich_text_input") return <RichField block={block} element={element} />;
  return <TextField block={block} element={element} />;
}

/** What a press asks before it is told to the app, when the app asks it. */
function useAsk(element: Element) {
  const { t } = useKit();
  const [then, setThen] = useState<(() => void) | null>(null);
  const ask = element.confirm;
  const before = (run: () => void) => (ask ? setThen(() => run) : run());
  const window = then && ask && (
    <Confirm
      t={t}
      title={plain(ask.title)}
      yes={plain(ask.confirm) || t("kitYes")}
      no={plain(ask.deny) || undefined}
      danger={ask.style === "danger"}
      onClose={() => setThen(null)}
      onYes={() => {
        then();
        setThen(null);
      }}
    >
      <p><Said text={ask.text} /></p>
    </Confirm>
  );
  return { before, window };
}

function startWorkflow(trigger: NonNullable<NonNullable<Element["workflow"]>["trigger"]>) {
  const link = /\/shortcuts\/(Ft[A-Za-z0-9]+)/.exec(trigger.url ?? "")?.[1];
  const given = Object.fromEntries((trigger.customizable_input_parameters ?? []).map((one) => [one.name, one.value]));
  if (link) broadcast({ type: "start_workflow", link, inputs: JSON.stringify(given) });
}

function Button({ block, element }: { block: string; element: Element }) {
  const kit = useKit();
  const { before, window } = useAsk(element);
  const look = `m-block-button${LOOKS[element.style ?? ""] ?? ""}`;
  // One of the server's own may lead to a path here, by whatever address it is open at.
  const target = element.url ? fileTarget(element.url) : undefined;
  // A workflow's button opens its link, giving it what the app says.
  const starts = element.type === "workflow_button" ? element.workflow?.trigger : undefined;
  const press = () => (starts ? startWorkflow(starts) : kit.run(block, element));
  if (target) return <a className={look} href={target} target="_blank" rel="noreferrer noopener" aria-label={element.accessibility_label} onClick={press}>{plain(element.text)}</a>;
  return (
    <>
      <button type="button" className={look} aria-label={element.accessibility_label} aria-busy={kit.going === element.action_id || undefined} disabled={kit.going === element.action_id}
        onClick={() => before(press)}>
        {plain(element.text)}
      </button>
      {window}
    </>
  );
}

function Pressed({ block, element, label, icon }: { block: string; element: Element; label: string; icon: ReactNode }) {
  const kit = useKit();
  const { before, window } = useAsk(element);
  return (
    <>
      <button type="button" className="m-icon-button" aria-label={label} title={label} onClick={() => before(() => kit.run(block, element))}>{icon}</button>
      {window}
    </>
  );
}

/** An answer's good and bad, as an agent asks for them. */
function Feedback({ block, element }: { block: string; element: Element }) {
  const kit = useKit();
  const [said, setSaid] = useState("");
  const one = (button: Element["positive_button"], icon: ReactNode) =>
    button && (
      <button type="button" className="m-icon-button" aria-label={plain(button.text)} title={plain(button.text)} aria-pressed={said === button.value}
        onClick={() => (setSaid(button.value ?? ""), kit.run(block, element, { value: button.value }))}>
        {icon}
      </button>
    );
  return <span className="m-kit-feedback">{one(element.positive_button, "👍")}{one(element.negative_button, "👎")}</span>;
}

function Overflow({ block, element }: { block: string; element: Element }) {
  const kit = useKit();
  const [open, setOpen] = useState(false);
  const { before, window } = useAsk(element);
  const pick = (option: Option) => {
    setOpen(false);
    before(() => kit.run(block, element, { selected_option: option }));
  };
  return (
    <span className="m-kit-choose">
      <button type="button" className="m-icon-button m-kit-more" aria-label={kit.t("moreActions")} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}><I.Dots size={16} /></button>
      {open && (
        <Under label={kit.t("moreActions")} onClose={() => setOpen(false)}>
          {(element.options ?? []).map((option, at) => {
            const target = option.url ? linkTarget(option.url) : undefined;
            if (target) return <a key={at} role="menuitem" href={target} target="_blank" rel="noreferrer noopener" onClick={() => pick(option)}>{plain(option.text)}</a>;
            return <button key={at} type="button" role="menuitem" onClick={() => pick(option)}>{plain(option.text)}</button>;
          })}
        </Under>
      )}
      {window}
    </span>
  );
}

const useHeld = (block: string, element: Element) => useKit().state[block]?.[element.action_id ?? ""]?.[holds(element)];

function Options({ block, element }: { block: string; element: Element }) {
  const kit = useKit();
  const held = useHeld(block, element);
  const multi = element.type === "checkboxes";
  const chosen = (multi ? ((held as Option[]) ?? []) : held ? [held as Option] : []).map((one) => one.value);
  const put = (option: Option) => {
    const has = chosen.includes(option.value);
    kit.hold(block, element, multi ? (has ? (held as Option[]).filter((one) => one.value !== option.value) : [...((held as Option[]) ?? []), option]) : option);
  };
  return (
    <div role={multi ? "group" : "radiogroup"} className="m-kit-options">
      {(element.options ?? []).map((option, at) => (
        <label key={at}>
          <input type={multi ? "checkbox" : "radio"} name={`${block}-${element.action_id}`} checked={chosen.includes(option.value)} onChange={() => put(option)} />
          <span><Said text={option.text} />{option.description && <small><Said text={option.description} /></small>}</span>
        </label>
      ))}
    </div>
  );
}

const two = (n: number) => String(n).padStart(2, "0");
const local = (at: Date) => `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}T${two(at.getHours())}:${two(at.getMinutes())}`;

/** A day, a time of day, or both, by the device's own pickers. */
function When({ block, element }: { block: string; element: Element }) {
  const kit = useKit();
  const held = useHeld(block, element);
  const kind = element.type === "datepicker" ? "date" : element.type === "timepicker" ? "time" : "datetime-local";
  const shown = kind === "datetime-local" && held ? local(new Date(Number(held) * 1000)) : ((held as string) ?? "");
  const label = plain(element.placeholder) || kit.t(kind === "time" ? "kitPickTime" : "kitPickDay");
  const put = (value: string) => kit.hold(block, element, value === "" ? null : kind === "datetime-local" ? Math.round(new Date(value).getTime() / 1000) : value);
  return <input className="m-kit-when" type={kind} aria-label={label} title={label} value={shown} autoFocus={element.focus_on_load} onChange={(event) => put(event.target.value)} />;
}

function TextField({ block, element }: { block: string; element: Element }) {
  const kit = useKit();
  const value = (useHeld(block, element) as string) ?? "";
  const on = element.dispatch_action_config?.trigger_actions_on ?? ["on_enter_pressed"];
  const same = {
    value,
    autoFocus: element.focus_on_load,
    "aria-label": plain(element.placeholder) || undefined,
    placeholder: plain(element.placeholder),
    maxLength: element.max_length ?? 3000,
    onChange: (event: { target: { value: string } }) => kit.hold(block, element, event.target.value || null),
    onKeyDown: (event: KeyboardEvent) => {
      if (event.key !== "Enter" || event.nativeEvent.isComposing || (element.multiline && !event.metaKey && !event.ctrlKey)) return;
      if (on.includes("on_enter_pressed")) kit.run(block, element, { value });
    },
  };
  if (element.multiline) return <textarea className="m-kit-field" rows={4} {...same} />;
  const kind = element.type === "email_text_input" ? "email" : element.type === "url_text_input" ? "url" : element.type === "number_input" ? "number" : "text";
  return <input className="m-kit-field" type={kind} step={element.is_decimal_allowed ? "any" : undefined} min={element.min_value} max={element.max_value} {...same} />;
}

function RichField({ block, element }: { block: string; element: Element }) {
  const kit = useKit();
  const take = useRef(null);
  const start = useHeld(block, element);
  const [draft] = useState(() => (start ? [start] : undefined));
  return (
    <Composer
      t={kit.t}
      people={kit.people.map(({ id, name }) => ({ id, name }))}
      names={kit.names}
      placeholder={plain(element.placeholder)}
      draft={draft as never}
      takeRef={take}
      field
      onDraft={(_, blocks) => kit.hold(block, element, blocks ? (JSON.parse(blocks) as unknown[])[0] : null)}
    />
  );
}

type Held = { id: string; name: string };

function FilesField({ block, element }: { block: string; element: Element }) {
  const kit = useKit();
  const { t } = kit;
  const files = (useHeld(block, element) as Held[]) ?? [];
  const input = useRef<HTMLInputElement>(null);
  const [why, setWhy] = useState("");
  const [going, setGoing] = useState(false);
  const most = element.max_files ?? 10;
  const add = async (given: File[]) => {
    setGoing(true);
    setWhy("");
    const added: Held[] = [];
    for (const file of given.slice(0, most - files.length)) {
      const went = await upload(file, file.name);
      if ("why" in went) setWhy(whyWords(t, went.why));
      else added.push({ id: went.id, name: file.name });
    }
    // Those past the most aren't put in, and that is said.
    if (given.length > most - files.length) setWhy(t("kitTooManyFiles", { count: most }));
    setGoing(false);
    if (added.length) kit.hold(block, element, [...files, ...added]);
  };
  return (
    <div className="m-kit-files">
      {files.map((file) => (
        <span key={file.id} className="m-chip">{file.name}<button type="button" aria-label={t("removeOne",
          { name: file.name })} onClick={() => kit.hold(block, element, files.filter((one) => one !== file))}><I.Close size={12} /></button></span>
      ))}
      <button type="button" className="m-plain m-small" disabled={going || files.length >= most} onClick={() => input.current?.click()}><I.Upload size={14} /> {t("wfAddFiles")}</button>
      {why && <small className="m-kit-wrong" role="alert">{why}</small>}
      <input ref={input} type="file" multiple={most > 1} hidden aria-label={t("wfAddFiles")} onChange={(event) => (void add([...(event.target.files ?? [])]), (event.target.value = ""))} />
    </div>
  );
}
