// The messages 환경설정 › 메시지 및 미디어 shows as examples, as Slack's:
// Meg's greeting under the names, Slackbot's "좋습니다!" under the theme
// (clean or compact), and Marcel's message under one-click reactions, with
// a message's tools over it, the three first. Each in a box, drawn as the
// conversation draws a message, at the time it is now.
import type { ReactNode } from "react";

import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { clockShape } from "./myPrefs";
import { serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { Avatar } from "./ui";
import type { Words } from "./words";

function Sample(o: { language: string; who: string; picture?: ReactNode; compact?: boolean; children: ReactNode; over?: ReactNode }) {
  const at = new Intl.DateTimeFormat(o.language, clockShape()).format(new Date());
  return (
    <div className={`m-pref-example${o.compact ? " m-compact-theme" : ""}`} aria-hidden="true">
      <div className="m-message">
        {o.picture ?? <Avatar name={o.who} size={36} />}
        <div>
          <span className="m-sender">{o.who}</span>
          <span className="m-time">{at}</span>
          <div className="m-text">{o.children}</div>
        </div>
        {o.over}
      </div>
    </div>
  );
}

/** Under the names: Meg says hello, naming herself; under it, where one's
 * own names are changed. */
export function NamesExample({ t, language, me }: { t: Words; language: string; me: string }) {
  const [before, after = ""] = t("prefNamesSample", { name: "\u0000" }).split("\u0000");
  const [lead, tail = ""] = t("prefNamesHint2", { profile: "\u0000" }).split("\u0000");
  return (
    <>
      <p className="m-preferences-note">{t("prefQuickExample")}</p>
      <Sample language={language} who="Meg">
        {before}<span className="m-mention">@Meg</span>{after}
      </Sample>
      <p className="m-pref-after">
        {lead}<button type="button" className="m-link-button" onClick={() => broadcast({ type: "open_profile", user: me })}>{t("prefMyProfile")}</button>{tail}
      </p>
    </>
  );
}

/** Under the theme: Slackbot's word, drawn clean or compact. */
export function ThemeExample({ t, language, compact }: { t: Words; language: string; compact: boolean }) {
  return (
    <>
      <p className="m-preferences-note">{t("prefQuickExample")}</p>
      <Sample language={language} who="Slackbot" compact={compact}
        picture={<img className="m-avatar m-app-avatar" src={serviceIconUrl("messenger", 72)} width={36} height={36} alt="" />}>
        {t("prefThemeSample")}
      </Sample>
    </>
  );
}

/** Under one-click reactions: Marcel's message with the message's tools
 * over it, the three first. */
export function ReactionsExample({ t, language, quick }: { t: Words; language: string; quick: string[] }) {
  return (
    <Sample language={language} who="Marcel" over={(
      <div className="m-pref-tools">
        {quick.map((name, at) => <span key={`${at}-${name}`}><EmojiFace name={name} /></span>)}
        <span><I.Smile size={16} /></span>
        <span><I.Thread size={16} /></span>
        <span><I.Forward size={16} /></span>
        <span><I.Bookmark size={16} /></span>
        <span><I.Kebab size={16} /></span>
      </div>
    )}>
      {t("prefReactionsSample")}
    </Sample>
  );
}
