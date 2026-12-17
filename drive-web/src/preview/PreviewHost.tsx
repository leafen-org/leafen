// The preview over the page, where the page opened one (store.ts).
import { Preview } from "./Preview";
import { besides, closePreview, previewedApproval, stepPreview, usePreviewed } from "./store";

export function PreviewHost() {
  const id = usePreviewed();
  if (!id) return null;
  return <Preview id={id} approval={previewedApproval()} onClose={closePreview} previous={besides(-1) ? () => stepPreview(-1) : null} next={besides(1) ? () => stepPreview(1) : null} />;
}
