import type { CSSProperties, ReactNode } from "react";
import { GuideAgentFace, GuideChat, GuideChatAnswer, GuideChatAsk, GuideComposer, GuideWriteHint } from "@/components/guide/GuideChat";
import { GuideCaret, GuideClick, GuideCursor, GuideWindowBar } from "@/components/guide/GuideParts";
import { guideKeyCap } from "@/lib/menuKeyHint";
import s from "./AgentPasteGuide.module.css";
import { pageMarkSource } from "@/lib/pageMark";

/** What the agent paste guide's screens say, from the sources the real screens read. */
export type AgentPasteGuideWords = {
  /** Which of Leafen's screens the guide stands on: the first run's step, or Settings › Agents. */
  place: "firstRun" | "settings";
  leafenWindow: string;
  stepTitle: string;
  stepBody: string;
  copy: string;
  more: string;
  later: string;
  copied: string;
  /** "Connected: My AI agent", as the step says it. */
  connected: string;
  connectedBody: string;
  continueLabel: string;
  navAgents: string;
  settingsLead: string;
  pasteHint: string;
  connectedListTitle: string;
  /** The agent in the pictures: the person's own, whichever it is, so no product's name. */
  agentName: string;
  agentGreeting: string;
  writeHint: string;
  paste: string;
  /** What the copied text asks, in a line; the rest of it shows as grey lines. */
  pasted: string;
  agentStart: string;
  agentAsks: string;
  allow: string;
  allowed: string;
  agentDone: string;
};

const at = (ms: number) => ({ "--at": `${ms}ms` }) as CSSProperties;
const between = (from: number, until: number) => ({ "--at": `${from}ms`, "--until": `${until}ms` }) as CSSProperties;
const until = (ms: number) => ({ "--until": `${ms}ms` }) as CSSProperties;

/**
 * The guide's four screens: Leafen's [Copy text], the text pasted into an
 * agent's chat and sent, the agent asking to be allowed, and Leafen saying it
 * connected. Leafen's screens are its own, drawn as they are where the guide
 * stands; the agent's is the guides' plain chat (GuideChat), with no product's
 * name, command, address or terminal in it, so that whoever never saw one
 * sees the three things they do themselves: copy, paste, allow.
 */
export function agentPasteGuideScreens(W: AgentPasteGuideWords): ReactNode[] {
  const settings = W.place === "settings";
  const pasted = (
    <span className={s.pasted}>
      {W.pasted}
      <i aria-hidden="true" />
      <i aria-hidden="true" />
    </span>
  );
  return [
    settings ? settingsScreen(W, false) : stepScreen(W, false),
    // Still, for a person who asked for less motion: the text in the box, and
    // the key that put it there.
    <GuideChat
      title={W.agentName}
      composer={(
        <div className={s.writingPlace}>
          <span className={`${s.keycap} ${s.flash} ${s.stillShown}`} style={between(700, 2300)}>
            {W.paste}
            <b dir="ltr">{guideKeyCap("⌘V")}</b>
          </span>
          <GuideComposer send={<GuideCursor path={[{ at: 2100, on: "composer" }, { at: 2800, x: 0, y: 0 }]} clickAt={3000} />}>
            <GuideClick at={300} />
            <div className={s.stack}>
              <span className={s.vanish} style={until(1100)}><GuideWriteHint><GuideCaret />{W.writeHint}</GuideWriteHint></span>
              <span className={`${s.flash} ${s.stillShown}`} style={between(1100, 3200)}>{pasted}</span>
              <span className={`${s.appear} ${s.stillLeftOut}`} style={at(3200)}><GuideWriteHint>{W.writeHint}</GuideWriteHint></span>
            </div>
          </GuideComposer>
        </div>
      )}
    >
      <div className={`${s.stack} ${s.opening}`}>
        <div className={`${s.greeting} ${s.vanish} ${s.stillShown}`} style={until(3200)}>
          <GuideAgentFace large />
          <span>{W.agentGreeting}</span>
        </div>
        <div className={`${s.sent} ${s.appear} ${s.stillLeftOut}`} style={at(3200)}><GuideChatAsk>{pasted}</GuideChatAsk></div>
      </div>
    </GuideChat>,
    // Still: the agent asking, its button not pressed yet.
    <GuideChat title={W.agentName} composer={<GuideComposer><GuideWriteHint>{W.writeHint}</GuideWriteHint></GuideComposer>}>
      <GuideChatAsk>{pasted}</GuideChatAsk>
      <GuideChatAnswer className={s.fadeIn} style={at(400)}>
        {W.agentStart}
        <div className={`${s.askCard} ${s.fadeIn}`} style={at(1100)}>
          <strong>{W.agentAsks}</strong>
          <div className={s.stack}>
            <span className={`${s.allow} ${s.vanish} ${s.stillShown}`} style={until(3000)}>
              {W.allow}
              <GuideCursor path={[{ at: 1700, x: 60, y: 70 }, { at: 2500, x: 0, y: 0 }]} clickAt={2700} />
            </span>
            <span className={`${s.allowed} ${s.appear} ${s.stillLeftOut}`} style={at(3000)}>{`✓ ${W.allowed}`}</span>
          </div>
        </div>
      </GuideChatAnswer>
      <GuideChatAnswer className={`${s.fadeIn} ${s.stillLeftOut}`} style={at(3500)}>{W.agentDone}</GuideChatAnswer>
    </GuideChat>,
    settings ? settingsScreen(W, true) : stepScreen(W, true),
  ];
}

/** The first run's agents step: copying the text, or the agent connected. */
function stepScreen(W: AgentPasteGuideWords, connected: boolean): ReactNode {
  return (
    <>
      <GuideWindowBar title={W.leafenWindow} />
      <div className={s.leafen}>
        <div className={s.panel}>
          <span className={s.brand}>
            <img src={pageMarkSource()} alt="" />
            Leafen
          </span>
          {connected ? (
            <>
              <strong className={`${s.title} ${s.fadeIn}`} style={at(300)}>{W.connected}</strong>
              <span className={`${s.body} ${s.fadeIn}`} style={at(300)}>{W.connectedBody}</span>
              <span className={`${s.copyWide} ${s.fadeIn}`} style={at(300)}>{W.continueLabel}</span>
            </>
          ) : (
            <>
              <strong className={s.title}>{W.stepTitle}</strong>
              <span className={s.body}>{W.stepBody}</span>
              <span className={s.copyWide}>
                {W.copy}
                <GuideCursor path={[{ at: 300, x: 120, y: 90 }, { at: 1200, x: 0, y: 0 }]} clickAt={1500} />
              </span>
              <span className={s.fold}>{`▸ ${W.more}`}</span>
              <span className={s.later}>{W.later}</span>
            </>
          )}
        </div>
        {connected ? null : <span className={`${s.toast} ${s.fadeIn}`} style={at(1700)}>{W.copied}</span>}
      </div>
    </>
  );
}

/** Settings › Agents: copying the text, or the agent connected and listed. */
function settingsScreen(W: AgentPasteGuideWords, connected: boolean): ReactNode {
  return (
    <>
      <GuideWindowBar title={W.leafenWindow} />
      <div className={s.settings}>
        <div className={s.settingsNav} aria-hidden="true">
          <i />
          <i />
          <i />
          <span>{W.navAgents}</span>
          <i />
          <i />
        </div>
        <div className={s.settingsMain}>
          <strong className={s.settingsTitle}>{W.navAgents}</strong>
          <span className={s.settingsLead}>{W.settingsLead}</span>
          <div className={s.settingsRow}>
            <span className={s.settingsHint}>{W.pasteHint}</span>
            <span className={s.copyBlue}>
              {W.copy}
              {connected ? null : <GuideCursor path={[{ at: 300, x: -90, y: 100 }, { at: 1200, x: 0, y: 0 }]} clickAt={1500} />}
            </span>
          </div>
          {connected ? (
            <>
              <div className={`${s.connectedNow} ${s.fadeIn}`} style={at(300)}>
                <strong>{W.connected}</strong>
                <span>{W.connectedBody}</span>
              </div>
              <strong className={s.listTitle}>{W.connectedListTitle}</strong>
              <div className={`${s.listRow} ${s.fadeIn}`} style={at(300)}>
                <strong>{W.agentName}</strong>
              </div>
            </>
          ) : (
            <span className={s.settingsHint}>{`▸ ${W.more}`}</span>
          )}
        </div>
        {connected ? null : <span className={`${s.toast} ${s.fadeIn}`} style={at(1700)}>{W.copied}</span>}
      </div>
    </>
  );
}
