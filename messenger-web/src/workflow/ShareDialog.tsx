// Sharing a workflow in a message, as Slack's window: whom it goes to — a
// channel or a person, picked from a list that narrows as one types —, words
// of one's own if one likes, and the card the message shows the workflow by.
// It goes as a message with the workflow's link, under which every reader's
// screen draws that card.
import { useRef, useState, type MutableRefObject } from "react";

import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { act, acted } from "../act";
import { Composer, type Taken } from "../Composer";
import { Over } from "../Confirm";
import * as I from "../icons";
import { PeoplePicker } from "../PeoplePicker";
import { useKnown } from "./context";
import type { Workflow } from "./model";
import { Card } from "./PublishDialog";

export function ShareDialog(props: { workflow: Workflow; link: string; say: (text: string) => void; onClose: () => void }) {
  const known = useKnown();
  const { t } = known;
  const [to, setTo] = useState<string[]>([]);
  const [going, setGoing] = useState(false);
  const take: MutableRefObject<(() => Taken) | null> = useRef(null);
  const choices = [...known.channels.map((one) => ({ ...one, icon: <I.Hash size={14} /> })), ...known.people];
  const send = async () => {
    const note = take.current?.();
    const address = `${linkOrigin()}${props.link}`;
    const linked = { type: "rich_text", elements: [{ type: "rich_text_section", elements: [{ type: "link", url: address }] }] };
    const said = typeof note === "object" ? note : null;
    const blocks = said?.blocks ? [...(JSON.parse(said.blocks) as unknown[]), linked] : [linked];
    setGoing(true);
    for (const id of to) {
      let channel = id;
      // A person's: the direct message with them, opened if it isn't.
      if (!id.startsWith("C")) {
        const opened = await acted("conversations.open", { users: id });
        channel = opened.ok ? (opened.channel?.id ?? "") : "";
      }
      if (!channel || !(await act("chat.postMessage", { channel, text: said ? `${said.text}\n${address}` : address, blocks: JSON.stringify(blocks) }))) {
        setGoing(false);
        said?.restore("");
        return;
      }
    }
    setGoing(false);
    props.say(t("wfShareSent"));
    props.onClose();
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-publish" role="dialog" aria-label={t("wfShareTitle")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("wfShareTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-wf-field">
          <span>{t("wfShareTo")}</span>
          <small className="m-dim">{t("wfShareToAbout")}</small>
          <PeoplePicker t={t} autoFocus label={t("wfShareTo")} placeholder={t("wfShareFind")} choices={choices} picked={to} onPick={setTo} />
        </div>
        <div className="m-wf-message">
          <Composer t={t} language={known.language} people={known.people.map(({ id, name }) => ({ id, name }))} names={known.names} placeholder={t("wfShareNote")} takeRef={take} />
        </div>
        <div className="m-wf-field">
          <span>{t("wfPreview")}</span>
          <small className="m-dim">{t("wfPreviewAbout")}</small>
          <Card workflow={props.workflow} />
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={to.length === 0 || going} onClick={() => void send()}>{t("sendWord")}</button>
        </div>
      </div>
    </Over>
  );
}
