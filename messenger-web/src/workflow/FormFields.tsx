// A form's questions as whoever fills it in answers them.
import { useRef, useState } from "react";

import { DateField } from "../Calendar";
import { Composer } from "../Composer";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { PeoplePicker, type Choice } from "../PeoplePicker";
import { SelectField } from "../SelectField";
import { upload } from "../useAttachments";
import type { Words } from "../words";
import type { Question } from "./model";

export function FormFields(props: {
  t: Words;
  questions: Question[];
  answers: Record<string, unknown>;
  // The questions left out that can't be.
  missing?: Set<string>;
  people: Choice[];
  channels: Choice[];
  onAnswer: (id: string, value: unknown) => void;
}) {
  const { t } = props;
  return (
    <div className="m-wf-form-fields">
      {props.questions.map((question) => (
        <div key={question.id} className="m-wf-field" aria-invalid={props.missing?.has(question.id) || undefined}>
          {/* As Slack's form: no mark on what must be answered, "(옵션)" on what needn't. */}
          <span>{question.label}{!question.required && <small> {t("formOptional")}</small>}</span>
          <Answer {...props} question={question} value={props.answers[question.id]} onChange={(value) => props.onAnswer(question.id, value)} />
          {question.hint && <small className="m-dim">{question.hint}</small>}
          {props.missing?.has(question.id) && <small className="m-wf-missing" role="alert">{t("wfPleaseAnswer")}</small>}
        </div>
      ))}
    </div>
  );
}

function Answer(props: { t: Words; question: Question; value: unknown; people: Choice[]; channels: Choice[]; onChange: (value: unknown) => void }) {
  const { t, question, onChange } = props;
  const words = typeof props.value === "string" ? props.value : "";
  const some = Array.isArray(props.value) ? (props.value as string[]) : [];
  const take = useRef(null);
  const toggle = (option: string) => onChange(some.includes(option) ? some.filter((one) => one !== option) : [...some, option]);
  switch (question.type) {
    case "long":
      return <textarea rows={4} maxLength={3000} value={words} aria-label={question.label} placeholder={t("wfPleaseAnswer")} onChange={(event) => onChange(event.target.value)} />;
    case "rich_text":
      return (
        <Composer
          t={t}
          people={props.people.map(({ id, name }) => ({ id, name }))}
          placeholder={question.label}
          takeRef={take}
          onDraft={(_, blocks) => void onChange(blocks ? JSON.parse(blocks) : [])}
        />
      );
    case "select":
      return (
        <select value={words} aria-label={question.label} onChange={(event) => onChange(event.target.value)}>
          <option value="">{t("choosePlaceholder")}</option>
          {question.options?.map((option) => <option key={option}>{option}</option>)}
        </select>
      );
    case "multi_select":
    case "checkboxes":
      return (
        <div role="group" aria-label={question.label} className="m-wf-choices">
          {question.options?.map((option) => (
            <label key={option}><input type="checkbox" checked={some.includes(option)} onChange={() => toggle(option)} /> {option}</label>
          ))}
        </div>
      );
    case "radio":
      return (
        <div role="radiogroup" aria-label={question.label} className="m-wf-choices">
          {question.options?.map((option) => (
            <label key={option}><input type="radio" name={question.id} checked={words === option} onChange={() => onChange(option)} /> {option}</label>
          ))}
        </div>
      );
    case "channel":
      // One channel, as Slack's form asks it: a list to pick from, searched as it is typed in.
      return (
        <SelectField label={question.label} placeholder={t("wfPickChannel")} search value={words}
          options={props.channels.map((one) => ({ value: one.id, label: `#${one.name}` }))} onChange={onChange} />
      );
    case "user":
      return (
        <PeoplePicker
          t={t}
          label={question.label}
          placeholder={words ? "" : t("wfPickPeople")}
          choices={props.people}
          picked={words ? [words] : []}
          onPick={(ids) => onChange(ids.at(-1) ?? "")}
        />
      );
    case "users":
    case "channels":
      return (
        <PeoplePicker
          t={t}
          label={question.label}
          placeholder={t(question.type === "users" ? "wfPickPeople" : "wfPickChannel")}
          choices={question.type === "users" ? props.people : props.channels}
          picked={some}
          onPick={onChange}
        />
      );
    case "files":
      return <FilesAnswer t={t} label={question.label} files={some} onChange={onChange} />;
    case "date": {
      // As Slack's form: "날짜 선택" and its month, the day kept as YYYY-MM-DD.
      const [year, month, day] = words.split("-").map(Number);
      return (
        <DateField t={t} language={document.documentElement.lang || navigator.language} label={question.label} whole
          value={words ? new Date(year!, month! - 1, day) : null}
          onPick={(at) => onChange(`${at.getFullYear()}-${String(at.getMonth() + 1).padStart(2, "0")}-${String(at.getDate()).padStart(2, "0")}`)} />
      );
    }
    case "datetime":
      return (
        <input
          type="datetime-local"
          aria-label={question.label}
          onChange={(event) => onChange(event.target.value ? Math.round(new Date(event.target.value).getTime() / 1000) : "")}
        />
      );
    case "number":
      return <input type="number" value={words} aria-label={question.label} onChange={(event) => onChange(event.target.value)} />;
  }
  // As Slack's form, its words fields ask to be filled in.
  return <input type="text" maxLength={3000} value={words} aria-label={question.label} placeholder={t("wfPleaseAnswer")} onChange={(event) => onChange(event.target.value)} />;
}

function FilesAnswer(props: { t: Words; label: string; files: string[]; onChange: (files: string[]) => void }) {
  const { t } = props;
  const input = useRef<HTMLInputElement>(null);
  const [names, setNames] = useState<Record<string, string>>({});
  const [why, setWhy] = useState("");
  const [going, setGoing] = useState(false);
  const add = async (files: File[]) => {
    setGoing(true);
    setWhy("");
    const added: string[] = [];
    for (const file of files) {
      const went = await upload(file, file.name);
      if ("why" in went) setWhy(went.why);
      else {
        added.push(went.id);
        setNames((now) => ({ ...now, [went.id]: file.name }));
      }
    }
    setGoing(false);
    props.onChange([...props.files, ...added]);
  };
  return (
    <div className="m-wf-files">
      {props.files.map((id) => (
        <span key={id} className="m-chip">{names[id] ?? id}<button type="button" aria-label={t("delete")} onClick={() => props.onChange(props.files.filter((one) => one !== id))}><I.Close size={12} /></button></span>
      ))}
      <button type="button" className="m-plain m-small" disabled={going} onClick={() => input.current?.click()}><I.Upload size={14} /> {t("wfAddFiles")}</button>
      {why && <small className="m-wf-missing" role="alert">{whyWords(t, why)}</small>}
      <input ref={input} type="file" multiple hidden aria-label={props.label} onChange={(event) => (void add([...(event.target.files ?? [])]), (event.target.value = ""))} />
    </div>
  );
}
