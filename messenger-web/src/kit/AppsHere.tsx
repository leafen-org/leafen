// What apps draw anywhere on the screen reads its workspace from here, and
// the windows they open stand over it.
import { lazy, Suspense, useCallback, useContext, useMemo, useState, type ReactNode } from "react";

import * as I from "../icons";
import type { Conversation } from "../Frame";
import { HuddlesHere } from "../huddle/Huddles";
import type { ThreadTools } from "../huddle/HuddleThread";
import type { HuddlePlace } from "../huddle/place";
import type { InstallAsked } from "../apps/InstallAsk";
import { broadcast, useLive } from "../liveBus";
import { inUse } from "../personName";
import { ScreenBoundary } from "../ScreenBoundary";
import { Avatar } from "../ui";
import { PeopleContext } from "../usePeople";
import type { Words } from "../words";
import { KitPlaceContext, type KitPlace } from "./screen";
import type { Offers } from "./useOffers";
import { AppWindows } from "./Windows";
import { listed } from "../namesSaid";

const Allow = lazy(() => import("../apps/Allow").then((module) => ({ default: module.Allow })));
const InstallAsk = lazy(() => import("../apps/InstallAsk").then((module) => ({ default: module.InstallAsk })));
const CliSignIn = lazy(() => import("../apps/CliSignIn").then((module) => ({ default: module.CliSignIn })));

/** What apps' blocks read of the workspace, for the screen they are drawn on. */
export function useKitPlace(o: Omit<KitPlace, "people" | "channels"> & { people: { id: string; name: string }[]; channels: { id: string; name: string }[] }): KitPlace {
  const { t, language, names, me, people, channels, channel, offers, failed } = o;
  return useMemo<KitPlace>(
    () => ({
      t,
      language,
      names,
      me,
      people: people.map(({ id, name }) => ({ id, name, icon: <Avatar name={name} size={20} id={id} /> })),
      channels: channels.map(({ id, name }) => ({ id, name, icon: <I.Hash size={14} /> })),
      channel,
      failed,
      offers,
    }),
    [t, language, names, me, people, channels, channel, offers],
  );
}

export function AppsHere(props: {
  t: Words;
  language: string;
  names: Record<string, string>;
  me?: { id: string } | null;
  people: { id: string; name: string }[];
  // With the workspaces each is placed in, so a page that works in one
  // workspace (an app's consent) offers only that one's.
  channels: { id: string; name: string; places?: string[] }[];
  channel?: string;
  // Where a conversation ID leads, for a huddle's words.
  placeOf?: (id: string) => Conversation | null;
  // What a huddle's thread needs to show its messages and a box.
  huddleThread?: Omit<ThreadTools, "conversationOf">;
  failed: (why: string) => void;
  offers: Offers;
  children: ReactNode;
}) {
  const { t, language, names, people, channels } = props;
  const me = props.me?.id ?? "";
  const channel = props.channel ?? "";
  const place = useKitPlace({ t, language, names, me, people, channels, channel, failed: props.failed, offers: props.offers });
  // A huddle's conversation by the names it has now: a channel's, a
  // direct message's people's (none with oneself, an app, or one with no
  // account in use).
  const { placeOf } = props;
  const { users } = useContext(PeopleContext);
  const away = useMemo(() => Object.values(users).filter((user) => !inUse(user)).map((user) => user.id).join(), [users]);
  const huddlePlace = useCallback((id: string): HuddlePlace | null => {
    const place = placeOf?.(id);
    if (!place) return null;
    if (place.kind === "channel") return { id, name: place.name, channel: true, able: true };
    const people = place.kind === "dm" ? [place.person] : place.people;
    const able = place.kind !== "dm" || (place.person.id !== me && !place.person.bot && !away.split(",").includes(place.person.id));
    return { id, name: listed(people.map((one) => names[one.id] ?? one.name)), channel: false, able };
  }, [placeOf, names, me, away]);
  const threadTools = useMemo(() => (props.huddleThread && placeOf ? { ...props.huddleThread, conversationOf: placeOf } : undefined), [props.huddleThread, placeOf]);
  // An app asking to be installed from its own site.
  const [allowing, setAllowing] = useState<string | null>(null);
  const endAllowing = () => (setAllowing(null), broadcast({ type: "allow_ended" }));
  // One's own app asked to be installed (InstallAsk.tsx).
  const [installing, setInstalling] = useState<InstallAsked | null>(null);
  // The Slack CLI asking to sign in, by the command its login printed.
  const [cli, setCli] = useState<{ ticket: string; org: string } | null>(null);
  useLive((event) => {
    if (event.type === "allow_app") setAllowing(String(event.search ?? ""));
    else if (event.type === "install_app") setInstalling(event as unknown as InstallAsked);
    else if (event.type === "cli_sign_in") setCli({ ticket: String(event.ticket), org: String(event.org ?? "") });
  });
  return (
    <KitPlaceContext.Provider value={place}>
      <HuddlesHere t={t} language={language} me={me} names={names} placeOf={huddlePlace} current={channel} thread={threadTools} failed={props.failed}>{props.children}</HuddlesHere>
      <AppWindows t={t} />
      {cli && (
        <ScreenBoundary key={cli.ticket} t={t} over onClose={() => setCli(null)}>
          <Suspense fallback={null}>
            <CliSignIn t={t} {...cli} onClose={() => setCli(null)} />
          </Suspense>
        </ScreenBoundary>
      )}
      {installing && (
        <ScreenBoundary key={installing.app} t={t} over onClose={() => setInstalling(null)}>
          <Suspense fallback={<div className="m-allow-page" role="status" aria-busy="true" />}>
            <InstallAsk t={t} of={installing} channels={channels} onClose={() => setInstalling(null)} />
          </Suspense>
        </ScreenBoundary>
      )}
      {allowing !== null && (
        <ScreenBoundary t={t} over onClose={endAllowing}>
          <Suspense fallback={<div className="m-allow-page" role="status" aria-busy="true" />}>
            <Allow t={t} search={allowing} channels={channels} onClose={endAllowing} />
          </Suspense>
        </ScreenBoundary>
      )}
    </KitPlaceContext.Provider>
  );
}
