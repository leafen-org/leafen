// A link's preview under its message, as Slack's unfurl: a card with the
// page's title (its link), description, site's icon and name, and its
// picture on the right — on a hover over it, a larger card above with the
// picture at its size, as Slack's; on the writer's own message a ✕ that
// asks first ("미리보기를 제거할까요?") and removes it.
import type { Entity } from "./WorkObject";
import { unfurledInto } from "./kit/MessageKit";
import { useContext, useState, type SyntheticEvent } from "react";

import { serverPath } from "@leafen/shared-web/serverOrigin";

import { Confirm } from "./Confirm";
import * as I from "./icons";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";
import { useMyPref } from "./myPrefs";

export type Preview = { id: number; url: string; link: string; title: string; text: string; site: string; icon?: string; image?: string;
  // A Work Object an app unfurled the link as, and the app (WorkObject.tsx).
  entity?: Entity; app?: string };

/** A preview's picture: the server's own signed address for the outside
 * one (a path on it, kept to the server the screens talk to), or none. */
function picture(value: unknown): string | undefined {
  if (typeof value !== "string" || !value) return undefined;
  return value.startsWith("/") ? serverPath(value) : value;
}

// A picture the server would not carry (an SVG icon) leaves its place empty.
const hideBroken = (event: SyntheticEvent<HTMLImageElement>) => {
  event.currentTarget.style.display = "none";
};

/** A message's link previews, from Slack's unfurl attachments. */
export function previewsOf(attachments: unknown): Preview[] | undefined {
  if (!Array.isArray(attachments)) return undefined;
  const found = (attachments as Record<string, unknown>[])
    .filter((one) => typeof one?.from_url === "string" && !unfurledInto(one))
    .map((one) => ({
      id: Number(one.id ?? 0),
      url: String(one.from_url),
      link: String(one.title_link ?? one.from_url),
      title: String(one.title ?? ""),
      text: String(one.text ?? ""),
      site: String(one.service_name ?? ""),
      icon: picture(one.service_icon),
      image: picture(one.thumb_url),
      ...(one.entity ? { entity: one.entity as Entity, app: String(one.app_id ?? "") } : {}),
    }));
  return found.length > 0 ? found : undefined;
}

export function LinkCards(props: { t: Words; previews: Preview[]; mine: boolean; me: string; onRemove: (id: number, block: boolean) => void }) {
  const { t } = props;
  const [asking, setAsking] = useState<number | null>(null);
  // An administrator blocks the website's previews too, if they like.
  const admin = Boolean(useContext(PeopleContext).users[props.me]?.is_admin);
  const [block, setBlock] = useState(false);
  // 환경설정 › 메시지 및 미디어: linked websites' words and pictures (each on as it comes).
  const words = useMyPref("link_previews") !== "false";
  const pictures = useMyPref("link_images") !== "false";
  if (!words && !pictures) return null;
  return (
    <>
      {props.previews.filter((preview) => words || preview.image).map((preview) => (
        <div key={preview.id} className="m-link-card">
          {words && <div className="m-link-card-words">
            {preview.title && (
              <a className="m-link-card-title" href={preview.link} target="_blank" rel="noreferrer noopener">
                {preview.title}
              </a>
            )}
            {preview.text && <p className="m-link-card-text">{preview.text}</p>}
            <span className="m-link-card-site">
              {preview.icon && <img src={preview.icon} alt="" width={16} height={16} referrerPolicy="no-referrer" onError={hideBroken} />}
              {preview.site}
            </span>
          </div>}
          {pictures && preview.image && (
            <span className="m-link-card-picture">
              <img className="m-link-card-image" src={preview.image} alt="" referrerPolicy="no-referrer" loading="lazy" onError={hideBroken} />
              <span className="m-link-card-pop" aria-hidden="true">
                {preview.title && <strong>{preview.title}</strong>}
                {preview.text && <span className="m-link-card-text">{preview.text}</span>}
                <span className="m-link-card-site">
                  {preview.icon && <img src={preview.icon} alt="" width={16} height={16} referrerPolicy="no-referrer" onError={hideBroken} />}
                  {preview.site}
                </span>
                <img className="m-link-card-big" src={preview.image} alt="" referrerPolicy="no-referrer" />
              </span>
            </span>
          )}
          {props.mine && (
            <button type="button" className="m-link-card-remove" aria-label={t("removePreview")} title={t("removePreview")} onClick={() => setAsking(preview.id)}>
              <I.Close size={14} />
            </button>
          )}
        </div>
      ))}
      {asking !== null && (
        <Confirm
          t={t}
          title={t("removePreviewTitle")}
          yes={t(block ? "removeAndBlock" : "removePreviewYes")}
          danger
          onClose={() => (setAsking(null), setBlock(false))}
          onYes={() => {
            props.onRemove(asking, admin && block);
            setAsking(null);
            setBlock(false);
          }}
        >
          {admin && (
            <label className="m-setting-tick">
              <input type="checkbox" checked={block} onChange={(event) => setBlock(event.target.checked)} />
              <span>{t("blockPreviews", { site: props.previews.find((one) => one.id === asking)?.site ?? "" })}</span>
            </label>
          )}
        </Confirm>
      )}
    </>
  );
}
