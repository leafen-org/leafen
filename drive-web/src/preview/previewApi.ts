// What the preview asks of the drive beyond the file itself: an archive's
// contents, and the comments on it — Google Drive API v3's, with whom one
// is given to and which of them the person is told of.
import { call, query, type DriveUser } from "../api";

/** An entry of an archive, by its path in it. */
export type ArchiveEntry = { path: string; folder: boolean; size?: string; modifiedTime?: string };

export type DriveReply = {
  id: string; author: DriveUser; content: string; createdTime: string; action?: "resolve" | "reopen"; assigneeEmailAddress?: string;
};
export type DriveComment = {
  id: string; author: DriveUser; content: string; createdTime: string; modifiedTime: string; resolved: boolean; anchor?: string;
  quotedFileContent?: { mimeType: string; value: string }; assigneeEmailAddress?: string; replies?: DriveReply[];
};
const REPLY_FIELDS = "id,author(displayName,emailAddress,me),content,createdTime,action,assigneeEmailAddress";
const COMMENT_FIELDS = `id,author(displayName,emailAddress,me),content,createdTime,modifiedTime,resolved,anchor,quotedFileContent,assigneeEmailAddress,replies(${REPLY_FIELDS})`;
/** Which comments on a file the person is told of: all, those that concern them, none. */
export type CommentLevel = "all" | "mine" | "none";

export const previewApi = {
  /** What a ZIP or a tar holds, read without unpacking it. */
  archiveContents: (id: string) => call<{ entries: ArchiveEntry[]; incomplete: boolean }>(`/drive/v3/files/${encodeURIComponent(id)}/archive`),

  comments: (id: string) =>
    call<{ comments: DriveComment[] }>(`/drive/v3/files/${encodeURIComponent(id)}/comments${query({ fields: `comments(${COMMENT_FIELDS})` })}`).then((answer) => answer.comments),
  createComment: (id: string, comment: { content: string; anchor?: string; quotedFileContent?: { mimeType: string; value: string }; assigneeEmailAddress?: string }) =>
    call<DriveComment>(`/drive/v3/files/${encodeURIComponent(id)}/comments${query({ fields: COMMENT_FIELDS })}`, { method: "POST", body: JSON.stringify(comment) }),
  updateComment: (id: string, comment: string, content: string) =>
    call<DriveComment>(`/drive/v3/files/${encodeURIComponent(id)}/comments/${encodeURIComponent(comment)}${query({ fields: COMMENT_FIELDS })}`, {
      method: "PATCH",
      body: JSON.stringify({ content }),
    }),
  deleteComment: (id: string, comment: string) =>
    call<void>(`/drive/v3/files/${encodeURIComponent(id)}/comments/${encodeURIComponent(comment)}`, { method: "DELETE" }),
  reply: (id: string, comment: string, reply: { content?: string; action?: "resolve" | "reopen"; assigneeEmailAddress?: string }) =>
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
  commentLevel: (id: string) => call<{ level: CommentLevel }>(`/drive/v3/files/${encodeURIComponent(id)}/commentNotifications`),
  setCommentLevel: (id: string, level: CommentLevel) =>
    call<{ level: CommentLevel }>(`/drive/v3/files/${encodeURIComponent(id)}/commentNotifications`, { method: "PATCH", body: JSON.stringify({ level }) }),
};
