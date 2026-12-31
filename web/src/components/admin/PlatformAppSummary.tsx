import { useTranslation } from "react-i18next";
import type { ReactNode } from "react";
import type { PlatformAskedKind } from "./platformAsks.generated";
import type { PlatformAskedLine } from "./platformAskedApi";
import { askedSentences, HEADS, headOf } from "./PlatformAppAsks";
import { reachesAnyone } from "./PlatformAppSends";
import own from "./PlatformAppReview.module.css";
import styles from "./AdministratorApps.module.css";

/** How many lines a head says before the rest are in the details. */
const MOST = 3;

/** The lines of people with no account that one sentence says, who comes in being the administrator's to allow. */
const ALLOWED: readonly PlatformAskedKind[] = ["guests", "guestActions", "guestFiles", "guestMail", "guestReaches"];

/**
 * What an administrator reads first of what an app asks: a row for each of
 * what it reads in Leafen, what goes out of the server and who comes in with
 * no account, there also where the answer is nothing, then its files and what
 * else stands out; in each what reaches furthest first. What a box below
 * opens is counted here and told there. An update's says only what it asks anew. The details hold every line in full.
 */
export function PlatformAppSummary({ asks, update, guestsBelow, onDetails }: {
  asks: readonly PlatformAskedLine[];
  /** It is installed already, in this or another version. */
  update: boolean;
  /** The review has the box that lets people with no account in. */
  guestsBelow: boolean;
  /** Opens the details. */
  onDetails(): void;
}) {
  const { t } = useTranslation("serverConsole");
  const lines = update ? asks.flatMap((line) => {
    const items = line.items.filter((item) => item.change);
    return items.length || line.kind === "details" ? [{ ...line, items: items.length ? items : line.items }] : [];
  }) : asks;
  const rows = [...HEADS, ...(update ? ["" as const] : [])].flatMap((head) => {
    const of = lines.filter((line) => headOf(line) === head);
    const allowed = of.filter((line) => ALLOWED.includes(line.kind));
    // What only a box below opens is told there, one by one; of its links with other apps, the way out they are is.
    // Reading addresses of http has the box of reading the web, and is no way of its own; nor is what it writes where a place stands open.
    const boxed = of.filter((line) => line.kind !== "links" && !allowed.includes(line) && line.items.every((item) => item.stands === "boxed"));
    const ways = boxed.filter((line) => line.kind !== "webHttp" && line.kind !== "standsOpen");
    const said: ReactNode[] = [
      ...(ways.length ? [<span key="boxed" data-platform-app-review-ask={boxed.map((line) => line.kind).join(" ")}>
        {t(head !== "out" ? "apps.platform.askBoxedData" : ways.every(reachesAnyone) ? "apps.platform.askBoxedBelow" : "apps.platform.askBoxedOut", { count: ways.length })}</span>] : []),
      ...(allowed.length ? [<span key="allowed" data-platform-app-review-ask={allowed.map((line) => line.kind).join(" ")}>
        {t(guestsBelow ? "apps.platform.askGuestsBelow" : "apps.platform.askGuestsLater")}</span>] : []),
      ...of.filter((line) => !allowed.includes(line) && !boxed.includes(line)).flatMap((line) =>
        askedSentences(line, t, true).map((each, at) => <span key={`${line.kind}-${at}`} data-platform-app-review-ask={line.kind}>{each}</span>)),
    ];
    return said.length ? [{ head, said }] : [];
  });
  if (!rows.length) return <p className={styles.note} data-platform-app-review-nothing-new>{t("apps.platform.askNothingNew")}</p>;
  return (
    <>
      {update ? <div className={styles.permissionsTitle}>{t("apps.platform.askNew")}</div> : null}
      <dl className={own.summary} data-platform-app-review-summary>
        {rows.map(({ head, said }) => (
          <div key={head || "rest"} className={own.row} data-platform-app-review-head={head || "rest"}>
            <dt>{t(head ? `apps.platform.askHead.${head}` : "apps.platform.askHead.rest")}</dt>
            <dd>
              {said.slice(0, MOST)}
              {said.length > MOST ? (
                <button type="button" className={styles.inlineLink} onClick={onDetails}>{t("apps.platform.askMoreLines", { number: said.length - MOST })}</button>
              ) : null}
            </dd>
          </div>
        ))}
      </dl>
    </>
  );
}
