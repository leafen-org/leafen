"use client";
import { workspaceMembershipBounds } from "@/workspaceMembershipWire.generated";
import { useAttemptNotice } from "@/lib/useNoticeFor";

import { type FormEvent, useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { LeafenApiError } from "@/apiTransport";
import { JoinableWorkspaceList, workspaceJoinRefusal } from "@/components/JoinableWorkspaceList";
import { ReadFailed } from "@/components/ReadFailed";
import { i18next } from "@/i18n";
import { newId } from "@/lib/ids";
import { productErrorMessage } from "@/lib/productErrorPresentation";
import type { Workspace } from "@/lib/types";
import type { WorkspaceOffer } from "@/lib/workspaceAllowedEmailDomains";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { useClosedForLink } from "@/lib/productWindows";
import { X } from "./icons";
import styles from "./WorkspaceCreateDialog.module.css";

export type WorkspaceCreateChoice = "blank" | "notion" | "leafen" | "move";

// An organization that verified the creator's email domain may keep new
// workspaces to its owners and admins (Identity → 도메인 관리).
const creationRefused = (error: unknown) => error instanceof LeafenApiError && error.code === "LEAFEN_WORKSPACE_CREATION_RESTRICTED";

export function workspaceCreateErrorMessage(error: unknown): string {
  if (creationRefused(error)) return i18next.t("workspaceCreateDialog:restricted");
  return productErrorMessage(error, "workspace.create");
}

/**
 * Makes a workspace, or joins one open to the person's email domain. Whoever may not make one — their organization keeps
 * that to its owners and admins — finds only those to join, and with none is told whom to ask, before anything is typed
 * (2026-12-28: "워크스페이스 참여" opened a window to make one, which refused as its name was sent). Asked for to join
 * (`joinFirst`), the first to join takes the keys and making one comes after.
 */
export function WorkspaceCreateDialog({
  initialChoice = "blank",
  joinFirst = false,
  knownOffer = null,
  onClose,
  onCreate,
  loadOffer,
  onJoin,
}: {
  /** What it starts from as it opens: the import screen asks for a Leafen file's. */
  initialChoice?: WorkspaceCreateChoice;
  onClose: () => void;
  /**
   * Creates the workspace (choice !== "blank" skips the starter pages) and
   * resolves with the created workspace; the caller owns navigation and the
   * follow-up import dialog.
   */
  onCreate: (input: {
    workspaceId: string;
    name: string;
    choice: WorkspaceCreateChoice;
  }) => Promise<Workspace>;
  /** Asked for to join one, not to make one. */
  joinFirst?: boolean;
  /** What was read of it already, shown until it is read again. */
  knownOffer?: WorkspaceOffer | null;
  /** Whether the person may make one, and those open to their email domain. */
  loadOffer: (signal: AbortSignal) => Promise<WorkspaceOffer>;
  /** Joins one, after which the caller opens it and closes the dialog. */
  onJoin: (workspaceId: string) => Promise<void>;
}) {
  const { t } = useTranslation(["workspaceCreateDialog", "sidebar", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const nameRef = useRef<HTMLInputElement>(null);
  const firstJoinRef = useRef<HTMLButtonElement>(null);
  const createIdentityRef = useRef<{ intent: string; workspaceId: string } | null>(null);
  const [name, setName] = useState("");
  const [choice, setChoice] = useState<WorkspaceCreateChoice>(initialChoice);
  const [busy, setBusy] = useState(false);
  // Making or joining moves the app's address itself: a link meanwhile leaves
  // the window to its own flow, which closes it once done.
  const working = useRef(false);
  const work = (on: boolean) => { working.current = on; setBusy(on); };
  const [error, setError] = useAttemptNotice<string>(name, choice);
  const [offer, setOffer] = useState<WorkspaceOffer | null>(knownOffer);
  const [joining, setJoining] = useState<string | null>(null);
  const [refusedCreation, setRefusedCreation] = useState(false);

  const [offerFailed, setOfferFailed] = useState(false);
  const [offerAttempt, setOfferAttempt] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setOfferFailed(false);
    loadOffer(controller.signal)
      .then((read) => { if (!controller.signal.aborted) setOffer(read); })
      // Unread, the workspaces this person could join instead say so.
      .catch(() => { if (!controller.signal.aborted) setOfferFailed(true); });
    return () => controller.abort();
  }, [loadOffer, offerAttempt]);
  const joinable = offer?.workspaces ?? [];
  const mayCreate = !offer?.creationRestricted;
  const joinLeads = joinable.length > 0 && (joinFirst || !mayCreate);

  async function join(workspaceId: string) {
    if (busy) return;
    work(true);
    setJoining(workspaceId);
    setError(null);
    try {
      await onJoin(workspaceId);
    } catch (err) {
      const refusal = await workspaceJoinRefusal(err, workspaceId, () => loadOffer(new AbortController().signal));
      if (refusal.offer) setOffer(refusal.offer);
      setError(refusal.said, { stands: refusal.stands });
      work(false);
      setJoining(null);
    }
  }

  // A link going to a place here closes it as Escape does (closeWindowsForLink), unless it is making or joining.
  useClosedForLink(() => { if (!working.current) onClose(); });

  // A modal layer: the page stays still, Escape closes it while nothing
  // opened over it takes the key, and the focus goes back to its opener.
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onClose(); },
  });

  // The name takes the keys as soon as the window shows, and again after the
  // layer settles in case it moved the focus — on a pointer's screen: on a
  // touch screen it waits for a tap, the keyboard down (fieldFocusOnOpen).
  // Where joining comes first, the first to join does.
  useLayoutEffect(() => {
    if (!fieldFocusOnOpen()) return;
    const focus = () => (joinLeads ? firstJoinRef : nameRef).current?.focus();
    focus();
    const frame = window.requestAnimationFrame(focus);
    return () => window.cancelAnimationFrame(frame);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only as it opens: what is read later moves no keys to a button
  }, []);
  // Told only once it is open that this person makes none, the name goes with what was typed in it: the window itself
  // takes the keys, so an Enter meant to make one doesn't join what stands there now.
  const couldCreate = useRef(mayCreate);
  useLayoutEffect(() => {
    if (couldCreate.current && !mayCreate) dialogRef.current?.focus({ preventScroll: true });
    couldCreate.current = mayCreate;
  }, [mayCreate]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || !mayCreate) return;
    work(true);
    setError(null);
    const normalizedName = name.trim();
    const intent = JSON.stringify([normalizedName, choice]);
    if (createIdentityRef.current?.intent !== intent) {
      createIdentityRef.current = { intent, workspaceId: newId() };
    }
    try {
      await onCreate({
        workspaceId: createIdentityRef.current.workspaceId,
        name: normalizedName,
        choice,
      });
    } catch (err) {
      work(false);
      if (creationRefused(err)) {
        // Kept to the owners and admins meanwhile: the window says so, and shows what is left to do.
        setRefusedCreation(true);
        setOffer({ creationRestricted: true, workspaces: joinable });
        setOfferAttempt((current) => current + 1);
      } else setError(workspaceCreateErrorMessage(err));
    }
  }

  const options: Array<{ key: WorkspaceCreateChoice; title: string; body: string }> = [
    {
      key: "blank",
      title: t("workspaceCreateDialog:options.blank.title"),
      body: t("workspaceCreateDialog:options.blank.body"),
    },
    {
      key: "notion",
      title: t("workspaceCreateDialog:options.notion.title"),
      body: t("workspaceCreateDialog:options.notion.body"),
    },
    {
      key: "leafen",
      title: t("workspaceCreateDialog:options.leafen.title"),
      body: t("workspaceCreateDialog:options.leafen.body"),
    },
    {
      key: "move",
      title: t("workspaceCreateDialog:options.move.title"),
      body: t("workspaceCreateDialog:options.move.body"),
    },
  ];

  const dialog = (
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }}>
      <Backdrop
        className={styles.backdrop}
        onClick={() => {
          if (!busy) onClose();
        }}
        disabled={busy}
      />
      <section
        ref={dialogRef}
        className={styles.dialog}
        role="dialog"
        tabIndex={-1}
        aria-modal="true"
        aria-labelledby={titleId}
        aria-busy={busy || undefined}
      >
        <header className={styles.header}>
          <h2 id={titleId}>{t(!joinLeads ? "workspaceCreateDialog:title" : mayCreate ? "sidebar:profiles.createOrJoinWorkspace" : "workspaceCreateDialog:join.windowTitle")}</h2>
          <button
            type="button"
            className={styles.close}
            onClick={onClose}
            disabled={busy}
            aria-label={t("common:actions.close")}
          >
            <X size="regular" aria-hidden="true" />
          </button>
        </header>
        <form className={styles.body} onSubmit={submit}>
          {joinable.length ? (
            <>
              <span className={styles.label}>{t("workspaceCreateDialog:join.title")}</span>
              <JoinableWorkspaceList workspaces={joinable} joining={joining} disabled={busy} leads={joinLeads} firstRef={firstJoinRef}
                onJoin={(workspaceId) => void join(workspaceId)} />
            </>
          ) : offerFailed ? (
            <ReadFailed message={t("workspaceCreateDialog:join.loadFailed")} onRetry={() => setOfferAttempt((current) => current + 1)} />
          ) : null}
          {mayCreate ? <>
          <label className={styles.label} htmlFor="workspace-create-name">
            {t("workspaceCreateDialog:name.label")}
          </label>
          <input
            id="workspace-create-name"
            ref={nameRef}
            className={styles.nameInput}
            value={name}
            placeholder={t("workspaceCreateDialog:name.placeholder")}
            maxLength={workspaceMembershipBounds.creationNameRunes}
            disabled={busy}
            onChange={(event) => setName(event.target.value)}
          />
          <span className={styles.label}>{t("workspaceCreateDialog:startLabel")}</span>
          <div
            className={styles.options}
            role="radiogroup"
            aria-label={t("workspaceCreateDialog:startLabel")}
          >
            {options.map((option) => (
              <button
                key={option.key}
                type="button"
                className={styles.option}
                role="radio"
                aria-checked={choice === option.key}
                data-active={choice === option.key ? "true" : undefined}
                disabled={busy}
                onClick={() => setChoice(option.key)}
              >
                <span className={styles.optionTitle}>{option.title}</span>
                <span className={styles.optionBody}>{option.body}</span>
              </button>
            ))}
          </div>
          </> : <p className={styles.message} role={refusedCreation ? "alert" : undefined} data-workspace-creation-kept>{t(joinable.length ? "workspaceCreateDialog:join.creationKept" : "workspaceCreateDialog:restricted")}</p>}
          {error ? (
            <p className={styles.error} role="alert">
              {error}
            </p>
          ) : null}
          <div className={styles.actions}>
            <button type="button" className={styles.cancel} onClick={onClose} disabled={busy}>
              {t(mayCreate || joinable.length ? "common:actions.cancel" : "common:actions.close")}
            </button>
            {mayCreate ? <button type="submit" className={joinLeads ? styles.secondary : styles.primary} disabled={busy}>
              {busy && !joining ? t("workspaceCreateDialog:creating") : t("workspaceCreateDialog:create")}
            </button> : null}
          </div>
        </form>
      </section>
    </div>
  );

  return typeof document === "undefined" ? dialog : createPortal(dialog, document.body);
}
