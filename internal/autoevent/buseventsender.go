// -*- Mode: Go; indent-tabs-mode: t -*-
//
// Copyright (C) 2025 Schneider Electric
//
// SPDX-License-Identifier: Apache-2.0

package autoevent

import (
	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos"

	sdkCommon "github.com/edgexfoundry/device-sdk-go/v4/internal/common"
	"github.com/edgexfoundry/go-mod-bootstrap/v4/di"
)

type BusEventSender struct {
}

func NewBusEventSender() *BusEventSender {
	return &BusEventSender{}
}

func (s *BusEventSender) SendEvent(event *dtos.Event, correlationId string, dic *di.Container) {
	sdkCommon.SendEvent(event, correlationId, dic)
}
