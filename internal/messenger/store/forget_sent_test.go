package store

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

// What an app was told is let go of once told or given up and old enough,
// a batch at a time; what still waits to be told stays.
func TestForgetDeliveries(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	at := time.Unix(1_800_000_000, 0)
	err = store.Write(ctx, func(w *Writer) error {
		org, err := w.Organization("Synthetic", at)
		if err != nil {
			return err
		}
		me, err := w.Person("synthetic0000001", at)
		if err != nil {
			return err
		}
		if err := w.SaveApp(App{ID: "A0SYNTH", Org: org, Name: "Synthetic", Manifest: "{}", CreatedBy: me.PK, CreatedAt: at.Unix(), UpdatedAt: at.Unix()}, nil, nil); err != nil {
			return err
		}
		if err := w.Install(Installation{ID: "I0SYNTH", App: "A0SYNTH", Org: org, InstalledBy: me.PK, InstalledAt: at.Unix()}, "Synthetic"); err != nil {
			return err
		}
		for index, status := range []string{"told", "given up", "waits", "told"} {
			made := at.Add(time.Duration(index) * time.Minute)
			if err := w.QueueDelivery(Delivery{Installation: "I0SYNTH", EventID: "Ev" + string(rune('A'+index)), Payload: json.RawMessage(`{"text":"synthetic"}`), NextAt: made.UnixMilli(), CreatedAt: made.UnixMilli()}); err != nil {
				return err
			}
			id := int64(index + 1)
			switch status {
			case "told":
				err = w.SettleDelivery(id, true, 0, "")
			case "given up":
				err = w.SettleDelivery(id, false, 0, "gone")
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	gone := 0
	for {
		var now int
		if err := store.Write(ctx, func(w *Writer) error {
			now, err = w.ForgetDeliveries(at.Add(time.Hour), 2)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		gone += now
		if now < 2 {
			break
		}
	}
	waiting, err := store.DueDeliveries(ctx, "I0SYNTH", at.Add(time.Hour), 10)
	if err != nil {
		t.Fatal(err)
	}
	if gone != 3 || len(waiting) != 1 || waiting[0].EventID != "EvC" {
		t.Fatalf("let go of %d, still waiting %v", gone, waiting)
	}
}
