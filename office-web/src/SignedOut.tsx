// An editor's sign-in ended while it has something that isn't saved — logged
// out from another device, or here in another tab: the file stays as it is
// under this window, and is saved once the person has signed in again, which
// they do in another tab. With nothing unsaved the page goes to the sign-in
// screen instead, as every page of the server does, and comes back to the file.
import { useEffect, useRef } from "react";
import { inAppWindow } from "@leafen/shared-web/appWindow";
import { leaveForSignIn, signInAddress } from "@leafen/shared-web/commonSignIn";
import { t } from "./i18n";
import type { Saves } from "./saves";

/** What an editor does as its sign-in ended (hold.ts `signedOut`), and as it is back. */
export const signInAgain = (saves: () => Saves, out: (now: boolean) => void) => (now: boolean) => {
  if (now && saves().now() === "saved") return leaveForSignIn();
  out(now);
  if (!now) void saves().settle();
};

export function SignedOut({ email, onDownload }: {
  /** The account the file was opened with, which saves it. */
  email: string;
  /** Keeps what isn't saved as a file on the device; none where the editor hasn't handed it over. */
  onDownload?: () => void;
}) {
  const tab = useRef<Window | null>(null);
  // Signed in there, its tab has nothing more to show.
  useEffect(() => () => tab.current?.close(), []);
  const signIn = () => {
    // The app's window has no tabs: it goes itself, the browser asking about what isn't saved.
    if (inAppWindow()) return leaveForSignIn();
    tab.current = window.open(signInAddress("/office/document"), "_blank");
  };
  return (
    <div className="scrim">
      <div className="dialog" role="alertdialog" aria-modal="true" aria-labelledby="signed-out-title" aria-describedby="signed-out-words">
        <h2 id="signed-out-title">{t("refused.signIn")}</h2>
        <p id="signed-out-words">{t("signedOut.unsaved", { email })}</p>
        <div className="dialog-buttons">
          {onDownload && <button type="button" className="pill" onClick={onDownload}>{t("menu.download")}</button>}
          <button type="button" className="pill primary" autoFocus onClick={signIn}>{t("app.signIn")}</button>
        </div>
      </div>
    </div>
  );
}
