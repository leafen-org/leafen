import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

import { useAppPlatformAvailable } from "@/lib/appPlatformAvailability";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import { linkedNotesTool, linkedNotesZip, type LinkedNotesTool } from "@/lib/linkedNotes";
import type { Session } from "../../types";
import { AppInstallFlow } from "../admin/AppInstallFlow";
import { AppUnavailableNotice, useAppAvailability } from "../apps/AppUnavailable";
import { useUsableAppList } from "../apps/useUsableApps";
import { useProductPages } from "../product/productPagesContext";
import styles from "./LinkedNotesWay.module.css";
import { importToolIn } from "./vaultCards";

const TOOLBOX = "app.leafen.importtoolbox";

/**
 * Under a chosen ZIP of notes that link each other, or notes chosen together
 * that do, that the import toolbox's tool for them keeps those links and
 * pictures, which this import leaves as written — and the way there with the
 * same ZIP, or theirs made here: the tool's window; on a
 * server without the toolbox, its install first for the administrator, who to
 * ask for anyone else. The import goes on as chosen for who presses on.
 */
export function LinkedNotesWay({ files, session, onTool }: {
  files: readonly File[];
  session: Session;
  /** Opens the tool's window ("<app id>:<key>") with the file, at once or as soon as its app is there. */
  onTool: (tool: string, file: File) => void;
}) {
  const { t } = useTranslation("importDialog");
  const platform = useAppPlatformAvailable();
  const [linked, setLinked] = useState<{ files: readonly File[]; tool: LinkedNotesTool } | null>(null);
  useEffect(() => {
    let live = true;
    void linkedNotesTool(files).then((tool) => { if (live && tool) setLinked({ files, tool }); });
    return () => { live = false; };
  }, [files]);
  const tool = platform && linked?.files === files ? linked.tool : null;
  const card = `${TOOLBOX}:${tool ?? ""}`;
  const organizationId = useProductPages()?.organizationId;
  const { apps, loaded } = useUsableAppList(session, Boolean(tool && organizationId));
  const usable = Boolean(importToolIn(apps, organizationId, card));
  const availability = useAppAvailability(session, { app: TOOLBOX }, `org:${organizationId ?? ""}`, Boolean(tool) && loaded && !usable);
  const [installing, setInstalling] = useState(false);
  const [unreadable, setUnreadable] = useState(false);
  if (!tool || !loaded || (!usable && availability === undefined)) return null;
  const hand = () => {
    const name = t("batch.moreNames", { names: files[0]!.name.replace(/\.[^.]*$/u, ""), count: files.length - 1 });
    void linkedNotesZip(files, name).then((file) => onTool(card, file), () => setUnreadable(true));
  };
  const installs = availability?.state === "notInstalled" && availability.canManage;
  return (
    <div className={styles.way} role="status" data-linked-notes={usable ? "tool" : installs ? "install" : "ask"}>
      <p>{t(`kindWindow.linkedNotes.${tool}`)}</p>
      {usable || installs ? (
        <button type="button" className={styles.action} data-linked-notes-go data-focus-return="linked-notes"
          onClick={() => (usable ? hand() : setInstalling(true))}>
          {usable ? t(`kindWindow.linkedNotesMove.${tool}`) : t("kindWindow.linkedNotesInstall")}
        </button>
      ) : <AppUnavailableNotice compact availability={availability} session={session} />}
      {unreadable ? <p role="alert">{t("batch.unreadable")}</p> : null}
      {installing ? (
        <AppInstallFlow session={session} catalogId="builtin" appId={TOOLBOX} onClose={() => setInstalling(false)}
          onInstalled={() => { setInstalling(false); announceAppsChanged(); hand(); }} />
      ) : null}
    </div>
  );
}
