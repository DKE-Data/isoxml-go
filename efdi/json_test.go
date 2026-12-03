package efdi_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/DKE-Data/isoxml-go/efdi"
)

func TestUnmarshalJSON_DiscardsUnknownAndAcceptsProtoNames(t *testing.T) {
	input := []byte(`{
		"customer_id": {"number": "7", "uri": ["CTR"]},
		"customerLastName": "Example",
		"customerNickname": "not in the proto",
		"futureBlock": {"nested": [1, 2]}
	}`)

	var got efdi.Customer
	require.NoError(t, efdi.UnmarshalJSON(input, &got))

	want := &efdi.Customer{CustomerId: &efdi.UID{Number: 7, Uri: []string{"CTR"}}, CustomerLastName: "Example"}
	assert.True(t, proto.Equal(want, &got), "got %v", &got)
}

func TestUnmarshalJSON_RejectsInvalidJSON(t *testing.T) {
	var got efdi.Customer
	err := efdi.UnmarshalJSON([]byte(`{"customerLastName": 5}`), &got)

	assert.ErrorContains(t, err, "efdi.Customer")
}

func TestMarshalJSON_EmitsDefaultsButNotUnsetMessages(t *testing.T) {
	b, err := efdi.MarshalJSON(&efdi.Farm{FarmDesignator: "Example"})
	require.NoError(t, err)

	assert.JSONEq(t, `{
		"farmDesignator": "Example",
		"farmStreet": "", "farmPoBox": "", "farmPostalCode": "",
		"farmCity": "", "farmState": "", "farmCountry": "",
		"extension": []
	}`, string(b))
}
