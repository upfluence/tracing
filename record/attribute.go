package record

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
)

// ValueType is the type of the data held by a Value.
type ValueType uint8

const (
	TypeInvalid ValueType = iota
	TypeBool
	TypeInt64
	TypeFloat64
	TypeString
)

// String returns the name of the value type.
func (t ValueType) String() string {
	switch t {
	case TypeInvalid:
		return "invalid"
	case TypeBool:
		return "bool"
	case TypeInt64:
		return "int64"
	case TypeFloat64:
		return "float64"
	case TypeString:
		return "string"
	}

	return "ValueType(" + strconv.Itoa(int(t)) + ")"
}

// Value is the value of an attribute. The zero value is invalid.
type Value struct {
	typ ValueType
	num uint64
	str string
}

// BoolValue returns a Value holding a bool.
func BoolValue(v bool) Value {
	var num uint64

	if v {
		num = 1
	}

	return Value{typ: TypeBool, num: num}
}

// Int64Value returns a Value holding an int64.
func Int64Value(v int64) Value {
	return Value{typ: TypeInt64, num: uint64(v)} //nolint:gosec
}

// Float64Value returns a Value holding a float64.
func Float64Value(v float64) Value {
	return Value{typ: TypeFloat64, num: math.Float64bits(v)}
}

// StringValue returns a Value holding a string.
func StringValue(v string) Value { return Value{typ: TypeString, str: v} }

// Type returns the type of the value.
func (v Value) Type() ValueType { return v.typ }

// AsBool returns the bool held by the value or false if the value is not a
// bool.
func (v Value) AsBool() bool { return v.typ == TypeBool && v.num == 1 }

// AsInt64 returns the int64 held by the value or 0 if the value is not an
// int64.
func (v Value) AsInt64() int64 {
	if v.typ != TypeInt64 {
		return 0
	}

	return int64(v.num) //nolint:gosec
}

// AsFloat64 returns the float64 held by the value or 0 if the value is not a
// float64.
func (v Value) AsFloat64() float64 {
	if v.typ != TypeFloat64 {
		return 0
	}

	return math.Float64frombits(v.num)
}

// AsString returns the string held by the value or an empty string if the
// value is not a string.
func (v Value) AsString() string {
	if v.typ != TypeString {
		return ""
	}

	return v.str
}

// String returns a textual representation of the value whatever its type.
func (v Value) String() string {
	switch v.typ {
	case TypeBool:
		return strconv.FormatBool(v.AsBool())
	case TypeInt64:
		return strconv.FormatInt(v.AsInt64(), 10)
	case TypeFloat64:
		return strconv.FormatFloat(v.AsFloat64(), 'g', -1, 64)
	case TypeString:
		return v.str
	}

	return ""
}

// Attribute is a key value pair describing a span, an event or a link.
type Attribute struct {
	Key   string
	Value Value
}

// IsValid reports whether the attribute has a non-empty key and a valid
// value.
func (a Attribute) IsValid() bool {
	return a.Key != "" && a.Value.Type() != TypeInvalid
}

// String returns a string attribute.
func String(k, v string) Attribute {
	return Attribute{Key: k, Value: StringValue(v)}
}

// Bool returns a bool attribute.
func Bool(k string, v bool) Attribute {
	return Attribute{Key: k, Value: BoolValue(v)}
}

// Int64 returns an int64 attribute.
func Int64(k string, v int64) Attribute {
	return Attribute{Key: k, Value: Int64Value(v)}
}

// Int returns an int64 attribute from an int.
func Int(k string, v int) Attribute { return Int64(k, int64(v)) }

// Float64 returns a float64 attribute.
func Float64(k string, v float64) Attribute {
	return Attribute{Key: k, Value: Float64Value(v)}
}

// Stringer returns a string attribute holding the result of v.String().
func Stringer(k string, v fmt.Stringer) Attribute {
	if v == nil {
		return String(k, "<nil>")
	}

	return String(k, v.String())
}

// Error returns a string attribute holding the error message.
func Error(k string, err error) Attribute {
	if err == nil {
		return String(k, "<nil>")
	}

	return String(k, err.Error())
}

// Any returns an attribute built from the dynamic type of v. Integers,
// floats, bools and strings keep their type, errors and fmt.Stringer are
// converted with their Error and String methods, other pointers are
// dereferenced and any other value is formatted with fmt.Sprint. The
// attribute is invalid, hence dropped by the spans, if v is nil or a nil
// pointer.
func Any(k string, v any) Attribute {
	rv := reflect.ValueOf(v)

	if !rv.IsValid() || (rv.Kind() == reflect.Pointer && rv.IsNil()) {
		return Attribute{Key: k}
	}

	switch vv := v.(type) {
	case string:
		return String(k, vv)
	case bool:
		return Bool(k, vv)
	case int, int8, int16, int32, int64:
		return Int64(k, rv.Int())
	case uint, uint8, uint16, uint32, uint64, uintptr:
		return uint64Attribute(k, rv.Uint())
	case float32, float64:
		return Float64(k, rv.Float())
	case error:
		return Error(k, vv)
	case fmt.Stringer:
		return Stringer(k, vv)
	}

	if rv.Kind() == reflect.Pointer {
		return Any(k, rv.Elem().Interface())
	}

	return String(k, fmt.Sprint(v))
}

func uint64Attribute(k string, v uint64) Attribute {
	if v > math.MaxInt64 {
		return String(k, strconv.FormatUint(v, 10))
	}

	return Int64(k, int64(v))
}
