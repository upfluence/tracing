package record

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type stringer struct{}

func (stringer) String() string { return "stringer" }

type unknown struct {
	Foo string
}

func TestAny(t *testing.T) {
	var (
		str    = "bar"
		strPtr = &str
		num    = int64(42)
	)

	type values struct {
		Type    ValueType
		Bool    bool
		Int64   int64
		Float64 float64
		String  string
		Text    string
	}

	for _, tt := range []struct {
		name       string
		have       any
		want       Attribute
		wantValues values
	}{
		{
			name:       "string",
			have:       "bar",
			want:       String("foo", "bar"),
			wantValues: values{Type: TypeString, String: "bar", Text: "bar"},
		},
		{
			name:       "bool",
			have:       true,
			want:       Bool("foo", true),
			wantValues: values{Type: TypeBool, Bool: true, Text: "true"},
		},
		{
			name:       "int",
			have:       42,
			want:       Int64("foo", 42),
			wantValues: values{Type: TypeInt64, Int64: 42, Text: "42"},
		},
		{
			name:       "int8",
			have:       int8(-42),
			want:       Int64("foo", -42),
			wantValues: values{Type: TypeInt64, Int64: -42, Text: "-42"},
		},
		{
			name:       "uint32",
			have:       uint32(42),
			want:       Int64("foo", 42),
			wantValues: values{Type: TypeInt64, Int64: 42, Text: "42"},
		},
		{
			name: "uint64 fitting in int64",
			have: uint64(math.MaxInt64),
			want: Int64("foo", math.MaxInt64),
			wantValues: values{
				Type:  TypeInt64,
				Int64: math.MaxInt64,
				Text:  "9223372036854775807",
			},
		},
		{
			name: "uint64 overflowing int64",
			have: uint64(math.MaxUint64),
			want: String("foo", "18446744073709551615"),
			wantValues: values{
				Type:   TypeString,
				String: "18446744073709551615",
				Text:   "18446744073709551615",
			},
		},
		{
			name:       "float32",
			have:       float32(0.5),
			want:       Float64("foo", 0.5),
			wantValues: values{Type: TypeFloat64, Float64: 0.5, Text: "0.5"},
		},
		{
			name:       "float64",
			have:       1.5,
			want:       Float64("foo", 1.5),
			wantValues: values{Type: TypeFloat64, Float64: 1.5, Text: "1.5"},
		},
		{
			name:       "error",
			have:       errors.New("boom"),
			want:       String("foo", "boom"),
			wantValues: values{Type: TypeString, String: "boom", Text: "boom"},
		},
		{
			name: "stringer",
			have: stringer{},
			want: String("foo", "stringer"),
			wantValues: values{
				Type:   TypeString,
				String: "stringer",
				Text:   "stringer",
			},
		},
		{
			name:       "duration",
			have:       1500 * time.Millisecond,
			want:       String("foo", "1.5s"),
			wantValues: values{Type: TypeString, String: "1.5s", Text: "1.5s"},
		},
		{
			name:       "unknown type",
			have:       unknown{Foo: "bar"},
			want:       String("foo", "{bar}"),
			wantValues: values{Type: TypeString, String: "{bar}", Text: "{bar}"},
		},
		{
			name:       "string pointer",
			have:       strPtr,
			want:       String("foo", "bar"),
			wantValues: values{Type: TypeString, String: "bar", Text: "bar"},
		},
		{
			name:       "pointer to a pointer",
			have:       &strPtr,
			want:       String("foo", "bar"),
			wantValues: values{Type: TypeString, String: "bar", Text: "bar"},
		},
		{
			name:       "int64 pointer",
			have:       &num,
			want:       Int64("foo", 42),
			wantValues: values{Type: TypeInt64, Int64: 42, Text: "42"},
		},
		{
			name: "stringer pointer",
			have: &stringer{},
			want: String("foo", "stringer"),
			wantValues: values{
				Type:   TypeString,
				String: "stringer",
				Text:   "stringer",
			},
		},
		{
			name: "nil",
			want: Attribute{Key: "foo"},
		},
		{
			name: "nil pointer",
			have: (*string)(nil),
			want: Attribute{Key: "foo"},
		},
		{
			name: "nil stringer pointer",
			have: (*stringer)(nil),
			want: Attribute{Key: "foo"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := Any("foo", tt.have)

			assert.Equal(t, tt.want, got)
			assert.Equal(
				t,
				tt.wantValues,
				values{
					Type:    got.Value.Type(),
					Bool:    got.Value.AsBool(),
					Int64:   got.Value.AsInt64(),
					Float64: got.Value.AsFloat64(),
					String:  got.Value.AsString(),
					Text:    got.Value.String(),
				},
			)
		})
	}
}

func TestAttributeIsValid(t *testing.T) {
	for _, tt := range []struct {
		name string
		have Attribute
		want bool
	}{
		{
			name: "zero value",
		},
		{
			name: "empty key",
			have: String("", "bar"),
		},
		{
			name: "invalid value",
			have: Attribute{Key: "foo"},
		},
		{
			name: "valid",
			have: String("foo", ""),
			want: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.have.IsValid())
		})
	}
}

func TestNilStringerAndError(t *testing.T) {
	assert.Equal(t, String("foo", "<nil>"), Stringer("foo", nil))
	assert.Equal(t, String("foo", "<nil>"), Error("foo", nil))
}
