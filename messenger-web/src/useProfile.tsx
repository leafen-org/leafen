// Which profile is open and how: the pane (a name pressed), the card (a
// name hovered a moment, kept while the pointer is on it), the edit windows,
// and the photo's windows (ProfilePhoto.tsx).
import { useRef, useState, type ReactNode } from "react";

import { callMethod } from "./api";
import { EditProfile } from "./ProfileEdit";
import { calledName } from "./personName";
import { PersonMenu } from "./PersonMenu";
import { ProfileCard, ProfilePane } from "./ProfilePane";
import { usePhotoWindows } from "./ProfilePhoto";
import { broadcast, useLive } from "./liveBus";
import { clearStatus } from "./myStatus";
import { narrow } from "./phone";
import type { RawChannel } from "./raw";
import { talkWith } from "./RecentTalks";
import { StatusDialog } from "./StatusDialog";
import { Catch } from "./Under";
import type { User } from "./usePeople";
import type { Words } from "./words";

/** Away by the reader's own word, or following what they do again. */
export function setPresence(away: boolean) {
  return callMethod("users.setPresence", { presence: away ? "away" : "auto" });
}

export function useProfile(o: {
  t: Words;
  language: string;
  me: string;
  users: Record<string, User>;
  channels: RawChannel[];
  reload: () => void;
  onMessage: (id: string) => void;
  // A conversation, by its ID.
  onOpen: (channel: string) => void;
  onFiles: (id: string) => void;
  onCopy: (text: string, said: string) => void;
  workspace: string;
  say: (text: string) => void;
}) {
  const { t } = o;
  const [open, setOpen] = useState<string | null>(null);
  // The card: hovered, it goes as the pointer leaves; pressed (a mention),
  // it stays until a press beside it or Esc.
  const [card, setCard] = useState<{ id: string; anchor: DOMRect; pressed?: boolean } | null>(null);
  const [editing, setEditing] = useState<"profile" | "contact" | "about" | null>(null);
  const [status, setStatus] = useState(false);
  const timer = useRef(0);
  const kept = useRef(false);

  const hover = (id: string | null, anchor?: DOMRect) => {
    window.clearTimeout(timer.current);
    if (id && anchor) timer.current = window.setTimeout(() => setCard({ id, anchor }), 500);
    else timer.current = window.setTimeout(() => !kept.current && setCard((now) => (now?.pressed ? now : null)), 300);
  };
  const press = (id: string, anchor: DOMRect) => {
    window.clearTimeout(timer.current);
    kept.current = false;
    setCard({ id, anchor, pressed: true });
  };
  const meUser = o.users[o.me];
  // With one whose account is deactivated no conversation is begun: what was
  // said before is opened, where they had one.
  const message = (id: string) => {
    if (!o.users[id]?.deleted) return o.onMessage(id);
    const talk = talkWith(o.channels, id);
    if (talk) o.onOpen(talk);
  };
  const photo = usePhotoWindows({ t, language: o.language, me: o.me, name: meUser ? calledName(meUser) : "", reload: o.reload });
  const choosePhoto = () => photo.add();
  useLive((event) => {
    if (event.type === "open_profile" && typeof event.user === "string") setOpen(event.user);
    // A direct message with someone, as their profile's 메시지 opens it (a card of their contact asks).
    if (event.type === "message_person" && typeof event.user === "string") message(event.user);
    // A mention pressed: the card at it; on a narrow screen, the profile
    // itself.
    if (event.type === "open_card" && typeof event.user === "string" && event.anchor instanceof DOMRect) {
      if (narrow()) setOpen(event.user);
      else press(event.user, event.anchor);
    }
    if (event.type === "open_status") setStatus(true);
    if (event.type === "edit_profile") setEditing("profile");
    if (event.type === "choose_photo") choosePhoto();
  });
  const shown = { t, language: o.language, me: o.me };
  const user = open ? o.users[open] : undefined;
  const cardUser = card ? o.users[card.id] : undefined;

  const pane: ReactNode = user ? (
    <ProfilePane
      {...shown}
      user={user}
      workspace={o.workspace}
      channels={o.channels}
      onClose={() => setOpen(null)}
      onOpen={o.onOpen}
      onEdit={setEditing}
      onPhoto={choosePhoto}
      onMessage={(id) => (setOpen(null), message(id))}
      onStatus={() => setStatus(true)}
      onClearStatus={() => void clearStatus(user)}
      onAway={(away) => void setPresence(away)}
      onPreferences={() => broadcast({ type: "open_preferences" })}
      onFiles={o.onFiles}
      onCopy={o.onCopy}
    />
  ) : undefined;
  const layer: ReactNode = (
    <>
      {photo.layer}
      <PersonMenu t={t} me={o.me} users={o.users} talked={(id) => Boolean(talkWith(o.channels, id))} onProfile={(id) => (setCard(null), setOpen(id))} onMessage={message} onCopy={o.onCopy} />
      {cardUser && card?.pressed && <Catch onClose={() => ((kept.current = false), setCard(null))} />}
      {cardUser && card && (
        <ProfileCard
          {...shown}
          user={cardUser}
          channels={o.channels}
          anchor={card.anchor}
          onKeep={(keep) => {
            kept.current = keep;
            if (!keep) hover(null);
          }}
          onOpen={(id) => (setCard(null), setOpen(id))}
          onMessage={(id) => (setCard(null), message(id))}
          onCopy={o.onCopy}
          onCalled={() => setCard(null)}
          onPhoto={() => (setCard(null), choosePhoto())}
          onStatus={() => (setCard(null), setStatus(true))}
        />
      )}
      {status && meUser && (
        <StatusDialog t={t} language={o.language} workspace={o.workspace} user={meUser} onClose={() => setStatus(false)} say={o.say} />
      )}
      {editing && meUser && (
        <EditProfile {...shown} workspace={o.workspace} what={editing} user={meUser} onClose={() => setEditing(null)} onSaved={o.reload}
          onPhoto={photo.add} onRemovePhoto={photo.remove} />
      )}
    </>
  );
  return { at: open, open: (id: string) => (setCard(null), setOpen(id)), close: () => setOpen(null), hover, pane, layer };
}
