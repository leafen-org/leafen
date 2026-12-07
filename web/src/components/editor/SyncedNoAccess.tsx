import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { request } from "@/apiTransport";
import { EyeSlashIcon } from "@/icons/leafen";
import { isDefinitiveReadDenial } from "@/lib/readDenial";
import type { Session } from "@/types";
import { NoAccessRequest } from "./NoAccessRequest";
import styles from "./SyncedNoAccess.module.css";

/**
 * Whether the reader may not open the page a synced copy's original is on,
 * asked once its body couldn't show the original: the server's answer that
 * the page isn't theirs, not a read that failed (lib/readDenial.ts). Null
 * until known, and while the original shows.
 */
export function useSyncedOriginalDenied(session: Session, pageId: string, missing: boolean): boolean | null {
  const [denied, setDenied] = useState<{ pageId: string; denied: boolean } | null>(null);
  useEffect(() => {
    if (!missing) return undefined;
    const controller = new AbortController();
    request<unknown>(`/pages/${encodeURIComponent(pageId)}?accessOnly=1`, { signal: controller.signal }, session)
      .then(() => setDenied({ pageId, denied: false }))
      .catch((error) => { if (!controller.signal.aborted) setDenied({ pageId, denied: isDefinitiveReadDenial(error) }); });
    return () => controller.abort();
  }, [missing, pageId, session]);
  return missing && denied?.pageId === pageId ? denied.denied : null;
}

/**
 * A synced copy whose original is on a page the reader can't open, in the
 * copy's place, as Notion's (seen 2026-11-28 in Chrome, two tabs at
 * different times): a box ringed in a hairline, a crossed-out eye, its name
 * and a line under it, and a button asking for access to the original's
 * page (NoAccessRequest).
 */
export function SyncedNoAccess({ session, pageId }: { session: Session; pageId: string }) {
  const { t } = useTranslation(["blockItem"]);
  return (
    <div className={styles.box} contentEditable={false} data-synced-no-access="">
      <EyeSlashIcon size="wide" weight="regular" className={styles.icon} aria-hidden="true" />
      <div className={styles.words}>
        <div className={styles.title}>{t("blockItem:synced.noAccess")}</div>
        <div className={styles.body}>{t("blockItem:synced.noAccessBody")}</div>
      </div>
      <NoAccessRequest session={session} address={pageId} mark="synced" />
    </div>
  );
}
