// -*- Mode: Go; indent-tabs-mode: t -*-
//
// Copyright (C) 2025 Schneider Electric
//
// SPDX-License-Identifier: Apache-2.0

package autoevent

import (
	"testing"

	"github.com/edgexfoundry/go-mod-core-contracts/v4/common"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos"
)

func TestReadingsCacheEmptyReadings(t *testing.T) {
	t.Run("Empty readings", func(t *testing.T) {
		cache := newCommandsReadingsCache()
		ae := autoCommand{}
		cacheHasBeenUpdated := cache.UpdateReadingsFromSource("source", []dtos.BaseReading{}, ae)

		if cacheHasBeenUpdated {
			t.Fatal("Cache is empty, expected readings to have changed")
		}
	})

	t.Run("Nil readings", func(t *testing.T) {
		cache := newCommandsReadingsCache()
		ae := autoCommand{}
		cacheHasBeenUpdated := cache.UpdateReadingsFromSource("source", nil, ae)

		if cacheHasBeenUpdated {
			t.Fatal("Cache is empty, expected readings to have changed")
		}
	})

	t.Run("Readings", func(t *testing.T) {
		cache := newCommandsReadingsCache()
		ae := autoCommand{}
		cacheHasBeenUpdated := cache.UpdateReadingsFromSource("source", []dtos.BaseReading{
			{
				ResourceName: "resource",
				ValueType:    "value",
			},
		}, ae)

		if !cacheHasBeenUpdated {
			t.Fatal("Cache is empty, expected readings to have changed")
		}
	})
}

func TestReadingsCacheSimpleReading(t *testing.T) {
	tests := []struct {
		Name         string
		ValueType    string
		ValuesBefore []string
		ValuesAfter  []string
	}{
		{
			Name:         "Bool",
			ValueType:    common.ValueTypeBool,
			ValuesBefore: []string{"true", "false"},
			ValuesAfter:  []string{"true", "true"},
		}, {
			Name:         "String",
			ValueType:    common.ValueTypeString,
			ValuesBefore: []string{"value1", "value2"},
			ValuesAfter:  []string{"value1", "new value2"},
		}, {
			Name:         "Uint8",
			ValueType:    common.ValueTypeUint8,
			ValuesBefore: []string{"1", "2"},
			ValuesAfter:  []string{"1", "3"},
		}, {
			Name:         "Uint16",
			ValueType:    common.ValueTypeUint16,
			ValuesBefore: []string{"1", "2"},
			ValuesAfter:  []string{"1", "3"},
		}, {
			Name:         "Uint32",
			ValueType:    common.ValueTypeUint32,
			ValuesBefore: []string{"1", "2"},
			ValuesAfter:  []string{"1", "3"},
		}, {
			Name:         "Uint64",
			ValueType:    common.ValueTypeUint64,
			ValuesBefore: []string{"1", "2"},
			ValuesAfter:  []string{"1", "3"},
		}, {
			Name:         "Int8",
			ValueType:    common.ValueTypeInt8,
			ValuesBefore: []string{"1", "2"},
			ValuesAfter:  []string{"1", "3"},
		}, {
			Name:         "Int16",
			ValueType:    common.ValueTypeInt16,
			ValuesBefore: []string{"1", "2"},
			ValuesAfter:  []string{"1", "3"},
		}, {
			Name:         "Int32",
			ValueType:    common.ValueTypeInt32,
			ValuesBefore: []string{"1", "2"},
			ValuesAfter:  []string{"1", "3"},
		}, {
			Name:         "Int64",
			ValueType:    common.ValueTypeInt64,
			ValuesBefore: []string{"1", "2"},
			ValuesAfter:  []string{"1", "3"},
		}, {
			Name:         "Float32",
			ValueType:    common.ValueTypeFloat32,
			ValuesBefore: []string{"1.1", "2.2"},
			ValuesAfter:  []string{"1.1", "3.3"},
		}, {
			Name:         "Float64",
			ValueType:    common.ValueTypeFloat64,
			ValuesBefore: []string{"1.1", "2.2"},
			ValuesAfter:  []string{"1.1", "3.3"},
		}, {
			Name:         "Bool Array",
			ValueType:    common.ValueTypeBoolArray,
			ValuesBefore: []string{"[true, false]", "[true, false]"},
			ValuesAfter:  []string{"[true, false]", "[true, true]"},
		}, {
			Name:         "String Array",
			ValueType:    common.ValueTypeStringArray,
			ValuesBefore: []string{"[a, b, c]", "[a, b, c]"},
			ValuesAfter:  []string{"[a, b, c]", "[a, b, c, d]"},
		}, {
			Name:         "String Array",
			ValueType:    common.ValueTypeStringArray,
			ValuesBefore: []string{"[a, b, c]", "[a, b, c]"},
			ValuesAfter:  []string{"[a, b, c]", "[a, b, c, d]"},
		}, {
			Name:         "Uint8 Array",
			ValueType:    common.ValueTypeUint8Array,
			ValuesBefore: []string{"[1, 2, 3]", "[1, 2, 3]"},
			ValuesAfter:  []string{"[1, 2, 3]", "[1, 2, 4]"},
		}, {
			Name:         "Uint16 Array",
			ValueType:    common.ValueTypeUint16Array,
			ValuesBefore: []string{"[1, 2, 3]", "[1, 2, 3]"},
			ValuesAfter:  []string{"[1, 2, 3]", "[1, 2, 4]"},
		}, {
			Name:         "Uint32 Array",
			ValueType:    common.ValueTypeUint32Array,
			ValuesBefore: []string{"[1, 2, 3]", "[1, 2, 3]"},
			ValuesAfter:  []string{"[1, 2, 3]", "[1, 2, 4]"},
		}, {
			Name:         "Uint64 Array",
			ValueType:    common.ValueTypeUint64Array,
			ValuesBefore: []string{"[1, 2, 3]", "[1, 2, 3]"},
			ValuesAfter:  []string{"[1, 2, 3]", "[1, 2, 4]"},
		}, {
			Name:         "Int8 Array",
			ValueType:    common.ValueTypeInt8Array,
			ValuesBefore: []string{"[1, 2, 3]", "[1, 2, 3]"},
			ValuesAfter:  []string{"[1, 2, 3]", "[1, 2, 4]"},
		}, {
			Name:         "Int16 Array",
			ValueType:    common.ValueTypeInt16Array,
			ValuesBefore: []string{"[1, 2, 3]", "[1, 2, 3]"},
			ValuesAfter:  []string{"[1, 2, 3]", "[1, 2, 4]"},
		}, {
			Name:         "Int32 Array",
			ValueType:    common.ValueTypeInt32Array,
			ValuesBefore: []string{"[1, 2, 3]", "[1, 2, 3]"},
			ValuesAfter:  []string{"[1, 2, 3]", "[1, 2, 4]"},
		}, {
			Name:         "Int64 Array",
			ValueType:    common.ValueTypeInt64Array,
			ValuesBefore: []string{"[1, 2, 3]", "[1, 2, 3]"},
			ValuesAfter:  []string{"[1, 2, 3]", "[1, 2, 4]"},
		}, {
			Name:         "Float32 Array",
			ValueType:    common.ValueTypeFloat32Array,
			ValuesBefore: []string{"[1.1, 2.2, 3.3]", "[1.1, 2.2, 3.3]"},
			ValuesAfter:  []string{"[1.1, 2.2, 3.3]", "[1.1, 2.2, 4.4]"},
		}, {
			Name:         "Float64 Array",
			ValueType:    common.ValueTypeFloat64Array,
			ValuesBefore: []string{"[1.1, 2.2, 3.3]", "[1.1, 2.2, 3.3]"},
			ValuesAfter:  []string{"[1.1, 2.2, 3.3]", "[1.1, 2.2, 4.4]"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.Name, func(t *testing.T) {
			cache := newCommandsReadingsCache()
			ae := autoCommand{}
			cacheHasBeenUpdated := cache.UpdateReadingsFromSource("source", []dtos.BaseReading{
				{
					ResourceName: "resource1",
					ValueType:    tt.ValueType,
					SimpleReading: dtos.SimpleReading{
						Value: tt.ValuesBefore[0],
					},
				}, {
					ResourceName: "resource2",
					ValueType:    tt.ValueType,
					SimpleReading: dtos.SimpleReading{
						Value: tt.ValuesBefore[1],
					},
				},
			}, ae)

			if !cacheHasBeenUpdated {
				t.Fatal("Cache is empty, expected readings to have changed")
			}
			cacheHasBeenUpdated = cache.UpdateReadingsFromSource("source", []dtos.BaseReading{
				{
					ResourceName: "resource1",
					ValueType:    tt.ValueType,
					SimpleReading: dtos.SimpleReading{
						Value: tt.ValuesBefore[0],
					},
				}, {
					ResourceName: "resource2",
					ValueType:    tt.ValueType,
					SimpleReading: dtos.SimpleReading{
						Value: tt.ValuesBefore[1],
					},
				},
			}, ae)

			if cacheHasBeenUpdated {
				t.Fatal("Expected readings to have not changed")
			}

			cacheHasBeenUpdated = cache.UpdateReadingsFromSource("source", []dtos.BaseReading{
				{
					ResourceName: "resource1",
					ValueType:    tt.ValueType,
					SimpleReading: dtos.SimpleReading{
						Value: tt.ValuesAfter[0],
					},
				}, {
					ResourceName: "resource2",
					ValueType:    tt.ValueType,
					SimpleReading: dtos.SimpleReading{
						Value: tt.ValuesAfter[1],
					},
				},
			}, ae)

			if !cacheHasBeenUpdated {
				t.Fatal("Expected readings to have changed because resource2 changed")
			}
		})
	}
}

func TestReadingsCacheBinaryReading(t *testing.T) {

	tests := []struct {
		Name         string
		ValuesBefore []string
		ValuesAfter  []string

		MediaTypeBefore []string
		MediaTypeAfter  []string
	}{
		{
			Name:            "Value changed",
			ValuesBefore:    []string{"value1", "value2"},
			ValuesAfter:     []string{"value1", "new value2"},
			MediaTypeBefore: []string{"application/json", "application/json"},
			MediaTypeAfter:  []string{"application/json", "application/json"},
		}, {
			Name:            "Media type changed",
			ValuesBefore:    []string{"value1", "value2"},
			ValuesAfter:     []string{"value1", "value1"},
			MediaTypeBefore: []string{"application/json", "application/json"},
			MediaTypeAfter:  []string{"application/json", "application/xml"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.Name, func(t *testing.T) {
			cache := newCommandsReadingsCache()
			ae := autoCommand{}
			cacheHasBeenUpdated := cache.UpdateReadingsFromSource("source", []dtos.BaseReading{
				{
					ResourceName: "resource1",
					ValueType:    common.ValueTypeBinary,
					BinaryReading: dtos.BinaryReading{
						BinaryValue: []byte(tt.ValuesBefore[0]),
						MediaType:   tt.MediaTypeBefore[0],
					},
				},
				{
					ResourceName: "resource2",
					ValueType:    common.ValueTypeBinary,
					BinaryReading: dtos.BinaryReading{
						BinaryValue: []byte(tt.ValuesBefore[1]),
						MediaType:   tt.MediaTypeBefore[1],
					},
				},
			}, ae)

			if !cacheHasBeenUpdated {
				t.Fatal("Cache is empty, expected readings to have changed")
			}

			cacheHasBeenUpdated = cache.UpdateReadingsFromSource("source", []dtos.BaseReading{
				{
					ResourceName: "resource1",
					ValueType:    common.ValueTypeBinary,
					BinaryReading: dtos.BinaryReading{
						BinaryValue: []byte(tt.ValuesBefore[0]),
						MediaType:   tt.MediaTypeBefore[0],
					},
				},
				{
					ResourceName: "resource2",
					ValueType:    common.ValueTypeBinary,
					BinaryReading: dtos.BinaryReading{
						BinaryValue: []byte(tt.ValuesBefore[1]),
						MediaType:   tt.MediaTypeBefore[1],
					},
				},
			}, ae)

			if cacheHasBeenUpdated {
				t.Fatal("Expected readings to have not changed")
			}

			cacheHasBeenUpdated = cache.UpdateReadingsFromSource("source", []dtos.BaseReading{
				{
					ResourceName: "resource1",
					ValueType:    common.ValueTypeBinary,
					BinaryReading: dtos.BinaryReading{
						BinaryValue: []byte(tt.ValuesAfter[0]),
						MediaType:   tt.MediaTypeAfter[0],
					},
				},
				{
					ResourceName: "resource2",
					ValueType:    common.ValueTypeBinary,
					BinaryReading: dtos.BinaryReading{
						BinaryValue: []byte(tt.ValuesAfter[1]),
						MediaType:   tt.MediaTypeAfter[1],
					},
				},
			}, ae)

			if !cacheHasBeenUpdated {
				t.Fatal("Expected readings to have changed")
			}
		})
	}
}

func TestReadingsCacheObjectReading(t *testing.T) {

	tests := []struct {
		Name         string
		ValuesBefore []any
		ValuesAfter  []any
	}{
		{
			Name:         "String",
			ValuesBefore: []any{"value1", "value2"},
			ValuesAfter:  []any{"value1", "new value2"},
		}, {
			Name:         "Object value changed",
			ValuesBefore: []any{map[string]any{"key1": "value1"}, map[string]any{"key1": "value2"}},
			ValuesAfter:  []any{map[string]any{"key1": "value1"}, map[string]any{"key1": "new value2"}},
		}, {
			Name:         "Object key changed",
			ValuesBefore: []any{map[string]any{"key1": "value1"}, map[string]any{"key1": "value2"}},
			ValuesAfter:  []any{map[string]any{"key1": "value1"}, map[string]any{"key2": "value2"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.Name, func(t *testing.T) {
			cache := newCommandsReadingsCache()
			ae := autoCommand{}
			cacheHasBeenUpdated := cache.UpdateReadingsFromSource("source", []dtos.BaseReading{
				{
					ResourceName: "resource1",
					ValueType:    common.ValueTypeObject,
					ObjectReading: dtos.ObjectReading{
						ObjectValue: tt.ValuesBefore[0],
					},
				},
				{
					ResourceName: "resource2",
					ValueType:    common.ValueTypeObject,
					ObjectReading: dtos.ObjectReading{
						ObjectValue: tt.ValuesBefore[1],
					},
				},
			}, ae)

			if !cacheHasBeenUpdated {
				t.Fatal("Cache is empty, expected readings to have changed")
			}

			cacheHasBeenUpdated = cache.UpdateReadingsFromSource("source", []dtos.BaseReading{
				{
					ResourceName: "resource1",
					ValueType:    common.ValueTypeObject,
					ObjectReading: dtos.ObjectReading{
						ObjectValue: tt.ValuesBefore[0],
					},
				},
				{
					ResourceName: "resource2",
					ValueType:    common.ValueTypeObject,
					ObjectReading: dtos.ObjectReading{
						ObjectValue: tt.ValuesBefore[1],
					},
				},
			}, ae)

			if cacheHasBeenUpdated {
				t.Fatal("Expected readings to have not changed")
			}

			cacheHasBeenUpdated = cache.UpdateReadingsFromSource("source", []dtos.BaseReading{
				{
					ResourceName: "resource1",
					ValueType:    common.ValueTypeObject,
					ObjectReading: dtos.ObjectReading{
						ObjectValue: tt.ValuesAfter[0],
					},
				},
				{
					ResourceName: "resource2",
					ValueType:    common.ValueTypeObject,
					ObjectReading: dtos.ObjectReading{
						ObjectValue: tt.ValuesAfter[1],
					},
				},
			}, ae)

			if !cacheHasBeenUpdated {
				t.Fatal("Expected readings to have changed")
			}
		})
	}
}
