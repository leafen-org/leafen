// A canvas's "자동화 관리" beside it, as Slack's: its variables — blanks by
// name for what each copy is to say there —, and the workflow that asks for
// them in a form, makes a copy with the answers in their places and gives
// it to who answered.
import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { useState } from "react";

import { Over } from "../Confirm";
import * as I from "../icons";
import type { Word, Words } from "../words";
import { newID, type Definition, type Step } from "../workflow/model";
import { KIND_MARKS, variablesOf, type VariableKind, type VariableMade } from "./variable";

const KINDS: [VariableKind, Word][] = [["text", "wfTypeText"], ["user", "wfTypeUser"], ["channel", "wfTypeChannel"], ["date", "blockDate"]];
// The question a form asks for each kind.
const ASKED: Record<VariableKind, string> = { text: "short", user: "user", channel: "channel", date: "date" };
const MOST_NAME = 80;

/** Puts a variable at the caret, or in place of the words chosen; under
 * everything when nothing was being written. */
export function putVariable(editor: Editor, made: VariableMade) {
  const node = { type: "variable", attrs: made };
  if (editor.state.selection.$from.parent.type.name === "title") editor.chain().focus().insertContentAt(editor.state.doc.content.size, { type: "paragraph", content: [node, { type: "text", text: " " }] }).run();
  else editor.chain().focus().insertContent([node, { type: "text", text: " " }]).run();
}

/** The workflow a canvas's variables make: a form asking for each, a copy
 * filled with what was answered, given to who answered and told them. */
function workflowOf(t: Words, canvas: string, title: string, variables: VariableMade[]): Definition {
  const questions = variables.map((one) => ({ id: newID("q"), label: one.name, type: ASKED[one.kind], required: true }));
  const form: Step = { id: newID("s"), type: "form", inputs: { title, questions } };
  const copy: Step = { id: newID("s"), type: "canvas_copy", inputs: { canvas, title, values: Object.fromEntries(variables.map((one, at) => [one.name, `{{${form.id}.${questions[at]!.id}}}`])) } };
  const made = `{{${copy.id}.canvas}}`;
  const who = [`{{${form.id}.user}}`];
  const said = [{ type: "rich_text", elements: [{ type: "rich_text_section", elements: [{ type: "text", text: `${t("variableCopyMade")} ` }, { type: "variable", name: `${copy.id}.canvas`, label: t("wfNewCanvas") }] }] }];
  const share: Step = { id: newID("s"), type: "canvas_share", inputs: { canvas: made, users: who, access: "write" } };
  return { trigger: { type: "link" }, steps: [form, copy, share, { id: newID("s"), type: "send_user", inputs: { users: who, message: said } }] };
}

export function VariableDialog(props: { t: Words; name: string; onClose: () => void; onDone: (made: VariableMade) => void }) {
  const { t } = props;
  const [name, setName] = useState(props.name.slice(0, MOST_NAME));
  const [kind, setKind] = useState<VariableKind>("text");
  const done = name.trim();
  return (
    <Over onClose={props.onClose}>
      <form className="m-modal m-canvas-variable-ask" role="dialog" aria-label={t("variableAdd")} onClick={(event) => event.stopPropagation()} onSubmit={(event) => (event.preventDefault(), done && props.onDone({ name: done, kind }))}>
        <h2>{t("variableAdd")}</h2>
        <p>{t("variableAbout")}</p>
        <label>
          <strong>{t("variableName")}</strong>
          <input autoFocus value={name} maxLength={MOST_NAME} onChange={(event) => setName(event.target.value)} />
          <small>{t("variableNameHint")}</small>
        </label>
        <label>
          <strong>{t("variableKind")}</strong>
          <select value={kind} onChange={(event) => setKind(event.target.value as VariableKind)}>
            {KINDS.map(([one, word]) => <option key={one} value={one}>{t(word)}</option>)}
          </select>
        </label>
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!done}>{t("doneWord")}</button>
        </div>
      </form>
    </Over>
  );
}

export function CanvasAutomations(props: { t: Words; editor: Editor; id: string; title: string; writing: boolean; onAdd: () => void; onBuild: (workflow: string) => void; onClose: () => void }) {
  const { t, editor } = props;
  const [tab, setTab] = useState<"variables" | "workflow">("variables");
  const [going, setGoing] = useState(false);
  const variables = JSON.parse(useEditorState({ editor, selector: ({ editor: now }) => JSON.stringify(variablesOf(now.state.doc)) })) as VariableMade[];
  const setUp = async () => {
    setGoing(true);
    const { makeWorkflow } = await import("../workflow/Builder");
    const title = props.title || t("untitled");
    const id = await makeWorkflow(title, workflowOf(t, props.id, title, variables), t("variableWorkflowAbout"));
    setGoing(false);
    if (id) props.onBuild(id);
  };
  // Every place it stands in, as one step to take back.
  const takeOut = (name: string) => {
    const change = editor.state.tr;
    editor.state.doc.descendants((node, at) => {
      if (node.type.name === "variable" && node.attrs.name === name) change.delete(change.mapping.map(at), change.mapping.map(at + node.nodeSize));
    });
    editor.view.dispatch(change);
  };
  const add = props.writing && <button type="button" className="m-outline m-small" onClick={props.onAdd}>{t("variableAdd")}</button>;
  return (
    <aside className="m-canvas-side" aria-label={t("automationTab")}>
      <div className="m-canvas-side-head">
        <h2>{t("automationTab")}</h2>
        <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
      </div>
      <div className="m-canvas-side-tabs" role="tablist">
        {(["variables", "workflow"] as const).map((one) => (
          <button key={one} type="button" role="tab" aria-selected={tab === one} onClick={() => setTab(one)}>{t(one === "variables" ? "variablesWord" : "workflowWord")}</button>
        ))}
      </div>
      <div className="m-canvas-side-body" role="tabpanel">
        {tab === "workflow" ? (
          <div className="m-canvas-side-card">
            <strong>{t("variableWorkflow")}</strong>
            <p>{t("variableWorkflowAbout")}</p>
            {variables.length === 0 && <p>{t("variableNone")}</p>}
            {variables.length === 0 ? (
              <button type="button" className="m-link-button" onClick={() => setTab("variables")}><I.ArrowLeft size={14} /> {t("variableGo")}</button>
            ) : (
              <button type="button" className="m-outline m-small" disabled={going} onClick={() => void setUp()}>{t("listWfSetUp")}</button>
            )}
          </div>
        ) : (
          <>
            {variables.length === 0 && (
              <div className="m-canvas-side-card">
                <strong>{t("variableLead")}</strong>
                <p>{t("variableLeadAbout")}</p>
                {add}
              </div>
            )}
            {variables.map((one) => {
              const Icon = KIND_MARKS[one.kind] ?? I.Formatting;
              return (
                <div key={one.name} className="m-canvas-side-line">
                  <Icon size={16} />
                  <span>{one.name}</span>
                  {props.writing && <button type="button" className="m-icon-button" aria-label={t("variableRemove", { name: one.name })} title={t("remove")} onClick={() => takeOut(one.name)}><I.Trash size={16} /></button>}
                </div>
              );
            })}
            {variables.length > 0 && add}
          </>
        )}
      </div>
    </aside>
  );
}
