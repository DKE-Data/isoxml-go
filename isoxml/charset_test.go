package isoxml_test

import (
	"bytes"
	"encoding/binary"
	"testing"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

type designated struct {
	B string `xml:"B,attr"`
}

func decodeDesignator(t *testing.T, data []byte) string {
	t.Helper()
	var v designated
	require.NoError(t, isoxml.NewXMLDecoder(bytes.NewReader(data)).Decode(&v))
	return v.B
}

func declared(charset string, body []byte) []byte {
	return append([]byte(`<?xml version="1.0" encoding="`+charset+`"?><CTR A="CTR1" B="`), append(body, `"/>`...)...)
}

func TestNewXMLDecoder_SingleByteCharsets(t *testing.T) {
	tests := []struct {
		charset string
		body    []byte
		want    string
	}{
		{"ISO-8859-1", []byte{'G', 'r', 0xFC, 'n', ' ', 0xC4, 0xDF}, "Grün Äß"},
		{"iso8859-1", []byte{0xD6}, "Ö"},
		{"latin1", []byte{0xE9}, "é"},
		{"ISO-8859-15", []byte{0xA4, ' ', 0xBD}, "€ œ"},
		{"windows-1252", []byte{0x84, 'K', 'A', 'S', 0x93, ' ', 0x80, ' ', 0x96, ' ', 0xFC}, "„KAS“ € – ü"},
		{"Cp1252", []byte{0x9E}, "ž"},
		{"US-ASCII", []byte("plain"), "plain"},
	}
	for _, tt := range tests {
		t.Run(tt.charset, func(t *testing.T) {
			assert.Equal(t, tt.want, decodeDesignator(t, declared(tt.charset, tt.body)))
		})
	}
}

func TestNewXMLDecoder_UTF8(t *testing.T) {
	doc := declared("UTF-8", []byte("Grün"))
	assert.Equal(t, "Grün", decodeDesignator(t, doc))
	assert.Equal(t, "Grün", decodeDesignator(t, append([]byte{0xEF, 0xBB, 0xBF}, doc...)))
	assert.Equal(t, "Grün", decodeDesignator(t, []byte(`<CTR A="CTR1" B="Grün"/>`)))
}

func encodeUTF16(s string, order binary.AppendByteOrder) []byte {
	units := utf16.Encode([]rune("\uFEFF" + s))
	out := make([]byte, 0, 2*len(units))
	for _, u := range units {
		out = order.AppendUint16(out, u)
	}
	return out
}

func TestNewXMLDecoder_UTF16WithByteOrderMark(t *testing.T) {
	doc := `<?xml version="1.0" encoding="UTF-16"?><CTR A="CTR1" B="Grün 𝄞"/>`
	assert.Equal(t, "Grün 𝄞", decodeDesignator(t, encodeUTF16(doc, binary.LittleEndian)))
	assert.Equal(t, "Grün 𝄞", decodeDesignator(t, encodeUTF16(doc, binary.BigEndian)))

	// The byte-order mark wins over a declaration that names another charset.
	mislabelled := `<?xml version="1.0" encoding="UTF-16LE"?><CTR A="CTR1" B="ä"/>`
	assert.Equal(t, "ä", decodeDesignator(t, encodeUTF16(mislabelled, binary.BigEndian)))
}

func TestNewXMLDecoder_UTF16Truncated(t *testing.T) {
	doc := encodeUTF16(`<CTR A="CTR1" B="x"/>`, binary.LittleEndian)
	var v designated
	err := isoxml.NewXMLDecoder(bytes.NewReader(doc[:len(doc)-1])).Decode(&v)
	assert.Error(t, err)
}

func TestNewXMLDecoder_UnsupportedCharset(t *testing.T) {
	var v designated
	err := isoxml.NewXMLDecoder(bytes.NewReader(declared("KOI8-R", []byte{0xC1}))).Decode(&v)
	assert.ErrorContains(t, err, `isoxml: unsupported charset "KOI8-R"`)
}

func TestUnmarshalTaskData_Latin1(t *testing.T) {
	td, err := isoxml.UnmarshalTaskData([]byte("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?>\n" +
		"<ISO11783_TaskData VersionMajor=\"4\" VersionMinor=\"3\" DataTransferOrigin=\"1\">" +
		"<CTR A=\"CTR1\" B=\"M\xfcller\"/></ISO11783_TaskData>"))
	require.NoError(t, err)
	assert.Equal(t, "Müller", td.Customer[0].CustomerDesignator)
}

func TestNewXMLDecoder_ByteOrderMarkWinsOverDeclaration(t *testing.T) {
	utf8Doc := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`<?xml version="1.0" encoding="ISO-8859-1"?><CTR A="CTR1" B="Grün"/>`)...)
	assert.Equal(t, "Grün", decodeDesignator(t, utf8Doc))

	utf16Doc := `<?xml version="1.0" encoding="windows-1252"?><CTR A="CTR1" B="Grün €"/>`
	assert.Equal(t, "Grün €", decodeDesignator(t, encodeUTF16(utf16Doc, binary.LittleEndian)))
}

func TestNewXMLDecoder_UnpairedSurrogates(t *testing.T) {
	doc := func(units ...uint16) []byte {
		var out []byte
		out = binary.LittleEndian.AppendUint16(out, 0xFEFF)
		for _, r := range `<CTR A="CTR1" B="` {
			out = binary.LittleEndian.AppendUint16(out, uint16(r))
		}
		for _, u := range units {
			out = binary.LittleEndian.AppendUint16(out, u)
		}
		for _, r := range `"/>` {
			out = binary.LittleEndian.AppendUint16(out, uint16(r))
		}
		return out
	}
	assert.Equal(t, "a�b", decodeDesignator(t, doc('a', 0xD834, 'b')))
	assert.Equal(t, "a�b", decodeDesignator(t, doc('a', 0xDD1E, 'b')))
	assert.Equal(t, "�𝄞", decodeDesignator(t, doc(0xD834, 0xD834, 0xDD1E)))
}

func TestNewXMLDecoder_CharsetAliases(t *testing.T) {
	assert.Equal(t, "Grün", decodeDesignator(t, declared("UTF8", []byte("Grün"))))
	assert.Equal(t, "ü", decodeDesignator(t, declared("ISO8859_1", []byte{0xFC})))
	assert.Equal(t, "€", decodeDesignator(t, declared("x-cp1252", []byte{0x80})))
}
