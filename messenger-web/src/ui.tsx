// Small pieces every screen of the messenger draws the same way.
import { useContext, type ReactNode } from "react";

import { PeopleContext } from "./usePeople";

/** A person's initials, for a picture they have not set. */
export function initials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return "?";
  if (words.length === 1) return [...words[0]].slice(0, 2).join("").toUpperCase();
  return (words[0][0] + words[1][0]).toUpperCase();
}

/** A person's photo (by id, from the people context), else their initials. */
/** menu says a right-click on it opens the person's menu (PersonMenu.tsx). */
export function Avatar({ name, size, id, menu }: { name: string; size: number; id?: string; menu?: boolean }) {
  const photo = useContext(PeopleContext).photos[id ?? ""];
  const person = menu ? id : undefined;
  if (photo) return <img className="m-avatar m-avatar-photo" data-person={person} src={photo} alt="" style={{ width: size, height: size }} aria-hidden="true" />;
  return (
    <span className="m-avatar" data-person={person} style={{ width: size, height: size, fontSize: size * 0.42 }} aria-hidden="true">
      {initials(name)}
    </span>
  );
}

/** The workspace's picture, or its initials. */
export function WorkspaceIcon({ workspace }: { workspace: string }) {
  const { icon } = useContext(PeopleContext);
  return icon ? <img src={icon} alt="" aria-hidden="true" /> : <>{initials(workspace)}</>;
}

export function IconButton({ label, children, onClick }: { label: string; children: ReactNode; onClick?: () => void }) {
  return (
    <button type="button" className="m-icon-button" aria-label={label} title={label} onClick={onClick}>
      {children}
    </button>
  );
}
