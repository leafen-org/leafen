import { useEffect, useState } from "react";
import { Trans, useTranslation } from "react-i18next";
import { GlobeIcon, Settings } from "@/icons/leafen";
import { WarningIcon } from "@/icons/leafen/automationIcons";
import { addressReach } from "@/lib/addressReach";
import { serverUrl } from "@/lib/serverOrigin";
import { serverComputerContext } from "@/lib/serverComputer";
import { onWindowReturn } from "@/lib/windowReturn";
import { CONNECTION_POLICIES_CHANGED_EVENT, readWorkspaceConnectionPolicies } from "@/lib/workspaceConnectionPolicies";
import { listWorkspacePublicContent } from "@/lib/workspacePublicContent";
import type { Session } from "@/types";
import { useProductPagesSelect } from "../product/productPagesStore";
import styles from "./PublishedSiteBanner.module.css";
import { openPageShare, PUBLIC_CONTENT_CHANGED_EVENT } from "./pageShareEvents";
import { keepPageBand, keptPageBand, pageBandOf, pageBandWords } from "./pageBandMemory";

// What the bar reads is kept for a minute for the workspace (its policies)
// and the page (its site), so a page opened again — or another page — reads
// neither again (2026-11-12: two of the eleven requests each page open sent).
// A change of the workspace's public content or of its policies here, or
// the window coming back, reads them anew.
const KEPT_MS = 60_000;
const kept = new Map<string, { at: number; read: Promise<unknown> }>();

function keptRead<Value>(key: string, read: () => Promise<Value>): Promise<Value> {
  const held = kept.get(key);
  if (held && Date.now() - held.at < KEPT_MS) return held.read as Promise<Value>;
  const next = read();
  kept.set(key, { at: Date.now(), read: next });
  next.catch(() => { if (kept.get(key)?.read === next) kept.delete(key); });
  return next;
}

function forgetWorkspace(userId: string, workspaceId: string) {
  for (const key of kept.keys()) if (key.startsWith(`${userId}\u0000${workspaceId}\u0000`)) kept.delete(key);
}

/**
 * The bar over a page published as a site:
 * a line naming the address it is published at, with "사이트 보기" and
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
  const bandKey = `${session.user.id}\u0000${pageId}`;
  // The site's address its read named for this page, "" for none.
  const [answered, setAnswered] = useState<{ key: string; path: string } | null>(null);
  // The site the page list named as the page came, "" for none; a guest reads no sites.
  const listed = useProductPagesSelect((pages) => guest ? undefined : pages?.pages.find((page) => page.id === pageId)?.sitePath);

  useEffect(() => {
    if (guest) return undefined;
    let controller = new AbortController();
    const prefix = `${session.user.id}\u0000${workspaceId}\u0000`;
    const key = `${session.user.id}\u0000${pageId}`;
    const read = () => {
      controller.abort();
      controller = new AbortController();
      const { signal } = controller;
      Promise.all([
        keptRead(`${prefix}policies`, () => readWorkspaceConnectionPolicies(session, workspaceId)),
        // This page's own site, however many the workspace has.
        keptRead(`${prefix}site\u0000${pageId}`, () => listWorkspacePublicContent(session, workspaceId, undefined, { kind: "sites", pageId })),
      ]).then(([policies, content]) => {
        if (signal.aborted) return;
        const site = content.sites.find((item) => item.pageId === pageId);
        setAnswered({ key, path: policies.siteBanner && site?.path ? site.path : "" });
      }).catch(() => {
        // Unread, the bar goes by the page's reach alone.
        if (!signal.aborted) setAnswered((current) => current?.key === key ? current : { key, path: "" });
      });
    };
    const readAnew = () => {
      forgetWorkspace(session.user.id, workspaceId);
      read();
    };
    read();
    window.addEventListener(PUBLIC_CONTENT_CHANGED_EVENT, readAnew);
    window.addEventListener(CONNECTION_POLICIES_CHANGED_EVENT, readAnew);
    const stopReturn = onWindowReturn(readAnew);
    return () => {
      controller.abort();
      window.removeEventListener(PUBLIC_CONTENT_CHANGED_EVENT, readAnew);
      window.removeEventListener(CONNECTION_POLICIES_CHANGED_EVENT, readAnew);
      stopReturn();
    };
  }, [guest, pageId, session, workspaceId]);

  // The bar the reads say: the site's where its read named one, none once the
  // site is known to have none, and none for a guest, who reads no sites.
  // Until then, the page list's or the bar kept here.
  const sitePath = answered?.key === bandKey ? answered.path : undefined;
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
      return `${url.host}${url.pathname}`;
    } catch {
      return band.path;
    }
  })();
  return (
    <div className={styles.banner} role="status" data-published-site-banner>
      <span className={styles.message}>
        <Trans t={t} i18nKey="siteBanner.published" values={{ address }}
          components={{ site: <a href={href} target="_blank" rel="noopener noreferrer" /> }} />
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
