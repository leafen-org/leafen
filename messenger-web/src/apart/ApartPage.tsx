// The page of a window taken out of the messenger (takeOut.ts): the window
// alone, as large as the browser's, with what was written in it. It reads who
// there is to choose from and hears the live line as the messenger does, then
// takes what waits for it under the key its address holds — once, so the
// address keeps nothing after. Sent in or closed, the browser's window goes
// too; the browser's window closed is the window closed, and its app hears so.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { loadSession } from "@leafen/shared-web/authSessionStore";

import { sayWhy } from "../act";
import { callLeaving, callMethod } from "../api";
import { loadEmojiNames } from "../emoji";
import { whyWords } from "../FailedLine";
import type { Person } from "../Frame";
import { useKitPlace } from "../kit/AppsHere";
import type { State, View } from "../kit/model";
import { KitPlaceContext, SCREEN } from "../kit/screen";
import { useOffers } from "../kit/useOffers";
import { AppWindows } from "../kit/Windows";
import { plain } from "../kit/Words";
import { broadcast, useLive } from "../liveBus";
import type { LiveEvent } from "../live";
import { sidebarOf } from "../sidebar";
import { Toast } from "../Todos";
import { useAccountLanguage } from "../useAccountLanguage";
import { useLiveLine } from "../useLiveLine";
import { useNamedPlaces } from "../useNamedPlaces";
import { PeopleHere, usePeople } from "../usePeople";
import { useTold, useToast } from "../useRail";
import { useSignedIn } from "../useSignedIn";
import { useWorkspace } from "../useWorkspace";
import { words } from "../words";
import { fileNames } from "../workflow/fileNames";
import { FormDialog } from "../workflow/FormDialog";
import type { Run } from "../workflow/model";
import { apartKey } from "./takeOut";

type Taken = { views: { view: View; state?: State }[]; channel: string } | { run: Run; answers: Record<string, unknown> };

const NOBODY = new Set<string>();
const NONE = {};

// The run whose form it is, among those that wait on the reader.
async function waitingRun(id: string): Promise<Run | null> {
  for (let cursor = "", turn = 0; turn < 100; turn++) {
    const answer = await callMethod("workflows.runs.waiting", cursor ? { cursor } : {});
    if (!answer.ok) return null;
    const found = answer.runs.find((run) => run.id === id && run.form);
    if (found) return found;
    cursor = answer.response_metadata.next_cursor;
    if (!cursor) return null;
  }
  return null;
}

export function ApartPage() {
  const [userId] = useState(() => loadSession()?.user.id ?? "");
  const language = useAccountLanguage(userId);
  useEffect(() => void loadEmojiNames(language), [language]);
  const t = useMemo(() => words(language), [language]);
  const [me, setMe] = useState<Person | null>(null);
  const ws = useWorkspace({ onRead: () => undefined });
  const { phase, setPhase, channels, names, gone } = ws;
  useSignedIn({ setMe, setPhase, loadWorkspace: ws.load });
  const people = usePeople({ read: ws.people, rename: ws.rename, channels });
  const { toast, say, sayFailed, clear } = useToast();
  useTold(t, names, say, sayFailed);
  const sidebar = useMemo(
    () => sidebarOf({ channels, names, gone, unread: NONE, mentioned: NONE, me, language, current: null, drafted: NOBODY }),
    [channels, names, gone, me, language],
  );
  const { everyone } = useNamedPlaces({ current: null, me, channels, names, gone, groups: sidebar.groups, language });
  const offers = useOffers(phase === "ready");

  // Taken once, as the live line is up: what its app draws from then on is heard.
  const [taken, setTaken] = useState<Taken | "gone" | "done" | null>(null);
  const drawn = useRef(new Map<string, View>());
  useLive((event) => {
    const view = event.view as View | undefined;
    if (event.type === "view_updated" && view) drawn.current.set(view.id, view);
  });
  const asked = useRef(false);
  const take = async () => {
    if (asked.current) return;
    asked.current = true;
    const key = apartKey();
    window.history.replaceState(null, "", "/messenger/window");
    if (!key) return setTaken("gone");
    // The page it is of hands it over as this one opens: it may come a moment after.
    let answer = await callMethod("windows.take", { key });
    for (let turn = 0; turn < 20 && !answer.ok && answer.error === "window_not_found"; turn++) {
      await new Promise((done) => window.setTimeout(done, 500));
      answer = await callMethod("windows.take", { key });
    }
    if (!answer.ok) return setTaken("gone");
    if (answer.run_id) {
      const run = await waitingRun(answer.run_id);
      const { written = {}, files = {} } = (answer.answers ?? {}) as { written?: Record<string, unknown>; files?: Record<string, string> };
      for (const [id, name] of Object.entries(files)) fileNames.set(id, name);
      return setTaken(run ? { run, answers: written } : "gone");
    }
    setTaken(answer.views.length > 0 ? { views: answer.views as { view: View; state?: State }[], channel: answer.channel } : "gone");
  };
  useLiveLine({ ready: phase === "ready", onEvent: useCallback((event: LiveEvent) => broadcast(event), []), onFirst: () => void take(), onBack: () => undefined });

  const failed = useCallback((why: string) => sayFailed(whyWords(t, why)), [t]);
  const channel = taken && typeof taken === "object" && "views" in taken ? taken.channel : "";
  const place = useKitPlace({ t, language, names, me: me?.id ?? "", people: everyone, channels: sidebar.channels, channel, offers, failed });

  return (
    <PeopleHere users={people.users} photos={people.photos} icon={ws.icon}>
      <KitPlaceContext.Provider value={place}>
        <div className="m-apart">
          {taken === null && <p className="m-apart-word" role="status">{t(phase === "down" ? "apiDown" : "signingIn")}</p>}
          {(taken === "gone" || taken === "done") && (
            <div className="m-apart-word" role="status">
              <p>{t(taken === "done" ? "apartDone" : "apartGone")}</p>
              <button type="button" className="m-plain" onClick={() => window.close()}>{t("close")}</button>
            </div>
          )}
          {taken && typeof taken === "object" && ("views" in taken
            ? <ApartViews t={t} start={() => taken.views.map((one) => ({ ...one, view: drawn.current.get(one.view.id) ?? one.view }))} onEnd={() => end(setTaken)} />
            : <ApartForm t={t} taken={taken} people={everyone} channels={sidebar.channels} onEnd={() => end(setTaken)} />)}
        </div>
        {toast && <Toast t={t} shown={toast} onClose={clear} />}
      </KitPlaceContext.Provider>
    </PeopleHere>
  );
}

// Over, the browser's window goes too; where it may not close itself, it says it is done.
function end(set: (now: "done") => void) {
  set("done");
  window.close();
}

/** Has something done as the page goes, while it still matters. */
function useLeaving(leave: () => void) {
  const latest = useRef(leave);
  latest.current = leave;
  useEffect(() => {
    const go = () => latest.current();
    window.addEventListener("pagehide", go);
    return () => window.removeEventListener("pagehide", go);
  }, []);
}

type Lang = ReturnType<typeof words>;

function ApartViews({ t, start, onEnd }: { t: Lang; start: () => { view: View; state?: State }[]; onEnd: () => void }) {
  // The window on top, which is the one closed with the browser's.
  const [first] = useState(start);
  const stack = useRef(first.map((one) => one.view));
  const [title, setTitle] = useState(() => plain(first.at(-1)?.view.title));
  const now = (views: View[]) => {
    stack.current = views;
    if (views.length > 0) setTitle(plain(views.at(-1)!.title));
  };
  useEffect(() => void (document.title = title), [title]);
  useLeaving(() => {
    const top = stack.current.at(-1);
    if (top) callLeaving("apps.views.close", { view_id: top.id, whole: "true", screen: SCREEN });
  });
  return <AppWindows t={t} start={() => first} onViews={now} onEnd={onEnd} />;
}

function ApartForm(props: {
  t: Lang; taken: { run: Run; answers: Record<string, unknown> }; people: { id: string; name: string }[]; channels: { id: string; name: string }[]; onEnd: () => void;
}) {
  const { t, taken, onEnd } = props;
  const open = useRef(true);
  const written = useRef(false);
  useEffect(() => void (document.title = taken.run.form!.title), []);
  // With answers in it, the browser asks before it lets them go, as the window's own ✕ does.
  useEffect(() => {
    const ask = (event: BeforeUnloadEvent) => open.current && written.current && event.preventDefault();
    window.addEventListener("beforeunload", ask);
    return () => window.removeEventListener("beforeunload", ask);
  }, []);
  useLeaving(() => open.current && callLeaving("workflows.runs.cancel", { run_id: taken.run.id, step: taken.run.form!.step }));
  const leave = async () => {
    open.current = false;
    const answer = await callMethod("workflows.runs.cancel", { run_id: taken.run.id });
    if (answer.ok) return onEnd();
    open.current = true;
    sayWhy(answer.error);
  };
  return (
    <FormDialog t={t} run={taken.run} written={taken.answers} people={props.people} channels={props.channels}
      onWritten={(any) => (written.current = any)} onSent={() => ((open.current = false), onEnd())} onLeave={() => void leave()} />
  );
}
