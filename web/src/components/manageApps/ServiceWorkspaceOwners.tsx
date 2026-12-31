import { useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { AdministratorServiceHeir, AdministratorServiceHeirList, AdministratorServiceWorkspace } from "@/administratorWire.generated";
import styles from "@/components/admin/AdministratorApps.module.css";
import listStyles from "@/components/admin/AppGrantPeopleDialog.module.css";
import { LinePieces } from "@/components/LinePieces";
import { ReadFailed } from "@/components/ReadFailed";
import { giveFocusBack } from "@/lib/focusGiveBack";
import { activeDateLocale } from "@/lib/i18n";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { noted } from "@/lib/sentenceGap";
import { userErrorText } from "@/lib/settingsErrors";
import { appReadsFromRight, ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";

/** Words set apart in a line laid from the left; one laid from the right sets each of its pieces apart itself (LinePieces). */
const apart = (words: string | undefined) => words && !appReadsFromRight() ? <bdi>{words}</bdi> : words;
const ROLES = { owner: "services.owners.role.owner", admin: "services.owners.role.admin", member: "services.owners.role.member" } as const;

/**
 * Who owns a service's workspaces, for the server's owner: each with its
 * primary owner and whether they can still log in, and a way to make another
 * of its active full members it, for one nobody in there can hand on. The
 * person shows again that it is them in the window every service shares
 * (shared-web/src/reauthWindow.ts), which says what the new primary owner
 * may do. They themselves are offered only where nobody else is, as the
 * server decides it (internal/app/administrator_service_workspaces.go).
 */
export function ServiceWorkspaceOwners({ session, service, onHandedOn, onClose }: {
  session: Session;
  service: { id: string; name: string };
  /** Says one was handed on, in words. */
  onHandedOn(said: string): void;
  onClose(): void;
}) {
  const { t, i18n } = useTranslation(["serverConsole", "common"]);
  const titleId = useId();
  const overlay = useRef<HTMLDivElement>(null);
  const dialog = useRef<HTMLElement>(null);
  const press = useRef<HTMLButtonElement>(null);
  const [workspaces, setWorkspaces] = useState<AdministratorServiceWorkspace[] | null>(null);
  const [chosen, setChosen] = useState<AdministratorServiceWorkspace | null>(null);
  const [heirs, setHeirs] = useState<AdministratorServiceHeirList | null>(null);
  const [query, setQuery] = useState("");
  const [to, setTo] = useState<AdministratorServiceHeir | null>(null);
  const [readFailed, setReadFailed] = useState("");
  const [readTurn, setReadTurn] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: dialog, modalOwned: () => [overlay.current], onEscape: () => { if (!busy) onClose(); } });

  const chosenId = chosen?.id;
  useEffect(() => {
    const controller = new AbortController();
    const failed = (cause: unknown) => { if (!controller.signal.aborted) setReadFailed(userErrorText(cause, t("services.owners.readFailed"))); };
    const timer = window.setTimeout(() => {
      if (!chosenId) {
        void api.administratorServiceWorkspaces(session, service.id, controller.signal).then((list) => { if (!controller.signal.aborted) setWorkspaces(list.items); }, failed);
      } else {
        void api.administratorServiceHeirs(session, service.id, chosenId, query.trim(), controller.signal).then((list) => { if (!controller.signal.aborted) setHeirs(list); }, failed);
      }
    }, query ? 200 : 0);
    return () => { controller.abort(); window.clearTimeout(timer); };
  }, [chosenId, query, readTurn, service.id, session, t]);

  const show = (workspace: AdministratorServiceWorkspace | null) => {
    setChosen(workspace);
    setHeirs(null);
    setTo(null);
    setQuery("");
    setError("");
    setReadFailed("");
  };

  async function handOn(workspace: AdministratorServiceWorkspace, heir: AdministratorServiceHeir, self: boolean) {
    setBusy(true);
    setError("");
    // Asked, and said done, of the very one the list told apart.
    const apart = [heir.fullName, heir.joinedAt && joinedAt(heir.joinedAt), heir.apart].filter(Boolean).join(" · ");
    const name = apart ? noted(heir.name, apart) : heir.name;
    try {
      const { askReauth } = await import("../../../../shared-web/src/reauthWindow");
      const proof = await askReauth({ action: `server.workspace-owner:${service.id}:${workspace.id}:${heir.id}`, danger: true, language: i18n.language,
        title: t(self ? "services.owners.askSelf" : "services.owners.ask", { name, workspace: workspace.name }),
        words: t(self ? "services.owners.askSelfWords" : "services.owners.askWords"), confirm: t("services.owners.action") });
      if (proof === null) return;
      const list = await api.handOnServiceWorkspace(session, service.id, workspace.id, heir.id, proof);
      onHandedOn(t("services.owners.done", { name, workspace: workspace.name }));
      show(null);
      setWorkspaces(list.items);
    } catch (cause) {
      setError(userErrorText(cause, t("services.owners.failed")));
      setReadTurn((turn) => turn + 1);
    } finally {
      setBusy(false);
      // Locked as the person was asked, the button lost the focus: left or refused, it has it back.
      giveFocusBack({ to: () => press.current, keepScroll: true, when: () => document.activeElement === document.body });
    }
  }

  const ownerOf = (one: AdministratorServiceWorkspace) => (one.owner
    ? t(one.ownerActs ? "services.owners.now" : "services.owners.away", { name: one.owner }) : t("services.owners.nobody"));
  const joinedAt = (at: string) => t("services.owners.joined", { date: new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "medium" }).format(new Date(at)) });
  const found = heirs?.items ?? [];
  return createPortal(
    <div ref={overlay} className={styles.overlay} style={{ zIndex }} data-service-owners={service.id}>
      <Backdrop className={styles.backdrop} disabled={busy} onClick={onClose} />
      <section ref={dialog} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId} aria-busy={busy || undefined}>
        <h2 id={titleId} className={styles.dialogTitle}>
          {chosen ? t("services.owners.to", { workspace: chosen.name }) : t("services.owners.title", { service: service.name })}</h2>
        <p className={styles.note}>{chosen ? t("services.owners.toLead") : t("services.owners.lead", { service: service.name })}</p>
        {chosen ? (
          <>
            <p className={styles.note}>{ownerOf(chosen)}</p>
            {heirs?.alone ? <p className={styles.note} data-service-owner-alone="">{t("services.owners.alone")}</p> : null}
            <input type="search" className={listStyles.search} value={query} placeholder={t("services.owners.search")} aria-label={t("services.owners.search")}
              onChange={(event) => setQuery(event.target.value)} />
            <ul className={listStyles.list}>
              {found.map((heir) => (
                <li key={heir.id}>
                  <label className={listStyles.person} data-service-heir={heir.id}>
                    <input type="radio" name={titleId} checked={to?.id === heir.id} disabled={busy} onChange={() => setTo(heir)} />
                    <span className={listStyles.name} {...ownWords()}>{heir.name}</span>
                    {/* Those who go by one name are told apart by their name in full and the day they came, and when those are one too by their account. */}
                    <span className={listStyles.email}><LinePieces pieces={[
                      t(ROLES[heir.role as keyof typeof ROLES] ?? ROLES.member), apart(heir.fullName), heir.joinedAt ? joinedAt(heir.joinedAt) : "", apart(heir.apart),
                    ]} /></span>
                  </label>
                </li>
              ))}
            </ul>
            {heirs && !found.length ? <p className={styles.note}>{t(query.trim() ? "services.owners.notFound" : "services.owners.noHeirs")}</p> : null}
            {heirs?.more ? <p className={styles.note}>{t("services.owners.more")}</p> : null}
          </>
        ) : (
          <ul className={listStyles.list}>
            {(workspaces ?? []).map((one) => (
              <li key={one.id} className={listStyles.person} data-service-workspace={one.id}>
                <span className={listStyles.name} {...ownWords()}>{one.name}</span>
                <span className={listStyles.email}>{ownerOf(one)}</span>
                <span className={listStyles.count} />
                <button type="button" className={styles.cancel} onClick={() => show(one)}>{t("services.owners.choose")}</button>
              </li>
            ))}
          </ul>
        )}
        {!chosen && workspaces && !workspaces.length ? <p className={styles.note}>{t("services.owners.none")}</p> : null}
        {readFailed ? <ReadFailed message={readFailed} onRetry={() => { setReadFailed(""); setReadTurn((turn) => turn + 1); }} /> : null}
        {error ? <div className={styles.error} role="alert">{error}</div> : null}
        <div className={styles.dialogActions}>
          {chosen ? <button type="button" className={styles.cancel} disabled={busy} onClick={() => show(null)}>{t("services.owners.back")}</button> : null}
          <button type="button" className={styles.cancel} disabled={busy} onClick={onClose}>{t(chosen ? "common:actions.cancel" : "common:actions.close")}</button>
          {chosen ? (
            <button ref={press} type="button" className={styles.primary} disabled={busy || !to} data-service-hand-on=""
              onClick={() => { if (to) void handOn(chosen, to, heirs?.alone === true); }}>{t("services.owners.action")}</button>
          ) : null}
        </div>
      </section>
    </div>,
    document.body,
  );
}
