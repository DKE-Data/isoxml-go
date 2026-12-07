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
// For a relaxed conversion, which skips these with a warning instead, see
// Relaxed and TimeLogSet.Stream.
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
//
// A relaxed stream (see Relaxed) skips, with a warning, what WriteISOXML
// fails on, and leaves out a time log whose records are all skipped. When
// it leaves out every time log that has records, it fails with
// ErrNoReadableTimeLog. It reads each record twice as well: the warnings
// come from the first read.
func (s *TimeLogStream) WriteISOXML(ctx context.Context, w *isoxml.SetWriter) error {
	dd := s.DeviceDescription
	if dd == nil {
		return ErrNoDeviceDescription
	}
	td, err := newTaskDataRoot(dd)
	if err != nil {
		return err
	}
	b := &isoxmlBuilder{td: td, dets: map[int64]*isoxml.DeviceElement{}, relax: s.relax}
	var deviceName strings.Builder
	for _, d := range dd.GetDevice() {
		if err := b.addDevice(d); err != nil {
			return err
		}
		deviceName.WriteString(d.GetDeviceDesignator())
		deviceName.WriteByte('_')
	}
	withRecords, written := 0, 0
	for _, src := range s.TimeLogs {
		ok, err := b.writeTimeLog(ctx, w, src, deviceName.String())
		if err != nil {
			return fmt.Errorf("%s: %w", src.Name, err)
		}
		if src.Len() > 0 {
			withRecords++
		}
		if ok {
			written++
		}
	}
	if s.relax.relaxed() && withRecords > 0 && written == 0 {
		return s.relax.fail()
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
	// relax, when set, skips what cannot be written.
	relax *relaxer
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
	relax   *relaxer
	// label names the EFDI device in warnings: "device 1".
	label string
}

// skip skips an element, or a reference, with EFDI object ID oid in
// relaxed mode, and returns err in strict mode.
func (d *deviceBuilder) skip(err error, kind WarningKind, oid uint32) error {
	return d.relax.skip(err, Warning{Kind: kind, File: DeviceDescriptionName, Element: fmt.Sprintf("%s object %d", d.label, oid)})
}

// reference returns the result of a reference lookup: in relaxed mode, a
// missing or wrong reference is skipped with a warning, and its object ID
// is 0.
func (d *deviceBuilder) reference(oid uint16, err error, from uint32) (uint16, error) {
	if err == nil {
		return oid, nil
	}
	return 0, d.skip(err, WarningSkippedReference, from)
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

// parent returns the ISOXML object ID of the parent of det, which EFDI
// object ID oid refers to.
func (d *deviceBuilder) parent(oid uint32, det *isoxml.DeviceElement) (uint16, error) {
	o, err := d.object(oid, "device element "+det.DeviceElementId)
	if err != nil {
		return 0, err
	}
	if o.det == nil {
		return 0, fmt.Errorf("%w: parent object %d is not a device element", ErrInvalidDeviceDescription, oid)
	}
	return o.oid, nil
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

// deviceLabels checks the lengths of the byte attributes of a device: in
// relaxed mode, one of the wrong length is written empty.
func (b *isoxmlBuilder) deviceLabels(e *Device, label string) (clientName, structure, localization []byte, err error) {
	clientName, structure, localization = e.GetClientName(), e.GetDeviceStructureLabel(), e.GetDeviceLocalizationLabel()
	checks := []struct {
		value *[]byte
		bad   bool
		what  string
		attr  string
	}{
		{&clientName, len(clientName) > maxClientNameBytes, "client NAME", "D"},
		{&structure, len(structure) > maxStructureLabelBytes, "structure label", "F"},
		{&localization, len(localization) != localizationLabelBytes, "localization label", "G"},
	}
	for _, c := range checks {
		if !c.bad {
			continue
		}
		err := fmt.Errorf("%w: %s of %d bytes", ErrInvalidDeviceDescription, c.what, len(*c.value))
		w := Warning{Kind: WarningDroppedAttribute, File: DeviceDescriptionName, Element: label + " " + c.attr}
		if err := b.relax.skip(err, w); err != nil {
			return nil, nil, nil, err
		}
		*c.value = nil
	}
	return clientName, structure, localization, nil
}

func (b *isoxmlBuilder) addDevice(e *Device) error {
	label := fmt.Sprintf("device %d", e.GetDeviceId().GetNumber())
	clientName, structure, localization, err := b.deviceLabels(e, label)
	if err != nil {
		return err
	}
	b.dvcs++
	dvc := &isoxml.Device{
		DeviceId:                "DVC" + strconv.Itoa(b.dvcs),
		DeviceDesignator:        e.GetDeviceDesignator(),
		DeviceSoftwareVersion:   e.GetDeviceSoftwareVersion(),
		ClientNAME:              strings.ToUpper(hex.EncodeToString(clientName)),
		DeviceSerialNumber:      e.GetDeviceSerialNumber(),
		DeviceStructureLabel:    strings.ToUpper(hex.EncodeToString(structure)),
		DeviceLocalizationLabel: strings.ToUpper(hex.EncodeToString(localization)),
	}
	d := &deviceBuilder{dvc: dvc, objects: map[uint32]*deviceObject{}, relax: b.relax, label: label}
	if err := d.addObjects(e); err != nil {
		return err
	}
	// The elements get their object IDs first, so that a parent may follow
	// its child. A relaxed conversion leaves the skipped ones nil.
	dets := make([]*isoxml.DeviceElement, len(e.GetDeviceElement()))
	for i, v := range e.GetDeviceElement() {
		det, err := b.addElement(d, v)
		if err != nil {
			if err := d.skip(err, WarningSkippedElement, v.GetDeviceElementObjectId()); err != nil {
				return err
			}
			continue
		}
		dets[i] = det
	}
	for i, v := range e.GetDeviceElement() {
		if dets[i] == nil {
			continue
		}
		if err := d.linkElement(dets[i], v); err != nil {
			return err
		}
	}
	b.td.Device = append(b.td.Device, dvc)
	return nil
}

// addObjects adds the value presentations, process data and properties of
// the device; a relaxed conversion skips those it cannot add.
func (d *deviceBuilder) addObjects(e *Device) error {
	for _, v := range e.GetDeviceValuePresentation() {
		if err := d.addValuePresentation(v); err != nil {
			if err := d.skip(err, WarningSkippedElement, v.GetDeviceValuePresentationObjectId()); err != nil {
				return err
			}
		}
	}
	for _, v := range e.GetDeviceProcessData() {
		if err := d.addProcessData(v); err != nil {
			if err := d.skip(err, WarningSkippedElement, v.GetDeviceProcessDataObjectId()); err != nil {
				return err
			}
		}
	}
	for _, v := range e.GetDeviceProperty() {
		if err := d.addProperty(v); err != nil {
			if err := d.skip(err, WarningSkippedElement, v.GetDevicePropertyObjectId()); err != nil {
				return err
			}
		}
	}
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
	if dvp, err = d.reference(dvp, err, e.GetDeviceProcessDataObjectId()); err != nil {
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
	if dvp, err = d.reference(dvp, err, e.GetDevicePropertyObjectId()); err != nil {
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
// A relaxed conversion skips a reference to a missing object or to one of
// the wrong kind.
func (d *deviceBuilder) linkElement(det *isoxml.DeviceElement, e *DeviceElement) error {
	if p := e.GetParentObjectId(); p != 0 {
		parent, err := d.parent(p, det)
		if det.ParentObjectId, err = d.reference(parent, err, e.GetDeviceElementObjectId()); err != nil {
			return err
		}
	}
	type referenced struct {
		property bool
		ddi      string
	}
	seen := map[referenced]bool{}
	for _, ref := range e.GetDeviceObjectReference() {
		o, err := d.object(ref.GetDeviceObjectId(), "device element "+det.DeviceElementId)
		var key referenced
		switch {
		case err != nil:
		case o.dpd != nil:
			key = referenced{ddi: o.dpd.DeviceProcessDataDDI}
		case o.dpt != nil:
			key = referenced{property: true, ddi: o.dpt.DevicePropertyDDI}
		default:
			err = fmt.Errorf("%w: device element %s refers to object %d, which is not a process data or property",
				ErrInvalidDeviceDescription, det.DeviceElementId, ref.GetDeviceObjectId())
		}
		if err != nil {
			if err := d.skip(err, WarningSkippedReference, e.GetDeviceElementObjectId()); err != nil {
				return err
			}
			continue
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

// writeTimeLog writes a time log with records as a task, and reports
// whether it wrote it: a relaxed conversion leaves out one whose records
// it all skips.
func (b *isoxmlBuilder) writeTimeLog(ctx context.Context, w *isoxml.SetWriter, src *TimeLogSource, deviceName string) (bool, error) {
	if src.Len() == 0 {
		return false, nil
	}
	l, err := b.scanTimeLog(ctx, src)
	if err != nil {
		return false, err
	}
	if l.kept == 0 {
		return false, nil
	}
	header, err := timeLogHeader(l)
	if err != nil {
		return false, err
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
		return false, err
	}
	relaxed := b.relax.relaxed()
	n := 0
	err = src.eachRecord(ctx, func(t *Time) error {
		n++
		if relaxed && recordProblem(t) != nil {
			return nil // scanTimeLog warned.
		}
		rec, err := timeLogRecord(t, header, l.index, relaxed)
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
		return false, err
	}
	if err := enc.Close(); err != nil {
		return false, err
	}
	length := enc.Written()
	if length > maxFileLength {
		return false, fmt.Errorf("%w: binary file of %d bytes, TLG B allows at most %d", ErrInvalidTimeLog, length, maxFileLength)
	}
	tlg.Filelength = uint64(length) //nolint:gosec // G115: not negative.
	return true, nil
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
	// kept is the number of records to write.
	kept int
}

// maxWarnedKeys bounds the value columns a relaxed scan remembers having
// warned about, so that it warns once per column; beyond, it warns per
// value.
const maxWarnedKeys = 1024

// scanTimeLog reads the records of a non-empty time log and returns their
// layout. A relaxed conversion leaves out, with a warning, a record that
// cannot be written, a value of a missing device element, of a DDI above
// FFFF or of a column beyond the 255th (warning once per column), and a
// value beyond 32 bits.
func (b *isoxmlBuilder) scanTimeLog(ctx context.Context, src *TimeLogSource) (*timeLogLayout, error) {
	l := &timeLogLayout{index: map[columnKey]int{}}
	r := b.relax
	warned := map[columnKey]bool{}
	n := 0
	return l, src.eachRecord(ctx, func(t *Time) error {
		n++
		at := Warning{File: src.Name, TimeLog: src.Filename(), Record: n}
		if r.relaxed() {
			if err := recordProblem(t); err != nil {
				at.Kind = WarningSkippedRecord
				return r.skip(err, at)
			}
		}
		pos := t.GetPositionStart()
		status := pos.GetPositionStatus()
		if status < 0 || status > math.MaxUint8 {
			return fmt.Errorf("%w: record %d: position status %d", ErrInvalidTimeLog, n, status)
		}
		if l.kept == 0 {
			l.firstStart = t.GetStart().AsTime()
			l.status = status
		}
		l.kept++
		l.statusVaries = l.statusVaries || status != l.status
		l.positionUp = l.positionUp || pos.GetPositionUp() != 0
		return b.scanValues(l, t, &at, warned)
	})
}

// scanValues adds the value columns of the record t, which at locates.
// warned holds the columns a relaxed conversion has warned about.
func (b *isoxmlBuilder) scanValues(l *timeLogLayout, t *Time, at *Warning, warned map[columnKey]bool) error {
	r := b.relax
	for _, v := range t.GetDataLogValue() {
		key := keyOf(v)
		if _, ok := l.index[key]; !ok {
			kind, err := b.addColumn(l, key, v, at.Record)
			if err != nil {
				if !r.relaxed() {
					return err
				}
				warnKey := key
				if kind == WarningSkippedReference {
					warnKey.ddi = 0 // once per device element
				}
				if !warned[warnKey] {
					at.Kind, at.Element = kind, columnLabel(kind, key)
					_ = r.skip(err, *at) // relaxed: no error.
					if len(warned) < maxWarnedKeys {
						warned[warnKey] = true
					}
				}
				continue
			}
		}
		if r.relaxed() {
			if err := valueProblem(v); err != nil {
				at.Kind, at.Element = WarningSkippedValue, columnLabel(WarningSkippedValue, key)
				_ = r.skip(err, *at) // relaxed: no error.
			}
		}
	}
	return nil
}

// addColumn adds the value column of key, which the value v of record n
// has. It fails on a missing device element, and in relaxed mode also on
// a DDI above FFFF and on a column beyond the 255th, which a strict
// conversion fails on once it has the columns; it returns the kind of
// warning a relaxed conversion gives.
func (b *isoxmlBuilder) addColumn(l *timeLogLayout, key columnKey, v *DataLogValue, n int) (WarningKind, error) {
	det := b.dets[key.det]
	if key.det == 0 || det == nil {
		return WarningSkippedReference, fmt.Errorf("%w: record %d refers to device element %d", ErrInvalidReference, n, key.det)
	}
	if b.relax.relaxed() {
		if key.ddi > math.MaxUint16 {
			return WarningSkippedValue, fmt.Errorf("%w: DDI %d", ErrInvalidTimeLog, key.ddi)
		}
		if len(l.columns) == maxValueColumns {
			return WarningSkippedValue, fmt.Errorf("%w: more than %d value columns", ErrInvalidTimeLog, maxValueColumns)
		}
	}
	l.index[key] = len(l.columns)
	l.columns = append(l.columns, valueColumn{ddi: v.GetProcessDataDdi(), det: det})
	return "", nil
}

// columnLabel names a value column in a warning of the kind: a skipped
// reference by its device element.
func columnLabel(kind WarningKind, key columnKey) string {
	if kind == WarningSkippedReference {
		return fmt.Sprintf("device element %d", key.det)
	}
	return fmt.Sprintf("device element %d DDI %04X", key.det, key.ddi)
}

// recordProblem returns why a record cannot be written, for a relaxed
// conversion: a start that is missing or invalid or outside the time
// log's range, a position status beyond a byte, an altitude beyond 32
// bits, or a coordinate out of range or not a number.
func recordProblem(t *Time) error {
	start := t.GetStart()
	if err := start.CheckValid(); err != nil {
		return fmt.Errorf("%w: start: %w", ErrInvalidTimeLog, err)
	}
	if _, err := isoxml.TimeLogTimeOf(start.AsTime()); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidTimeLog, err)
	}
	pos := t.GetPositionStart()
	if status := pos.GetPositionStatus(); status < 0 || status > math.MaxUint8 {
		return fmt.Errorf("%w: position status %d", ErrInvalidTimeLog, status)
	}
	if up := pos.GetPositionUp(); up < math.MinInt32 || up > math.MaxInt32 {
		return fmt.Errorf("%w: altitude %d mm beyond 32 bits", ErrInvalidTimeLog, up)
	}
	for _, c := range []struct {
		name string
		deg  float64
	}{{"north", pos.GetPositionNorth()}, {"east", pos.GetPositionEast()}} {
		if !coordinateFits(c.deg) {
			return fmt.Errorf("%w: %s %v out of range", ErrInvalidTimeLog, c.name, c.deg)
		}
	}
	return nil
}

// degreeResolution is the resolution of the coordinates of a binary time
// log.
const degreeResolution = 1e-7

// coordinateFits reports whether a coordinate in degrees fits the 32 bits
// of a binary time log, as isoxml.TimeLogEncoder checks it.
func coordinateFits(deg float64) bool {
	r := math.Round(deg / degreeResolution)
	return !math.IsNaN(r) && r >= math.MinInt32 && r <= math.MaxInt32
}

// valueProblem returns the error of a value beyond the 32 bits of a
// binary time log.
func valueProblem(v *DataLogValue) error {
	raw := v.GetProcessDataValue()
	if raw < math.MinInt32 || raw > math.MaxInt32 {
		return fmt.Errorf("%w: value %d of DDI %04X beyond 32 bits", ErrInvalidTimeLog, raw, v.GetProcessDataDdi())
	}
	return nil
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

// timeLogRecord returns the record of t for the header. A relaxed
// conversion leaves out the values that scanTimeLog left out.
func timeLogRecord(t *Time, h *isoxml.TimeLogHeader, index map[columnKey]int, relaxed bool) (*isoxml.TimeLogRecord, error) {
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
		i, ok := index[keyOf(v)]
		err := valueProblem(v)
		if relaxed && (!ok || err != nil) {
			continue
		}
		if err != nil {
			return nil, err
		}
		r := int32(v.GetProcessDataValue()) //nolint:gosec // G115: checked by valueProblem.
		values[i] = &r
	}
	for i, v := range values {
		if v != nil {
			rec.Values = append(rec.Values, isoxml.TimeLogValue{Index: i, DDI: h.DDIs[i], Raw: *v})
		}
	}
	return rec, nil
}
