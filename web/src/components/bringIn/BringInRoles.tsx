import { api } from "@/api";
import type { Role } from "@/bringInWire.generated";
import { ChevronDown } from "@/icons/leafen";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { BringInPick, type PickRow } from "./BringInPick";
import type { BringInChoices } from "./bringInModel";
import styles from "./BringIn.module.css";

const FOUND = 8;

/** The people chosen for the roles, by the role: a role with none is left empty. */
type RoleTakers = BringInChoices["takers"];

/**
 * Who here takes each role that came in someone's place. None is chosen by
 * itself: what came says nothing of who it was, and no one hears of being
 * chosen. The importer may take them all with one press.
 */
export function BringInRoles({ session, roles, takers, onTake }: {
  session: Session; roles: readonly Role[]; takers: RoleTakers; onTake(takers: RoleTakers): void;
}) {
  const { t } = useTranslation("bringIn");
  const [open, setOpen] = useState<{ role: string; field: HTMLElement } | null>(null);
  const [words, setWords] = useState("");
  const [people, setPeople] = useState<{ id: string; name: string }[]>([]);
  const me = useMemo(() => ({ id: session.user.id, name: session.user.name || session.user.email || "" }), [session.user.email, session.user.id, session.user.name]);
  useEffect(() => {
    if (!open) return undefined;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      void api.listOrganizations(session).then(({ organizations }) => Promise.all(organizations.map((organization) =>
        api.searchOrganizationPeople(session, { organizationId: organization.id, query: words.trim(), limit: FOUND, peopleOnly: true }, { signal: controller.signal })
          .then((found) => found.people, () => []))))
        .then((lists) => {
          if (controller.signal.aborted) return;
          const all = new Map(lists.flat().flatMap((person) => person.userId && person.userId !== me.id
            ? [[person.userId, { id: person.userId, name: person.displayName || person.email || person.userId }] as const] : []));
          setPeople([...all.values()].slice(0, FOUND));
        }, () => undefined);
    }, words ? 200 : 0);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [me.id, open, session, words]);
  const close = () => { setOpen(null); setWords(""); };
  const meHere = !words.trim() || me.name.toLocaleLowerCase().includes(words.trim().toLocaleLowerCase());
  const rows: PickRow[] = [
    ...(words.trim() ? [] : [{ id: "", name: t("ask.roleEmpty") }]),
    ...(meHere ? [{ id: me.id, name: t("ask.roleMe", { name: me.name }), mark: <PersonAvatar userId={me.id} name={me.name} size={20} /> }] : []),
    ...people.map((person) => ({ id: person.id, name: person.name, mark: <PersonAvatar userId={person.id} name={person.name} size={20} /> })),
  ];
  return (
    <section className={styles.section} data-bring-in-roles="">
      <div className={styles.sectionHead}>
        <h3 className={styles.sectionTitle}>{t("ask.roles")}</h3>
        <button type="button" className={styles.inline} data-bring-in-roles-mine=""
          onClick={() => onTake(Object.fromEntries(roles.map((role) => [role.id, me])))}>{t("ask.roleMine")}</button>
      </div>
      <p className={styles.note}>{t("ask.rolesAbout")}</p>
      <ul className={styles.roles}>
        {roles.map((role) => {
          const taker = takers[role.id];
          const name = !taker ? t("ask.roleEmpty") : taker.id === me.id ? t("ask.roleMe", { name: taker.name }) : taker.name;
          return (
            <li key={role.id}>
              <span {...ownWords()}>{role.name}</span>
              <button type="button" className={styles.pick} aria-haspopup="dialog" aria-label={`${role.name}: ${name}`} data-empty={taker ? undefined : ""} data-bring-in-role={role.id}
                onClick={(event) => setOpen({ role: role.id, field: event.currentTarget })}>
                <span {...ownWords()}>{name}</span><ChevronDown size="micro" aria-hidden="true" />
              </button>
            </li>
          );
        })}
      </ul>
      {open ? (
        <BringInPick field={open.field} rows={rows} chosen={takers[open.role]?.id ?? ""} label={roles.find((role) => role.id === open.role)?.name ?? ""} search={t("ask.roleSearch")}
          none={t("ask.roleNone")} words={words} onWords={setWords} onClose={close}
          onChoose={(row) => {
            const { [open.role]: _, ...others } = takers;
            const person = row.id === me.id ? me : people.find((each) => each.id === row.id);
            onTake(person ? { ...others, [open.role]: person } : others);
            close();
          }} />
      ) : null}
    </section>
  );
}
