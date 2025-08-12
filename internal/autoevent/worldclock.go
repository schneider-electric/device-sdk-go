// -*- Mode: Go; indent-tabs-mode: t -*-
//
// Copyright (C) 2025 Schneider Electric
//
// SPDX-License-Identifier: Apache-2.0

package autoevent

import (
	"time"
)

type WorldClock struct {
}

func NewWorldClock() *WorldClock {
	return &WorldClock{}
}

func (c *WorldClock) Now() time.Time {
	return time.Now()
}

func (c *WorldClock) After(d time.Duration) <-chan time.Time {
	return time.After(d)
}
