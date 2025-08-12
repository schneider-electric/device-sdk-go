// -*- Mode: Go; indent-tabs-mode: t -*-
//
// Copyright (C) 2025 Schneider Electric
//
// SPDX-License-Identifier: Apache-2.0

// This file provides a class used exclusively in unit tests to simulate the
// passage of time. It allows tests to control and advance time, enabling
// deterministic testing of time-dependent logic.

package autoevent

import (
	"sort"
	"sync"
	"time"
)

type pendingDeadline struct {
	deadline time.Time
	ch       chan time.Time
}

type FakeClock struct {
	mu               sync.Mutex
	now              time.Time
	pendingDeadlines []pendingDeadline
}

// NewFakeClock creates a new FakeClock instance with the specified initial time.
func NewFakeClock(now time.Time) *FakeClock {
	return &FakeClock{
		now:              now,
		pendingDeadlines: make([]pendingDeadline, 0),
	}
}

// AdvanceTime advances the simulated time by the specified duration.
func (c *FakeClock) AdvanceTime(dt time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.setTime(c.now.Add(dt))
}

// SetTime sets the simulated time to the specified value.
func (c *FakeClock) SetTime(newNow time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.setTime(newNow)
}

func (c *FakeClock) setTime(newNow time.Time) {
	var triggeredIndex int = -1
	for index, pending := range c.pendingDeadlines {
		if !newNow.Before(pending.deadline) {
			if c.now.Before(pending.deadline) {
				c.now = pending.deadline
			}

			pending.ch <- pending.deadline
			triggeredIndex = index
		} else {
			break
		}
	}

	if triggeredIndex < len(c.pendingDeadlines) {
		c.pendingDeadlines = c.pendingDeadlines[triggeredIndex+1:]
	}

	c.now = newNow
}

// Now returns the current simulated time.
func (c *FakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

// After simulates time.After using a simulated time; it returns a channel that fires when the simulated time advances past the next pending duration.
func (c *FakeClock) After(d time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)

	c.mu.Lock()
	defer c.mu.Unlock()

	c.pendingDeadlines = append(c.pendingDeadlines, pendingDeadline{
		deadline: c.now.Add(d),
		ch:       ch,
	})

	sort.Slice(c.pendingDeadlines, func(i, j int) bool {
		return c.pendingDeadlines[i].deadline.Before(c.pendingDeadlines[j].deadline)
	})

	c.setTime(c.now)

	return ch
}
