package isoxml

import (
	"encoding"
	"encoding/xml"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
)

// elementNode keeps what the struct fields of an element cannot hold, so
// that writing a parsed element gives back the XML it was read from:
//
//   - which attributes were present with a zero value or absent, where the
//     struct tags alone would decide otherwise (an optional attribute written
//     as "0", a required one left out by the producer), and
//   - the attributes and child elements the model does not know, such as a
//     manufacturer's proprietary P-prefixed ones.
//
// An element built in code has a zero elementNode and is written by its
// struct tags. elementNode is comparable, so element structs that were
// comparable stay comparable.
type elementNode struct {
	// flip marks the attribute fields, by index, whose zero value is
	// written although the tag says omitempty, or left out although it
	// does not. A non-zero value is always written.
	flip uint64
	// empty marks the attribute fields, by index, that were present with
	// an empty value although they are not strings (TSK H=""). While the
	// field stays zero, it is written empty again.
	empty uint64
	// extra holds unknown attributes and elements, or is nil.
	extra *nodeExtra
}

type nodeExtra struct {
	attrs    []xml.Attr
	elements []*extraElement
}

// extraElement is a child element that the model does not know, kept as
// it was read.
type extraElement struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Inner   []byte     `xml:",innerxml"`
}

// maxAttrFields is the number of attribute fields elementNode.flip can
// track.
const maxAttrFields = 64

// xmlField is a struct field mapped to an attribute or a child element.
type xmlField struct {
	index     int
	name      string
	omitEmpty bool
}

// xmlTypeInfo is the XML mapping of an element struct.
type xmlTypeInfo struct {
	// xmlName is the index of the XMLName field, or -1, and rootName its
	// expected element name.
	xmlName  int
	rootName string
	attrs    []xmlField
	elements []xmlField
	attrByName,
	elementByName map[string]int
}

var xmlTypeInfos sync.Map // reflect.Type → *xmlTypeInfo

var xmlNameType = reflect.TypeFor[xml.Name]()

// typeInfoOf returns the mapping of the struct type t. The model's
// element types are checked by the tests, so a malformed tag is a bug
// and panics.
func typeInfoOf(t reflect.Type) *xmlTypeInfo {
	if v, ok := xmlTypeInfos.Load(t); ok {
		return v.(*xmlTypeInfo)
	}
	info := &xmlTypeInfo{xmlName: -1, attrByName: map[string]int{}, elementByName: map[string]int{}}
	for i := range t.NumField() {
		f := t.Field(i)
		tag, ok := f.Tag.Lookup("xml")
		if !ok || tag == "-" || !f.IsExported() {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if f.Type == xmlNameType {
			info.xmlName, info.rootName = i, name
			continue
		}
		field := xmlField{index: i, name: name, omitEmpty: strings.Contains(opts, "omitempty")}
		if strings.HasPrefix(opts, "attr") {
			info.attrByName[name] = len(info.attrs)
			info.attrs = append(info.attrs, field)
			continue
		}
		info.elementByName[name] = len(info.elements)
		info.elements = append(info.elements, field)
	}
	if len(info.attrs) > maxAttrFields {
		panic(fmt.Sprintf("isoxml: %s has more than %d attributes", t, maxAttrFields))
	}
	v, _ := xmlTypeInfos.LoadOrStore(t, info)
	return v.(*xmlTypeInfo)
}

// decodeElement decodes the element that start opens into the struct
// that ptr points to, and records in n what the struct cannot hold. It
// follows encoding/xml: attributes and elements match by local name, an
// empty number is zero, and a later element replaces an earlier one in a
// non-slice field.
func decodeElement(d *xml.Decoder, start *xml.StartElement, ptr any, n *elementNode) error {
	v := reflect.ValueOf(ptr).Elem()
	info := typeInfoOf(v.Type())
	if info.xmlName >= 0 {
		if info.rootName != "" && start.Name.Local != info.rootName {
			return xml.UnmarshalError("expected element type <" + info.rootName + "> but have <" + start.Name.Local + ">")
		}
		v.Field(info.xmlName).Set(reflect.ValueOf(start.Name))
	}
	*n = elementNode{}
	if err := decodeAttrs(d, start, v, info, n); err != nil {
		return err
	}
	for {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if err := decodeChild(d, &t, v, info, n); err != nil {
				return err
			}
		case xml.EndElement:
			return nil
		}
	}
}

// decodeAttrs sets the attribute fields of v from the attributes of start,
// keeps unknown attributes in n and records which attributes were present
// where the tags say otherwise. In a relaxed read (see Relaxed), a value
// that does not parse is dropped and reported, as if it were absent.
func decodeAttrs(d *xml.Decoder, start *xml.StartElement, v reflect.Value, info *xmlTypeInfo, n *elementNode) error {
	var present uint64
	sink := sinkOf(d)
	for _, a := range start.Attr {
		i, known := info.attrByName[a.Name.Local]
		if !known || isNamespaceDecl(a.Name) {
			n.extraAttr(a)
			continue
		}
		if err := setAttrValue(v.Field(info.attrs[i].index), a.Value); err != nil {
			if sink == nil {
				return err
			}
			v.Field(info.attrs[i].index).SetZero()
			sink.drop(d, start.Name.Local, a, err)
			continue
		}
		present |= 1 << i
		if a.Value == "" && v.Field(info.attrs[i].index).Kind() != reflect.String {
			n.empty |= 1 << i
		}
	}
	for i, f := range info.attrs {
		has := present&(1<<i) != 0
		if has == f.omitEmpty && v.Field(f.index).IsZero() {
			n.flip |= 1 << i
		}
	}
	return nil
}

func decodeChild(d *xml.Decoder, t *xml.StartElement, v reflect.Value, info *xmlTypeInfo, n *elementNode) error {
	i, known := info.elementByName[t.Name.Local]
	if !known {
		x := &extraElement{}
		if err := d.DecodeElement(x, t); err != nil {
			return err
		}
		n.extraElement(x)
		return nil
	}
	f := v.Field(info.elements[i].index)
	switch f.Kind() {
	case reflect.Slice:
		item := reflect.New(f.Type().Elem().Elem())
		if err := d.DecodeElement(item.Interface(), t); err != nil {
			return err
		}
		f.Set(reflect.Append(f, item))
	case reflect.Pointer:
		if f.IsNil() {
			f.Set(reflect.New(f.Type().Elem()))
		}
		return d.DecodeElement(f.Interface(), t)
	default:
		return d.DecodeElement(f.Addr().Interface(), t)
	}
	return nil
}

func (n *elementNode) extraAttr(a xml.Attr) {
	if n.extra == nil {
		n.extra = &nodeExtra{}
	}
	n.extra.attrs = append(n.extra.attrs, a)
}

func (n *elementNode) extraElement(x *extraElement) {
	if n.extra == nil {
		n.extra = &nodeExtra{}
	}
	n.extra.elements = append(n.extra.elements, x)
}

// xmlnsPrefix is the prefix, and the name, of namespace declarations.
const xmlnsPrefix = "xmlns"

func isNamespaceDecl(name xml.Name) bool {
	return name.Space == xmlnsPrefix || (name.Space == "" && name.Local == xmlnsPrefix)
}

// setAttrValue sets a field from an attribute value as encoding/xml does.
func setAttrValue(f reflect.Value, s string) error {
	if u, ok := reflect.TypeAssert[encoding.TextUnmarshaler](f.Addr()); ok {
		return u.UnmarshalText([]byte(s))
	}
	trimmed := strings.TrimSpace(s)
	switch f.Kind() {
	case reflect.String:
		f.SetString(s)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if s == "" {
			f.SetInt(0)
			return nil
		}
		i, err := strconv.ParseInt(trimmed, 10, f.Type().Bits())
		if err != nil {
			return err
		}
		f.SetInt(i)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		if s == "" {
			f.SetUint(0)
			return nil
		}
		u, err := strconv.ParseUint(trimmed, 10, f.Type().Bits())
		if err != nil {
			return err
		}
		f.SetUint(u)
	case reflect.Float32, reflect.Float64:
		if s == "" {
			f.SetFloat(0)
			return nil
		}
		x, err := strconv.ParseFloat(trimmed, f.Type().Bits())
		if err != nil {
			return err
		}
		f.SetFloat(x)
	case reflect.Bool:
		if s == "" {
			f.SetBool(false)
			return nil
		}
		b, err := strconv.ParseBool(trimmed)
		if err != nil {
			return err
		}
		f.SetBool(b)
	default:
		return fmt.Errorf("%w: %s", errUnsupportedAttrType, f.Type())
	}
	return nil
}

var errUnsupportedAttrType = errors.New("isoxml: unsupported attribute type")

// formatAttrValue formats a field as an attribute value, as encoding/xml
// does.
func formatAttrValue(f reflect.Value) (string, error) {
	if m, ok := reflect.TypeAssert[encoding.TextMarshaler](f); ok {
		b, err := m.MarshalText()
		return string(b), err
	}
	switch f.Kind() {
	case reflect.String:
		return f.String(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(f.Int(), 10), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(f.Uint(), 10), nil
	case reflect.Float32, reflect.Float64:
		return strconv.FormatFloat(f.Float(), 'g', -1, f.Type().Bits()), nil
	case reflect.Bool:
		return strconv.FormatBool(f.Bool()), nil
	default:
		return "", fmt.Errorf("%w: %s", errUnsupportedAttrType, f.Type())
	}
}

// elementAttrs returns the attributes of the struct v (an element) in field
// order, followed by the unknown attributes n kept. The attributes blank
// names, when it is not nil, are written with an empty value.
func elementAttrs(v reflect.Value, n *elementNode, blank func(attr string) bool) ([]xml.Attr, error) {
	info := typeInfoOf(v.Type())
	attrs := make([]xml.Attr, 0, len(info.attrs))
	for i, f := range info.attrs {
		if blank != nil && blank(f.name) {
			attrs = append(attrs, xml.Attr{Name: xml.Name{Local: f.name}})
			continue
		}
		fv := v.Field(f.index)
		if fv.IsZero() && f.omitEmpty == (n.flip&(1<<i) == 0) {
			continue
		}
		if fv.IsZero() && n.empty&(1<<i) != 0 {
			attrs = append(attrs, xml.Attr{Name: xml.Name{Local: f.name}})
			continue
		}
		s, err := formatAttrValue(fv)
		if err != nil {
			return nil, err
		}
		attrs = append(attrs, xml.Attr{Name: xml.Name{Local: f.name}, Value: s})
	}
	if n.extra != nil {
		attrs = append(attrs, extraAttrsForWriting(n.extra.attrs)...)
	}
	return attrs, nil
}

// extraAttrsForWriting turns the namespaced attributes a decoder returns
// back into prefixed names, because encoding/xml would invent prefixes.
func extraAttrsForWriting(attrs []xml.Attr) []xml.Attr {
	prefixes := map[string]string{"http://www.w3.org/XML/1998/namespace": "xml"}
	for _, a := range attrs {
		if a.Name.Space == xmlnsPrefix {
			prefixes[a.Value] = a.Name.Local
		}
	}
	out := make([]xml.Attr, 0, len(attrs))
	for _, a := range attrs {
		switch {
		case a.Name.Space == "":
		case a.Name.Space == xmlnsPrefix:
			a.Name = xml.Name{Local: xmlnsPrefix + ":" + a.Name.Local}
		case prefixes[a.Name.Space] != "":
			a.Name = xml.Name{Local: prefixes[a.Name.Space] + ":" + a.Name.Local}
		}
		out = append(out, a)
	}
	return out
}

// encodeElement writes the struct that ptr points to as the element start
// names, with the attributes attrs (see elementAttrs), its child elements
// in field order, and the unknown child elements n kept.
func encodeElement(e *xml.Encoder, start xml.StartElement, ptr any, n *elementNode, attrs []xml.Attr) error {
	v := reflect.ValueOf(ptr).Elem()
	info := typeInfoOf(v.Type())
	if info.xmlName >= 0 {
		// A root element: encoding/xml names a Marshaler after its Go type,
		// so the name comes from XMLName, as it would without MarshalXML.
		// Its namespace declarations are among the kept attributes.
		start.Name = xml.Name{Local: info.rootName}
		if name, ok := reflect.TypeAssert[xml.Name](v.Field(info.xmlName)); ok && name.Local != "" {
			start.Name.Local = name.Local
		}
	}
	start.Attr = attrs
	if err := e.EncodeToken(start); err != nil {
		return err
	}
	for _, f := range info.elements {
		if err := encodeChild(e, v.Field(f.index), f.name); err != nil {
			return err
		}
	}
	if n.extra != nil {
		for _, x := range n.extra.elements {
			if err := e.Encode(x); err != nil {
				return err
			}
		}
	}
	return e.EncodeToken(start.End())
}

func encodeChild(e *xml.Encoder, f reflect.Value, name string) error {
	child := xml.StartElement{Name: xml.Name{Local: name}}
	switch f.Kind() {
	case reflect.Slice:
		for i := range f.Len() {
			if item := f.Index(i); !item.IsNil() {
				if err := e.EncodeElement(item.Interface(), child); err != nil {
					return err
				}
			}
		}
		return nil
	case reflect.Pointer:
		if f.IsNil() {
			return nil
		}
		return e.EncodeElement(f.Interface(), child)
	default:
		return e.EncodeElement(f.Interface(), child)
	}
}

// marshalNode writes an element whose attributes need no adjustment.
func marshalNode(e *xml.Encoder, start xml.StartElement, ptr any, n *elementNode) error {
	attrs, err := elementAttrs(reflect.ValueOf(ptr).Elem(), n, nil)
	if err != nil {
		return err
	}
	return encodeElement(e, start, ptr, n, attrs)
}
