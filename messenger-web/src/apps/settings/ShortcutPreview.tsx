// How a shortcut being made will show: on a desktop, in iOS or in Android — a
// global one in search and in the shortcuts menu, one on messages in a
// message's menu —, the name typed and the app's beside samples around them.
import { useState, type ReactNode } from "react";

import * as I from "../../icons";
import type { Word, Words } from "../../words";
import "./shortcut-preview.css";

type Kind = "global" | "message";
type Platform = "desktop" | "ios" | "android";
const PLATFORMS: [Platform, Word][] = [["desktop", "appPreviewDesktop"], ["ios", "appPreviewIos"], ["android", "appPreviewAndroid"]];

/** The app's mark beside its name, in the shortcut's color. */
const Mark = ({ tone = "app" }: { tone?: "app" | "green" | "purple" }) => <i className={`m-pv-mark m-pv-${tone}`} />;

/** A titled part of the preview: what it is, a line on it, and how it looks. */
function Shown({ title, about, children }: { title?: string; about?: string; children: ReactNode }) {
  return (
    <div className="m-pv-part">
      {title && <p className="m-pv-title">{title}</p>}
      {about && <p className="m-pv-about">{about}</p>}
      {children}
    </div>
  );
}

/** A phone's screen, its status dots at the top. */
const Phone = ({ children }: { children: ReactNode }) => (
  <div className="m-pv-box"><div className="m-pv-phone"><span className="m-pv-dots" aria-hidden="true"><b /><i /><i /></span>{children}</div></div>
);

function Global({ t, on, app, name, typed }: { t: Words; on: Platform; app: string; name: string; typed: string }) {
  const searchAbout = t("appShortcutSearchAbout");
  const menuAbout = t("appShortcutMenuAbout");
  if (on === "desktop") {
    return (
      <>
        <Shown title={t("appShortcutInSearch")} about={searchAbout}>
          <div className="m-pv-box m-pv-grey">
            <div className="m-pv-search">
              <span className="m-pv-field"><I.Search size={14} /><span /><I.Close size={12} /></span>
              <span><Mark /><b>{app}</b></span>
              <span><Mark /><b>{name}</b> <em>{app}</em></span>
              <span><I.Search size={12} /> {app}</span>
            </div>
          </div>
        </Shown>
        <Shown title={t("appShortcutInMenu")} about={menuAbout}>
          <div className="m-pv-box m-pv-desk">
            <span className="m-pv-side" />
            <div className="m-pv-menu">
              <span><Mark /><b>{name}</b></span>
              <span><Mark tone="green" /><b>{t("appPvFindMetrics")}</b> <em>{t("appPvMetricsBot")}</em></span>
              <span><Mark tone="purple" /><b>{t("appPvFileBug")}</b> <em>{t("appPvBugReporter")}</em></span>
            </div>
            <span className="m-pv-composer"><I.Workflow size={14} /></span>
          </div>
        </Shown>
      </>
    );
  }
  const ios = on === "ios";
  return (
    <>
      <Shown title={t("appShortcutInSearch")} about={searchAbout}>
        <Phone>
          <div className="m-pv-phone-search">
            <span className="m-pv-field">{ios ? <I.Search size={14} /> : <I.CaretLeft size={14} />} {t("appShortcutInSearch")}</span>
            {ios && <span className="m-pv-cancel">{t("cancel")}</span>}
          </div>
          <span className="m-pv-row"><I.Search size={14} /> {typed}</span>
          <span className="m-pv-row"><I.Workflow size={14} /> <b>{typed}</b> <em>{app}</em></span>
          <span className="m-pv-row"><I.Hash size={14} /> <b>{typed}</b></span>
        </Phone>
      </Shown>
      <Shown title={t("appShortcutInMenu")} about={menuAbout}>
        <Phone>
          <div className={ios ? "m-pv-phone-head m-pv-centered" : "m-pv-phone-head"}><I.Close size={16} /> <b>{t("appPvShortcuts")}</b></div>
          <span className="m-pv-row"><Mark /><b>{app}</b></span>
          <span className="m-pv-row m-pv-under">{typed}{ios && <I.CaretRight size={14} />}</span>
          <span className="m-pv-row"><Mark tone="green" /><b>{t("appPvMetricsBot")}</b></span>
        </Phone>
      </Shown>
    </>
  );
}

/** A message's menu on a phone, the shortcut after what every message offers. */
const PHONE_ROWS: [Word, ReactNode][] = [
  ["appPvMarkUnread", <I.Unreads key="unread" size={16} />], ["appPvRemindMe", <I.Clock key="remind" size={16} />], ["appPvStar", <I.Star key="star" size={16} />],
  ["appPvAddReaction", <I.Smile key="react" size={16} />], ["appPvShare", <I.Forward key="share" size={16} />], ["appPvCopyLinkTo", <I.External key="link" size={16} />],
  ["appPvCopyText", <I.Copy key="copy" size={16} />], ["appPvPin", <I.Pin key="pin" size={16} />],
];

function OnMessages({ t, on, app, name }: { t: Words; on: Platform; app: string; name: string }) {
  if (on === "desktop") {
    return (
      <Shown title={t("appShortcutMessage")} about={t("appShortcutMessageAbout")}>
        <div className="m-pv-box m-pv-message">
          <span className="m-pv-tools" aria-hidden="true"><I.Smile size={14} /><I.Thread size={14} /><I.Forward size={14} /><I.Bookmark size={14} /><I.Kebab size={14} /></span>
          <div className="m-pv-menu m-pv-message-menu">
            <span>{t("copyLink")}</span>
            <span>{t("appPvMarkUnread")}</span>
            <span className="m-pv-more">{t("appPvRemindAbout")}<I.CaretRight size={12} /></span>
            <span>{t("appPvPinHere")}</span>
            <hr />
            <span><Mark /><b>{name}</b> <em>{app}</em></span>
            <span>{t("appPvAddMessageShortcut")}</span>
          </div>
        </div>
      </Shown>
    );
  }
  return (
    <Shown>
      <div className="m-pv-sheet">
        <div className="m-pv-sheet-top">{on === "ios" ? <span className="m-pv-handle" /> : <span>{t("appPvSampleMessage")}</span>}</div>
        {PHONE_ROWS.map(([word, icon]) => <span key={word} className="m-pv-row">{icon} {t(word)}</span>)}
        <span className="m-pv-row m-pv-app-row"><Mark /> {name}<em>{app}</em></span>
      </div>
    </Shown>
  );
}

/** The preview of a shortcut's window, with its platforms' tabs where asked:
 * a desktop's shows the app's name until one is typed, a phone's what is typed. */
export function ShortcutPreview({ t, kind, app, name, tabs = false }: { t: Words; kind: Kind; app: string; name: string; tabs?: boolean }) {
  const shown = name || app;
  const [on, setOn] = useState<Platform>("desktop");
  const platform = tabs ? on : "desktop";
  return (
    <div className="m-pv" aria-hidden={!tabs || undefined}>
      {tabs && (
        <div className="m-tabs m-pv-tabs" role="tablist" aria-label={t("appShortcutPreview")}>
          {PLATFORMS.map(([platform, word]) => (
            <button key={platform} type="button" role="tab" aria-selected={on === platform} onClick={() => setOn(platform)}>{t(word)}</button>
          ))}
        </div>
      )}
      <div aria-hidden="true">
        {kind === "global" ? <Global t={t} on={platform} app={app} name={shown} typed={name} /> : <OnMessages t={t} on={platform} app={app} name={shown} />}
      </div>
    </div>
  );
}
