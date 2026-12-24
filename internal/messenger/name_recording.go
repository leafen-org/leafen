package messenger

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/servedfiles"
)

// A person's name in their own voice, on their profile: a recording of at most
// ten seconds, kept in the messenger's file area as the photo is, served at an
// address no one can guess and shown on the profile as a button that plays it.
// users.setNameRecording puts one on (the sound as "file", how long it lasts in
// milliseconds as "duration" and its loudness along it as "samples"),
// users.deleteNameRecording takes it off; each change goes to the workspace as
// user_change.

const (
	// nameRecordingLongest is the longest a recording lasts.
	nameRecordingLongest = 10_000
	// nameRecordingMost is the most a recording's file may weigh: ten
	// seconds of sound well past any browser's recorder.
	nameRecordingMost = 1 << 20
)

func (w *web) registerNameRecordings(api *slackapi.API) {
	api.Handle(usersSetNameRecordingMethod, slackapi.Method{Authed: true, Effect: slackapi.Changing, MaxBody: nameRecordingMost + 64<<10, Run: w.setNameRecording})
	api.Handle(usersDeleteNameRecordingMethod, changing(w.deleteNameRecording))
}

// nameRecordingObject is a profile's recording as its profile object
// carries it, nil for none.
func nameRecordingObject(recording store.NameRecording) *nameRecordingWire {
	if recording.Key == "" {
		return nil
	}
	_, name, _ := strings.Cut(recording.Key, "/")
	samples := []int{}
	_ = json.Unmarshal([]byte(recording.Shape), &samples)
	if samples == nil {
		samples = []int{}
	}
	return &nameRecordingWire{URL: Prefix + "name-recordings/" + name, Duration: recording.Duration, Samples: samples}
}

// soundKind says what kind of sound a file's first bytes begin, from the
// kinds browsers record and play: "" for anything else.
func soundKind(head []byte) string {
	switch {
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		return "audio/mp4"
	case bytes.HasPrefix(head, []byte{0x1a, 0x45, 0xdf, 0xa3}):
		return "audio/webm"
	case bytes.HasPrefix(head, []byte("OggS")):
		return "audio/ogg"
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WAVE":
		return "audio/wav"
	case bytes.HasPrefix(head, []byte("ID3")), len(head) >= 2 && head[0] == 0xff && head[1]&0xe0 == 0xe0:
		return "audio/mpeg"
	}
	return ""
}

// readNameRecording reads the recording a call uploads: its bytes, kind,
// length and shape.
func readNameRecording(call *slackapi.Call) ([]byte, store.NameRecording, error) {
	form := call.Request.MultipartForm
	if form == nil || len(form.File["file"]) == 0 {
		return nil, store.NameRecording{}, slackapi.Refuse("invalid_form_data")
	}
	header := form.File["file"][0]
	if header.Size > nameRecordingMost {
		return nil, store.NameRecording{}, slackapi.Refuse("too_large")
	}
	file, err := header.Open()
	if err != nil {
		return nil, store.NameRecording{}, err
	}
	defer file.Close()
	sound, err := io.ReadAll(io.LimitReader(file, nameRecordingMost))
	if err != nil {
		return nil, store.NameRecording{}, err
	}
	kind := soundKind(sound[:min(len(sound), 16)])
	if kind == "" {
		return nil, store.NameRecording{}, slackapi.Refuse("bad_audio")
	}
	duration, err := strconv.ParseInt(arg(call, "duration"), 10, 64)
	if err != nil || duration < 0 {
		duration = 0
	}
	samples := []int{}
	if raw := arg(call, "samples"); raw != "" && json.Unmarshal([]byte(raw), &samples) != nil {
		return nil, store.NameRecording{}, slackapi.Refuse("invalid_samples")
	}
	if len(samples) > 100 {
		samples = samples[:100]
	}
	for i, level := range samples {
		samples[i] = max(0, min(100, level))
	}
	shape, _ := json.Marshal(samples)
	return sound, store.NameRecording{Type: kind, Duration: min(duration, nameRecordingLongest), Shape: string(shape)}, nil
}

func (w *web) setNameRecording(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return nil, slackapi.Refuse("service_unavailable")
	}
	sound, recording, err := readNameRecording(call)
	if err != nil {
		return nil, err
	}
	stored, err := area.Put(ctx, bytes.NewReader(sound), int64(len(sound)))
	if err != nil {
		return nil, err
	}
	recording.Key = stored.Key
	return w.changeNameRecording(ctx, me, recording)
}

func (w *web) deleteNameRecording(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	return w.changeNameRecording(ctx, me, store.NameRecording{})
}

// changeNameRecording puts a stored recording on the caller's profile (one
// with no key takes it off), lets the one it replaces go and tells the
// workspace.
func (w *web) changeNameRecording(ctx context.Context, me caller, recording store.NameRecording) (slackapi.Result, error) {
	var old string
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		old, err = writer.SetNameRecording(me.user.PK, me.workspace.Org, recording, w.now())
		return err
	})
	if err != nil {
		w.dropNameRecording(ctx, me.data, recording.Key)
		return nil, err
	}
	w.dropNameRecording(ctx, me.data, old)
	person, err := w.personChanged(ctx, me, me.user.PK, profileChanged)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(nameRecordingAnswer{NameRecording: nameRecordingObject(person.Profile.NameRecording)}), nil
}

// dropNameRecording lets a stored recording nobody has any more go.
func (w *web) dropNameRecording(ctx context.Context, data *store.Store, key string) {
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if _, taken := data.NameRecordingKind(key); key != "" && area != nil && !taken {
		_ = area.Delete(context.WithoutCancel(ctx), key)
	}
}

// serveNameRecording answers a name recording at its address.
func (w *web) serveNameRecording(response http.ResponseWriter, request *http.Request) {
	name := request.PathValue("key")
	data := w.service.Data()
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if len(name) != 32 || data == nil || area == nil {
		http.NotFound(response, request)
		return
	}
	key := name[:2] + "/" + name
	kind, taken := data.NameRecordingKind(key)
	if !taken {
		http.NotFound(response, request)
		return
	}
	sound, err := area.Open(request.Context(), key)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	defer sound.Close()
	ending := map[string]string{"audio/mp4": "m4a", "audio/webm": "webm", "audio/ogg": "ogg", "audio/wav": "wav", "audio/mpeg": "mp3"}[kind]
	response.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	file := servedfiles.File{Name: "name-recording." + ending, Type: kind, Modified: sound.ModTime()}
	if err := servedfiles.ServeByAddress(response, request, file, false, sound); err != nil {
		guard.Failed("file answered", err)
		http.Error(response, "file_unreadable", http.StatusInternalServerError)
	}
}
