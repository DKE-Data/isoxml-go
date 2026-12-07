package efdi

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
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

// Number bases of ISOXML attributes: DDIs are hexadecimal.
const (
	decimal     = 10
	hexadecimal = 16
)

// ddiPGN is the DDI of a value logged from a parameter group.
const ddiPGN = 0xDFFE

// FromTaskDataSet converts the time logs of an ISOXML transfer set to an
// EFDI time log set, as IO-Tool's Java converter (MainIsoXmlParser.efdi)
// does. Time log record times are local times without a zone; loc gives
// it, and a nil loc fails with isoxml.ErrNoTimezone.
//
// Every time log of every task becomes a TimeLog named after its file
// (TLG00001.bin). Each record becomes a Time of type D_EFFECTIVE with its
// start, its position and a DataLogValue per logged value, in the order
// of the header's DLVs. A time log whose header or binary file is missing
// is left out; a header that cannot be parsed, or a binary file without a
// record with a time, fails the conversion, as in Java. With
// exactly one time log, the device description holds the devices that its
// DLVs refer to, or all devices when there are none; otherwise it holds
// all devices and the time logs are sorted by name.
//
// Like IO-Tool, a time log ends before the first record that cannot be
// converted: a truncated last record that misses its time or a position
// value IO-Tool reads (it reads the GPS UTC time and date only when the
// header has both), a record with a value while a DLV of the header refers
// to a device element the set lacks, and a record with a value of a
// parameter group DLV (DDI DFFE) that lacks its PGN, start bit or stop bit.
// With exactly one time log, a DLV that refers to a missing device element
// fails the conversion, because the device description needs it. Two time
// logs with the same file name fail it too, as IO-Tool cannot write both.
//
// One difference: where a header fixes the position status, PDOP, HDOP or
// number of satellites, IO-Tool's reader mistakes the type of the value
// and ends the time log before its first record; Go converts the records.
// IO-Tool orders the devices of a single time log by a random key; Go
// keeps their order in TASKDATA.XML.
//
// The result holds every record in memory, about 25 times the size of the
// binary files; StreamTaskDataSet converts without holding them. The
// values of one column share one UID message: clone it before changing
// it.
//
// Like IO-Tool, the device description leaves the property of every
// device process data (DPD C) unset: IO-Tool's reader asks for it with the
// wrong type and gets 0.
func FromTaskDataSet(set *isoxml.TaskDataSet, loc *time.Location) (*TimeLogSet, error) {
	stream, err := StreamTaskDataSet(context.Background(), set, loc)
	if err != nil {
		return nil, err
	}
	out := &TimeLogSet{DeviceDescription: stream.DeviceDescription}
	for _, src := range stream.TimeLogs {
		tl := &TimeLog{Filename: src.Filename(), Time: make([]*Time, 0, src.Len())}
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
		l := logs[0]
		if l.refErr != nil {
			return nil, fmt.Errorf("efdi: %s: %w", l.src.Filename(), l.refErr)
		}
		if len(l.devices) > 0 {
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
		dec, err := set.OpenTimeLog(&ref)
		if errors.Is(err, isoxml.ErrMissingFile) {
			continue
		}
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
	// refErr is set when a DLV refers to a missing device element.
	refErr error
}

// timeLogColumn is what a DataLogValue of a column needs.
type timeLogColumn struct {
	ddi                     uint16
	det                     *UID
	pgn                     uint64
	pgnStartBit, pgnStopBit uint32
	// err is set when the device element's ID has no number.
	err error
}

// checkTimeLog reads the records of a time log as IO-Tool converts them,
// and returns it with the number of records it converts and a source that
// converts them anew on each read.
func checkTimeLog(
	ctx context.Context, set *isoxml.TaskDataSet, ref *isoxml.BinaryFileReference, dec *isoxml.TimeLogDecoder,
	dets map[string]deviceElementRef, loc *time.Location,
) (*convertedTimeLog, error) {
	h := dec.Header()
	l := &convertedTimeLog{}
	columns := l.resolveColumns(h, dets)
	src := &TimeLogSource{Name: ref.Name + ".bin", head: &TimeLog{Filename: ref.Name}, owned: true}
	src.open = func() (recordReader, error) {
		d, err := set.OpenTimeLog(ref)
		if err != nil {
			return nil, fmt.Errorf("efdi: %s: %w", ref.Name, err)
		}
		return &tlgRecords{name: ref.Name, dec: d, columns: columns, refErr: l.refErr, loc: loc}, nil
	}
	l.src = src

	// After the last convertible record, the rest is read only to find a
	// record with a time, which Java requires.
	converting, timed := true, false
	for i := 0; converting || !timed; i++ {
		if i%RecordBatch == 0 {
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
		timed = timed || rec.HasTime
		if converting = converting && convertible(rec, h, columns, l.refErr); !converting {
			continue
		}
		if _, err := rec.Time.Time(loc); err != nil {
			return nil, err
		}
		src.n++
	}
	if !timed {
		return nil, fmt.Errorf("%w: no record with a time", ErrInvalidTimeLog)
	}
	return l, nil
}

// tlgRecords converts the records of a time log up to the first that
// IO-Tool does not convert.
type tlgRecords struct {
	name    string
	dec     *isoxml.TimeLogDecoder
	columns []timeLogColumn
	refErr  error
	loc     *time.Location
	done    bool
}

func (r *tlgRecords) next() (*Time, error) {
	if r.done {
		return nil, io.EOF
	}
	rec, err := r.dec.Next()
	if err == nil && !convertible(rec, r.dec.Header(), r.columns, r.refErr) {
		err = io.EOF
	}
	var t *Time
	if err == nil {
		t, err = convertRecord(rec, r.columns, r.loc)
	}
	if err != nil {
		r.done = true
		if errors.Is(err, io.EOF) {
			return nil, io.EOF
		}
		return nil, fmt.Errorf("efdi: %s: %w", r.name, err)
	}
	return t, nil
}

func (r *tlgRecords) close() error {
	return r.dec.Close()
}

const gpsUTC = isoxml.PositionFieldGPSUTCTime | isoxml.PositionFieldGPSUTCDate

// hasPGNAttrs reports whether a DLV has a value in each of D, E and F, which
// IO-Tool parses for a parameter group DLV. The model reads an absent or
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
// the devices they refer to and whether one refers to a missing element.
func (l *convertedTimeLog) resolveColumns(h *isoxml.TimeLogHeader, dets map[string]deviceElementRef) []timeLogColumn {
	columns := make([]timeLogColumn, len(h.DataLogValues))
	for i, dlv := range h.DataLogValues {
		ref, ok := dets[dlv.DeviceElementIdRef]
		if !ok {
			if l.refErr == nil {
				l.refErr = fmt.Errorf("%w: DLV %d refers to device element %q", ErrInvalidReference, i, dlv.DeviceElementIdRef)
			}
			continue
		}
		uid, err := toUID(ref.det.DeviceElementId)
		columns[i] = timeLogColumn{ddi: h.DDIs[i], det: uid, err: err}
		if h.DDIs[i] == ddiPGN {
			if err == nil && !hasPGNAttrs(dlv) {
				columns[i].err = fmt.Errorf("%w: DLV %d has no PGN, start bit or stop bit", ErrInvalidTimeLog, i)
			}
			columns[i].pgn = dlv.DataLogPGN
			columns[i].pgnStartBit = uint32(dlv.DataLogPGNStartBit)
			columns[i].pgnStopBit = uint32(dlv.DataLogPGNStopBit)
		}
		if !slices.Contains(l.devices, ref.dvc) {
			l.devices = append(l.devices, ref.dvc)
		}
	}
	return columns
}

// convertible reports whether IO-Tool converts the record, or ends the
// time log before it.
func convertible(rec *isoxml.TimeLogRecord, h *isoxml.TimeLogHeader, columns []timeLogColumn, refErr error) bool {
	needed := h.Logged
	if !needed.Has(gpsUTC) {
		needed &^= gpsUTC // Java reads them only together
	}
	if rec.Issue == isoxml.TimeLogIssueTruncated && (!rec.HasTime || needed&^rec.Position.Fields != 0) {
		return false
	}
	for _, v := range rec.Values {
		if refErr != nil || columns[v.Index].err != nil {
			return false
		}
	}
	return true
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
	// Java reads the one-byte values as signed bytes.
	if p.Fields.Has(isoxml.PositionFieldStatus) {
		pos.PositionStatus = Position_PositionStatus(int8(p.Status)) //nolint:gosec // G115: Java's signed byte.
	}
	if p.Fields.Has(isoxml.PositionFieldPDOP) {
		pos.Pdop = float64(p.PDOP)
	}
	if p.Fields.Has(isoxml.PositionFieldHDOP) {
		pos.Hdop = float64(p.HDOP)
	}
	if p.Fields.Has(isoxml.PositionFieldSatellites) {
		pos.NumberOfSatellites = javaUnsigned(int32(int8(p.Satellites))) //nolint:gosec // G115: Java's signed byte.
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

// idPattern is how IO-Tool reads an object's number from its ID; the sign
// of a negative ID is dropped.
var idPattern = regexp.MustCompile(`[A-Z]{3}-?(\d{1,18})`)

func toUID(id string) (*UID, error) {
	m := idPattern.FindStringSubmatch(id)
	if m == nil {
		return nil, fmt.Errorf("%w: invalid ID %q", ErrInvalidReference, id)
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid ID %q", ErrInvalidReference, id)
	}
	return &UID{Number: n, Uri: []string{m[0]}}, nil
}

func deviceDescription(td *isoxml.ISO11783TaskData, devices []*isoxml.Device) (*ISO11783_TaskData, error) {
	dd := &ISO11783_TaskData{
		VersionMajor:                   ISO11783_TaskData_VersionMajor(javaEnumNumber(string(td.VersionMajorAttr))),
		VersionMinor:                   javaUnsigned(javaParseInt(td.VersionMinorAttr, decimal)),
		ManagementSoftwareManufacturer: td.ManagementSoftwareManufacturerAttr,
		ManagementSoftwareVersion:      td.ManagementSoftwareVersionAttr,
		TaskControllerManufacturer:     td.TaskControllerManufacturerAttr,
		TaskControllerVersion:          td.TaskControllerVersionAttr,
		DataTransferOrigin:             ISO11783_TaskData_DataTransferOrigin(javaEnumNumber(string(td.DataTransferOriginAttr))),
		DataTransferLanguage:           td.LangAttr,
	}
	for _, dvc := range devices {
		d, err := convertDevice(dvc)
		if err != nil {
			return nil, err
		}
		dd.Device = append(dd.Device, d)
	}
	return dd, nil
}

// hexBytes decodes a hex attribute; like IO-Tool, an invalid value gives
// no bytes.
func hexBytes(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil
	}
	return b
}

func convertDevice(dvc *isoxml.Device) (*Device, error) {
	id, err := toUID(dvc.DeviceId)
	if err != nil {
		return nil, err
	}
	d := &Device{
		DeviceId:                id,
		DeviceDesignator:        dvc.DeviceDesignator,
		DeviceSoftwareVersion:   dvc.DeviceSoftwareVersion,
		ClientName:              hexBytes(dvc.ClientNAME),
		DeviceSerialNumber:      dvc.DeviceSerialNumber,
		DeviceStructureLabel:    hexBytes(dvc.DeviceStructureLabel),
		DeviceLocalizationLabel: hexBytes(dvc.DeviceLocalizationLabel),
	}
	for _, det := range dvc.DeviceElement {
		id, err := toUID(det.DeviceElementId)
		if err != nil {
			return nil, err
		}
		e := &DeviceElement{
			DeviceElementId:         id,
			DeviceElementObjectId:   uint32(det.DeviceElementObjectId),
			DeviceElementType:       DeviceElement_DeviceElementType(javaEnumNumber(string(det.DeviceElementType))),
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
			DeviceProcessDataDdi:            javaUnsigned(javaParseInt(dpd.DeviceProcessDataDDI, hexadecimal)),
			DeviceProcessDataTriggerMethods: uint32(dpd.DeviceProcessDataTriggerMethods),
			DeviceProcessDataDesignator:     dpd.DeviceProcessDataDesignator,
			DeviceValuePresentationObjectId: uint32(dpd.DeviceValuePresentationObjectId),
		})
	}
	for _, dpt := range dvc.DeviceProperty {
		d.DeviceProperty = append(d.DeviceProperty, &DeviceProperty{
			DevicePropertyObjectId:          uint32(dpt.DevicePropertyObjectId),
			DevicePropertyDdi:               javaUnsigned(javaParseInt(dpt.DevicePropertyDDI, hexadecimal)),
			DevicePropertyValue:             int64(javaIntValue(dpt.DevicePropertyValue)),
			DevicePropertyDesignator:        dpt.DevicePropertyDesignator,
			DeviceValuePresentationObjectId: uint32(dpt.DeviceValuePresentationObjectId),
		})
	}
	for _, dvp := range dvc.DeviceValuePresentation {
		d.DeviceValuePresentation = append(d.DeviceValuePresentation, &DeviceValuePresentation{
			DeviceValuePresentationObjectId: uint32(dvp.DeviceValuePresentationObjectId),
			Offset:                          int64(javaIntValue(dvp.Offset)),
			Scale:                           float64(dvp.Scale),
			NumberOfDecimals:                uint32(dvp.NumberOfDecimals),
			UnitDesignator:                  dvp.UnitDesignator,
		})
	}
	return d, nil
}
