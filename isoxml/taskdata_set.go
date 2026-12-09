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
	// ErrTaskDataNotFound means that a transfer set has no TASKDATA.XML.
	ErrTaskDataNotFound = errors.New("no TASKDATA.XML in the transfer set")
	// ErrMissingFile means that TASKDATA.XML refers to an external file or
	// announces a link list that the transfer set lacks.
	ErrMissingFile = errors.New("file referenced by the transfer set is missing")
	// ErrSetTooLarge means that the XML files of a transfer set exceed the
	// limit set with WithMaxXMLBytes.
	ErrSetTooLarge = errors.New("transfer set exceeds the XML size limit")
)

// ReadOption configures how a transfer set is read.
type ReadOption func(*readOptions)

type readOptions struct {
	maxXMLBytes    int64
	maxBinaryBytes int64
	relaxed        bool
	warnings       *Warnings
}

// WithMaxXMLBytes limits the bytes that TASKDATA.XML, the external files and
// LINKLIST.XML may have together, after decompression. Reading a larger set
// fails with an error wrapping ErrSetTooLarge. Set it for untrusted input: a
// small zip can inflate to gigabytes of XML, and the whole model is held in
// memory. Zero or a negative value means no limit, which is the default.
// Binary files opened through Open are not counted.
func WithMaxXMLBytes(n int64) ReadOption {
	return func(o *readOptions) {
		o.maxXMLBytes = n
	}
}

// WithMaxBinaryBytes limits the bytes that ReadGrid and ReadBinaryPoints
// read from one grid or binary point file, after decompression. Reading a
// larger file fails with an error wrapping ErrSetTooLarge. Set it for
// untrusted input: WithMaxXMLBytes does not count binary files, and a
// decoded binary point takes about a hundred times the bytes of its record.
// Zero or a negative value means no limit, which is the default.
func WithMaxBinaryBytes(n int64) ReadOption {
	return func(o *readOptions) {
		o.maxBinaryBytes = n
	}
}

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
	// otherSetDirs are the directories of the other TASKDATA.XML files in
	// fsys. Files below them belong to other transfer sets.
	otherSetDirs []string
	// budget is the number of XML bytes still allowed, or negative when
	// there is no limit.
	budget int64
	// maxBinaryBytes limits each binary file decoded through the set, or is
	// zero when there is no limit.
	maxBinaryBytes int64
	// relaxed drops attribute values that do not parse and reports them to
	// warnings; see Relaxed.
	relaxed  bool
	warnings *Warnings
}

// ReadTaskDataSet reads the transfer set in fsys.
//
// TASKDATA.XML is found by name, ignoring case, at any depth of fsys, as
// IO-Tool does for uploaded zips. When several files match, the one closest
// to the root wins, and among those the first in lexical order. Companion
// files (external XML files, TLG, grid and binary point files) are also matched ignoring
// case: in the directory of TASKDATA.XML first, then in the closest other
// directory of fsys that does not hold another TASKDATA.XML.
//
// External files are parsed and merged; an external file that several XFR
// elements name is merged once. LINKLIST.XML is read when an AttachedFile
// announces it, or when it lies next to TASKDATA.XML. A missing external
// file, or an announced but missing LINKLIST.XML, is an error wrapping
// ErrMissingFile. Binary files are only listed, see BinaryFiles.
func ReadTaskDataSet(fsys fs.FS, opts ...ReadOption) (*TaskDataSet, error) {
	o := readOptions{}
	for _, opt := range opts {
		opt(&o)
	}
	s := &TaskDataSet{fsys: fsys, byName: map[string][]string{}, budget: -1}
	if o.maxXMLBytes > 0 {
		s.budget = o.maxXMLBytes
	}
	if o.maxBinaryBytes > 0 {
		s.maxBinaryBytes = o.maxBinaryBytes
	}
	s.relaxed, s.warnings = o.relaxed, o.warnings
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
func ReadTaskDataSetDir(dir string, opts ...ReadOption) (*TaskDataSet, error) {
	if dir == "" {
		return nil, ErrFilePathEmpty
	}
	return ReadTaskDataSet(os.DirFS(dir), opts...)
}

// ReadTaskDataSetZip reads the transfer set in a zip archive. r must stay
// readable for as long as the set's files are opened through Open.
// Use WithMaxXMLBytes for uploaded archives.
func ReadTaskDataSetZip(r io.ReaderAt, size int64, opts ...ReadOption) (*TaskDataSet, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrReadingFile, err)
	}
	return ReadTaskDataSet(zr, opts...)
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
	BinaryFileKindPoint   BinaryFileKind = "PNT" // a binary Point: a file of points
)

// BinaryFileReference is a binary file that the set refers to.
type BinaryFileReference struct {
	Kind BinaryFileKind
	// Task is the Task that holds the element, or nil for a binary point
	// outside a Task (in a Partfield, for example).
	Task *Task
	// TimeLog is set when Kind is BinaryFileKindTimeLog.
	TimeLog *TimeLog
	// Grid is set when Kind is BinaryFileKindGrid.
	Grid *Grid
	// Point is set when Kind is BinaryFileKindPoint.
	Point *Point
	// Name is the file name without extension, as the element states it
	// (for example "TLG00001").
	Name string
	// HeaderPath is the path of a time log's XML header in the set, or empty
	// when the file is missing or Kind is not BinaryFileKindTimeLog.
	HeaderPath string
	// BinaryPath is the path of the .BIN file in the set, or empty when the
	// file is missing.
	BinaryPath string
}

// BinaryFiles lists the TLG and grid files of every Task, in document order,
// without reading them. Binary point files are listed by BinaryPointFiles.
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

// BinaryPointFiles lists the binary point files (PNT elements with a
// Filename) without reading them: for every Task in document order those in
// its treatment zones, then those of every Partfield (in its polygons, line
// strings, points and guidance groups). The references have the kind
// BinaryFileKindPoint; Task is nil for a point outside a Task.
func (s *TaskDataSet) BinaryPointFiles() []BinaryFileReference {
	var refs []BinaryFileReference
	for _, task := range s.TaskData.Task {
		for _, tzn := range task.TreatmentZone {
			refs = s.appendPointFiles(refs, task, tzn.Polygon, nil, nil)
		}
	}
	for _, pfd := range s.TaskData.Partfield {
		refs = s.appendPointFiles(refs, nil, pfd.Polygon, pfd.LineString, pfd.Point)
		for _, ggp := range pfd.GuidanceGroup {
			for _, gpn := range ggp.GuidancePattern {
				var lsgs []*LineString
				if gpn.LineString != nil {
					lsgs = []*LineString{gpn.LineString}
				}
				refs = s.appendPointFiles(refs, nil, gpn.BoundaryPolygon, lsgs, nil)
			}
			refs = s.appendPointFiles(refs, nil, ggp.BoundaryPolygon, nil, nil)
		}
	}
	return refs
}

// appendPointFiles appends the binary points among the polygons, line
// strings and points, in this order.
func (s *TaskDataSet) appendPointFiles(refs []BinaryFileReference, task *Task,
	polygons []*Polygon, lineStrings []*LineString, points []*Point,
) []BinaryFileReference {
	for _, pln := range polygons {
		refs = s.appendPointFiles(refs, task, nil, pln.LineString, nil)
	}
	for _, lsg := range lineStrings {
		refs = s.appendPointFiles(refs, task, nil, nil, lsg.Points)
	}
	for _, pnt := range points {
		if pnt.Filename == "" {
			continue
		}
		binary, _ := s.resolve(pnt.Filename + ".BIN")
		refs = append(refs, BinaryFileReference{
			Kind:       BinaryFileKindPoint,
			Task:       task,
			Point:      pnt,
			Name:       pnt.Filename,
			BinaryPath: binary,
		})
	}
	return refs
}

// ReadGrid reads and decodes the file of grid, which task holds. A missing
// file is an error wrapping ErrMissingFile; see Grid.DecodeCells for the
// others.
func (s *TaskDataSet) ReadGrid(task *Task, grid *Grid) (*GridCells, error) {
	f, err := s.openBinary(grid.Filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return grid.DecodeCells(task, s.limitBinary(f, grid.Filename))
}

// ReadBinaryPoints reads and decodes the binary point file that p names.
// A missing file is an error wrapping ErrMissingFile; see
// DecodeBinaryPoints for the others. It makes TaskDataSet a
// BinaryPointReader for the Geometry methods.
func (s *TaskDataSet) ReadBinaryPoints(p *Point) ([]PointGeometry, error) {
	f, err := s.openBinary(p.Filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return DecodeBinaryPoints(p, s.limitBinary(f, p.Filename))
}

// limitBinary applies WithMaxBinaryBytes to a binary file.
func (s *TaskDataSet) limitBinary(r io.Reader, name string) io.Reader {
	if s.maxBinaryBytes <= 0 {
		return r
	}
	remaining := s.maxBinaryBytes
	return &budgetReader{r: r, remaining: &remaining, name: name + ".BIN"}
}

func (s *TaskDataSet) openBinary(name string) (fs.File, error) {
	p, ok := s.resolve(name + ".BIN")
	if !ok {
		return nil, fmt.Errorf("%w: %s.BIN", ErrMissingFile, name)
	}
	f, err := s.fsys.Open(p)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrReadingFile, err)
	}
	return f, nil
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
		return fmt.Errorf("%w: %w", ErrReadingFile, err)
	}
	for _, paths := range s.byName {
		slices.Sort(paths)
	}
	return nil
}

func (s *TaskDataSet) readTaskData() error {
	if err := s.locateTaskData(); err != nil {
		return err
	}
	var td ISO11783TaskData
	if err := s.decode(s.TaskDataPath, &td); err != nil {
		return err
	}
	s.TaskData = &td
	return nil
}

// locateTaskData sets TaskDataPath and the directories of other sets.
func (s *TaskDataSet) locateTaskData() error {
	candidates := s.byName[strings.ToLower(TaskDataFilename)]
	if len(candidates) == 0 {
		return ErrTaskDataNotFound
	}
	s.TaskDataPath = slices.MinFunc(candidates, closerToRoot)
	s.dir = path.Dir(s.TaskDataPath)
	for _, c := range candidates {
		if d := path.Dir(c); d != s.dir && !slices.Contains(s.otherSetDirs, d) {
			s.otherSetDirs = append(s.otherSetDirs, d)
		}
	}
	return nil
}

func (s *TaskDataSet) mergeExternalFiles() error {
	s.ExternalFiles = s.TaskData.ExternalFileReference
	s.TaskData.ExternalFileReference = nil
	merged := map[string]bool{}
	for _, xfr := range s.ExternalFiles {
		p, ok := s.resolve(xfr.Filename + ".XML")
		if !ok {
			return fmt.Errorf("%w: %s.XML", ErrMissingFile, xfr.Filename)
		}
		if merged[p] {
			continue
		}
		merged[p] = true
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
	if ok && !announced && path.Dir(p) != s.dir {
		ok = false
	}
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

// resolve finds a companion file by name, ignoring case: next to
// TASKDATA.XML, or else in the closest directory that belongs to no other
// transfer set.
func (s *TaskDataSet) resolve(name string) (string, bool) {
	var found []string
	for _, p := range s.byName[strings.ToLower(name)] {
		if path.Dir(p) == s.dir {
			return p, true
		}
		if !s.inOtherSet(p) {
			found = append(found, p)
		}
	}
	if len(found) == 0 {
		return "", false
	}
	return slices.MinFunc(found, closerToRoot), true
}

func (s *TaskDataSet) inOtherSet(p string) bool {
	for _, d := range s.otherSetDirs {
		if d == "." || strings.HasPrefix(p, d+"/") {
			return true
		}
	}
	return false
}

// closerToRoot orders paths by depth, then lexically.
func closerToRoot(a, b string) int {
	if d := strings.Count(a, "/") - strings.Count(b, "/"); d != 0 {
		return d
	}
	return strings.Compare(a, b)
}

// decode decodes an XML file of the set, relaxed when the set is read
// with Relaxed.
func (s *TaskDataSet) decode(name string, v any) error {
	return s.decodeWith(name, v, s.relaxed)
}

func (s *TaskDataSet) decodeWith(name string, v any, relaxed bool) error {
	f, err := s.fsys.Open(name)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrReadingFile, err)
	}
	defer f.Close()
	var r io.Reader = f
	if s.budget >= 0 {
		r = &budgetReader{r: f, remaining: &s.budget}
	}
	d := NewXMLDecoder(r)
	if relaxed {
		defer relax(d, s.warnings, name)()
	}
	if err := d.Decode(v); err != nil {
		if errors.Is(err, ErrSetTooLarge) {
			return fmt.Errorf("%w: %s", err, name)
		}
		return fmt.Errorf("%w: %s: %w", ErrParsingXML, name, err)
	}
	return nil
}

// budgetReader fails with ErrSetTooLarge once more than *remaining bytes
// have been read through all readers sharing the budget.
type budgetReader struct {
	r         io.Reader
	remaining *int64
	// name, when set, is added to the error.
	name string
}

func (b *budgetReader) Read(p []byte) (int, error) {
	if *b.remaining <= 0 {
		var probe [1]byte
		n, err := b.r.Read(probe[:])
		if n > 0 {
			if b.name != "" {
				return 0, fmt.Errorf("%w: %s", ErrSetTooLarge, b.name)
			}
			return 0, ErrSetTooLarge
		}
		return 0, err
	}
	if int64(len(p)) > *b.remaining {
		p = p[:*b.remaining]
	}
	n, err := b.r.Read(p)
	*b.remaining -= int64(n)
	return n, err
}

// ErrNotTimeLog is returned by OpenTimeLog for a reference that is not a
// time log.
var ErrNotTimeLog = errors.New("binary file is not a time log")

// OpenTimeLog reads the header of a time log listed by BinaryFiles and
// opens its binary file for decoding. The header counts against the XML
// limit set with WithMaxXMLBytes. Of the options, only Relaxed applies; it
// relaxes the decoding of the records, not the header (see Relaxed). Close
// the decoder when done.
func (s *TaskDataSet) OpenTimeLog(ref *BinaryFileReference, opts ...ReadOption) (*TimeLogDecoder, error) {
	if ref.Kind != BinaryFileKindTimeLog {
		return nil, fmt.Errorf("%w: %s", ErrNotTimeLog, ref.Name)
	}
	if ref.HeaderPath == "" {
		return nil, fmt.Errorf("%w: %s.XML", ErrMissingFile, ref.Name)
	}
	if ref.BinaryPath == "" {
		return nil, fmt.Errorf("%w: %s.BIN", ErrMissingFile, ref.Name)
	}
	var raw timeLogHeaderXML
	if err := s.decodeWith(ref.HeaderPath, &raw, false); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidTimeLogHeader, err)
	}
	header, err := newTimeLogHeader(&raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ref.HeaderPath, err)
	}
	f, err := s.fsys.Open(ref.BinaryPath)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrReadingFile, err)
	}
	d := NewTimeLogDecoder(header, f, opts...)
	d.closer = f
	d.file = ref.BinaryPath
	return d, nil
}
