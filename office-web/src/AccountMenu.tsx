// The person signed in, at the corner of every screen of the office: their
// account's page and Log out, which is the server's one sign-out
// (shared-web commonSignIn.ts), which takes what this device keeps of the
// drive once the person has left. An editor first saves what it still has and
// lets its file go (`leaving`); where it can't, it is asked about here, once.
import { useEffect, useRef, useState } from "react";
import { ACCOUNT_PAGE_PATH, openSignOut } from "@leafen/shared-web/commonSignIn";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { initials } from "@leafen/shared-web/initials";
import { t } from "./i18n";
import { ownPlaceLink } from "@leafen/shared-web/ownPlaces";
import { within } from "@leafen/shared-web/withinTime";

// How long signing out waits for the file to be let go of: unheard, the drive lets it go by itself.
const LET_GO_MS = 3_000;

/**
 * What an editor does before its person leaves: saves all it has, saying whether it could, and lets its file go;
 * `unsaved` is the newest of what was changed that the drive hasn't said it has — on its way still, waiting its turn, or
 * refused —, null where there is none (fileFate.tsx keeps it in a copy where the file is out of reach).
 */
export type Leaving = {
  settle: () => Promise<boolean>; finish: () => Promise<boolean>; letGo: () => Promise<void>;
  unsaved: () => Promise<{ bytes: Uint8Array; name: string } | null>;
};

export function AccountMenu({ session, leaving }: { session: Session; leaving?: () => Leaving | null }) {
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [asking, setAsking] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const away = (event: PointerEvent) => !box.current?.contains(event.target as Node) && setOpen(false);
    const key = (event: KeyboardEvent) => event.key === "Escape" && setOpen(false);
    window.addEventListener("pointerdown", away, true);
    window.addEventListener("keydown", key);
    return () => {
      window.removeEventListener("pointerdown", away, true);
      window.removeEventListener("keydown", key);
    };
  }, [open]);
  const go = async () => {
    await within(leaving?.()?.letGo() ?? Promise.resolve(), LET_GO_MS, "The file wasn't let go of in time.").catch(() => undefined);
    openSignOut("/office/");
  };
  const signOut = async () => {
    setBusy(true);
    const saved = await (leaving?.()?.finish() ?? Promise.resolve(true));
    setBusy(false);
    if (saved) return go();
    setOpen(false);
    setAsking(true);
  };
  const { name, email } = session.user;
  const initial = initials(name || email);
  return (
    <div className="account" ref={box}>
      <button className="avatar" aria-haspopup="dialog" aria-expanded={open} aria-label={t("account.of", { name: name || email })} title={`${name}\n${email}`} onClick={() => setOpen(!open)}>
        {initial}
      </button>
      {open && (
        <div className="account-card" role="dialog" aria-label={t("account.of", { name: name || email })}>
          <div className="muted small">{email}</div>
          <span className="avatar large" aria-hidden>{initial}</span>
          <strong>{name}</strong>
          <a className="pill" {...ownPlaceLink(ACCOUNT_PAGE_PATH)}>{t("account.manage")}</a>
          <button className="pill" disabled={busy} onClick={() => void signOut()}>{t(busy ? "account.savingFirst" : "account.signOut")}</button>
        </div>
      )}
      {asking && (
        <div className="scrim">
          <div className="dialog" role="alertdialog" aria-modal="true" aria-labelledby="leave-title" onKeyDown={(event) => event.key === "Escape" && setAsking(false)}>
            <h2 id="leave-title">{t("account.unsavedTitle")}</h2>
            <p>{t("account.unsaved")}</p>
            <div className="dialog-buttons">
              <button className="pill primary" autoFocus onClick={() => setAsking(false)}>{t("presence.keepEditing")}</button>
              <button className="pill" onClick={() => void go()}>{t("account.signOutAnyway")}</button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
