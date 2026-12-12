import i18next from "i18next";

/**
 * The name a view never named goes by: its kind's name for a view in the
 * reader's language ("표"), which a few languages word apart from the kind
 * the layout menus list (a board is "Tableau kanban" in French, its menus
 * saying "Kanban"). A kind with no such name of its own goes by its layout's.
 */
export function untitledViewName(type: string): string {
  return String(i18next.t(`databaseView:untitledViewNames.${type}`, {
    defaultValue: i18next.t(`databaseView:viewTypes.${type}`, { defaultValue: type }),
  }));
}
