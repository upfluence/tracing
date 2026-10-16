package record

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	maxTraceStateMembers = 32

	maxSimpleKeyLen = 256
	maxTenantIDLen  = 241
	maxSystemIDLen  = 14
	maxValueLen     = 256
)

// ErrInvalidTraceState is returned when a trace state or one of its members
// does not follow the W3C Trace Context specification.
var ErrInvalidTraceState = errors.New("record: invalid trace state")

// TraceStateMember is a single key value pair of a TraceState.
type TraceStateMember struct {
	Key   string
	Value string
}

// TraceState carries vendor specific trace information as defined by the W3C
// Trace Context tracestate header. TraceState is immutable: every mutating
// method returns a new value. The zero value is an empty trace state.
type TraceState struct {
	members []TraceStateMember
}

// ParseTraceState parses the value of a W3C tracestate header.
func ParseTraceState(s string) (TraceState, error) {
	var members []TraceStateMember

	for raw := range strings.SplitSeq(s, ",") {
		raw = strings.Trim(raw, " \t")

		if raw == "" {
			continue
		}

		k, v, ok := strings.Cut(raw, "=")

		if !ok || !isValidTraceStateKey(k) || !isValidTraceStateValue(v) {
			return TraceState{}, fmt.Errorf(
				"%w: invalid member %q",
				ErrInvalidTraceState,
				raw,
			)
		}

		if indexTraceStateMember(members, k) >= 0 {
			return TraceState{}, fmt.Errorf(
				"%w: duplicate key %q",
				ErrInvalidTraceState,
				k,
			)
		}

		members = append(members, TraceStateMember{Key: k, Value: v})
	}

	if len(members) > maxTraceStateMembers {
		return TraceState{}, fmt.Errorf(
			"%w: more than %d members",
			ErrInvalidTraceState,
			maxTraceStateMembers,
		)
	}

	return TraceState{members: members}, nil
}

// Get returns the value associated with the key or an empty string if the key
// is not present.
func (ts TraceState) Get(key string) string {
	if i := indexTraceStateMember(ts.members, key); i >= 0 {
		return ts.members[i].Value
	}

	return ""
}

// Insert returns a copy of the trace state with the key value pair moved or
// added at the front, as mandated by the specification when a vendor
// mutates the trace state. When the trace state is full the right-most
// member is dropped.
func (ts TraceState) Insert(key, value string) (TraceState, error) {
	if !isValidTraceStateKey(key) {
		return ts, fmt.Errorf("%w: invalid key %q", ErrInvalidTraceState, key)
	}

	if !isValidTraceStateValue(value) {
		return ts, fmt.Errorf(
			"%w: invalid value %q",
			ErrInvalidTraceState,
			value,
		)
	}

	var (
		rest    = ts.Delete(key).members
		members = make([]TraceStateMember, 0, len(rest)+1)
	)

	members = append(members, TraceStateMember{Key: key, Value: value})
	members = append(members, rest...)

	if len(members) > maxTraceStateMembers {
		members = members[:maxTraceStateMembers]
	}

	return TraceState{members: members}, nil
}

// Delete returns a copy of the trace state without the given key.
func (ts TraceState) Delete(key string) TraceState {
	i := indexTraceStateMember(ts.members, key)

	if i < 0 {
		return ts
	}

	return TraceState{members: slices.Delete(slices.Clone(ts.members), i, i+1)}
}

// Len returns the number of members of the trace state.
func (ts TraceState) Len() int { return len(ts.members) }

// String returns the W3C tracestate header representation.
func (ts TraceState) String() string {
	var b strings.Builder

	for i, m := range ts.members {
		if i > 0 {
			b.WriteByte(',')
		}

		b.WriteString(m.Key)
		b.WriteByte('=')
		b.WriteString(m.Value)
	}

	return b.String()
}

func indexTraceStateMember(members []TraceStateMember, key string) int {
	return slices.IndexFunc(
		members,
		func(m TraceStateMember) bool { return m.Key == key },
	)
}

func isValidTraceStateKey(k string) bool {
	tenantID, systemID, multiTenant := strings.Cut(k, "@")

	if !multiTenant {
		return isValidTraceStateKeyPart(k, maxSimpleKeyLen, false)
	}

	return isValidTraceStateKeyPart(tenantID, maxTenantIDLen, true) &&
		isValidTraceStateKeyPart(systemID, maxSystemIDLen, false)
}

func isValidTraceStateKeyPart(s string, maxLen int, digitFirst bool) bool {
	if s == "" || len(s) > maxLen {
		return false
	}

	if !isLowerAlpha(s[0]) && (!digitFirst || !isDigit(s[0])) {
		return false
	}

	for i := 1; i < len(s); i++ {
		switch c := s[i]; {
		case isLowerAlpha(c), isDigit(c):
		case c == '_', c == '-', c == '*', c == '/':
		default:
			return false
		}
	}

	return true
}

func isValidTraceStateValue(v string) bool {
	if v == "" || len(v) > maxValueLen || v[len(v)-1] == ' ' {
		return false
	}

	for i := range len(v) {
		if c := v[i]; c < 0x20 || c > 0x7e || c == ',' || c == '=' {
			return false
		}
	}

	return true
}

func isLowerAlpha(c byte) bool { return 'a' <= c && c <= 'z' }
func isDigit(c byte) bool      { return '0' <= c && c <= '9' }
