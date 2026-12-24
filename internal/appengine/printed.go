package appengine

import "bytes"

// What a module prints — println, or what its language's runtime says of a
// panic — goes nowhere, as it may hold what people typed. Only a call whose
// caller listens (Call.Printed) has it passed on, a line at a time as the
// module goes on: one ended in a loop has said what it printed before.

const (
	// printedMost is how much of what one call prints is passed on.
	printedMost = 4 << 20
	// printedLine is how much is passed on without waiting for its line's end.
	printedLine = 4 << 10
	// printedOver ends what is passed on of a call that printed more.
	printedOver = "\n… it printed more than is shown\n"
)

// printer is the modules' standard output and error.
type printer struct {
	worker *childLoop
	// left is how much more the call it is on may print, none where no one listens.
	left int
	line []byte
}

// listens begins a call.
func (printer *printer) listens(frame message) {
	printer.left, printer.line = 0, nil
	if frame.Prints {
		printer.left = printedMost
	}
}

func (printer *printer) Write(said []byte) (int, error) {
	if printer.left == 0 {
		return len(said), nil
	}
	kept := min(len(said), printer.left)
	printer.line = append(printer.line, said[:kept]...)
	if printer.left -= kept; printer.left == 0 {
		printer.line = append(printer.line, printedOver...)
		printer.passes(len(printer.line))
	} else if end := bytes.LastIndexByte(printer.line, '\n') + 1; end > 0 {
		printer.passes(end)
	} else if len(printer.line) >= printedLine {
		printer.passes(len(printer.line))
	}
	return len(said), nil
}

// passes has the parent hear the first of what is held.
func (printer *printer) passes(most int) {
	if most == 0 {
		return
	}
	// dropped write: a parent that is gone ends the call at its next word to it
	_ = printer.worker.say(message{Op: "printed", ID: printer.worker.callID, Payload: printer.line[:most]})
	printer.line = append([]byte(nil), printer.line[most:]...)
}
