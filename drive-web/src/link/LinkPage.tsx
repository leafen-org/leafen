// A link anyone may open, opened with no sign-in: the file or the folder to
// read and download, with the way to sign in and come back to it. Nothing
// else of the drive is here, as nothing else is open to them, and a link
// that opens nothing says no more than that a sign-in is asked for.
import { useEffect, useState } from "react";
import { signInAddress } from "@leafen/shared-web/commonSignIn";
import type { DriveFile } from "../api";
import { readWithLink } from "../files/editors";
import { t } from "../i18n";
import { FOLDER, SHORTCUT } from "../driveTypes";
import { useRoute } from "../router";
import { Downloads } from "../shell/Downloads";
import { useServiceTitle } from "../shell/tabTitle";
import { framed } from "../views/Framed";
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

/** What the drive shows no one signed in: the item its address names, where that is open, or that a sign-in is needed. */
export function LinkPage() {
  const route = useRoute();
  // A dialog framed in an editor's page is a person's alone.
  const id = !framed && (route.page === "file" || route.page === "folder") ? route.id : null;
  // What the drive told of the item asked for: null where it isn't open, or isn't there.
  const [told, setTold] = useState<{ id: string; file: DriveFile | null } | null>(null);
  useEffect(() => {
    if (!id) return;
    let live = true;
    readWithLink(id);
    // A shortcut's own address opens what it leads to.
    readLinked(id).then((file) => (file.mimeType === SHORTCUT && file.shortcutDetails ? readLinked(file.shortcutDetails.targetId) : file)).then(
      (file) => live && setTold({ id, file }),
      () => live && setTold({ id, file: null }),
    );
    return () => {
      live = false;
    };
  }, [id]);
  if (!id) return <SignInNeeded />;
  if (told?.id !== id) return <Loading />;
  if (!told.file) return <SignInNeeded />;
  return (
    <>
      {told.file.mimeType === FOLDER ? <LinkFolder key={id} folder={told.file} /> : <LinkFile key={id} file={told.file} />}
      <div className="foot-panels">
        <Downloads />
      </div>
    </>
  );
}
