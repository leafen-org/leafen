// A channel's name, topic or description edited in a small dialog of its
// own, as Slack's: the name as its rename dialog makes it while one types.
import { useEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import { drawAbout, withAbout } from "./channelDrawn";
import type { ConversationObject } from "./conversationsWire.generated";
import { Over } from "./Confirm";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import type { Words } from "./words";

/** A channel as conversations.info answers it, its name always there. */
export type Info = ConversationObject & { name: string };
export type Editing = "name" | "topic" | "purpose" | null;

// A name as Slack's rename dialog makes it while one types.
function channelName(typed: string): string {
  return typed.toLowerCase().replace(/\s/g, "-").slice(0, 80);
}

export function EditDialog(props: { t: Words; info: Info; editing: Exclude<Editing, null>; onClose: () => void; onDrawn: (info: Info) => void; onSaved: (info: Info) => void }) {
  const { t, info, editing } = props;
  const start = editing === "name" ? info.name : editing === "topic" ? (info.topic?.value ?? "") : (info.purpose?.value ?? "");
  const [value, setValue] = useState(start);
  const [refusal, setRefusal] = useState("");
  const method = ({ name: "conversations.rename", topic: "conversations.setTopic", purpose: "conversations.setPurpose" } as const)[editing];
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
        className="m-modal m-edit-dialog"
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
              <span>#</span>
              <input id="m-rename" autoFocus value={value} onChange={(event) => setValue(channelName(event.target.value))} />
              <span className="m-name-left">{80 - value.length}</span>
            </div>
            <p className="m-field-help">{t("renameHelp")}</p>
          </>
        ) : (
          <>
            <div className="m-name-field m-about-field">
              <input
                autoFocus
                value={value}
                maxLength={250}
                placeholder={editing === "topic" ? t("addTopic") : t("addDescription")}
                onChange={(event) => setValue(event.target.value)}
              />
            </div>
            <p className="m-field-help">
              {editing === "topic"
                ? t("topicHelp", { channel: "\u0000" })
                    .split("\u0000")
                    .flatMap((part, index) => (index === 0 ? [part] : [<strong key={index}>#{info.name}</strong>, part]))
                : t("descriptionHelp")}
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
