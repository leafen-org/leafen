package messenger

import (
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/slackexport"
	"leafen.org/leafen/internal/messenger/store"
)

// mostCSV is the most of a file of lines read at once: all of it is held to be
// put in order.
const mostCSV = 512 << 20

// linesAsExport puts an export in the place of the file of lines an import
// was given (slackexport.FromCSV), its fields between the sign a call names —
// a comma without one —, so that it goes on as any export does.
func (w *web) linesAsExport(ctx context.Context, data *store.Store, one *store.Import, delimiter string) error {
	sign, size := utf8.DecodeRuneInString(delimiter)
	switch {
	case delimiter == "":
		sign = ','
	case delimiter == "\\t":
		sign = '\t'
	case size != len(delimiter), sign == utf8.RuneError, sign == '"', sign == '\n', sign == '\r', sign == '\\':
		return slackapi.Refuse("invalid_delimiter")
	}
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return slackapi.Refuse("service_unavailable")
	}
	given, err := area.Open(ctx, one.StoredKey)
	if err != nil {
		return err
	}
	defer given.Close()
	if given.Size() > mostCSV {
		return slackapi.Refuse("csv_too_large")
	}
	kept, err := os.CreateTemp("", "leafen-import-*")
	if err != nil {
		return err
	}
	defer os.Remove(kept.Name())
	defer kept.Close()
	wrong := slackexport.CSVLine(0)
	if err := slackexport.FromCSV(given, sign, kept); errors.As(err, &wrong) {
		return &slackapi.Error{Code: "not_a_message_line", Detail: strconv.Itoa(int(wrong))}
	} else if errors.Is(err, slackexport.ErrNotExport) {
		return slackapi.Refuse("no_message_lines")
	} else if err != nil {
		return err
	}
	size64, err := kept.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if err := seekStart(kept); err != nil {
		return err
	}
	stored, err := area.Put(ctx, kept, size64)
	if err != nil {
		return err
	}
	old := one.StoredKey
	one.StoredKey = stored.Key
	if err := data.Write(ctx, func(writer *store.Writer) error { return writer.SaveImport(*one) }); err != nil {
		return err
	}
	_ = area.Delete(ctx, old)
	return nil
}
