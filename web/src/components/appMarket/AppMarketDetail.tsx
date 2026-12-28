import { useTranslation } from "react-i18next";
import { appText } from "@/components/admin/administratorAppsApi";
import { fitsHereText } from "@/components/admin/selfUpdateWords";
import type { Session } from "@/types";
import { desktopOnly, type MarketApp, type MarketDevice } from "./appMarketModel";
import { makerWords, MarketActionButton, MarketIcon, type MarketPress } from "./AppMarketParts";
import { AppMarketShots } from "./AppMarketShots";
import { LISTING_GUIDE, usePublishCopy } from "./appPublishGuide";
import { AppEnglishMark } from "./AppEnglishMark";
import { drawnInEnglish } from "./appMarketLanguages";
import { AppSampleMark } from "./AppSampleMark";
import css from "./AppMarket.module.css";
import page from "./AppMarketPage.module.css";
import panels from "./AppMarketPanels.module.css";

type Translate = (key: string, values?: Record<string, unknown>) => string;

/** Whether an app reaches outside the server, and how, in the reader's words; "" where its listing doesn't say. */
function networkWords(app: MarketApp, t: Translate) {
  return app.network === "none" ? t("apps.browse.noNetwork") : app.network === "relay" ? t("apps.market.detail.networkRelay")
    : app.network === "direct" ? t("apps.market.detail.networkDirect") : "";
}

/**
 * An app's page in the market: its picture, name, maker and version over its
 * one button; for a sample ("샘플" beside its name), that it was made on the
 * app platform to show how an app is built, with a link to its source; its
 * screenshots, a row for each device it has them for; what
 * it is for and what this version changed; what it does as the people at
 * it — for an app on the app platform each service it uses, how far and why,
 * which each person allows the first time they open it — and whether it
 * reaches outside the server; and what is known of its version — reviewed by
 * Leafen (an app of the official catalog) or not, its kind, whether it is
 * signed, its license, the devices it is made for, the Leafen it needs. Where
 * this server is too old for its newest version, it stands at the newest it
 * can run and says so. An app made here has, under what it is for, the way to publish it for other
 * Leafen servers: what Leafen's list of apps takes — public source under any
 * license, read by the agent that reviews each version —, what asking for
 * it lets Leafen do, how each version comes as a pull request (the first
 * adds the app's line, a later one changes only its release tag), the words
 * that have an agent get it ready
 * (usePublishCopy) and the platform's guide.
 */
export function AppMarketDetail({ session, app, device, onBack, onPress }: {
  session: Session; app: MarketApp;
  /** The device the market lists for: its screenshots come first. */
  device: MarketDevice;
  onBack(): void; onPress: MarketPress;
}) {
  const { t, i18n } = useTranslation(["serverConsole", "common"]);
  const copyPublish = usePublishCopy(app);
  const entry = app.entry;
  const service = entry.kind === "service-app";
  const network = networkWords(app, t);
  const changes = appText(entry.changes ?? {}, i18n.language);
  const facts = [
    t("apps.market.detail.kind", { kind: t(`apps.kind.${entry.kind}`) }),
    ...(service ? [t(entry.keyFingerprint ? "apps.platform.signed" : "apps.platform.unsigned")] : []),
    ...(entry.license ? [t("apps.market.detail.license", { license: entry.license })] : []),
    ...(app.devices ? [t(desktopOnly(app) ? "apps.market.detail.desktopOnly" : app.devices.includes("desktop") ? "apps.market.detail.bothDevices"
      : "apps.market.detail.mobileOnly")] : []),
    ...(app.minLeafen ? [t("apps.market.detail.minLeafen", { version: app.minLeafen })] : []),
  ];
  const meta = [...(app.maker.builtin || app.maker.developer ? [makerWords(app, t)] : []), ...(app.version ? [t("apps.version", { version: app.version })] : [])].join(" · ");
  // Reviewed by Leafen is an app of the official catalog; Leafen's own apps are its own.
  const review = app.builtin ? "builtin" : app.reviewed ? "reviewed" : "unreviewed";
  return (
    <article className={page.detail} data-market-detail={app.id} aria-labelledby="app-market-detail-name">
      <button type="button" className={css.backLink} onClick={onBack} data-market-detail-back>
        <span aria-hidden="true">←</span> {t("apps.market.title")}
      </button>
      <header className={page.detailHead}>
        <MarketIcon app={app} className={page.detailIcon} />
        <div className={page.detailTitle}>
          <h2 id="app-market-detail-name">{app.name}{entry.example ? <> <AppSampleMark /></> : null}{drawnInEnglish(app, i18n.language) ? <> <AppEnglishMark app={app} /></> : null}</h2>
          <span>{meta}</span>
          {entry.newer ? <span data-market-newer={entry.newer.version}>{fitsHereText(entry.version, entry.newer, t)}</span> : null}
        </div>
        <MarketActionButton app={app} onPress={onPress} wide />
      </header>
      <div className={page.detailColumns}>
        <div className={page.detailMain}>
          {entry.example ? (
            <p data-market-sample>
              {t("apps.market.detail.sample")}
              {entry.repo ? <> <a className={page.sourceLink} href={`https://github.com/${entry.repo}`} target="_blank" rel="noopener noreferrer"
                data-market-source={entry.repo}>{t("apps.market.detail.source")}</a></> : null}
            </p>
          ) : null}
          {(device === "mobile" ? ["mobile", "desktop"] as const : ["desktop", "mobile"] as const).map((each) => (entry.screenshots?.[each]?.length
            ? <AppMarketShots key={each} session={session} device={each} shots={entry.screenshots[each]} name={app.name} /> : null))}
          {app.summary ? (
            <section aria-labelledby="app-market-detail-about">
              <h3 id="app-market-detail-about" className={page.sectionTitle}>{t("apps.market.detail.about")}</h3>
              <p>{app.summary}</p>
            </section>
          ) : null}
          {changes ? (
            <section aria-labelledby="app-market-detail-changes" data-market-changes>
              <h3 id="app-market-detail-changes" className={page.sectionTitle}>{t("apps.market.detail.changes")}</h3>
              <p>{changes}</p>
            </section>
          ) : null}
          {app.madeHere ? (
            <section className={page.box} aria-labelledby="app-market-publish-title" data-market-publish>
              <h3 id="app-market-publish-title">{t("apps.market.publish.title")}</h3>
              <p>{t("apps.market.publish.lead")}</p>
              <ul>
                <li>{t("apps.market.publish.openSource")}</li>
                <li>{t("apps.market.publish.english")}</li>
                <li>{t("apps.market.publish.reviewed")}</li>
                <li>{t("apps.market.publish.copies")}</li>
                <li>{t("apps.market.publish.versions")}</li>
              </ul>
              <div className={panels.agentCopy}>
                <button type="button" className={css.secondaryButton} onClick={copyPublish} data-market-publish-copy>
                  {t("apps.market.publish.copy")}</button>
                <span>{t("apps.market.publish.copyHint")}</span>
              </div>
              <p>
                <a className={page.sourceLink} href={LISTING_GUIDE} target="_blank" rel="noopener noreferrer" data-market-publish-guide>
                  {t("apps.market.publish.guide")}</a>
              </p>
            </section>
          ) : null}
        </div>
        <aside className={page.detailSide}>
          <section className={page.box} aria-labelledby="app-market-detail-uses" data-market-uses>
            <h3 id="app-market-detail-uses">{t("apps.market.detail.uses")}</h3>
            {service ? <p className={page.boxNote}>{t("apps.market.detail.usesNote")}</p> : null}
            {service && !entry.uses.length ? <p className={page.boxNote}>{t("apps.platform.usesNothing")}</p> : null}
            {service ? entry.uses.map((use) => (
              <div key={use.service} className={page.use}>
                <span className={page.useHead}>
                  <strong>{t(`apps.platform.services.${use.service}`, { defaultValue: use.service })}</strong>
                  <span className={page.useLevel}>{t(use.service === "invitations" ? "apps.market.detail.maySend"
                    : use.may === "change" ? "apps.market.detail.mayChange" : "apps.market.detail.mayRead")}</span>
                </span>
                {appText(use.why ?? {}, i18n.language) ? <span className={page.useWhy}>{appText(use.why, i18n.language)}</span> : null}
              </div>
            )) : <p className={page.boxNote}>{t("apps.market.detail.pluginUses")}</p>}
            {network ? <p className={page.boxNote} data-market-network={app.network}>{network}</p> : null}
          </section>
          <section className={review === "unreviewed" ? page.unreviewedBox : page.reviewedBox} data-market-reviewed={review}>
            <h3>{review === "builtin" ? t("apps.trust.builtin") : review === "reviewed"
              ? (app.version ? t("apps.market.detail.reviewedVersion", { version: app.version }) : t("apps.market.detail.reviewed"))
              : t("apps.market.detail.notReviewed")}</h3>
            <ul>{facts.map((fact) => <li key={fact}>{fact}</li>)}</ul>
          </section>
        </aside>
      </div>
    </article>
  );
}
