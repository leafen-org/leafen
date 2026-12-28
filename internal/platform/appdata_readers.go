package platform

import (
	"context"
	"sync"
	"time"
)

// An app's actions that only read (reads.go) ask its file by connections of
// their own, which can't write to it: they go on while another action changes
// the app's data, each statement reading the data as the last change that
// ended left it. A connection is opened as one is needed and none rests, and
// closed once it has rested a while. The rules an app's SQL is held to and
// its limits are the same on each (connectAppData).

const (
	// maxDataReaders is how many read an app's file at once.
	maxDataReaders = 4
	// dataReaderRest is how long a connection rests before it is closed.
	dataReaderRest = time.Minute
)

// dataReaders are the connections that read an app's file.
type dataReaders struct {
	address string
	// places holds a place for each connection in use; close takes them all.
	places chan struct{}
	mu     sync.Mutex
	// resting are those no one uses, the one used last at the end.
	resting []restingReader
	sweeper *time.Timer
	closed  bool
	// theirs is appData's, set as the file opens.
	theirs bool
}

type restingReader struct {
	data  *appData
	since time.Time
}

func newDataReaders(path string) *dataReaders {
	return &dataReaders{address: "file:" + path + "?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)&_defensive=1" + sqlClock(),
		places: make(chan struct{}, maxDataReaders)}
}

// take gives a connection to read by, while ctx lasts; give takes it back.
func (readers *dataReaders) take(ctx context.Context) (*appData, error) {
	select {
	case readers.places <- struct{}{}:
	case <-ctx.Done():
		return nil, outOfTurn(ctx)
	}
	readers.mu.Lock()
	if last := len(readers.resting) - 1; last >= 0 {
		data := readers.resting[last].data
		readers.resting = readers.resting[:last]
		readers.mu.Unlock()
		return data, nil
	}
	closed := readers.closed
	readers.mu.Unlock()
	if closed {
		<-readers.places
		return nil, errDataClosed
	}
	// Opened for whoever asks next too, so not under this one's time.
	data, err := connectAppData(context.WithoutCancel(ctx), readers.address)
	if err != nil {
		<-readers.places
		return nil, err
	}
	data.theirs = readers.theirs
	return data, nil
}

func (readers *dataReaders) give(data *appData) {
	readers.mu.Lock()
	readers.resting = append(readers.resting, restingReader{data: data, since: time.Now()})
	if readers.sweeper == nil && !readers.closed {
		readers.sweeper = time.AfterFunc(dataReaderRest, readers.sweep)
	}
	readers.mu.Unlock()
	<-readers.places
}

// sweep closes the connections that rested past dataReaderRest, and looks
// again when the next one will have.
func (readers *dataReaders) sweep() {
	defer guardedExit("closing an app's rested connections")
	readers.mu.Lock()
	now, rested := time.Now(), 0
	for rested < len(readers.resting) && now.Sub(readers.resting[rested].since) >= dataReaderRest {
		rested++
	}
	ended := append([]restingReader{}, readers.resting[:rested]...)
	readers.resting = append([]restingReader{}, readers.resting[rested:]...)
	readers.sweeper = nil
	if len(readers.resting) > 0 && !readers.closed {
		readers.sweeper = time.AfterFunc(readers.resting[0].since.Add(dataReaderRest).Sub(now)+time.Millisecond, readers.sweep)
	}
	readers.mu.Unlock()
	for _, each := range ended {
		each.data.close()
	}
}

// close closes the connections once each in use has answered; none is given
// after it.
func (readers *dataReaders) close() {
	readers.mu.Lock()
	readers.closed = true
	if readers.sweeper != nil {
		readers.sweeper.Stop()
	}
	readers.mu.Unlock()
	for range cap(readers.places) {
		readers.places <- struct{}{}
	}
	readers.mu.Lock()
	resting := readers.resting
	readers.resting = nil
	readers.mu.Unlock()
	for range cap(readers.places) {
		<-readers.places
	}
	for _, each := range resting {
		each.data.close()
	}
}
