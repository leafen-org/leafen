// Adding people by an email no one here has, as Slack's three windows after
// 추가: which organization they are of — another one's, invited to this
// channel alone, or this workspace's, invited into it with a message —, what
// that organization's people may do in the channel (post and invite their
// coworkers, the choice at first, or only post), and a note sent with the
// invitation, its mail shown on asking. Back goes a window back, all chosen
// and written kept; only the last window's button sends.
import { type ReactNode } from "react";

import { Over } from "./Confirm";
import { GuideLink } from "./guide";
import { ShareWhy } from "./ShareWhy";
import * as I from "./icons";
import type { Words } from "./words";

/** The windows: 1 the organization, 2 the channel's permissions, 3 the note. */
export type OutsideStep = 1 | 2 | 3;

export type OutsideChoices = {
  // Of another organization, or of this workspace.
  org: "outside" | "workspace";
  // Only post (Slack's external_limited), or post and invite.
  limited: boolean;
  note: string;
  // The workspace invitation's words.
  message: string;
  preview: boolean;
};

export const FIRST_CHOICES: OutsideChoices = { org: "outside", limited: false, note: "", message: "", preview: false };

// How long a note may be, as the server keeps it.
const MOST_NOTE = 560;

export function OutsideSteps(props: {
  t: Words;
  step: OutsideStep;
  emails: string[];
  channel: string;
  workspace: string;
  inviter: string;
  choices: OutsideChoices;
  going: boolean;
  why: string;
  onChoose: (next: Partial<OutsideChoices>) => void;
  // 0 is the window they were added in.
  onStep: (step: OutsideStep | 0) => void;
  onSend: () => void;
  onClose: () => void;
}) {
  const { t, step, emails, choices } = props;
  const many = emails.length > 1;
  const who = emails.join(", ");
  const title = step === 1 ? t(many ? "connectStepNewMany" : "connectStepNewOne") : step === 2 ? t("connectPermTitle") : t("connectReadyTitle");
  const sends = step === 3 || (step === 1 && choices.org === "workspace");
  const next = () => (sends ? props.onSend() : props.onStep(step === 1 ? 2 : 3));
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-steps" role="dialog" aria-label={`${title} ${who}`} onClick={(event) => event.stopPropagation()}>
        <div className="m-steps-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={20} /></button>
        </div>
        <div className="m-steps-who">
          {step === 1 && who}
          {step === 2 && named(t(many ? "connectPermWhyMany" : "connectPermWhyOne"), joined(t, emails))}
          {step === 3 && (
            <span className="m-steps-company">
              <I.Directory size={16} />
              <span><strong>{t(many ? "connectReadyFromMany" : "connectReadyFromOne")}</strong> {who}</span>
            </span>
          )}
        </div>
        <div className="m-steps-body">
          {step === 1 && <Organization {...props} />}
          {step === 2 && (
            <fieldset className="m-steps-set">
              <legend>{t(many ? "connectPermCanMany" : "connectPermCanOne")}</legend>
              <Choice name="outside-permission" on={!choices.limited} pick={() => props.onChoose({ limited: false })} title={t("connectPermFull")} about={t("connectPermFullAbout")} />
              <Choice name="outside-permission" on={choices.limited} pick={() => props.onChoose({ limited: true })} title={t("connectPermPost")} about={t("connectPermPostAbout")} />
            </fieldset>
          )}
          {step === 3 && <Note {...props} />}
          {props.why && <ShareWhy t={t} why={props.why} />}
        </div>
        <div className="m-modal-buttons m-steps-foot">
          {step === 2 && <GuideLink to="what-people-of-another-organization-may-do" marked>{t("connectPermLearn")}</GuideLink>}
          <button type="button" className="m-plain" onClick={() => props.onStep(step === 1 ? 0 : step === 2 ? 1 : 2)}>{t("stepBack")}</button>
          <button type="button" className="m-green" disabled={props.going} onClick={next}>
            {step === 3 ? t(many ? "connectSendMany" : "connectSendOne") : t("next")}
          </button>
        </div>
      </div>
    </Over>
  );
}

// The first window's two cards, and, for this workspace's, its message.
function Organization(props: Parameters<typeof OutsideSteps>[0]) {
  const { t, choices } = props;
  return (
    <>
      <fieldset className="m-steps-set">
        <legend>{t("connectStepFrom")}</legend>
        <div className="m-steps-cards">
          <Card on={choices.org === "outside"} pick={() => props.onChoose({ org: "outside" })} picture={<I.Send size={44} />}
            title={t("connectStepOutside")} about={t("connectStepOutsideAbout")} />
          <Card on={choices.org === "workspace"} pick={() => props.onChoose({ org: "workspace" })} picture={<I.People size={44} />}
            title={t("connectStepOwn")} about={t("connectStepOwnAbout", { workspace: props.workspace })} />
        </div>
      </fieldset>
      {choices.org === "workspace" && (
        <label className="m-steps-label">
          <span>{t("connectStepMessage")} <span className="m-dim">{t("connectStepOptional")}</span></span>
          <textarea rows={3} maxLength={1000} value={choices.message} placeholder={t("connectStepMessageHint")} onChange={(event) => props.onChoose({ message: event.target.value })} />
        </label>
      )}
    </>
  );
}

// The last window's note, inside the mail it goes in when that is shown.
function Note(props: Parameters<typeof OutsideSteps>[0]) {
  const { t, choices } = props;
  const field = (
    <span className="m-steps-note">
      <textarea autoFocus rows={4} maxLength={MOST_NOTE} value={choices.note} placeholder={t("connectNoteHint")} aria-label={t("connectNoteLabel")}
        onChange={(event) => props.onChoose({ note: event.target.value })} />
      {!choices.preview && <span className="m-steps-left" aria-hidden>{MOST_NOTE - [...choices.note].length}</span>}
    </span>
  );
  const subject = t("connectMailSubject", { person: props.inviter, channel: props.channel });
  return (
    <>
      <div className="m-steps-label"><span>{t("connectNoteLabel")}</span></div>
      {choices.preview ? (
        <div className="m-steps-mail">
          <p className="m-steps-mail-meta">{t("connectMailTo", { to: props.emails.join(", ") })}<br />{t("connectMailSubjectLine", { subject })}</p>
          <p className="m-steps-mail-line">{t("connectMailLine", { person: props.inviter, channel: props.channel })}</p>
          {field}
        </div>
      ) : field}
      <button type="button" className="m-marker-link m-steps-preview" onClick={() => props.onChoose({ preview: !choices.preview })}>
        {t(choices.preview ? "connectMailHide" : "connectMailShow")}
      </button>
    </>
  );
}

function Card(props: { on: boolean; pick: () => void; picture: ReactNode; title: string; about: string }) {
  return (
    <label className="m-steps-card" data-on={props.on || undefined}>
      <span className="m-steps-picture" aria-hidden>{props.picture}</span>
      <span className="m-steps-card-words">
        <input type="radio" name="outside-org" checked={props.on} onChange={props.pick} />
        <span><strong>{props.title}</strong><br /><span className="m-dim">{props.about}</span></span>
      </span>
    </label>
  );
}

function Choice(props: { name: string; on: boolean; pick: () => void; title: string; about: string }) {
  return (
    <label className="m-steps-choice">
      <input type="radio" name={props.name} checked={props.on} onChange={props.pick} />
      <span><strong>{props.title}</strong><br /><span className="m-dim">{props.about}</span></span>
    </label>
  );
}

// The addresses as a sentence says them: "a", "a and b", "a, b and c".
function joined(t: Words, emails: string[]): string[] {
  return emails.map((one, at) => (at === 0 ? one : (at === emails.length - 1 ? t("connectPermAnd") : t("connectPermComma")) + one));
}

// A sentence whose {who} are the addresses, each in bold.
function named(sentence: string, who: string[]): ReactNode {
  const [before, after = ""] = sentence.split("{who}");
  return (
    <span>
      {before}
      {who.map((one, at) => {
        const [joiner, address] = at === 0 ? ["", one] : splitJoiner(one);
        return <span key={at}>{joiner}<strong>{address}</strong></span>;
      })}
      {after}
    </span>
  );
}

// "님과 b" → ["님과 ", "b"]: what joins an address, and the address.
function splitJoiner(word: string): [string, string] {
  const at = word.search(/\S+@\S+$/);
  return at < 0 ? ["", word] : [word.slice(0, at), word.slice(at)];
}
