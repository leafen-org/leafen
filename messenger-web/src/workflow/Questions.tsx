// A form's questions as its builder writes them: each its words, the kind of
// answer it takes, a hint, whether it must be answered and, for a choice,
// what there is to choose from; moved by its handle's arrows.
import { useState } from "react";

import { Confirm, Over } from "../Confirm";
import * as I from "../icons";
import { useKnown } from "./context";
import { FormFields } from "./FormFields";
import { CHOOSES, newID, QUESTIONS, type Question } from "./model";
import { SelectField } from "../SelectField";
import { QuestionMark } from "./QuestionMark";
import { Said } from "./required";

const MOST = 25;
const blank = (): Question => ({ id: newID("q"), label: "", type: "short", required: true });
// A choice's every option has its words.
const good = (question: Question) => Boolean(question.label.trim()) && (!CHOOSES.has(question.type) || (question.options?.length ? question.options : [""]).every((one) => one.trim()));

export function QuestionsField(props: { questions: Question[]; onChange: (questions: Question[]) => void }) {
  const { t } = useKnown();
  const { questions } = props;
  // The question in its window; preview shows the form as it opens.
  const [editing, setEditing] = useState<Question | null>(null);
  const [preview, setPreview] = useState(false);
  const word = (type: string) => t(QUESTIONS.flat().find(([kind]) => kind === type)?.[1] ?? "wfShort");
  const keep = (question: Question) => {
    const clean = CHOOSES.has(question.type) ? { ...question, options: (question.options ?? []).map((one) => one.trim()).filter(Boolean) } : { ...question, options: undefined };
    props.onChange(questions.some((one) => one.id === question.id) ? questions.map((one) => (one.id === question.id ? clean : one)) : [...questions, clean]);
  };
  const move = (at: number, by: number) => {
    const next = [...questions];
    const [one] = next.splice(at, 1);
    next.splice(at + by, 0, one!);
    props.onChange(next);
  };
  return (
    <div className="m-wf-questions">
      <strong>{t("wfQuestions")}</strong>
      <ol>
        {questions.map((question, at) => (
          <li key={question.id}>
            <button type="button" onClick={() => setEditing(question)}>
              <span>{question.label}</span>
              <small><QuestionMark type={question.type} /> {word(question.type)}</small>
            </button>
            <span className="m-wf-question-tools">
            <button type="button" className="m-icon-button" disabled={at === 0} aria-label={t("moveUp")} title={t("moveUp")} onClick={() => move(at, -1)}><I.CaretUp size={12} /></button>
            <button type="button" className="m-icon-button" disabled={at === questions.length - 1} aria-label={t("moveDown")} title={t("moveDown")} onClick={() => move(at, 1)}><I.Caret size={12} /></button>
            <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={() => props.onChange(questions.filter((one) => one.id !== question.id))}><I.Trash size={14} /></button>
            </span>
          </li>
        ))}
      </ol>
      <div className="m-wf-question-foot">
        <button type="button" className="m-plain m-small" disabled={questions.length >= MOST} onClick={() => setEditing(blank())}><I.Plus size={14} /> {t("wfAddQuestion")}</button>
        <button type="button" className="m-link-button" disabled={questions.length === 0} onClick={() => setPreview(true)}>{t("wfPreviewForm")}</button>
      </div>
      {editing && (
        <QuestionDialog
          key={editing.id}
          question={editing}
          at={questions.findIndex((one) => one.id === editing.id) + 1 || questions.length + 1}
          onClose={() => setEditing(null)}
          onKeep={(question, another) => (keep(question), setEditing(another ? blank() : null))}
          onDrop={() => (props.onChange(questions.filter((one) => one.id !== editing.id)), setEditing(null))}
        />
      )}
      {preview && (
        <Over onClose={() => setPreview(false)}>
          <div className="m-modal m-wf-form" role="dialog" aria-label={t("wfPreviewForm")} onClick={(event) => event.stopPropagation()}>
            <div className="m-dialog-head">
              <h2>{t("wfPreviewForm")}</h2>
              <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setPreview(false)}><I.Close size={18} /></button>
            </div>
            <PreviewFields questions={questions} />
          </div>
        </Over>
      )}
    </div>
  );
}

function PreviewFields(props: { questions: Question[] }) {
  const { t, people, channels } = useKnown();
  const [answers, setAnswers] = useState<Record<string, unknown>>({});
  return <FormFields t={t} questions={props.questions} answers={answers} people={people} channels={channels} onAnswer={(id, value) => setAnswers((now) => ({ ...now, [id]: value }))} />;
}

// Its 완료 is never dim: pressed with what it needs left empty, those are marked
// and it asks whether to keep the question or delete it.
function QuestionDialog(props: { question: Question; at: number; onClose: () => void; onKeep: (question: Question, another: boolean) => void; onDrop: () => void }) {
  const { t } = useKnown();
  const [question, setQuestion] = useState(props.question);
  const [marked, setMarked] = useState(false);
  const [asking, setAsking] = useState(false);
  const set = (next: Partial<Question>) => setQuestion((now) => ({ ...now, ...next }));
  const options = question.options?.length ? question.options : [""];
  const title = t("wfQuestionNumber", { at: props.at });
  const done = () => (good(question) ? props.onKeep(question, false) : (setMarked(true), setAsking(true)));
  const noWords = marked && !question.label.trim();
  return (
    <>
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-question" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <button type="button" className="m-icon-button" aria-label={t("stepBack")} title={t("stepBack")} onClick={props.onClose}><I.CaretLeft size={20} /></button>
          <h2>{title}</h2>
        </div>
        <label className="m-wf-field" aria-invalid={noWords || undefined}>
          <span>{t("wfQuestion")}</span>
          <span className="m-wf-counted"><input autoFocus maxLength={125} value={question.label} onChange={(event) => set({ label: event.target.value })} /><small>{125 - question.label.length}</small></span>
          {noWords && <Said t={t} word="wfQuestionNeeded" />}
        </label>
        <label className="m-wf-field">
          <span>{t("wfQuestionKind")}</span>
          <SelectField label={t("wfQuestionKind")} value={question.type} onChange={(type) => set({ type })}
            options={QUESTIONS.flat().map(([type, name]) => ({ value: type, label: t(name), icon: <QuestionMark type={type} size={16} /> }))} />
        </label>
        {CHOOSES.has(question.type) && (
          <div className="m-wf-field m-wf-options">
            <span>{t("choicesWord")}</span>
            {options.map((option, at) => (
              <div key={at} className="m-wf-option" aria-invalid={(marked && !option.trim()) || undefined}>
                <input
                  value={option}
                  maxLength={75}
                  aria-label={t("choicePlaceholder", { at: at + 1 })}
                  placeholder={t("choicePlaceholder", { at: at + 1 })}
                  onChange={(event) => set({ options: options.map((one, index) => (index === at ? event.target.value : one)) })}
                />
                <button type="button" className="m-icon-button" aria-label={t("delete")} onClick={() => set({ options: options.filter((_, index) => index !== at) })}><I.Close size={14} /></button>
                {marked && !option.trim() && <Said t={t} word="wfOptionNeeded" />}
              </div>
            ))}
            <button type="button" className="m-plain m-small" disabled={options.length >= 100} onClick={() => set({ options: [...options, ""] })}><I.Plus size={14} /> {t("addChoice")}</button>
          </div>
        )}
        <label className="m-wf-field">
          <span>{t("wfHint")}</span>
          <input maxLength={150} value={question.hint ?? ""} placeholder={t("wfHintExample")} onChange={(event) => set({ hint: event.target.value || undefined })} />
          <small className="m-dim">{t("wfHintHelp")}</small>
        </label>
        <label className="m-wf-check">
          <input type="checkbox" checked={question.required ?? false} onChange={(event) => set({ required: event.target.checked })} /> {t("wfRequired")}
        </label>
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" disabled={!good(question)} onClick={() => props.onKeep(question, true)}>{t("wfAnotherQuestion")}</button>
          <button type="button" className="m-green" onClick={done}>{t("doneWord")}</button>
        </div>
      </div>
    </Over>
    {asking && (
      <Confirm t={t} title={t("wfKeepQuestion")} help={t("wfKeepQuestionHelp")} no={t("wfKeepEditing")} yes={t("delete")} danger
        onClose={() => setAsking(false)} onYes={props.onDrop} />
    )}
    </>
  );
}
