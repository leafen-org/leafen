import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { AppCatalogBrowse, AppCatalogSource } from "@/appPlatformWire.generated";
import { type AppCatalogKind, refreshAppCatalog } from "@/components/admin/administratorAppsApi";
import { displayDateTime } from "@/lib/displayDate";
import type { Session } from "@/types";
import panels from "./AppMarketPanels.module.css";
import { joinSentences } from "@/lib/sentenceGap";

/**
 * A trusted catalog the server couldn't read: one read from an address whose
 * last read failed, or that it hasn't read yet — its apps may be missing from
 * the market, or be as they were when it last read it (`fetchedAt`, none for
 * a catalog never read). A catalog from a file is read as it is added.
 */
export function unreadCatalogs(catalogs: AppCatalogSource[]): AppCatalogSource[] {
  return catalogs.filter((catalog) => catalog.source === "url" && (catalog.lastError !== "" || !catalog.fetchedAt));
}

/**
 * The catalogs the market couldn't read, said above its list — each by name,
 * with when it was last read, and a way to read it again — so an app missing
 * from the list isn't taken for one no catalog offers. Reading one again
 * answers with the market's list as it then is (`onBrowse`).
 */
export function AppMarketUnread({ session, kind, catalogs, onBrowse }: {
  session: Session;
  kind: AppCatalogKind;
  catalogs: AppCatalogSource[];
  onBrowse(next: AppCatalogBrowse): void;
}) {
  return (
    <>
      {unreadCatalogs(catalogs).map((catalog) => (
        <UnreadCatalog key={catalog.id} session={session} kind={kind} catalog={catalog} onBrowse={onBrowse} />
      ))}
    </>
  );
}

function UnreadCatalog({ session, kind, catalog, onBrowse }: {
  session: Session;
  kind: AppCatalogKind;
  catalog: AppCatalogSource;
  onBrowse(next: AppCatalogBrowse): void;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  // Reading it again says so at once, its button kept in place with the focus on it; one that still couldn't
  // be read says it tried.
  const [state, setState] = useState<"idle" | "reading" | "failed">("idle");
  async function readAgain() {
    if (state === "reading") return;
    setState("reading");
    try {
      onBrowse(await refreshAppCatalog(session, catalog.id, kind));
      setState("idle");
    } catch {
      setState("failed");
    }
  }
  const said = catalog.fetchedAt
    ? t("apps.market.unread.stale", { name: catalog.name, date: displayDateTime(catalog.fetchedAt) })
    : t("apps.market.unread.never", { name: catalog.name });
  const reading = state === "reading";
  return (
    <div className={reading ? panels.unreadReading : panels.unread} role={reading ? "status" : "alert"} data-market-unread={catalog.id}
      data-market-unread-reading={reading || undefined}>
      <span>{reading ? t("apps.market.unread.reading", { name: catalog.name })
        : state === "failed" ? joinSentences([said, t("apps.market.unread.stillUnread")]) : said}</span>
      <button type="button" className={panels.unreadAgain} aria-disabled={reading || undefined} onClick={() => void readAgain()}
        data-read-again>{t("common:retry")}</button>
    </div>
  );
}
