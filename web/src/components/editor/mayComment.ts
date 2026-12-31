import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";

/**
 * Whether the person may comment on the page an editor shows: the one answer
 * by which its lines' ends, blocks' menus, pictures' tools and chosen words,
 * and ⌘⇧M on them, offer a comment and a reaction. Someone who only reads the
 * page is offered neither, nor is anyone in the trash.
 */
export function mayComment({ session, database, readOnly }: Pick<NativeEditorGraphAdapter, "session" | "database" | "readOnly">) {
  return Boolean(session) && (database.canComment ?? !readOnly);
}
