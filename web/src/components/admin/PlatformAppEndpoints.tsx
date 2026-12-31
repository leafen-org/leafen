import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import { SettingSwitch } from "./AdministratorSettingRows";
import { setPlatformEndpointOpen, type PlatformApp, type PlatformEndpoint } from "./platformAppsApi";
import { platformRefusalText } from "./platformRefusals";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppRows.module.css";

/**
 * An app's endpoints, where programs outside Leafen reach it, in its window of
 * what it reaches (PlatformAppNetworkDialog): a public one is opened to anyone
 * here, with the short address the administrator gives it as it opens.
 */
export function PlatformAppEndpoints({ session, app, busy, onBusy, onFailed, onChanged }: {
  session: Session;
  app: PlatformApp;
  busy: boolean;
  onBusy(busy: boolean): void;
  onFailed(line: string): void;
  onChanged(changed: Partial<PlatformApp>): void;
}) {
  const { t } = useTranslation("serverConsole");
  const [endpoints, setEndpoints] = useState(app.endpoints ?? []);

  function set(endpoint: PlatformEndpoint, open: boolean, short: string | undefined, kept: () => void) {
    onBusy(true);
    onFailed("");
    void setPlatformEndpointOpen(session, app.id, endpoint.key, open, short).then((answer) => {
      const after = endpoints.map((each) => (each.key === endpoint.key
        ? { ...each, open, short: answer.short || undefined, shortHeld: Boolean(answer.short) && answer.short === each.short && each.shortHeld,
          // Shut, the name it had stands ready to open it at again (internal/platform/endpoint_aside.go).
          wish: !open && each.short && !each.shortHeld ? each.short : each.wish } : each));
      setEndpoints(after);
      onChanged({ endpoints: after });
      kept();
    }, (failure: unknown) => onFailed(platformRefusalText(failure, t, t("apps.platform.secretFailed")))).finally(() => onBusy(false));
  }

  if (!endpoints.length) return null;
  return (
    <div data-platform-app-endpoints>
      <h3 className={styles.permissionsTitle}>{t("apps.platform.endpointsTitle")}</h3>
      <p className={styles.note}>{t("apps.platform.endpointsNote")}</p>
      {endpoints.map((endpoint) => <Endpoint key={endpoint.key} endpoint={endpoint} busy={busy} onSet={(open, short, kept) => set(endpoint, open, short, kept)} />)}
    </div>
  );
}

function Endpoint({ endpoint, busy, onSet }: { endpoint: PlatformEndpoint; busy: boolean; onSet(open: boolean, short: string | undefined, kept: () => void): void }) {
  const { t } = useTranslation("serverConsole");
  const noteId = useId();
  const [written, setWritten] = useState<string>();
  const open = endpoint.open === true, short = endpoint.short ?? "";
  // Shut, the one it had or the app asks for stands ready; open, the one it has.
  const name = written ?? (open ? short : endpoint.wish ?? "");
  const named = endpoint.wish !== undefined || Boolean(short);
  // Once kept, the field says the name as the server has it; refused, what was written stays.
  const kept = () => setWritten(undefined);
  return (
    <div className={own.endpoint} data-platform-app-endpoint={endpoint.key}>
      <p className={styles.note}>
        <strong {...ownWords()}>{endpoint.name}</strong> <code className={styles.callback}>{endpoint.address}</code>
      </p>
      {endpoint.public ? (
        <SettingSwitch title={t("apps.platform.endpointOpenTitle", { name: endpoint.name })}
          description={t("apps.platform.endpointOpenNote")} on={open} disabled={busy}
          control={{ "data-platform-app-endpoint-open": endpoint.key }} onChange={(on) => onSet(on, on && named ? name : undefined, kept)} />
      ) : null}
      {endpoint.public && endpoint.images ? <p className={styles.note} data-platform-app-endpoint-images>{t("apps.platform.endpointImages")}</p> : null}
      {endpoint.public && endpoint.frames ? <p className={styles.note} data-platform-app-endpoint-frames>{t("apps.platform.endpointFrames")}</p> : null}
      {endpoint.public && named ? (
        <form className={own.short} data-platform-app-endpoint-short={endpoint.key} onSubmit={(event) => {
          event.preventDefault();
          if (name !== short || endpoint.shortHeld) onSet(true, name, kept);
        }}>
          <label className={own.shortName}>
            <span>{t("apps.platform.endpointShort")}</span>
            <span className={own.shortField} dir="ltr">
              <span>{`${new URL(endpoint.address).host}/`}</span>
              <input type="text" autoComplete="off" autoCapitalize="none" spellCheck={false} disabled={busy} value={name} aria-describedby={noteId}
                onChange={(event) => setWritten(event.target.value)} />
            </span>
          </label>
          {open ? <button type="submit" className={styles.primary} disabled={busy || name === short}>{t("apps.secrets.save")}</button> : null}
          <p id={noteId} className={endpoint.shortHeld && name === short ? `${styles.note} ${own.shortHeld}` : styles.note}>
            {t(endpoint.shortHeld && name === short ? "apps.platform.endpointShortHeld" : "apps.platform.endpointShortNote")}
          </p>
        </form>
      ) : null}
    </div>
  );
}
