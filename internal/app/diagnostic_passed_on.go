package app

import (
	"log/slog"
	"net/http"
)

// A request's failure is logged at error when it failed here — the server's
// own fault, or Notion failing to answer or out of reach — and as a warning
// when it was refused for a reason. An answer Leafen only passes on from
// Notion is neither: Notion asking the connection to wait (its request limit,
// or its being overloaded for a moment) is answered 502 and said to the
// person, and passes by itself, so it is logged at info, as a run that waits
// for it is (diagnostic_job_again.go); Notion having blocked the connection's
// API access is Notion's refusal, which only Notion's support lifts, so it is
// a warning, as Notion refusing the connection's token is (2026-12-13: copying
// a file again, saving a connection and reading its scope while Notion asked
// to wait logged an error each time).
func diagnosticAnswerLevel(status int, code string) slog.Level {
	switch {
	case code == errorCodeNotionImportProviderLimited:
		return slog.LevelInfo
	case code == errorCodeNotionImportProviderBlocked:
		return slog.LevelWarn
	case status >= http.StatusInternalServerError:
		return slog.LevelError
	}
	return slog.LevelWarn
}
