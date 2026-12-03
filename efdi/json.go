package efdi

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// The options match protobuf-java-util's
// JsonFormat.printer().includingDefaultValueFields() and
// JsonFormat.parser().ignoringUnknownFields(), which IO-Tool's Java backend
// uses: zero scalars, enums and empty lists are printed, unset message fields
// are not, and unknown JSON fields are dropped when parsing.
var (
	jsonMarshalOptions   = protojson.MarshalOptions{EmitDefaultValues: true}
	jsonUnmarshalOptions = protojson.UnmarshalOptions{DiscardUnknown: true}
)

// MarshalJSON encodes m as JSON with default values included.
//
// The output equals the Java encoding as parsed JSON, not byte for byte:
// whitespace differs and protojson varies it on purpose, and doubles may be
// printed differently (Java 12.0 and 1.0E-5, Go 12 and 1e-05). Compare
// parsed JSON, never strings.
func MarshalJSON(m proto.Message) ([]byte, error) {
	b, err := jsonMarshalOptions.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("marshal %s as JSON: %w", m.ProtoReflect().Descriptor().FullName(), err)
	}
	return b, nil
}

// UnmarshalJSON decodes JSON into m, ignoring fields that m does not define.
// It accepts both the JSON (lowerCamelCase) and the proto (snake_case) field
// names.
func UnmarshalJSON(b []byte, m proto.Message) error {
	if err := jsonUnmarshalOptions.Unmarshal(b, m); err != nil {
		return fmt.Errorf("unmarshal JSON into %s: %w", m.ProtoReflect().Descriptor().FullName(), err)
	}
	return nil
}
