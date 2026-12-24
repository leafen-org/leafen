// The simplified layout's own parts: its top bar — back and forward, the places
// opened lately, the search along it, the reader's menu, what can be made new,
// help, and turning it off —, the workspace's page with its tabs a row each,
// and over anything else the way to where the reader is, each step of it a way
// back. What each of them shows is the same screen's as ever, one at a time
// (oneAtATime.ts, simple.css).
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { Fragment, useState, type ReactNode } from "react";

import "./simple.css";

import { MarkOf } from "./channelMark";
import { Over } from "./Confirm";
import type { FrameProps } from "./Frame";
import type { HuddlePlaces } from "./huddle/HuddlesTop";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { setMyPref, useMyPref } from "./myPrefs";
import { ProfileMenu } from "./ProfileMenu";
import { NewMenu, RecentMenu, WorkspaceMark } from "./RailMenus";
import type { RailTab } from "./railTabs";
import { setSimple, toLanding, toList, useLanding, useWelcoming, welcomed } from "./oneAtATime";
import { ThemeDrawn } from "./Themes";
import { IconButton } from "./ui";
import { useGivenName } from "./useTabTitle";
import type { Word, Words } from "./words";

export function SimpleTop({ t, language, search, me, sidebar }: {
  t: Words; language: string; search: ReactNode; me: { id: string; name: string } | null; sidebar: HuddlePlaces;
}) {
  const welcoming = useWelcoming();
  return (
    <header className="m-top m-simple-top">
      <IconButton label={t("back")} onClick={() => window.history.back()}><I.ArrowLeft size={18} /></IconButton>
      <IconButton label={t("forward")} onClick={() => window.history.forward()}><I.ArrowRight size={18} /></IconButton>
      <RecentMenu t={t} />
      {search}
      <ThemeDrawn />
      {me && <ProfileMenu t={t} language={language} me={me} size={28} />}
      <NewMenu t={t} sidebar={sidebar} me={me?.id ?? ""} />
      <IconButton label={t("help")} onClick={() => broadcast({ type: "open_shortcuts" })}><I.Help size={18} /></IconButton>
      <IconButton label={t("simpleOff")} onClick={() => setSimple(false)}><I.OpenInNew size={18} /></IconButton>
      {welcoming && <SimpleWelcome t={t} onClose={welcomed} />}
    </header>
  );
}

// What each of the pages in a conversation's place is called.
const PAGES: Record<NonNullable<FrameProps["pageRow"]>, Word> = { directory: "directories", saved: "saved", compose: "newMessage", outbox: "draftsSent", threads: "threads", huddles: "huddles", unreads: "unreads", sessions: "agentSessions" };

/** What fills the screen inside a tab, as the way to it calls it; nothing for one of a tab's own pages. */
export function placeWords(t: Words, o: Pick<FrameProps, "page" | "pageRow" | "current">, name: string): ReactNode {
  if (o.page) return o.pageRow && t(PAGES[o.pageRow]);
  return o.current?.kind === "channel" ? <><MarkOf id={o.current.id} size={13} /> {name}</> : name;
}

export type SimpleTab = { tab: RailTab; label: string; icon: ReactNode; on: boolean; count?: number; run?: () => void };

const Count = ({ count }: { count?: number }) => (count ? <span className={`m-rail-badge${count < 0 ? " m-rail-dot" : ""}`}>{count < 0 ? "" : count > 99 ? "99+" : count}</span> : null);

/** The workspace's page while it is the one that shows, else the way to what does. */
export function SimpleNav({ t, workspace, tabs, inside, place, thread, onCloseThread }: {
  t: Words; workspace: string; tabs: SimpleTab[];
  // Whether something opened from the tab's list fills the screen, what it is called, and whether its thread does.
  inside: boolean; place?: ReactNode; thread: boolean; onCloseThread: () => void;
}) {
  const landing = useLanding(), given = useGivenName();
  const waits = tabs.reduce((sum, one) => sum + Math.max(0, one.count ?? 0), 0);
  if (landing) {
    return (
      <nav className="m-landing" aria-label={workspace}>
        <div className="m-landing-head"><WorkspaceMark t={t} workspace={workspace} /><h1>{workspace}</h1></div>
        <div role="tablist" aria-orientation="vertical">
          {tabs.map((one) => (
            <button key={one.tab} type="button" role="tab" aria-selected={one.on} className={one.count ? "m-landing-tab m-unread" : "m-landing-tab"} onClick={() => (toList(), !one.on && one.run?.())}>
              <span className="m-landing-tile">{one.icon}<Count count={one.count} /></span>
              <span>{one.label}</span>
            </button>
          ))}
        </div>
      </nav>
    );
  }
  const here = tabs.find((one) => one.on);
  const steps: [string, ReactNode, () => void][] = [
    ["workspace", <>{workspace} {waits > 0 && <Count count={waits} />}</>, toLanding],
    ...(here ? [["tab", here.label, () => (thread && onCloseThread(), inside && toList(thread))] as [string, ReactNode, () => void]] : []),
    ...(inside && (place || given) ? [["place", place || given, () => thread && onCloseThread()] as [string, ReactNode, () => void]] : []),
    ...(inside && thread ? [["thread", t("thread"), () => undefined] as [string, ReactNode, () => void]] : []),
  ];
  return (
    <nav className="m-crumbs" aria-label={t("simpleWay")}>
      {steps.map(([key, words, go], at) => (
        <Fragment key={key}>
          {at > 0 && <I.CaretRight size={12} />}
          <button type="button" aria-current={at === steps.length - 1 ? "page" : undefined} onClick={go}>{words}</button>
        </Fragment>
      ))}
    </nav>
  );
}

/** The first time it is turned on: what it is, the browser's zoom, and how a
 * message's tools show in it — folded in its ⋮, or whole under the pointer. */
export function SimpleWelcome({ t, onClose }: { t: Words; onClose: () => void }) {
  const [step, setStep] = useState(0);
  const tools = useMyPref("simple_tools");
  const mac = /Mac|iPhone|iPad/.test(navigator.platform);
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-simple-welcome" role="dialog" aria-label={t(step === 0 ? "simpleWelcome" : step === 1 ? "simpleZoom" : "simpleTools")} onClick={(event) => event.stopPropagation()}>
        {step === 0 && <div className="m-simple-picture" aria-hidden="true"><I.BulletList size={96} /></div>}
        <div className="m-dialog-head">
          <h2>{t(step === 0 ? "simpleWelcome" : step === 1 ? "simpleZoom" : "simpleTools")}</h2>
          <IconButton label={t("close")} onClick={onClose}><I.Close size={18} /></IconButton>
        </div>
        {step === 0 && <p>{t("simpleWelcomeAbout")}</p>}
        {step === 1 && <p>{sentencePlaces({ keys: <><kbd>{mac ? "⌘" : "Ctrl"}</kbd> + <kbd>+</kbd></> }, (at) => t("simpleZoomAbout", at))}</p>}
        {step === 2 && (
          <div className="m-simple-tools" role="radiogroup" aria-label={t("simpleTools")}>
            {([["", "simpleToolsFolded", "simpleToolsFoldedAbout"], ["hover", "simpleToolsHover", "simpleToolsHoverAbout"]] as const).map(([value, word, about]) => (
              <label key={value} className={tools === value ? "m-simple-tool m-on" : "m-simple-tool"}>
                <input type="radio" name="simple-tools" checked={tools === value} onChange={() => void setMyPref("simple_tools", value)} />
                <span><strong>{t(word)}</strong><small className="m-dim">{t(about)}</small></span>
              </label>
            ))}
          </div>
        )}
        <div className="m-dialog-foot m-simple-foot">
          {step > 0 && <button type="button" className="m-outline" onClick={() => setStep(step - 1)}>{t("goBack")}</button>}
          <button type="button" className="m-green" autoFocus onClick={() => (step < 2 ? setStep(step + 1) : onClose())}>{t(step < 2 ? "next" : "done")}</button>
        </div>
      </div>
    </Over>
  );
}
