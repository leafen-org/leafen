// What an earlier version of Leafen kept on this device of a file it couldn't save, without saying for certain whose
// words they are (leftSaves.ts): another account of this browser's may have written them. They are never sent by
// themselves, nor shown, nor thrown away: to one who can open that file a band over their screens says that there is
// something of it, and a press takes it out, into a copy in their own drive. Put by, it is said again on the next page.
import { useEffect, useState } from "react";
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { t } from "./i18n";
import { editorAddress, homeOf } from "./kinds";
import { earlierLeft, takeEarlier, type Earlier } from "./leftSaves";
import type { Copied } from "./unsentCopies";

export function EarlierUnsent({ user }: { user: string }) {
  const [left, setLeft] = useState<Earlier[]>([]);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const [copy, setCopy] = useState<(Copied & { type: string }) | null>(null);
  useEffect(() => {
    let live = true;
    const look = () => void earlierLeft(user).then((all) => live && setLeft(all), () => undefined);
    look();
    window.addEventListener("online", look);
    return () => {
      live = false;
      window.removeEventListener("online", look);
    };
  }, [user]);
  const next = left[0];
  if (copy) {
    return (
      <div className="server-band" role="status">
        <span className="server-band-text">{t("earlier.copied", { name: fileNameInLine(copy.name) })}</span>
        <a className="server-band-open" href={editorAddress(homeOf(copy.type) ?? "document", copy.id)}>{t("fate.openCopy")}</a>
        <button type="button" className="server-band-open" onClick={() => setCopy(null)}>{t("earlier.close")}</button>
      </div>
    );
  }
  if (!next) return null;
  const take = async () => {
    setBusy(true);
    const made = await takeEarlier(user, next).catch(() => null);
    setBusy(false);
    setFailed(!made);
    if (!made) return;
    setCopy({ ...made, type: next.type });
    setLeft((all) => all.slice(1));
  };
  return (
    <div className="server-band" role="status">
      <span className="server-band-text">{t(failed ? "earlier.failed" : "earlier.left", { name: fileNameInLine(next.name) })}</span>
      <button type="button" className="server-band-open" disabled={busy} onClick={() => void take()}>{t("earlier.take")}</button>
      <button type="button" className="server-band-open" onClick={() => setLeft((all) => all.slice(1))}>{t("earlier.later")}</button>
    </div>
  );
}
