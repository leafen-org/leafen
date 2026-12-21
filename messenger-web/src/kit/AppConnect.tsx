// An app's standardized sign-in, as Slack's: beside its tabs, Connect (or
// Manage connection once connected) — shown once the app has said whether
// the reader is connected; pressed, the app opens its connect window: its
// service's mark and name, who is connected, and Connect or Disconnect.
import { useEffect, useState } from "react";

import { acted } from "../act";
import { callMethod } from "../api";
import { Over } from "../Confirm";
import * as I from "../icons";
import { useLive } from "../liveBus";
import { linkTarget } from "../mrkdwn";
import { Picture } from "../OutsidePicture";
import type { Words } from "../words";
import { SCREEN } from "./screen";

type Provider = { value: string; name: string; is_connected: boolean; icon_url?: string; connected_identity?: string; connected_context?: string; auth_url?: string; disconnect_url?: string };

export function AppConnect({ t, app }: { t: Words; app: string }) {
  const [status, setStatus] = useState("");
  const [window_, setWindow] = useState<Provider | null>(null);
  useEffect(() => {
    let alive = true;
    void callMethod("apps.userConnection.status", { app_id: app }).then((answer) => alive && answer.ok && setStatus(String(answer.status ?? "")));
    return () => {
      alive = false;
    };
  }, [app]);
  useLive((event) => {
    if (event.app_id !== app) return;
    if (event.type === "app_connection_changed" && event.status) setStatus(String(event.status));
    if (event.type === "app_connect_window") setWindow(event.provider as Provider);
  });
  if (!status) return null;
  const press = (provider: Provider, connect: boolean) => {
    const address = linkTarget((connect ? provider.auth_url : provider.disconnect_url) ?? "");
    if (address) window.open(address, "_blank", "noopener,noreferrer");
    void acted("apps.userConnection.press", { app_id: app, action_id: connect ? "auth_provider_connect" : "auth_provider_disconnect", value: provider.value });
    setWindow(null);
  };
  return (
    <>
      <button type="button" className="m-block-button" onClick={() => void acted("apps.userConnection.connect", { app_id: app, screen: SCREEN })}>
        {t(status === "connected" ? "connectManage" : "connectApp")}
      </button>
      {window_ && (
        <Over onClose={() => setWindow(null)}>
          <div className="m-modal m-connect-window" role="dialog" aria-label={t("connectTo", { name: window_.name })} onClick={(event) => event.stopPropagation()}>
            <div className="m-dialog-head">
              <h2>{t("connectTo", { name: window_.name })}</h2>
              <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setWindow(null)}><I.Close size={18} /></button>
            </div>
            <div className="m-connect-provider">
              {window_.icon_url && <Picture address={window_.icon_url} alt="" width={32} height={32} />}
              <span>
                <strong>{window_.name}</strong>
                {window_.is_connected && window_.connected_identity && <small className="m-dim">{t("connectedAs", { who: window_.connected_identity })}</small>}
                {window_.connected_context && <small className="m-dim">{window_.connected_context}</small>}
              </span>
              {window_.is_connected
                ? <button type="button" className="m-block-button m-block-danger" onClick={() => press(window_, false)}>{t("disconnectApp")}</button>
                : <button type="button" className="m-green" onClick={() => press(window_, true)}>{t("connectApp")}</button>}
            </div>
          </div>
        </Over>
      )}
    </>
  );
}
