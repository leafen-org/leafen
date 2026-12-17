// The Slideshow list's Presentation display options, as the original's
// window: the presenter view or not, from the first slide or the one shown,
// full screen or not, and on which screen — this one, the only one a page
// may show on. The original's ask to reach more displays is the browser's
// window management, which a slideshow drawn in the page has no use for.
import { useState } from "react";
import { t, type MessageKey } from "./i18n";
import type { Started } from "./SlideshowButton";

export function DisplayOptions({ presenter: may, onStart, onClose }: {
  /** Whether the presenter view can be had: where the slides are only read, it can't. */
  presenter: boolean;
  /** Starts the show: with the presenter view or not, from the first slide or the one shown, in the page's window or full screen. */
  onStart: (presenter: boolean, from: Started, inWindow: boolean) => void;
  onClose: () => void;
}) {
  const [presenter, setPresenter] = useState(false);
  const [first, setFirst] = useState(false);
  const [whole, setWhole] = useState(true);
  const box = (label: MessageKey, on: boolean, set: (on: boolean) => void, hint?: MessageKey, off = false) => (
    <label className="field check-line display-option">
      <input type="checkbox" checked={on} disabled={off} onChange={(event) => set(event.target.checked)} />
      <span>{t(label)}{hint && <small>{t(hint)}</small>}</span>
    </label>
  );
  return (
    <div className="scrim">
      <form className="dialog display-options" role="dialog" aria-modal="true" aria-labelledby="display-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}
        onSubmit={(event) => (event.preventDefault(), onClose(), onStart(presenter && may, first ? "start" : "shown", !whole))}>
        <h2 id="display-title">{t("qa.displayOptions")}</h2>
        {box("qa.presenterView", presenter && may, setPresenter, "qa.presenterViewHint", !may)}
        {box("qa.fromFirst", first, setFirst)}
        {box("qa.fullScreen", whole, setWhole)}
        <h3>{t("qa.showOn")}</h3>
        <label className="field check-line display-option">
          <input type="radio" checked readOnly />
          <span>{t("qa.thisScreen")}</span>
        </label>
        <div className="dialog-buttons">
          <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
          <button type="submit" className="pill primary" autoFocus>{t("qa.startShow")}</button>
        </div>
      </form>
    </div>
  );
}
