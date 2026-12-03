package isoxml

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
)

// TaskDataFilename is the name of the main file of a transfer set.
const TaskDataFilename = "TASKDATA.XML"

var (
	ErrTaskDataNotFound = errors.New("isoxml: no TASKDATA.XML in the transfer set")
	ErrMissingFile      = errors.New("isoxml: file referenced by the transfer set is missing")
)

// TaskDataSet is a complete ISO 11783-10 transfer set: TASKDATA.XML with the
// content of its external files merged in, the link list, and the binary
// files the set refers to.
type TaskDataSet struct {
	// TaskData is TASKDATA.XML with the elements of every external file
	// appended to the matching top-level lists, in the order of the
	// references. Its ExternalFileReference list is empty; the references
	// are kept in ExternalFiles, so that marshalling TaskData writes one
	// self-contained TASKDATA.XML.
	TaskData *ISO11783TaskData
	// ExternalFiles are the XFR references that were merged into TaskData.
	ExternalFiles []*ExternalFileReference
	// LinkList is LINKLIST.XML, or nil when the set has none.
	LinkList *ISO11783LinkList
	// TaskDataPath is the path of TASKDATA.XML in the set's file system.
	TaskDataPath string

	fsys fs.FS
	dir  string
	// byName maps a lower-case file name to the paths of every file with
	// that name, sorted.
	byName map[string][]string
}

// ReadTaskDataSet reads the transfer set in fsys.
//
// TASKDATA.XML is found by name, ignoring case, at any depth of fsys, as
// IO-Tool does for uploaded zips. When several files match, the one closest
// to the root wins, and among those the first in lexical order. Companion
// files (external XML files, LINKLIST.XML, TLG and grid files) are also
// matched ignoring case: in the directory of TASKDATA.XML first, then
// anywhere in fsys.
//
// External files and LINKLIST.XML are parsed; a missing external file, or a
// LINKLIST.XML that an AttachedFile announces but the set lacks, is an error
// wrapping ErrMissingFile. Binary files are only listed, see BinaryFiles.
func ReadTaskDataSet(fsys fs.FS) (*TaskDataSet, error) {
	s := &TaskDataSet{fsys: fsys, byName: map[string][]string{}}
	if err := s.index(); err != nil {
		return nil, err
	}
	if err := s.readTaskData(); err != nil {
		return nil, err
	}
	if err := s.mergeExternalFiles(); err != nil {
		return nil, err
	}
	if err := s.readLinkList(); err != nil {
		return nil, err
	}
	return s, nil
}

// ReadTaskDataSetDir reads the transfer set in the directory dir.
func ReadTaskDataSetDir(dir string) (*TaskDataSet, error) {
	if dir == "" {
		return nil, ErrFilePathEmpty
	}
	return ReadTaskDataSet(os.DirFS(dir))
}

// ReadTaskDataSetZip reads the transfer set in a zip archive. r must stay
// readable for as long as the set's files are opened through Open.
func ReadTaskDataSetZip(r io.ReaderAt, size int64) (*TaskDataSet, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrReadingFile, err)
	}
	return ReadTaskDataSet(zr)
}

// Open opens a file of the set by its path in the set's file system, as
// returned in TaskDataPath and BinaryFileReference.
func (s *TaskDataSet) Open(name string) (fs.File, error) {
	return s.fsys.Open(name)
}

// BinaryFileKind is the kind of binary file a transfer set refers to.
type BinaryFileKind string

const (
	BinaryFileKindTimeLog BinaryFileKind = "TLG" // a TimeLog: an XML header and a binary file of records
	BinaryFileKindGrid    BinaryFileKind = "GRD" // a Grid: a binary file of cells
)

// BinaryFileReference is a binary file that a Task of the set refers to.
type BinaryFileReference struct {
	Kind BinaryFileKind
	Task *Task
	// TimeLog is set when Kind is BinaryFileKindTimeLog.
	TimeLog *TimeLog
	// Grid is set when Kind is BinaryFileKindGrid.
	Grid *Grid
	// Name is the file name without extension, as the element states it
	// (for example "TLG00001").
	Name string
	// HeaderPath is the path of a time log's XML header in the set, or empty
	// when the file is missing or Kind is BinaryFileKindGrid.
	HeaderPath string
	// BinaryPath is the path of the .BIN file in the set, or empty when the
	// file is missing.
	BinaryPath string
}

// BinaryFiles lists the TLG and grid files of every Task, in document order,
// without reading them.
func (s *TaskDataSet) BinaryFiles() []BinaryFileReference {
	var refs []BinaryFileReference
	for _, task := range s.TaskData.Task {
		for _, tlg := range task.TimeLog {
			header, _ := s.resolve(tlg.Filename + ".XML")
			binary, _ := s.resolve(tlg.Filename + ".BIN")
			refs = append(refs, BinaryFileReference{
				Kind:       BinaryFileKindTimeLog,
				Task:       task,
				TimeLog:    tlg,
				Name:       tlg.Filename,
				HeaderPath: header,
				BinaryPath: binary,
			})
		}
		for _, grd := range task.Grid {
			binary, _ := s.resolve(grd.Filename + ".BIN")
			refs = append(refs, BinaryFileReference{
				Kind:       BinaryFileKindGrid,
				Task:       task,
				Grid:       grd,
				Name:       grd.Filename,
				BinaryPath: binary,
			})
		}
	}
	return refs
}

func (s *TaskDataSet) index() error {
	err := fs.WalkDir(s.fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			key := strings.ToLower(d.Name())
			s.byName[key] = append(s.byName[key], p)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrReadingFile, err)
	}
	for _, paths := range s.byName {
		slices.Sort(paths)
	}
	return nil
}

func (s *TaskDataSet) readTaskData() error {
	candidates := s.byName[strings.ToLower(TaskDataFilename)]
	if len(candidates) == 0 {
		return ErrTaskDataNotFound
	}
	s.TaskDataPath = slices.MinFunc(candidates, func(a, b string) int {
		if d := strings.Count(a, "/") - strings.Count(b, "/"); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	s.dir = path.Dir(s.TaskDataPath)

	var td ISO11783TaskData
	if err := s.decode(s.TaskDataPath, &td); err != nil {
		return err
	}
	s.TaskData = &td
	return nil
}

func (s *TaskDataSet) mergeExternalFiles() error {
	s.ExternalFiles = s.TaskData.ExternalFileReference
	s.TaskData.ExternalFileReference = nil
	for _, xfr := range s.ExternalFiles {
		p, ok := s.resolve(xfr.Filename + ".XML")
		if !ok {
			return fmt.Errorf("%w: %s.XML", ErrMissingFile, xfr.Filename)
		}
		var contents ExternalFileContents
		if err := s.decode(p, &contents); err != nil {
			return err
		}
		contents.mergeInto(s.TaskData)
	}
	return nil
}

func (s *TaskDataSet) readLinkList() error {
	announced := slices.ContainsFunc(s.TaskData.AttachedFile, func(afe *AttachedFile) bool {
		return strings.EqualFold(afe.FilenameWithExtension, LinkListFilename)
	})
	p, ok := s.resolve(LinkListFilename)
	if !ok {
		if announced {
			return fmt.Errorf("%w: %s", ErrMissingFile, LinkListFilename)
		}
		return nil
	}
	var linkList ISO11783LinkList
	if err := s.decode(p, &linkList); err != nil {
		return err
	}
	s.LinkList = &linkList
	return nil
}

// resolve finds a companion file by name, ignoring case.
func (s *TaskDataSet) resolve(name string) (string, bool) {
	paths := s.byName[strings.ToLower(name)]
	if len(paths) == 0 {
		return "", false
	}
	for _, p := range paths {
		if path.Dir(p) == s.dir {
			return p, true
		}
	}
	return paths[0], true
}

func (s *TaskDataSet) decode(name string, v any) error {
	f, err := s.fsys.Open(name)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrReadingFile, err)
	}
	defer f.Close()
	if err := NewXMLDecoder(f).Decode(v); err != nil {
		return fmt.Errorf("%w: %s: %v", ErrParsingXML, name, err)
	}
	return nil
}
