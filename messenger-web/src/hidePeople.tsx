// Hiding a person ("숨기기" in a direct message's menu): their messages aren't
// shown, their mentions and direct messages are heard of nowhere, and they
// aren't told. Undone in preferences › privacy and visibility.
import { boldWords, sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useState } from "react";
import type { Conversation, Person } from "./Frame";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { setListed, useMyPref } from "./myPrefs";
import { nameOrder } from "./nameOrder";
import { Over } from "./Confirm";
import type { Words } from "./words";
import { listed } from "./namesSaid";

export function useHiddenPeople(): string[] {
  return useMyPref("hidden_users").split(",").filter(Boolean);
}

/** Whether what someone wrote, and who they are, is covered for the reader:
 * one of a person they hid, never the reader's own. The one rule every place
 * that shows or says a message, its words or its writer goes by — the list,
 * a thread's first message over a reply also sent, a forwarded original, a
 * DM's newest words, search, what a screen reader is told. */
export function useCovered(me?: string): (user?: string) => boolean {
  const hidden = useHiddenPeople();
  return (user) => Boolean(user) && user !== me && hidden.includes(user ?? "");
}

/** How the lists and labels name people: one the reader hid is "name hidden" (hiddenPerson) — in a
 * group's names wherever the group is listed or labelled (the sidebar, the DMs tab, the tab's
 * title, the box's words), as a direct message's row and among a thread's repliers —, the names in
 * their order as shown. Only a conversation's own header names each as they are. */
export function useNamed(t: Words, language: string, me?: string) {
  const covered = useCovered(me);
  const hidden = useHiddenPeople().filter((id) => id !== me);
  const order = nameOrder(language);
  const name = (person: Person) => (covered(person.id) ? t("hiddenPerson") : person.name);
  const group = (people: Person[]) => listed(people.map(name).sort(order));
  const conversation = (one: Conversation) => (one.kind === "channel" ? one.name : one.kind === "dm" ? name(one.person) : one.name || group(one.people));
  // Names by ID as a line says them (who came and went, who was in a huddle).
  const names = (all: Record<string, string>) => (hidden.length === 0 ? all : { ...all, ...Object.fromEntries(hidden.map((id) => [id, t("hiddenPerson")])) });
  return { covered, name, group, conversation, names };
}

/** In place of the face of a person the reader hid. */
export function HiddenFace({ size }: { size: number }) {
  return (
    <span className="m-avatar m-hidden-face" style={{ width: size, height: size }} aria-hidden="true">
      <I.EyeOff size={Math.round(size * 0.6)} />
    </span>
  );
}

/** In place of a message of one the reader hid: the hidden face, "This message is hidden" and when,
 * then why — that they mentioned the reader, or only that this person's messages are hidden — and
 * the way to see it (onShow, where there is one). */
export function CoveredWords({ t, when, mentions, onShow }: { t: Words; when?: string; mentions: boolean; onShow?: () => void }) {
  return (
    <>
      <HiddenFace size={36} />
      <div className="m-covered-words">
        <span className="m-covered-title">{t("hiddenMessageTitle")}</span>
        {when && <span className="m-time">{when}</span>}
        <div className="m-covered-why">
          {mentions ? boldWords(t("hiddenMention")) : t("hiddenMessageWhy")}
        </div>
        {onShow && <button type="button" className="m-link-button m-covered-show" onClick={onShow}>{t("showAnyway")}<I.CaretRight size={14} /></button>}
      </div>
    </>
  );
}

/** Whether a message's words call on the reader by name. */
export const mentionsMe = (text: string | undefined, me: string) => Boolean(me && text?.includes(`<@${me}`));

export const setHidden = (id: string, on: boolean) => setListed("hidden_users", id, on);

/** Asks before hiding someone. */
export function HidePerson({ t, id, name, onClose }: { t: Words; id: string; name: string; onClose: () => void }) {
  const [going, setGoing] = useState(false);
  const hide = async () => {
    setGoing(true);
    // Refused, it is said at the corner and asked still.
    const gone = await setHidden(id, true);
    setGoing(false);
    if (gone) onClose();
  };
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-edit-dialog" role="dialog" aria-label={t("hidePersonTitle", { name })} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("hidePersonTitle", { name })}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <ul className="m-hide-person-lines">
          <li><I.EyeOff size={18} /><span>{t("hidePersonWhat")}</span></li>
          <li>
            <I.Gear size={18} />
            <span>
              {sentencePlaces({
                preferences: <button type="button" className="m-link-button" onClick={() => (onClose(), broadcast({ type: "open_preferences", section: "privacy" }))}>{t("preferences")}</button>,
              }, (at) => t("hidePersonUndo", at))}
            </span>
          </li>
          <li><I.BellOff size={18} /><span>{t("hidePersonUntold")}</span></li>
        </ul>
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
          <button type="button" className="m-red" disabled={going} onClick={() => void hide()}>{t("hidePersonGo")}</button>
        </div>
      </div>
    </Over>
  );
}
