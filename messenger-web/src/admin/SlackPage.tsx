// Joining channels here to channels on Slack while people move: the app
// made there, its two tokens given here, then the channels that say the
// same in both.
import { useCallback, useEffect, useState } from "react";

import { callMethod, cursorOf } from "./adminCalls";
import { Confirm } from "../Confirm";
import { ReadFailed, whyWords } from "../FailedLine";
import { channelChoice } from "../channelMark";
import * as I from "../icons";
import { useLive } from "../liveBus";
import { PeoplePicker, type Choice } from "../PeoplePicker";
import { unheard } from "../unheard";
import type { Word, Words } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import "./bridges.css";

type Bridge = { id: string; channel: string; name: string; is_private: boolean; slack_channel: string; slack_name: string; trouble?: string };
type Connection = { app_url: string; connected: boolean; bridges: Bridge[]; team?: { id: string; name: string; url: string }; trouble?: string };
type Theirs = { id: string; name: string; is_private: boolean; num_members: number };

const WHYS: Record<string, Word> = {
  invalid_bot_token: "slackWhyBot",
  invalid_app_token: "slackWhyApp",
  slack_team_taken: "slackWhyTaken",
  slack_missing_scope: "slackWhyScope",
  slack_unreachable: "slackWhyReach",
  slack_not_in_channel: "slackWhyInvite",
  slack_channel_is_private: "slackWhyPrivate",
  already_connected: "slackWhyJoined",
  // Why a connection that worked stopped.
  slack_invalid_auth: "slackWhyGone",
  slack_token_revoked: "slackWhyGone",
  slack_account_inactive: "slackWhyGone",
  slack_not_authed: "slackWhyGone",
  slack_channel_not_found: "slackWhyInvite",
  slack_token_expired: "slackWhyGone",
  slack_not_allowed_token_type: "slackWhyGone",
  slack_secret_unreadable: "slackWhySealed",
  slack_is_archived: "slackWhyArchived",
};
// Why one channel stopped, where its connection itself didn't.
const STOPPED: Record<string, Word> = {
  ...WHYS,
  slack_not_in_channel: "slackWhyOut",
  slack_channel_not_found: "slackWhyOut",
  slack_turned_away: "slackWhyTurned",
};

const words = (t: Words, why: string) => (WHYS[why] ? t(WHYS[why]) : whyWords(t, why));

export default function SlackPage(props: AdminShared) {
  const { t } = props;
  const [read, setRead] = useState<Connection | null>(null);
  const [why, setWhy] = useState("");
  const [leaving, setLeaving] = useState(false);
  const call = useCallback(async (method: string, args: Record<string, string> = {}) => {
    const answer = await callMethod(method, args);
    if (!answer.ok) return setWhy(answer.error), false;
    setWhy("");
    if ("bridges" in answer) setRead(answer as unknown as Connection);
    return true;
  }, []);
  useEffect(() => void call("bridges.info"), [call]);
  useLive((event) => {
    if (event.type === "bridge_changed" || unheard(event, /^bridge_changed$/)) void call("bridges.info");
  });
  return (
    <>
      <AdminHead title={t("adminSlack")} help={t("adminSlackHelp")}>
        {read?.connected && <button type="button" className="m-outline" onClick={() => setLeaving(true)}>{t("slackLeave")}</button>}
      </AdminHead>
      {why && <p className="m-kit-wrong" role="alert">{words(t, why)}</p>}
      {read && !read.connected && <Connect t={t} address={read.app_url} onGive={(given) => call("bridges.connect", given)} />}
      {read?.connected && (
        <>
          <p className="m-admin-state">
            {read.trouble ? <I.Close size={16} /> : <I.CheckCircle size={16} filled />}
            <strong>{read.team?.name}</strong> <span className="m-dim">{read.trouble ? t("slackTrouble", { why: words(t, `slack_${read.trouble}`) }) : t("slackWorks")}</span>
          </p>
          <Channels {...props} bridges={read.bridges} call={call} />
        </>
      )}
      {leaving && <Confirm t={t} danger title={t("slackLeave")} help={t("slackLeaveHelp")} yes={t("slackLeave")} onClose={() => setLeaving(false)} onYes={() => (setLeaving(false), void call("bridges.disconnect").then((went) => went && call("bridges.info")))} />}
    </>
  );
}

function Connect({ t, address, onGive }: { t: Words; address: string; onGive: (given: Record<string, string>) => Promise<boolean> }) {
  const [bot, setBot] = useState("");
  const [app, setApp] = useState("");
  const [going, setGoing] = useState(false);
  return (
    <form className="m-admin-form" onSubmit={(event) => (event.preventDefault(), setGoing(true), void onGive({ bot_token: bot.trim(), app_token: app.trim() }).finally(() => setGoing(false)))}>
      <ol className="m-admin-steps">
        <li>{t("slackStepApp")} <a className="m-outline m-small" href={address} target="_blank" rel="noreferrer noopener">{t("slackMakeApp")}</a></li>
        <li>{t("slackStepInstall")}</li>
        <li>{t("slackStepToken")}</li>
      </ol>
      <label className="m-app-field">
        <span>{t("slackBotToken")}</span>
        <input type="password" autoComplete="off" spellCheck={false} placeholder="xoxb-" value={bot} onChange={(event) => setBot(event.target.value)} />
      </label>
      <label className="m-app-field">
        <span>{t("slackAppToken")}</span>
        <input type="password" autoComplete="off" spellCheck={false} placeholder="xapp-" value={app} onChange={(event) => setApp(event.target.value)} />
      </label>
      <button type="submit" className="m-green" disabled={going || !bot.trim() || !app.trim()} aria-busy={going || undefined}>{t("slackConnect")}</button>
    </form>
  );
}

function Channels(props: AdminShared & { bridges: Bridge[]; call: (method: string, args?: Record<string, string>) => Promise<boolean> }) {
  const { t, bridges, call } = props;
  const [theirs, setTheirs] = useState<Choice[]>([]);
  // Why Slack's channels couldn't be read, said under the picker.
  const [theirsWhy, setTheirsWhy] = useState("");
  const [asked, setAsked] = useState(0);
  const [from, setFrom] = useState("");
  const [into, setInto] = useState("");
  const [going, setGoing] = useState(false);
  const [stopping, setStopping] = useState<Bridge | null>(null);
  const [resuming, setResuming] = useState<Bridge | null>(null);
  const joined = bridges.map((one) => one.id).join();
  useEffect(() => {
    let alive = true;
    // Slack's channels, read on to the end: one is picked from them all.
    void (async () => {
      const all: Theirs[] = [];
      for (let cursor = ""; ; ) {
        const answer = await callMethod("bridges.channels", cursor ? { cursor } : {});
        if (!alive) return;
        if (!answer.ok) return setTheirsWhy(answer.error);
        all.push(...((answer.channels as Theirs[]) ?? []));
        if (!(cursor = cursorOf(answer))) break;
      }
      setTheirsWhy("");
      setTheirs(all.map((one) => ({ id: one.id, name: one.name, icon: one.is_private ? <I.Lock size={14} /> : <I.Hash size={14} /> })));
    })();
    return () => {
      alive = false;
    };
  }, [joined, asked]);
  const add = async () => {
    setGoing(true);
    if (await call("bridges.add", { slack_channel: from, ...(into ? { channel: into } : {}) })) {
      setFrom("");
      setInto("");
    }
    setGoing(false);
  };
  return (
    <>
      <h3>{t("slackJoined")}</h3>
      {bridges.length === 0 && <p className="m-dim">{t("slackNoneYet")}</p>}
      {bridges.map((one) => (
        <div key={one.id} className="m-admin-bridge">
          <span><I.Hash size={14} /> {one.slack_name} <small className="m-dim">Slack</small></span>
          <span className="m-dim"><I.ArrowLeft size={14} /><I.ArrowRight size={14} /></span>
          <button type="button" className="m-link-button" onClick={() => props.onChannel(one.channel)}>{one.is_private ? <I.Lock size={14} /> : <I.Hash size={14} />} {one.name}</button>
          <button type="button" className="m-icon-button" aria-label={t("slackStop")} title={t("slackStop")} onClick={() => setStopping(one)}><I.Close size={14} /></button>
          {one.trouble && (
            <p className="m-admin-bridge-why">
              <span>{one.trouble === "awaits_word" ? t("slackChannelWaits") : t("slackChannelStopped", { why: t(STOPPED[`slack_${one.trouble}`] ?? "slackWhyReach") })}</span>
              <button type="button" className="m-outline m-small" onClick={() => setResuming(one)}>{t("slackResume")}</button>
            </p>
          )}
        </div>
      ))}
      <h3>{t("slackAdd")}</h3>
      <div className="m-admin-form">
        <div>
          <span className="m-field-label">{t("slackTheirs")}</span>
          <PeoplePicker t={t} label={t("slackTheirs")} placeholder={t("slackPick")} choices={theirs} picked={from ? [from] : []} onPick={(ids) => setFrom(ids.at(-1) ?? "")} />
          {theirsWhy && <ReadFailed t={t} why={theirsWhy} words={t("slackTheirsFailed")} onRetry={() => setAsked((now) => now + 1)} />}
        </div>
        <div>
          <span className="m-field-label">{t("slackOurs")}</span>
          <PeoplePicker t={t} label={t("slackOurs")} placeholder={t("slackNewChannel")} choices={props.channels.map(channelChoice)} picked={into ? [into] : []} onPick={(ids) => setInto(ids.at(-1) ?? "")} />
        </div>
        <button type="button" className="m-green" disabled={!from || going} aria-busy={going || undefined} onClick={() => void add()}>{t("slackConnect")}</button>
      </div>
      <p className="m-dim">{t("slackPrivateHelp")}</p>
      {resuming && <Resume t={t} onClose={() => setResuming(null)} onYes={(missed) => (setResuming(null), void call("bridges.resume", { id: resuming.id, missed: String(missed) }))} />}
      {stopping && <Confirm t={t} danger title={t("slackStop")} help={t("slackStopHelp")} yes={t("slackStop")} onClose={() => setStopping(null)} onYes={() => (setStopping(null), void call("bridges.remove", { id: stopping.id }))} />}
    </>
  );
}

// A channel that stopped goes on: whether what was written on each side meanwhile comes over too is said here.
function Resume({ t, onClose, onYes }: { t: Words; onClose: () => void; onYes: (missed: boolean) => void }) {
  const [missed, setMissed] = useState(true);
  return (
    <Confirm t={t} title={t("slackResumeTitle")} help={t("slackResumeHelp")} yes={t("slackResume")} onClose={onClose} onYes={() => onYes(missed)}>
      <label className="m-admin-check">
        <input type="checkbox" checked={missed} onChange={(event) => setMissed(event.target.checked)} />
        <span>{t("slackResumeMissed")}<br /><small className="m-dim">{t("slackResumeMissedHelp")}</small></span>
      </label>
    </Confirm>
  );
}
