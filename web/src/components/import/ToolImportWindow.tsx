import { ServerAppsIcon, X } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { useCallback, useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";

import { appText } from "../admin/administratorAppsApi";
import { AppPlaceFrame } from "../apps/AppPlaceFrame";
import { appPlaceMayGo } from "../apps/useAppUnsaved";
import type { UsableApp, UsableAppImportSource } from "../../appPlatformWire.generated";
import type { Session } from "../../types";
import { ToolImportPhaseBody } from "./ToolImportPhaseBody";
import { useToolImport } from "./useToolImport";
import importStyles from "./ImportDialog.module.css";
import windowStyles from "./NotionMigrationWindow.module.css";
import styles from "./ToolImportWindow.module.css";
import { appBridgeRefusal } from "@/components/apps/appFrameBridge";
import { ReadFailed } from "@/components/ReadFailed";
import { useServiceAnswers } from "@/lib/serverServices";
import { DriveVaultChoices } from "./DriveVaultChoices";
import { DRIVE_VAULT_CARD } from "./vaultCards";

// "〈도구〉에서 옮기기": a centred window over the import
// screen — the tool's name and line, Leafen's "앱 · 〈앱〉" mark so no app
// passes as another, then the app's own screen for the tool (an account to
// connect, an export to choose). When the app hands Leafen its bundle,
// Leafen takes it and the migration's draft, run and report follow here.
// Above the screen of the card that moves Obsidian vaults, while the drive
// answers, the vaults in the person's drive: one picked opens the screen
// again with its folder's ZIP handed in (importSource.driveFolder), as a ZIP
// the person chose; a ZIP chosen before the window opened (LinkedNotesWay) is
// handed in the same way, with no name but its own.

export function ToolImportWindow({ usable, source, file, onClose: close, session, workspaceId }: {
  usable: UsableApp;
  source: UsableAppImportSource;
  /** The export to open with, chosen already. */
  file?: File;
  onClose(): void;
  session: Session;
  workspaceId: string;
}) {
  const { t, i18n } = useTranslation(["importDialog", "common"]);
  // What the plugin's screen has unsaved asks first (useAppUnsaved.ts).
  const onClose = () => {
    const waits = appPlaceMayGo("importSource");
    if (waits) void waits.then((go) => { if (go) close(); });
    else close();
  };
  const titleId = useId();
  const dialogRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const port = useRef<MessagePort | null>(null);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [dialogRef.current?.parentElement], onEscape: onClose,
  });
  useEffect(() => {
    const frame = window.requestAnimationFrame(() => closeRef.current?.focus());
    return () => window.cancelAnimationFrame(frame);
  }, []);
  const name = appText(source.name, i18n.language);
  const tool = useToolImport({ session, workspaceId, label: name, tool: `${usable.appId}:${source.key}` });
  const { phase, earlier, ready, earlierFailed, readEarlierAgain, handOff, finish } = tool;
  const extra = useCallback(async (method: string, params: Record<string, unknown>) => {
    if (method !== "importBundle") throw appBridgeRefusal("unknownCall");
    const bundle = params.bundle;
    if (!(bundle instanceof Blob) || bundle.size === 0) throw new Error("invalid_input: Hand Leafen the bundle as a Blob.");
    await handOff(bundle);
    return null;
  }, [handOff]);
  const onDone = useCallback(() => { void finish(); }, [finish]);
  const driveVaults = useServiceAnswers("drive") && `${usable.appId}:${source.key}` === DRIVE_VAULT_CARD;
  const [handed, setHanded] = useState<{ id: string; name: string; file: File; turn: number } | null>(file ? { id: "", name: "", file, turn: 0 } : null);

  const window_ = (
    <div className={importStyles.overlay} style={{ zIndex }} data-tool-import-window={`${usable.appId}:${source.key}`}>
      <Backdrop className={importStyles.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={`${importStyles.dialog} ${windowStyles.window}`} role="dialog" aria-modal="true" aria-labelledby={titleId}>
        <header className={windowStyles.header}>
          <div>
            <h2 id={titleId}>{t("importDialog:tools.windowTitle", { name })}</h2>
            <p>{appText(source.description, i18n.language)}</p>
            <span className={styles.mark} data-tool-import-mark>
              <ServerAppsIcon size="small" aria-hidden="true" />
              {t("common:appPlace.markNamed", { app: appText(usable.name, i18n.language) })}
            </span>
          </div>
          <button ref={closeRef} type="button" className={importStyles.close} onClick={onClose} aria-label={t("importDialog:close")}>
            <X size="regular" aria-hidden="true" />
          </button>
        </header>
        <div className={styles.body}>
          {phase.kind === "app" ? (
            earlierFailed ? <ReadFailed message={t("importDialog:tools.earlierFailed")} onRetry={readEarlierAgain} /> : ready ? (
              <>
                {earlier.length ? <p className={styles.note} data-tool-import-earlier>{t("importDialog:tools.earlier")}</p> : null}
                {driveVaults ? <DriveVaultChoices session={session} chosen={handed?.id ?? ""}
                  onHand={(vault, file) => setHanded((last) => ({ id: vault.id, name: vault.name, file, turn: (last?.turn ?? 0) + 1 }))} /> : null}
                <AppPlaceFrame key={handed?.turn ?? 0} session={session} usable={usable} place="importSource" title={name}
                  opens={{ surface: "importSource", importSource: source.key }}
                  context={() => ({ importSource: { key: source.key, earlier, ...(handed ? { driveFolder: { name: handed.name, file: handed.file } } : {}) } })}
                  extra={extra} port={port} style={{ height: 380 }} />
              </>
            ) : <p className={styles.note} role="status">{t("importDialog:migration.reading")}</p>
          ) : <ToolImportPhaseBody phase={phase} session={session} workspaceId={workspaceId} onDone={onDone} />}
        </div>
      </section>
    </div>
  );
  return typeof document === "undefined" ? window_ : createPortal(window_, document.body);
}
