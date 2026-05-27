package isoxml

import (
	"encoding/xml"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Mixture definition from ISO 11783-10:2015 §D.45 example: liquid_mix_12 made
// of three ingredient products. Verifies PRN children unmarshal under a PDT.
func TestProductRelationUnmarshal(t *testing.T) {
	data := `
<PDT A="PDT250" B="liquid_mix_12" D="VPN1" E="0048" F="2" G="505">
	<PRN A="PDT1" B="400"/>
	<PRN A="PDT2" B="100"/>
	<PRN A="PDT24" B="5"/>
</PDT>`

	var p Product
	err := xml.Unmarshal([]byte(data), &p)
	assert.NoError(t, err)

	assert.Equal(t, ProductTypeMixture, p.ProductType)
	assert.Equal(t, "505", p.MixtureRecipeQuantity)

	assert.Len(t, p.ProductRelation, 3)
	assert.Equal(t, "PDT1", p.ProductRelation[0].ProductIdRef)
	assert.Equal(t, int64(400), p.ProductRelation[0].QuantityValue)
	assert.Equal(t, "PDT24", p.ProductRelation[2].ProductIdRef)
	assert.Equal(t, int64(5), p.ProductRelation[2].QuantityValue)
}

// Round-trips a mixture Product through marshal then unmarshal and checks the
// PRN ingredients survive intact.
func TestProductRelationRoundTrip(t *testing.T) {
	in := &Product{
		ProductId:           "PDT250",
		ProductIdDesignator: "liquid_mix_12",
		QuantityDDI:         "0048",
		ProductType:         ProductTypeMixture,
		ProductRelation: []*ProductRelation{
			{ProductIdRef: "PDT1", QuantityValue: 400},
			{ProductIdRef: "PDT2", QuantityValue: 100},
		},
	}

	out, err := xml.Marshal(in)
	assert.NoError(t, err)

	var got Product
	assert.NoError(t, xml.Unmarshal(out, &got))
	assert.Equal(t, in.ProductRelation, got.ProductRelation)
}

// A single Product carries no PRN children and omits the element entirely.
func TestProductSingleOmitsPRN(t *testing.T) {
	out, err := xml.Marshal(&Product{ProductId: "PDT1", ProductIdDesignator: "agent 1"})
	assert.NoError(t, err)
	assert.NotContains(t, string(out), "PRN")
}
