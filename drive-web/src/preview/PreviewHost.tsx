// The preview over the page, where the page opened one (store.ts).
import { Preview } from "./Preview";
import { useKeyboardBack } from "../shell/keyboardPlace";
import { besides, closePreview, previewedApproval, previewStepped, stepPreview, usePreviewed } from "./store";

export function PreviewHost() {
  const id = usePreviewed();
  return id ? <Over id={id} /> : null;
}

/** Closed, the keyboard goes back to the item it was opened from, whichever its arrows went on to. */
function Over({ id }: { id: string }) {
  useKeyboardBack();
  const step = (by: 1 | -1) => (besides(by) ? () => stepPreview(by) : null);
  return <Preview id={id} approval={previewedApproval()} stepped={previewStepped()} onClose={closePreview} previous={step(-1)} next={step(1)} />;
}
