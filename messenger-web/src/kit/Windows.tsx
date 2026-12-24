// The windows apps open over the screen, modals: one at a time, a pushed one
// over the last, sent in or closed by its own words, what the app finds wrong
// said under each input.
import { useContext, useEffect, useRef, useState } from "react";

import { act } from "../act";
import { callMethod } from "../api";
import { ApartButton } from "../apart/ApartButton";
import { takeOut, takesOut } from "../apart/takeOut";
import { AppMark } from "../apps/AppMark";
import { Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { useLive } from "../liveBus";
import type { Words } from "../words";
import { Blocks } from "./Blocks";
import { KitContext } from "./context";
import { ScreenBoundary } from "../ScreenBoundary";
import { blocksOf, wrongs, type State, type View } from "./model";
import { KitPlaceContext, SCREEN } from "./screen";
import { useKitState } from "./useKitState";
import { plain } from "./Words";

/** start: those a window of its own begins with (ApartPage.tsx), each with what was written in it; onViews hears which
 * are open, onEnd that none is left there. */
export function AppWindows({ t, start, onViews, onEnd }: {
  t: Words; start?: () => { view: View; state?: State }[]; onViews?: (views: View[]) => void; onEnd?: () => void;
}) {
  const [first] = useState(() => start?.() ?? []);
  const [views, setViews] = useState<View[]>(() => first.map((one) => one.view));
  // What is written in each, for a window of its own to go on from; and whether they are on their way to one.
  const written = useRef<Record<string, State>>({});
  const [out, setOut] = useState(false);
  const { channel = "" } = useContext(KitPlaceContext) ?? {};
  useEffect(() => {
    onViews?.(views);
    if (views.length === 0) onEnd?.();
  }, [views]);
  const apart = () => {
    const stack = views.map((view) => view.id), going = new Set(stack);
    void takeOut(t, { channel, views: JSON.stringify(stack.map((id) => ({ view_id: id, state: written.current[id] ?? {} }))) }, {
      hide: () => setOut(true),
      show: () => setOut(false),
      gone: () => (setOut(false), setViews((now) => now.filter((one) => !going.has(one.id)))),
      left: ["apps.views.close", { view_id: stack.at(-1)!, whole: "true", screen: SCREEN }],
    });
  };
  useLive((event) => {
    const view = event.view as View | undefined;
    if (event.type === "view_opened" && view?.type === "modal" && event.screen === SCREEN) {
      setViews((now) => [...(view.previous_view_id ? now : []), view]);
    } else if (event.type === "view_updated" && view?.type === "modal") setViews((now) => now.map((one) => (one.id === view.id ? view : one)));
    else if (event.type === "view_closed") setViews((now) => now.filter((one) => (event.whole ? one.root_view_id !== event.root_view_id : one.id !== event.view_id)));
  });
  // Those under the last stay as they were written, for when it closes.
  return views.map((view, at) => (
    <div key={view.id} hidden={out || at < views.length - 1}>
      <ScreenBoundary t={t} card>
        <Window t={t} view={view} deep={at > 0} held={first.find((one) => one.view.id === view.id)?.state} onWritten={(state) => (written.current[view.id] = state)}
          onApart={takesOut() ? apart : undefined}
          onGone={(whole) => setViews((now) => (whole ? [] : now.filter((one) => one.id !== view.id)))} />
      </ScreenBoundary>
    </div>
  ));
}

function Window({ t, view, deep, held, onWritten, onApart, onGone }: {
  t: Words; view: View; deep: boolean; held?: State; onWritten: (state: State) => void; onApart?: () => void; onGone: (whole: boolean) => void;
}) {
  const [tried, setTried] = useState(false);
  const [refused, setRefused] = useState<Record<string, string>>({});
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  const { kit, state } = useKitState({ at: { view_id: view.id }, blocks: view.blocks, held });
  onWritten(state);
  const app = useContext(KitPlaceContext)?.offers.apps.find((one) => one.id === view.app_id);
  // It takes the keys as it opens: its first field, else itself.
  const own = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const box = own.current;
    if (box && (document.activeElement === box || !box.contains(document.activeElement))) (box.querySelector<HTMLElement>(".m-kit-body input:not([type=file]), .m-kit-body textarea") ?? box).focus();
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
    else if (answer.errors) setRefused(answer.errors);
    else if (answer.closed) onGone(Boolean(answer.cleared));
  };
  return (
    <Over onClose={() => undefined}>
      <div ref={own} tabIndex={-1} className="m-modal m-kit-window" role="dialog" aria-modal="true" aria-label={plain(view.title)} onClick={(event) => event.stopPropagation()} onKeyDown={(event) => event.key === "Escape" && close(false)}>
        <div className="m-dialog-head">
          {deep && <button type="button" className="m-icon-button" aria-label={t("kitBack")} onClick={() => close(false)}><I.ArrowLeft size={18} /></button>}
          <AppMark app={app} size={24} />
          <h2>{plain(view.title)}</h2>
          {onApart && <ApartButton t={t} onPress={onApart} />}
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
