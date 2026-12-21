// The window before the reader's first huddle begun in a thread, as Slack's:
// the message as where the huddle starts, and who in the channel may join —
// "허들 시작" begins it at once, with no window before joining. Shown once
// on this device for each person; from then on the usual window comes.
import { Confirm } from "../Confirm";
import * as I from "../icons";
import { keep, kept } from "../kept";
import type { Words } from "../words";

const SEEN = "huddle-thread-intro";

/** Whether the reader's next huddle in a thread is their first here, which
 * it no longer is once asked. */
export function firstInThread(): boolean {
  if (kept(SEEN)) return false;
  keep(SEEN, "seen");
  return true;
}

export function ThreadIntro(props: { t: Words; channel: string; count: number; onClose: () => void; onStart: () => void }) {
  const { t } = props;
  return (
    <Confirm t={t} title={t("huddleThreadIntroTitle")} yes={t("huddleStart")} onClose={props.onClose} onYes={props.onStart}>
      <div className="m-huddle-intro-art" aria-hidden="true"><I.Headphones size={48} /></div>
      <p>{t("huddleThreadIntroBody", { channel: props.channel, count: props.count })}</p>
    </Confirm>
  );
}
