import type { NativeComment } from "@/lib/commentService";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { canManageNativeWorkspace } from "@/lib/nativeWorkspaceRolePolicy";

/** What the reader may do to one comment beyond reading and reacting to it. */
export type CommentPowers = {
  /** Keep a state of their own of its thread — unread, its replies' notices off — and copy its address: whoever has an account here, not a web link's visitor (visitorDiscussions.ts). */
  keep: boolean;
  /** Change its words and take its files out of it: its writer's alone. */
  edit: boolean;
  /** Delete it: its writer's, or the workspace owner's. */
  remove: boolean;
};

/**
 * Who may change what of a comment, as the server answers it
 * (comment_policy.go) and: its words and files are its writer's
 * alone — the workspace's owner is offered no file's delete from
 * another's comment —
 * and deleting it is its writer's or the workspace owner's, at any role that
 * may comment there; a member with full access, the page's maker too, can't
 * delete another's. An open suggestion's thread goes when it is settled.
 */
export function useCommentPowers(comment: NativeComment, { userId, canComment, openSuggestion = false }: {
  userId: string;
  canComment: boolean;
  openSuggestion?: boolean;
}): CommentPowers {
  const workspaceOwner = useProductPagesSelect((pages) => {
    const workspace = pages?.workspaces?.find((each) => each.id === comment.workspaceId);
    return workspace ? canManageNativeWorkspace(workspace) : false;
  });
  const able = canComment && !openSuggestion;
  const own = comment.authorId === userId;
  return { keep: userId !== "", edit: able && own, remove: able && (own || workspaceOwner) };
}
