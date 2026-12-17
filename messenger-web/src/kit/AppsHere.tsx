// What apps draw anywhere on the screen reads its workspace from here, and
// the windows they open stand over it.
import { lazy, Suspense, useCallback, useMemo, useState, type ReactNode } from "react";

import * as I from "../icons";
import type { Conversation } from "../Frame";
import { HuddlesHere } from "../huddle/Huddles";
import type { ThreadTools } from "../huddle/HuddleThread";
import type { HuddlePlace } from "../huddle/place";
import { useLive } from "../liveBus";
import { Avatar } from "../ui";
import type { Words } from "../words";
import { KitPlaceContext, type KitPlace } from "./screen";
import type { Offers } from "./useOffers";
import { AppWindows } from "./Windows";

const Allow = lazy(() => import("../apps/Allow").then((module) => ({ default: module.Allow })));

export function AppsHere(props: {
  t: Words;
  language: string;
  names: Record<string, string>;
  me?: { id: string } | null;
  people: { id: string; name: string }[];
  channels: { id: string; name: string }[];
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
  const place = useMemo<KitPlace>(
    () => ({
      t,
      language,
      names,
      me,
      people: people.map(({ id, name }) => ({ id, name, icon: <Avatar name={name} size={20} id={id} /> })),
      channels: channels.map(({ id, name }) => ({ id, name, icon: <I.Hash size={14} /> })),
      channel,
      failed: props.failed,
      offers: props.offers,
    }),
    [t, language, names, me, people, channels, channel, props.offers],
  );
  // A huddle's conversation by the names it has now: a channel's, a
  // direct message's people's (none with oneself or an app).
  const { placeOf } = props;
  const huddlePlace = useCallback((id: string): HuddlePlace | null => {
    const place = placeOf?.(id);
    if (!place) return null;
    if (place.kind === "channel") return { name: place.name, channel: true, able: true };
    const people = place.kind === "dm" ? [place.person] : place.people;
    const able = place.kind !== "dm" || (place.person.id !== me && !place.person.bot);
    return { name: people.map((one) => names[one.id] ?? one.name).join(", "), channel: false, able };
  }, [placeOf, names, me]);
  const threadTools = useMemo(() => (props.huddleThread && placeOf ? { ...props.huddleThread, conversationOf: placeOf } : undefined), [props.huddleThread, placeOf]);
  // An app asking to be installed from its own site.
  const [allowing, setAllowing] = useState<string | null>(null);
  useLive((event) => {
    if (event.type === "allow_app") setAllowing(String(event.search ?? ""));
  });
  return (
    <KitPlaceContext.Provider value={place}>
      <HuddlesHere t={t} language={language} me={me} names={names} placeOf={huddlePlace} current={channel} thread={threadTools} failed={props.failed}>{props.children}</HuddlesHere>
      <AppWindows t={t} />
      {allowing !== null && (
        <Suspense fallback={null}>
          <Allow t={t} search={allowing} channels={place.channels} onClose={() => setAllowing(null)} />
        </Suspense>
      )}
    </KitPlaceContext.Provider>
  );
}
