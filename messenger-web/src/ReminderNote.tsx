// What Slackbot's reminder notes offer, shown to the one who set it alone:
// a set reminder's Delete and View reminders, a channel's list with each
// one's Delete, its Close list, and the tip of "/remind list"; a share
// link's Copy link, as Slack's word that one was made; and adding whom they
// mentioned who isn't in the channel.
import { copyText } from "@leafen/shared-web/copyText";

import { act } from "./act";
import { broadcast } from "./liveBus";
import { setListed } from "./myPrefs";
import { dayAndTime, listReminders, sayAlone, unsay, type ReminderNote } from "./remind";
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
          <button type="button" className="m-block-button" onClick={() => void act("conversations.invite", { channel: note.channel, users: note.users.join(",") }).then((went) => went && gone())}>{t("add")}</button>
          <button type="button" className="m-block-button" onClick={gone}>{t("outsideDismiss")}</button>
          <button type="button" className="m-block-button" onClick={() => {
            gone();
            void setListed("unsuggested_channels", note.channel, true).then((went) => went && sayAlone(note.channel, t("outsideStopped"), undefined, note.thread));
          }}>{t("outsideNever")}</button>
        </div>
      </div>
    );
  }
  if (note.kind === "set") {
    return (
      <div className="m-reminder-note">
        <div className="m-reminder-buttons">
          <button type="button" className="m-block-button" onClick={() => void drop(note.reminder, () => (gone(), sayAlone(note.channel, t("remindDeleted"))))}>
            {t("delete")}
          </button>
          <button type="button" className="m-block-button" onClick={() => void listReminders(t, note.channel, note.name)}>{t("remindView")}</button>
        </div>
      </div>
    );
  }
  const relist = () => (gone(), void listReminders(t, note.channel, note.name));
  return (
    <div className="m-reminder-note">
      {note.reminders.length > 0 && (
        <ul>
          {note.reminders.map((one) => (
            <li key={one.id}>
              {t("remindListed", { what: one.text, channel: note.name, when: dayAndTime(t, new Date(one.time * 1000)) })}{" "}
              <button type="button" className="m-link-button" onClick={() => void drop(one.id, relist)}>{t("delete")}</button>
            </li>
          ))}
        </ul>
      )}
      <button type="button" className="m-link-button" onClick={gone}>{t("remindCloseList")}</button>
      <div className="m-reminder-tip">
        <strong>{t("remindTipLead")}</strong>
        {t("remindTipBefore")}<code>/remind list</code>{t("remindTipAfter")}
      </div>
    </div>
  );
}
