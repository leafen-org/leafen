// What a channel shows in its messages' place while a bundle is made in it
// (setting.ts): its three kinds of part, "#채널 설정", that the reader will
// hear when it is ready, and "확인" to go on meanwhile. The window that adds
// one opens from here too, as a channel's places ask for it ("템플릿 선택",
// "채널에 템플릿 추가").
import { lazy, Suspense, useState } from "react";

import * as I from "../icons";
import { useLive } from "../liveBus";
import { AT, ChannelWordsOf } from "../channelMark";
import type { Words } from "../words";
import { settingUp, type Setting } from "./setting";
import "./setting.css";

const ChannelTemplates = lazy(() => import("./ChannelTemplates"));

export function SettingUp(props: { t: Words; channel: string; name: string; state: Setting }) {
  const { t } = props;
  if (props.state === "done") {
    return (
      <div className="m-ct-setting" role="status">
        <span className="m-ct-setting-done" aria-hidden="true"><I.Check size={32} /></span>
        <h2><I.CheckCircle size={18} /> <ChannelWordsOf id={props.channel} said={t("ctReadyNow", { channel: `#${AT}` })} name={props.name} size={18} /></h2>
      </div>
    );
  }
  return (
    <div className="m-ct-setting" role="status">
      <div className="m-ct-setting-marks" aria-hidden="true"><I.Canvas size={32} /><I.Workflow size={44} /><I.ListTable size={32} /></div>
      <h2><ChannelWordsOf id={props.channel} said={t("ctSettingUp", { channel: `#${AT}` })} name={props.name} size={18} /></h2>
      <p>{t("ctToldWhenReady")}</p>
      <button type="button" className="m-outline" onClick={() => settingUp(props.channel, "")}>{t("ctOk")}</button>
    </div>
  );
}

/** The window that adds a bundle to a channel, opened as asked
 * ({type: "open_channel_templates", channel}). */
export function TemplatesHere(props: { t: Words; language: string; channel: string; name: string }) {
  const [open, setOpen] = useState(false);
  useLive((event) => {
    if (event.type === "open_channel_templates" && event.channel === props.channel) setOpen(true);
  });
  if (!open) return null;
  return (
    <Suspense fallback={null}>
      <ChannelTemplates t={props.t} language={props.language} channel={props.channel} name={props.name} onClose={() => setOpen(false)} />
    </Suspense>
  );
}
