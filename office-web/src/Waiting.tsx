// What a file's page shows till something of the file is drawn on it, whoever opens it and whatever it is read or edited
// in: that it opens, a ring turning over the words — by the browser's compositor, so that it turns on while the page is
// busy reading a large file or drawing it —, and, where the file takes a while to come, how much of it has.
import { useEffect, useState, type RefObject } from "react";
import { flushSync } from "react-dom";
import { takeLine, useFileComing } from "@leafen/shared-web/filesComing";
import { megabytes, percentOf } from "./engine";
import { t, type MessageKey } from "./i18n";
import "./coming.css";
import "./waiting.css";

/** That a file opens; `of`, what its bytes are told of by (shared-web filesComing.ts). */
export function Opening({ of }: { of: string }) {
  const file = useFileComing(of);
  useEffect(takeLine, []);
  const words = file && t(file.stalled ? "editor.fileStalled" : file.there ? "editor.fileCome" : "editor.fileComeUntold",
    { come: megabytes(file.come), there: megabytes(file.there), percent: percentOf(file.come, file.there) });
  return (
    <div className="office-waiting">
      <span className="waiting-ring" aria-hidden />
      <span role="status">{t("app.loading")}</span>
      {file && (
        <span className="waiting-come">
          <span role="progressbar" aria-label={t("app.loading")} aria-valuenow={file.there ? percentOf(file.come, file.there) : undefined} aria-valuetext={words ?? undefined}>{words}</span>
          {file.stalled && <button className="coming-again" onClick={() => window.location.reload()}>{t("editor.comeAgain")}</button>}
        </span>
      )}
    </div>
  );
}

/** That a file opens, over what else stands there meanwhile: the version read before it, or the editor it is read in place of. Said after a moment. */
export const WaitingOver = () => <div className="waiting-over" role="status"><span className="waiting-ring" aria-hidden />{t("app.loading")}</div>;

/** Whether the band says that the file's pages are still to be made, and by whom: it doesn't open meanwhile. */
export const waitsForPages = (banner: MessageKey | null): boolean => banner === "refused.previewPending";

/** That a file opens, till what draws it to read (`light`) shows something of it: once it has, it is never said again. */
export function Waiting({ of, light }: { of: string; light: RefObject<HTMLElement | null> }) {
  const [drawn, setDrawn] = useState(false);
  // Once the page has it: where it stands after this in the page, it is given only then.
  useEffect(() => {
    const root = light.current;
    if (!root || drawn) return;
    const shows = () => root.childElementCount > 0 && !root.hidden && root.style.visibility !== "hidden";
    if (shows()) return setDrawn(true);
    // In the frame the file shows in, not one after it.
    const watch = new MutationObserver(() => shows() && flushSync(() => setDrawn(true)));
    watch.observe(root, { childList: true, attributes: true, attributeFilter: ["hidden", "style"] });
    return () => watch.disconnect();
  }, [light, drawn]);
  return drawn ? null : <Opening of={of} />;
}
