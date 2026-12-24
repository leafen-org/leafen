// The console's storage: what all files take, the way to the limits, and
// the people, shared drives and apps that take the most, with a page of every
// person by what they take.
import { useEffect, useRef, useState } from "react";
import { t } from "../i18n";
import { Icon } from "../icons";
import type { StorageApp, StorageUse } from "../storageWire.generated";
import { adminApi, type UserStorage } from "./adminApi";
import { ConsoleLink, Crumbs, PageFoot, Photo } from "./parts";
import { storageSection } from "./schema";
import { SettingsSection } from "./SettingsSection";
import { Limit, StorageTotal } from "./StorageUsed";
import { failed, shownBytes, usePages, type AdminData, type ScreenProps } from "./useAdmin";

function useTotal(data: AdminData) {
  const [total, setTotal] = useState<StorageUse | null>(null);
  useEffect(() => {
    let live = true;
    adminApi.storage().then((read) => live && setTotal(read), () => undefined);
    return () => {
      live = false;
    };
  }, [data]);
  return total;
}

/** The apps by what their files take: a name and an amount, never a file's name. */
function BusiestApps({ apps }: { apps: StorageApp[] }) {
  const [all, setAll] = useState(false);
  const head = useRef<HTMLHeadingElement>(null);
  return (
    <section className="ac-box ac-card">
      <h3 ref={head} tabIndex={-1}><Icon name="apps" size={20} />{t("admin.storage.busiestApps")}</h3>
      {(all ? apps : apps.slice(0, 5)).map((app) => (
        <p key={app.appId} className="ac-taker"><Icon name="apps" size={20} /><span className="grow">{app.name}</span><span>{shownBytes(app.usageBytes)}</span></p>
      ))}
      {!all && apps.length > 5 && (
        // The button goes as it is pressed: the keys go on from the list's head.
        <button type="button" className="ac-link" onClick={() => { setAll(true); head.current?.focus(); }}>{t("admin.storage.allApps")}</button>
      )}
    </section>
  );
}

const named = (person: UserStorage) => person.displayName || person.emailAddress || person.userId;

export function Storage({ data, notify }: ScreenProps) {
  const total = useTotal(data);
  const [people, setPeople] = useState<UserStorage[]>([]);
  useEffect(() => {
    adminApi.busiestUsers("", 5).then((answer) => setPeople(answer.users), failed(notify));
  }, []);
  const drives = data.drives.filter((drive) => drive.status === "ACTIVE" && drive.usageBytes > 0).sort((a, b) => b.usageBytes - a.usageBytes).slice(0, 5);
  return (
    <>
      <Crumbs steps={[{ name: t("admin.section.storage") }]} />
      <div className="ac-page">
        <section className="ac-box ac-card"><h3><Icon name="cloud" size={20} />{t("admin.storage.ofAll")}</h3>{total && <StorageTotal total={total} />}</section>
        <div className="ac-thirds">
          <section className="ac-box ac-card">
            <h3>{t("admin.storage.settings")}</h3>
            <p>{t("admin.storage.settingsBody")}</p>
            <ConsoleLink path="storage/settings">{t("admin.storage.manage")}</ConsoleLink>
          </section>
          <section className="ac-box ac-card">
            <h3><Icon name="people" size={20} />{t("admin.storage.busiestPeople")}</h3>
            {people.length === 0 && <p className="muted">{t("admin.storage.none")}</p>}
            {people.map((person) => (
              <p key={person.userId} className="ac-taker">
                <Photo name={named(person)} photo={person.photoLink} />
                <ConsoleLink path={`users/${person.userId}`}>{named(person)}</ConsoleLink>
                <span>{shownBytes(person.usageBytes)}</span>
              </p>
            ))}
            <ConsoleLink path="storage/users">{t("admin.storage.allPeople")}</ConsoleLink>
          </section>
          <section className="ac-box ac-card">
            <h3><Icon name="workspaces" size={20} />{t("admin.storage.busiestDrives")}</h3>
            {drives.length === 0 && <p className="muted">{t("admin.storage.none")}</p>}
            {drives.map((drive) => <p key={drive.id} className="ac-taker"><Icon name="workspaces" size={20} /><span className="grow">{drive.name}</span><span>{shownBytes(drive.usageBytes)}</span></p>)}
            <ConsoleLink path="list/shareddrives">{t("admin.storage.allDrives")}</ConsoleLink>
          </section>
          {total?.apps && total.apps.length > 0 && <BusiestApps apps={total.apps} />}
        </div>
      </div>
    </>
  );
}

/** Every person by what their files take, the most first. */
export function StorageUsers({ notify, open }: ScreenProps) {
  const [size, setSize] = useState(20);
  const pages = usePages<UserStorage>(String(size), (pageToken) =>
    adminApi.busiestUsers(pageToken, size).then((answer) => ({ rows: answer.users, nextPageToken: answer.nextPageToken })), notify);
  return (
    <>
      <Crumbs steps={[{ path: "storage", name: t("admin.section.storage") }, { name: t("admin.users") }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head"><h2>{t("admin.storage.busiestPeople")}</h2></header>
          <table className="ac-table">
            <thead><tr><th>{t("admin.users.name")}</th><th>{t("admin.users.email")}</th><th className="number">{t("admin.drive.usage")}</th><th className="number">{t("admin.drive.limit")}</th></tr></thead>
            <tbody>
              {pages.rows?.length === 0 && <tr><td colSpan={4} className="muted">{t("admin.storage.none")}</td></tr>}
              {pages.rows?.map((person) => (
                <tr key={person.userId} className="ac-opens" onClick={() => open(`users/${person.userId}`)}>
                  <td><span className="ac-person"><Photo name={named(person)} photo={person.photoLink} /><ConsoleLink path={`users/${person.userId}`}>{named(person)}</ConsoleLink></span></td>
                  <td>{person.emailAddress}</td>
                  <td className="number">{shownBytes(person.usageBytes)}</td>
                  <td className="number"><Limit usage={person.usageBytes} limit={person.limitBytes} /></td>
                </tr>
              ))}
            </tbody>
          </table>
          <PageFoot pages={pages} size={size} setSize={setSize} />
        </section>
      </div>
    </>
  );
}

export function StorageSettings(props: ScreenProps) {
  const total = useTotal(props.data);
  return (
    <SettingsSection {...props} section={storageSection} head={total && <StorageTotal total={total} />}
      place={{ subject: { name: t("admin.section.storage"), icon: "cloud" }, path: "storage", steps: [] }} />
  );
}
