// What the preview asks of the drive beyond the file itself: an archive's
// contents, and the comments on it — Google Drive API v3's, with whom one
// is given to and which of them the person is told of, as the drive's
// contract has them (contracts/drive-comments-wire.json).
import { call, query, type DriveUser } from "../api";
import type { Comment, CommentBody, CommentList, CommentNotifications, Reply } from "../commentsWire.generated";
import type { ArchiveContents } from "../previewWire.generated";

export type { ArchiveEntry } from "../previewWire.generated";

/** A reply, with the fields the preview asks for of it (REPLY_FIELDS). */
export type DriveReply = Pick<Reply, "id" | "content" | "createdTime" | "action" | "assigneeEmailAddress"> & { author: DriveUser };
/** A comment, with the fields the preview asks for of it (COMMENT_FIELDS). */
export type DriveComment = Pick<Comment, "id" | "content" | "createdTime" | "modifiedTime" | "resolved" | "anchor" | "quotedFileContent" | "assigneeEmailAddress">
  & { author: DriveUser; replies?: DriveReply[] };
const REPLY_FIELDS = "id,author(displayName,emailAddress,me),content,createdTime,action,assigneeEmailAddress";
const COMMENT_FIELDS = `id,author(displayName,emailAddress,me),content,createdTime,modifiedTime,resolved,anchor,quotedFileContent,assigneeEmailAddress,replies(${REPLY_FIELDS})`;
/** A file's comments, with the fields asked for of each. */
type Comments = Partial<Omit<CommentList, "comments">> & { comments: DriveComment[] };
/** Which comments on a file the person is told of: all, those that concern them, none. */
export type CommentLevel = CommentNotifications["level"];

export const previewApi = {
  /** What a ZIP or a tar holds, read without unpacking it. */
  archiveContents: (id: string) => call<ArchiveContents>(`/drive/v3/files/${encodeURIComponent(id)}/archive`),

  /**
   * All of a file's comments: a page after another for as long as the server says there are more — it pages them for whoever
   * has only the link, a page bounded as any list of theirs is, and gives them at once to one signed in.
   */
  comments: async (id: string) => {
    const all: DriveComment[] = [];
    for (let pageToken: string | undefined; ;) {
      const answer = await call<Comments>(`/drive/v3/files/${encodeURIComponent(id)}/comments${query({ fields: `nextPageToken,comments(${COMMENT_FIELDS})`, pageToken })}`);
      all.push(...(answer.comments ?? []));
      if (!answer.nextPageToken || answer.nextPageToken === pageToken) return all;
      pageToken = answer.nextPageToken;
    }
  },
  createComment: (id: string, comment: Pick<CommentBody, "anchor" | "quotedFileContent" | "assigneeEmailAddress"> & { content: string }) =>
    call<DriveComment>(`/drive/v3/files/${encodeURIComponent(id)}/comments${query({ fields: COMMENT_FIELDS })}`, { method: "POST", body: JSON.stringify(comment) }),
  updateComment: (id: string, comment: string, content: string) =>
    call<DriveComment>(`/drive/v3/files/${encodeURIComponent(id)}/comments/${encodeURIComponent(comment)}${query({ fields: COMMENT_FIELDS })}`, {
      method: "PATCH",
      body: JSON.stringify({ content }),
    }),
  deleteComment: (id: string, comment: string) =>
    call<void>(`/drive/v3/files/${encodeURIComponent(id)}/comments/${encodeURIComponent(comment)}`, { method: "DELETE" }),
  reply: (id: string, comment: string, reply: Pick<CommentBody, "content" | "action" | "assigneeEmailAddress">) =>
    call<DriveReply>(`/drive/v3/files/${encodeURIComponent(id)}/comments/${encodeURIComponent(comment)}/replies${query({ fields: REPLY_FIELDS })}`, {
      method: "POST",
      body: JSON.stringify(reply),
    }),
  updateReply: (id: string, comment: string, reply: string, content: string) =>
    call<DriveReply>(`/drive/v3/files/${encodeURIComponent(id)}/comments/${encodeURIComponent(comment)}/replies/${encodeURIComponent(reply)}${query({ fields: "id" })}`, {
      method: "PATCH",
      body: JSON.stringify({ content }),
    }),
  deleteReply: (id: string, comment: string, reply: string) =>
    call<void>(`/drive/v3/files/${encodeURIComponent(id)}/comments/${encodeURIComponent(comment)}/replies/${encodeURIComponent(reply)}`, { method: "DELETE" }),
  commentLevel: (id: string) => call<CommentNotifications>(`/drive/v3/files/${encodeURIComponent(id)}/commentNotifications`),
  setCommentLevel: (id: string, level: CommentLevel) =>
    call<CommentNotifications>(`/drive/v3/files/${encodeURIComponent(id)}/commentNotifications`, { method: "PATCH", body: JSON.stringify({ level }) }),
};
