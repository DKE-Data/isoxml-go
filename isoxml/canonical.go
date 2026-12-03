package isoxml

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// CanonicalXML returns a canonical form of an ISO 11783-10 XML file
// (TASKDATA.XML, an external file, LINKLIST.XML or a time log header), so
// that two files can be compared by content. Two files have the same
// canonical form when they differ only in
//
//   - their charset (any that NewXMLDecoder accepts), XML declaration,
//     comments, processing instructions and whitespace between elements,
//   - the order of attributes, and of child elements with different names
//     (ISO 11783-10 gives meaning only to the order of elements with the
//     same name, such as the points of a line string; that order is kept),
//   - namespace declarations, and
//   - the notation of numbers, for the attributes the model types as
//     numbers: "5", "+5" and "05" are the same integer, "52.000" and "52"
//     the same decimal, "1.5E-3" and "0.0015" the same xs:double, and a
//     coordinate typed Decimal9 counts to nine fraction digits, the
//     precision ISO 11783-10 allows and MarshalTaskData writes.
//
// An empty attribute and an absent one stay different, and so do values
// the model does not type as numbers. The result is indented XML without a
// declaration.
func CanonicalXML(r io.Reader) ([]byte, error) {
	root, err := readCanonicalTree(r)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	e := xml.NewEncoder(&buf)
	e.Indent("", " ")
	if err := root.encode(e); err != nil {
		return nil, err
	}
	if err := e.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ErrNoRootElement means that CanonicalXML found no element.
var ErrNoRootElement = errors.New("isoxml: no root element")

type canonicalNode struct {
	name     string
	attrs    []xml.Attr
	text     string
	children []*canonicalNode
}

func readCanonicalTree(r io.Reader) (*canonicalNode, error) {
	d := NewXMLDecoder(r)
	var stack []*canonicalNode
	var root *canonicalNode
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrParsingXML, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := newCanonicalNode(t)
			if len(stack) == 0 {
				root = n
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			n.text = strings.TrimSpace(n.text)
			slices.SortStableFunc(n.children, func(a, b *canonicalNode) int { return strings.Compare(a.name, b.name) })
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += string(t)
			}
		}
	}
	if root == nil {
		return nil, ErrNoRootElement
	}
	return root, nil
}

func newCanonicalNode(t xml.StartElement) *canonicalNode {
	n := &canonicalNode{name: t.Name.Local}
	kinds := attrKinds()[n.name]
	for _, a := range t.Attr {
		if isNamespaceDecl(a.Name) {
			continue
		}
		name := a.Name.Local
		if a.Name.Space != "" {
			name = a.Name.Space + ":" + name
		} else {
			a.Value = kinds[name].canonical(a.Value)
		}
		n.attrs = append(n.attrs, xml.Attr{Name: xml.Name{Local: name}, Value: a.Value})
	}
	slices.SortFunc(n.attrs, func(a, b xml.Attr) int { return cmp.Compare(a.Name.Local, b.Name.Local) })
	return n
}

func (n *canonicalNode) encode(e *xml.Encoder) error {
	start := xml.StartElement{Name: xml.Name{Local: n.name}, Attr: n.attrs}
	if err := e.EncodeToken(start); err != nil {
		return err
	}
	if n.text != "" {
		if err := e.EncodeToken(xml.CharData(n.text)); err != nil {
			return err
		}
	}
	for _, c := range n.children {
		if err := c.encode(e); err != nil {
			return err
		}
	}
	return e.EncodeToken(start.End())
}

// valueKind is how CanonicalXML normalises an attribute value.
type valueKind int

const (
	kindText valueKind = iota
	kindInteger
	kindDecimal // xs:decimal or xs:double
	kindDecimal9
)

func (k valueKind) canonical(s string) string {
	t := strings.TrimSpace(s)
	switch k {
	case kindInteger:
		if i, err := strconv.ParseInt(t, 10, 64); err == nil {
			return strconv.FormatInt(i, 10)
		}
		if u, err := strconv.ParseUint(t, 10, 64); err == nil {
			return strconv.FormatUint(u, 10)
		}
	case kindDecimal, kindDecimal9:
		f, err := strconv.ParseFloat(t, 64)
		if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
			return s
		}
		prec := -1
		if k == kindDecimal9 {
			prec = decimal9FractionDigits
		}
		b, err := formatDecimal(f, prec)
		if err == nil {
			return string(b)
		}
	case kindText:
	}
	return s
}

var (
	attrKindsOnce sync.Once
	attrKindsMap  map[string]map[string]valueKind
)

// attrKinds maps element name → attribute name → kind, from the struct
// types of the model. An attribute that two types type differently counts
// as text.
func attrKinds() map[string]map[string]valueKind {
	attrKindsOnce.Do(func() {
		attrKindsMap = map[string]map[string]valueKind{}
		seen := map[reflect.Type]bool{}
		for _, root := range []reflect.Type{
			reflect.TypeFor[ISO11783TaskData](), reflect.TypeFor[ExternalFileContents](), reflect.TypeFor[ISO11783LinkList](),
		} {
			collectAttrKinds(typeInfoOf(root).rootName, root, seen)
		}
	})
	return attrKindsMap
}

func collectAttrKinds(name string, t reflect.Type, seen map[reflect.Type]bool) {
	info := typeInfoOf(t)
	kinds := attrKindsMap[name]
	if kinds == nil {
		kinds = map[string]valueKind{}
		attrKindsMap[name] = kinds
	}
	for _, f := range info.attrs {
		k := kindOf(t.Field(f.index).Type)
		if old, ok := kinds[f.name]; ok && old != k {
			k = kindText
		}
		kinds[f.name] = k
	}
	if seen[t] {
		return
	}
	seen[t] = true
	for _, f := range info.elements {
		collectAttrKinds(f.name, elementType(t.Field(f.index).Type), seen)
	}
}

// elementType strips the slice and pointer of a child element field.
func elementType(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Slice || t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

func kindOf(t reflect.Type) valueKind {
	switch {
	case t == reflect.TypeFor[Decimal9]():
		return kindDecimal9
	case t == reflect.TypeFor[Decimal]():
		return kindDecimal
	}
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return kindInteger
	case reflect.Float32, reflect.Float64:
		return kindDecimal
	default:
		return kindText
	}
}
