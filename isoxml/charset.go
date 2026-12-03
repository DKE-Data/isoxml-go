package isoxml

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

var errUnsupportedCharset = errors.New("isoxml: unsupported charset")

// NewXMLDecoder returns an xml.Decoder for an ISO 11783-10 XML file in any of
// the encodings that task controllers and farm management software write:
// UTF-8 (with or without a byte-order mark), UTF-16 with a byte-order mark,
// and the single-byte charsets ISO-8859-1, ISO-8859-15, windows-1252 and
// US-ASCII named in the XML declaration. A byte-order mark takes precedence
// over the declaration: the declared charset is then ignored. Other declared
// charsets fail when decoding starts.
func NewXMLDecoder(r io.Reader) *xml.Decoder {
	br := bufio.NewReader(r)
	var src io.Reader = br
	hasBOM := true
	// Peek fails only for inputs shorter than a byte-order mark; the decoder
	// reports those, and any read error, when it reads.
	head, _ := br.Peek(3)
	switch {
	case bytes.HasPrefix(head, []byte{0xEF, 0xBB, 0xBF}):
		// encoding/xml skips a UTF-8 byte-order mark by itself.
	case bytes.HasPrefix(head, []byte{0xFF, 0xFE}):
		src = newUTF16Reader(br, false)
	case bytes.HasPrefix(head, []byte{0xFE, 0xFF}):
		src = newUTF16Reader(br, true)
	default:
		hasBOM = false
	}

	d := xml.NewDecoder(src)
	d.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		name := strings.ToLower(strings.TrimSpace(charset))
		if hasBOM || name == "utf8" {
			return input, nil
		}
		table, ok := charsetTables[name]
		if !ok {
			return nil, fmt.Errorf("%w %q", errUnsupportedCharset, charset)
		}
		return &singleByteReader{src: bufio.NewReader(input), table: table}, nil
	}
	return d
}

var (
	latin1Table      = newLatin1Table()
	latin9Table      = newLatin9Table()
	windows1252Table = newWindows1252Table()
	asciiTable       = newASCIITable()
)

// charsetTables maps a lower-case charset name to the runes of its bytes
// 0x80–0xFF. Bytes below 0x80 are ASCII in every supported charset.
var charsetTables = map[string]*[128]rune{
	"iso-8859-1":   latin1Table,
	"iso8859-1":    latin1Table,
	"iso_8859-1":   latin1Table,
	"iso8859_1":    latin1Table,
	"iso-latin-1":  latin1Table,
	"cp819":        latin1Table,
	"latin1":       latin1Table,
	"latin-1":      latin1Table,
	"l1":           latin1Table,
	"iso-8859-15":  latin9Table,
	"iso8859-15":   latin9Table,
	"iso_8859-15":  latin9Table,
	"iso8859_15":   latin9Table,
	"latin9":       latin9Table,
	"latin-9":      latin9Table,
	"windows-1252": windows1252Table,
	"cp1252":       windows1252Table,
	"x-cp1252":     windows1252Table,
	"us-ascii":     asciiTable,
	"ascii":        asciiTable,
}

func newLatin1Table() *[128]rune {
	var t [128]rune
	for i := range t {
		t[i] = rune(utf8.RuneSelf + i)
	}
	return &t
}

func newLatin9Table() *[128]rune {
	t := *newLatin1Table()
	for b, r := range map[byte]rune{
		0xA4: '€', 0xA6: 'Š', 0xA8: 'š', 0xB4: 'Ž', 0xB8: 'ž', 0xBC: 'Œ', 0xBD: 'œ', 0xBE: 'Ÿ',
	} {
		t[b-0x80] = r
	}
	return &t
}

func newWindows1252Table() *[128]rune {
	t := *newLatin1Table()
	// Bytes 0x81, 0x8D, 0x8F, 0x90 and 0x9D are undefined in windows-1252;
	// like the WHATWG decoder they map to the C1 control of the same value.
	copy(t[:], []rune{
		'€', 0x81, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0x8D, 'Ž', 0x8F,
		0x90, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', 0x9D, 'ž', 'Ÿ',
	})
	return &t
}

func newASCIITable() *[128]rune {
	var t [128]rune
	for i := range t {
		t[i] = utf8.RuneError
	}
	return &t
}

// singleByteReader transcodes a single-byte charset to UTF-8.
type singleByteReader struct {
	src     *bufio.Reader
	table   *[128]rune
	pending []byte
}

func (r *singleByteReader) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if len(r.pending) > 0 {
			c := copy(p[n:], r.pending)
			r.pending = r.pending[c:]
			n += c
			continue
		}
		b, err := r.src.ReadByte()
		if err != nil {
			if n > 0 && errors.Is(err, io.EOF) {
				return n, nil
			}
			return n, err
		}
		if b < utf8.RuneSelf {
			p[n] = b
			n++
			continue
		}
		r.pending = utf8.AppendRune(r.pending[:0], r.table[b-utf8.RuneSelf])
	}
	return n, nil
}

// utf16Reader transcodes UTF-16 to UTF-8 after skipping the byte-order mark.
// Unpaired surrogates become U+FFFD.
type utf16Reader struct {
	src       *bufio.Reader
	bigEndian bool
	bomSeen   bool
	held      rune
	hasHeld   bool
	buf       bytes.Buffer
	err       error
}

func newUTF16Reader(src *bufio.Reader, bigEndian bool) io.Reader {
	return &utf16Reader{src: src, bigEndian: bigEndian}
}

func (r *utf16Reader) readUnit() (rune, error) {
	if r.hasHeld {
		r.hasHeld = false
		return r.held, nil
	}
	var b [2]byte
	if _, err := io.ReadFull(r.src, b[:]); err != nil {
		return 0, err
	}
	if r.bigEndian {
		return rune(b[0])<<8 | rune(b[1]), nil
	}
	return rune(b[1])<<8 | rune(b[0]), nil
}

const (
	lowSurrogateMin = 0xDC00
	lowSurrogateMax = 0xDFFF
)

// nextRune decodes one character. A high surrogate that is not followed by a
// low one becomes U+FFFD, and the unit after it is kept for the next call.
func (r *utf16Reader) nextRune() (rune, error) {
	u, err := r.readUnit()
	if err != nil || !utf16.IsSurrogate(u) {
		return u, err
	}
	if u >= lowSurrogateMin {
		return utf8.RuneError, nil
	}
	low, err := r.readUnit()
	switch {
	case errors.Is(err, io.EOF):
		return utf8.RuneError, nil
	case err != nil:
		return 0, err
	case low < lowSurrogateMin || low > lowSurrogateMax:
		r.held, r.hasHeld = low, true
		return utf8.RuneError, nil
	}
	return utf16.DecodeRune(u, low), nil
}

func (r *utf16Reader) Read(p []byte) (int, error) {
	if !r.bomSeen {
		r.bomSeen = true
		_, r.err = r.readUnit()
	}
	for r.err == nil && r.buf.Len() < len(p) {
		var ru rune
		if ru, r.err = r.nextRune(); r.err != nil {
			break
		}
		r.buf.WriteRune(ru)
	}
	if r.buf.Len() > 0 {
		return r.buf.Read(p)
	}
	return 0, r.err
}
