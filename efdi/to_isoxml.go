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

// WriteISOXML converts the set to an ISOXML transfer set and writes it to
// w: the header and binary file of each time log, then TASKDATA.XML. It
// does not close w. The set needs a device description.
//
//   - The root has VersionMajor 4, VersionMinor 2 and DataTransferOrigin 1
//     (FMIS), and the software, task controller and language attributes of
//     the device description.
//   - Devices are numbered DVC1, DVC2, … and device elements DET1, DET2, …
//     across devices; each device numbers its value presentations, process
//     data, properties and elements, in this order, from 1. A device
//     element refers to each process data DDI and each property DDI once:
//     a later reference to the same DDI is left out.
//   - Each time log with records gets a task, TSKn, named after the device
//     designators and the UTC day of its first record ("Sprayer_Tractor_
//     2024-05-01"), with status paused and one time log, TLGnnnnn. Time logs
//     without records are left out.
//   - The header logs north and east, the altitude when any record has one,
//     and the position status: fixed in the header when every record has
//     the same, logged in each record otherwise. Its DLVs are the distinct
//     (device element, DDI) pairs in order of appearance. When a record
//     logs a pair twice, the later value is written.
//   - Records store UTC times, coordinates rounded to 10⁻⁷ degrees and the
//     altitude in millimetres, as EFDI does. The time log length (TLG B) is
//     the length of the binary file.
//
// Where the set cannot be written as ISO 11783-10 describes it,
// WriteISOXML fails rather than write it cut or changed:
//   - with ErrInvalidDeviceDescription, a value outside its attribute's
//     range in the device description, such as an offset or property value
//     beyond 32 bits, a reference to a missing object or to one of the
//     wrong kind (a value presentation reference of 0 or 65535, the null
//     object ID, is none), two objects of a device with the same object ID, and two
//     device elements with the same UID number or one without;
//   - with ErrInvalidReference, a record value that refers to a device
//     element the description lacks;
//   - with ErrInvalidTimeLog, naming the time log and the record: more than
//     255 value columns or a DDI above FFFF, a record time before
//     1980-01-01 or after the 65535 days the binary file counts, a value,
//     an altitude or a position status beyond the width of its field, a
//     coordinate outside ±214.7483647 degrees or not a number, and a binary
//     file longer than TLG B can say.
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

// newTaskDataRoot returns the root element with the attributes of the
// device description: unset optional attributes stay absent rather than
// empty.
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
	// dets holds the device elements by their EFDI UID number.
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
}

type deviceBuilder struct {
	dvc     *isoxml.Device
	objects map[uint32]*deviceObject
	oids    uint16
}

// add allocates the next ISOXML object ID to o and records it under its
// EFDI object ID, which must be new in the device.
func (d *deviceBuilder) add(efdiOID uint32, o *deviceObject) (uint16, error) {
	if d.objects[efdiOID] != nil {
		return 0, fmt.Errorf("%w: two objects with object ID %d", ErrInvalidDeviceDescription, efdiOID)
	}
	if d.oids == math.MaxUint16 {
		return 0, fmt.Errorf("%w: more than %d device objects", ErrInvalidDeviceDescription, math.MaxUint16)
	}
	d.oids++
	o.oid = d.oids
	d.objects[efdiOID] = o
	return o.oid, nil
}

// object returns the object that EFDI object ID oid refers to.
func (d *deviceBuilder) object(oid uint32, what string) (*deviceObject, error) {
	o := d.objects[oid]
	if o == nil {
		return nil, fmt.Errorf("%w: %s refers to missing object %d", ErrInvalidDeviceDescription, what, oid)
	}
	return o, nil
}

// nullObjectID is ISO 11783-10's object ID for no object.
const nullObjectID = math.MaxUint16

// presentation returns the ISOXML object ID of the DVP that EFDI object ID
// oid refers to, 0 for none: 0 or the null object ID.
func (d *deviceBuilder) presentation(oid uint32, what string) (uint16, error) {
	if oid == 0 || oid == nullObjectID {
		return 0, nil
	}
	o, err := d.object(oid, what)
	if err != nil {
		return 0, err
	}
	if o.dvp == nil {
		return 0, fmt.Errorf("%w: object %d is not a device value presentation", ErrInvalidDeviceDescription, oid)
	}
	return o.oid, nil
}

func checkDDI(ddi uint32) (string, error) {
	if ddi > math.MaxUint16 {
		return "", fmt.Errorf("%w: DDI %d", ErrInvalidDeviceDescription, ddi)
	}
	return fmt.Sprintf("%04X", ddi), nil
}

// checkInt32 fails on a value beyond the 32 bits of an ISOXML attribute.
func checkInt32(v int64, what string) error {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return fmt.Errorf("%w: %s %d beyond 32 bits", ErrInvalidDeviceDescription, what, v)
	}
	return nil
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
	// The elements get their object IDs first, so that a parent may follow
	// its child.
	dets := make([]*isoxml.DeviceElement, len(e.GetDeviceElement()))
	for i, v := range e.GetDeviceElement() {
		det, err := b.addElement(d, v)
		if err != nil {
			return err
		}
		dets[i] = det
	}
	for i, v := range e.GetDeviceElement() {
		if err := d.linkElement(dets[i], v); err != nil {
			return err
		}
	}
	b.td.Device = append(b.td.Device, dvc)
	return nil
}

func (d *deviceBuilder) addValuePresentation(e *DeviceValuePresentation) error {
	scale := e.GetScale()
	if math.IsNaN(scale) || math.IsInf(scale, 0) {
		return fmt.Errorf("%w: scale %v", ErrInvalidDeviceDescription, scale)
	}
	if e.GetNumberOfDecimals() > maxDecimals {
		return fmt.Errorf("%w: %d decimals", ErrInvalidDeviceDescription, e.GetNumberOfDecimals())
	}
	if err := checkInt32(e.GetOffset(), "offset"); err != nil {
		return err
	}
	dvp := &isoxml.DeviceValuePresentation{
		Offset:           e.GetOffset(),
		Scale:            isoxml.Decimal(scale),
		NumberOfDecimals: uint8(e.GetNumberOfDecimals()), //nolint:gosec // G115: checked above.
		UnitDesignator:   e.GetUnitDesignator(),
	}
	oid, err := d.add(e.GetDeviceValuePresentationObjectId(), &deviceObject{dvp: dvp})
	if err != nil {
		return err
	}
	dvp.DeviceValuePresentationObjectId = oid
	d.dvc.DeviceValuePresentation = append(d.dvc.DeviceValuePresentation, dvp)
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
	dvp, err := d.presentation(e.GetDeviceValuePresentationObjectId(), "process data")
	if err != nil {
		return err
	}
	dpd := &isoxml.DeviceProcessData{
		DeviceProcessDataDDI:            ddi,
		DeviceProcessDataProperty:       isoxml.DeviceProcessDataProperty(property),
		DeviceProcessDataTriggerMethods: isoxml.DeviceProcessDataTriggerMethods(triggers),
		DeviceProcessDataDesignator:     e.GetDeviceProcessDataDesignator(),
		DeviceValuePresentationObjectId: dvp,
	}
	oid, err := d.add(e.GetDeviceProcessDataObjectId(), &deviceObject{dpd: dpd})
	if err != nil {
		return err
	}
	dpd.DeviceProcessDataObjectId = oid
	d.dvc.DeviceProcessData = append(d.dvc.DeviceProcessData, dpd)
	return nil
}

func (d *deviceBuilder) addProperty(e *DeviceProperty) error {
	ddi, err := checkDDI(e.GetDevicePropertyDdi())
	if err != nil {
		return err
	}
	if err := checkInt32(e.GetDevicePropertyValue(), "property value"); err != nil {
		return err
	}
	dvp, err := d.presentation(e.GetDeviceValuePresentationObjectId(), "property")
	if err != nil {
		return err
	}
	dpt := &isoxml.DeviceProperty{
		DevicePropertyDDI:               ddi,
		DevicePropertyValue:             e.GetDevicePropertyValue(),
		DevicePropertyDesignator:        e.GetDevicePropertyDesignator(),
		DeviceValuePresentationObjectId: dvp,
	}
	oid, err := d.add(e.GetDevicePropertyObjectId(), &deviceObject{dpt: dpt})
	if err != nil {
		return err
	}
	dpt.DevicePropertyObjectId = oid
	d.dvc.DeviceProperty = append(d.dvc.DeviceProperty, dpt)
	return nil
}

// addElement adds a device element without its parent and references,
// which linkElement sets once every element has its object ID.
func (b *isoxmlBuilder) addElement(d *deviceBuilder, e *DeviceElement) (*isoxml.DeviceElement, error) {
	typ := e.GetDeviceElementType()
	if typ < 1 || typ > maxElementType {
		return nil, fmt.Errorf("%w: device element type %d", ErrInvalidDeviceDescription, typ)
	}
	if e.GetDeviceElementNumber() > maxElementNumber {
		return nil, fmt.Errorf("%w: device element number %d", ErrInvalidDeviceDescription, e.GetDeviceElementNumber())
	}
	n := e.GetDeviceElementId().GetNumber()
	if n == 0 {
		return nil, fmt.Errorf("%w: device element %d without a UID number", ErrInvalidDeviceDescription, e.GetDeviceElementObjectId())
	}
	if b.dets[n] != nil {
		return nil, fmt.Errorf("%w: two device elements with UID number %d", ErrInvalidDeviceDescription, n)
	}
	b.detCount++
	det := &isoxml.DeviceElement{
		DeviceElementId:         "DET" + strconv.Itoa(b.detCount),
		DeviceElementType:       isoxml.DeviceElementType(strconv.Itoa(int(typ))),
		DeviceElementDesignator: e.GetDeviceElementDesignator(),
		DeviceElementNumber:     uint16(e.GetDeviceElementNumber()), //nolint:gosec // G115: checked above.
	}
	oid, err := d.add(e.GetDeviceElementObjectId(), &deviceObject{det: det})
	if err != nil {
		return nil, err
	}
	det.DeviceElementObjectId = oid
	b.dets[n] = det
	d.dvc.DeviceElement = append(d.dvc.DeviceElement, det)
	return det, nil
}

// linkElement sets the parent and the object references of a device
// element. It refers to each process data DDI and each property DDI once.
func (d *deviceBuilder) linkElement(det *isoxml.DeviceElement, e *DeviceElement) error {
	if p := e.GetParentObjectId(); p != 0 {
		o, err := d.object(p, "device element "+det.DeviceElementId)
		if err != nil {
			return err
		}
		if o.det == nil {
			return fmt.Errorf("%w: parent object %d is not a device element", ErrInvalidDeviceDescription, p)
		}
		det.ParentObjectId = o.oid
	}
	type referenced struct {
		property bool
		ddi      string
	}
	seen := map[referenced]bool{}
	for _, ref := range e.GetDeviceObjectReference() {
		o, err := d.object(ref.GetDeviceObjectId(), "device element "+det.DeviceElementId)
		if err != nil {
			return err
		}
		var key referenced
		switch {
		case o.dpd != nil:
			key = referenced{ddi: o.dpd.DeviceProcessDataDDI}
		case o.dpt != nil:
			key = referenced{property: true, ddi: o.dpt.DevicePropertyDDI}
		default:
			return fmt.Errorf("%w: device element %s refers to object %d, which is not a process data or property",
				ErrInvalidDeviceDescription, det.DeviceElementId, ref.GetDeviceObjectId())
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		det.DeviceObjectReference = append(det.DeviceObjectReference, &isoxml.DeviceObjectReference{DeviceObjectId: o.oid})
	}
	return nil
}

// columnKey tells the value columns of a time log apart.
type columnKey struct {
	det int64
	ddi uint32
}

func keyOf(v *DataLogValue) columnKey {
	return columnKey{det: v.GetDeviceElementIdRef().GetNumber(), ddi: v.GetProcessDataDdi()}
}

// valueColumn is a DLV of a written time log.
type valueColumn struct {
	ddi uint32
	det *isoxml.DeviceElement
}

// Limits of ISO 11783-10 values.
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
	// maxFileLength is the largest TLG B.
	maxFileLength = 4294967294
)

func (b *isoxmlBuilder) writeTimeLog(ctx context.Context, w *isoxml.SetWriter, src *TimeLogSource, deviceName string) error {
	if src.Len() == 0 {
		return nil
	}
	l, err := b.scanTimeLog(ctx, src)
	if err != nil {
		return err
	}
	header, err := timeLogHeader(l)
	if err != nil {
		return err
	}
	b.tsks++
	b.tlgs++
	tlg := &isoxml.TimeLog{
		Filename:    fmt.Sprintf("TLG%05d", b.tlgs),
		TimeLogType: isoxml.TimeLogTypeBinary1,
	}
	b.td.Task = append(b.td.Task, &isoxml.Task{
		TaskId:         "TSK" + strconv.Itoa(b.tsks),
		TaskDesignator: deviceName + l.firstStart.Format(time.DateOnly),
		TaskStatus:     isoxml.TaskStatusPaused,
		TimeLog:        []*isoxml.TimeLog{tlg},
	})

	enc, err := w.CreateTimeLog(tlg, header)
	if err != nil {
		return err
	}
	n := 0
	err = src.eachRecord(ctx, func(t *Time) error {
		n++
		rec, err := timeLogRecord(t, header, l.index)
		if err == nil {
			err = enc.Encode(rec)
		}
		if err != nil {
			if errors.Is(err, ErrInvalidTimeLog) {
				return fmt.Errorf("record %d: %w", n, err)
			}
			return fmt.Errorf("%w: record %d: %w", ErrInvalidTimeLog, n, err)
		}
		return nil
	})
	if err != nil {
		_ = enc.Close() // the first error is the one to report.
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	length := enc.Written()
	if length > maxFileLength {
		return fmt.Errorf("%w: binary file of %d bytes, TLG B allows at most %d", ErrInvalidTimeLog, length, maxFileLength)
	}
	tlg.Filelength = uint64(length) //nolint:gosec // G115: not negative.
	return nil
}

// timeLogLayout is what the records of a time log tell before they are
// written.
type timeLogLayout struct {
	// firstStart is the start of the first record.
	firstStart time.Time
	columns    []valueColumn
	index      map[columnKey]int
	positionUp bool
	// status is the position status of the first record, and
	// statusVaries whether another record has a different one.
	status       Position_PositionStatus
	statusVaries bool
}

// scanTimeLog reads the records of a non-empty time log and returns their
// layout.
func (b *isoxmlBuilder) scanTimeLog(ctx context.Context, src *TimeLogSource) (*timeLogLayout, error) {
	l := &timeLogLayout{index: map[columnKey]int{}}
	n := 0
	return l, src.eachRecord(ctx, func(t *Time) error {
		n++
		pos := t.GetPositionStart()
		status := pos.GetPositionStatus()
		if status < 0 || status > math.MaxUint8 {
			return fmt.Errorf("%w: record %d: position status %d", ErrInvalidTimeLog, n, status)
		}
		if n == 1 {
			l.firstStart = t.GetStart().AsTime()
			l.status = status
		}
		l.statusVaries = l.statusVaries || status != l.status
		l.positionUp = l.positionUp || pos.GetPositionUp() != 0
		for _, v := range t.GetDataLogValue() {
			key := keyOf(v)
			if _, ok := l.index[key]; ok {
				continue
			}
			det := b.dets[key.det]
			if key.det == 0 || det == nil {
				return fmt.Errorf("%w: record %d refers to device element %d", ErrInvalidReference, n, key.det)
			}
			l.index[key] = len(l.columns)
			l.columns = append(l.columns, valueColumn{ddi: v.GetProcessDataDdi(), det: det})
		}
		return nil
	})
}

func timeLogHeader(l *timeLogLayout) (*isoxml.TimeLogHeader, error) {
	if len(l.columns) > maxValueColumns {
		return nil, fmt.Errorf("%w: %d value columns, at most %d", ErrInvalidTimeLog, len(l.columns), maxValueColumns)
	}
	h := &isoxml.TimeLogHeader{
		Type:   isoxml.TimeTypeEffective,
		Logged: isoxml.PositionFieldNorth | isoxml.PositionFieldEast,
	}
	if l.positionUp {
		h.Logged |= isoxml.PositionFieldUp
	}
	if l.statusVaries {
		h.Logged |= isoxml.PositionFieldStatus
	} else {
		status := uint8(l.status) //nolint:gosec // G115: checked by scanTimeLog.
		h.Fixed = isoxml.TimeLogPosition{Fields: isoxml.PositionFieldStatus, Status: status}
	}
	for _, c := range l.columns {
		if c.ddi > math.MaxUint16 {
			return nil, fmt.Errorf("%w: DDI %d", ErrInvalidTimeLog, c.ddi)
		}
		ddi := fmt.Sprintf("%04X", c.ddi)
		h.DataLogValues = append(h.DataLogValues, &isoxml.DataLogValue{ProcessDataDDI: ddi, DeviceElementIdRef: c.det.DeviceElementId})
		h.DDIs = append(h.DDIs, uint16(c.ddi))
	}
	return h, nil
}

func timeLogRecord(t *Time, h *isoxml.TimeLogHeader, index map[columnKey]int) (*isoxml.TimeLogRecord, error) {
	start := t.GetStart()
	if err := start.CheckValid(); err != nil {
		return nil, err
	}
	tt, err := isoxml.TimeLogTimeOf(start.AsTime())
	if err != nil {
		return nil, err
	}
	pos := t.GetPositionStart()
	up := pos.GetPositionUp()
	if up < math.MinInt32 || up > math.MaxInt32 {
		return nil, fmt.Errorf("%w: altitude %d mm beyond 32 bits", ErrInvalidTimeLog, up)
	}
	rec := &isoxml.TimeLogRecord{
		HasTime: true,
		Time:    tt,
		Position: isoxml.TimeLogPosition{
			Fields: h.Logged,
			North:  pos.GetPositionNorth(),
			East:   pos.GetPositionEast(),
			Up:     int32(up),
			Status: uint8(pos.GetPositionStatus()), //nolint:gosec // G115: checked by scanTimeLog.
		},
	}
	values := make([]*int32, len(h.DataLogValues))
	for _, v := range t.GetDataLogValue() {
		raw := v.GetProcessDataValue()
		if raw < math.MinInt32 || raw > math.MaxInt32 {
			return nil, fmt.Errorf("%w: value %d of DDI %04X beyond 32 bits", ErrInvalidTimeLog, raw, v.GetProcessDataDdi())
		}
		r := int32(raw)
		values[index[keyOf(v)]] = &r
	}
	for i, v := range values {
		if v != nil {
			rec.Values = append(rec.Values, isoxml.TimeLogValue{Index: i, DDI: h.DDIs[i], Raw: *v})
		}
	}
	return rec, nil
}
