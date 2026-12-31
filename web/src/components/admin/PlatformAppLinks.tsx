import { useState } from "react";
import { useTranslation } from "react-i18next";
import { platformRefusalText } from "./platformRefusals";
import { setPlatformLink, type PlatformApp, type PlatformDoes, type PlatformLink, type PlatformReviewedLink } from "./platformAppsApi";
import type { PlatformAskedItem } from "./platformAskedApi";
import { asksAgainText } from "./platformAsksAgain";
import type { Session } from "@/types";
import styles from "./AdministratorApps.module.css";
import reviewStyles from "./AppPackageReviewDialog.module.css";
import own from "./PlatformAppRows.module.css";
import { ItemMarks } from "./PlatformAppChange";
import { listedNodes, Named, sentenceWith } from "./PlatformAppNamed";
import { listed } from "@/lib/sentenceGap";

type Translate = (key: string, values?: Record<string, unknown>) => string;

/** An action and what it does, in the reader's words: "Take from stock (changes)". */
export const actionText = (name: string, does: PlatformDoes | undefined, t: Translate) => does ? t(`apps.platform.links.does.${does}`, { name }) : name;

/** Links by the two apps they are between, in their order. */
function between<L extends PlatformLink>(links: readonly L[]): L[][] {
  const pairs = new Map<string, L[]>();
  for (const link of links) {
    const key = `${link.caller.id}>${link.callee.id}`;
    pairs.set(key, [...(pairs.get(key) ?? []), link]);
  }
  return [...pairs.values()];
}

/**
 * What an app does in other apps (`calls`), or they in it, as its install's
 * review says it: an app a line, with the actions installing it lets. An app
 * that isn't there is connected as it is installed; what was cut stays cut,
 * and what can't be undone has a box of its own (PlatformAppFinalBoxes). An
 * update marks what the app does anew, and says what another app used here and
 * can't any more.
 */
export function PlatformAppLinksReview({ appId, calls, links, items }: {
  /** The id of the app reviewed. */
  appId: string;
  calls: boolean;
  links: readonly PlatformReviewedLink[];
  /** Its line's items, each named as its link is ticked: what an update asks anew, or a box opens, is marked. */
  items: readonly PlatformAskedItem[];
}) {
  const { t } = useTranslation("serverConsole");
  const node = (link: PlatformReviewedLink, does = false) => {
    const item = items.find((each) => each.key === `${link.caller.id}~${link.callee.id}~${link.action}`);
    return (
      <>
        {sentenceWith((name) => (does ? actionText(name, link.does, t) : name), [<Named key="name">{link.name}</Named>])}
        {item ? <ItemMarks item={item} /> : null}
      </>
    );
  };
  const line = (key: string, which: readonly PlatformReviewedLink[], className = reviewStyles.agentText, ends = false) => which.length ? (
    <span className={className} data-platform-app-review-link-ends={ends || undefined}>{sentenceWith((names) => t(key, { names }), which.map((link) => node(link)))}</span>
  ) : null;
  const other = calls ? "callee" : "caller";
  return (
    <>
      {between(links.filter((link) => (link.caller.id === appId) === calls)).map((pair) => {
        const app = pair[0]![other];
        const missing = pair.some((link) => link.state === "missing"), works = pair.filter((link) => !link.asks && link.on && link.state !== "unopened");
        const ends = pair.filter((link) => link.ends), cut = pair.filter((link) => !link.asks && !link.on && !link.state);
        const unopened = pair.filter((link) => link.state === "unopened" && link.on && !link.ends);
        if (![...works, ...ends, ...cut, ...unopened].length && !missing) return null;
        return (
          <li key={app.id} data-platform-app-review-links={other}>
            {sentenceWith((name) => t(calls ? "apps.platform.links.calls" : "apps.platform.links.called", { name }), [<Named key="app">{app.name}</Named>])}
            {works.length ? <> {listedNodes(works.map((link) => node(link, true)))}</> : null}
            {missing ? <span className={reviewStyles.agentText}>{t("apps.platform.links.missing")}</span> : null}
            {line("apps.platform.links.unopened", unopened)}
            {line("apps.platform.links.cut", cut)}
            {line("apps.platform.links.ends", ends, `${reviewStyles.agentText} ${styles.runError}`, true)}
          </li>
        );
      })}
    </>
  );
}

/** The boxes of what can't be undone in another app, by this one or in it by another: off unless ticked. */
export function PlatformAppFinalBoxes({ appId, links, ticked, busy, onTick }: {
  appId: string;
  links: readonly PlatformReviewedLink[];
  ticked: ReadonlySet<string>;
  busy: boolean;
  onTick(name: string, on: boolean): void;
}) {
  const { t } = useTranslation("serverConsole");
  return links.filter((link) => link.asks && link.ticks).map((link) => {
    const calls = link.caller.id === appId;
    return (
      <label key={link.ticks} className={reviewStyles.guestLinks} data-platform-app-review-final={link.action}>
        <input type="checkbox" checked={ticked.has(link.ticks!)} disabled={busy} onChange={(event) => onTick(link.ticks!, event.target.checked)} />
        <span>
          <strong>
            {sentenceWith((name) => t(calls ? "apps.platform.links.calls" : "apps.platform.links.called", { name }), [<Named key="app">{link[calls ? "callee" : "caller"].name}</Named>])}
            {" "}<Named>{link.name}</Named>
          </strong>
          <span>{t("apps.platform.links.finalNote")}</span>
        </span>
      </label>
    );
  });
}

/**
 * An installed app's connections with other apps, in its details: each app
 * it works in, and each that works in it, with what for and why any of it
 * doesn't work, and a button that cuts it off at once or lets it again — with
 * how many people letting it asks again.
 */
export function PlatformAppLinks({ session, app, disabled, onChanged }: { session: Session; app: PlatformApp; disabled: boolean; onChanged(): void }) {
  const { t } = useTranslation("serverConsole");
  const [busy, setBusy] = useState("");
  const [failed, setFailed] = useState("");
  const change = async (caller: PlatformLink["caller"], to: string, on: boolean) => {
    setBusy(`${caller.id}>${to}`);
    setFailed("");
    try {
      await setPlatformLink(session, `app:${caller.slug ?? ""}`, to, on);
      onChanged();
    } catch (failure) {
      setFailed(platformRefusalText(failure, t, t("apps.changeFailed")));
    } finally {
      setBusy("");
    }
  };
  return (
    <>
      {between(app.links ?? []).map((pair) => {
        const { caller, callee } = pair[0]!, calls = caller.slug === app.slug, other = calls ? callee : caller;
        const on = pair.some((link) => link.on), key = `${caller.id}>${callee.id}`;
        const names = (which: PlatformLink[]) => listed(which.map((link) => actionText(link.name, link.does, t)));
        const works = pair.filter((link) => !link.state), off = pair.filter((link) => link.state);
        const why = off[0]?.state, asks = on || why === "missing" ? undefined : pair[0]!.asksAgain, again = asksAgainText("let", asks, t);
        return (
          <span key={key} className={own.link} data-platform-app-link={other.id} data-platform-app-link-calls={calls ? "true" : "false"}>
            <span>
              {t(calls ? "apps.platform.links.calls" : "apps.platform.links.called", { name: other.name })}
              {works.length ? ` ${names(works)}` : ""}
              {why ? <>{" "}<span className={styles.trashNote}>{t(`apps.platform.links.state.${why}`, { names: names(off) })}</span></> : null}
            </span>
            {why === "missing" ? null : (
              <button type="button" className={styles.inlineLink} disabled={disabled || busy !== ""} data-platform-app-link-switch={on ? "cut" : "let"}
                onClick={() => void change(caller, callee.id, !on)}>{t(on ? "apps.platform.links.cutOff" : "apps.platform.links.let")}</button>
            )}
            {again ? <span className={own.linkSays} data-platform-asks-again={asks}>{again}</span> : null}
          </span>
        );
      })}
      {failed ? <span className={styles.runError} role="alert">{failed}</span> : null}
    </>
  );
}
