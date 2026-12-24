// The notices over the page's foot, with their actions.
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";

export function Toasts() {
  const { toasts, dismiss, runToast } = useDrive();
  // While a share window stays open, its notices come at its foot: on its middle, their foot 4 past its lower edge. A shared drive's
  // settings tell theirs at the page's foot.
  const open = toasts.length ? document.querySelector(".share-window:not(:has(.drive-settings))")?.getBoundingClientRect() : undefined;
  const at = open ? { left: open.left + open.width / 2, top: open.bottom + 4 } : null;
  // Read out over what is being read, so the words read are not cut off.
  return (
    <div className={`toasts${at ? " at-window" : ""}`} style={at ?? undefined} role="status" aria-live="assertive">
      {toasts.map((toast) => (
        <div key={toast.id} className="toast">
          <span className="grow">{toast.text}</span>
          {toast.actions?.map((action) => (
            <button
              key={action.label}
              className="toast-action"
              onClick={() => runToast(toast, action)}
            >
              {action.label}
            </button>
          ))}
          <button className="icon-button small on-dark" aria-label={t("toast.dismiss")} onClick={() => dismiss(toast.id)}>
            <Icon name="close" size={16} />
          </button>
        </div>
      ))}
    </div>
  );
}
