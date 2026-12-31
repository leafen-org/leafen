import { useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { AppGrant, AppGroup, AppTenancy, AppTenancyPerson } from "@/appPlatformWire.generated";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { listTenancyGroups, listTenancyPeople } from "./administratorAppsApi";
import styles from "./AdministratorApps.module.css";
import pickerStyles from "./AppGrantPeopleDialog.module.css";
import { ReadFailed } from "../ReadFailed";
import { ownWords } from "@/lib/textDirection";
import { pushRoute } from "@/lib/router";

/**
 * Who may use an app in one organization instead of everyone: its groups,
 * whose people now may (SCIM's groups follow their directory), and its
 * people one by one, found by name or email, checked or not. An installed
 * app's choice is saved as it closes; an app still to be installed keeps it
 * for its install (AppPackageReviewDialog.tsx), so no one else may use it
 * meanwhile. An organization's groups are its own (Settings → Organization),
 * not a workspace's, which share pages: with none made yet the window says so
 * where they would be, with the way to make one. Someone who leaves
 * themself out of a page plugin's people reads so before they save. Who
 * manages an app is chosen in it too (PlatformAppHandDialog.tsx), with words
 * of its own.
 */
export function AppGrantPeopleDialog({ session, current, tenancy, name, title, lead, notes, guests, needsOne, hint, single, saveLabel, failed, onSave, onClose,
  loadPeople = listTenancyPeople, loadGroups = listTenancyGroups }: {
  session: Session;
  /** The organization's choice so far. */
  current: AppGrant | undefined;
  tenancy: AppTenancy;
  name: string;
  /** The window's name, where it isn't who may use the app. */
  title?: string;
  /** What the choice means and whom the list leaves out, for an app on the app platform; a page plugin's own lines otherwise. */
  lead?: string;
  guests?: string;
  /** More of what it means, a line each under the first. */
  notes?: readonly string[];
  /** Said in place of saving none: the choice there takes one at least. */
  needsOne?: string;
  /** Said under the list of so many chosen, "" for nothing. */
  hint?(chosen: number): string;
  /** One person is chosen, not several. */
  single?: boolean;
  /** What saves it, where it isn't "저장", and what a failure to is said as. */
  saveLabel?: string;
  failed?(failure: unknown): string;
  /** Keeps the choice; a failure stays in the window to try again. */
  onSave: (grant: AppGrant) => Promise<void> | void;
  onClose: () => void;
  /** Where its people are read: the server's app catalog's, or an organization's own settings' (organizationAppsApi.ts). */
  loadPeople?: (session: Session, tenancy: string, query: string) => Promise<{ people: AppTenancyPerson[]; more: boolean }>;
  /** Where its groups are read, the same. */
  loadGroups?: (session: Session, tenancy: string, signal?: AbortSignal) => Promise<AppGroup[]>;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const [chosen, setChosen] = useState<Set<string>>(new Set(current?.userIds ?? []));
  const [groups, setGroups] = useState<Set<string>>(new Set(current?.groupIds ?? []));
  const [tenancyGroups, setTenancyGroups] = useState<AppGroup[] | null>(null);
  // Who may be chosen, once read; a failed read of them or of the groups is
  // said in their place with a way to read again, never as no one found.
  const [people, setPeople] = useState<AppTenancyPerson[] | null>(null);
  const [readFailed, setReadFailed] = useState(false);
  const [readTurn, setReadTurn] = useState(0);
  const [more, setMore] = useState(false);
  const [query, setQuery] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onClose(); }, initialFocus: searchRef,
  });

  useEffect(() => {
    let live = true;
    const timer = window.setTimeout(() => {
      loadPeople(session, tenancy.key, query).then((listed) => {
        if (!live) return;
        setPeople(listed.people);
        setMore(listed.more);
      }, () => { if (live) { setReadFailed(true); setPeople(null); } });
    }, query ? 200 : 0);
    return () => { live = false; window.clearTimeout(timer); };
  }, [loadPeople, query, readTurn, session, tenancy.key]);

  // The organization's groups, read a window at a time as the dialog opens.
  useEffect(() => {
    const controller = new AbortController();
    loadGroups(session, tenancy.key, controller.signal).then(
      (listed) => { if (!controller.signal.aborted) setTenancyGroups(listed); },
      () => { if (!controller.signal.aborted) setReadFailed(true); },
    );
    return () => controller.abort();
  }, [loadGroups, readTurn, session, tenancy.key]);

  // An organization's groups have their place once read, made or not; elsewhere there are none to choose.
  const shownGroups = tenancyGroups && (tenancyGroups.length || tenancy.key.startsWith("org:")) ? tenancyGroups : null;

  // A page plugin's people without the one choosing them, by name or by a group they are in; not known until the groups are read.
  const leavesMeOut = !lead && !chosen.has(session.user.id) && (groups.size === 0
    || Boolean(tenancyGroups && !tenancyGroups.some((group) => group.mine && groups.has(group.id))));

  const toggle = (userId: string, on: boolean) => setChosen((previous) => {
    const next = new Set(single ? [] : previous);
    if (on) next.add(userId);
    else next.delete(userId);
    return next;
  });

  async function save() {
    if (needsOne && !chosen.size && !groups.size) {
      setError(needsOne);
      return;
    }
    setBusy(true);
    setError("");
    try {
      await onSave({ tenancyKey: tenancy.key, everyone: false, userIds: [...chosen], groupIds: [...groups] });
    } catch (failure) {
      setError(failed?.(failure) ?? settingsErrorMessage(failure, t("apps.changeFailed", lead ? undefined : { context: "plugin" })));
      setBusy(false);
    }
  }

  return createPortal(
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-app-grant-people>
      <Backdrop className={styles.backdrop} disabled={busy} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId} aria-busy={busy || undefined}>
        <h2 id={titleId} className={styles.dialogTitle}>{title ?? t("apps.people.title", { name })}</h2>
        <p className={styles.note}>{lead ?? t("apps.people.lead", { tenancy: tenancy.name || t("apps.serverTenancy") })}</p>
        {notes?.map((note) => <p key={note} className={styles.note}>{note}</p>)}
        {/* Whom the list leaves out, before someone looks for a guest in it. */}
        <p className={styles.note} data-app-grant-guests>{guests ?? t("apps.people.guests")}</p>
        {shownGroups ? (
          <>
            <h3 className={pickerStyles.heading}>{t("apps.people.groups")}</h3>
            {shownGroups.length ? null : (
              <p className={styles.note} data-app-grant-groups-none>
                {t("apps.people.groupsNone")}{" "}
                <button type="button" className={styles.inlineLink} disabled={busy} data-app-grant-groups-make
                  onClick={() => { onClose(); pushRoute("/settings?section=organization&part=organization-groups"); }}>{t("apps.people.groupsMake")}</button>
              </p>
            )}
            <ul className={`${pickerStyles.list} ${pickerStyles.groupList}`}>
              {shownGroups.map((group) => (
                <li key={group.id}>
                  <label className={pickerStyles.person} data-app-grant-group={group.id}>
                    <input type="checkbox" checked={groups.has(group.id)} disabled={busy}
                      onChange={(event) => setGroups((previous) => {
                        const next = new Set(previous);
                        if (event.target.checked) next.add(group.id);
                        else next.delete(group.id);
                        return next;
                      })} />
                    <span className={pickerStyles.name} {...ownWords()}>{group.name}</span>
                    <span className={pickerStyles.email}>
                      {[t("apps.people.groupMembers", { count: group.members }), group.managedBy === "scim" ? "SCIM" : ""].filter(Boolean).join(" · ")}
                    </span>
                  </label>
                </li>
              ))}
            </ul>
            <h3 className={pickerStyles.heading}>{t("apps.people.peopleHeading")}</h3>
          </>
        ) : null}
        <input ref={searchRef} type="search" className={pickerStyles.search} value={query} placeholder={t("apps.people.search")}
          aria-label={t("apps.people.search")} onChange={(event) => setQuery(event.target.value)} data-app-grant-search />
        <ul className={pickerStyles.list}>
          {(people ?? []).map((person) => (
            <li key={person.userId}>
              <label className={pickerStyles.person} data-app-grant-person={person.userId}>
                <input type={single ? "radio" : "checkbox"} name={single ? titleId : undefined} checked={chosen.has(person.userId)} disabled={busy}
                  onChange={(event) => toggle(person.userId, event.target.checked)} />
                <span className={pickerStyles.name} {...ownWords()}>{person.name || person.email}</span>
                <span className={pickerStyles.email} {...ownWords("ltr")}>{person.email}</span>
              </label>
            </li>
          ))}
        </ul>
        {readFailed ? <ReadFailed message={t("apps.people.readFailed")} onRetry={() => { setReadFailed(false); setReadTurn((turn) => turn + 1); }} />
          : people && !people.length ? <p className={styles.note}>{t("apps.people.none")}</p> : null}
        {more ? <p className={styles.note}>{t("apps.people.more")}</p> : null}
        {leavesMeOut ? <p className={styles.note} role="status" data-app-grant-without-me>{t("apps.people.withoutMe")}</p> : null}
        {hint?.(chosen.size) ? <p className={styles.note} data-app-grant-hint>{hint(chosen.size)}</p> : null}
        {error ? <div className={styles.error} role="alert">{error}</div> : null}
        <div className={styles.dialogActions}>
          <span className={pickerStyles.count} data-app-grant-count>
            {groups.size ? t("apps.people.countGroups", { groups: groups.size, count: chosen.size,
              groupsText: t("apps.people.groupsCount", { count: groups.size }), chosenText: t("apps.people.peopleChosen", { count: chosen.size }) }) : t("apps.people.count", { count: chosen.size })}
          </span>
          <button type="button" className={styles.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
          <button type="button" className={styles.primary} disabled={busy} data-app-grant-save onClick={() => void save()}>{saveLabel ?? t("apps.people.save")}</button>
        </div>
      </section>
    </div>,
    document.body,
  );
}
