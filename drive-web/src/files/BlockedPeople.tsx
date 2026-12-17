// Whom the person blocked, in the settings: each can be let back.
import { useEffect, useState } from "react";
import type { DriveUser } from "../api";
import { t } from "../i18n";
import { Face } from "../share/parts";
import { sharingApi } from "../share/sharingApi";
import { useDrive } from "../state";
import "../share/share.css";

export function BlockedPeople() {
  const { fail, refresh, notify } = useDrive();
  const [people, setPeople] = useState<DriveUser[] | null>(null);
  useEffect(() => {
    let live = true;
    sharingApi.blocked().then((all) => live && setPeople(all), () => live && setPeople([]));
    return () => {
      live = false;
    };
  }, []);
  const free = (person: DriveUser) =>
    void sharingApi.unblock(person.permissionId ?? "").then(() => {
      setPeople((now) => (now ?? []).filter((each) => each !== person));
      refresh();
      notify(t("block.freed", { who: person.displayName || person.emailAddress }));
    }, fail);
  // Nothing is said till the list is read: "none" before it would be untrue for a moment.
  if (!people) return null;
  if (!people.length) return <p className="muted">{t("block.none")}</p>;
  return (
    <div className="blocked-people">
      {people.map((person) => (
        <div key={person.permissionId} className="share-row">
          <Face name={person.displayName || person.emailAddress} />
          <span className="share-names">
            <span className="share-name">{person.displayName || person.emailAddress}</span>
            <span className="share-under">{person.emailAddress}</span>
          </span>
          <button className="text-button" onClick={() => free(person)}>
            {t("block.free")}
          </button>
        </div>
      ))}
    </div>
  );
}
