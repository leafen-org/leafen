/**
 * A group's window lists the reader first, then everyone else in the order
 * they went into the group, as the server keeps them — a workspace group's
 * and an organization group's alike, whoever was added last.
 */
export function groupMembersReaderFirst<Member extends { userId: string }>(members: readonly Member[], readerId: string): Member[] {
  const reader = members.filter((member) => member.userId === readerId);
  return reader.length ? [...reader, ...members.filter((member) => member.userId !== readerId)] : [...members];
}
