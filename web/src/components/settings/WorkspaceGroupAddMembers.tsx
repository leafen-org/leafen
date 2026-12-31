import { useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { UserCirclePlusIcon, X } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import type { WorkspaceMemberDirectoryItem } from "@/workspaceMembershipWire.generated";
import { organizationBounds } from "@/organizationWire.generated";
import { ListNotice } from "./SettingsRowNotice";
import styles from "./WorkspaceGroupDetail.module.css";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { shownInSight } from "@/lib/shownInSight";
import { ownWords } from "@/lib/textDirection";

/**
 * A group window's "멤버 추가": over the
 * window, "〈그룹〉에 멤버 추가" and a line on what to do, a search of the
 * workspace's members whose picks gather in the field, then "취소하기" and
 * "멤버 추가하기", which waits for a pick.
 */
// How many people a search offers at once.
const CHOICES = 8;

type Candidate = Pick<WorkspaceMemberDirectoryItem, "userId" | "displayName" | "email">;

export function WorkspaceGroupAddMembers({ groupName, candidates, find, reading = false, busy, lead, onClose, onAdd }: {
  groupName: string;
  /** The line under the title: whom it finds, a workspace's members unless said. */
  lead?: string;
  /** The people it finds: a workspace's members, or an organization's for its groups. */
  candidates: Candidate[];
  /**
   * Finds those it offers for the words typed, where the candidates in hand
   * can't tell (an organization group whose members are read a window at a
   * time): up to limit of them, in the order the candidates list them,
   * leaving out those exclude names (the ones picked already).
   */
  find?: (words: string, limit: number, exclude: readonly string[], signal: AbortSignal) => Promise<Candidate[]>;
  /** The candidates are only the first of them, the rest being read: a name not found yet isn't said to be no one's. */
  reading?: boolean;
  busy: boolean;
  onClose(): void;
  onAdd(userIds: string[]): void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const titleId = useId();
  const dialogRef = useRef<HTMLElement>(null);
  const [query, setQuery] = useState("");
  const [picked, setPicked] = useState<string[]>([]);
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: dialogRef, onEscape: () => { if (!busy) onClose(); } });
  const wanted = query.trim().toLowerCase();
  // What find found for the words typed, and everyone it found, for the picks' names.
  const [found, setFound] = useState<{ words: string; people: Candidate[] } | null>(null);
  // A find that failed is said under the field with a way to find again, never as nobody found.
  const [findFailed, setFindFailed] = useState<string | null>(null);
  const [findAgain, setFindAgain] = useState(0);
  const known = useRef(new Map<string, Candidate>());
  // Those picked are left out where they are found, so however many are picked a find offers as many as ever:
  // those the words find first, when there are more than one find leaves out.
  const pickedKey = picked.join(",");
  useEffect(() => {
    if (!find || !wanted) return;
    const controller = new AbortController();
    const holds = (userId: string) => `${known.current.get(userId)?.displayName ?? ""} ${known.current.get(userId)?.email ?? ""}`
      .toLowerCase().includes(wanted);
    const exclude = pickedKey ? pickedKey.split(",").sort((a, b) => Number(holds(b)) - Number(holds(a)))
      .slice(0, organizationBounds.settingsGroupCandidatesExcludeMost) : [];
    setFindFailed(null);
    const timer = window.setTimeout(() => {
      void find(wanted, CHOICES, exclude, controller.signal).then((people) => {
        for (const person of people) known.current.set(person.userId, person);
        setFound({ words: wanted, people });
      }, () => { if (!controller.signal.aborted) setFindFailed(wanted); });
    }, 150);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [find, findAgain, pickedKey, wanted]);
  // Until the words just typed are answered, those found for the words before
  // that hold them too stay offered, rather than the list going blank.
  const offered = find ? (found?.people ?? []) : candidates;
  const choices = wanted
    ? offered.filter((member) => !picked.includes(member.userId)
      && `${member.displayName} ${member.email}`.toLowerCase().includes(wanted)).slice(0, CHOICES)
    : [];
  const pick = (userId: string) => { setPicked((current) => [...current, userId]); setQuery(""); };
  // A result picked by pointer leaves the focus on no control — not on what stands where the list was,
  // "취소하기", which the next Enter pressed.
  const pickByPointer = (userId: string) => { dialogRef.current?.focus({ preventScroll: true }); pick(userId); };
  const byId = new Map([...candidates, ...known.current.values()].map((member) => [member.userId, member]));

  return (
    <div className={styles.overlay} style={{ zIndex }}>
      <Backdrop className={styles.backdrop} disabled={busy} onClick={onClose} />
      <section ref={dialogRef} className={styles.addWindow} role="dialog" aria-modal="true" aria-labelledby={titleId} tabIndex={-1} data-group-add-members>
        <span className={styles.addMark} aria-hidden="true"><UserCirclePlusIcon size="large" /></span>
        <h2 id={titleId}>{t("groupAddTitle", { name: groupName })}</h2>
        <p>{lead ?? t("groupAddLead")}</p>
        <div className={styles.addField}>
          {picked.map((userId) => {
            const label = byId.get(userId)?.displayName || byId.get(userId)?.email || userId;
            return (
              <span key={userId} className={styles.chip}>{label}
                <button type="button" aria-label={t("groupCreateRemoveMember", { name: label })}
                  onClick={() => setPicked((current) => current.filter((id) => id !== userId))}><X size="tiny" aria-hidden="true" /></button>
              </span>
            );
          })}
          <input value={query} autoFocus={fieldFocusOnOpen()} autoComplete="off" placeholder={picked.length ? "" : t("groupAddSearch")} aria-label={t("groupAddSearch")}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={(event) => {
              if (fieldEnter(event) && choices[0]) { event.preventDefault(); pick(choices[0].userId); }
              if (event.key === "Backspace" && !query && picked.length) setPicked((current) => current.slice(0, -1));
            }} />
        </div>
        {find && wanted && findFailed === wanted ? (
          <ListNotice role="alert" onRetry={() => setFindAgain((count) => count + 1)} data-group-add-find-failed>
            {t("groupAddFindFailed")}
          </ListNotice>
        ) : null}
        {choices.length ? (
          <ul ref={shownInSight} className={styles.choices} role="listbox" aria-label={t("groupAddSearch")}>
            {choices.map((member) => (
              <li key={member.userId} role="option" aria-selected="false">
                <button type="button" onClick={() => pickByPointer(member.userId)}>
                  <PersonAvatar userId={member.userId} name={member.displayName} size={20} />
                  <span {...ownWords()}>{member.displayName}</span>
                  <span className={styles.choiceEmail} {...ownWords("ltr")}>{member.email}</span>
                </button>
              </li>
            ))}
          </ul>
        ) : wanted && reading ? <p role="status">{t("loadingMembers")}</p> : null}
        <div className={styles.addActions}>
          <button type="button" className={styles.quiet} disabled={busy} onClick={onClose}>{t("groupAddCancel")}</button>
          <button type="button" className={styles.primary} disabled={busy || !picked.length} onClick={() => onAdd(picked)}>{t("groupAddSubmit")}</button>
        </div>
      </section>
    </div>
  );
}
