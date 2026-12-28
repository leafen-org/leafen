import { startNativeEditorCommand } from "@/components/editor/nativeEditorUndoOwner";
import { nativeEditorScope } from "@/components/editor/nativeEditorUndoScopes";
import { readDatabaseRowPage, setDatabaseRowPagePresentation, writeDatabaseRowPageValues } from "@/databaseRowPageApi";
import type { DatabaseRowPageSnapshot, DatabaseRowPageValue } from "@/databaseRowPageWire.generated";
import { sendContentGraphChange } from "@/lib/contentGraphSend";
import { newId } from "@/lib/ids";
import { chooseRowTemplate } from "@/lib/rowTemplateChosenHere";
import { givenBack, sameCell } from "@/lib/valueSteps";
import type { Session } from "@/types";

type Row = DatabaseRowPageSnapshot["row"];
type Look = Pick<Row, "icon" | "iconType" | "cover" | "coverPosition">;
type ValueChange = { propertyId: string; before: DatabaseRowPageValue | undefined; after: DatabaseRowPageValue };
/** What a template gave the page: the values it filled, its look, and the blocks it brought to the body's top; `line` is the one empty line of a template that holds nothing. */
type Given = { values: ValueChange[]; look: { before: Look; after: Look } | null; blocks: string[]; line: string | null };

const lookOf = (row: Row): Look => ({ icon: row.icon, iconType: row.iconType, cover: row.cover, coverPosition: row.coverPosition });
const sameLook = (left: Look, right: Look) => left.icon === right.icon && left.iconType === right.iconType
  && left.cover === right.cover && left.coverPosition === right.coverPosition;

/** The page as the server holds it: its row and every block of its body. */
async function readWhole(session: Session, rowId: string) {
  let read = await readDatabaseRowPage(session, rowId);
  const row = read.row, body = [...read.body];
  while (read.hasMore && read.nextCursor) {
    read = await readDatabaseRowPage(session, rowId, { cursor: read.nextCursor });
    body.push(...read.body);
  }
  return { row, body };
}

/**
 * A template chosen on a row's empty page is one step of the page's ⌘Z. The
 * step stands from the press, so a ⌘Z pressed while the server applies the
 * template waits for it (startNativeEditorCommand). Taken back, the blocks
 * it brought leave the body and the values, icon and cover it gave go back
 * to what the page held, each only where nothing changed it since; the empty
 * body then offers the templates again (DatabaseRowPage). Done again, the
 * template is applied again. The blocks go through the server, as it brought
 * them: the page's editor took them in as another's, whose text its own ⌘Z
 * leaves (nativeEditorUndoOwner). Settles once the template is applied, with
 * the one empty line it left to be written on, if that is all it brought;
 * throws when it was refused, leaving no step.
 */
export async function chooseRowTemplateAsStep(input: {
  session: Session;
  snapshot: DatabaseRowPageSnapshot;
  templateId: string;
  /** The page reads its row again: its title, values, icon and cover as the step left them. */
  reread(): void;
  /** The template is on the page (true), or taken back so the empty page offers the templates again (false). */
  shown(applied: boolean): void;
}): Promise<string | null> {
  const { session, snapshot, templateId } = input, rowId = snapshot.row.id;
  const scope = `${snapshot.workspaceId}/${rowId}/${session.user.id}`;
  const command = startNativeEditorCommand(scope, `row-template:${rowId}:${newId()}`);
  // The page still shows the row to this person: its body's editor keeps the history.
  const isCurrent = () => Boolean(nativeEditorScope(scope));
  const beforeBlocks = new Set(snapshot.body.map((block) => block.id)), beforeRow = snapshot.row;
  let given: Given = { values: [], look: null, blocks: [], line: null };
  const apply = async () => {
    await chooseRowTemplate(session, snapshot.row, templateId);
    const { row, body } = await readWhole(session, rowId);
    const brought = body.filter((block) => !beforeBlocks.has(block.id));
    const ids = new Set(Object.keys(beforeRow.values).concat(Object.keys(row.values)));
    given = {
      values: [...ids].filter((id) => !sameCell(beforeRow.values[id], row.values[id]) && row.values[id])
        .map((propertyId) => ({ propertyId, before: beforeRow.values[propertyId], after: row.values[propertyId] })),
      look: sameLook(lookOf(beforeRow), lookOf(row)) ? null : { before: lookOf(beforeRow), after: lookOf(row) },
      blocks: brought.filter((block) => !block.parentId || beforeBlocks.has(block.parentId)).map((block) => block.id),
      line: brought.length === 1 && brought[0].type === "paragraph" && !brought[0].content.text ? brought[0].id : null,
    };
  };
  try {
    await apply();
  } catch (error) {
    command.fail();
    throw error;
  }
  // Values and look written back, each over what the template left it.
  const takeBack = async () => {
    if (given.blocks.length) {
      await sendContentGraphChange(session, rowId, given.blocks.map((blockId) => ({ kind: "deleteBlock", deletion: { blockId } })));
    }
    const { row } = await readWhole(session, rowId);
    const values: Record<string, DatabaseRowPageValue> = {};
    for (const change of given.values) {
      if (!sameCell(row.values[change.propertyId], change.after)) continue;
      // A value the page held none of is written back empty: a title as no words, another as no value.
      values[change.propertyId] = change.before ? givenBack(change.before) : { type: change.after.type, value: change.after.type === "title" ? "" : null };
    }
    if (Object.keys(values).length) await writeDatabaseRowPageValues(session, rowId, { mutationId: newId(), values });
    const look = given.look;
    if (look && sameLook(lookOf(row), look.after)) {
      const { row: now } = await readWhole(session, rowId);
      await setDatabaseRowPagePresentation(session, rowId, { ...look.before, expectedAuthorityRevision: now.authorityRevision });
    }
  };
  command.land(async (forward) => {
    if (isCurrent()) input.shown(forward);
    try {
      await (forward ? apply() : takeBack());
    } catch {
      if (isCurrent()) input.shown(!forward);
      return false;
    }
    if (isCurrent()) input.reread();
    return true;
  });
  return given.line;
}
