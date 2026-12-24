// A presentation's Slideshow beside Share, a split button: pressed, the show
// from the slide shown; its list, the presenter view — the show with the
// speaker notes and the audience's questions in a window of their own
// (PresenterView.tsx) —, Start from beginning (⌘⇧Enter, which the page answers
// too) and the Presentation display options (DisplayOptions.tsx). Where the
// slides are only read, and no editor runs the show the presenter view follows,
// Presenter view is greyed.
import { useEffect, useState } from "react";
import { CaretDownIcon, PlayIcon } from "@leafen/shared-web/icons";
import { inAppWindow } from "@leafen/shared-web/appWindow";
import { PACKAGED_ORIGINS } from "@leafen/shared-web/packagedOrigins";
import { t } from "./i18n";
import { pressed, shownKeys } from "./menus/keys";
import { DisplayOptions } from "./DisplayOptions";
import "./audience.css";
import { noted } from "./joined";

/** How a slideshow starts: from the slide shown, or from the first. */
export type Started = "shown" | "start";

/**
 * Opens the presenter view's window, the one this presentation has if it is open. In Leafen's app a window asked
 * for one of its pages opens that page in the browser or in a tab, either of which takes the place of the show and
 * ends its full screen, and whose presenter view hears nothing of the show; a window the page fills itself is the
 * app's own, so there the page opens an empty one and points it at the presenter view.
 */
export function openPresenterView(fileId: string) {
  const path = `/office/presentation/d/${encodeURIComponent(fileId)}/present`;
  const name = `leafen-presenter-${fileId}`;
  if (!PACKAGED_ORIGINS.includes(window.location.origin) && !inAppWindow()) return window.open(path, name, "popup,width=1000,height=680");
  // No address: an open presenter view of this presentation is found as it is, a new window opens empty.
  const opened = window.open("", name, "popup,width=1000,height=680");
  if (opened && !opened.location.pathname.endsWith("/present")) opened.location.href = new URL(path, window.location.href).href;
  return opened;
}

export function SlideshowButton({ fileId, onPresent, presenter = true }: {
  fileId: string;
  /** Starts the show from where `from` says, full screen or, `inWindow`, in the page's window. */
  onPresent: (from: Started, inWindow?: boolean) => void;
  /** Whether the presenter view can be had. */
  presenter?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [options, setOptions] = useState(false);
  const choose = (then: () => void) => () => (setOpen(false), then());
  useEffect(() => {
    const press = (event: KeyboardEvent) => {
      if (!pressed("Mod+Shift+Enter", event)) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      onPresent("start");
    };
    window.addEventListener("keydown", press, true);
    return () => window.removeEventListener("keydown", press, true);
  }, [onPresent]);
  const shown = noted(t("present.start"), shownKeys("Mod+Enter"));
  return (
    <span className="head-present-split">
      <button className="pill head-present" aria-label={shown} title={shown} onClick={() => onPresent("shown")}>
        <PlayIcon size={18} />
        <span className="present-word">{t("editor.present")}</span>
      </button>
      <button className="pill head-present-more" aria-label={t("qa.showOptions")} title={t("qa.showOptions")} aria-haspopup="menu" aria-expanded={open}
        onClick={() => setOpen(!open)}><CaretDownIcon size={16} /></button>
      {open && (
        <>
          <div className="link-over" onPointerDown={() => setOpen(false)} />
          <div className="menu-lines head-present-menu" role="menu" aria-label={t("qa.showOptions")} onKeyDown={(event) => event.key === "Escape" && setOpen(false)}>
            <button type="button" role="menuitem" autoFocus={presenter} disabled={!presenter} onClick={choose(() => (openPresenterView(fileId), onPresent("shown")))}>
              <span className="menu-label">{t("qa.presenterView")}<small>{t("qa.presenterViewHint")}</small></span>
            </button>
            <button type="button" role="menuitem" autoFocus={!presenter} onClick={choose(() => onPresent("start"))}>
              <span className="menu-label">{t("qa.fromStart")}</span>
              <span className="menu-keys">{shownKeys("Mod+Shift+Enter")}</span>
            </button>
            <div className="menu-line" role="separator" />
            <button type="button" role="menuitem" onClick={choose(() => setOptions(true))}>
              <span className="menu-label">{t("qa.displayOptions")}</span>
            </button>
          </div>
        </>
      )}
      {options && <DisplayOptions presenter={presenter} onClose={() => setOptions(false)}
        onStart={(withPresenter, from, inWindow) => (withPresenter && openPresenterView(fileId), onPresent(from, inWindow))} />}
    </span>
  );
}
