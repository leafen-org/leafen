package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page the server fills by itself — a batch's import log, a line for each
// file — may hold more blocks than one change of a page takes
// (maxGraphMutationOperations), and its Markdown written in one change was
// refused whole, the page left empty. So such a page is written in steps,
// each a change one write takes: the Markdown up to a line, the blocks open
// there closed, then more of it, until all of it is written. A step after
// the first adds its blocks after the page's own (page_markdown_step_append.go);
// on a page that doesn't end as the step before left it, its lines go on
// from the page as the page holds the ones before: written again as first
// written, a line the page reads back otherwise — a file name it reads as an
// address, a mention it reads with its page's title — was a change of its
// own at every step, and the step that took the page past half of what one
// change takes was refused. Each step is its own
// change, with its own mutation ID and request hash, so a step written
// before is replayed, not written twice. (A migration's report, which keeps
// what the person changed on it, steps on its own lines:
// notion_migration_report_steps.go.)

// pageMarkdownStepBlocks is how many blocks a step adds at most: half of
// what one change takes.
const pageMarkdownStepBlocks = maxGraphMutationOperations / 2

var (
	pageMarkdownStepOpen  = regexp.MustCompile(`^<(callout|table|tr|details|toggle|columns|column)(?:\s[^>]*)?>$`)
	pageMarkdownStepClose = regexp.MustCompile(`^</(callout|table|tr|details|toggle|columns|column)>$`)
	pageMarkdownStepQuiet = regexp.MustCompile(`^<(td|summary)(?:\s[^>]*)?>.*</(td|summary)>$`)
	// A block's closing line as the page reads it back.
	pageMarkdownStepClosing = regexp.MustCompile(`^</[a-z-]+>$`)
)

// pageMarkdownStep is a step of a page written in steps: its Markdown as
// written on an empty page, the lines it adds to the step before, the lines
// closing the blocks open after them, how many those are, and the lines
// that opened them, the outermost first.
type pageMarkdownStep struct {
	whole, added, closing string
	closed                int
	opening               []string
}

// pageMarkdownGrowingSteps are the steps written one after another to write
// markdown on an empty page, markdown the last of them: each the one before
// with at most budget blocks more, cut after a line that ends a block, with
// the blocks open there closed after it.
func pageMarkdownGrowingSteps(markdown string, budget int) []pageMarkdownStep {
	type open struct{ tag, indent, line string }
	lines := strings.Split(markdown, "\n")
	steps, stack, added, from := []pageMarkdownStep{}, []open{}, 0, 0
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		blocks := 1
		switch {
		case trimmed == "", pageMarkdownStepClose.MatchString(trimmed), pageMarkdownStepQuiet.MatchString(trimmed):
			blocks = 0
		}
		// A step ends before a line that would take it past its bound, outside
		// a table's row, after a line that is no block's opening.
		if blocks > 0 && added > 0 && added+blocks > budget && index > 0 &&
			(len(stack) == 0 || stack[len(stack)-1].tag != "tr") &&
			!pageMarkdownStepOpen.MatchString(strings.TrimSpace(lines[index-1])) {
			closing, opening := "", make([]string, 0, len(stack))
			for at := len(stack) - 1; at >= 0; at-- {
				closing += "\n" + stack[at].indent + "</" + stack[at].tag + ">"
				opening = append(opening, stack[len(stack)-1-at].line)
			}
			steps = append(steps, pageMarkdownStep{
				whole: strings.Join(lines[:index], "\n") + closing + "\n", added: strings.Join(lines[from:index], "\n"),
				closing: closing + "\n", closed: len(stack), opening: opening,
			})
			added, from = 0, index
		}
		added += blocks
		if found := pageMarkdownStepOpen.FindStringSubmatch(trimmed); found != nil {
			stack = append(stack, open{tag: found[1], indent: line[:len(line)-len(strings.TrimLeft(line, " \t"))], line: line})
		} else if found := pageMarkdownStepClose.FindStringSubmatch(trimmed); found != nil && len(stack) > 0 && stack[len(stack)-1].tag == found[1] {
			stack = stack[:len(stack)-1]
		}
	}
	return append(steps, pageMarkdownStep{whole: markdown, added: strings.Join(lines[from:], "\n")})
}

// next is the Markdown that writes step on a page that holds current, the
// step before written: current with the blocks that step closed open again,
// step's lines after them and the blocks open after those closed. A page
// that doesn't end with the lines closing them, as one a person changed in
// between, takes step as written.
func (step pageMarkdownStep) next(current string, before pageMarkdownStep) string {
	held := strings.Split(strings.TrimRight(current, " \t\n"), "\n")
	for range before.closed {
		last := len(held) - 1
		if last < 0 || !pageMarkdownStepClosing.MatchString(strings.TrimSpace(held[last])) {
			return step.whole
		}
		held = held[:last]
	}
	return strings.Join(held, "\n") + "\n" + step.added + step.closing
}

// writePageMarkdownInSteps writes markdown on an empty page as request
// says, in the steps one change each takes: the last, all of it, under
// request's mutation ID and request hash, each before it under the ID with
// its number and a hash of its own.
func (p *pocketBaseYgoPersistence) writePageMarkdownInSteps(
	ctx context.Context, app core.App, request pageMarkdownReplacement, markdown string,
) error {
	steps := pageMarkdownGrowingSteps(markdown, pageMarkdownStepBlocks)
	for index, step := range steps {
		written := request
		if index < len(steps)-1 {
			written.MutationID += ":step:" + strconv.Itoa(index+1)
			digest := sha256.Sum256([]byte(request.RequestHash + "\x00" + step.whole))
			written.RequestHash = hex.EncodeToString(digest[:])
		}
		// A step after the first adds its blocks after the page's own
		// (page_markdown_step_append.go).
		if index > 0 {
			if appended, err := p.appendPageMarkdownStep(ctx, app, written, step, steps[index-1]); err != nil || appended {
				if err != nil {
					return err
				}
				continue
			}
		}
		written.Next, written.AfterUnread = func(current string) (string, bool, error) {
			if index == 0 {
				return step.whole, true, nil
			}
			return step.next(current, steps[index-1]), true, nil
		}, true
		if _, err := p.replacePageMarkdown(ctx, app, written); err != nil {
			return err
		}
	}
	return nil
}
