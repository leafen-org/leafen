import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { accessRequestErrorCodes, type PageGuestLink } from "@/accessRequestWire.generated";
import { ReadFailed } from "@/components/ReadFailed";
import { GuestInviteLinkRow } from "@/components/page/GuestInviteLinkRow";
import { errorField } from "@/lib/errorField";
import { readWorkspaceGuestLinks, turnOffGuestLink, useGuestLinksRevision } from "@/lib/guestInviteLinks";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session, Workspace } from "@/types";
import styles from "./WorkspaceGuestLinks.module.css";

const FIRST = 5;

/**
 * The guest invite links still usable, over the workspace's guests (Leafen's
 * own, as the links are): every one for its owner, their own for anyone else
 * — those the reader may turn off, and turned off here one by one, where each
 * page's share window had to be opened in turn. The first five show, the rest
 * at a press; with none it draws nothing.
 */
export function WorkspaceGuestLinks({ session, workspace }: { session: Session; workspace: Workspace }) {
  const { t } = useTranslation(["workspaceSettingsDialog", "topBar"]);
  const [links, setLinks] = useState<PageGuestLink[]>([]);
  const [whole, setWhole] = useState(false);
  const [readFailed, setReadFailed] = useState("");
  const [turn, setTurn] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const revision = useGuestLinksRevision();
  useEffect(() => {
    const controller = new AbortController();
    readWorkspaceGuestLinks(session, workspace.id, controller.signal).then((read) => {
      if (!controller.signal.aborted) { setLinks(read); setReadFailed(""); }
    }, (failure) => {
      if (!controller.signal.aborted) setReadFailed(settingsErrorMessage(failure, t("guestLinksLoadFailed")));
    });
    return () => controller.abort();
  }, [session, workspace.id, turn, revision, t]);
  async function turnOff(link: PageGuestLink) {
    setBusy(true);
    setError("");
    try {
      await turnOffGuestLink(session, link.id);
    } catch (failure) {
      const gone = errorField(failure, "code") === accessRequestErrorCodes.guestLinkNotFound;
      setError(gone ? t("topBar:guestLinkGone") : settingsErrorMessage(failure, t("topBar:guestLinkOffFailed")));
      if (gone) setTurn((value) => value + 1);
    } finally {
      setBusy(false);
    }
  }
  if (readFailed) return <ReadFailed message={readFailed} onRetry={() => setTurn((value) => value + 1)} />;
  if (links.length === 0) return error ? <p className={styles.error} role="alert">{error}</p> : null;
  const shown = whole ? links : links.slice(0, FIRST);
  return <section className={styles.links} aria-label={t("guestLinksOn")} data-workspace-guest-links={links.length}>
    <strong className={styles.title}>{t("guestLinksOn")}<span className={styles.count}>{links.length}</span></strong>
    <p className={styles.note}>{t("topBar:guestLinkTurnOffStays")}</p>
    {error ? <p className={styles.error} role="alert">{error}</p> : null}
    {shown.map((link) => <GuestInviteLinkRow key={link.id} link={link} maker disabled={busy} onTurnOff={(off) => void turnOff(off)} />)}
    {shown.length < links.length ? <button type="button" className={styles.more} data-workspace-guest-links-more
      onClick={() => setWhole(true)}>{t("guestLinksMore", { count: links.length - shown.length })}</button> : null}
  </section>;
}
