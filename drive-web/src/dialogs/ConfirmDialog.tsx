// A question before something is done: what will be, and the button that
// does it, red where it can't be taken back.
import { useState, type ReactNode } from "react";
import { t } from "../i18n";
import { useDrive } from "../state";
import { Dialog } from "./Dialog";

type ConfirmProps = { title: string; children: ReactNode; action: string; danger?: boolean; onConfirm: () => Promise<unknown> | void };

export function ConfirmDialog({ title, children, action, danger = false, onConfirm }: ConfirmProps) {
  const { closeDialog, fail } = useDrive();
  const [busy, setBusy] = useState(false);
  const run = async () => {
    setBusy(true);
    try {
      await onConfirm();
      closeDialog();
    } catch (error) {
      fail(error);
      setBusy(false);
    }
  };
  return (
    <Dialog
      title={title}
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>
            {t("dialog.cancel")}
          </button>
          <button className={`pill-button ${danger ? "danger" : "primary"}`} disabled={busy} onClick={() => void run()}>
            {action}
          </button>
        </>
      }
    >
      <p className="dialog-text">{children}</p>
    </Dialog>
  );
}
