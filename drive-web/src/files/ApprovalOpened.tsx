// One approval in its pane: how it stands and by when, a reviewer's answer,
// whom it waits for, and what was said and done. What is asked before an
// answer, a due time or a cancelling is a card over it; those added, or put in
// another's place, are picked on a page of the pane.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { giveWordsBack } from "@leafen/shared-web/wordsBack";
import { useDialogKeyboard } from "../dialogs/dialogKeyboard";
import { ApiError, type Approval, type DriveFile, type DriveUser } from "../api";
import type { Asked } from "./approvalBand";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { Field, MessageField, PickButton, useEscape } from "../share/parts";
import { keyOf, PeopleField, type Chip } from "../share/PeopleField";
import { useDrive } from "../state";
import { ApprovalAccess } from "./ApprovalAccess";
import { DueButton, named, numbered, Reviewer, stepped, toneOf, writtenDue } from "./approvalParts";
import { listed, namesTogether } from "../i18n/joined";

export type Act = "approve" | "decline" | "cancel" | "comment" | "reassign" | "due";
/** The places in the pane's head before its title and after it. */
export type Head = { lead: HTMLElement | null; tail: HTMLElement | null };
type Asking = { kind: "approve" | "decline" | "cancel" | "dueGone" } | { kind: "due"; when: string };

const answered = { APPROVED: "APPROVE", DECLINED: "DECLINE" } as const;

export function ApprovalOpened({ file, approval, writer, head, onBack, onNew, onAct, asked }: {
  file: DriveFile; approval: Approval; writer: boolean; head: Head; onBack: () => void; /** A new request, where one may be made now. */ onNew?: () => void;
  /** The answer asked first, as the band over the file opens it here with its own. */ asked?: Asked | null;
  /** Whether it was done, or the refusal of reviewers who can't comment on the file. */ onAct: (method: Act, message?: string, more?: object) => Promise<boolean | ApiError>;
}) {
  const { about } = useDrive();
  const [asking, setAsking] = useState<Asking | null>(null);
  const [replacing, setReplacing] = useState<DriveUser | "new" | null>(null);
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => void (asked?.kind && setAsking({ kind: asked.kind })), [asked]);
  const running = approval.status === "IN_PROGRESS";
  const isMe = (person: DriveUser) => person.me || person.permissionId === about.user.permissionId;
  const mine = approval.reviewerResponses.find(({ reviewer }) => isMe(reviewer));
  const may = running && (writer || approval.initiator.me);
  // Reviewers added who can't comment on the file, as the request asks of them: how they will, before they are asked.
  const [shut, setShut] = useState<{ chips: Chip[]; message: string; more: object } | null>(null);
  const run = async (method: Act, words = "", more: object = {}) => {
    setBusy(true);
    const done = await onAct(method, words, more);
    setBusy(false);
    setAsking(null);
    setReplacing(null);
    return done === true;
  };
  const reassign = async (chips: Chip[], message: string, more: object, without = false) => {
    setBusy(true);
    const done = await onAct("reassign", message, without ? { ...more, leafenWithoutAccess: true } : more);
    setBusy(false);
    if (done instanceof ApiError) return setShut({ chips: chips.filter((chip) => done.about.includes(keyOf(chip))), message, more });
    setShut(null);
    if (done) setReplacing(null);
  };
  const lead = (back: () => void) => head.lead && createPortal(
    <button className="icon-button small" aria-label={t("share.back")} onClick={back}><Icon name="back" size={20} /></button>, head.lead);
  if (replacing) {
    return (
      <>
        {lead(() => setReplacing(null))}
        <PickReviewer
          title={t(replacing === "new" ? "approval.add" : "approval.replace")} most={replacing === "new" ? undefined : 1} busy={busy} onClose={() => setReplacing(null)}
          onPick={(chips, message) => {
            const added = chips.map((chip) => ({ addedReviewerEmail: keyOf(chip) }));
            void reassign(chips, message, replacing === "new" ? { addReviewers: added } : { replaceReviewers: [{ ...added[0], removedReviewerEmail: replacing.permissionId }] });
          }}
        />
        {shut && (
          <ApprovalAccess file={file} people={shut.chips} busy={busy} onBack={() => setShut(null)} onSend={(without) => reassign(shut.chips, shut.message, shut.more, without)} />
        )}
      </>
    );
  }
  const log = [...approval.log].reverse();
  const when = (person: DriveUser, response: keyof typeof answered) => log.find((entry) => entry.kind === answered[response] && entry.user.permissionId === person.permissionId)?.time;
  return (
    <div className="approvals opened">
      {lead(onBack)}
      {may && head.tail && createPortal(
        <PickButton className="dots" label={<Icon name="more" size={20} />} name={t("row.more")} picks={[{ label: t("approval.cancel"), onPick: () => setAsking({ kind: "cancel" }) }]} />, head.tail)}
      <div className="approval-top">
        <h3 className={toneOf(approval.status)}>{t(`approval.status.${approval.status}` as MessageKey)}</h3>
        {may && <DueButton pill={false} value={approval.dueTime ?? ""} onPick={(due) => setAsking({ kind: "due", when: due })} />}
      </div>
      {running && approval.dueTime && (may
        ? <DueButton pill value={approval.dueTime} onPick={(due) => setAsking(due ? { kind: "due", when: due } : { kind: "dueGone" })} />
        : <p className="approval-said">{t("approval.dueOn", { when: writtenDue(approval.dueTime) })}</p>)}
      {!running && approval.completeTime && <p className="approval-said">{t("approval.day", { date: numbered(approval.completeTime) })}</p>}
      {running && mine && (
        <div className="approval-answer">
          <button className="share-pill filled" disabled={busy || mine.response === "APPROVED"} onClick={() => setAsking({ kind: "approve" })}>{t("approval.approve")}</button>
          <button className="share-pill" disabled={busy} onClick={() => setAsking({ kind: "decline" })}>{t("approval.decline")}</button>
        </div>
      )}
      {!running && onNew && (
        <button className="approval-new" onClick={onNew}>
          <Icon name="edit" size={20} /> {t("approval.new")}
        </button>
      )}
      <div className="approval-who-head">
        <h4>{t("approval.count", { count: approval.reviewerResponses.length })}</h4>
        {running && writer && (
          <button className="icon-button small" aria-label={t("approval.add")} data-tip={t("approval.add")} onClick={() => setReplacing("new")}>
            <Icon name="share" size={22} />
          </button>
        )}
      </div>
      <ul className="approval-people">
        {approval.reviewerResponses.map(({ reviewer, response }) => {
          const at = response === "NO_RESPONSE" ? undefined : when(reviewer, response);
          return (
            <li key={reviewer.permissionId}>
              <Reviewer person={reviewer} response={running || response !== "NO_RESPONSE" ? response : null} />
              <span className="share-names">
                <span className="share-name">{named(reviewer)}</span>
                <span className="share-under">
                  {t(response === "NO_RESPONSE" && !running ? "approval.response.none" : (`approval.response.${response}` as MessageKey))}
                  {at && <span className="approval-at">{stepped(at)}</span>}
                </span>
              </span>
              {running && response === "NO_RESPONSE" && (writer || isMe(reviewer)) && (
                <PickButton className="dots" label={<Icon name="more" size={20} />} name={t("row.more")} picks={[{ label: t("approval.replace"), onPick: () => setReplacing(reviewer) }]} />
              )}
            </li>
          );
        })}
      </ul>
      <h4>{t("approval.activity")}</h4>
      <form
        className="approval-reply"
        onSubmit={(event) => {
          event.preventDefault();
          // The words leave the field as they go, so what is typed straight after is the next comment's; words that
          // didn't go come back to it.
          const words = text.trim();
          if (!words || busy) return;
          const going = run("comment", words);
          setText("");
          void going.then((done) => done || giveWordsBack(words, setText, " "));
        }}
      >
        <input className="text-field" aria-label={t("approval.commentPlaceholder")} placeholder={t("approval.commentPlaceholder")} value={text} onChange={(event) => setText(event.target.value)} />
        <button className="icon-button small" aria-label={t("share.send")} disabled={busy || !text.trim()}>
          <Icon name="send" size={20} />
        </button>
      </form>
      <ol className="approval-told">
        {log.map((entry, index) => <Step key={log.length - index} entry={entry} />)}
      </ol>
      {asking && (
        <AskCard
          asking={asking} busy={busy} onNo={() => setAsking(null)}
          onYes={(message) => void (asking.kind === "due" ? run("due", "", { dueTime: asking.when }) : asking.kind === "dueGone" ? run("due", "", { dueTime: "" }) : run(asking.kind, message))}
        />
      )}
    </div>
  );
}

/** A step of the approval: who took it and what it was, when, and under them what came with it. */
function Step({ entry }: { entry: Approval["log"][number] }) {
  const response = entry.kind === "APPROVE" ? "APPROVED" : entry.kind === "DECLINE" ? "DECLINED" : null;
  const names = (entry.reviewers ?? []).map(named);
  // Asked before whom it asked was kept, a request says only that it was made.
  const did = (entry.kind === "COMMENT" ? null : `approval.told.${entry.kind === "START" && !names.length ? "ASKED" : entry.kind}`) as MessageKey | null;
  return (
    <li>
      <div className="approval-step">
        <Reviewer person={entry.user} response={response} />
        <div>
          <span>{did ? sentencePlaces({ who: <b>{named(entry.user)}</b> }, (at) => t(did, { names: namesTogether(names), count: entry.reviewers?.length ?? 1, ...at }),
            (said) => <span className={response ? toneOf(response) : undefined}>{said}</span>) : <b>{named(entry.user)}</b>}</span>
          <span className="share-under">{stepped(entry.time)}</span>
        </div>
      </div>
      {(entry.kind === "ADD" || entry.kind === "REASSIGN") && names.length > 0 && <p>{listed(names)}</p>}
      {entry.dueTime && (
        <p className={entry.kind === "DUE_GONE" ? "approval-when gone" : "approval-when"}>
          <span><Icon name="clock" size={14} /> {t("approval.dueTitle")}</span> <span>{writtenDue(entry.dueTime, ", ")}</span>
        </p>
      )}
      {entry.message && <p className="approval-words">{t("approval.quoted", { words: entry.message })}</p>}
    </li>
  );
}

/** What is asked before something is done with the approval, with a message where it takes one. */
function AskCard({ asking, busy, onYes, onNo }: { asking: Asking; busy: boolean; onYes: (message: string) => void; onNo: () => void }) {
  const [message, setMessage] = useState("");
  useEscape(onNo);
  const keyboard = useDialogKeyboard();
  const { kind } = asking;
  const dated = kind === "due" || kind === "dueGone";
  const title = t(`approval.ask.${kind}` as MessageKey);
  const words = { approve: "approval.approve", decline: "approval.decline", due: "approval.dueAdd", dueGone: "approval.dueDelete", cancel: "approval.cancel" } as const;
  return (
    <>
      <div className="scrim clear" onMouseDown={onNo} />
      <div className="approval-ask" {...keyboard} role="alertdialog" aria-label={title}>
        <h3>{title}</h3>
        {dated ? <p>{t("approval.dueTells")}</p> : (
          <Field label={t("approval.words")} filled={Boolean(message)}>
            <input
              aria-label={t("approval.words")} autoFocus value={message} onChange={(event) => setMessage(event.target.value)}
              onKeyDown={(event) => event.key === "Enter" && !event.nativeEvent.isComposing && !busy && onYes(message)}
            />
          </Field>
        )}
        <div className="approval-ask-foot">
          <button className="text-button" onClick={onNo}>{t(kind === "cancel" ? "dialog.close" : "dialog.cancel")}</button>
          <button className={`share-pill filled ${kind}`} disabled={busy} onClick={() => onYes(message)}>{kind === "approve" && <Icon name="check" size={18} />} {t(words[kind])}</button>
        </div>
      </div>
    </>
  );
}

/** Those asked now, or who is asked in another's place, with a word to them. */
function PickReviewer({ title, most, busy, onClose, onPick }: { title: string; most?: number; busy: boolean; onClose: () => void; onPick: (chips: Chip[], message: string) => void }) {
  const [chips, setChips] = useState<Chip[]>([]);
  const [message, setMessage] = useState("");
  return (
    <div className="approvals picking">
      <h3>{title}</h3>
      <PeopleField label={title} chips={chips} onChips={setChips} groups={false} self typed most={most} />
      <MessageField label={t("approval.addWords")} value={message} onChange={setMessage} />
      <div className="approval-ask-foot">
        <button className="text-button" onClick={onClose}>{t("dialog.cancel")}</button>
        <button className="share-pill filled" disabled={busy || !chips.length} onClick={() => onPick(chips, message)}>{t("approval.send")}</button>
      </div>
    </div>
  );
}
