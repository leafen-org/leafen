// A past huddle's topic edited from the Huddles view, as Slack's 주제 편집
// window: a field for the new topic, what it means, Cancel and Save — Save
// only once something is written.
import { useState } from "react";

import { Over } from "../Confirm";
import * as I from "../icons";
import type { Words } from "../words";

export function TopicDialog(props: { t: Words; topic: string; onClose: () => void; onSave: (topic: string) => void }) {
  const { t } = props;
  const [value, setValue] = useState(props.topic);
  const topic = value.trim();
  return (
    <Over onClose={props.onClose}>
      <form
        className="m-modal m-edit-dialog"
        role="dialog"
        aria-label={t("editTopic")}
        onClick={(event) => event.stopPropagation()}
        onKeyDown={(event) => event.key === "Escape" && props.onClose()}
        onSubmit={(event) => {
          event.preventDefault();
          if (topic) props.onSave(topic);
        }}
      >
        <div className="m-dialog-head">
          <h2>{t("editTopic")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        <label className="m-field-label m-huddle-topic-label" htmlFor="m-huddle-topic">{t("huddleTopicNew")}</label>
        <div className="m-name-field m-huddle-topic-field">
          <input id="m-huddle-topic" autoFocus maxLength={100} value={value} placeholder={t("huddleTopicNewHint")} onChange={(event) => setValue(event.target.value)} />
        </div>
        <p className="m-field-help m-huddle-topic-help">{t("huddleTopicShown")}</p>
        <div className="m-modal-buttons m-huddle-topic-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!topic}>{t("save")}</button>
        </div>
      </form>
    </Over>
  );
}
