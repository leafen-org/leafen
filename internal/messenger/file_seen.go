package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/store"
)

// noteOpened writes down that a person opened a file — a canvas or a list, or
// one pressed to open (files.info opened) — on a screen of theirs, for the
// details' "N명이 확인함" and the Files tab's "최근에 확인함" — not an app
// acting for them, nor a person of another server, whose own keeps that. It
// never keeps the file from opening.
func (w *web) noteOpened(ctx context.Context, me caller, file store.File) {
	if me.app != "" || me.itself || me.remote != "" || me.user.PK == 0 {
		return
	}
	lately, err := me.data.SeenLately(ctx, file.PK, me.user.PK, w.now())
	if err == nil && !lately {
		err = me.data.Write(ctx, func(writer *store.Writer) error { return writer.SeeFile(file.PK, me.user.PK, w.now()) })
	}
	guard.Failed("a file's opening kept", err)
}

// viewers is how many people opened a file, 0 where it can't be told.
func (w *web) viewers(ctx context.Context, me caller, file store.File) int {
	count, err := me.data.FileViewers(ctx, file.PK)
	guard.Failed("a file's viewers counted", err)
	return count
}
