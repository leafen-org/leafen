package app

import "io"

// countingBackupStore is a store whose writers tell count of the bytes that
// go to the place, as they go: what is on its way and how fast, and that it
// still moves. A writer that keeps a file whole first and sends it as it
// closes (WebDAV's) tells of the sending, not of the keeping.
type countingBackupStore struct {
	scheduledBackupStore
	count func(int)
}

func (store countingBackupStore) Create(relative string) (io.WriteCloser, error) {
	writer, err := store.scheduledBackupStore.Create(relative)
	if err != nil {
		return nil, err
	}
	if spooling, ok := writer.(interface{ countSent(func(int)) }); ok {
		spooling.countSent(store.count)
		return writer, nil
	}
	return countingBackupWriter{WriteCloser: writer, count: store.count}, nil
}

type countingBackupWriter struct {
	io.WriteCloser
	count func(int)
}

func (writer countingBackupWriter) Write(data []byte) (int, error) {
	written, err := writer.WriteCloser.Write(data)
	writer.count(written)
	return written, err
}

// countingReader tells count how many bytes each reading brought.
type countingReader struct {
	io.Reader
	count func(int)
}

func (reader countingReader) Read(buffer []byte) (int, error) {
	read, err := reader.Reader.Read(buffer)
	reader.count(read)
	return read, err
}
