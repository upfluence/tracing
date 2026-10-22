package baggage

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func buildHeader(n int) string {
	var members = make([]string, n)

	for i := range n {
		members[i] = "k" + strconv.Itoa(i) + "=v"
	}

	return strings.Join(members, ",")
}

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		name    string
		have    string
		want    []Member
		wantErr error
	}{
		{
			name: "empty",
		},
		{
			name: "specification example",
			have: "key1=value1;property1;property2, key2 = value2, " +
				"key3=value3; propertyKey=propertyValue",
			want: []Member{
				{
					Key:   "key1",
					Value: "value1",
					Properties: []Property{
						{Key: "property1"},
						{Key: "property2"},
					},
				},
				{Key: "key2", Value: "value2"},
				{
					Key:        "key3",
					Value:      "value3",
					Properties: []Property{{Key: "propertyKey", Value: "propertyValue"}},
				},
			},
		},
		{
			name: "percent encoded values",
			have: "k=hello%20world%2C%C3%a9;p=a%3Bb",
			want: []Member{
				{
					Key:        "k",
					Value:      "hello world,é",
					Properties: []Property{{Key: "p", Value: "a;b"}},
				},
			},
		},
		{
			name: "last duplicate wins and keeps the first position",
			have: "a=1,b=2,a=3",
			want: []Member{{Key: "a", Value: "3"}, {Key: "b", Value: "2"}},
		},
		{
			name: "empty members and values",
			have: "a=,,b=2,",
			want: []Member{{Key: "a"}, {Key: "b", Value: "2"}},
		},
		{
			name:    "missing equal sign",
			have:    "a",
			wantErr: ErrInvalidBaggage,
		},
		{
			name:    "empty key",
			have:    "=v",
			wantErr: ErrInvalidBaggage,
		},
		{
			name:    "key is not a token",
			have:    "a b=v",
			wantErr: ErrInvalidBaggage,
		},
		{
			name:    "invalid escape sequence",
			have:    "a=%zz",
			wantErr: ErrInvalidBaggage,
		},
		{
			name:    "truncated escape sequence",
			have:    "a=%2",
			wantErr: ErrInvalidBaggage,
		},
		{
			name:    "invalid UTF-8",
			have:    "a=%FF",
			wantErr: ErrInvalidBaggage,
		},
		{
			name:    "unescaped space in value",
			have:    "a=b c",
			wantErr: ErrInvalidBaggage,
		},
		{
			name:    "property with empty key",
			have:    "a=1;=x",
			wantErr: ErrInvalidBaggage,
		},
		{
			name:    "too many members",
			have:    buildHeader(181),
			wantErr: ErrInvalidBaggage,
		},
		{
			name:    "too long",
			have:    "a=" + strings.Repeat("b", 4096),
			wantErr: ErrInvalidBaggage,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.have)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got.Members())
		})
	}
}

func TestString(t *testing.T) {
	b, err := NewBaggage(
		Member{Key: "k1", Value: "hello world,é%"},
		Member{
			Key:   "k2",
			Value: "v",
			Properties: []Property{
				{Key: "p1"},
				{Key: "p2", Value: "x y"},
			},
		},
	)

	require.NoError(t, err)

	const want = "k1=hello%20world%2C%C3%A9%25,k2=v;p1;p2=x%20y"

	assert.Equal(t, want, b.String())

	parsed, err := Parse(want)

	require.NoError(t, err)
	assert.Equal(t, b, parsed)
	assert.Empty(t, Baggage{}.String())
}

func TestNewAndSet(t *testing.T) {
	for _, tt := range []struct {
		name    string
		have    []Member
		want    []Member
		wantErr error
	}{
		{
			name: "no members",
		},
		{
			name: "replaces in place",
			have: []Member{
				{Key: "a", Value: "1"},
				{Key: "b", Value: "2"},
				{Key: "a", Value: "3"},
			},
			want: []Member{{Key: "a", Value: "3"}, {Key: "b", Value: "2"}},
		},
		{
			name:    "empty key",
			have:    []Member{{Value: "1"}},
			wantErr: ErrInvalidBaggage,
		},
		{
			name:    "key is not a token",
			have:    []Member{{Key: "a b"}},
			wantErr: ErrInvalidBaggage,
		},
		{
			name:    "invalid UTF-8 value",
			have:    []Member{{Key: "a", Value: "\xff"}},
			wantErr: ErrInvalidBaggage,
		},
		{
			name: "invalid property key",
			have: []Member{
				{Key: "a", Properties: []Property{{Key: "p q"}}},
			},
			wantErr: ErrInvalidBaggage,
		},
		{
			name:    "serialized size limit",
			have:    []Member{{Key: "a", Value: strings.Repeat("b", 4096)}},
			wantErr: ErrInvalidBaggage,
		},
		{
			name: "member count limit",
			have: func() []Member {
				var ms []Member

				for i := range 181 {
					ms = append(ms, Member{Key: "k" + strconv.Itoa(i)})
				}

				return ms
			}(),
			wantErr: ErrInvalidBaggage,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewBaggage(tt.have...)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got.Members())
		})
	}
}

func TestImmutability(t *testing.T) {
	b1, err := NewBaggage(Member{
		Key:        "a",
		Value:      "1",
		Properties: []Property{{Key: "p"}},
	})

	require.NoError(t, err)

	b2, err := b1.Set(Member{Key: "b", Value: "2"})

	require.NoError(t, err)

	b3 := b2.Delete("a")

	assert.Equal(t, "a=1;p", b1.String())
	assert.Equal(t, "a=1;p,b=2", b2.String())
	assert.Equal(t, "b=2", b3.String())
	assert.Equal(t, b2, b2.Delete("missing"))

	m, ok := b1.Get("a")

	require.True(t, ok)

	m.Properties[0].Key = "changed"
	b1.Members()[0].Properties[0].Key = "changed"

	assert.Equal(t, "a=1;p", b1.String())

	_, ok = b1.Get("missing")

	assert.False(t, ok)
	assert.Equal(t, 1, b1.Len())
}

func TestContext(t *testing.T) {
	b, err := NewBaggage(Member{Key: "a", Value: "1"})

	require.NoError(t, err)

	assert.Equal(t, Baggage{}, FromContext(context.Background()))
	assert.Equal(t, b, FromContext(ContextWith(context.Background(), b)))
}
