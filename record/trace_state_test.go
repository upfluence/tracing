package record

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func buildTraceStateHeader(n int) string {
	var members = make([]string, n)

	for i := range n {
		members[i] = "k" + strconv.Itoa(i) + "=v"
	}

	return strings.Join(members, ",")
}

func TestParseTraceState(t *testing.T) {
	for _, tt := range []struct {
		name    string
		have    string
		want    TraceState
		wantErr error
	}{
		{
			name: "empty",
		},
		{
			name: "single member",
			have: "congo=t61rcWkgMzE",
			want: TraceState{
				members: []TraceStateMember{
					{Key: "congo", Value: "t61rcWkgMzE"},
				},
			},
		},
		{
			name: "multiple members with optional whitespaces",
			have: "rojo=00f067aa0ba902b7 ,\tcongo=t61rcWkgMzE,, ",
			want: TraceState{
				members: []TraceStateMember{
					{Key: "rojo", Value: "00f067aa0ba902b7"},
					{Key: "congo", Value: "t61rcWkgMzE"},
				},
			},
		},
		{
			name: "multi tenant key",
			have: "fw529a3039@dt=value,1tenant@sys_-*/1=v",
			want: TraceState{
				members: []TraceStateMember{
					{Key: "fw529a3039@dt", Value: "value"},
					{Key: "1tenant@sys_-*/1", Value: "v"},
				},
			},
		},
		{
			name: "value with inner space",
			have: "foo=bar baz",
			want: TraceState{
				members: []TraceStateMember{{Key: "foo", Value: "bar baz"}},
			},
		},
		{
			name:    "missing equal sign",
			have:    "foo",
			wantErr: ErrInvalidTraceState,
		},
		{
			name:    "empty value",
			have:    "foo=",
			wantErr: ErrInvalidTraceState,
		},
		{
			name:    "uppercase key",
			have:    "Foo=bar",
			wantErr: ErrInvalidTraceState,
		},
		{
			name:    "simple key starting with a digit",
			have:    "1foo=bar",
			wantErr: ErrInvalidTraceState,
		},
		{
			name:    "system ID starting with a digit",
			have:    "foo@1bar=baz",
			wantErr: ErrInvalidTraceState,
		},
		{
			name:    "system ID too long",
			have:    "foo@abcdefghijklmno=baz",
			wantErr: ErrInvalidTraceState,
		},
		{
			name:    "multiple at signs",
			have:    "foo@bar@baz=qux",
			wantErr: ErrInvalidTraceState,
		},
		{
			name:    "value with equal sign",
			have:    "foo=bar=baz",
			wantErr: ErrInvalidTraceState,
		},
		{
			name:    "value with non printable character",
			have:    "foo=bar\x01",
			wantErr: ErrInvalidTraceState,
		},
		{
			name:    "duplicate key",
			have:    "foo=bar,foo=baz",
			wantErr: ErrInvalidTraceState,
		},
		{
			name:    "too many members",
			have:    buildTraceStateHeader(33),
			wantErr: ErrInvalidTraceState,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseTraceState(tt.have)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestTraceStateInsert(t *testing.T) {
	full, err := ParseTraceState(buildTraceStateHeader(32))

	require.NoError(t, err)

	for _, tt := range []struct {
		name      string
		have      string
		haveKey   string
		haveValue string
		want      string
		wantErr   error
	}{
		{
			name:      "add to empty",
			haveKey:   "foo",
			haveValue: "bar",
			want:      "foo=bar",
		},
		{
			name:      "add new key at the front",
			have:      "rojo=1,congo=2",
			haveKey:   "foo",
			haveValue: "bar",
			want:      "foo=bar,rojo=1,congo=2",
		},
		{
			name:      "update existing key and move it at the front",
			have:      "rojo=1,congo=2",
			haveKey:   "congo",
			haveValue: "3",
			want:      "congo=3,rojo=1",
		},
		{
			name:      "drop right-most member when full",
			have:      full.String(),
			haveKey:   "foo",
			haveValue: "bar",
			want:      "foo=bar," + buildTraceStateHeader(31),
		},
		{
			name:      "invalid key",
			have:      "rojo=1",
			haveKey:   "Foo",
			haveValue: "bar",
			want:      "rojo=1",
			wantErr:   ErrInvalidTraceState,
		},
		{
			name:      "invalid value",
			have:      "rojo=1",
			haveKey:   "foo",
			haveValue: "bar,baz",
			want:      "rojo=1",
			wantErr:   ErrInvalidTraceState,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ts, err := ParseTraceState(tt.have)

			require.NoError(t, err)

			got, err := ts.Insert(tt.haveKey, tt.haveValue)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got.String())
			assert.Equal(t, tt.have, ts.String())
		})
	}
}

func TestTraceStateDelete(t *testing.T) {
	for _, tt := range []struct {
		name    string
		have    string
		haveKey string
		want    string
	}{
		{
			name:    "delete from empty",
			haveKey: "foo",
		},
		{
			name:    "delete missing key",
			have:    "rojo=1,congo=2",
			haveKey: "foo",
			want:    "rojo=1,congo=2",
		},
		{
			name:    "delete existing key",
			have:    "rojo=1,foo=bar,congo=2",
			haveKey: "foo",
			want:    "rojo=1,congo=2",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ts, err := ParseTraceState(tt.have)

			require.NoError(t, err)

			got := ts.Delete(tt.haveKey)

			assert.Equal(t, tt.want, got.String())
			assert.Equal(t, tt.have, ts.String())
		})
	}
}

func TestTraceStateGet(t *testing.T) {
	ts, err := ParseTraceState("rojo=1,congo=2")

	require.NoError(t, err)

	assert.Equal(t, "2", ts.Get("congo"))
	assert.Empty(t, ts.Get("foo"))
	assert.Equal(t, 2, ts.Len())
}
