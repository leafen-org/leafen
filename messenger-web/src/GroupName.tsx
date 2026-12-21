// A group direct message's name, as Slack's "대화 이름 편집" window: any of
// its people names it — free text, shown to all of them — and a blank name
// takes it away; the conversation says so (the server's line). And its
// beginning, as Slack's: the others' faces and whom it is with.
import { Fragment, useState } from "react";

import { callMethod } from "./api";
import { drawAbout } from "./channelDrawn";
import { Over } from "./Confirm";
import { whyWords } from "./FailedLine";
import type { Person } from "./Frame";
import * as I from "./icons";
import { Avatar } from "./ui";
import type { Words } from "./words";

export function GroupWelcome(props: { t: Words; language: string; people: Person[] }) {
  const list = new Intl.ListFormat(props.language, { type: "conjunction" }).formatToParts(props.people.map((person) => `@${person.name}`));
  const [before, after] = props.t("groupIntro", { names: "\u0000" }).split("\u0000");
  return (
    <div className="m-welcome m-dm-welcome">
      <div className="m-group-faces">
        {props.people.map((person) => <Avatar key={person.id} name={person.name} size={56} id={person.id} />)}
      </div>
      <p>
        {before}
        {list.map((part, index) => (part.type === "element" ? <span key={index} className="m-mention">{part.value}</span> : <Fragment key={index}>{part.value}</Fragment>))}
        {after}
      </p>
    </div>
  );
}

export function GroupNameDialog(props: { t: Words; id: string; name: string; people: string; onClose: () => void }) {
  const { t } = props;
  const [value, setValue] = useState(props.name);
  const [refusal, setRefusal] = useState("");
  const [sent, setSent] = useState(false);
  async function save() {
    setSent(true);
    drawAbout(props.id, "name", value.trim());
    const answer = await callMethod("conversations.rename", { channel: props.id, name: value.trim() });
    if (answer.ok) return props.onClose();
    drawAbout(props.id, "name", props.name);
    setRefusal(whyWords(t, answer.error));
    setSent(false);
  }
  const [before, after] = t("groupNameHelp", { people: "\u0000" }).split("\u0000");
  if (sent) return null;
  return (
    <Over onClose={props.onClose}>
      <form
        className="m-modal m-edit-dialog"
        role="dialog"
        aria-label={t("groupNameTitle")}
        onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => {
          event.preventDefault();
          void save();
        }}
      >
        <div className="m-dialog-head">
          <h2>{t("groupNameTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        <div className="m-name-field m-about-field">
          <input autoFocus value={value} maxLength={80} placeholder={t("groupNameAdd")} onChange={(event) => setValue(event.target.value)} />
        </div>
        <p className="m-field-help">
          {before}
          <strong>{props.people}</strong>
          {after}
        </p>
        {refusal && <p className="m-start-error">{refusal}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={value.trim() === props.name}>{t("save")}</button>
        </div>
      </form>
    </Over>
  );
}
