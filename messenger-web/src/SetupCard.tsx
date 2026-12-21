// Slack's card at the foot of a new workspace maker's sidebar: "🌱 작업이 N개
// 남음" with the next thing to do, and opened, "설정 완료하기" — a bar of how
// much is done and every step, those done struck through. A step runs from
// its row: the first channel made (the new channel window), the workspace's
// logo (SetupLogo.tsx), the workspace's apps (connecting one's tools). What
// is done is read from the workspace itself — its icon, an app installed, a
// channel its maker made after the first ones —, kept once the channel is;
// once every step is, the card is gone for good. Whether it is open is kept
// on this device.
import { useContext, useEffect, useState } from "react";
import { createPortal } from "react-dom";

import type { ConversationObject } from "./conversationsWire.generated";
import { EmojiFace } from "./EmojiFace";
import { readEvery } from "./every";
import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import { broadcast, useLive } from "./liveBus";
import { setMyPref, useMyPref, useMyPrefsRead } from "./myPrefs";
import { SetupLogo } from "./SetupLogo";
import { PeopleContext } from "./usePeople";
import type { Word, Words } from "./words";

type Step = "channel" | "logo" | "tools";
const STEPS: [Step, Word][] = [["channel", "setupChannel"], ["logo", "setupLogo"], ["tools", "setupTools"]];
const OPEN = "messenger.setupOpen";

export function SetupCard({ t, me, workspace }: { t: Words; me?: string; workspace: string }) {
  const read = useMyPrefsRead();
  const stage = useMyPref("onboarding");
  const kept = useMyPref("setup_done").split(",");
  const { icon } = useContext(PeopleContext);
  const offers = useContext(KitPlaceContext)?.offers;
  const [open, setOpen] = useState(() => localStorage.getItem(OPEN) === "1");
  const [logo, setLogo] = useState(false);
  // "welcome" is where makers stood while Leafen still asked Slack's two
  // welcome questions first: on the list now as well.
  const on = read && (stage === "welcome" || stage === "setup");
  const madeOne = kept.includes("channel");
  // A channel of its maker's after those its workspace began with, as the
  // server lists them — made anywhere, by them or for them by an agent.
  const look = () => {
    void readEvery<ConversationObject>("conversations.list", "channels", { types: "public_channel,private_channel" }).then((answer) => {
      if (!answer.ok) return;
      const channels = answer.items;
      // Each workspace began with its own: one made later, with its first channels, is no channel of theirs.
      const began = new Map(channels.filter((one) => one.is_general).map((one) => [one.context_team_id, one.created ?? 0]));
      if (channels.some((one) => one.creator === me && (one.created ?? 0) > (began.get(one.context_team_id) ?? Infinity))) void setMyPref("setup_done", "channel");
    });
  };
  useEffect(() => {
    if (on && !madeOne && me) look();
  }, [on, madeOne, me]);
  useLive((event) => {
    if (on && !madeOne && /^(channel_created|channel_joined|group_joined)$/.test(event.type)) look();
  });
  const done: Record<Step, boolean> = { channel: madeOne, logo: Boolean(icon), tools: Boolean(offers?.apps.some((one) => one.is_installed)) };
  const left = STEPS.filter(([step]) => !done[step]);
  const known = on && Boolean(offers?.known);
  useEffect(() => {
    if (known && left.length === 0) void setMyPref("onboarding", "");
  }, [known, left.length]);
  if (!known || left.length === 0) return null;
  const run: Record<Step, () => void> = {
    channel: () => broadcast({ type: "new_channel" }),
    logo: () => setLogo(true),
    tools: () => broadcast({ type: "open_tools", open: "apps" }),
  };
  const toggle = () => {
    localStorage.setItem(OPEN, open ? "0" : "1");
    setOpen(!open);
  };
  const row = ([step, word]: [Step, Word]) => (
    <div key={step} role="listitem">
      <button type="button" className="m-setup-step" data-done={done[step] || undefined} aria-label={done[step] ? t("setupStepDone", { step: t(word) }) : t(word)}
        onClick={done[step] ? undefined : run[step]}>
        <span className="m-setup-mark">{done[step] && <I.Check size={12} />}</span>
        <span className="m-setup-word">{t(word)}</span>
      </button>
    </div>
  );
  return (
    <div className="m-setup-card" role="group" aria-label={t("setupTitle")} data-open={open || undefined}>
      <div className="m-setup-head">
        <span className="m-setup-sprout"><EmojiFace name="seedling" /></span>
        <h2>{open ? t("setupTitle") : left.length === 1 ? t("setupLeftOne") : t("setupLeft", { count: left.length })}</h2>
        <button type="button" className="m-icon-button" aria-label={t(open ? "setupCollapse" : "setupExpand")} aria-expanded={open} onClick={toggle}>
          {open ? <I.Caret size={16} /> : <I.CaretUp size={16} />}
        </button>
      </div>
      {open && (
        <div className="m-setup-bar">
          <span className="m-setup-track"><span style={{ inlineSize: `${((STEPS.length - left.length) / STEPS.length) * 100}%` }} /></span>
          <span className="m-setup-count">{STEPS.length - left.length}/{STEPS.length}</span>
        </div>
      )}
      <div role="list" aria-label={t("setupTitle")}>{(open ? STEPS : left.slice(0, 1)).map(row)}</div>
      {logo && createPortal(<SetupLogo t={t} workspace={workspace} onClose={() => setLogo(false)} />, document.body)}
    </div>
  );
}
