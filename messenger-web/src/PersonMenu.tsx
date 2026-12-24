// A person's own menu: a right-click on who sent a message — their picture or
// their name — or on a mention of them (data-person) opens it at the pointer:
// their profile, writing to them, putting them on the VIP list, and copying
// their name, their display name or their profile's link. One whose account is
// deactivated has the direct message there was, and is neither called by a
// display name nor made a VIP any more.
import { useEffect, useState, type ReactNode } from "react";

import { profileLink } from "./address";
import { MenuParts } from "./MenuParts";
import { calledName, fullName } from "./personName";
import { AtPointer } from "./Under";
import type { User } from "./usePeople";
import { setVip, useVips } from "./vips";
import type { Words } from "./words";

export function PersonMenu(o: {
  t: Words;
  me: string;
  users: Record<string, User>;
  // Whether the reader has a direct message with someone.
  talked: (id: string) => boolean;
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
  const name = calledName(user);
  const close = () => setAt(null);
  const item = (words: string, run: () => void): ReactNode => (
    <button type="button" role="menuitem" onClick={() => (close(), run())}><span>{words}</span></button>
  );
  return (
    <AtPointer key={`${at.x},${at.y}`} at={at} label={name} className="m-person-menu" onClose={close}>
      <MenuParts t={t} menu="person" rows={{
        profile: item(t("viewProfile"), () => o.onProfile(user.id)),
        message: (!user.deleted || o.talked(user.id)) && item(t("messageNamed", { name }), () => o.onMessage(user.id)),
        "copy-name": item(t("copyName"), () => o.onCopy(fullName(user), t("nameCopied"))),
        "copy-shown-name": !user.deleted && item(t("copyDisplayName", { name: `@${name}` }), () => o.onCopy(`@${name}`, t("nameCopied"))),
        "copy-link": item(t("copyLink"), () => o.onCopy(profileLink(user.id), t("linkCopied"))),
        vip: user.id !== o.me && !user.is_bot && !user.deleted && item(t(vips.includes(user.id) ? "vipRemove" : "vipAdd"), () => void setVip(user.id, !vips.includes(user.id))),
      }} />
    </AtPointer>
  );
}
