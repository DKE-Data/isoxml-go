package isoxml

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
)

var (
	// ErrInvalidID means that an object ID, element code or file name
	// prefix does not have the ISO 11783-10 format.
	ErrInvalidID = errors.New("invalid object ID")
	// ErrNoFreeID means that every number of an ID or file name is taken.
	ErrNoFreeID = errors.New("no free object ID")
)

const (
	// maxIDNumber is the largest number of an object ID: ISO 11783-10
	// allows 1 to 2³¹−1, negative for IDs a task controller creates.
	maxIDNumber = math.MaxInt32
	// maxFileNumber is the largest number of a file name such as TLG00001.
	maxFileNumber = 99999
	// maxObjectID is the largest object ID inside a device description.
	maxObjectID = 65534
	codeLength  = 3
)

// IDAllocator allocates the object IDs of a TASKDATA set (ISO 11783-10
// "TSK1", "DET-3") and the names of its binary files ("TLG00001"), so that
// each is unique in the set.
//
// An ID is the three-letter code of its element followed by a number from
// 1 to 2147483647. ISO 11783-10 makes the IDs a farm management system
// creates positive and those a task controller creates negative ("TSK-1");
// NewIDAllocator picks the sign from the set's DataTransferOrigin. A file
// name is a three-letter prefix followed by five digits.
//
// The allocator hands out, per code, the number after the highest one in
// use, so a set built from scratch is numbered 1, 2, 3 in the order of
// allocation, as IO-Tool's Java writer numbers it. It is not safe for
// concurrent use.
type IDAllocator struct {
	negative bool
	// highest is the highest number in use per code, and per file name
	// prefix (key "file:" + prefix).
	highest map[string]int64
	used    map[string]bool
}

// NewIDAllocator returns an allocator for a set with the given origin:
// DataTransferOriginMICS allocates negative IDs, any other origin positive
// ones.
func NewIDAllocator(origin DataTransferOrigin) *IDAllocator {
	return &IDAllocator{
		negative: origin == DataTransferOriginMICS,
		highest:  map[string]int64{},
		used:     map[string]bool{},
	}
}

// ParseID splits an object ID into its element code and number. The number
// is negative for an ID with a minus sign. It fails with ErrInvalidID when
// id does not have the ISO 11783-10 format.
func ParseID(id string) (code string, number int64, err error) {
	if len(id) <= codeLength || !isCode(id[:codeLength]) {
		return "", 0, fmt.Errorf("%w: %q", ErrInvalidID, id)
	}
	code, digits := id[:codeLength], id[codeLength:]
	negative := strings.HasPrefix(digits, "-")
	digits = strings.TrimPrefix(digits, "-")
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || digits == "" || digits[0] < '0' || digits[0] > '9' || n < 1 || n > maxIDNumber {
		return "", 0, fmt.Errorf("%w: %q", ErrInvalidID, id)
	}
	if negative {
		n = -n
	}
	return code, n, nil
}

func isCode(s string) bool {
	if len(s) != codeLength {
		return false
	}
	for _, c := range []byte(s) {
		if c < 'A' || c > 'Z' {
			return false
		}
	}
	return true
}

// Reserve marks an existing ID as taken, so that Next never returns it,
// nor another spelling of its number ("TSK01" reserves "TSK1").
func (a *IDAllocator) Reserve(id string) error {
	code, n, err := ParseID(id)
	if err != nil {
		return err
	}
	a.take(code, n)
	return nil
}

func (a *IDAllocator) take(key string, n int64) {
	a.used[key+":"+strconv.FormatInt(n, 10)] = true
	if (n < 0) == a.negative && abs(n) > a.highest[key] {
		a.highest[key] = abs(n)
	}
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// Next allocates a new ID for an element with the given three-letter code,
// such as "DVC".
func (a *IDAllocator) Next(code string) (string, error) {
	if !isCode(code) {
		return "", fmt.Errorf("%w: element code %q", ErrInvalidID, code)
	}
	n, err := a.next(code, maxIDNumber)
	if err != nil {
		return "", err
	}
	if a.negative {
		n = -n
	}
	a.take(code, n)
	return code + strconv.FormatInt(n, 10), nil
}

// next returns the number after the highest in use, or else the lowest
// free one.
func (a *IDAllocator) next(key string, maxNumber int64) (int64, error) {
	sign := int64(1)
	if a.negative && !strings.HasPrefix(key, "file:") {
		sign = -1
	}
	if h := a.highest[key]; h < maxNumber {
		return h + 1, nil
	}
	for n := int64(1); n <= maxNumber; n++ {
		if !a.used[key+":"+strconv.FormatInt(sign*n, 10)] {
			return n, nil
		}
	}
	return 0, fmt.Errorf("%w: %s", ErrNoFreeID, strings.TrimPrefix(key, "file:"))
}

// ReserveFilename marks an existing file name, such as "TLG00001", as
// taken, ignoring case. A name that does not have the form of a prefix and five digits
// cannot collide with an allocated one and is ignored.
func (a *IDAllocator) ReserveFilename(name string) {
	if prefix, n, ok := parseFilename(strings.ToUpper(name)); ok {
		a.takeFile(prefix, n)
	}
}

func parseFilename(name string) (prefix string, number int64, ok bool) {
	if len(name) != codeLength+5 || !isCode(name[:codeLength]) {
		return "", 0, false
	}
	n, err := strconv.ParseInt(name[codeLength:], 10, 64)
	if err != nil || name[codeLength] < '0' || name[codeLength] > '9' {
		return "", 0, false
	}
	return name[:codeLength], n, true
}

func (a *IDAllocator) takeFile(prefix string, n int64) {
	key := "file:" + prefix
	a.used[key+":"+strconv.FormatInt(n, 10)] = true
	if n > a.highest[key] {
		a.highest[key] = n
	}
}

// NextFilename allocates a new file name without extension for the given
// three-letter prefix, such as "TLG" or "GRD": the prefix followed by five
// digits ("TLG00001").
func (a *IDAllocator) NextFilename(prefix string) (string, error) {
	if !isCode(prefix) {
		return "", fmt.Errorf("%w: file name prefix %q", ErrInvalidID, prefix)
	}
	n, err := a.next("file:"+prefix, maxFileNumber)
	if err != nil {
		return "", err
	}
	a.takeFile(prefix, n)
	return fmt.Sprintf("%s%05d", prefix, n), nil
}

// ReserveAll reserves every object ID and file name that td holds. IDs that
// do not have the ISO 11783-10 format cannot collide with allocated ones
// and are skipped.
func (a *IDAllocator) ReserveAll(td *ISO11783TaskData) {
	walkElements(td, func(_ string, el reflect.Value) {
		for _, f := range idFieldsOf(el.Type()) {
			if id := el.Field(f.index).String(); id != "" {
				_ = a.Reserve(id) // malformed IDs cannot collide, see above
			}
		}
		if f, ok := filenameFieldOf(el.Type()); ok {
			a.ReserveFilename(el.Field(f).String())
		}
	})
}

// AssignIDs gives every element of td that lacks a required ID a new one,
// and every TimeLog and Grid without a Filename a new file name, in
// document order (the order MarshalTaskData writes). It first reserves
// what td already holds. The optional IDs of PLN, LSG and PNT stay empty;
// allocate them with Next where a link list needs them.
//
// References to the new IDs are not set: elements built in code should get
// their IDs from Next before other elements refer to them.
func (a *IDAllocator) AssignIDs(td *ISO11783TaskData) error {
	a.ReserveAll(td)
	var err error
	walkElements(td, func(name string, el reflect.Value) {
		if err != nil {
			return
		}
		for _, f := range idFieldsOf(el.Type()) {
			if f.omitEmpty || el.Field(f.index).String() != "" {
				continue
			}
			var id string
			if id, err = a.Next(name); err != nil {
				return
			}
			el.Field(f.index).SetString(id)
		}
		if f, ok := filenameFieldOf(el.Type()); ok && el.Field(f).String() == "" {
			var file string
			if file, err = a.NextFilename(name); err != nil {
				return
			}
			el.Field(f).SetString(file)
		}
	})
	return err
}

// idFieldsOf returns the object ID attributes of an element type: the
// string attributes whose field name ends in "Id".
func idFieldsOf(t reflect.Type) []xmlField {
	var ids []xmlField
	for _, f := range typeInfoOf(t).attrs {
		sf := t.Field(f.index)
		if sf.Type.Kind() == reflect.String && strings.HasSuffix(sf.Name, "Id") {
			ids = append(ids, f)
		}
	}
	return ids
}

// filenameFieldOf returns the index of the Filename field of TimeLog and
// Grid, whose binary files the set writer names after it.
func filenameFieldOf(t reflect.Type) (int, bool) {
	if t != reflect.TypeFor[TimeLog]() && t != reflect.TypeFor[Grid]() {
		return 0, false
	}
	f, _ := t.FieldByName("Filename")
	return f.Index[0], true
}

// walkElements calls fn for td and every element below it, in document
// order, with the element's name and its struct value.
func walkElements(td *ISO11783TaskData, fn func(name string, el reflect.Value)) {
	walkValue(typeInfoOf(reflect.TypeFor[ISO11783TaskData]()).rootName, reflect.ValueOf(td).Elem(), fn)
}

func walkValue(name string, v reflect.Value, fn func(name string, el reflect.Value)) {
	fn(name, v)
	for _, f := range typeInfoOf(v.Type()).elements {
		field := v.Field(f.index)
		switch field.Kind() {
		case reflect.Slice:
			for i := range field.Len() {
				if item := field.Index(i); !item.IsNil() {
					walkValue(f.name, item.Elem(), fn)
				}
			}
		case reflect.Pointer:
			if !field.IsNil() {
				walkValue(f.name, field.Elem(), fn)
			}
		default:
		}
	}
}

// NextObjectID returns an object ID for a new element of the device
// description (DET, DPD, DPT or DVP): one more than the highest that d
// uses, which numbers a device built from scratch 1, 2, 3 as IO-Tool's
// Java writer does. It fails with ErrNoFreeID above 65534.
func (d *Device) NextObjectID() (uint16, error) {
	var highest uint16
	for _, det := range d.DeviceElement {
		highest = max(highest, det.DeviceElementObjectId)
	}
	for _, dpd := range d.DeviceProcessData {
		highest = max(highest, dpd.DeviceProcessDataObjectId)
	}
	for _, dpt := range d.DeviceProperty {
		highest = max(highest, dpt.DevicePropertyObjectId)
	}
	for _, dvp := range d.DeviceValuePresentation {
		highest = max(highest, dvp.DeviceValuePresentationObjectId)
	}
	if highest >= maxObjectID {
		return 0, fmt.Errorf("%w: device %s uses object ID %d", ErrNoFreeID, d.DeviceId, highest)
	}
	return highest + 1, nil
}
