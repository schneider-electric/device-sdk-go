// -*- Mode: Go; indent-tabs-mode: t -*-
//
// Copyright (C) 2024 Schneider Electric
//
// SPDX-License-Identifier: Apache-2.0

package autoevent

import (
	"context"

	"github.com/edgexfoundry/go-mod-bootstrap/v4/di"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/errors"

	"github.com/edgexfoundry/device-sdk-go/v4/internal/application"
	"github.com/edgexfoundry/device-sdk-go/v4/internal/common"
)

type DriverApplication struct{}

func NewDriverApplication() *DriverApplication {
	return &DriverApplication{}
}

func (a *DriverApplication) GetCommands(ctx context.Context, deviceName string, commandNames []string, queryParams string, regexCmd bool, dic *di.Container) ([]common.EventResult, errors.EdgeX) {
	return application.GetCommands(ctx, deviceName, commandNames, queryParams, regexCmd, dic)
}
