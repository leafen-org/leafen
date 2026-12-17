// A form made from another step's fields ("다른 단계에서 필드 가져오기"), as
// Slack's: the step whose fields it asks — a list's item added or updated —,
// the list it is of, its title and questions (the list's fields, none of them
// required), then what each of the list's fields is set to: the answer to its
// question. Kept, it is the form and that step after it.
import { useEffect, useState } from "react";

import * as I from "../icons";
import { useKnown, type ListColumn } from "./context";
import { FilePick } from "./fields";
import { newID, type Question, type Step } from "./model";

// The steps whose fields a form may ask, Slack's two of a list.
const FROM = [["list_add", "wfListAdd"], ["list_update", "wfListUpdate"]] as const;
// The fields nobody writes: the list fills them, or a form can't ask them.
const UNWRITTEN = ["created_by", "last_edited_by", "created_time", "last_edited_time", "vote", "attachment", "message", "reference", "canvas"];
// The question a field is asked by.
const ASKED: Record<string, Question["type"]> = {
  number: "number", rating: "number", date: "date", due_date: "date", todo_due_date: "date", select: "select", multi_select: "multi_select",
  user: "user", assignee: "user", todo_assignee: "user", channel: "channel", rich_text: "rich_text",
};
const asked = (column: ListColumn): Question => ({
  id: newID("q"),
  label: column.name,
  type: ASKED[column.type] ?? "short",
  required: false,
  ...(column.type === "select" || column.type === "multi_select" ? { options: (column.options?.choices ?? []).map((choice) => choice.label) } : {}),
});

export function FormImport(props: { onCancel: () => void; onMade: (steps: Step[]) => void; onTitle: (title: string) => void }) {
  const { t, columns, wantList, fileTitles } = useKnown();
  const [from, setFrom] = useState("");
  const [at, setAt] = useState<"step" | "list" | "form" | "fields">("step");
  const [list, setList] = useState("");
  const [title, setTitle] = useState("");
  const [questions, setQuestions] = useState<(Question & { column: string })[]>([]);
  const word = FROM.find(([type]) => type === from)?.[1];
  useEffect(() => wantList(list), [list, wantList]);
  // Once set up, the window is the step's, as Slack's names it.
  useEffect(() => props.onTitle(at === "step" || !word ? "" : t(word)), [at, word]);
  const known = columns[list];
  const toForm = () => {
    setTitle(t(word!));
    setQuestions((known ?? []).filter((column) => !UNWRITTEN.includes(column.type)).map((column) => ({ ...asked(column), column: column.id })));
    setAt("form");
  };
  const make = () => {
    const form: Step = { id: newID("s"), type: "form", inputs: { title, questions: questions.map(({ column: _, ...question }) => question) } };
    const cells = Object.fromEntries(questions.map((question) => [question.column, `{{${form.id}.${question.id}}}`]));
    props.onMade([form, { id: newID("s"), type: from, inputs: { list, cells } }]);
  };
  const linked = (
    <div className="m-wf-import-done">
      <span><strong>{t("wfLinked")}</strong>{t("wfLinkedList", { list: fileTitles[list] || t("untitled") })}</span>
      <button type="button" className="m-link-button" onClick={() => setAt("list")}>{t("edit")}</button>
      {at === "fields" && <><span><strong>{t("wfForms")}</strong>{t("wfFieldsIn", { count: questions.length })}</span><button type="button" className="m-link-button" onClick={() => setAt("form")}>{t("edit")}</button></>}
    </div>
  );
  const buttons = (next: () => void, ready: boolean, last = false) => (
    <div className="m-modal-buttons">
      <button type="button" className="m-plain" onClick={props.onCancel}>{t("cancel")}</button>
      {at !== "step" && <button type="button" className="m-plain" onClick={() => setAt(at === "fields" ? "form" : at === "form" ? "list" : "step")}>{t("stepBack")}</button>}
      <button type="button" className="m-green" disabled={!ready} onClick={next}>{t(last ? "save" : at === "step" ? "wfSetUp" : "next")}</button>
    </div>
  );
  if (at === "step") {
    return (
      <>
        <div className="m-wf-step-body">
          <p className="m-wf-import-note"><strong>{t("wfImportNote")}</strong>{t("wfImportNoteMore")}</p>
          <label className="m-wf-field">
            <span>{t("wfImportFrom")}</span>
            <select value={from} onChange={(event) => setFrom(event.target.value)}>
              <option value="">{t("wfFindStep")}</option>
              <optgroup label={t("lists")}>{FROM.map(([type, one]) => <option key={type} value={type}>{t(one)}</option>)}</optgroup>
            </select>
            <small className="m-dim">{t("wfImportHint")}</small>
          </label>
        </div>
        {buttons(() => setAt("list"), Boolean(from))}
      </>
    );
  }
  if (at === "list") {
    return (
      <>
        <div className="m-wf-step-body">
          <p><strong>{t("wfLinkList")}</strong><br /><small className="m-dim">{t("wfLinkListAbout")}</small></p>
          <div className="m-wf-field"><span>{t("wfPickList")}</span><FilePick kind="list" label={t("wfPickList")} placeholder={t("wfPickList")} value={list} onPick={setList} /></div>
        </div>
        {buttons(toForm, Boolean(list && known))}
      </>
    );
  }
  if (at === "form") {
    return (
      <>
        <div className="m-wf-step-body">
          {linked}
          <p><strong>{t("wfForms")}</strong><br /><small className="m-dim">{t("wfImportFormAbout")}</small></p>
          <label className="m-wf-field"><span>{t("wfFormTitle")}</span><input maxLength={150} value={title} onChange={(event) => setTitle(event.target.value)} /></label>
          <div className="m-wf-questions">
            <strong>{t("wfQuestions")}</strong>
            <ol>
              {questions.map((question) => (
                <li key={question.id}>
                  <span>{question.label} <small className="m-dim">{t("optionalWord")}</small><small><I.ListTable size={12} /> {question.label}</small></span>
                  <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={() => setQuestions((now) => now.filter((one) => one.id !== question.id))}><I.Trash size={14} /></button>
                </li>
              ))}
            </ol>
          </div>
        </div>
        {buttons(() => setAt("fields"), Boolean(title.trim() && questions.length))}
      </>
    );
  }
  return (
    <>
      <div className="m-wf-step-body">
        {linked}
        <p><strong>{t("wfMoreFields")}</strong><br /><small className="m-dim">{t("wfMoreFieldsAbout")}</small></p>
        <table className="m-wf-import-fields">
          <thead><tr><th>{t("wfColumn")}</th><th>{t("wfValue")}</th></tr></thead>
          <tbody>
            {questions.map((question) => (
              <tr key={question.id}><td>{question.label}</td><td><span className="m-var">{`{} ${t("wfAnswerTo", { question: question.label })}`}</span></td></tr>
            ))}
          </tbody>
        </table>
      </div>
      {buttons(make, true, true)}
    </>
  );
}
