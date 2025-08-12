// -*- Mode: Go; indent-tabs-mode: t -*-
//
// Copyright (C) 2025 Schneider Electric
//
// SPDX-License-Identifier: Apache-2.0

package common

import (
	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/errors"
)

type EventResult struct {
	Event *dtos.Event
	Error errors.EdgeX
}

func NewEventError(err errors.EdgeX) EventResult {
	return EventResult{
		Event: nil,
		Error: err,
	}
}

func NewEventResult(event *dtos.Event) EventResult {
	return EventResult{
		Event: event,
		Error: nil,
	}
}
