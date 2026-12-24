import { Trans, useTranslation } from "react-i18next";
import { WorkspaceIconGlyph, workspaceIconKind } from "@/components/page/PageIcon";
import { nativeWorkspaceFileIdFromLocator } from "@/lib/workspaceFileTransport";
import { routeInfoFromPath } from "@/lib/router";
import type { PageWorkspace } from "./usePageLoginWall";
import styles from "./PageLoginWall.module.css";
import { nameInitial } from "@/lib/nameInitial";
import { nextNamedAt, servicePathOf } from "./commonSignIn";
import { joinSentences } from "@/lib/sentenceGap";

/** The wall's screen and card, for the sign-in screen to take on at a page's address. */
export const pageWallStyles = { screen: styles.screen, card: styles.card };

/*
 * The sign-in screen at the address of a page someone isn't signed in for:
 * a faint
 * page behind, and over it a card headed by the workspace's icon, a heading
 * that the reader is nearly there and a line asking them to sign in to see the
 * page in that workspace, then the server's own ways in (AuthGateScreen).
 */

/** The faint page behind the card: a sidebar's rows and a page's lines, nothing of the page itself. */
export function PageWallBackdrop() {
  return (
    <div className={styles.backdrop} aria-hidden="true" data-page-wall-backdrop>
      <div className={styles.backdropSidebar}>
        {[70, 40, 40, 40, 55, 0, 30, 60, 50, 65, 50, 45, 60].map((width, index) => (
          width ? <span key={index} className={styles.bar} style={{ width: `${width}%` }} /> : <span key={index} />
        ))}
      </div>
      <div className={styles.backdropPage}>
        <span className={styles.bar} style={{ width: 120 }} />
        <div className={styles.backdropLines}>
          {[100, 100, 90, 100, 95, 100, 90, 100, 100].map((width, index) => (
            <span key={index} className={styles.bar} style={{ width: `${width}%` }} />
          ))}
        </div>
      </div>
    </div>
  );
}

/** The card's head: the workspace's icon, or its name's first letter, and what to do. */
export function PageWallHead({ workspace, line }: {
  workspace: PageWorkspace;
  /** What the second line says: the page's workspace, or another step's own words; none for a step with its own title. */
  line: "workspace" | string | null;
}) {
  // A picture uploaded as its icon is one only its people read (the server's page_login_wall.go).
  const icon = workspace.icon && !nativeWorkspaceFileIdFromLocator(workspace.icon) ? workspace.icon : "";
  return (
    <div className={styles.head} data-page-wall-head>
      <span className={styles.icon} aria-hidden="true" data-workspace-icon={workspaceIconKind(icon)}>
        {icon ? <WorkspaceIconGlyph icon={icon} size={36} fallback={nameInitial(workspace.name, { asWritten: true })} /> : nameInitial(workspace.name, { asWritten: true })}
      </span>
      <h1 className={styles.title}>
        <Trans i18nKey="authGate:pageWallTitle" />
        {/* A space too, so the heading reads as two sentences when read aloud. */}
        {line === null ? null : <>{" "}<br /></>}
        {line === "workspace" ? <Trans i18nKey="authGate:pageWall" values={{ workspace: workspace.name }} components={{ name: <strong /> }} /> : line}
      </h1>
    </div>
  );
}

/**
 * A line, Leafen's own, for whoever was sent a page's address rather than
 * its web link: a page shared on the web opens signed out only by the link
 * its share window copies, which can be made again to cut off those who
 * have it, so its address asks to sign in as any page's does; and a guest
 * invite link lets in only with its code after "#", which a chat app pasting
 * it may cut off, leaving the page's address. The words are the same at
 * every page's address, shared on the web or by such a link or not, so the
 * wall tells no one which pages are. Not at a form's link, nor on a step of
 * its own (a reset, an invitation).
 */
export function PageWallShareHint({ step }: { step: string }) {
  const { t } = useTranslation("authGate");
  if (routeInfoFromPath(window.location.pathname).kind !== "page") return null;
  if (step !== "signin" && step !== "email" && step !== "signup") return null;
  return <p className={styles.shareHint} data-page-wall-share-hint>{joinSentences([t("pageWallShareHint"), t("pageWallInviteHint")])}</p>;
}

/**
 * Said over the ways in where the sign-in screen was opened for an installed
 * app's address: what is wanted, and what someone with no account does. A
 * person who plays a game sends its address from the address bar, which lets
 * no one in without an account; an invite link, made in the app, does. The
 * words are the same at every address under /a/, whether an app is there or
 * not and whether it makes such links or not, so the screen tells no one
 * which apps a server has.
 */
export function AppWallNotice({ step }: { step: string }) {
  const { t } = useTranslation("authGate");
  if (step !== "signin" && step !== "email" && step !== "signup") return null;
  if (servicePathOf(nextNamedAt(window.location.pathname, window.location.search) ?? "") !== "/a/") return null;
  return (
    <div className={styles.appNotice} role="note" data-app-wall-notice>
      <strong>{t("appWallTitle")}</strong>
      <p>{t("appWallInvite")}</p>
    </div>
  );
}
