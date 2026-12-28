import { useTranslation } from "react-i18next";
import { LocalAddressHint } from "@/components/product/LocalAddressHint";
import { openServerAdmin } from "@/components/serverAdmin/serverAdminModel";
import { sentenceGap } from "@/lib/sentenceGap";
import type { Session } from "@/types";
import { askedSentences } from "./PlatformAppAsks";
import { Named, sentenceWith } from "./PlatformAppNamed";
import type { PlatformDriveFor, PlatformUnready } from "./platformAskedApi";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppReview.module.css";

/**
 * What an administrator is to do beside installing an app, at the end of its
 * review: what they give it once it is in — addresses, accounts, secrets, by
 * name —, and what of it wouldn't work on this server yet, each with the way
 * to what makes it work. People outside can't open its links
 * while the server has only a local address, no mail goes while it has no mail
 * settings, nothing goes out while every app's ways out are shut, and a part
 * this Leafen doesn't do stays off. None of it keeps the app from being
 * installed. And the drive, off till now, comes on with an app that uses it.
 */
export function PlatformAppUnready({ session, drive, unready, toGive, takesGuests, onLeave }: {
  session: Session;
  /** What installing it does to the drive it uses, where that is off: comes on with it, or stays off by the server's settings. */
  drive?: PlatformDriveFor;
  unready: readonly PlatformUnready[];
  toGive: readonly string[];
  takesGuests: boolean;
  /** The review closes as a setting opens. */
  onLeave(): void;
}) {
  const { t } = useTranslation(["serverConsole", "desktopLanding"]);
  const mail = unready.some((part) => part.door === "network.mail" && part.why === "not_set");
  // Every way out shut by the server's one switch is said once; the line of what a screen loads itself says of its own.
  const shut = unready.filter((part) => part.why === "not_approved");
  // Of what the server isn't set up for, mail and files say what to turn on.
  const files = drive !== "setOff" && unready.some((part) => part.door === "files" && part.why === "not_set");
  // The camera and the microphone no app's screen has, on any server: what is taken with them is uploaded.
  const taken = unready.some((part) => part.why === "by_upload");
  const others = unready.filter((part) => part.why !== "not_approved" && part.why !== "by_upload" && !((part.door === "network.mail" || part.door === "files") && part.why === "not_set"));
  const said = t("apps.platform.unreadyMail");
  return (
    <>
      {toGive.length ? (
        <p className={styles.note} data-platform-app-review-to-give>{sentenceWith((names) => t("apps.platform.toGive", { names }), toGive.map((name) => <Named key={name}>{name}</Named>))}</p>
      ) : null}
      {takesGuests ? <LocalAddressHint session={session} purpose="app" onLeave={onLeave} /> : null}
      {mail ? (
        <p className={styles.nameWarning} role="note" data-platform-app-review-no-mail>
          {said}{sentenceGap(said)}
          <button type="button" className={styles.inlineLink} onClick={() => { onLeave(); openServerAdmin({ section: "server-email" }); }}>{t("apps.platform.unreadyMailOpen")}</button>
        </p>
      ) : null}
      {drive === "turnsOn" ? <p className={styles.note} data-platform-app-review-drive-on>{t("desktopLanding:start.on.withDrive")}</p> : null}
      {drive === "setOff" ? <p className={styles.nameWarning} role="note" data-platform-app-review-drive-set-off>{t("apps.platform.driveSetOff")}</p> : null}
      {files ? <p className={styles.nameWarning} role="note" data-platform-app-review-no-drive>{t("apps.platform.unreadyFiles")}</p> : null}
      {shut.some((part) => part.door !== "network.direct") ? <p className={styles.nameWarning} role="note" data-platform-app-review-outside-shut>{t("apps.platform.unreadyShut")}</p> : null}
      {taken ? <p className={styles.nameWarning} role="note" data-platform-app-review-by-upload>{t("apps.platform.unreadyByUpload")}</p> : null}
      {others.length ? (
        <div className={own.group} role="note" data-platform-app-review-unready>
          <p className={styles.nameWarning}>{t("apps.platform.unready")}</p>
          <ul className={styles.permissions}>
            {others.flatMap((part) => part.lines.flatMap((line) => askedSentences(line, t).map((each, at) => <li key={`${part.door}-${line.kind}-${at}`}>{each}</li>)))}
          </ul>
        </div>
      ) : null}
    </>
  );
}
