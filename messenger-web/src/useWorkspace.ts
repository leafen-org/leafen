// What the messenger holds of its workspace — its name and ID, its people's
// names (and who has left), the conversations the reader sees and what waits
// unread in them — read as it opens and again as the live line comes back,
// and changed a conversation or a person at a time for what the live line
// tells of (useChannelRefresh). A read that fails puts nothing in place of
// what was shown: it is read again in a while, the screen saying the server
// can't be reached only while nothing has been read yet.
import { useCallback, useLayoutEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import { keepChannelNames } from "./channelNames";
import { keepCodeStates } from "./codeStates";
import { keepOrg } from "./orgHere";
import { inviteesGone, withWhoCame } from "./invitees";
import { useLive } from "./liveBus";
import type { Counts, RawChannel } from "./raw";
import type { Place } from "./sidebar";
import type { TeamInfo } from "./teamWire.generated";
import type { UserObject } from "./usersWire.generated";
import { useChannelRefresh } from "./useChannelRefresh";
import { readCounts, readWorkspace, type Gone } from "./workspace";

// "start" is a server with no workspace yet, the reader the one who makes
// it; "unmade" the same for anyone else, who waits for it, or a reader in
// none of its workspaces, who finds those they may join.
export type Phase = "loading" | "start" | "unmade" | "ready" | "down";

export function useWorkspace(o: {
  // What else the screen reads once the workspace is read (its saved items,
  // drafts, to-dos, scheduled messages), and where it opens.
  // home is the reader's first workspace, whose general channel it opens at.
  onRead: (channels: RawChannel[], home: string) => void;
}) {
  const [phase, setPhase] = useState<Phase>("loading");
  const [workspace, setWorkspace] = useState("");
  const [icon, setIcon] = useState("");
  // Before there is one: its maker's own email domain, which names it first.
  const [ownDomain, setOwnDomain] = useState("");
  // The workspace's ID, which the address names it by.
  const [teamID, setTeamID] = useState("");
  // The organization and the workspaces of it the reader is in: more than
  // one, and the sidebar is the organization's.
  const [org, setOrg] = useState("");
  const [orgID, setOrgID] = useState("");
  const [places, setPlaces] = useState<Place[]>([]);
  const [channels, setChannels] = useState<RawChannel[]>([]);
  // Everyone, as last read with the rest of it (usePeople.tsx keeps them as they change).
  const [people, setPeople] = useState<UserObject[]>([]);
  const [names, setNames] = useState<Record<string, string>>({});
  // Who has left the workspace (or is a bot): named on their messages, not
  // offered to pick, add or message.
  const [gone, setGone] = useState<Gone>(new Map());
  const [unread, setUnread] = useState<Counts>({});
  const [mentioned, setMentioned] = useState<Counts>({});
  const channelsRef = useRef(channels);
  channelsRef.current = channels;
  // What messages call them by, however they came to change.
  useLayoutEffect(() => (keepChannelNames(channels), keepCodeStates(channels)), [channels]);
  useLayoutEffect(() => keepOrg(orgID, org, places), [orgID, org, places]);
  const onRead = useRef(o.onRead);
  onRead.current = o.onRead;

  const readOnce = useRef(false);
  const retry = useRef(0);
  const load = useCallback(async () => {
    window.clearTimeout(retry.current);
    const again = () => {
      if (!readOnce.current) setPhase("down");
      retry.current = window.setTimeout(() => void load(), 3000);
    };
    const team = await callMethod("team.info");
    if (!team.ok) {
      if (team.error === "team_not_found") (setOwnDomain(String(team.email_domain ?? "")), setPhase(team.can_create === false ? "unmade" : "start"));
      else again();
      return;
    }
    const info: Partial<TeamInfo> = team.team;
    setWorkspace(info.name ?? "");
    setIcon(info.icon?.image_132 ?? "");
    setTeamID(info.id ?? "");
    setOrg(info.enterprise_name ?? "");
    setOrgID(info.enterprise_id ?? "");
    const teams = await callMethod("client.teams", { include_icon: "true" });
    if (teams.ok) {
      setPlaces(teams.teams.map((one) => ({ id: one.id, name: one.name, domain: one.domain, icon: one.icon?.image_132 })));
    }
    const read = await readWorkspace();
    if (!read) {
      again();
      return;
    }
    readOnce.current = true;
    setPeople(read.people);
    setNames(read.names);
    setGone(read.gone);
    setChannels(read.channels);
    setUnread(read.waiting);
    setMentioned(read.calling);
    setPhase("ready");
    onRead.current(read.channels, info.id ?? "");
  }, []);

  /** What waits unread, read again alone. */
  const recount = useCallback(async () => {
    const read = await readCounts();
    if (!read) return;
    setUnread(read.waiting);
    setMentioned(read.calling);
  }, []);

  // What the live line tells of a conversation or person changes that one
  // alone: a burst of joins (adding everyone, people arriving by the
  // hundred) reads the channel once.
  const namesRef = useRef(names);
  namesRef.current = names;
  // One shown by their ID had no name when read: read again as they come up.
  const refresh = useChannelRefresh({ setChannels, setNames, setGone, known: (user) => Boolean(namesRef.current[user]) && namesRef.current[user] !== user });

  // A person as the live line tells of them anew (user_change, or one met as
  // they write): their name, and whether they have left or are a bot, as on
  // opening — an app's bot met in a channel is no one's direct message.
  const rename = useCallback((user: { id: string; deleted?: boolean; is_bot?: boolean }, name: string) => {
    setNames((now) => (now[user.id] === name ? now : { ...now, [user.id]: name }));
    const is = user.is_bot ? "bot" : user.deleted ? "left" : undefined;
    setGone((now) => {
      if (now.get(user.id) === is) return now;
      const next = new Map(now);
      if (is) next.set(user.id, is);
      else next.delete(user.id);
      return next;
    });
  }, []);

  // Someone only invited is there no more: their direct messages are with who
  // came in their place, whom usePeople names. Taken back, they left: their
  // direct messages and what names them call them by the name they had.
  useLive((event) => {
    const gone = inviteesGone(event);
    if (!gone) return;
    const isGone = (id: string) => gone.ids.includes(id);
    if (gone.came) setChannels((now) => now.map((one) => (one.is_im || one.is_mpim ? withWhoCame(one, gone) : one)));
    if (gone.came) setNames((now) => Object.fromEntries(Object.entries(now).filter(([id]) => !isGone(id))));
    else setGone((now) => new Map([...now, ...gone.ids.map((id) => [id, "left"] as const)]));
  });

  return { phase, setPhase, people, workspace, icon, ownDomain, teamID, org, places, channels, channelsRef, names, gone, unread, setUnread, mentioned, setMentioned, load, recount, refresh, rename };
}
