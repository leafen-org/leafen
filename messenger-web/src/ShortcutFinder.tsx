// "앱에 연결 › 더 많은 메시지 바로 가기…": every shortcut the workspace's apps
// offer on a message, found by its name or its app's over the message it would
// be used on, and the way to put in more apps.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import { AppMark } from "./apps/AppMark";
import { Over } from "./Confirm";
import * as I from "./icons";
import type { AppLine } from "./kit/useOffers";
import { broadcast } from "./liveBus";
import type { Words } from "./words";
import "./shortcutFinder.css";

type Offered = { app_id: string; callback_id: string; name: string };

export function ShortcutFinder(props: {
  t: Words;
  card: ReactNode;
  shortcuts: Offered[];
  apps: AppLine[];
  back?: () => HTMLElement | null | undefined;
  onPick: (shortcut: Offered) => void;
  onClose: () => void;
}) {
  const { t } = props;
  const [typed, setTyped] = useState("");
  const [chosen, setChosen] = useState(0);
  const field = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const wanted = typed.trim().toLowerCase();
  const appOf = (one: Offered) => props.apps.find((app) => app.id === one.app_id);
  const found = props.shortcuts.filter((one) => `${one.name} ${appOf(one)?.name ?? ""}`.toLowerCase().includes(wanted));
  const at = Math.min(chosen, Math.max(0, found.length - 1));
  // Chosen by a key, it comes into view.
  useEffect(() => void list.current?.children[at]?.scrollIntoView({ block: "nearest" }), [at]);
  const onKey = (event: KeyboardEvent) => {
    if (event.nativeEvent.isComposing || found.length === 0) return;
    if (event.key === "Enter") return event.preventDefault(), props.onPick(found[at]!);
    if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
    event.preventDefault();
    setChosen((at + (event.key === "ArrowDown" ? 1 : found.length - 1)) % found.length);
  };
  return (
    <Over onClose={props.onClose} back={props.back}>
      <div className="m-modal m-shortcut-finder" role="dialog" aria-label={t("shortcutUse")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("shortcutUse")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-shortcut-finder-card">{props.card}</div>
        <div className="m-shortcut-finder-in">
          <label className="m-shortcut-finder-field">
            <I.Search size={18} />
            <input ref={field} autoFocus value={typed} role="combobox" aria-expanded={found.length > 0} aria-controls="m-shortcuts-found" aria-activedescendant={found.length > 0 ? `m-shortcut-${at}` : undefined}
              aria-label={t("shortcutFind")} placeholder={t("shortcutFind")} onChange={(event) => (setTyped(event.target.value), setChosen(0))} onKeyDown={onKey} />
            {typed && <button type="button" className="m-icon-button m-small" aria-label={t("clearWord")} title={t("clearWord")} onClick={() => (setTyped(""), field.current?.focus())}><I.Close size={14} /></button>}
          </label>
          <div id="m-shortcuts-found" ref={list} role="listbox" aria-label={t("shortcutFind")}>
            {found.map((one, index) => (
              <div key={`${one.app_id}-${one.callback_id}`} id={`m-shortcut-${index}`} role="option" aria-selected={index === at} className="m-shortcut-found" onMouseMove={() => setChosen(index)}
                onMouseDown={(event) => event.preventDefault()} onClick={() => props.onPick(one)}>
                <AppMark app={appOf(one)} size={20} />
                <span>{one.name}</span>
                <small className="m-dim">{appOf(one)?.name}</small>
              </div>
            ))}
          </div>
          {found.length === 0 && (
            <p className="m-shortcut-finder-none" role="status">{wanted ? sentencePlaces({ words: <strong>{typed.trim()}</strong> }, (place) => t("shortcutNone", place)) : t("shortcutNoneYet")}</p>
          )}
        </div>
        <div className="m-shortcut-finder-foot">
          <button type="button" className="m-link-button m-plain-weight" onClick={() => (props.onClose(), broadcast({ type: "open_tools", open: "apps" }))}>{t("shortcutMore")}</button>
        </div>
      </div>
    </Over>
  );
}
