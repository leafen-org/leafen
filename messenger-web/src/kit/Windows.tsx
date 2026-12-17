// The windows apps open over the screen, as Slack's modals: one at a time,
// a pushed one over the last, sent in or closed by its own words, what the
// app finds wrong said under each input.
import { useEffect, useRef, useState } from "react";

import { act } from "../act";
import { callMethod } from "../api";
import { Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { useLive } from "../liveBus";
import type { Words } from "../words";
import { Blocks } from "./Blocks";
import { KitContext } from "./context";
import { ScreenBoundary } from "../ScreenBoundary";
import { blocksOf, wrongs, type View } from "./model";
import { SCREEN } from "./screen";
import { useKitState } from "./useKitState";
import { plain } from "./Words";

export function AppWindows({ t }: { t: Words }) {
  const [views, setViews] = useState<View[]>([]);
  useLive((event) => {
    const view = event.view as View | undefined;
    if (event.type === "view_opened" && view?.type === "modal" && event.screen === SCREEN) {
      setViews((now) => [...(view.previous_view_id ? now : []), view]);
    } else if (event.type === "view_updated" && view?.type === "modal") setViews((now) => now.map((one) => (one.id === view.id ? view : one)));
    else if (event.type === "view_closed") setViews((now) => now.filter((one) => (event.whole ? one.root_view_id !== event.root_view_id : one.id !== event.view_id)));
  });
  // Those under the last stay as they were written, for when it closes.
  return views.map((view, at) => (
    <div key={view.id} hidden={at < views.length - 1}>
      <ScreenBoundary t={t} card>
        <Window t={t} view={view} deep={at > 0} onGone={(whole) => setViews((now) => (whole ? [] : now.filter((one) => one.id !== view.id)))} />
      </ScreenBoundary>
    </div>
  ));
}

function Window({ t, view, deep, onGone }: { t: Words; view: View; deep: boolean; onGone: (whole: boolean) => void }) {
  const [tried, setTried] = useState(false);
  const [refused, setRefused] = useState<Record<string, string>>({});
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  const { kit, state } = useKitState({ at: { view_id: view.id }, blocks: view.blocks });
  // It takes the keys as it opens: its first field, else itself.
  const own = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const box = own.current;
    if (box && !box.contains(document.activeElement)) (box.querySelector<HTMLElement>(".m-kit-body input:not([type=file]), .m-kit-body textarea") ?? box).focus();
  }, []);
  if (!kit) return null;
  const mine = tried ? Object.fromEntries(Object.entries(wrongs(blocksOf(view.blocks), state)).map(([block, word]) => [block, t(word)])) : {};
  const close = (whole: boolean) => {
    onGone(whole);
    // Gone from this screen either way.
    void act("apps.views.close", { view_id: view.id, whole: String(whole), screen: SCREEN });
  };
  const submit = async () => {
    setTried(true);
    setRefused({});
    setWhy("");
    if (Object.keys(wrongs(blocksOf(view.blocks), state)).length > 0) return;
    setGoing(true);
    const answer = await callMethod("apps.views.submit", { view_id: view.id, state: JSON.stringify(state), screen: SCREEN });
    setGoing(false);
    if (!answer.ok) setWhy(answer.error);
    else if (answer.errors) setRefused(answer.errors as Record<string, string>);
    else if (answer.closed) onGone(Boolean(answer.cleared));
  };
  return (
    <Over onClose={() => undefined}>
      <div ref={own} tabIndex={-1} className="m-modal m-kit-window" role="dialog" aria-modal="true" aria-label={plain(view.title)} onClick={(event) => event.stopPropagation()} onKeyDown={(event) => event.key === "Escape" && close(false)}>
        <div className="m-dialog-head">
          {deep && <button type="button" className="m-icon-button" aria-label={t("kitBack")} onClick={() => close(false)}><I.ArrowLeft size={18} /></button>}
          <h2>{plain(view.title)}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => close(true)}><I.Close size={18} /></button>
        </div>
        <KitContext.Provider value={{ ...kit, errors: { ...mine, ...refused } }}>
          <div className="m-kit-body"><Blocks blocks={view.blocks} /></div>
        </KitContext.Provider>
        {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={() => close(false)}>{plain(view.close) || t("cancel")}</button>
          {view.submit && <button type="button" className="m-green" disabled={going || view.submit_disabled} aria-busy={going || undefined} onClick={() => void submit()}>{plain(view.submit)}</button>}
        </div>
      </div>
    </Over>
  );
}
