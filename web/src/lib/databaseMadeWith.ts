// What a database made here started with: a board's status, a timeline's
// sample cards, a chart's second view, with its first one. Its start window
// takes them away with a template or another database's source, saying which
// they are, and the server keeps the database where it holds anything else
// (internal/app/database_new_contents.go): a row someone added meanwhile.
const madeWith = new Map<string, readonly string[]>();

type Made = { dataSource: { id: string } } & Record<"properties" | "rows" | "views", readonly { id: string }[]>;

/** Notes what a database just made holds, its title property aside. */
export function noteDatabaseMadeWith({ dataSource, properties, rows, views }: Made) {
  madeWith.set(dataSource.id, [...properties.slice(1), ...rows, ...views].map(({ id }) => id));
}

/** The properties, rows and views these data sources were made with here: none for any other. */
export function databaseMadeWith(dataSourceIds: readonly string[]): string[] {
  return dataSourceIds.flatMap((id) => madeWith.get(id) ?? []);
}
