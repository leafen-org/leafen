// The workspace's people as Slack's users.list writes them — their profiles
// (title, pronouns, email, status, photo) and time zones — read once the
// workspace is, and a person again as the live line says they changed
// (user_change). Their photos reach every Avatar by the people context, as
// does opening a person's profile from wherever their name is pressed.
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { callMethod, list } from "./api";
import type { ConversationObject } from "./conversationsWire.generated";
import { useLive } from "./liveBus";
import { keepBots } from "./botPeople";
import { keepOutsiders } from "./outsiders";
import { keepMentionNames, shownName } from "./quick";
import { readPeople, readPeopleByID } from "./readPeople";

export type Profile = {
  real_name?: string;
  display_name?: string;
  title?: string;
  phone?: string;
  pronouns?: string;
  email?: string;
  name_pronunciation?: string;
  // How they say their name in their own voice (users.setNameRecording).
  // The photo people of other organizations are shown, where it is another.
  outside_image_512?: string;
  name_recording?: { url: string; duration: number; samples: number[] };
  start_date?: string;
  status_text?: string;
  status_text_canonical?: string;
  status_emoji?: string;
  status_expiration?: number;
  image_512?: string;
  // The app a bot is of, and its ID as a bot.
  api_app_id?: string;
  bot_id?: string;
};
export type User = {
  id: string;
  name?: string;
  real_name?: string;
  deleted?: boolean;
  is_bot?: boolean;
  // A bot of a workflow's, not an app's or another service's.
  is_workflow_bot?: boolean;
  is_owner?: boolean;
  is_primary_owner?: boolean;
  is_admin?: boolean;
  is_restricted?: boolean;
  is_ultra_restricted?: boolean;
  // Someone of another server's organization, met in a shared channel.
  is_external?: boolean;
  // The organization they are of.
  team_id?: string;
  // Invited by address and not come yet, as Slack's invited members.
  is_invited_user?: boolean;
  tz?: string;
  tz_label?: string;
  tz_offset?: number;
  profile?: Profile;
};

/** What every Avatar and name reads: photos by person, and opening one's profile or card. */
type PeopleShown = {
  users: Record<string, User>;
  photos: Record<string, string>;
  // The workspace's picture, "" for its initials.
  icon?: string;
  open?: (id: string) => void;
  hover?: (id: string | null, anchor?: DOMRect) => void;
};
export const PeopleContext = createContext<PeopleShown>({ users: {}, photos: {} });

/** Gives it to the screens within: the same one until who there is, or how
 * they look, changes — every face and name on them is drawn for a new one. */
export function PeopleHere({ children, ...shown }: PeopleShown & { children: ReactNode }) {
  const latest = useRef(shown);
  latest.current = shown;
  const { users, photos, icon } = shown;
  const given = useMemo(
    (): PeopleShown => ({ users, photos, icon, open: (id) => latest.current.open?.(id), hover: (id, anchor) => latest.current.hover?.(id, anchor) }),
    [users, photos, icon],
  );
  return <PeopleContext.Provider value={given}>{children}</PeopleContext.Provider>;
}

/** The workspace's own among some people: none of another organization's,
 * met in a shared channel — they are never counted, added or suggested as
 * its members. */
export function useOwnPeople<T extends { id: string }>(people: T[]): T[] {
  const { users } = useContext(PeopleContext);
  return useMemo(() => people.filter((one) => !users[one.id]?.is_external), [people, users]);
}

/** A status as it shows beside a name: its emoji and words, while it lasts. */
export function statusOf(user: User): { emoji: string; text: string; canonical: string; expires: number } | null {
  const profile = user.profile;
  if (!profile || (!profile.status_text && !profile.status_emoji)) return null;
  const expires = profile.status_expiration ?? 0;
  if (expires && expires * 1000 < Date.now()) return null;
  return { emoji: profile.status_emoji ?? "", text: profile.status_text ?? "", canonical: profile.status_text_canonical ?? "", expires };
}

// How long those a failed read left out wait to be asked again.
const ASK_AGAIN = 30_000;

export function usePeople(o: { ready: boolean; rename: (user: User, name: string) => void }) {
  const [users, setUsers] = useState<Record<string, User>>({});
  const load = useCallback(async () => {
    const read = await readPeople<User>();
    if (read.ok) setUsers(Object.fromEntries(read.items.map((user) => [user.id, user])));
  }, []);
  useEffect(() => {
    if (o.ready) void load();
  }, [o.ready, load]);
  const put = (user: User) => {
    setUsers((now) => ({ ...now, [user.id]: user }));
    keepMentionNames([user]);
    keepOutsiders([user]);
    keepBots([user]);
    o.rename(user, shownName(user));
  };
  // Someone not known yet — of another organization, met as a shared
  // channel is joined, as they come into one, or as they write — is read at
  // once, never drawn by their ID, nor without saying they are outside,
  // until the page is read again: those met together in one call
  // (users.infos, a hundred to a call), never one call each. One that isn't
  // there for the reader (Slackbot, someone gone) is asked once; those a
  // read that failed left out are asked again a while later.
  const asked = useRef(new Set<string>());
  const waiting = useRef(new Set<string>());
  const soon = useRef(0);
  const known = useRef(users);
  known.current = users;
  const ask = async () => {
    soon.current = 0;
    const ids = [...waiting.current];
    waiting.current.clear();
    const { read, failed } = await readPeopleByID<User>(ids);
    read.forEach(put);
    if (failed.length === 0) return;
    failed.forEach((id) => asked.current.delete(id));
    window.setTimeout(() => meet(failed), ASK_AGAIN);
  };
  const meet = (ids: unknown[]) => {
    if (Object.keys(known.current).length === 0) return;
    for (const id of ids) {
      if (typeof id !== "string" || !id.startsWith("U") || known.current[id] || asked.current.has(id)) continue;
      asked.current.add(id);
      waiting.current.add(id);
    }
    if (waiting.current.size > 0 && !soon.current) soon.current = window.setTimeout(() => void ask(), 0);
  };
  // A shared channel's members, met as it is joined; asked again a while later where they couldn't be read.
  const meetIn = (channel: string) =>
    void callMethod("conversations.members", { channel }).then((answer) => {
      const members = list(answer, "members");
      if (members) meet(members);
      else window.setTimeout(() => meetIn(channel), ASK_AGAIN);
    });
  useLive((event) => {
    if (event.type === "user_change" && event.user && typeof event.user === "object") put(event.user as User);
    // A change of one's own drawn before the server has it (and drawn back
    // when refused): its fields over the person as they are now.
    else if (event.type === "profile_drawn" && typeof event.id === "string" && known.current[event.id]) {
      const user = known.current[event.id];
      put({ ...user, profile: { ...user.profile, ...(event.profile as Profile) } });
    }
    else if (event.type === "member_joined_channel" || event.type === "message") meet([event.user, event.inviter]);
    else if (event.type === "channel_joined") {
      const joined = event.channel as ConversationObject | undefined;
      if (joined?.id && joined.is_ext_shared) meetIn(joined.id);
    }
  });
  // A status goes as its time ends, with nothing said of it: drawn then.
  useEffect(() => {
    const now = Date.now();
    const ends = Object.values(users).map((user) => (user.profile?.status_expiration ?? 0) * 1000).filter((end) => end > now);
    if (ends.length === 0) return;
    const timer = window.setTimeout(() => setUsers((them) => ({ ...them })), Math.min(Math.min(...ends) - now + 500, 2 ** 31 - 1));
    return () => window.clearTimeout(timer);
  }, [users]);
  const photos = useMemo(
    () => Object.fromEntries(Object.values(users).flatMap((user) => (user.profile?.image_512 ? [[user.id, user.profile.image_512] as const] : []))),
    [users],
  );
  return { users, photos, put, reload: load };
}
