// A file's address in the office opened with no sign-in, or with one that had
// ended: one open to anyone with its link is read in the drive, whose page of
// it needs none (drive-web link/LinkPage.tsx), and any other says that it
// needs signing in.
import { useEffect, useState } from "react";
import { signInAddress } from "@leafen/shared-web/commonSignIn";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { t } from "./i18n";

/** Whether whoever has no sign-in may open the file: asked as they would. */
export const fileOpenToAnyone = async (id: string): Promise<boolean> => (await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(id)}?fields=id`, {}, null)).ok;

/** Whether whoever has no sign-in may ask at a presentation's session. */
export const sessionOpenToAnyone = async (code: string): Promise<boolean> => (await fetchSignedIn(`/drive/v3/audience/${encodeURIComponent(code)}`, {}, null)).ok;

/** What an office address shows with nobody signed in. `file`: the one it names, if it names one. */
export function NoOneSignedIn({ file }: { file: string | null }) {
  const [needed, setNeeded] = useState(file === null);
  useEffect(() => {
    if (file === null) return;
    let live = true;
    fileOpenToAnyone(file).catch(() => false).then((open) => {
      if (!live) return;
      if (open) window.location.replace(serverPath(`/drive/file/d/${encodeURIComponent(file)}/view`));
      else setNeeded(true);
    });
    return () => {
      live = false;
    };
  }, [file]);
  if (!needed) return <main className="office-message">{t("app.loading")}</main>;
  return (
    <main className="office-message">
      <p>{t("app.signInNeeded")}</p>
      <a className="pill primary" href={signInAddress(window.location.pathname + window.location.search)}>
        {t("app.signIn")}
      </a>
    </main>
  );
}
