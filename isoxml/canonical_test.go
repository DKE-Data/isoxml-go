package isoxml_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

func canonicalString(t *testing.T, doc string) string {
	t.Helper()
	out, err := isoxml.CanonicalXML(strings.NewReader(doc))
	require.NoError(t, err)
	return string(out)
}

func TestCanonicalXML_Equal(t *testing.T) {
	latin1 := `<?xml version="1.0" encoding="ISO-8859-1"?><ISO11783_TaskData VersionMajor="4"><CTR B="M` + "\xfc" +
		`ller" A="CTR1"/></ISO11783_TaskData>`
	pairs := map[string][2]string{
		"declaration, whitespace and comments": {
			`<?xml version="1.0"?>` + "\n<!-- x -->\n<ISO11783_TaskData VersionMajor=\"4\">\n  <CTR A=\"CTR1\"/>\n</ISO11783_TaskData>\n",
			`<ISO11783_TaskData VersionMajor="4"><CTR A="CTR1"></CTR></ISO11783_TaskData>`,
		},
		"charset": {latin1, `<ISO11783_TaskData VersionMajor="4"><CTR A="CTR1" B="Müller"/></ISO11783_TaskData>`},
		"attribute order and namespace declarations": {
			`<ISO11783_TaskData xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" VersionMinor="3" VersionMajor="4"/>`,
			`<ISO11783_TaskData VersionMajor="4" VersionMinor="3"/>`,
		},
		"order of elements with different names": {
			`<PFD A="PFD1"><GGP A="GGP1"/><PLN A="1"/><GGP A="GGP2"/></PFD>`,
			`<PFD A="PFD1"><PLN A="1"/><GGP A="GGP1"/><GGP A="GGP2"/></PFD>`,
		},
		"numbers": {
			`<PFD A="PFD1" D="+0012"><PNT A="2" C="52.000" D="8.1000000004" E="-05"/><GRD A="52" B="8" C="1.5E-3" D="0.0020" E="010"/></PFD>`,
			`<PFD A="PFD1" D="12"><PNT A="2" C="52" D="8.1" E="-5"/><GRD A="52.0" B="8.0" C="0.0015" D="0.002" E="10"/></PFD>`,
		},
		"IO-Tool's float notation": {
			`<DVC A="DVC1"><DVP A="1" B="0" C="0.100000001490116119384765625" D="0"/></DVC>`,
			`<DVC A="DVC1"><DVP A="1" B="0" C="0.10000000149011612" D="0"/></DVC>`,
		},
	}
	for name, p := range pairs {
		assert.Equal(t, canonicalString(t, p[0]), canonicalString(t, p[1]), name)
	}
}

func TestCanonicalXML_Different(t *testing.T) {
	pairs := map[string][2]string{
		"empty and absent attribute": {`<TSK A="TSK1" H=""/>`, `<TSK A="TSK1"/>`},
		"zero and absent attribute":  {`<TSK A="TSK1" H="0"/>`, `<TSK A="TSK1"/>`},
		"order of same-name elements": {
			`<LSG A="1"><PNT A="2" C="1" D="1"/><PNT A="2" C="2" D="2"/></LSG>`,
			`<LSG A="1"><PNT A="2" C="2" D="2"/><PNT A="2" C="1" D="1"/></LSG>`,
		},
		"text values are not numbers": {`<CTR A="CTR1" B="1.0"/>`, `<CTR A="CTR1" B="1"/>`},
		"ninth fraction digit":        {`<PNT A="2" C="52.000000001" D="8"/>`, `<PNT A="2" C="52" D="8"/>`},
		"unknown attribute":           {`<CTR A="CTR1" P094_X="1"/>`, `<CTR A="CTR1"/>`},
	}
	for name, p := range pairs {
		assert.NotEqual(t, canonicalString(t, p[0]), canonicalString(t, p[1]), name)
	}
}

func TestCanonicalXML_Output(t *testing.T) {
	assert.Equal(t, "<CTR A=\"CTR1\" B=\"x\">\n <P1_X>text</P1_X>\n</CTR>",
		canonicalString(t, `<CTR B="x" A="CTR1"><!-- c --><P1_X> text </P1_X></CTR>`))

	_, err := isoxml.CanonicalXML(strings.NewReader(""))
	require.ErrorIs(t, err, isoxml.ErrNoRootElement)
	_, err = isoxml.CanonicalXML(strings.NewReader("<CTR>"))
	require.ErrorIs(t, err, isoxml.ErrParsingXML)
}
