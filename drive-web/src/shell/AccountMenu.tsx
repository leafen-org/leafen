// The account's menu, from the round picture at the top: who is signed in,
// the account's own page, in a browser the way back to the server's start
// screen (shared-web startScreen.ts), and Log out — which is the server's one
// sign-out, asked about first while files are still going up, as they would stop.
import { useEffect, useRef, useState } from "react";
import { ACCOUNT_PAGE_PATH, openSignOut } from "@leafen/shared-web/commonSignIn";
import { agentConnectFromHere, showsAgentConnectLine } from "@leafen/shared-web/agentConnect";
import { agentConnectLine } from "@leafen/shared-web/agentConnectLine";
import { showsStartScreenLine, START_SCREEN_PATH } from "@leafen/shared-web/startScreen";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { uploadsLeft } from "../files/uploads";
import { Dialog } from "../dialogs/Dialog";
import { initials } from "../format";
import { t } from "../i18n";
import { Icon } from "../icons";
import { letGoLeaving, unsentLeaving } from "../offline/offline";
import { useDrive } from "../state";
import { goBack, placeNow } from "./keyboardPlace";

export function AccountMenu({ session }: { session: Session }) {
  const { openDialog } = useDrive();
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const { name, email } = session.user;
  useEffect(() => {
    if (!open) return;
    const place = placeNow();
    const away = (event: MouseEvent) => {
      if (event.target instanceof Node && !box.current?.contains(event.target)) setOpen(false);
    };
    const key = (event: KeyboardEvent) => event.key === "Escape" && setOpen(false);
    window.addEventListener("mousedown", away, true);
    window.addEventListener("keydown", key);
    return () => {
      window.removeEventListener("mousedown", away, true);
      window.removeEventListener("keydown", key);
      window.setTimeout(() => goBack(place));
    };
  }, [open]);
  const logOut = async () => {
    setOpen(false);
    const left = uploadsLeft();
    const unsent = await unsentLeaving();
    if (left || unsent) openDialog(<SignOutAnyway left={left} unsent={unsent} />);
    else leave();
  };
  const picture = initials(name || email);
  return (
    <div ref={box}>
      <button className="avatar large" aria-label={t("account.open", { name: name || email })}
        data-tip={[t("account.tip"), name, email].filter(Boolean).join("\n")} data-tip-titled aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen(!open)}>
        {picture}
      </button>
      {open && (
        <div className="account-menu" role="dialog" aria-label={t("account.title")}>
          <span className="account-mail">{email}</span>
          <span className="avatar" aria-hidden>
            {picture}
          </span>
          <h2>{t("account.hello", { name: name || email })}</h2>
          <a className="outline-button" href={ACCOUNT_PAGE_PATH}>
            {t("account.manage")}
          </a>
          {showsAgentConnectLine() && (
            <a className="account-out" href={agentConnectFromHere()} onClick={() => setOpen(false)} data-agent-connect>
              <Icon name="robot" size={18} /> {agentConnectLine()}
            </a>
          )}
          {showsStartScreenLine() && (
            <a className="account-out" href={START_SCREEN_PATH} onClick={() => setOpen(false)}>
              <Icon name="grid" size={18} /> {t("account.startScreen")}
            </a>
          )}
          <button className="account-out" onClick={() => void logOut()}>
            <Icon name="open" size={18} /> {t("account.logOut")}
          </button>
        </div>
      )}
    </div>
  );
}

/**
 * Signs out: the server's one sign-out asks about what isn't sent yet and leaves nothing of the person's files on this
 * device. Whoever signs in next comes back to `to`.
 */
export function leave(to = "/drive/"): void {
  openSignOut(to);
}

/** Asks before a sign-out that would stop the files still going up, or lose what was changed here offline. */
function SignOutAnyway({ left, unsent }: { left: number; unsent: number }) {
  const { closeDialog } = useDrive();
  return (
    <Dialog
      title={t(left ? "account.uploadsTitle" : "offline.leaveTitle")}
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>
            {t("account.stay")}
          </button>
          <button className="text-button primary" onClick={() => void (unsent ? letGoLeaving() : Promise.resolve()).then(() => leave())}>
            {t("account.logOut")}
          </button>
        </>
      }
    >
      {left > 0 && <p className="dialog-text">{t("account.uploadsBody", { count: left })}</p>}
      {unsent > 0 && <p className="dialog-text">{t("offline.leaveUnsent", { count: unsent })}</p>}
    </Dialog>
  );
}
