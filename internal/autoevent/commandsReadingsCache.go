// -*- Mode: Go; indent-tabs-mode: t -*-
//
// Copyright (C) 2025 Schneider Electric
//
// SPDX-License-Identifier: Apache-2.0

package autoevent

import (
	"encoding/json"
	"math"
	"sync"

	"github.com/OneOfOne/xxhash"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/common"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos"
	"github.com/spf13/cast"
)

type commandsReadingsCache struct {
	cache map[string]readingsCache
	mutex sync.Mutex
}

func newCommandsReadingsCache() commandsReadingsCache {
	return commandsReadingsCache{
		cache: make(map[string]readingsCache),
	}
}

// UpdateReadingsFromSource updates the readings cache for a specific source
func (crc *commandsReadingsCache) UpdateReadingsFromSource(sourceName string, readings []dtos.BaseReading, ae autoCommand) (hasBeenUpdated bool) {
	crc.mutex.Lock()
	defer crc.mutex.Unlock()
	cache := crc.cache[sourceName]
	hasBeenUpdated = cache.UpdateReadings(readings, ae)
	crc.cache[sourceName] = cache
	return hasBeenUpdated
}

type readingsCache struct {
	lastReadings map[string]interface{}
}

// UpdateReadings updates the reading cache of one source
func (rc *readingsCache) UpdateReadings(readings []dtos.BaseReading, ae autoCommand) (hasBeenUpdated bool) {
	if len(rc.lastReadings) != len(readings) {
		rc.renewLastReadings(readings)
		return true
	}

	for _, reading := range readings {
		if lastReading, ok := rc.lastReadings[reading.ResourceName]; ok {
			switch reading.ValueType {
			case common.ValueTypeBinary:
				hasBeenUpdated = hasBeenUpdated || rc.handleBinaryReading(reading, lastReading)
			case common.ValueTypeUint8, common.ValueTypeUint16, common.ValueTypeUint32, common.ValueTypeUint64,
				common.ValueTypeInt8, common.ValueTypeInt16, common.ValueTypeInt32, common.ValueTypeInt64,
				common.ValueTypeFloat32, common.ValueTypeFloat64:
				hasBeenUpdated = hasBeenUpdated || rc.handleNumericReading(reading, lastReading, ae)
			case common.ValueTypeObject:
				hasBeenUpdated = hasBeenUpdated || rc.handleObjectReading(reading, lastReading)
			default:
				hasBeenUpdated = hasBeenUpdated || rc.handleDefaultReading(reading, lastReading)
			}
		} else {
			rc.renewLastReadings(readings)
			return true
		}
	}

	return hasBeenUpdated
}

func (rc *readingsCache) handleBinaryReading(reading dtos.BaseReading, lastReading interface{}) (cacheUpdated bool) {
	checksum := xxhash.Checksum64(reading.BinaryValue)
	if lastReading != checksum {
		rc.lastReadings[reading.ResourceName] = checksum
		return true
	}
	return false
}

func (rc *readingsCache) handleNumericReading(reading dtos.BaseReading, lastReading interface{}, ae autoCommand) (cacheUpdated bool) {
	t := cast.ToFloat64(lastReading) - cast.ToFloat64(reading.Value)
	if math.Abs(t) > ae.onChangeThreshold {
		rc.lastReadings[reading.ResourceName] = reading.Value
		return true
	}
	return false
}

func (rc *readingsCache) handleObjectReading(reading dtos.BaseReading, lastReading interface{}) (cacheUpdated bool) {
	jsonObjectValue, err := json.Marshal(reading.ObjectValue)
	if err != nil {
		return true
	}
	checksum := xxhash.Checksum64(jsonObjectValue)
	if lastReading != checksum {
		rc.lastReadings[reading.ResourceName] = checksum
		return true
	}
	return false
}

func (rc *readingsCache) handleDefaultReading(reading dtos.BaseReading, lastReading interface{}) (cacheUpdated bool) {
	if lastReading != reading.Value {
		rc.lastReadings[reading.ResourceName] = reading.Value
		return true
	}
	return false
}

func (rc *readingsCache) renewLastReadings(readings []dtos.BaseReading) {
	rc.lastReadings = make(map[string]interface{}, len(readings))
	for _, r := range readings {
		switch r.ValueType {
		case common.ValueTypeBinary:
			rc.lastReadings[r.ResourceName] = xxhash.Checksum64(r.BinaryValue)
		case common.ValueTypeObject:
			jsonObjectValue, err := json.Marshal(r.ObjectValue)
			if err != nil {
				rc.lastReadings[r.ResourceName] = nil
			} else {
				rc.lastReadings[r.ResourceName] = xxhash.Checksum64(jsonObjectValue)
			}
		default:
			rc.lastReadings[r.ResourceName] = r.Value
		}
	}
}
