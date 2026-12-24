// The form a workflow waits on, in a window: its questions, sent in or left.
import { useEffect, useRef, useState } from "react";

import { act } from "../act";
import { ApartButton } from "../apart/ApartButton";
import { channelChoice } from "../channelMark";
import { Confirm, Over } from "../Confirm";
import * as I from "../icons";
import type { Words } from "../words";
import { FormFields } from "./FormFields";
import type { Run } from "./model";

// onLeave: closed unsent — by 닫기, ✕, Esc or a press beside it —, its run
// canceled; with answers given, once asked whether to leave them.
// written: what was answered in it before, elsewhere (a window taken out of
// its page); onApart: takes it out, its answers along; onWritten hears whether
// there are any to lose.
export function FormDialog(props: {
  t: Words; run: Run; people: { id: string; name: string }[]; channels: { id: string; name: string }[]; onSent: () => void; onLeave: () => void;
  written?: Record<string, unknown>; onApart?: (answers: Record<string, unknown>) => void; onWritten?: (any: boolean) => void;
}) {
  const { t, run } = props;
  const form = run.form!;
  const [answers, setAnswers] = useState<Record<string, unknown>>(props.written ?? form.answers ?? {});
  const [missing, setMissing] = useState<Set<string>>(new Set());
  const [going, setGoing] = useState(false);
  const [asking, setAsking] = useState(false);
  // The keys start in its first question.
  const own = useRef<HTMLDivElement>(null);
  useEffect(() => own.current?.querySelector<HTMLElement>(".m-wf-form-fields :is(input:not([type=file]), textarea, select, [contenteditable=true])")?.focus(), []);
  const any = JSON.stringify(answers) !== JSON.stringify(form.answers ?? {});
  useEffect(() => props.onWritten?.(any), [any]);
  const close = () => (any ? setAsking(true) : props.onLeave());
  const empty = (value: unknown) => value === undefined || value === null || (typeof value === "string" && !value.trim()) || (Array.isArray(value) && value.length === 0);
  const submit = async () => {
    const left = new Set(form.questions.filter((one) => one.required && empty(answers[one.id])).map((one) => one.id));
    setMissing(left);
    if (left.size > 0) return;
    setGoing(true);
    const went = await act("workflows.steps.submit", { run_id: run.id, step: form.step, answers: JSON.stringify(answers) });
    setGoing(false);
    if (went) props.onSent();
  };
  if (asking) return <Confirm t={t} title={t("wfFormLeaveTitle")} help={t("wfFormLeaveHelp")} no={t("wfFormKeepEditing")} yes={t("wfFormLeave")} danger stay onClose={() => setAsking(false)} onYes={props.onLeave} />;
  return (
    <Over onClose={close}>
      <div ref={own} className="m-modal m-wf-form" role="dialog" aria-label={form.title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{form.title}</h2>
          {props.onApart && <ApartButton t={t} onPress={() => props.onApart!(answers)} />}
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={close}><I.Close size={18} /></button>
        </div>
        {form.description && <p>{form.description}</p>}
        <FormFields
          t={t}
          questions={form.questions}
          answers={answers}
          missing={missing}
          people={props.people}
          channels={props.channels.map(channelChoice)}
          onAnswer={(id, value) => (setAnswers((now) => ({ ...now, [id]: value })), setMissing((now) => new Set([...now].filter((one) => one !== id))))}
        />
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={close}>{t("close")}</button>
          <button type="button" className="m-green" disabled={going} onClick={() => void submit()}>{form.submit_label || t("wfSubmit")}</button>
        </div>
      </div>
    </Over>
  );
}
