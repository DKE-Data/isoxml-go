package efdi

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// ErrInvalidDeviceDescription means that the device description cannot be
// written as ISOXML: a value lies outside the range ISO 11783-10 allows, or
// a device object refers to an object of the wrong kind.
var ErrInvalidDeviceDescription = errors.New("efdi: invalid device description")

// ErrInvalidTimeLog means that a time log cannot be written as ISOXML.
var ErrInvalidTimeLog = errors.New("efdi: invalid time log")

var errRecordTimeRange = errors.New("record time outside the range of java.time.Instant")

// WriteISOXMLZip converts the set to an ISOXML transfer set and writes it
// as a zip; see WriteISOXML.
func (s *TimeLogSet) WriteISOXMLZip(w io.Writer) error {
	return s.Stream().WriteISOXMLZip(context.Background(), w)
}

// WriteISOXMLZip converts the set to an ISOXML transfer set and writes it
// as a zip; see WriteISOXML.
func (s *TimeLogStream) WriteISOXMLZip(ctx context.Context, w io.Writer) error {
	sw := isoxml.NewZipSetWriter(w)
	if err := s.WriteISOXML(ctx, sw); err != nil {
		return err
	}
	return sw.Close()
}

// WriteISOXML converts the set to an ISOXML transfer set as IO-Tool's Java
// converter (MainEfdiParser.isoxml) does, and writes it to w: the header
// and binary file of each time log, then TASKDATA.XML. It does not close
// w. The set needs a device description.
//
// The output equals Java's, with the canonical comparison of
// isoxml.CanonicalXML for the XML files and byte for byte for the binary
// files:
//   - The root has VersionMajor 4, VersionMinor 2 and DataTransferOrigin 1
//     (FMIS), whatever the device description says, and its software,
//     task controller and language attributes.
//   - Devices are numbered DVC1, DVC2, … and device elements DET1, DET2, …
//     across devices; each device numbers its value presentations, process
//     data, properties and elements, in this order, from 1. A device
//     element refers to a process data at most once among those that agree
//     in property, trigger methods, designator and value presentation, as
//     Java compares them by hash.
//   - Each time log with records gets a task, TSKn, named after the device
//     designators and the UTC day of its first record ("Sprayer_Tractor_
//     2024-05-01"), with status paused and one time log, TLGnnnnn. Time logs
//     without records are left out.
//   - The header logs north and east, the altitude when any record has one,
//     and fixes the position status to the last valid one (default 8,
//     simulated). Its DLVs are the distinct (device element, DDI) pairs in
//     order of appearance, told apart as Java does by device element number
//     XOR DDI.
//   - Records store UTC times and coordinates truncated to 10⁻⁷ degrees,
//     and the altitude (EFDI's millimetres) multiplied by 1000, as Java
//     does.
//   - The time log length (TLG B) is Java's estimate from the EFDI records,
//     which counts a value that a record logs twice, so it can exceed the
//     binary file.
//
// A time log that refers to a device element the description lacks, or
// whose length would exceed the TLG B range, keeps its task and TLG element
// but gets no file length and no files, as in Java.
//
// Where Java writes a broken zip, none, or a time log it cuts short,
// WriteISOXML fails: a value outside its attribute's range in the device
// description (ErrInvalidDeviceDescription), and, with ErrInvalidTimeLog,
// a time log with more than 255 value columns or a DDI above FFFF (Java
// writes an empty header file), a record time outside the range of
// java.time.Instant (Java ends the binary file before it), or a coordinate
// outside ±214.7483647 degrees or not a number (Java stores it cut to the
// int range, as nonsense).
//
// The set's records are all in memory; TimeLogStream.WriteISOXML writes
// the same files holding one record at a time.
func (s *TimeLogSet) WriteISOXML(w *isoxml.SetWriter) error {
	return s.Stream().WriteISOXML(context.Background(), w)
}

// WriteISOXML writes the files that TimeLogSet.WriteISOXML writes, and
// fails where it fails, but reads the records one at a time: each time log
// twice, first to learn its value columns and then to write it. It checks
// ctx before every RecordBatch records. On an error, part of the set may
// be written.
func (s *TimeLogStream) WriteISOXML(ctx context.Context, w *isoxml.SetWriter) error {
	dd := s.DeviceDescription
	if dd == nil {
		return ErrNoDeviceDescription
	}
	td, err := newTaskDataRoot(dd)
	if err != nil {
		return err
	}
	b := &isoxmlBuilder{td: td, dets: map[int64]*isoxml.DeviceElement{}}
	var deviceName strings.Builder
	for _, d := range dd.GetDevice() {
		if err := b.addDevice(d); err != nil {
			return err
		}
		deviceName.WriteString(d.GetDeviceDesignator())
		deviceName.WriteByte('_')
	}
	for _, src := range s.TimeLogs {
		if err := b.writeTimeLog(ctx, w, src, deviceName.String()); err != nil {
			return fmt.Errorf("%s: %w", src.Name, err)
		}
	}
	return w.WriteTaskData(td)
}

// newTaskDataRoot returns the root element with exactly the attributes
// Java writes: unset optional attributes stay absent rather than empty.
func newTaskDataRoot(dd *ISO11783_TaskData) (*isoxml.ISO11783TaskData, error) {
	attrs := []xml.Attr{
		{Name: xml.Name{Local: "VersionMajor"}, Value: string(isoxml.VersionMajorE2FDIS)},
		{Name: xml.Name{Local: "VersionMinor"}, Value: "2"},
		{Name: xml.Name{Local: "DataTransferOrigin"}, Value: string(isoxml.DataTransferOriginFMIS)},
		{Name: xml.Name{Local: "ManagementSoftwareManufacturer"}, Value: dd.GetManagementSoftwareManufacturer()},
	}
	optional := []struct{ name, value string }{
		{"ManagementSoftwareVersion", dd.GetManagementSoftwareVersion()},
		{"TaskControllerManufacturer", dd.GetTaskControllerManufacturer()},
		{"TaskControllerVersion", dd.GetTaskControllerVersion()},
		{"lang", dd.GetDataTransferLanguage()},
	}
	for _, o := range optional {
		if o.value != "" {
			attrs = append(attrs, xml.Attr{Name: xml.Name{Local: o.name}, Value: o.value})
		}
	}
	var buf bytes.Buffer
	e := xml.NewEncoder(&buf)
	start := xml.StartElement{Name: xml.Name{Local: "ISO11783_TaskData"}, Attr: attrs}
	if err := e.EncodeToken(start); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidDeviceDescription, err)
	}
	if err := e.EncodeToken(start.End()); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidDeviceDescription, err)
	}
	if err := e.Close(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidDeviceDescription, err)
	}
	td, err := isoxml.UnmarshalTaskData(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidDeviceDescription, err)
	}
	return td, nil
}

type isoxmlBuilder struct {
	td *isoxml.ISO11783TaskData
	// dets holds the device elements by their EFDI number; a later one
	// with the same number replaces an earlier one, as in Java.
	dets                       map[int64]*isoxml.DeviceElement
	dvcs, detCount, tsks, tlgs int
}

// deviceObject is a device object written so far, by its EFDI object ID.
type deviceObject struct {
	oid uint16
	dvp *isoxml.DeviceValuePresentation
	dpd *isoxml.DeviceProcessData
	dpt *isoxml.DeviceProperty
	det *isoxml.DeviceElement
	// hash is Java's hashCode of a DVP or DPD.
	hash int32
}

type deviceBuilder struct {
	dvc     *isoxml.Device
	objects map[uint32]*deviceObject
	oids    uint16
}

func (d *deviceBuilder) nextOID() (uint16, error) {
	if d.oids == math.MaxUint16 {
		return 0, fmt.Errorf("%w: more than %d device objects", ErrInvalidDeviceDescription, math.MaxUint16)
	}
	d.oids++
	return d.oids, nil
}

// presentation returns the DVP that EFDI object ID oid refers to, nil for
// none; Java fails on a reference to another kind of object.
func (d *deviceBuilder) presentation(oid uint32) (*deviceObject, error) {
	if oid == 0 {
		return nil, nil //nolint:nilnil // no reference is no error.
	}
	o := d.objects[oid]
	if o == nil {
		return nil, nil //nolint:nilnil // Java ignores a reference to a missing object.
	}
	if o.dvp == nil {
		return nil, fmt.Errorf("%w: object %d is not a device value presentation", ErrInvalidDeviceDescription, oid)
	}
	return o, nil
}

func checkDDI(ddi uint32) (string, error) {
	if ddi > math.MaxUint16 {
		return "", fmt.Errorf("%w: DDI %d", ErrInvalidDeviceDescription, ddi)
	}
	return fmt.Sprintf("%04X", ddi), nil
}

func (b *isoxmlBuilder) addDevice(e *Device) error {
	switch {
	case len(e.GetClientName()) > maxClientNameBytes:
		return fmt.Errorf("%w: client NAME of %d bytes", ErrInvalidDeviceDescription, len(e.GetClientName()))
	case len(e.GetDeviceStructureLabel()) > maxStructureLabelBytes:
		return fmt.Errorf("%w: structure label of %d bytes", ErrInvalidDeviceDescription, len(e.GetDeviceStructureLabel()))
	case len(e.GetDeviceLocalizationLabel()) != localizationLabelBytes:
		return fmt.Errorf("%w: localization label of %d bytes", ErrInvalidDeviceDescription, len(e.GetDeviceLocalizationLabel()))
	}
	b.dvcs++
	dvc := &isoxml.Device{
		DeviceId:                "DVC" + strconv.Itoa(b.dvcs),
		DeviceDesignator:        e.GetDeviceDesignator(),
		DeviceSoftwareVersion:   e.GetDeviceSoftwareVersion(),
		ClientNAME:              strings.ToUpper(hex.EncodeToString(e.GetClientName())),
		DeviceSerialNumber:      e.GetDeviceSerialNumber(),
		DeviceStructureLabel:    strings.ToUpper(hex.EncodeToString(e.GetDeviceStructureLabel())),
		DeviceLocalizationLabel: strings.ToUpper(hex.EncodeToString(e.GetDeviceLocalizationLabel())),
	}
	d := &deviceBuilder{dvc: dvc, objects: map[uint32]*deviceObject{}}
	for _, v := range e.GetDeviceValuePresentation() {
		if err := d.addValuePresentation(v); err != nil {
			return err
		}
	}
	for _, v := range e.GetDeviceProcessData() {
		if err := d.addProcessData(v); err != nil {
			return err
		}
	}
	for _, v := range e.GetDeviceProperty() {
		if err := d.addProperty(v); err != nil {
			return err
		}
	}
	for _, v := range e.GetDeviceElement() {
		det, err := b.addElement(d, v)
		if err != nil {
			return err
		}
		b.dets[v.GetDeviceElementId().GetNumber()] = det
	}
	b.td.Device = append(b.td.Device, dvc)
	return nil
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (d *deviceBuilder) addValuePresentation(e *DeviceValuePresentation) error {
	scale := e.GetScale()
	if math.IsNaN(scale) || math.IsInf(scale, 0) {
		return fmt.Errorf("%w: scale %v", ErrInvalidDeviceDescription, scale)
	}
	if e.GetNumberOfDecimals() > maxDecimals {
		return fmt.Errorf("%w: %d decimals", ErrInvalidDeviceDescription, e.GetNumberOfDecimals())
	}
	oid, err := d.nextOID()
	if err != nil {
		return err
	}
	offset := int32(e.GetOffset()) //nolint:gosec // G115: Java's (int) cast.
	dvp := &isoxml.DeviceValuePresentation{
		DeviceValuePresentationObjectId: oid,
		Offset:                          int64(offset),
		Scale:                           isoxml.Decimal(scale),
		NumberOfDecimals:                uint8(e.GetNumberOfDecimals()), //nolint:gosec // G115: checked above.
		UnitDesignator:                  e.GetUnitDesignator(),
	}
	d.dvc.DeviceValuePresentation = append(d.dvc.DeviceValuePresentation, dvp)
	d.objects[e.GetDeviceValuePresentationObjectId()] = &deviceObject{
		oid: oid,
		dvp: dvp,
		hash: javaObjectsHash(int32(e.GetNumberOfDecimals()), offset, javaDoubleHash(scale), //nolint:gosec // G115: at most 7.
			javaStringHash(optionalString(e.GetUnitDesignator()))),
	}
	return nil
}

func (d *deviceBuilder) addProcessData(e *DeviceProcessData) error {
	ddi, err := checkDDI(e.GetDeviceProcessDataDdi())
	if err != nil {
		return err
	}
	property, triggers := e.GetDeviceProcessDataProperty(), e.GetDeviceProcessDataTriggerMethods()
	if property > maxProperty || property&propertySettableAndControlSource == propertySettableAndControlSource {
		return fmt.Errorf("%w: process data property %d", ErrInvalidDeviceDescription, property)
	}
	if triggers > maxTriggerMethods {
		return fmt.Errorf("%w: trigger methods %d", ErrInvalidDeviceDescription, triggers)
	}
	oid, err := d.nextOID()
	if err != nil {
		return err
	}
	dpd := &isoxml.DeviceProcessData{
		DeviceProcessDataObjectId:       oid,
		DeviceProcessDataDDI:            ddi,
		DeviceProcessDataProperty:       isoxml.DeviceProcessDataProperty(property),
		DeviceProcessDataTriggerMethods: isoxml.DeviceProcessDataTriggerMethods(triggers),
		DeviceProcessDataDesignator:     e.GetDeviceProcessDataDesignator(),
	}
	dvp, err := d.presentation(e.GetDeviceValuePresentationObjectId())
	if err != nil {
		return err
	}
	var dvpHash int32
	if dvp != nil {
		dpd.DeviceValuePresentationObjectId = dvp.oid
		dvpHash = dvp.hash
	}
	d.dvc.DeviceProcessData = append(d.dvc.DeviceProcessData, dpd)
	d.objects[e.GetDeviceProcessDataObjectId()] = &deviceObject{
		oid: oid,
		dpd: dpd,
		hash: javaObjectsHash(int32(property), int32(triggers),
			javaStringHash(optionalString(e.GetDeviceProcessDataDesignator())), dvpHash),
	}
	return nil
}

func (d *deviceBuilder) addProperty(e *DeviceProperty) error {
	ddi, err := checkDDI(e.GetDevicePropertyDdi())
	if err != nil {
		return err
	}
	oid, err := d.nextOID()
	if err != nil {
		return err
	}
	dpt := &isoxml.DeviceProperty{
		DevicePropertyObjectId:   oid,
		DevicePropertyDDI:        ddi,
		DevicePropertyValue:      int64(int32(e.GetDevicePropertyValue())), //nolint:gosec // G115: Java's (int) cast.
		DevicePropertyDesignator: e.GetDevicePropertyDesignator(),
	}
	dvp, err := d.presentation(e.GetDeviceValuePresentationObjectId())
	if err != nil {
		return err
	}
	if dvp != nil {
		dpt.DeviceValuePresentationObjectId = dvp.oid
	}
	d.dvc.DeviceProperty = append(d.dvc.DeviceProperty, dpt)
	d.objects[e.GetDevicePropertyObjectId()] = &deviceObject{oid: oid, dpt: dpt}
	return nil
}

func (b *isoxmlBuilder) addElement(d *deviceBuilder, e *DeviceElement) (*isoxml.DeviceElement, error) {
	typ := e.GetDeviceElementType()
	if typ < 1 || typ > maxElementType {
		return nil, fmt.Errorf("%w: device element type %d", ErrInvalidDeviceDescription, typ)
	}
	if e.GetDeviceElementNumber() > maxElementNumber {
		return nil, fmt.Errorf("%w: device element number %d", ErrInvalidDeviceDescription, e.GetDeviceElementNumber())
	}
	var parent uint16
	if p := d.objects[e.GetParentObjectId()]; p != nil {
		if p.det == nil {
			return nil, fmt.Errorf("%w: parent object %d is not a device element", ErrInvalidDeviceDescription, e.GetParentObjectId())
		}
		parent = p.oid
	}
	oid, err := d.nextOID()
	if err != nil {
		return nil, err
	}
	b.detCount++
	det := &isoxml.DeviceElement{
		DeviceElementId:         "DET" + strconv.Itoa(b.detCount),
		DeviceElementObjectId:   oid,
		DeviceElementType:       isoxml.DeviceElementType(strconv.Itoa(int(typ))),
		DeviceElementDesignator: e.GetDeviceElementDesignator(),
		DeviceElementNumber:     uint16(e.GetDeviceElementNumber()), //nolint:gosec // G115: checked above.
		ParentObjectId:          parent,
	}
	var referenced []int32
	for _, ref := range e.GetDeviceObjectReference() {
		o := d.objects[ref.GetDeviceObjectId()]
		switch {
		case o == nil:
			continue
		case o.dpd != nil:
			if slices.Contains(referenced, o.hash) {
				continue
			}
			referenced = append(referenced, o.hash)
		case o.dpt == nil:
			continue
		}
		det.DeviceObjectReference = append(det.DeviceObjectReference, &isoxml.DeviceObjectReference{DeviceObjectId: o.oid})
	}
	d.dvc.DeviceElement = append(d.dvc.DeviceElement, det)
	d.objects[e.GetDeviceElementObjectId()] = &deviceObject{oid: oid, det: det}
	return det, nil
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// valueColumn is a DLV of a written time log.
type valueColumn struct {
	ddi uint32
	det *isoxml.DeviceElement
}

// positionStatuses are the PTN status values Java accepts.
var positionStatuses = map[int32]bool{0: true, 1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true, 8: true, 14: true, 15: true}

// Limits of ISO 11783-10 values, as IO-Tool's writer checks them.
const (
	maxClientNameBytes     = 8
	maxStructureLabelBytes = 39
	localizationLabelBytes = 7
	maxDecimals            = 7
	maxProperty            = 7
	// propertySettableAndControlSource are two properties that exclude
	// each other.
	propertySettableAndControlSource = 6
	maxTriggerMethods                = 31
	maxElementType                   = 7
	maxElementNumber                 = 4095
	maxValueColumns                  = 255
	// altitudeFactor is what Java multiplies EFDI's altitude in millimetres
	// with before it stores it as millimetres.
	altitudeFactor  = 1e3
	nanosPerSecond  = 1e9
	nanosPerMilli   = 1e6
	millisPerSecond = 1000
)

// Java's TimeLog.writeTime record sizes: time and two coordinates, plus
// the altitude, plus the value count; each value takes five bytes.
const (
	recordSize   = 15
	recordSizeUp = 19
	valueSize    = 5
	maxFileSize  = 4294967294
	// LocalDate.ofEpochDay's range.
	javaMinDay = -365243219162
	javaMaxDay = 365241780471
	// Instant's range in epoch seconds.
	javaMinInstant  = -31557014167219200
	javaMaxInstant  = 31556889864403199
	gpsEpoch        = 315532800 // 1980-01-01T00:00:00Z
	secondsInDay    = 86400
	statusSimulated = 8
)

func (b *isoxmlBuilder) writeTimeLog(ctx context.Context, w *isoxml.SetWriter, src *TimeLogSource, deviceName string) error {
	if src.Len() == 0 {
		return nil
	}
	l, err := b.scanTimeLog(ctx, src)
	if err != nil {
		return err
	}
	epochDay := l.firstStart / secondsInDay
	if epochDay < javaMinDay || epochDay > javaMaxDay {
		return nil // Java fails before it adds the task.
	}
	day := time.Unix(0, 0).UTC().AddDate(0, 0, int(epochDay))

	// Java adds the task and its time log before it reads the records, so
	// they stay, without a file length and without files, when it fails.
	b.tsks++
	b.tlgs++
	tlg := &isoxml.TimeLog{
		Filename:    fmt.Sprintf("TLG%05d", b.tlgs),
		TimeLogType: isoxml.TimeLogTypeBinary1,
	}
	b.td.Task = append(b.td.Task, &isoxml.Task{
		TaskId:         "TSK" + strconv.Itoa(b.tsks),
		TaskDesignator: deviceName + javaLocalDate(day.Year(), int(day.Month()), day.Day()),
		TaskStatus:     isoxml.TaskStatusPaused,
		TimeLog:        []*isoxml.TimeLog{tlg},
	})

	if !l.ok {
		return nil
	}
	tlg.Filelength = l.length

	header, err := timeLogHeader(l.columns, l.positionUp, l.status)
	if err != nil {
		return err
	}
	enc, err := w.CreateTimeLog(tlg, header)
	if err != nil {
		return err
	}
	err = src.eachRecord(ctx, func(t *Time) error {
		rec, err := timeLogRecord(t, header, l.index)
		if err == nil {
			err = enc.Encode(rec)
		}
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidTimeLog, err)
		}
		return nil
	})
	if err != nil {
		_ = enc.Close() // the first error is the one to report.
		return err
	}
	return enc.Close()
}

// timeLogLayout is what Java learns from the records of a time log before
// it writes them.
type timeLogLayout struct {
	// firstStart is the start of the first record in epoch seconds.
	firstStart int64
	// ok is false where Java fails: on a device element that the
	// description lacks, or a file length beyond the TLG B range.
	ok         bool
	columns    []valueColumn
	index      map[int32]int
	positionUp bool
	status     int32
	length     uint64
}

// scanTimeLog reads the records of a non-empty time log and returns their
// layout.
func (b *isoxmlBuilder) scanTimeLog(ctx context.Context, src *TimeLogSource) (*timeLogLayout, error) {
	l := &timeLogLayout{index: map[int32]int{}, status: statusSimulated, ok: true}
	var count, dlvCount int64
	err := src.eachRecord(ctx, func(t *Time) error {
		if count == 0 {
			l.firstStart = t.GetStart().GetSeconds()
		}
		count++
		pos := t.GetPositionStart()
		l.positionUp = l.positionUp || pos.GetPositionUp() != 0
		if s := int32(pos.GetPositionStatus()); positionStatuses[s] {
			l.status = s
		}
		for _, v := range t.GetDataLogValue() {
			dlvCount++
			key := columnKey(v)
			if _, ok := l.index[key]; ok {
				continue
			}
			n := v.GetDeviceElementIdRef().GetNumber()
			det := b.dets[n]
			if n == 0 || det == nil {
				l.ok = false
				return errStop
			}
			l.index[key] = len(l.columns)
			l.columns = append(l.columns, valueColumn{ddi: v.GetProcessDataDdi(), det: det})
		}
		return nil
	})
	if err != nil || !l.ok {
		return l, err
	}
	size := recordSize
	if l.positionUp {
		size = recordSizeUp
	}
	length := count*int64(size) + dlvCount*valueSize
	if length > maxFileSize {
		l.ok = false
		return l, nil
	}
	l.length = uint64(length) //nolint:gosec // G115: not negative.
	return l, nil
}

// columnKey is how Java tells the columns of a time log apart.
func columnKey(v *DataLogValue) int32 {
	return int32(v.GetDeviceElementIdRef().GetNumber()) ^ int32(v.GetProcessDataDdi()) //nolint:gosec // G115: Java's int arithmetic.
}

func timeLogHeader(columns []valueColumn, positionUp bool, status int32) (*isoxml.TimeLogHeader, error) {
	if len(columns) > maxValueColumns {
		return nil, fmt.Errorf("%w: %d value columns, at most %d", ErrInvalidTimeLog, len(columns), maxValueColumns)
	}
	statusByte := uint8(status) //nolint:gosec // G115: one of positionStatuses.
	h := &isoxml.TimeLogHeader{
		Type:   isoxml.TimeTypeEffective,
		Logged: isoxml.PositionFieldNorth | isoxml.PositionFieldEast,
		Fixed:  isoxml.TimeLogPosition{Fields: isoxml.PositionFieldStatus, Status: statusByte},
	}
	if positionUp {
		h.Logged |= isoxml.PositionFieldUp
	}
	for _, c := range columns {
		if c.ddi > math.MaxUint16 {
			return nil, fmt.Errorf("%w: DDI %d", ErrInvalidTimeLog, c.ddi)
		}
		ddi := fmt.Sprintf("%04X", c.ddi)
		h.DataLogValues = append(h.DataLogValues, &isoxml.DataLogValue{ProcessDataDDI: ddi, DeviceElementIdRef: c.det.DeviceElementId})
		h.DDIs = append(h.DDIs, uint16(c.ddi))
	}
	return h, nil
}

func timeLogRecord(t *Time, h *isoxml.TimeLogHeader, index map[int32]int) (*isoxml.TimeLogRecord, error) {
	if sec := t.GetStart().GetSeconds(); sec < javaMinInstant || sec > javaMaxInstant {
		return nil, fmt.Errorf("%w: %d s", errRecordTimeRange, sec)
	}
	pos := t.GetPositionStart()
	rec := &isoxml.TimeLogRecord{
		HasTime: true,
		Time:    javaGPSTime(t.GetStart().GetSeconds(), t.GetStart().GetNanos()),
		Position: isoxml.TimeLogPosition{
			Fields: h.Logged,
			North:  isoxml.TruncateTimeLogDegrees(pos.GetPositionNorth()),
			East:   isoxml.TruncateTimeLogDegrees(pos.GetPositionEast()),
			Up:     javaDoubleToInt(float64(pos.GetPositionUp()) * altitudeFactor),
		},
	}
	values := make([]*int32, len(h.DataLogValues))
	for _, v := range t.GetDataLogValue() {
		raw := int32(v.GetProcessDataValue()) //nolint:gosec // G115: Java's (int) cast.
		values[index[columnKey(v)]] = &raw
	}
	for i, v := range values {
		if v != nil {
			rec.Values = append(rec.Values, isoxml.TimeLogValue{Index: i, DDI: h.DDIs[i], Raw: *v})
		}
	}
	return rec, nil
}

// javaGPSTime returns the record time Java's Task.GpsTime gives for an
// instant: the days since 1980-01-01 UTC and the milliseconds after them,
// both truncated toward zero and cut to the field widths.
func javaGPSTime(seconds int64, nanos int32) isoxml.TimeLogTime {
	// java.time.Duration between the GPS epoch and the instant.
	sec := seconds - gpsEpoch + floorDiv(int64(nanos), nanosPerSecond)
	ns := int64(nanos) - floorDiv(int64(nanos), nanosPerSecond)*nanosPerSecond
	days := sec / secondsInDay
	sec -= days * secondsInDay
	if sec < 0 { // Duration.toMillis rounds toward zero.
		sec++
		ns -= nanosPerSecond
	}
	ms := sec*millisPerSecond + ns/nanosPerMilli
	return isoxml.TimeLogTime{Days: uint16(days), Milliseconds: int32(ms)} //nolint:gosec // G115: Java's (short) and (int) casts.
}
