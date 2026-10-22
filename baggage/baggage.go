package baggage

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxMembers = 180
	maxBytes   = 4096

	whitespaces = " \t"
	upperHex    = "0123456789ABCDEF"
)

// ErrInvalidBaggage is returned when a baggage or one of its members does
// not follow the W3C Baggage specification.
var ErrInvalidBaggage = errors.New("baggage: invalid baggage")

// Property is metadata attached to a member. A property with an empty value
// is serialized as a bare key.
type Property struct {
	Key   string
	Value string
}

// Member is a single entry of a Baggage. The key must be a token as defined
// by RFC 7230, the value can be any valid UTF-8 string.
type Member struct {
	Key        string
	Value      string
	Properties []Property
}

func (m Member) clone() Member {
	m.Properties = slices.Clone(m.Properties)

	return m
}

func (m Member) validate() error {
	if !isToken(m.Key) {
		return fmt.Errorf("%w: invalid key %q", ErrInvalidBaggage, m.Key)
	}

	if !utf8.ValidString(m.Value) {
		return fmt.Errorf("%w: invalid value for %q", ErrInvalidBaggage, m.Key)
	}

	for _, p := range m.Properties {
		if !isToken(p.Key) || !utf8.ValidString(p.Value) {
			return fmt.Errorf(
				"%w: invalid property %q of %q",
				ErrInvalidBaggage,
				p.Key,
				m.Key,
			)
		}
	}

	return nil
}

// Baggage is an immutable ordered set of members. The zero value is an empty
// baggage.
type Baggage struct {
	members []Member
}

// NewBaggage returns a baggage made of the members. When a key is repeated the
// last member wins.
func NewBaggage(ms ...Member) (Baggage, error) {
	var b Baggage

	for _, m := range ms {
		var err error

		b, err = b.Set(m)

		if err != nil {
			return Baggage{}, err
		}
	}

	return b, nil
}

// Parse parses the value of a W3C baggage header. When a key is repeated the
// last member wins.
func Parse(s string) (Baggage, error) {
	if len(s) > maxBytes {
		return Baggage{}, fmt.Errorf(
			"%w: larger than %d bytes",
			ErrInvalidBaggage,
			maxBytes,
		)
	}

	var members []Member

	for raw := range strings.SplitSeq(s, ",") {
		raw = strings.Trim(raw, whitespaces)

		if raw == "" {
			continue
		}

		m, err := parseMember(raw)

		if err != nil {
			return Baggage{}, err
		}

		if i := indexMember(members, m.Key); i >= 0 {
			members[i] = m

			continue
		}

		members = append(members, m)
	}

	if len(members) > maxMembers {
		return Baggage{}, fmt.Errorf(
			"%w: more than %d members",
			ErrInvalidBaggage,
			maxMembers,
		)
	}

	return Baggage{members: members}, nil
}

// Get returns the member with the given key.
func (b Baggage) Get(key string) (Member, bool) {
	if i := indexMember(b.members, key); i >= 0 {
		return b.members[i].clone(), true
	}

	return Member{}, false
}

// Set returns a copy of the baggage with the member added, or replaced in
// place if its key is already present. It fails if the member is invalid or
// if the baggage would exceed the limits of the specification, 180 members
// and 4096 bytes once serialized.
func (b Baggage) Set(m Member) (Baggage, error) {
	if err := m.validate(); err != nil {
		return b, err
	}

	var (
		members = slices.Clone(b.members)
		i       = indexMember(members, m.Key)
	)

	if i >= 0 {
		members[i] = m.clone()
	} else {
		members = append(members, m.clone())
	}

	nb := Baggage{members: members}

	if len(members) > maxMembers || len(nb.String()) > maxBytes {
		return b, fmt.Errorf("%w: limits exceeded", ErrInvalidBaggage)
	}

	return nb, nil
}

// Delete returns a copy of the baggage without the given key.
func (b Baggage) Delete(key string) Baggage {
	i := indexMember(b.members, key)

	if i < 0 {
		return b
	}

	return Baggage{members: slices.Delete(slices.Clone(b.members), i, i+1)}
}

// Members returns a copy of the members, in order.
func (b Baggage) Members() []Member {
	if len(b.members) == 0 {
		return nil
	}

	ms := make([]Member, len(b.members))

	for i, m := range b.members {
		ms[i] = m.clone()
	}

	return ms
}

// Len returns the number of members.
func (b Baggage) Len() int { return len(b.members) }

// String returns the W3C baggage header representation.
func (b Baggage) String() string {
	var sb strings.Builder

	for i, m := range b.members {
		if i > 0 {
			sb.WriteByte(',')
		}

		sb.WriteString(m.Key)
		sb.WriteByte('=')
		writeEscaped(&sb, m.Value)

		for _, p := range m.Properties {
			sb.WriteByte(';')
			sb.WriteString(p.Key)

			if p.Value != "" {
				sb.WriteByte('=')
				writeEscaped(&sb, p.Value)
			}
		}
	}

	return sb.String()
}

func indexMember(members []Member, key string) int {
	return slices.IndexFunc(members, func(m Member) bool { return m.Key == key })
}

func parseMember(raw string) (Member, error) {
	parts := strings.Split(raw, ";")

	k, v, ok := strings.Cut(parts[0], "=")

	if !ok {
		return Member{}, fmt.Errorf("%w: invalid member %q", ErrInvalidBaggage, raw)
	}

	m := Member{Key: strings.Trim(k, whitespaces)}

	value, ok := unescape(strings.Trim(v, whitespaces))

	if !ok {
		return Member{}, fmt.Errorf("%w: invalid value %q", ErrInvalidBaggage, v)
	}

	m.Value = value

	for _, rawProp := range parts[1:] {
		rawProp = strings.Trim(rawProp, whitespaces)

		if rawProp == "" {
			continue
		}

		pk, pv, _ := strings.Cut(rawProp, "=")

		pvalue, ok := unescape(strings.Trim(pv, whitespaces))

		if !ok {
			return Member{}, fmt.Errorf(
				"%w: invalid property %q",
				ErrInvalidBaggage,
				rawProp,
			)
		}

		m.Properties = append(
			m.Properties,
			Property{Key: strings.Trim(pk, whitespaces), Value: pvalue},
		)
	}

	if err := m.validate(); err != nil {
		return Member{}, err
	}

	return m, nil
}

func isToken(s string) bool {
	if s == "" {
		return false
	}

	for i := range len(s) {
		if !isTokenChar(s[i]) {
			return false
		}
	}

	return true
}

func isTokenChar(c byte) bool {
	switch {
	case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		return true
	}

	return strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0
}

// isValueOctet reports whether c can appear unescaped in a serialized value.
// The percent sign is excluded as it introduces an escape sequence.
func isValueOctet(c byte) bool {
	switch {
	case c == 0x21,
		0x23 <= c && c <= 0x2b && c != '%',
		0x2d <= c && c <= 0x3a,
		0x3c <= c && c <= 0x5b,
		0x5d <= c && c <= 0x7e:
		return true
	}

	return false
}

func writeEscaped(sb *strings.Builder, s string) {
	for i := range len(s) {
		c := s[i]

		if isValueOctet(c) {
			sb.WriteByte(c)

			continue
		}

		sb.WriteByte('%')
		sb.WriteByte(upperHex[c>>4])
		sb.WriteByte(upperHex[c&0x0f])
	}
}

func unescape(s string) (string, bool) {
	var sb strings.Builder

	for i := 0; i < len(s); i++ {
		c := s[i]

		switch {
		case c == '%':
			if i+2 >= len(s) {
				return "", false
			}

			hi, okHi := hexValue(s[i+1])
			lo, okLo := hexValue(s[i+2])

			if !okHi || !okLo {
				return "", false
			}

			sb.WriteByte(hi<<4 | lo)

			i += 2
		case isValueOctet(c):
			sb.WriteByte(c)
		default:
			return "", false
		}
	}

	out := sb.String()

	return out, utf8.ValidString(out)
}

func hexValue(c byte) (byte, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	}

	return 0, false
}
