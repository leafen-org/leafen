// A channel's name, topic or description edited in a small dialog of its
// own: the name as the dialog makes it while one types, saved by Enter too;
// a topic and a description of as many lines as are written.
import { useEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import { drawAbout, withAbout } from "./channelDrawn";
import { AT, ChannelMark, ChannelWords } from "./channelMark";
import type { ConversationObject } from "./conversationsWire.generated";
import { Over } from "./Confirm";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import type { Words } from "./words";

/** A channel as conversations.info answers it, its name always there. */
export type Info = ConversationObject & { name: string };
export type Editing = "name" | "topic" | "purpose" | null;

// A name as the dialog makes it while one types: a code channel's as it is
// written, any other's lower-case with no spaces.
function channelName(typed: string, code: boolean): string {
  return (code ? typed : typed.toLowerCase().replace(/\s/g, "-")).slice(0, 80);
}

export function EditDialog(props: { t: Words; info: Info; editing: Exclude<Editing, null>; onClose: () => void; onDrawn: (info: Info) => void; onSaved: (info: Info) => void }) {
  const { t, info, editing } = props;
  const start = editing === "name" ? info.name : editing === "topic" ? (info.topic?.value ?? "") : (info.purpose?.value ?? "");
  const [value, setValue] = useState(start);
  const [refusal, setRefusal] = useState("");
  const method = ({ name: "conversations.rename", topic: "conversations.setTopic", purpose: "conversations.setPurpose" } as const)[editing];
  const code = info.record_channel?.record_type === "agent_channel";
  // Saved, it is out of the way at once and the change drawn; refused, what
  // was there is drawn again and the dialog is back with what was written —
  // or, its window closed meanwhile, why is said over the screen.
  const [sent, setSent] = useState(false);
  const there = useRef(true);
  useEffect(() => {
    there.current = true;
    return () => void (there.current = false);
  }, []);
  async function save() {
    setSent(true);
    setRefusal("");
    drawAbout(info.id, editing, value);
    props.onDrawn(withAbout(info, editing, value));
    const answer = await callMethod(method, { channel: info.id, [editing]: value });
    if (!answer.ok) {
      drawAbout(info.id, editing, start);
      if (!there.current) return broadcast({ type: "refused", why: answer.error, detail: "" });
      props.onDrawn(withAbout(info, editing, start));
      setRefusal(answer.error === "name_taken" ? t("nameTaken") : whyWords(t, answer.error));
      setSent(false);
      return;
    }
    props.onSaved({ ...answer.channel, name: answer.channel.name ?? info.name });
  }
  const title = { name: t("renameTitle"), topic: t("editTopic"), purpose: t("editDescription") }[editing];
  if (sent) return null;
  return (
    <Over onClose={props.onClose}>
      <form
        className={editing === "name" ? "m-modal m-edit-dialog m-edit-name" : "m-modal m-edit-dialog"}
        role="dialog"
        aria-label={title}
        onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => {
          event.preventDefault();
          void save();
        }}
      >
        <div className="m-dialog-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        {editing === "name" ? (
          <>
            <label className="m-field-label" htmlFor="m-rename">{t("channelNameCard")}</label>
            <div className="m-name-field">
              {/* A private channel's lock in the "#"'s place. */}
              {info.is_private ? <ChannelMark locked size={16} /> : <span>#</span>}
              <input id="m-rename" autoFocus value={value} onChange={(event) => setValue(channelName(event.target.value, code))} />
              <span className="m-name-left">{80 - value.length}</span>
            </div>
            <p className="m-field-help">{t(code ? "codeRenameHelp" : "renameHelp")}</p>
          </>
        ) : (
          <>
            <div className="m-name-field m-about-field">
              {/* As many lines as are written: Enter begins another, and it is saved by its button. */}
              <textarea
                autoFocus
                rows={1}
                value={value}
                maxLength={250}
                onFocus={(event) => event.target.setSelectionRange(value.length, value.length)}
                placeholder={editing === "topic" ? t("addTopic") : t("addDescription")}
                onChange={(event) => setValue(event.target.value)}
              />
            </div>
            <p className="m-field-help">
              {editing === "topic" ? (
                <ChannelWords said={t("topicHelp", { channel: AT })} name={info.name} locked={info.is_private} marking="always" bold />
              ) : (
                t("descriptionHelp")
              )}
            </p>
          </>
        )}
        {refusal && <p className="m-start-error">{refusal}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={editing === "name" && (!value || value === start)}>
            {editing === "name" ? t("renameButton") : t("save")}
          </button>
        </div>
      </form>
    </Over>
  );
}
