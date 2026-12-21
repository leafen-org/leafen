// The values a step may use ("변수"), and words written with them among: a
// value shows as a chip with its name ({} 이름), and is {{its name}} in what
// is kept.
import { keyboardAnew } from "@leafen/shared-web/keyboardAnew";
import { useContext, useEffect, useRef, useState, createContext } from "react";

import { caretInto, choose, escapeHTML, insertWhole } from "../editing";
import { variableSpan } from "../richtext";
import { Under } from "../Under";
import type { Words } from "../words";
import type { Value } from "./model";

/** What the fields of a step's window know: the values before it and how
 * each place they come from is called. */
export const Values = createContext<{ t: Words; values: Value[]; nameOf: (from: string) => string }>({ t: ((word: string) => word) as Words, values: [], nameOf: () => "" });


/** The button that lists the values, by where they come from; where words
 * take any value, each place's "모든 데이터 삽입" puts all of its in at once. */
export function VariableMenu(props: { of?: string[]; label?: string; plain?: boolean; onPick: (value: Value) => void; onPickAll?: (values: Value[]) => void }) {
  const { t, values, nameOf } = useContext(Values);
  const [open, setOpen] = useState(false);
  const [find, setFind] = useState("");
  const wanted = find.trim().toLowerCase();
  const shown = values.filter((one) => (!props.of || props.of.includes(one.type)) && one.label.toLowerCase().includes(wanted));
  const places = [...new Set(shown.map((one) => one.from))];
  const close = () => (setOpen(false), setFind(""));
  const whole = props.onPickAll && !props.of && !wanted;
  const option = (one: Value) => <button key={one.name} type="button" role="option" aria-selected="false" onClick={() => (close(), props.onPick(one))}>{one.label}</button>;
  // A place's values; a step's own before the line, then all of it, when it started and ended (Slack's order).
  const listed = (from: string) => {
    const these = shown.filter((one) => one.from === from);
    if (!whole) return these.map(option);
    const all = <button key="all" type="button" role="option" aria-selected="false" onClick={() => (close(), props.onPickAll!(these))}>{t("wfInsertAll")}</button>;
    if (from === "trigger") return [all, ...these.map(option)];
    const own = these.findIndex((one) => one.name === `${from}.started`);
    const at = own < 0 ? these.length : own;
    return [...these.slice(0, at).map(option), ...(at > 0 ? [<div key="line" className="m-menu-line" role="separator" />] : []), all, ...these.slice(at).map(option)];
  };
  // The box keeps its caret while the list is open.
  return (
    <span className="m-menu-holder">
      <button type="button" className={props.plain ? "m-plain m-small" : "m-var-insert"} aria-expanded={open} onMouseDown={(event) => event.preventDefault()} onClick={() => setOpen(!open)}>{props.label ?? `{} ${t("wfInsertVariable")}`}</button>
      {open && (
        <Under label={t("wfInsertVariable")} onClose={close}>
          <div className="m-var-menu" role="listbox" onMouseDown={(event) => (event.target as HTMLElement).tagName !== "INPUT" && event.preventDefault()}>
            <div className="m-var-menu-head"><strong>{`{} ${t("wfInsertVariable")}`}</strong><small>{t("wfVariablesAbout")}</small></div>
            {values.length > 8 && <input value={find} placeholder={t("wfFindVariable")} onChange={(event) => setFind(event.target.value)} />}
            {places.map((from) => (
              <div key={from} role="group" aria-label={nameOf(from)}>
                <h4>{nameOf(from)}</h4>
                {listed(from)}
              </div>
            ))}
            {places.length === 0 && <p className="m-empty">{t("wfNoVariables")}</p>}
          </div>
        </Under>
      )}
    </span>
  );
}

// What a box holds as kept words: its chips as {{name}}, its lines as lines.
function wordsIn(box: HTMLElement): string {
  let out = "";
  const walk = (node: Node) => {
    if (node.nodeType === Node.TEXT_NODE) out += (node.textContent ?? "").replace(/​/g, "");
    else if (node instanceof HTMLElement) {
      if (node.dataset.variable) out += `{{${node.dataset.variable}}}`;
      else if (node.tagName === "BR") out += node.nextSibling ? "\n" : "";
      else {
        if (node.tagName === "DIV" && out && !out.endsWith("\n")) out += "\n";
        node.childNodes.forEach(walk);
      }
    }
  };
  box.childNodes.forEach(walk);
  return out;
}

/** A field of words that may name values: a line, or several (tall). */
export function VarText(props: { label: string; value: string; placeholder?: string; tall?: boolean; autoFocus?: boolean; of?: string[]; onChange: (value: string) => void }) {
  const { t, values } = useContext(Values);
  const box = useRef<HTMLDivElement>(null);
  const at = useRef<Range | null>(null);
  const kept = useRef<string | null>(null);
  const draw = (text: string) =>
    text.split(/(\{\{[a-zA-Z0-9_.-]+\}\})/).map((part) => {
      const name = /^\{\{(.+)\}\}$/.exec(part)?.[1];
      return name ? `${variableSpan(name, values.find((one) => one.name === name)?.label ?? t("wfGoneVariable"))}​` : escapeHTML(part).replace(/\n/g, "<br>");
    }).join("");
  // Drawn anew only when its value came from elsewhere, never under the caret.
  useEffect(() => {
    if (!box.current || kept.current === props.value) return;
    kept.current = props.value;
    box.current.innerHTML = draw(props.value);
  }, [props.value]);
  useEffect(() => {
    if (props.autoFocus && box.current) caretInto(box.current);
  }, []);
  const changed = () => {
    if (!box.current) return;
    kept.current = wordsIn(box.current);
    props.onChange(kept.current);
  };
  const remember = () => {
    const selection = window.getSelection();
    if (selection?.rangeCount && box.current?.contains(selection.anchorNode)) at.current = selection.getRangeAt(0).cloneRange();
  };
  // Values put in where the caret was: all of a place's one a line (side by side in a line of words).
  const insert = (...these: Value[]) => {
    const field = box.current;
    if (!field) return;
    field.focus();
    if (at.current) choose(at.current);
    else caretInto(field);
    these.forEach((value, index) => {
      if (index > 0) document.execCommand(props.tall ? "insertLineBreak" : "insertText", false, " ");
      insertWhole(variableSpan(value.name, value.label));
    });
    changed();
  };
  return (
    <div className="m-var-field">
      <div
        ref={box}
        className={`m-var-text${props.tall ? " m-var-tall" : ""}${props.value ? "" : " m-blank"}`}
        contentEditable
        role="textbox"
        aria-multiline={props.tall ? "true" : "false"}
        aria-label={props.label}
        data-placeholder={props.placeholder}
        onInput={changed}
        onBlur={remember}
        onKeyDown={(event) => {
          if (event.key === "Enter" && !event.nativeEvent.isComposing) {
            event.preventDefault();
            // The field's own line break, which a phone's keyboard is told of (keyboardAnew.ts).
            if (props.tall) {
              document.execCommand("insertLineBreak");
              keyboardAnew(box.current);
            }
          }
        }}
        onPaste={(event) => {
          event.preventDefault();
          const text = event.clipboardData.getData("text/plain");
          document.execCommand("insertText", false, props.tall ? text : text.replace(/\s*\n\s*/g, " "));
        }}
      />
      {(values.length > 0) && <VariableMenu of={props.of} onPick={insert} onPickAll={(all) => insert(...all)} />}
    </div>
  );
}
