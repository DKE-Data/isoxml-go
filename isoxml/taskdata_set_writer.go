package isoxml

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	// ErrWritingFile wraps an I/O error while writing a file of a set.
	ErrWritingFile = errors.New("failed to write file")
	// ErrInvalidFileName means that a file of a set has an empty name, a
	// name with a directory, or the name of a file already written,
	// ignoring case.
	ErrInvalidFileName = errors.New("invalid file name")
	// ErrFileOpen means that a set writer was asked for a file, or to
	// close, while the previous file is still open.
	ErrFileOpen = errors.New("previous file of the set is still open")
)

// Permissions of the directory and the files NewDirSetWriter creates.
const (
	dirPerm  = 0o750
	filePerm = 0o640
)

// SetWriter writes the files of a transfer set into a zip archive or a
// directory, all next to each other, as IO-Tool's Java writer does:
// TASKDATA.XML, LINKLIST.XML, time logs, grids and any other file. Files
// are written one at a time: close each before creating the next. Names
// are unique ignoring case, because readers match them ignoring case.
type SetWriter struct {
	zip     *zip.Writer
	dir     string
	names   map[string]bool
	current *setFile
	// modified is the time stamp of zip entries.
	modified time.Time
}

// NewZipSetWriter returns a writer that writes a zip archive to w. Close
// finishes the archive; it does not close w.
func NewZipSetWriter(w io.Writer) *SetWriter {
	return &SetWriter{zip: zip.NewWriter(w), names: map[string]bool{}, modified: time.Now()}
}

// NewDirSetWriter returns a writer that writes files into the directory
// dir, which it creates when missing. It does not overwrite files.
func NewDirSetWriter(dir string) (*SetWriter, error) {
	if dir == "" {
		return nil, ErrFilePathEmpty
	}
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrWritingFile, err)
	}
	return &SetWriter{dir: dir, names: map[string]bool{}}, nil
}

type setFile struct {
	w       *SetWriter
	name    string
	writer  io.Writer
	closer  io.Closer
	written int64
}

func (f *setFile) Write(p []byte) (int, error) {
	if f.w.current != f {
		return 0, fmt.Errorf("%w: %s is closed", ErrWritingFile, f.name)
	}
	n, err := f.writer.Write(p)
	f.written += int64(n)
	if err != nil {
		return n, fmt.Errorf("%w: %s: %w", ErrWritingFile, f.name, err)
	}
	return n, nil
}

func (f *setFile) Close() error {
	if f.w.current != f {
		return nil
	}
	f.w.current = nil
	if f.closer != nil {
		if err := f.closer.Close(); err != nil {
			return fmt.Errorf("%w: %s: %w", ErrWritingFile, f.name, err)
		}
	}
	return nil
}

// Create starts a file of the set. name is a file name without directory,
// such as "TLG00001.BIN". Close the file before creating the next one.
func (w *SetWriter) Create(name string) (io.WriteCloser, error) {
	if w.current != nil {
		return nil, fmt.Errorf("%w: %s", ErrFileOpen, w.current.name)
	}
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidFileName, name)
	}
	key := strings.ToUpper(name)
	if w.names[key] {
		return nil, fmt.Errorf("%w: %s is already in the set", ErrInvalidFileName, name)
	}
	f := &setFile{w: w, name: name}
	if w.zip != nil {
		zw, err := w.zip.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: w.modified})
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrWritingFile, name, err)
		}
		f.writer = zw
	} else {
		path := filepath.Join(w.dir, name)
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, filePerm)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrWritingFile, err)
		}
		f.writer, f.closer = file, file
	}
	w.names[key] = true
	w.current = f
	return f, nil
}

// writeFile writes a whole file.
func (w *SetWriter) writeFile(name string, data []byte) error {
	f, err := w.Create(name)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close() // the write error is the one to report
		return err
	}
	return f.Close()
}

// WriteTaskData writes td as TASKDATA.XML with MarshalTaskData.
func (w *SetWriter) WriteTaskData(td *ISO11783TaskData) error {
	data, err := MarshalTaskData(td)
	if err != nil {
		return err
	}
	return w.writeFile(TaskDataFilename, data)
}

// WriteLinkList writes l as LINKLIST.XML with MarshalLinkList.
func (w *SetWriter) WriteLinkList(l *ISO11783LinkList) error {
	data, err := MarshalLinkList(l)
	if err != nil {
		return err
	}
	return w.writeFile(LinkListFilename, data)
}

// CreateTimeLog writes the header of the time log tlg as
// <Filename>.XML and returns an encoder for its records, which it writes
// to <Filename>.BIN. Close the encoder when done; its Written gives the
// size for tlg.Filelength, which CreateTimeLog does not set.
func (w *SetWriter) CreateTimeLog(tlg *TimeLog, header *TimeLogHeader) (*TimeLogEncoder, error) {
	if tlg.Filename == "" {
		return nil, fmt.Errorf("%w: time log without a file name", ErrInvalidFileName)
	}
	data, err := MarshalTimeLogHeader(header)
	if err != nil {
		return nil, err
	}
	if err := w.writeFile(tlg.Filename+".XML", data); err != nil {
		return nil, err
	}
	f, err := w.Create(tlg.Filename + ".BIN")
	if err != nil {
		return nil, err
	}
	enc := NewTimeLogEncoder(header, f)
	enc.closer = f
	return enc, nil
}

// WriteGrid writes the grid file of cells.Grid as <Filename>.BIN.
func (w *SetWriter) WriteGrid(cells *GridCells) error {
	if cells.Grid.Filename == "" {
		return fmt.Errorf("%w: grid without a file name", ErrInvalidFileName)
	}
	f, err := w.Create(cells.Grid.Filename + ".BIN")
	if err != nil {
		return err
	}
	if _, err := cells.WriteTo(f); err != nil {
		_ = f.Close() // the write error is the one to report
		return err
	}
	return f.Close()
}

// Close finishes the set. For a zip archive it writes the central
// directory; it does not close the underlying writer.
func (w *SetWriter) Close() error {
	if w.current != nil {
		return fmt.Errorf("%w: %s", ErrFileOpen, w.current.name)
	}
	if w.zip != nil {
		if err := w.zip.Close(); err != nil {
			return fmt.Errorf("%w: %w", ErrWritingFile, err)
		}
	}
	return nil
}

// Write writes the set to w: TaskData as TASKDATA.XML (with the content of
// the external files merged in, see TaskData), LinkList as LINKLIST.XML,
// and, copied unchanged, the time log headers and binary files that
// BinaryFiles and BinaryPointFiles list and the files that AttachedFile
// elements name. Files the set lacks are skipped, as reading skipped them.
// Files are named as the elements name them, with upper-case extensions.
// Write does not close w.
func (s *TaskDataSet) Write(w *SetWriter) error {
	for _, ref := range append(s.BinaryFiles(), s.BinaryPointFiles()...) {
		if ref.HeaderPath != "" {
			if err := s.copyFile(w, ref.HeaderPath, ref.Name+".XML"); err != nil {
				return err
			}
		}
		if ref.BinaryPath != "" {
			if err := s.copyFile(w, ref.BinaryPath, ref.Name+".BIN"); err != nil {
				return err
			}
		}
	}
	for _, afe := range s.TaskData.AttachedFile {
		name := afe.FilenameWithExtension
		if strings.EqualFold(name, LinkListFilename) {
			continue
		}
		if p, ok := s.resolve(name); ok {
			if err := s.copyFile(w, p, name); err != nil {
				return err
			}
		}
	}
	if s.LinkList != nil {
		if err := w.WriteLinkList(s.LinkList); err != nil {
			return err
		}
	}
	return w.WriteTaskData(s.TaskData)
}

// copyFile copies a file of the set, once: a file that several elements
// name is written for the first.
func (s *TaskDataSet) copyFile(w *SetWriter, from, name string) error {
	if w.names[strings.ToUpper(name)] {
		return nil
	}
	src, err := s.fsys.Open(from)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrReadingFile, err)
	}
	defer src.Close()
	dst, err := w.Create(name)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close() // the copy error is the one to report
		if errors.Is(err, ErrWritingFile) {
			return err
		}
		return fmt.Errorf("%w: %s: %w", ErrReadingFile, from, err)
	}
	return dst.Close()
}

// WriteZip writes the set as a zip archive to out; see Write.
func (s *TaskDataSet) WriteZip(out io.Writer) error {
	w := NewZipSetWriter(out)
	if err := s.Write(w); err != nil {
		return err
	}
	return w.Close()
}

// WriteDir writes the set into the directory dir; see Write.
func (s *TaskDataSet) WriteDir(dir string) error {
	w, err := NewDirSetWriter(dir)
	if err != nil {
		return err
	}
	if err := s.Write(w); err != nil {
		return err
	}
	return w.Close()
}
