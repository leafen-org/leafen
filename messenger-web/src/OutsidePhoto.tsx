// "외부 사람들에게 표시되는 프로필 사진" in "내 프로필 편집", as Slack's: ticked,
// people of other organizations are shown a photo of its own, put there by
// the photo's window; until there is one they are shown the profile's. One
// in no conversation with another organization is told so under it.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import type { Words } from "./words";

export function OutsidePhotoField(o: { t: Words; photo?: string; on: boolean; onChange: (on: boolean) => void; onPhoto: () => void }) {
  const { t } = o;
  const talks = useOutsideTalks(o.on);
  return (
    <div className="m-profile-field">
      <span className="m-field-label">{t("outsidePhoto")}</span>
      <label className="m-card-check">
        <input type="checkbox" checked={o.on} onChange={(event) => o.onChange(event.target.checked)} />
        <span>{t("outsidePhotoUse")}</span>
      </label>
      {o.on && (
        <div className="m-outside-photo">
          <div className="m-outside-words">
            <p className="m-field-help">{t(o.photo ? "outsidePhotoShown" : "outsidePhotoUntil")}</p>
            {talks === false && <p className="m-field-help m-outside-none">{t("outsideNoTalks")}</p>}
          </div>
          <div className="m-profile-edit-photo">
            {o.photo && <img src={o.photo} width={192} height={192} alt="" />}
            <button type="button" className="m-outline" onClick={o.onPhoto}>{t("uploadPhoto")}</button>
          </div>
        </div>
      )}
    </div>
  );
}

const KINDS = "public_channel,private_channel,mpim,im";

// Whether the reader is in a conversation shared with another organization —
// a channel or someone's direct message —, read once the box is ticked; null
// until it is known.
function useOutsideTalks(on: boolean): boolean | null {
  const [talks, setTalks] = useState<boolean | null>(null);
  useEffect(() => {
    if (!on || talks !== null) return;
    let alive = true;
    void (async () => {
      let cursor = "";
      for (let page = 0; page < 20; page++) {
        const answer = await callMethod("users.conversations", { types: KINDS, exclude_archived: "true", limit: "999", ...(cursor ? { cursor } : {}) });
        if (!alive || !answer.ok) return;
        const channels = (answer.channels ?? []) as { is_ext_shared?: boolean }[];
        if (channels.some((one) => one.is_ext_shared)) return setTalks(true);
        cursor = (answer.response_metadata as { next_cursor?: string } | undefined)?.next_cursor ?? "";
        if (!cursor) return setTalks(false);
      }
    })();
    return () => {
      alive = false;
    };
  }, [on, talks]);
  return talks;
}
