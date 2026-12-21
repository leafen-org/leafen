// A link's preview under its message, as Slack's unfurl: a card with the
// page's title (its link), description, site's icon and name, and its
// picture on the right — on a hover over it, a larger card above with the
// picture at its size, as Slack's; on the writer's own message a ✕ that
// asks first ("미리보기를 제거할까요?") and removes it.
import type { Entity } from "./WorkObject";
import { unfurledInto } from "./kit/MessageKit";
import { useContext, useState, type SyntheticEvent } from "react";

import { Confirm } from "./Confirm";
import * as I from "./icons";
import { Picture } from "./OutsidePicture";
import { SelectField } from "./SelectField";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";
import { useMyPref } from "./myPrefs";
import { linkTarget } from "./mrkdwn";

export type Preview = { id: number; url: string; link: string; title: string; text: string; site: string; icon?: string; image?: string;
  // A Work Object an app unfurled the link as, and the app (WorkObject.tsx).
  entity?: Entity; app?: string };

/** A preview's picture: where the server shows a page's own, or what an app
 * or another server named. */
const picture = (value: unknown) => (typeof value === "string" && value ? value : undefined);

/** The website a link is at. */
function hostOf(link: string): string {
  try {
    return new URL(link).host;
  } catch {
    return link;
  }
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

/** What an administrator blocks with a preview they remove: its website's, or its own link's. */
export type PreviewBlock = "" | "site" | "link";

export function LinkCards(props: { t: Words; previews: Preview[]; mine: boolean; me: string; onRemove: (id: number, block: PreviewBlock) => void }) {
  const { t } = props;
  const [asking, setAsking] = useState<number | null>(null);
  // An administrator blocks the website's previews too, if they like.
  const admin = Boolean(useContext(PeopleContext).users[props.me]?.is_admin);
  const [blocking, setBlocking] = useState(false);
  const [block, setBlock] = useState<PreviewBlock>("");
  const shut = () => (setAsking(null), setBlocking(false), setBlock(""));
  // 환경설정 › 메시지 및 미디어: linked websites' words and pictures (each on as it comes).
  const words = useMyPref("link_previews") !== "false";
  const pictures = useMyPref("link_images") !== "false";
  if (!words && !pictures) return null;
  return (
    <>
      {props.previews.filter((preview) => words || preview.image).map((preview) => (
        <div key={preview.id} className="m-link-card">
          {words && <div className="m-link-card-words">
            {preview.title && (linkTarget(preview.link) ? (
              <a className="m-link-card-title" href={linkTarget(preview.link)!} target="_blank" rel="noreferrer noopener">
                {preview.title}
              </a>
            ) : <span className="m-link-card-title">{preview.title}</span>)}
            {preview.text && <p className="m-link-card-text">{preview.text}</p>}
            <span className="m-link-card-site">
              {preview.icon && <Picture address={preview.icon} alt="" width={16} height={16} onError={hideBroken} />}
              {preview.site}
            </span>
          </div>}
          {pictures && preview.image && (
            <span className="m-link-card-picture">
              <Picture className="m-link-card-image" address={preview.image} alt="" loading="lazy" onError={hideBroken} />
              <span className="m-link-card-pop" aria-hidden="true">
                {preview.title && <strong>{preview.title}</strong>}
                {preview.text && <span className="m-link-card-text">{preview.text}</span>}
                <span className="m-link-card-site">
                  {preview.icon && <Picture address={preview.icon} alt="" width={16} height={16} onError={hideBroken} />}
                  {preview.site}
                </span>
                <Picture className="m-link-card-big" address={preview.image} alt="" />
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
          yes={t("removePreviewYes")}
          off={blocking && !block}
          danger
          onClose={shut}
          onYes={() => {
            props.onRemove(asking, admin && blocking ? block : "");
            shut();
          }}
        >
          {admin && (
            <>
              <label className="m-setting-tick">
                <input type="checkbox" checked={blocking} onChange={(event) => setBlocking(event.target.checked)} />
                <span>{t("blockPreviewsToo")}</span>
              </label>
              {blocking && (
                <SelectField label={t("blockPreviewsToo")} placeholder={t("blockPreviewsPick")} value={block} onChange={(value) => setBlock(value as PreviewBlock)} options={[
                  { value: "site", label: t("blockPreviewsSite", { site: hostOf(props.previews.find((one) => one.id === asking)?.url ?? "") }) },
                  { value: "link", label: t("blockPreviewsLink") },
                ]} />
              )}
            </>
          )}
        </Confirm>
      )}
    </>
  );
}
