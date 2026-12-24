// A change another screen made, brought in by the shared document.
import { ySyncPluginKey } from "y-prosemirror";

export const isRemote = (transaction: { getMeta: (key: typeof ySyncPluginKey) => unknown }): boolean =>
  (transaction.getMeta(ySyncPluginKey) as { isChangeOrigin?: boolean } | undefined)?.isChangeOrigin === true;
