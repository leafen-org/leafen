import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AdministratorAccountBelongingInput, AdministratorAccountBelongings as Belongings, AdministratorAccountUnplaced } from "@/administratorWire.generated";
import { api } from "@/api";
import { latestReads } from "@/components/apps/useUsableApps";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { ReadFailed } from "@/components/ReadFailed";
import { personDistinction } from "@/lib/peopleDirectory";
import { useProductToast } from "@/lib/productToast";
import { onServerSettingsChangedElsewhere } from "@/lib/serverSettingsEvents";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { ownWords } from "@/lib/textDirection";
import { onWindowReturn } from "@/lib/windowReturn";
import type { Session } from "@/types";
import styles from "./AdministratorSettingsPage.module.css";
import { administratorUserStyles as userStyles } from "./administratorUserManagementStyles";
import own from "./AdministratorAccountBelongings.module.css";

const CAME: Record<string, string> = {
  administrator: "belongings.cameAdministrator", companyLogin: "belongings.cameCompanyLogin", workspaceInvitation: "belongings.cameWorkspace",
  allowedDomain: "belongings.cameAllowedDomain", teamspaceLink: "belongings.cameTeamspaceLink", signUp: "belongings.cameSignUp", provider: "belongings.cameProvider",
  messengerAlone: "belongings.cameMessengerAlone",
};

type Belongs = AdministratorAccountBelongingInput["belongs"];

/**
 * The accounts only an administrator can say it of, over the server's users
 * while there are any (internal/app/account_belongings_choices.go): since a
 * page was shared with them, the drive, the messenger and the apps take them
 * for people from outside. Those the server's records show the organization
 * let in may be picked together; those nothing is on record of are folded
 * under them, to be picked one by one, as some may well be from outside. Over
 * them are those an update left in the organization though only someone who is
 * from outside now, or left, had made them members, and those from outside who
 * came into the messenger by themselves while it was open to them. What opens to someone picked is said before the press, and
 * the toast after it takes it back. The inbox's notice opens here (`asked`),
 * and says so where every account in it was chosen for meanwhile.
 */
export function AdministratorAccountBelongings({ session, asked }: { session: Session; asked?: boolean }) {
  const { t } = useTranslation("serverConsole");
  const { notify } = useProductToast();
  const [list, setList] = useState<Belongings | null>(null);
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [unread, setUnread] = useState("");
  const [turn, setTurn] = useState(0);
  const [turns] = useState(() => latestReads());

  useEffect(() => {
    const controller = new AbortController();
    const read = () => {
      const latest = turns();
      void api.administratorAccountBelongings(session, controller.signal).then((answer) => {
        if (controller.signal.aborted || !latest()) return;
        setList(answer);
        setUnread("");
      }, (cause: unknown) => {
        if (!controller.signal.aborted && latest()) setUnread(settingsErrorMessage(cause, t("belongings.readFailed")));
      });
    };
    read();
    const stopReturn = onWindowReturn(read);
    const stopServer = onServerSettingsChangedElsewhere(read);
    return () => {
      controller.abort();
      stopReturn();
      stopServer();
    };
  }, [session, t, turn, turns]);

  if (unread) return asked ? <section className={styles.section} data-settings-part="belongings"><ReadFailed message={unread} onRetry={() => setTurn((value) => value + 1)} /></section> : null;
  if (!list) return null;
  const all = [...list.held, ...list.recorded, ...list.unrecorded];
  if (!list.matters || !all.length) {
    return asked ? <section className={styles.section} data-settings-part="belongings">
      <p className={styles.settingNote} role="status" data-belongings-ended>{t("belongings.ended")}</p>
    </section> : null;
  }
  const chosen = all.filter((account) => picked.has(account.id));
  const pick = (ids: readonly string[], on: boolean) => setPicked((before) => {
    const next = new Set(before);
    for (const id of ids) if (on) next.add(id); else next.delete(id);
    return next;
  });

  async function choose(userIds: string[], belongs: Belongs) {
    setBusy(true);
    try {
      const answer = await api.chooseAdministratorAccountBelongings(session, { userIds, belongs });
      const changed = answer.changed ?? [];
      // A read begun before the choice says what was so before it.
      turns();
      setList(answer);
      setPicked(new Set());
      if (belongs === "undecided") return notify(t("belongings.takenBack"));
      if (!changed.length) return notify(t("belongings.changedMeanwhile"));
      notify(t(belongs === "company" ? "belongings.madeCompany" : "belongings.keptOutside", { count: changed.length }), undefined,
        { label: t("belongings.takeBack"), onClick: () => void choose(changed, "undecided") });
    } catch (cause) {
      notify(settingsErrorMessage(cause, t("belongings.failed")), "error");
    } finally {
      setBusy(false);
    }
  }

  const opens = (list.opens ?? []).filter((open) => open.count > 0 && (open.service === "drive" || open.service === "platform"))
    .map((open) => t(open.service === "drive" ? "belongings.opensDrive" : "belongings.opensApps", { count: open.count }));
  const row = (account: AdministratorAccountUnplaced) => (
    <label key={account.id} className={`${userStyles.memberRow} ${userStyles.userRow} ${own.row}`} data-belongings-account={account.id}>
      <input type="checkbox" checked={picked.has(account.id)} disabled={busy} onChange={(event) => pick([account.id], event.target.checked)} />
      <PersonAvatar className={userStyles.memberAvatar} userId={account.id} avatar={account.avatar} name={account.name || account.email} size={34} />
      <span className={userStyles.memberText}><strong {...ownWords()}>{account.name || account.email}</strong><span className={userStyles.memberMetaWrap}>{[
        account.email || personDistinction(account.id),
        account.came === "administrator" && !account.madeBy ? t("belongings.cameSomeAdministrator") : CAME[account.came] ? t(CAME[account.came], { name: account.madeBy }) : "",
        account.guestWorkspaces.length ? t("belongings.guestOf", { workspaces: account.guestWorkspaces.join(", ") }) : "",
      ].filter(Boolean).join(" · ")}</span></span>
    </label>
  );
  const more = (count: number) => count > 0 ? <p className={styles.settingNote}>{t("belongings.more", { count })}</p> : null;
  const toLetIn = list.recorded.length > 0 || list.unrecorded.length > 0;
  const everyRecorded = list.recorded.length > 0 && list.recorded.every((account) => picked.has(account.id));

  return (
    <section className={styles.section} aria-labelledby="administrator-belongings-title" data-settings-part="belongings" data-belongings>
      <div id="administrator-belongings-title" className={styles.sectionTitle}>{t("belongings.title")}</div>
      {list.held.length ? <div role="group" className={own.held} aria-label={t("belongings.held", { count: list.heldCount })} data-belongings-held>
        <div className={own.head}><strong>{t("belongings.held", { count: list.heldCount })}</strong></div>
        <p className={`${styles.settingNote} ${own.lead}`}>{t("belongings.heldNote")}</p>
        {list.held.map(row)}
        {more(list.heldCount - list.held.length)}
        {list.held.some((account) => account.came === "messengerAlone") ? <p className={styles.settingNote} data-belongings-alone>{t("belongings.aloneNote")}</p> : null}
      </div> : null}
      {toLetIn ? <p className={`${styles.settingNote} ${own.lead}`}>{t("belongings.lead")}</p> : null}
      {toLetIn && opens.length ? <p className={`${styles.settingNote} ${own.lead}`} data-belongings-opens>{t("belongings.opens", { things: opens.join(" · ") })}</p> : null}
      {list.recorded.length ? <div role="group" aria-label={t("belongings.recorded")} data-belongings-recorded>
        <div className={own.head}>
          <strong>{t("belongings.recorded")}</strong>
          {list.recorded.length > 1 ? <label className={own.every}>
            <input type="checkbox" checked={everyRecorded} disabled={busy} data-belongings-every
              onChange={(event) => pick(list.recorded.map((account) => account.id), event.target.checked)} />
            {t("belongings.every")}
          </label> : null}
        </div>
        {list.recorded.map(row)}
        {more(list.recordedCount - list.recorded.length)}
      </div> : null}
      {list.unrecorded.length ? <details className={own.fold} data-belongings-unrecorded>
        <summary>{t("belongings.unrecorded", { count: list.unrecordedCount })}</summary>
        <p className={styles.settingNote}>{t("belongings.unrecordedNote")}</p>
        {list.unrecorded.map(row)}
        {more(list.unrecordedCount - list.unrecorded.length)}
      </details> : null}
      <div className={own.actions}>
        <button type="button" className={styles.secondaryButton} disabled={busy || !chosen.length} data-belongings-outside
          onClick={() => void choose(chosen.map((account) => account.id), "outside")}>{t("belongings.toOutside")}</button>
        <button type="button" className={styles.primaryButton} disabled={busy || !chosen.length} data-belongings-company
          onClick={() => void choose(chosen.map((account) => account.id), "company")}>{t("belongings.toCompany")}</button>
      </div>
    </section>
  );
}
