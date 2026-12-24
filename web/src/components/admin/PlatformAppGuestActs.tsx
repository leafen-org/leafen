import { useTranslation } from "react-i18next";
import { formatFileSize } from "@/components/database/files";
import { listed as inList } from "@/lib/sentenceGap";
import { guestAlsoText } from "./guestAlsoText";
import type { PlatformApp } from "./platformAppsApi";
import own from "./PlatformAppRows.module.css";

/**
 * What people with no account may do in an app, under the choice that lets
 * them in, as it stands: what anyone with its address may, and what only who
 * came by a link may; what those with a link may; or, while they are kept
 * out, what letting them in lets them; how much they may put in its files; and
 * what else comes of what they do. With no one to ask given, it says so: such a person's page names whom
 * the administrator says to ask, and is without one.
 */
export function PlatformAppGuestActs({ app, contact }: { app: PlatformApp; contact: string }) {
  const { t } = useTranslation("serverConsole");
  const acts = app.guestActs ?? [], files = app.guestFiles;
  const also = guestAlsoText(app.guestAlso ?? [], t);
  if (!acts.length && !files && !also) return null;
  const size = (megabytes: number) => formatFileSize(megabytes * 1024 * 1024);
  const named = (which: typeof acts) => inList(which.map((each) => each.name));
  const lines: [string, string][] = app.addressOn
    ? [["guestActsAddress", named(acts.filter((each) => each.address))], ["guestActsLink", named(acts.filter((each) => !each.address))]]
    : [[app.guestsOn ? "guestActsLinked" : "guestActsOff", named(acts)]];
  return (
    <>
      {lines.map(([line, names]) => names ? <span key={line} className={own.pages} data-platform-app-guest-acts={line}>{t(`apps.platform.${line}`, { names })}</span> : null)}
      {files ? (
        <span className={own.pages} data-platform-app-guest-files={app.guestsOn ? "on" : "off"}>
          {t(app.guestsOn ? "apps.platform.guestFiles" : "apps.platform.guestFilesOff", { size: size(files.each), total: size(files.all) })}
        </span>
      ) : null}
      {also ? <span className={own.pages} data-platform-app-guest-also>{also}</span> : null}
      {app.guestsOn && !contact ? <span className={own.pages} data-platform-app-guest-contact>{t("apps.platform.guestNoContact")}</span> : null}
    </>
  );
}
