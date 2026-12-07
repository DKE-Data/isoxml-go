package efdi

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// ErrInvalidReference means that a time log refers to a device element
// that the set does not have.
var ErrInvalidReference = errors.New("efdi: invalid reference")

// ErrDuplicateTimeLog means that two time logs have the same name.
var ErrDuplicateTimeLog = errors.New("efdi: duplicate time log")

// Number bases and widths of ISOXML attributes: DDIs are hexadecimal.
const (
	decimal     = 10
	hexadecimal = 16
	byteBits    = 8
	ddiBits     = 16
)

// ddiPGN is the DDI of a value logged from a parameter group.
const ddiPGN = 0xDFFE

// FromTaskDataSet converts the time logs of an ISOXML transfer set to an
// EFDI time log set. Time log record times are local times without a
// zone; loc gives it, and a nil loc fails with isoxml.ErrNoTimezone.
//
// Every time log of every task becomes a TimeLog named after its file
// (TLG00001.bin), with the type of its TLG C. Each record becomes a Time
// of type D_EFFECTIVE with its start, its position and a DataLogValue per
// logged value, in the order of the header's DLVs; when a record logs a
// DLV twice, the later value counts. The GPS UTC timestamp is set when
// the header logs both the GPS UTC time and date (PTN H and I). An empty
// binary file gives a TimeLog without records.
//
// With exactly one time log, the device description holds the devices
// that its DLVs refer to, or all devices when there are none; otherwise it holds
// all devices, in the order of TASKDATA.XML, and the time logs are sorted
// by name. UIDs keep the number of the ISOXML ID with its sign (DVC-1 is
// -1) and the ID as their URI.
//
// Broken input fails the conversion rather than being cut short or read
// as 0. With ErrInvalidTimeLog, it names the time log and the record or
// DLV:
//   - a record that cannot be read whole: one truncated by the end of the
//     file, and one with a value index the header lacks (bytes that do not
//     form a record show as one of these, as the records are read by their
//     layout: a record's time need not follow the one before);
//   - a parameter group DLV (DDI DFFE) without its PGN, start bit or stop
//     bit, and a TLG C that is not a number.
//
// A time log whose header or binary file is missing fails with
// isoxml.ErrMissingFile, and a header that cannot be parsed with
// isoxml.ErrInvalidTimeLogHeader. A DLV that refers to a device element
// the set lacks fails with ErrInvalidReference. A device attribute that
// does not parse, or a property value or value presentation offset outside
// the 32 bits of ISO 11783-10, fails with ErrInvalidDeviceDescription. Two time logs with the
// same file name fail with ErrDuplicateTimeLog.
//
// The result holds every record in memory, about 25 times the size of the
// binary files; StreamTaskDataSet converts without holding them. The
// values of one column share one UID message: clone it before changing
// it.
func FromTaskDataSet(set *isoxml.TaskDataSet, loc *time.Location) (*TimeLogSet, error) {
	stream, err := StreamTaskDataSet(context.Background(), set, loc)
	if err != nil {
		return nil, err
	}
	out := &TimeLogSet{DeviceDescription: stream.DeviceDescription}
	for _, src := range stream.TimeLogs {
		tl := headOf(src.head)
		tl.Time = make([]*Time, 0, src.Len())
		err := src.eachRecord(context.Background(), func(t *Time) error {
			tl.Time = append(tl.Time, t)
			return nil
		})
		if err != nil {
			return nil, err
		}
		out.TimeLogs = append(out.TimeLogs, &TimeLogFile{Name: src.Name, TimeLog: tl})
	}
	return out, nil
}

// StreamTaskDataSet converts the time logs of an ISOXML transfer set to an
// EFDI time log set for streaming: TimeLogStream.ExportZip writes the zip
// that FromTaskDataSet, TimeLogSet.Export and WriteZip write, holding one
// record at a time instead of all of them. It fails where FromTaskDataSet
// fails: it reads every time log once to check and count its records, and
// again whenever it is written. It checks ctx before every RecordBatch
// records.
//
// The set must stay readable while the stream is used; the readers of
// package isoxml read time log files only when they are opened.
func StreamTaskDataSet(ctx context.Context, set *isoxml.TaskDataSet, loc *time.Location) (*TimeLogStream, error) {
	if loc == nil {
		return nil, fmt.Errorf("%w: time log records", isoxml.ErrNoTimezone)
	}
	td := set.TaskData
	dets := map[string]deviceElementRef{}
	for _, dvc := range td.Device {
		for _, det := range dvc.DeviceElement {
			dets[det.DeviceElementId] = deviceElementRef{det: det, dvc: dvc}
		}
	}

	logs, err := convertTimeLogs(ctx, set, dets, loc)
	if err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	for _, l := range logs {
		if seen[l.src.Name] {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateTimeLog, l.src.Name)
		}
		seen[l.src.Name] = true
	}

	devices := td.Device
	if len(logs) == 1 {
		if l := logs[0]; len(l.devices) > 0 {
			devices = slices.DeleteFunc(slices.Clone(td.Device), func(d *isoxml.Device) bool { return !slices.Contains(l.devices, d) })
		}
	} else {
		slices.SortStableFunc(logs, func(a, b *convertedTimeLog) int {
			return cmp.Compare(a.src.Filename(), b.src.Filename())
		})
	}
	dd, err := deviceDescription(td, devices)
	if err != nil {
		return nil, err
	}
	out := &TimeLogStream{DeviceDescription: dd}
	for _, l := range logs {
		out.TimeLogs = append(out.TimeLogs, l.src)
	}
	return out, nil
}

// convertTimeLogs checks the time logs of the set in document order.
func convertTimeLogs(
	ctx context.Context, set *isoxml.TaskDataSet, dets map[string]deviceElementRef, loc *time.Location,
) ([]*convertedTimeLog, error) {
	var logs []*convertedTimeLog
	for _, ref := range set.BinaryFiles() {
		if ref.Kind != isoxml.BinaryFileKindTimeLog {
			continue
		}
		dec, err := openLayoutDecoder(set, &ref)
		if err != nil {
			return nil, fmt.Errorf("efdi: %s: %w", ref.Name, err)
		}
		l, err := checkTimeLog(ctx, set, &ref, dec, dets, loc)
		if cerr := dec.Close(); err == nil && cerr != nil {
			err = cerr
		}
		if err != nil {
			return nil, fmt.Errorf("efdi: %s: %w", ref.Name, err)
		}
		logs = append(logs, l)
	}
	return logs, nil
}

type deviceElementRef struct {
	det *isoxml.DeviceElement
	dvc *isoxml.Device
}

type convertedTimeLog struct {
	src *TimeLogSource
	// devices are those the DLVs refer to.
	devices []*isoxml.Device
}

// timeLogColumn is what a DataLogValue of a column needs.
type timeLogColumn struct {
	ddi                     uint16
	det                     *UID
	pgn                     uint64
	pgnStartBit, pgnStopBit uint32
}

// checkTimeLog reads the records of a time log to check them, and returns
// it with the number of its records and a source that converts them anew
// on each read.
func checkTimeLog(
	ctx context.Context, set *isoxml.TaskDataSet, ref *isoxml.BinaryFileReference, dec *layoutDecoder,
	dets map[string]deviceElementRef, loc *time.Location,
) (*convertedTimeLog, error) {
	l := &convertedTimeLog{}
	columns, err := l.resolveColumns(dec.Header(), dets)
	if err != nil {
		return nil, err
	}
	typ, err := strconv.ParseUint(string(ref.TimeLog.TimeLogType), decimal, byteBits)
	if err != nil {
		return nil, fmt.Errorf("%w: TLG C %q", ErrInvalidTimeLog, ref.TimeLog.TimeLogType)
	}
	src := &TimeLogSource{Name: ref.Name + ".bin", head: &TimeLog{Filename: ref.Name, TimeLogType: TimeLog_TimeLogType(typ)}, owned: true}
	src.open = func() (recordReader, error) {
		d, err := openLayoutDecoder(set, ref)
		if err != nil {
			return nil, fmt.Errorf("efdi: %s: %w", ref.Name, err)
		}
		return &tlgRecords{name: ref.Name, dec: d, columns: columns, loc: loc}, nil
	}
	l.src = src

	for {
		if src.n%RecordBatch == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		rec, err := dec.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if err := checkRecord(rec, src.n+1); err != nil {
			return nil, err
		}
		if _, err := rec.Time.Time(loc); err != nil {
			return nil, err
		}
		src.n++
	}
	return l, nil
}

// checkRecord fails on a record, the nth of its time log, that cannot be
// read whole: a truncated record and one with a value index that the
// header lacks. The records are read by their layout (see layoutDecoder),
// so a record's time may be anything a record can hold.
func checkRecord(rec *isoxml.TimeLogRecord, n int) error {
	switch rec.Issue {
	case isoxml.TimeLogIssueTruncated, isoxml.TimeLogIssueValueIndex:
		return fmt.Errorf("%w: record %d at byte %d: %s", ErrInvalidTimeLog, n, rec.Offset, rec.Issue)
	}
	return nil
}

// tlgRecords converts the records of a time log.
type tlgRecords struct {
	name    string
	dec     *layoutDecoder
	columns []timeLogColumn
	loc     *time.Location
	n       int
}

func (r *tlgRecords) next() (*Time, error) {
	rec, err := r.dec.Next()
	if errors.Is(err, io.EOF) {
		return nil, io.EOF
	}
	r.n++
	if err == nil {
		err = checkRecord(rec, r.n)
	}
	var t *Time
	if err == nil {
		t, err = convertRecord(rec, r.columns, r.loc)
	}
	if err != nil {
		return nil, fmt.Errorf("efdi: %s: %w", r.name, err)
	}
	return t, nil
}

func (r *tlgRecords) close() error {
	return r.dec.Close()
}

// hasPGNAttrs reports whether a DLV has a value in each of D, E and F, which
// a parameter group DLV needs. The model reads an absent or
// empty attribute as 0 but writes it back as read, so marshalling tells.
func hasPGNAttrs(dlv *isoxml.DataLogValue) bool {
	b, err := xml.Marshal(dlv)
	if err != nil {
		return false
	}
	var start struct {
		Attrs []xml.Attr `xml:",any,attr"`
	}
	if err := xml.Unmarshal(b, &start); err != nil {
		return false
	}
	found := 0
	for _, a := range start.Attrs {
		switch a.Name.Local {
		case "D", "E", "F":
			if a.Value != "" {
				found++
			}
		}
	}
	return found == len("DEF")
}

// resolveColumns resolves the DLVs of the header to columns, and records
// the devices they refer to. It fails on a DLV that refers to a device
// element the set lacks, and on a parameter group DLV (DDI DFFE) without
// its PGN, start bit or stop bit.
func (l *convertedTimeLog) resolveColumns(h *isoxml.TimeLogHeader, dets map[string]deviceElementRef) ([]timeLogColumn, error) {
	columns := make([]timeLogColumn, len(h.DataLogValues))
	for i, dlv := range h.DataLogValues {
		ref, ok := dets[dlv.DeviceElementIdRef]
		if !ok {
			return nil, fmt.Errorf("%w: DLV %d refers to device element %q", ErrInvalidReference, i, dlv.DeviceElementIdRef)
		}
		uid, err := toUID(ref.det.DeviceElementId)
		if err != nil {
			return nil, fmt.Errorf("DLV %d: %w", i, err)
		}
		columns[i] = timeLogColumn{ddi: h.DDIs[i], det: uid}
		if h.DDIs[i] == ddiPGN {
			if !hasPGNAttrs(dlv) {
				return nil, fmt.Errorf("%w: DLV %d has no PGN, start bit or stop bit", ErrInvalidTimeLog, i)
			}
			columns[i].pgn = dlv.DataLogPGN
			columns[i].pgnStartBit = uint32(dlv.DataLogPGNStartBit)
			columns[i].pgnStopBit = uint32(dlv.DataLogPGNStopBit)
		}
		if !slices.Contains(l.devices, ref.dvc) {
			l.devices = append(l.devices, ref.dvc)
		}
	}
	return columns, nil
}

func convertRecord(rec *isoxml.TimeLogRecord, columns []timeLogColumn, loc *time.Location) (*Time, error) {
	at, err := rec.Time.Time(loc)
	if err != nil {
		return nil, err
	}
	p := rec.Position
	pos := &Position{}
	if p.Fields.Has(isoxml.PositionFieldNorth) {
		pos.PositionNorth = p.North
	}
	if p.Fields.Has(isoxml.PositionFieldEast) {
		pos.PositionEast = p.East
	}
	if p.Fields.Has(isoxml.PositionFieldUp) {
		pos.PositionUp = int64(p.Up)
	}
	if p.Fields.Has(isoxml.PositionFieldStatus) {
		pos.PositionStatus = Position_PositionStatus(p.Status)
	}
	if p.Fields.Has(isoxml.PositionFieldPDOP) {
		pos.Pdop = float64(p.PDOP)
	}
	if p.Fields.Has(isoxml.PositionFieldHDOP) {
		pos.Hdop = float64(p.HDOP)
	}
	if p.Fields.Has(isoxml.PositionFieldSatellites) {
		pos.NumberOfSatellites = uint32(p.Satellites)
	}
	if p.Fields.Has(isoxml.PositionFieldGPSUTCTime | isoxml.PositionFieldGPSUTCDate) {
		gps := time.Date(1980, time.January, 1+int(p.GPSUTCDate), 0, 0, 0, 0, time.UTC).
			Add(time.Duration(p.GPSUTCTime) * time.Millisecond)
		pos.GpsUtcTimestamp = timestamppb.New(gps)
	}
	t := &Time{
		Start:         timestamppb.New(time.UnixMilli(at.UnixMilli())),
		Type:          Time_D_EFFECTIVE,
		PositionStart: pos,
	}
	for i, c := range columns {
		v, ok := rec.Value(i)
		if !ok {
			continue
		}
		t.DataLogValue = append(t.DataLogValue, &DataLogValue{
			ProcessDataDdi:     uint32(c.ddi),
			ProcessDataValue:   int64(v),
			DeviceElementIdRef: c.det,
			DataLogPgn:         c.pgn,
			DataLogPgnStartBit: c.pgnStartBit,
			DataLogPgnStopBit:  c.pgnStopBit,
		})
	}
	return t, nil
}

// idPattern is an ISOXML object ID: three upper-case letters and a
// number, negative for an object a task controller made.
var idPattern = regexp.MustCompile(`^[A-Z]{3}(-?\d+)$`)

// toUID returns the UID of an ISOXML object ID: its number, with its
// sign, and the ID as its URI.
func toUID(id string) (*UID, error) {
	m := idPattern.FindStringSubmatch(id)
	if m == nil {
		return nil, fmt.Errorf("%w: invalid ID %q", ErrInvalidReference, id)
	}
	n, err := strconv.ParseInt(m[1], decimal, 64)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid ID %q", ErrInvalidReference, id)
	}
	return &UID{Number: n, Uri: []string{id}}, nil
}

func deviceDescription(td *isoxml.ISO11783TaskData, devices []*isoxml.Device) (*ISO11783_TaskData, error) {
	var p attrParser
	minor := uint32(p.number("VersionMinor", td.VersionMinorAttr, decimal, byteBits)) //nolint:gosec // G115: at most 8 bits.
	dd := &ISO11783_TaskData{
		VersionMajor:                   ISO11783_TaskData_VersionMajor(p.enum("VersionMajor", string(td.VersionMajorAttr))),
		VersionMinor:                   minor,
		ManagementSoftwareManufacturer: td.ManagementSoftwareManufacturerAttr,
		ManagementSoftwareVersion:      td.ManagementSoftwareVersionAttr,
		TaskControllerManufacturer:     td.TaskControllerManufacturerAttr,
		TaskControllerVersion:          td.TaskControllerVersionAttr,
		DataTransferOrigin:             ISO11783_TaskData_DataTransferOrigin(p.enum("DataTransferOrigin", string(td.DataTransferOriginAttr))),
		DataTransferLanguage:           td.LangAttr,
	}
	if p.err != nil {
		return nil, p.err
	}
	for _, dvc := range devices {
		d, err := convertDevice(dvc)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", dvc.DeviceId, err)
		}
		dd.Device = append(dd.Device, d)
	}
	return dd, nil
}

// attrParser parses ISOXML attributes that the model keeps as strings,
// and keeps the first error.
type attrParser struct {
	err error
}

func (p *attrParser) fail(name, value string) {
	if p.err == nil {
		p.err = fmt.Errorf("%w: %s %q", ErrInvalidDeviceDescription, name, value)
	}
}

// number parses an unsigned number of at most bits bits.
func (p *attrParser) number(name, value string, base, bits int) uint64 {
	v, err := strconv.ParseUint(value, base, bits)
	if err != nil {
		p.fail(name, value)
	}
	return v
}

// enum parses an enumeration, a decimal number of one byte.
func (p *attrParser) enum(name, value string) int32 {
	return int32(p.number(name, value, decimal, byteBits)) //nolint:gosec // G115: at most 8 bits.
}

// ddi parses a hexadecimal DDI.
func (p *attrParser) ddi(name, value string) uint32 {
	return uint32(p.number(name, value, hexadecimal, ddiBits)) //nolint:gosec // G115: at most 16 bits.
}

// hex decodes a hexadecimal attribute.
func (p *attrParser) hex(name, value string) []byte {
	b, err := hex.DecodeString(value)
	if err != nil {
		p.fail(name, value)
	}
	return b
}

// int32Value returns v, which ISO 11783-10 holds to 32 bits.
func (p *attrParser) int32Value(name string, v int64) int64 {
	if v < math.MinInt32 || v > math.MaxInt32 {
		p.fail(name, strconv.FormatInt(v, decimal))
	}
	return v
}

func convertDevice(dvc *isoxml.Device) (*Device, error) {
	id, err := toUID(dvc.DeviceId)
	if err != nil {
		return nil, err
	}
	var p attrParser
	d := &Device{
		DeviceId:                id,
		DeviceDesignator:        dvc.DeviceDesignator,
		DeviceSoftwareVersion:   dvc.DeviceSoftwareVersion,
		ClientName:              p.hex("DVC D", dvc.ClientNAME),
		DeviceSerialNumber:      dvc.DeviceSerialNumber,
		DeviceStructureLabel:    p.hex("DVC F", dvc.DeviceStructureLabel),
		DeviceLocalizationLabel: p.hex("DVC G", dvc.DeviceLocalizationLabel),
	}
	for _, det := range dvc.DeviceElement {
		id, err := toUID(det.DeviceElementId)
		if err != nil {
			return nil, err
		}
		e := &DeviceElement{
			DeviceElementId:         id,
			DeviceElementObjectId:   uint32(det.DeviceElementObjectId),
			DeviceElementType:       DeviceElement_DeviceElementType(p.enum("DET C", string(det.DeviceElementType))),
			DeviceElementDesignator: det.DeviceElementDesignator,
			DeviceElementNumber:     uint32(det.DeviceElementNumber),
			ParentObjectId:          uint32(det.ParentObjectId),
		}
		for _, dor := range det.DeviceObjectReference {
			e.DeviceObjectReference = append(e.DeviceObjectReference, &DeviceObjectReference{DeviceObjectId: uint32(dor.DeviceObjectId)})
		}
		d.DeviceElement = append(d.DeviceElement, e)
	}
	for _, dpd := range dvc.DeviceProcessData {
		d.DeviceProcessData = append(d.DeviceProcessData, &DeviceProcessData{
			DeviceProcessDataObjectId:       uint32(dpd.DeviceProcessDataObjectId),
			DeviceProcessDataDdi:            p.ddi("DPD B", dpd.DeviceProcessDataDDI),
			DeviceProcessDataProperty:       uint32(dpd.DeviceProcessDataProperty),
			DeviceProcessDataTriggerMethods: uint32(dpd.DeviceProcessDataTriggerMethods),
			DeviceProcessDataDesignator:     dpd.DeviceProcessDataDesignator,
			DeviceValuePresentationObjectId: uint32(dpd.DeviceValuePresentationObjectId),
		})
	}
	for _, dpt := range dvc.DeviceProperty {
		d.DeviceProperty = append(d.DeviceProperty, &DeviceProperty{
			DevicePropertyObjectId:          uint32(dpt.DevicePropertyObjectId),
			DevicePropertyDdi:               p.ddi("DPT B", dpt.DevicePropertyDDI),
			DevicePropertyValue:             p.int32Value("DPT C", dpt.DevicePropertyValue),
			DevicePropertyDesignator:        dpt.DevicePropertyDesignator,
			DeviceValuePresentationObjectId: uint32(dpt.DeviceValuePresentationObjectId),
		})
	}
	for _, dvp := range dvc.DeviceValuePresentation {
		d.DeviceValuePresentation = append(d.DeviceValuePresentation, &DeviceValuePresentation{
			DeviceValuePresentationObjectId: uint32(dvp.DeviceValuePresentationObjectId),
			Offset:                          p.int32Value("DVP B", dvp.Offset),
			Scale:                           float64(dvp.Scale),
			NumberOfDecimals:                uint32(dvp.NumberOfDecimals),
			UnitDesignator:                  dvp.UnitDesignator,
		})
	}
	if p.err != nil {
		return nil, p.err
	}
	return d, nil
}
