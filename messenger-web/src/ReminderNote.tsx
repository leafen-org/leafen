// What the bot's reminder notes offer, shown to the one who set it alone: a set
// reminder's Delete and View reminders; the list of a channel's and of one's
// own that come again and again, with each one's Delete, its Close list, and
// the tip of "/remind list"; when one is to come, where that wasn't said
// (RemindAsk.tsx); a share link's Copy link, once one was made; and adding whom
// they mentioned who isn't in the channel.
import type { ReactNode } from "react";

import { boldWords, sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { copyText } from "@leafen/shared-web/copyText";

import { AT, ChannelWordsOf } from "./channelMark";
import { act } from "./act";
import { broadcast } from "./liveBus";
import { setListed } from "./myPrefs";
import { listed as listNames } from "./namesSaid";
import { listReminders, sayAlone, unsay, type ReminderNote } from "./remind";
import { RemindAsk } from "./RemindAsk";
import type { ReminderObject } from "./remindersWire.generated";
import { sayWhen } from "./remindSay";
import type { Words } from "./words";

export function ReminderNoteView({ t, note, ts }: { t: Words; note: ReminderNote; ts: string }) {
  const gone = () => unsay(ts);
  const drop = async (id: string, after: () => void) => {
    if (await act("reminders.delete", { reminder: id })) after();
  };
  if (note.kind === "shareLink") {
    return (
      <div className="m-reminder-note">
        <div className="m-reminder-buttons">
          <button type="button" className="m-green" onClick={() => void copyText(note.url)}>{t("shareLinkCopy")}</button>
        </div>
      </div>
    );
  }
  if (note.kind === "alone") {
    return (
      <div className="m-reminder-note">
        <strong>{t("aloneAsk")}</strong>
        <div className="m-reminder-buttons">
          <button type="button" className="m-green" onClick={() => (gone(), broadcast({ type: "open_add_people", channel: note.channel }))}>{t("invitePeople")}</button>
          <button type="button" className="m-block-button" onClick={() => {
            gone();
            void setListed("alone_channels", note.channel, true);
          }}>{t("aloneJustMe")}</button>
        </div>
      </div>
    );
  }
  if (note.kind === "outside") {
    return (
      <div className="m-reminder-note">
        <div className="m-reminder-buttons">
          <button type="button" className="m-block-button" onClick={() => void act("conversations.invite", { channel: note.channel, users: note.users.join(","), force: "true" }).then((went) => went && gone())}>{t("add")}</button>
          <button type="button" className="m-block-button" onClick={gone}>{t("outsideDismiss")}</button>
          <button type="button" className="m-block-button" onClick={() => {
            gone();
            void setListed("unsuggested_channels", note.channel, true).then((went) => went && sayAlone(note.channel, t("outsideStopped"), undefined, note.thread));
          }}>{t("outsideNever")}</button>
        </div>
      </div>
    );
  }
  if (note.kind === "outsideApp") {
    const add = async () => {
      if (!(await act("conversations.invite", { channel: note.channel, users: note.users.join(","), force: "true", mentioned_in: note.ts }))) return;
      gone();
      sayAlone(note.channel, t("outsideAppAdded", { count: note.users.length, apps: listNames(note.users.map((id) => `<@${id}>`)) }), undefined, note.thread);
    };
    return (
      <div className="m-reminder-note">
        <div className="m-reminder-buttons">
          <button type="button" className="m-block-button" onClick={() => void add()}>{t("add")}</button>
          <button type="button" className="m-block-button" onClick={gone}>{t("outsideDismiss")}</button>
        </div>
      </div>
    );
  }
  if (note.kind === "when") return <RemindAsk t={t} note={note} onDone={gone} />;
  if (note.kind === "set") {
    return (
      <div className="m-reminder-note">
        <div className="m-reminder-buttons">
          <button type="button" className="m-block-button" onClick={() => void drop(note.reminder, () => (gone(), sayAlone(note.channel, t("remindDeleted"))))}>
            {t("delete")}
          </button>
          <button type="button" className="m-block-button" onClick={() => void listReminders(t, note.channel, note.place)}>{t("remindView")}</button>
        </div>
      </div>
    );
  }
  const relist = () => (gone(), void listReminders(t, note.channel, note.place));
  const listed = (reminders: ReminderObject[], say: (one: ReminderObject, when: string) => ReactNode) => (
    <ul>
      {reminders.map((one) => (
        <li key={one.id}>
          {say(one, sayWhen(t, new Date(one.time * 1000), one.recurrence))}{" "}
          <button type="button" className="m-link-button" onClick={() => void drop(one.id, relist)}>{t("delete")}</button>
        </li>
      ))}
    </ul>
  );
  return (
    <div className="m-reminder-note">
      {note.reminders.length > 0 && listed(note.reminders, (one, when) => <ChannelWordsOf id={note.channel} said={t("remindListed", { what: one.text, channel: AT, when })} name={note.place ?? ""} />)}
      {note.reminders.length > 0 && note.own.length > 0 && <strong>{t("remindRepeating")}</strong>}
      {note.own.length > 0 && listed(note.own, (one, when) => `“${one.text}” — ${when}`)}
      <button type="button" className="m-link-button" onClick={gone}>{t("remindCloseList")}</button>
      <div className="m-reminder-tip">
        {sentencePlaces({ command: <code>/remind list</code> }, (at) => t("remindTip", at), boldWords)}
      </div>
    </div>
  );
}
