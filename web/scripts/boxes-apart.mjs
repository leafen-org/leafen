// Each window, menu, card and other part drawn over the page or beside it is
// taken apart from the page as it is defined (src/lib/boxApart.tsx): one that
// can't be drawn goes alone, and the page stays. The pages draw those from the
// part that opens each — some six hundred of them — so no list of a page's
// boxes stands anywhere to put a boundary round, as the services have
// (shared-web boxApart.tsx Boxes); a boundary written at each was missing from
// all but eight, and any other fault in a menu's row put the page's error
// screen in the page's place.
//
// So the build does it, to every part of the app's own code that
//   - is told how it closes (`onClose`, `close`), or
//   - draws a layer over the page itself (a portal, a layer of
//     src/lib/overlayLayer.ts, a place of src/lib/popoverPlacement.ts),
// but for those named below, each with why. A part is a function declared at
// the top of its module, as all of them are; a portal drawn anywhere else, and
// a name below that draws nothing over the page any more, fail the build.
import { existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { parseSync } from 'vite';

const src = fileURLToPath(new URL('../src/', import.meta.url)).replaceAll('\\', '/');
const wrapper = `${src}lib/boxApart.tsx`;

// What is never let go of alone; its fault is the page's, whose error screen stands in its place.
//  - What asks who someone is, or for a permission, and what hides what is behind it until it is answered: were one gone,
//    what it keeps would show, or what waits for its answer wait on with nothing to press. (An app's question of what it
//    may do has a page of its own beside the pages', and is declined.)
//  - The question of a server whose data was replaced: until it is answered nothing typed goes anywhere, which it alone
//    says.
const ASKS = ['components/auth/', 'components/firstSetup/', 'components/mcp/', 'components/LocalLockGate.tsx',
  'components/sidebar/ServerConnectConsent.tsx', 'components/settings/AgentAllowByCode.tsx', 'components/product/ServerRestoredDialog.tsx'];

// What draws only what it is handed, over the page or elsewhere in it: a fault in that is its holder's, which is told how
// to close.
const HOLDS = {
  'lib/layerBox.tsx': ['LayerBox'], 'lib/popoverLayer.tsx': ['PopoverLayer'], 'components/shell/PhoneFoot.tsx': ['PhonePageFoot'],
  'components/automation/AutomationActionMenus.tsx': ['Placed'], 'components/database/DatabaseViewControls.tsx': ['DatabaseViewControls'],
  'components/database/PhonePropertySettings.tsx': ['PhonePropertySection'], 'components/database/PropertyFilesGallery.tsx': ['PropertyFilesGallery'],
  'components/database/panelHead.tsx': ['PanelHeading', 'PanelFoot'],
};

// Much of a page, or of what stands in its place: drawn anew once, whatever it had open closed, and failing still, the
// page's own error screen says so, with the way to load it again. Its `onClose` goes to another page, or to the one
// a row was opened from.
const PAGES = {
  'components/product/WikiPageView.tsx': ['WikiPageView'], 'components/WikiDatabaseView.tsx': ['WikiDatabaseView'],
  'components/database/StandaloneRowPage.tsx': ['StandaloneRowPage'], 'components/database/DatabaseRowPage.tsx': ['DatabaseRowPage'],
  'components/database/PublicDatabaseRowPage.tsx': ['PublicDatabaseRowPage'], 'components/database/RowPageReading.tsx': ['RowPageReading'],
  'components/database/RowPageLayoutBody.tsx': ['RowPageLayoutBody'], 'components/database/NativeDatabaseViewMount.tsx': ['NativeDatabaseViewMount'],
  'components/database/DatabaseViewTabs.tsx': ['DatabaseViewTabs'], 'components/database/DatabaseDashboardWidgets.tsx': ['DatabaseDashboardWidgets'],
  'components/database/FormView.tsx': ['FormView'],
};

// A layer a hook draws is part of what calls it, and goes with that.
const HOOKS = {
  'components/IconTipButton.tsx': ['useHoverTip'], 'components/PageHistoryChangeAuthor.tsx': ['usePageHistoryChangeAuthor'],
  'components/database/DatabaseStarterTip.tsx': ['useStarterTip'], 'components/database/OptionDescriptionTip.tsx': ['useOptionDescriptionTip'],
  'components/database/PropertyDescriptionTip.tsx': ['usePropertyDescriptionTip'],
  'components/database/PropertyTypeChangeConfirm.tsx': ['usePropertyTypeChangeConfirm'],
  'components/database/PropertyTypeInfo.tsx': ['usePropertyTypeTip'], 'components/database/ViewTabTip.tsx': ['useViewTabTip'],
  'components/database/viewMarquee.tsx': ['useViewMarquee'], 'components/editor/NativeEditorContent.tsx': ['slotContent'],
  'components/editor/useFieldMenus.tsx': ['useFieldMenus'], 'components/sidebar/SidebarTopActions.tsx': ['useSidebarNewMenu'],
};

const CLOSES = new Set(['onClose', 'close']);
const DRAWS = new Set(['createPortal', 'useOverlayLayer', 'usePopoverPlacement']);
const MAY = /\b(?:onClose|close|createPortal|useOverlayLayer|usePopoverPlacement|LayerBox)\b/;

/** Whether a function is told how it closes: its first parameter names it, in its pattern, in its type, or as it is read. */
function toldToClose(fn, code) {
  const first = fn.params[0]?.type === 'AssignmentPattern' ? fn.params[0].left : fn.params[0];
  if (!first) return false;
  if (first.type === 'ObjectPattern') return first.properties.some((one) => CLOSES.has(one.key?.name));
  return first.type === 'Identifier' && new RegExp(`\\b${first.name}\\.(?:onClose|close)\\b`).test(code.slice(fn.body.start, fn.body.end));
}

/** What draws a layer over the page in a node, by name. */
function layersIn(node, found = []) {
  if (Array.isArray(node)) for (const one of node) layersIn(one, found);
  else if (node && typeof node === 'object') {
    if (node.type === 'CallExpression' && DRAWS.has(node.callee.name)) found.push(node.callee.name);
    if (node.type === 'JSXOpeningElement' && node.name.name === 'LayerBox') found.push('LayerBox');
    for (const key in node) if (key !== 'type' && typeof node[key] === 'object') layersIn(node[key], found);
  }
  return found;
}

export function boxesApart() {
  return {
    name: 'leafen-boxes-apart', enforce: 'pre',
    buildStart() {
      for (const path of [HOLDS, PAGES, HOOKS].flatMap(Object.keys)) if (!existsSync(src + path)) this.error(`scripts/boxes-apart.mjs names ${path}, which is gone`);
    },
    transform(code, id) {
      const path = id.split('?')[0].replaceAll('\\', '/');
      if (!path.startsWith(src) || !path.endsWith('.tsx') || path === wrapper) return null;
      const at = path.slice(src.length);
      const named = new Set([HOLDS, PAGES, HOOKS].flatMap((list) => list[at] ?? []));
      if (!named.size && !MAY.test(code)) return null;
      const { program, errors } = parseSync(path, code, { lang: 'tsx' });
      if (errors.length) return null;
      const taken = [];
      for (const statement of program.body) {
        const fn = statement.type.startsWith('Export') ? statement.declaration : statement;
        const part = fn?.type === 'FunctionDeclaration' ? fn.id?.name ?? '' : '';
        for (const one of fn?.type === 'VariableDeclaration' ? fn.declarations : []) {
          const inner = one.init?.type === 'CallExpression' ? one.init.arguments[0] : one.init;
          if (/^[A-Z]/.test(one.id.name ?? '') && inner?.params && (layersIn(inner).length || toldToClose(inner, code)))
            this.error(`${at}: ${one.id.name} draws over the page; declare its function at the top of the module, and give that to memo or forwardRef`);
        }
        const layers = layersIn(statement);
        const draws = layers.length > 0 || (part !== '' && toldToClose(fn, code));
        if (named.delete(part) && !draws) this.error(`scripts/boxes-apart.mjs names ${part} of ${at}, which draws nothing over the page`);
        if (!draws || HOOKS[at]?.includes(part) || HOLDS[at]?.includes(part)) continue;
        if (ASKS.some((one) => at.startsWith(one))) continue;
        if (/^[A-Z]/.test(part)) taken.push(`${part} = /* @__PURE__ */ __apart(${part}${PAGES[at]?.includes(part) ? ', true' : ''});`);
        else if (layers.includes('createPortal')) {
          this.error(`${at}: ${part || 'a portal'} draws over the page outside a part; `
            + 'make it a component at the top of its module, or name it in scripts/boxes-apart.mjs with why not');
        }
      }
      if (named.size) this.error(`scripts/boxes-apart.mjs names ${[...named].join(', ')}, which ${at} has no more`);
      if (!taken.length) return null;
      // On the first statement's own line, so that every line stays where it is.
      const first = program.body.find((one) => !one.directive)?.start ?? 0;
      return { code: `${code.slice(0, first)}import { apart as __apart } from ${JSON.stringify(wrapper)}; ${taken.join(' ')} ${code.slice(first)}`, map: null };
    },
  };
}
