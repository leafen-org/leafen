#!/usr/bin/env node

// Rules that have Chrome work out again, at every move of the pointer or the
// focus anywhere in the page, all that the element whose state changed holds:
//
// Chrome keeps what a state's rules name after it in one set for the state —
// :hover's, :focus's — whatever element the rule ties the state to, and
// applies that set under every element whose state changes: under the cell,
// row, table, block and page the pointer leaves or enters, under the editor
// the focus leaves. A rule whose state sits before a descendant or child
// combinator and whose last compound has no class, id or attribute of its
// own (`*`, `:not(.x)`, a type, or an attribute every element may carry, as
// check-css-sibling-invalidation.mjs counts them) puts "everything", or
// every element of that type, into that set: one sidebar menu's
// `[data-workspace-order-row]:hover > .profileWorkspaceIcon > :not(.handle)`
// restyled the whole page as the pointer left a table for an opening select
// menu, `.ruleHandle:hover > span` every span and a comment column's
// `.reactionEntry:not(:hover, :focus-within) … > button:not(…)` every button
// (2026-11-22: 33, 15 and 9 ms of 70 at CPU ×2 — a table cell's menu
// painted 190–250 ms after its press). So this check refuses such a rule for
// the states the pointer and the focus move — :hover, :active, :focus,
// :focus-visible, :focus-within — even inside :not(), :is() or :where(). Let
// the element in that state carry the value as a custom property its
// children take (`.x:hover { --x-ground: … }`, `.x > span { background:
// var(--x-ground, none) }`), or name the last element by a class of its own.
//
// A state of a control alone (:disabled, :checked) changes on that control,
// whose few children it restyles, and is left to the rule's own judgement.
//
// The places an element put in or taken out changes work the same way: each
// structural pseudo-class (:first-child, :last-child, :only-child, the
// :nth-…() ones, the …-of-type ones, :empty) keeps one set, applied under
// every element whose place changes as a sibling comes or goes, anywhere. A
// phone sheet's `.invite > :first-child > :first-child`, a filter value's
// `[data-notion-select]:only-child > … > :first-child` and a status list's
// `.section:last-child .sectionRows > :last-child` made those sets the whole
// subtree, and rules ending in `span`, `svg`, `button`… every one of those:
// a block's "+ ⋮⋮" put in before a database's table restyled all its 5,757
// elements, 88 ms at CPU ×2, and a table cell's select or status list
// painted 150–260 ms after its press (2026-12-10). So these are refused the
// same way: let the element in that place carry the value as a custom
// property its children take, or name the elements by a class or an
// attribute of their own (a part the code marks, `[data-…-part]`).
//
// A sibling after such a state is the same set's: a + or ~ after a compound
// in one of those states, to an element named by no class, id or attribute
// (`.cover:hover ~ * .header .controls`), has Chrome, under every element
// whose state changes, work out again all that each sibling after it holds:
// a page header's `[data-native-page-cover]:hover ~ *` restyled every row of
// a table after the one the pointer moved onto, some 1,300 elements of 60
// rows, 20 ms of a pointer move at CPU ×2 (2026-12-10). So that is refused
// too: name the sibling by a class or an attribute of its own.
//
// Chrome applies that set only under an element some rule asked its state
// for what it holds, and it asks as it matches, right to left, each simple
// selector in turn: a block's row asked whether it is under the pointer for
// its handles (`.blockRow:hover > .gutter`, or `.blockGroup[…] > .blockRow:hover
// > …`, whose group is looked at after the row) has every table row's
// "+ ⋮⋮" and "열기" under an inline database's row worked out again as the
// pointer comes into the table or leaves it, some 150 elements of a table of
// 50 rows (10 ms at CPU ×2). So a block's row or group asked its pointer
// state for what it holds names its type first, an inline database's left
// out (`:not([data-type="inline_database"])`, or another type named). A row
// a database stands in (a toggle's, a callout's, a column group's —
// `data-holds-database`) is left out the same way, any block that may hold
// others being such a row: asked its pointer state, a toggle's had every row
// of the table in it worked out again as the pointer came into the table
// from the page's text, some 165 elements and 9 ms at CPU ×2 (2026-12-10);
// such a row shows by its own mark (`data-pointer-on`).

import { relative } from 'node:path'

import { bareEnd, compounds, list, selectors, styleSources, tied, unwrapped, webRoot, withoutComments } from './css-selector-parts.mjs'

const movedStates = /:(?:hover|active|focus|focus-visible|focus-within)(?![\w-])/u
const structuralPlaces = /:(?:first-child|last-child|only-child|nth-child|nth-last-child|first-of-type|last-of-type|only-of-type|nth-of-type|nth-last-of-type|empty)(?![\w-])/u

// A :has() argument's states are the :has() rule's own (check-css-sibling-invalidation.mjs).
const withoutHas = (compound) => {
  let out = compound
  for (let at = out.indexOf(':has('); at >= 0; at = out.indexOf(':has(')) {
    let depth = 0
    let end = at + 4
    for (; end < out.length; end++) {
      if (out[end] === '(') depth++
      else if (out[end] === ')' && --depth === 0) break
    }
    out = out.slice(0, at) + out.slice(end + 1)
  }
  return out
}

function stateSweeps(selector) {
  const found = []
  const { items, nested } = compounds(selector)
  const last = items.at(-1)?.text ?? ''
  const own = last.replace(/::[\w-]+(?:\([^)]*\))?$/u, '')
  const state = items.slice(0, -1).find(({ text }) => movedStates.test(withoutHas(text)) || structuralPlaces.test(withoutHas(text)))
  if (state && bareEnd(own)) found.push(`${state.text} … ${last}`)
  for (let i = 1; i < items.length; i++) {
    if (items[i].combinator !== '+' && items[i].combinator !== '~') continue
    const before = items.slice(0, i).find(({ text }) => movedStates.test(withoutHas(text)))
    if (before && !tied(items[i].text) && !/^[a-z]/iu.test(items[i].text)) found.push(`${before.text} … ${items[i].combinator} ${items[i].text}`)
  }
  for (const inner of nested) found.push(...stateSweeps(inner))
  return found
}

const blockParts = /\.(blockRow|blockGroup)(?![\w-])/u
const typedFirst = /:not\(\[data-(?:block-)?type="inline_database"\]|\[data-(?:block-)?type="(?!inline_database")[^"]+"\]/u
// Kinds that hold no other block, and so never a database.
const leafType = /\[data-(?:block-)?type="(?:embed|image|video|pdf|file|audio|bookmark|divider|equation|code)"\]/u
const holdersLeftOut = /:not\([^()]*\[data-holds-database\]/u

function databaseRowsAsked(selector) {
  const found = []
  const { items, nested } = compounds(selector)
  for (const { text } of items.slice(0, -1)) {
    const own = withoutHas(text)
    const state = own.search(/:hover(?![\w-])/u)
    if (state < 0 || !blockParts.test(own)) continue
    const before = own.slice(0, state)
    if (!typedFirst.test(before) || !leafType.test(before) && !holdersLeftOut.test(before)) found.push(text)
  }
  for (const inner of nested) found.push(...databaseRowsAsked(inner))
  return found
}

const failures = []
for (const [path, text] of styleSources()) {
  const name = relative(webRoot, path)
  for (const { selector, line } of selectors(withoutComments(text))) {
    for (const complex of list(unwrapped(selector))) {
      for (const sweep of stateSweeps(complex)) failures.push(`${name}:${line}: ${complex} (${sweep})`)
      for (const asked of databaseRowsAsked(complex)) failures.push(`${name}:${line}: ${complex} (${asked} asked of an inline database's row or one a database stands in: name the block's type before its state, those rows left out)`)
    }
  }
}

if (failures.length) {
  console.error('Rules with a pointer or focus state, or a place among siblings, before an element named by no class, id or attribute, restyling all under every element whose state or place changes:')
  for (const failure of failures) console.error(`  ${failure}`)
  console.error('Let the element in that state or place carry the value as a custom property its children take, or name the last element by a class or attribute of its own (check-css-pseudo-invalidation.mjs).')
  process.exit(1)
}
