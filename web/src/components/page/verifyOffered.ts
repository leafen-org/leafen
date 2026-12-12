import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { useSidebarLayout } from "@/components/shell/AppShell";

/**
 * Whether a head offers "인증 추가" — a page's, a full-page database's, an
 * inline database opened alone, a database page's: not on
 * a touch screen, and not to the workspace's guest, who may edit
 * what is shared with them but verifies nothing.
 * A head that doesn't say its workspace is the reader's open one's.
 */
export function useVerifyOffered(workspaceId?: string): boolean {
  const { touch } = useSidebarLayout(true);
  const guest = useReaderGuest(workspaceId);
  return !touch && !guest;
}

/**
 * Whether a phone's "…" sheet offers the head's "인증 추가 ›" among its head
 * rows, for the workspace's people and not
 * for a guest.
 */
export function useVerifyOfferedInSheet(workspaceId?: string): boolean {
  const { phone } = useSidebarLayout(true);
  const guest = useReaderGuest(workspaceId);
  return phone && !guest;
}

// Called on every render, before the screen's kind is read into the answer: a
// touch screen that crosses the phone line (a fold opened or closed, a tablet's
// split view) changes `touch` or `phone` between renders, and a hook called
// only on one side of `&&` changes the hooks' order and breaks the page.
function useReaderGuest(workspaceId?: string) {
  return useProductPagesSelect((pages) => {
    const reading = workspaceId ?? pages?.workspaceId;
    return pages?.workspaces?.find(({ id }) => id === reading)?.guest === true;
  });
}
