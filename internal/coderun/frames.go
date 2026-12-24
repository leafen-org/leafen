package coderun

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
)

// asked is what the server sends its child, with the module's bytes, where
// the child hasn't got it, and the run's input after it.
type asked struct {
	ID         int64  `json:"id"`
	Module     string `json:"module"`
	TimeMS     int64  `json:"timeMs"`
	MemoryMB   int    `json:"memoryMb"`
	CompiledIn string `json:"compiledIn,omitempty"`
	AheadMS    int64  `json:"aheadMs,omitempty"`
	Wasm       int    `json:"wasm,omitempty"`
	Input      int    `json:"input,omitempty"`
}

// said is what the child says of it: that it is compiling the module, that
// the module begins, and how that ended, with what it wrote after it.
type said struct {
	ID     int64  `json:"id"`
	Word   string `json:"word"`
	TookMS int64  `json:"tookMs,omitempty"`
	Output int    `json:"output,omitempty"`
	// Memory says the run wanted more memory than it may have, and Failed how
	// it ended otherwise than well.
	Memory bool   `json:"memory,omitempty"`
	Failed string `json:"failed,omitempty"`
}

const (
	wordCompiles = "compiles"
	wordBegins   = "begins"
	wordRan      = "ran"
	// maxFrame bounds a frame but for the bytes after it.
	maxFrame = 64 << 10
)

func writeFrame(writer io.Writer, frame any, after ...[]byte) error {
	encoded, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	if len(encoded) > maxFrame {
		return errors.New("a frame larger than one is")
	}
	head := binary.BigEndian.AppendUint32(nil, uint32(len(encoded)))
	for _, each := range append([][]byte{append(head, encoded...)}, after...) {
		if len(each) == 0 {
			continue
		}
		if _, err := writer.Write(each); err != nil {
			return err
		}
	}
	return nil
}

func readFrame(reader io.Reader, frame any) error {
	head := make([]byte, 4)
	if _, err := io.ReadFull(reader, head); err != nil {
		return err
	}
	size := binary.BigEndian.Uint32(head)
	if size > maxFrame {
		return errors.New("a frame larger than one is")
	}
	encoded := make([]byte, size)
	if _, err := io.ReadFull(reader, encoded); err != nil {
		return err
	}
	return json.Unmarshal(encoded, frame)
}

// readAfter reads the bytes after a frame, as many as it said and most at most.
func readAfter(reader io.Reader, size, most int) ([]byte, error) {
	if size < 0 || size > most {
		return nil, errors.New("more bytes than there may be")
	}
	read := make([]byte, size)
	_, err := io.ReadFull(reader, read)
	return read, err
}
