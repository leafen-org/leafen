// A person's own menu, as Slack's: a right-click on who sent a message — their
// picture or their name — or on a mention of them (data-person) opens it at
// the pointer: their profile, writing to them, putting them on the VIP list,
// and copying their name, their display name or their profile's link.
import { useEffect, useState, type ReactNode } from "react";

import { AtPointer } from "./Under";
import type { User } from "./usePeople";
import { setVip, useVips } from "./vips";
import type { Words } from "./words";

/** A person's profile as a link. */
export const profileLink = (id: string) => `${location.origin}${location.pathname.replace(/\/client\/([^/]+).*$/, "/client/$1")}/user/${id}`;

const realName = (user: User) => user.profile?.real_name || user.real_name || user.name || user.id;
const shownName = (user: User) => user.profile?.display_name || realName(user);

export function PersonMenu(o: {
  t: Words;
  me: string;
  users: Record<string, User>;
  onProfile: (id: string) => void;
  onMessage: (id: string) => void;
  onCopy: (text: string, said: string) => void;
}) {
  const { t } = o;
  const [at, setAt] = useState<{ x: number; y: number; id: string } | null>(null);
  const vips = useVips().ids;
  useEffect(() => {
    const asked = (event: MouseEvent) => {
      const id = event.target instanceof Element ? event.target.closest<HTMLElement>("[data-person]")?.dataset.person : "";
      if (!id || event.defaultPrevented) return;
      event.preventDefault();
      setAt({ x: event.clientX, y: event.clientY, id });
    };
    document.addEventListener("contextmenu", asked);
    return () => document.removeEventListener("contextmenu", asked);
  }, []);
  const user = at ? o.users[at.id] : undefined;
  if (!at || !user) return null;
  const name = shownName(user);
  const close = () => setAt(null);
  const item = (words: string, run: () => void): ReactNode => (
    <button type="button" role="menuitem" onClick={() => (close(), run())}><span>{words}</span></button>
  );
  const line = <div className="m-menu-line" role="separator" />;
  return (
    <AtPointer key={`${at.x},${at.y}`} at={at} label={name} className="m-person-menu" onClose={close}>
      {item(t("viewProfile"), () => o.onProfile(user.id))}
      {line}
      {item(t("messageNamed", { name }), () => o.onMessage(user.id))}
      {user.id !== o.me && !user.is_bot && line}
      {user.id !== o.me && !user.is_bot && item(t(vips.includes(user.id) ? "vipRemove" : "vipAdd"), () => void setVip(user.id, !vips.includes(user.id)))}
      {line}
      {item(t("copyName"), () => o.onCopy(realName(user), t("nameCopied")))}
      {item(t("copyDisplayName", { name: `@${name}` }), () => o.onCopy(`@${name}`, t("nameCopied")))}
      {item(t("copyLink"), () => o.onCopy(profileLink(user.id), t("linkCopied")))}
    </AtPointer>
  );
}
