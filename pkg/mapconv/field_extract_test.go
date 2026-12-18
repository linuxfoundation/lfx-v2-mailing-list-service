// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package mapconv_test

import (
	"testing"

	"github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/mapconv"
	"github.com/stretchr/testify/assert"
)

func TestStringVal(t *testing.T) {
	tests := []struct {
		name     string
		data     map[string]any
		key      string
		expected string
	}{
		{"string value", map[string]any{"k": "hello"}, "k", "hello"},
		{"float64 whole number", map[string]any{"k": float64(42)}, "k", "42"},
		{"float64 with decimals", map[string]any{"k": float64(3.14)}, "k", "3.14"},
		{"nil value", map[string]any{"k": nil}, "k", ""},
		{"missing key", map[string]any{}, "k", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, mapconv.StringVal(tt.data, tt.key))
		})
	}
}

func TestInt64Ptr(t *testing.T) {
	ptr := func(n int64) *int64 { return &n }

	tests := []struct {
		name     string
		data     map[string]any
		key      string
		expected *int64
	}{
		{"float64 value", map[string]any{"k": float64(99)}, "k", ptr(99)},
		{"string value", map[string]any{"k": "12345"}, "k", ptr(12345)},
		{"empty string", map[string]any{"k": ""}, "k", nil},
		{"nil value", map[string]any{"k": nil}, "k", nil},
		{"missing key", map[string]any{}, "k", nil},
		{"unparseable string", map[string]any{"k": "abc"}, "k", nil},
		{"partial string 123abc", map[string]any{"k": "123abc"}, "k", nil},
		{"non-integer float64 truncated", map[string]any{"k": float64(3.9)}, "k", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, mapconv.Int64Ptr(tt.data, tt.key))
		})
	}
}

func TestStringSliceVal(t *testing.T) {
	tests := []struct {
		name     string
		data     map[string]any
		key      string
		expected []string
	}{
		{"array of strings", map[string]any{"k": []any{"a", "b", "c"}}, "k", []string{"a", "b", "c"}},
		{"single string", map[string]any{"k": "only"}, "k", []string{"only"}},
		{"empty string", map[string]any{"k": ""}, "k", nil},
		{"nil value", map[string]any{"k": nil}, "k", nil},
		{"missing key", map[string]any{}, "k", nil},
		{"non-string items in array are skipped", map[string]any{"k": []any{"a", float64(1), "b"}}, "k", []string{"a", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, mapconv.StringSliceVal(tt.data, tt.key))
		})
	}
}

func TestUint64SliceVal(t *testing.T) {
	tests := []struct {
		name     string
		data     map[string]any
		key      string
		expected []uint64
	}{
		{"array of numbers", map[string]any{"k": []any{float64(1), float64(22), float64(333)}}, "k", []uint64{1, 22, 333}},
		{"array of numeric strings", map[string]any{"k": []any{"7", "8"}}, "k", []uint64{7, 8}},
		{"mixed numbers and strings", map[string]any{"k": []any{float64(1), "2"}}, "k", []uint64{1, 2}},
		{"large id keeps precision it can", map[string]any{"k": []any{float64(9007199254740991)}}, "k", []uint64{9007199254740991}},
		{"unusable items are skipped", map[string]any{"k": []any{float64(-1), float64(1.5), "x", true, nil, float64(4)}}, "k", []uint64{4}},
		{"numbers beyond uint64 are skipped", map[string]any{"k": []any{float64(1e20), float64(18446744073709551616), float64(5)}}, "k", []uint64{5}},
		{"strings beyond uint64 are skipped", map[string]any{"k": []any{"18446744073709551616", "6"}}, "k", []uint64{6}},
		{"msgpack integer types", map[string]any{"k": []any{int8(1), int16(2), int32(3), int64(4), uint8(5), uint16(6), uint32(7), uint64(8), int(9)}}, "k", []uint64{1, 2, 3, 4, 5, 6, 7, 8, 9}},
		{"msgpack negative integers are skipped", map[string]any{"k": []any{int8(-1), int64(-5), int64(3)}}, "k", []uint64{3}},
		{"uint64 above int64 max is kept", map[string]any{"k": []any{uint64(9223372036854775808), "9223372036854775809"}}, "k", []uint64{9223372036854775808, 9223372036854775809}},
		{"nothing usable", map[string]any{"k": []any{"x", float64(-2)}}, "k", nil},
		{"empty array", map[string]any{"k": []any{}}, "k", nil},
		{"not an array", map[string]any{"k": float64(5)}, "k", nil},
		{"nil value", map[string]any{"k": nil}, "k", nil},
		{"missing key", map[string]any{}, "k", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, mapconv.Uint64SliceVal(tt.data, tt.key))
		})
	}
}

func TestUint64Ptr(t *testing.T) {
	u := func(n uint64) *uint64 { return &n }
	tests := []struct {
		name     string
		data     map[string]any
		expected *uint64
	}{
		{"float64", map[string]any{"k": float64(7)}, u(7)},
		{"numeric string", map[string]any{"k": "8"}, u(8)},
		{"msgpack int64", map[string]any{"k": int64(9)}, u(9)},
		{"msgpack uint64", map[string]any{"k": uint64(10)}, u(10)},
		{"string above int64 max", map[string]any{"k": "9223372036854775808"}, u(9223372036854775808)},
		{"uint64 above int64 max", map[string]any{"k": uint64(18446744073709551615)}, u(18446744073709551615)},
		{"zero", map[string]any{"k": float64(0)}, u(0)},
		{"negative float", map[string]any{"k": float64(-1)}, nil},
		{"negative msgpack int", map[string]any{"k": int8(-1)}, nil},
		{"fractional", map[string]any{"k": float64(1.5)}, nil},
		{"float64 beyond uint64", map[string]any{"k": float64(1e20)}, nil},
		{"string beyond uint64", map[string]any{"k": "18446744073709551616"}, nil},
		{"non-numeric string", map[string]any{"k": "x"}, nil},
		{"wrong type", map[string]any{"k": true}, nil},
		{"nil value", map[string]any{"k": nil}, nil},
		{"missing key", map[string]any{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, mapconv.Uint64Ptr(tt.data, "k"))
		})
	}
}
