package app

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"time"
)

// The files a takeover left behind (replica_left_behind.go), as either server
// goes by them: the one taken over those it holds alone, the other those of
// them it wants. Where the replica had stopped long before, that is every file
// put in since, half a million of them on a large server. Held by their paths,
// with the lists written and read whole beside them, they took more memory than
// a small server has. So a long list stays on the disk in its order, and a file
// of it is read as its turn comes; what is held is a bit for each that is out of
// the list again.

// replicaLeftHeld is how many bytes of a list are held before it goes to the
// disk, and of a list written whole at once.
const replicaLeftHeld = 4 << 20

type replicaLeftFiles struct {
	dataDir string
	// held is the end of the list, and spool what came before it, spooled
	// bytes of it.
	held    bytes.Buffer
	spool   *os.File
	spooled int64
	count   int
	// out are the numbers of the files that are out of it, and left is what
	// is in it now.
	out  []uint64
	left replicaFilesLeft
	in   int
}

// replicaLeftPlace is a file's number in a list, and where it begins there.
type replicaLeftPlace struct {
	number int
	at     int64
}

// add puts a file at the end.
func (files *replicaLeftFiles) add(file replicaLeftFile) error {
	record := binary.AppendUvarint(nil, uint64(len(file.Path)))
	record = binary.AppendUvarint(append(record, file.Path...), uint64(file.Bytes))
	files.held.Write(record)
	if files.count%64 == 0 {
		files.out = append(files.out, 0)
	}
	files.count++
	files.in++
	files.left.add(file.Path, file.Bytes)
	if files.held.Len() < replicaLeftHeld {
		return nil
	}
	if files.spool == nil {
		spool, err := serverSpoolFile(files.dataDir, "replica-left")
		if err != nil {
			return err
		}
		files.spool = spool
	}
	written, err := files.held.WriteTo(files.spool)
	files.spooled += written
	return err
}

func (files *replicaLeftFiles) isOut(number int) bool {
	return files.out[number/64]&(1<<(number%64)) != 0
}

// takeOut has a file be out of the list.
func (files *replicaLeftFiles) takeOut(number int, file replicaLeftFile) {
	if files.isOut(number) {
		return
	}
	files.out[number/64] |= 1 << (number % 64)
	files.in--
	files.left = files.left.less(file)
}

// each hands over the files in the list from a place on, in their order, until
// take says that is enough.
func (files *replicaLeftFiles) each(from replicaLeftPlace, take func(at replicaLeftPlace, file replicaLeftFile) (more bool, err error)) error {
	readers := []io.Reader{}
	if from.at < files.spooled {
		readers = append(readers, io.NewSectionReader(files.spool, from.at, files.spooled-from.at))
	}
	readers = append(readers, bytes.NewReader(files.held.Bytes()[max(from.at-files.spooled, 0):]))
	input, path := bufio.NewReaderSize(io.MultiReader(readers...), 64<<10), []byte{}
	for at := from; at.number < files.count; {
		length, err := binary.ReadUvarint(input)
		if err != nil {
			return errors.Join(errReplicaLeftListInvalid, err)
		}
		if uint64(cap(path)) < length {
			path = make([]byte, length)
		}
		path = path[:length]
		if _, err := io.ReadFull(input, path); err != nil {
			return errors.Join(errReplicaLeftListInvalid, err)
		}
		size, err := binary.ReadUvarint(input)
		if err != nil {
			return errors.Join(errReplicaLeftListInvalid, err)
		}
		if !files.isOut(at.number) {
			if more, err := take(at, replicaLeftFile{Path: string(path), Bytes: int64(size)}); err != nil || !more {
				return err
			}
		}
		at.number++
		at.at += int64(uvarintLength(length)) + int64(length) + int64(uvarintLength(size))
	}
	return nil
}

func uvarintLength(number uint64) int {
	return len(binary.AppendUvarint(make([]byte, 0, binary.MaxVarintLen64), number))
}

// drop lets go of the list.
func (files *replicaLeftFiles) drop() {
	if files == nil || files.spool == nil {
		return
	}
	_ = files.spool.Close()
	_ = os.Remove(files.spool.Name())
	files.spool = nil
}

// writeTo writes the list as it is at the place (replicaLeftList).
func (files *replicaLeftFiles) writeTo(output io.Writer) error {
	head, err := json.Marshal(replicaLeftList{Format: replicaLeftFormat, Version: replicaLeftVersion, Files: []replicaLeftFile{}})
	if err != nil {
		return err
	}
	// The files come last, before "]}".
	buffered := bufio.NewWriterSize(output, 64<<10)
	_, _ = buffered.Write(head[:len(head)-2])
	first := true
	if err := files.each(replicaLeftPlace{}, func(_ replicaLeftPlace, file replicaLeftFile) (bool, error) {
		raw, err := json.Marshal(file)
		if err != nil {
			return false, err
		}
		if !first {
			_ = buffered.WriteByte(',')
		}
		first = false
		_, err = buffered.Write(raw)
		return true, err
	}); err != nil {
		return err
	}
	_, _ = buffered.WriteString("]}")
	return buffered.Flush()
}

// putAt writes the list at the place. A long one goes beside its name first, and
// takes the name once it is whole: whoever reads the place meanwhile finds the
// one before, or for a moment none, and looks again.
func (files *replicaLeftFiles) putAt(store scheduledBackupStore, key *scheduledBackupKey, path string) error {
	if err := store.MakeDir(replicaLeftFolder()); err != nil {
		return err
	}
	if files.spool == nil {
		raw := bytes.Buffer{}
		if err := files.writeTo(&raw); err != nil {
			return err
		}
		if key != nil {
			sealed := bytes.Buffer{}
			if err := key.seal(&sealed, bytes.NewReader(raw.Bytes())); err != nil {
				return err
			}
			raw = sealed
		}
		return store.Replace(path, raw.Bytes())
	}
	coming := path + replicaLeftComing
	if err := store404(store.RemoveAll(coming)); err != nil {
		return err
	}
	output, err := store.Create(coming)
	if err != nil {
		return err
	}
	sealed, err := key.writer(output)
	if err != nil {
		return errors.Join(err, output.Close(), store.RemoveAll(coming))
	}
	writeErr := files.writeTo(sealed)
	if err := errors.Join(writeErr, sealed.Close(), output.Close()); err != nil {
		return errors.Join(err, store404(store.RemoveAll(coming)))
	}
	return errors.Join(store404(store.RemoveAll(path)), store.Rename(coming, path))
}

// replicaLeftComing ends the name of a list on its way to the place.
const replicaLeftComing = ".coming"

// replicaLeftMarks find a file's number in a list by its path: as much of each
// path as no two share, in order.
type replicaLeftMarks []replicaLeftMark

type replicaLeftMark struct {
	mark   replicaFileMark
	number uint32
}

func (mark replicaLeftMark) compare(other replicaLeftMark) int {
	return bytes.Compare(mark.mark[:], other.mark[:])
}

func markReplicaLeft(files *replicaLeftFiles) (replicaLeftMarks, error) {
	marks := make(replicaLeftMarks, 0, files.in)
	err := files.each(replicaLeftPlace{}, func(at replicaLeftPlace, file replicaLeftFile) (bool, error) {
		marks = append(marks, replicaLeftMark{replicaFileMarkOf(file.Path), uint32(at.number)})
		return true, nil
	})
	slices.SortFunc(marks, replicaLeftMark.compare)
	return marks, err
}

func (marks replicaLeftMarks) number(path string) (int, bool) {
	at, found := slices.BinarySearchFunc(marks, replicaLeftMark{mark: replicaFileMarkOf(path)}, replicaLeftMark.compare)
	if !found {
		return 0, false
	}
	return int(marks[at].number), true
}

// replicaLeftAnswer is what the server that took over wants of a list, as its
// answer was last read. Of what it names, only what is in the list counts.
type replicaLeftAnswer struct {
	modified time.Time
	bytes    int64
	// asks is how many files it names, wanted the numbers of those in the
	// list, from the first of them, and left what they are.
	asks   int
	wanted []uint64
	from   replicaLeftPlace
	left   replicaFilesLeft
}

func (answer *replicaLeftAnswer) wants(number int) bool {
	return answer.wanted[number/64]&(1<<(number%64)) != 0
}

// read reads the answer where it is another than the last, and says whether
// there is one.
func (answer *replicaLeftAnswer) read(source *replicaSource, path string, files *replicaLeftFiles, marks replicaLeftMarks) (bool, error) {
	entry, err := source.store.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if answer.wanted != nil && answer.modified.Equal(entry.Modified) && answer.bytes == entry.Size {
		return true, nil
	}
	read := replicaLeftAnswer{modified: entry.Modified, bytes: entry.Size, wanted: make([]uint64, len(files.out))}
	answered, err := readReplicaLeftList(source.store, source.key, path, func(file replicaLeftFile) error {
		read.asks++
		if number, held := marks.number(file.Path); held {
			read.wanted[number/64] |= 1 << (number % 64)
		}
		return nil
	})
	if err != nil || !answered {
		return false, err
	}
	first := true
	if err := files.each(replicaLeftPlace{}, func(at replicaLeftPlace, file replicaLeftFile) (bool, error) {
		if !read.wants(at.number) {
			return true, nil
		}
		if first {
			read.from, first = at, false
		}
		read.left.add(file.Path, file.Bytes)
		return true, nil
	}); err != nil {
		return false, err
	}
	*answer = read
	return true, nil
}

// A file left behind is kept as its order goes by it.

func (file replicaFileRanked) heldBytes() int { return len(file.path) + 96 }

func (file replicaFileRanked) writeTo(output *bufio.Writer) error {
	failed := byte(0)
	if file.failed {
		failed = 1
	}
	head := []byte{failed, byte(file.rank)}
	head = binary.AppendVarint(head, file.modified.UnixNano())
	head = binary.AppendUvarint(binary.AppendUvarint(head, uint64(file.bytes)), uint64(len(file.path)))
	_, _ = output.Write(head)
	_, err := output.WriteString(file.path)
	return err
}

func (replicaFileRanked) readFrom(input *bufio.Reader) (replicaFileRanked, error) {
	file, head := replicaFileRanked{}, [2]byte{}
	if _, err := io.ReadFull(input, head[:]); err != nil {
		return file, err
	}
	file.failed, file.rank = head[0] == 1, int(head[1])
	modified, err := binary.ReadVarint(input)
	if err != nil {
		return file, err
	}
	size, err := binary.ReadUvarint(input)
	if err != nil {
		return file, err
	}
	length, err := binary.ReadUvarint(input)
	if err != nil {
		return file, err
	}
	path := make([]byte, length)
	_, err = io.ReadFull(input, path)
	file.modified, file.bytes, file.path = time.Unix(0, modified), int64(size), string(path)
	return file, err
}
