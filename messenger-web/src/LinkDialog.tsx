// Adding a link, as Slack's dialog: its words and where it goes.
import { useState } from "react";

import * as I from "./icons";
import { linkTarget } from "./mrkdwn";
import type { Words } from "./words";

export function LinkDialog(props: { t: Words; start: { text: string; url: string }; onClose: () => void; onSave: (text: string, url: string) => void }) {
  const { t } = props;
  const [text, setText] = useState(props.start.text);
  const [url, setUrl] = useState(props.start.url);
  const [refused, setRefused] = useState(false);
  return (
    <div className="m-modal-back" role="presentation" onClick={props.onClose}>
      <form
        className="m-modal m-edit-dialog"
        role="dialog"
        aria-label={t("addLink")}
        onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => {
          event.preventDefault();
          const written = url.trim();
          if (!written) return;
          // An address without its kind is a web address; one of a kind a
          // message can't lead to is refused, saying so.
          const target = linkTarget(/^[a-z][a-z0-9+.-]*:/i.test(written) ? written : `https://${written}`);
          if (!target) {
            setRefused(true);
            return;
          }
          props.onSave(text.trim(), target);
        }}
      >
        <div className="m-dialog-head">
          <h2>{t("addLink")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        <label className="m-field-label" htmlFor="m-link-text">{t("linkText")}</label>
        <div className="m-name-field">
          <input id="m-link-text" autoFocus value={text} onChange={(event) => setText(event.target.value)} />
        </div>
        <label className="m-field-label" htmlFor="m-link-url">{t("linkUrl")}</label>
        <div className="m-name-field">
          <input id="m-link-url" value={url} aria-invalid={refused} onChange={(event) => { setUrl(event.target.value); setRefused(false); }} />
        </div>
        {refused && <p className="m-field-error" role="alert">{t("linkKindRefused")}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!url.trim()}>{t("save")}</button>
        </div>
      </form>
    </div>
  );
}
