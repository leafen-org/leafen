// A letter opened before it is known whom the item is shared with: its window
// comes with the press, its subject and message to be written meanwhile, and
// the people in it once the drive has said who they are.
import { useEffect, useState } from "react";
import { api, type Permission } from "../api";
import { useDrive } from "../state";
import { LetterPage } from "./Letter";

export function LetterFor({ item, title, inDrive, only }: {
  item: { id: string; name: string }; title: string; inDrive?: boolean; /** The addresses of those it goes to; everyone who has the item unless said. */ only?: string[];
}) {
  const { closeDialog, fail } = useDrive();
  const [people, setPeople] = useState<Permission[] | null>(null);
  useEffect(() => {
    let live = true;
    api.permissions(item.id).then(
      ({ permissions }) => live && setPeople(permissions.filter((perm) => !perm.pendingInvite && (!only || only.includes(perm.emailAddress ?? "")))),
      (error: unknown) => live && (closeDialog(), fail(error)),
    );
    return () => {
      live = false;
    };
  }, [item.id]); // eslint-disable-line react-hooks/exhaustive-deps
  return <LetterPage item={item} people={people} title={title} inDrive={inDrive} />;
}
