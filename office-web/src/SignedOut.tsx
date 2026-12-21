// An editor's sign-in ended while it has something that isn't saved — logged
// out from another device, or here in another tab: the file stays as it is
// under this window, and is saved once the person has signed in again, which
// they do in another tab. With nothing unsaved the page goes to the sign-in
// screen instead, as every page of the server does, and comes back to the file.
// So it is where another account signs in here, in another tab, over something
// unsaved (App.tsx): no more is written in what the first person opened, which
// is kept as theirs till they are back; opened anew the page is the other's.
import { useEffect, useRef } from "react";
import { holdKeys } from "./holdKeys";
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

export function SignedOut({ email, now, onDownload }: {
  /** The account the file was opened with, which saves it. */
  email: string;
  /** The account signed in here now in its place; none where it is only signed out. */
  now?: string;
  /** Keeps what isn't saved as a file on the device; none where the editor hasn't handed it over. */
  onDownload?: () => void;
}) {
  const tab = useRef<Window | null>(null);
  // Signed in there, its tab has nothing more to show.
  useEffect(() => () => tab.current?.close(), []);
  useEffect(() => holdKeys(), []);
  const signIn = () => {
    // The app's window has no tabs: it goes itself, the browser asking about what neither the drive nor this device has.
    if (inAppWindow()) return leaveForSignIn(true);
    tab.current = window.open(signInAddress("/office/document"), "_blank");
  };
  return (
    <div className="scrim">
      <div className="dialog" role="alertdialog" aria-modal="true" aria-labelledby="signed-out-title" aria-describedby="signed-out-words">
        <h2 id="signed-out-title">{t(now ? "signedOut.another" : "refused.signIn")}</h2>
        <p id="signed-out-words">{now ? t("signedOut.anotherSaid", { email, now }) : t("signedOut.unsaved", { email })}</p>
        <div className="dialog-buttons">
          {onDownload && <button type="button" className="pill" onClick={onDownload}>{t("menu.download")}</button>}
          {now && <button type="button" className="pill" onClick={() => window.location.reload()}>{t("fate.reload")}</button>}
          <button type="button" className="pill primary" autoFocus onClick={signIn}>{t("app.signIn")}</button>
        </div>
      </div>
    </div>
  );
}
