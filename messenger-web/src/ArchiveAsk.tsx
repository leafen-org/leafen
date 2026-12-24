// Asking before a channel is archived, wherever it is asked from: what goes
// with it for everyone, and that it can be brought back.
import { callMethod } from "./api";
import { Confirm } from "./Confirm";
import { broadcast } from "./liveBus";
import type { Words } from "./words";

export function ArchiveAsk({ t, channel, onClose, onArchived, onRefused }: {
  t: Words; channel: string; onClose: () => void; onArchived?: () => void;
  // Why it wasn't, where the window under it says so; else it is said over the screen.
  onRefused?: (why: string) => void;
}) {
  return (
    <Confirm
      t={t}
      title={t("archiveTitle")}
      yes={t("archiveYes")}
      danger
      roomy
      onClose={onClose}
      onYes={async () => {
        onClose();
        const answer = await callMethod("conversations.archive", { channel });
        if (answer.ok) onArchived?.();
        else if (onRefused) onRefused(answer.error);
        else broadcast({ type: "refused", why: answer.error, detail: "" });
      }}
    >
      <div className="m-confirm-body">
        <p>{t("archiveHelp1")}</p>
        <ul>
          <li>{t("archiveHelp2")}</li>
          <li>{t("archiveHelp3")}</li>
          <li>{t("archiveHelp4")}</li>
        </ul>
        <p>{t("archiveHelp5")}</p>
      </div>
    </Confirm>
  );
}
