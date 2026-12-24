// A link anyone may open, opened with no sign-in: the file or the folder to
// read and download, with the way to sign in and come back to it. Nothing
// else of the drive is here, as nothing else is open to them: any other
// address, and a link that opens nothing — closed, or of nothing there, which
// are told no apart —, goes to the sign-in screen, which comes back to it.
import { useEffect, useState } from "react";
import { leaveForSignIn, signInAddress } from "@leafen/shared-web/commonSignIn";
import type { DriveFile } from "../api";
import { readWithLink } from "../files/editors";
import { ApiError } from "../refusals";
import { t } from "../i18n";
import { FOLDER, SHORTCUT } from "../driveTypes";
import { useRoute } from "../router";
import { Downloads } from "../shell/Downloads";
import { FootPanels } from "../shell/FootPanel";
import { useServiceTitle } from "../shell/tabTitle";
import { framed } from "../framed";
import { LinkFile } from "./LinkFile";
import { LinkFolder } from "./LinkFolder";
import { readLinked } from "./linkApi";
import "./link.css";

/** Where signing in comes back to: the page as it is. */
export const signInHere = () => signInAddress(window.location.pathname + window.location.search);

export function SignInButton() {
  return (
    <a className="pill-button primary link-sign-in" href={signInHere()}>
      {t("app.signIn")}
    </a>
  );
}

/** To the sign-in screen at once, as every service goes with nobody signed in, and back to this address after. */
function LeavingToSignIn() {
  useServiceTitle();
  useEffect(() => leaveForSignIn(), []);
  return null;
}

/** That a sign-in is needed, with its button, where the page can't leave for it: a dialog framed in an editor's page, and a server that didn't answer. */
function SignInNeeded() {
  useServiceTitle();
  return (
    <main className="center-page">
      <p>{t("app.signInNeeded")}</p>
      <SignInButton />
    </main>
  );
}

function Loading() {
  useServiceTitle();
  return <main className="center-page muted">{t("app.loading")}</main>;
}

/** What the drive shows no one signed in: the item its address names, where that is open, or else the sign-in screen. */
export function LinkPage() {
  const route = useRoute();
  // A dialog framed in an editor's page is a person's alone.
  const id = !framed && (route.page === "file" || route.page === "folder") ? route.id : null;
  // What the drive told of the item asked for: null where it isn't open, or isn't there; `unread` where the drive didn't answer.
  const [told, setTold] = useState<{ id: string; file: DriveFile | null; unread?: boolean } | null>(null);
  useEffect(() => {
    if (!id) return;
    let live = true;
    readWithLink(id);
    // A shortcut's own address opens what it leads to.
    readLinked(id).then((file) => (file.mimeType === SHORTCUT && file.shortcutDetails ? readLinked(file.shortcutDetails.targetId) : file)).then(
      (file) => live && setTold({ id, file }),
      (error: unknown) => live && setTold({ id, file: null, unread: !(error instanceof ApiError && [401, 403, 404].includes(error.status)) }),
    );
    return () => {
      live = false;
    };
  }, [id]);
  if (framed) return <SignInNeeded />;
  if (!id) return <LeavingToSignIn />;
  if (told?.id !== id) return <Loading />;
  if (!told.file) return told.unread ? <SignInNeeded /> : <LeavingToSignIn />;
  return (
    <>
      {told.file.mimeType === FOLDER ? <LinkFolder key={id} folder={told.file} /> : <LinkFile key={id} file={told.file} />}
      <FootPanels>
        <Downloads />
      </FootPanels>
    </>
  );
}
