import type { GraphBlock } from "@/contentGraph";
import { graphContentForms } from "@/contentGraphWire.generated";

type ContentForm = typeof graphContentForms[number]["form"];

// By block type, and by none for any block's, the form of each key.
const formsByType = new Map<string, Map<string, ContentForm>>();
for (const { form, types, keys } of graphContentForms) {
  for (const type of types.length ? types : [""]) {
    const forms = formsByType.get(type) ?? new Map<string, ContentForm>();
    for (const key of keys) forms.set(key, form);
    formsByType.set(type, forms);
  }
}

function holds(form: ContentForm, value: unknown): boolean {
  if (value === null || value === undefined) return true;
  if (form === "spans") return Array.isArray(value) && value.every((span: unknown) => typeof (span as { text?: unknown } | null)?.text === "string");
  if (form === "object") return typeof value === "object" && !Array.isArray(value);
  return typeof value === (form === "text" ? "string" : form === "switch" ? "boolean" : form);
}

/**
 * A block as this app reads it from what the server keeps, whoever wrote it:
 * without a key of its content in another form than it is read in — a
 * picture's url that is a number, a to-do's checked that is a word. The server
 * took such keys once and refuses them now, so a page with one couldn't be
 * copied, and the block couldn't be duplicated, or put back once deleted. The
 * same block when there is none. The server takes a change of a block read so
 * as of what it keeps (graphBlockContentAsRead).
 */
export function blockRead(block: GraphBlock): GraphBlock {
  const own = formsByType.get(block.type), any = formsByType.get("");
  const content = Object.entries(block.content), readable = content.filter(([key, value]) => {
    const form = own?.get(key) ?? any?.get(key);
    return !form || holds(form, value);
  });
  return readable.length === content.length ? block : { ...block, content: Object.fromEntries(readable) };
}
