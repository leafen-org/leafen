import { useEffect, useState } from "react";
import { Trans, useTranslation } from "react-i18next";
import { GlobeIcon, Settings } from "@/icons/leafen";
import { WarningIcon } from "@/icons/leafen/automationIcons";
import { addressReach } from "@/lib/addressReach";
import { serverUrl } from "@/lib/serverOrigin";
import { serverComputerContext } from "@/lib/serverComputer";
import { onWindowReturn } from "@/lib/windowReturn";
import { CONNECTION_POLICIES_CHANGED_EVENT, readWorkspaceConnectionPolicies } from "@/lib/workspaceConnectionPolicies";
import { usePageSiteHeard } from "@/lib/usePageOnlyReader";
import type { Session } from "@/types";
import { useProductPagesSelect } from "../product/productPagesStore";
import styles from "./PublishedSiteBanner.module.css";
import { openPageShare } from "./pageShareEvents";
import { keepPageBand, keptPageBand, pageBandOf, pageBandWords } from "./pageBandMemory";

// Whether a workspace keeps the bar on is kept for a minute, so a page opened
// again — or another page — doesn't read its policies again. A change of them
// here, or the window coming back, reads them anew. Which site a page is on
// comes with the summary its share button reads (usePageSiteHeard), which
// follows every change of the page's sharing and place.
const KEPT_MS = 60_000;
const kept = new Map<string, { at: number; read: Promise<boolean> }>();

function barKeptOn(session: Session, workspaceId: string): Promise<boolean> {
  const key = `${session.user.id}\u0000${workspaceId}`, held = kept.get(key);
  if (held && Date.now() - held.at < KEPT_MS) return held.read;
  const read = readWorkspaceConnectionPolicies(session, workspaceId).then((policies) => policies.siteBanner);
  kept.set(key, { at: Date.now(), read });
  read.catch(() => { if (kept.get(key)?.read === read) kept.delete(key); });
  return read;
}

/**
 * The bar over a page published as a site, or on the web by the site of a page
 * above it, as every page under a published one is:
 * a line naming the page's own address there, with "사이트 보기" and
 * "사이트 설정", while the workspace's "공개 페이지 → 설정" keeps it on (its default).
 * It has no close button.
 *
 * A page open to anyone with its web link and not published has no bar; the share window says what the
 * web link opens and, on a server no one outside reaches, that no one else
 * can open it yet (LocalAddressHint). A workspace's guest, who reads none of
 * its settings or sites, has none.
 *
 * The bar is drawn once its reads say which it is, or at once as the page
 * list, the page's first read, named its site (sitePath; page_site_path.go
 * on the server), or as the page last had it here (pageBandMemory.ts), so
 * the bar comes with the page and the page under it doesn't move.
 *
 * On a server only its computer or its network opens, the bar says in one
 * short line that no one else sees the page yet, as the share window's
 * publish tab warns: a notice published
 * on such a server reached no one outside for three days while the bar said
 * only that it was live.
 */
export function PublishedSiteBanner({ session, workspaceId, pageId, guest = false }: {
  session: Session; workspaceId: string; pageId: string; guest?: boolean;
}) {
  const { t } = useTranslation("topBar");
  // The page's address on its site as its summary said it, "" for none, and whether its workspace keeps the bar on.
  const heard = usePageSiteHeard(session, pageId);
  const [on, setOn] = useState<{ workspaceId: string; value: boolean } | null>(null);
  // The site the page list named as the page came, "" for none; a guest reads no sites.
  const listed = useProductPagesSelect((pages) => guest ? undefined : pages?.pages.find((page) => page.id === pageId)?.sitePath);

  useEffect(() => {
    if (guest) return undefined;
    let left = false;
    const read = () => {
      barKeptOn(session, workspaceId).then((value) => {
        if (!left) setOn({ workspaceId, value });
      }, () => {
        // Unread, there is no bar but the one the page came with.
        if (!left) setOn((current) => current?.workspaceId === workspaceId ? current : { workspaceId, value: false });
      });
    };
    const readAnew = () => {
      kept.delete(`${session.user.id}\u0000${workspaceId}`);
      read();
    };
    read();
    window.addEventListener(CONNECTION_POLICIES_CHANGED_EVENT, readAnew);
    const stopReturn = onWindowReturn(readAnew);
    return () => {
      left = true;
      window.removeEventListener(CONNECTION_POLICIES_CHANGED_EVENT, readAnew);
      stopReturn();
    };
  }, [guest, session, workspaceId]);

  // The bar the reads say: the site's where its read named one, none once the
  // site is known to have none, and none for a guest, who reads no sites.
  // Until then, the page list's or the bar kept here.
  const sitePath = on?.workspaceId !== workspaceId || heard === undefined ? undefined : on.value ? heard : "";
  const read = sitePath ? pageBandWords({ kind: "site", path: sitePath }) : guest || sitePath === "" ? "none" : "";
  useEffect(() => {
    const band = pageBandOf(read);
    if (band) keepPageBand(session.user.id, pageId, band);
  }, [read, pageId, session.user.id]);
  const lastBand = keptPageBand(session.user.id, pageId);
  const band = pageBandOf(read) ?? (listed ? { kind: "site" as const, path: listed } : listed === "" ? undefined : lastBand);
  if (band?.kind !== "site") return null;
  const href = serverUrl(band.path);
  const address = (() => {
    try {
      const url = new URL(href);
      // A page under the published one goes by its ID after the site's address: its start says which, and the bar stays a line.
      return `${url.host}${url.pathname}${url.search.length > 24 ? `${url.search.slice(0, 14)}…` : url.search}`;
    } catch {
      return band.path;
    }
  })();
  return (
    <div className={styles.banner} role="status" data-published-site-banner>
      <span className={styles.message}>
        <Trans t={t} i18nKey="siteBanner.published" values={{ address }}
          components={{ site: <a href={href} title={band.path.includes("?") ? href : undefined} target="_blank" rel="noopener noreferrer" /> }} />
      </span>
      <a className={styles.button} href={href} target="_blank" rel="noopener noreferrer" data-published-site-view>
        <GlobeIcon size="small" aria-hidden="true" /> {t("siteBanner.view")}
      </a>
      <button type="button" className={styles.button} data-published-site-settings
        onClick={(event) => openPageShare({ pageId, tab: "publish", opener: event.currentTarget })}>
        <Settings size="small" aria-hidden="true" /> {t("siteBanner.settings")}
      </button>
      <NotOutside origin={href} />
    </div>
  );
}

/** The bar's words for a page at an address no one outside the server's computer or network opens; nothing otherwise. */
function NotOutside({ origin }: { origin: string }) {
  const { t } = useTranslation("topBar");
  const reach = addressReach(origin);
  if (!reach) return null;
  return (
    <span className={styles.notOutside} data-published-not-outside={reach}>
      <WarningIcon size="tiny" aria-hidden="true" className={styles.notOutsideIcon} />
      {reach === "home" ? t("siteReach.home") : t("siteReach.loopback", { context: serverComputerContext() })}
    </span>
  );
}
