import { createContext, useContext } from "react";
import { useTranslation } from "react-i18next";
import { AppRowIcon } from "@/components/admin/AppRowIcon";
import type { MarketAction, MarketApp } from "./appMarketModel";
import { AppEnglishMark } from "./AppEnglishMark";
import { AppSampleMark } from "./AppSampleMark";
import css from "./AppMarket.module.css";
import rows from "./AppMarketRow.module.css";

/** What a press on an app's button asks for; the market does it (useAppMarketActions). */
export type MarketPress = (app: MarketApp, action: MarketAction) => void;

/** The app the page is on its way to, by its key: its button says so till it shows. */
export const MarketGoing = createContext("");

// The actions with nothing to do, drawn as a quiet word rather than a button.
const QUIET: readonly MarketAction[] = ["installed", "needsLeafen"];

/** The words on an app's button, or its quiet word. */
export function actionWords(app: MarketApp, t: (key: string, values?: Record<string, unknown>) => string) {
  switch (app.action) {
    case "install": return t("apps.browse.action.install");
    case "update": return t("apps.browse.action.update", { version: app.installedVersion });
    case "downgrade": return t("apps.browse.action.downgrade");
    case "open": return t("common:appPeople.open");
    case "installed": return t("apps.browse.action.installed");
    case "needsLeafen": return t("apps.browse.action.needsLeafen", { version: app.minLeafen });
    default: return "";
  }
}

/**
 * An app's one round button — 설치, 열기, an update — or, where there is
 * nothing to press, its quiet word ("설치됨"). A press doesn't open the
 * app's page under it.
 */
export function MarketActionButton({ app, onPress, wide = false }: { app: MarketApp; onPress: MarketPress; wide?: boolean }) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const going = useContext(MarketGoing) === app.key;
  const words = actionWords(app, t);
  if (!words) return null;
  if (QUIET.includes(app.action)) return <span className={css.quiet} data-market-action={app.action}>{words}</span>;
  return (
    <button type="button" className={`${wide ? css.wideAction : css.action} ${app.action === "open" ? css.openAction : ""}`}
      data-market-action={app.action} aria-busy={going || undefined} aria-label={wide ? undefined : `${words} — ${app.name}`}
      onClick={(event) => { event.stopPropagation(); onPress(app, app.action); }}>
      {words}
    </button>
  );
}

/** An app's own picture at a size of the market's (`css` class), or its first letter. */
export function MarketIcon({ app, className }: { app: MarketApp; className: string }) {
  return <AppRowIcon className={className} name={app.name} iconUrl={app.iconUrl} />;
}

/**
 * An app in a section or a list, as an app store lists one: its picture, its
 * name alone on the first line, read before anything else, and under it one
 * line — led by "샘플" for a sample (AppSampleMark) and "영어로 표시" for an
 * app drawn in English (AppEnglishMark), then its summary, or its maker's
 * words where it says none — and its round button at the end. An app this
 * server is too old for has no button: what it needs is a line of its own
 * under its words. Pressing the row opens the app's page in the market.
 */
export function MarketRow({ app, onOpen, onPress }: { app: MarketApp; onOpen(app: MarketApp): void; onPress: MarketPress }) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const tooOld = app.action === "needsLeafen";
  return (
    <li className={rows.row} data-market-key={app.key} data-market-app={app.id} data-market-catalog={app.catalogId || undefined}>
      <button type="button" className={rows.rowOpen} onClick={() => onOpen(app)}>
        <MarketIcon app={app} className={rows.rowIcon} />
        <span className={rows.rowText}>
          <span className={rows.rowName}>{app.name}</span>
          <span className={rows.rowLine}>
            {app.entry.example ? <AppSampleMark /> : null}
            <AppEnglishMark app={app} beforeLine />
            {app.summary || (app.maker.builtin || app.maker.developer ? makerWords(app, t) : "")}
          </span>
          {tooOld ? <span className={rows.rowNote} data-market-action={app.action}>{actionWords(app, t)}</span> : null}
        </span>
      </button>
      {tooOld ? null : <MarketActionButton app={app} onPress={onPress} />}
    </li>
  );
}

/** Who made an app, in one phrase on every screen: "리펜 제공" or "<developer> 제작". */
export function makerWords(app: MarketApp, t: (key: string, values?: Record<string, unknown>) => string) {
  return app.maker.builtin ? t("apps.trust.builtin") : t("apps.by", { developer: app.maker.developer });
}
