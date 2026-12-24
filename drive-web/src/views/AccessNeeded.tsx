// "You need access": what an item's address shows to someone it isn't
// shared with — the role to ask for, a message, and the account they are
// signed in as.
import { useEffect, useState } from "react";
import { api } from "../api";
import { t } from "../i18n";
import { Face, MessageField } from "../share/parts";
import "../share/share.css";
import { roleName, roles, type Role } from "../share/roles";
import { leave } from "../shell/AccountMenu";
import { guideUrl } from "../shell/guide";
import { useDrive } from "../state";
import { AppDecides } from "./AppBand";
import { Gone } from "./Gone";
import type { DecidingApp } from "../refusals";
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";

/** gone: the item was deleted forever, which the person saw: the page says it isn't there. */
export function AccessNeeded({ id, gone, app }: { id: string; gone?: "file" | "folder"; /** Whose file it is, where an app says who sees it: there is no one to ask. */ app?: DecidingApp }) {
  return app ? <AppDecides app={app} /> : gone ? <Gone folder={gone === "folder"} /> : <AskAccess id={id} />;
}

function AskAccess({ id }: { id: string }) {
  const { about, fail } = useDrive();
  const [role, setRole] = useState<Role>("writer");
  const [message, setMessage] = useState("");
  const [sent, setSent] = useState(false);
  const [busy, setBusy] = useState(false);
  const send = async () => {
    setBusy(true);
    try {
      await api.requestAccess(id, role, message);
      setSent(true);
    } catch (error) {
      fail(error);
      setBusy(false);
    }
  };
  const { displayName, emailAddress } = about.user;
  // The tab says so, in the screen's words, not the page's English name.
  useEffect(() => {
    document.title = t("access.tabTitle");
  }, []);
  return (
    <main className="access-page">
      <div className="access-card">
        <div className="brand">
          <img className="brand-mark" src={serviceIconUrl("drive", 36)} srcSet={serviceIconSrcSet("drive", 36)} alt="" width={36} height={36} />
          <span className="brand-name">{t("app.name")}</span>
        </div>
        {sent ? (
          <>
            <h1>{t("access.sent")}</h1>
            <p>{t("access.sentBody")}</p>
          </>
        ) : (
          <>
            <h1>{t("access.title")}</h1>
            <p>
              {t("access.body")} <a href={guideUrl("sharing")} target="_blank" rel="noreferrer">{t("share.learnMore")}</a>
            </p>
            <div className="access-roles" role="radiogroup">
              {roles.map((each) => (
                <label key={each} className="access-role">
                  <input type="radio" name="role" checked={role === each} onChange={() => setRole(each)} />
                  {roleName(each)}
                </label>
              ))}
            </div>
            <MessageField label={t("access.message")} value={message} onChange={setMessage} />
            <button className="pill-button primary" disabled={busy} onClick={() => void send()}>
              {t("access.request")}
            </button>
            <p className="access-who">{t("access.signedInAs")}</p>
            <button className="access-account" data-tip={t("access.switch")} onClick={() => leave(window.location.pathname)}>
              <Face name={displayName || emailAddress} small />
              {emailAddress || displayName}
            </button>
          </>
        )}
      </div>
      <div className="empty-art" aria-hidden />
    </main>
  );
}
