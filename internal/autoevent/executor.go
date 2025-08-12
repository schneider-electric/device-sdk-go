// -*- Mode: Go; indent-tabs-mode: t -*-
//
// Copyright (C) 2019-2025 IOTech Ltd
// Copyright (C) 2025 Schneider Electric
//
// SPDX-License-Identifier: Apache-2.0

package autoevent

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	bootstrapContainer "github.com/edgexfoundry/go-mod-bootstrap/v4/bootstrap/container"
	"github.com/edgexfoundry/go-mod-bootstrap/v4/di"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/clients/logger"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/errors"
	coreModels "github.com/edgexfoundry/go-mod-core-contracts/v4/models"
	"github.com/google/uuid"
	"github.com/panjf2000/ants/v2"

	"github.com/edgexfoundry/device-sdk-go/v4/internal/common"
	"github.com/edgexfoundry/device-sdk-go/v4/internal/config"
)

// ExecutorStatus represents the status of the executor
type ExecutorStatus int

const (
	starting ExecutorStatus = iota
	running
	stopped
)

type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

//go:generate mockery --name Application
type Application interface {
	GetCommands(ctx context.Context, deviceName string, commandNames []string, queryParams string, regexCmd bool, dic *di.Container) ([]common.EventResult, errors.EdgeX)
}

//go:generate mockery --name EventSender
type EventSender interface {
	SendEvent(event *dtos.Event, correlationId string, dic *di.Container)
}

type Executor struct {
	deviceName    string
	auto          []autoCommand
	readingsCache commandsReadingsCache
	updated       chan struct{}
	muStatus      sync.Mutex
	status        ExecutorStatus
	application   Application
	sender        EventSender
	clock         Clock
	mutex         sync.Mutex
	pool          *ants.Pool
	config        *config.ConfigurationStruct
}

// NewExecutor creates a new instance of Executor for a given device
func NewExecutor(deviceName string, application Application, sender EventSender, clock Clock, config *config.ConfigurationStruct, pool *ants.Pool) *Executor {

	return &Executor{
		deviceName:    deviceName,
		auto:          make([]autoCommand, 0),
		readingsCache: newCommandsReadingsCache(),
		updated:       make(chan struct{}, 1),
		application:   application,
		clock:         clock,
		sender:        sender,
		status:        starting,
		pool:          pool,
		config:        config,
	}
}

// Clear resets the executor's state and update the Running loop
func (e *Executor) Clear() {
	e.mutex.Lock()
	defer e.mutex.Unlock()
	e.auto = make([]autoCommand, 0)
	e.WakeUp()
}

func computeNextDeadline(now time.Time, startTime time.Time, duration time.Duration) time.Time {
	if startTime.After(now) {
		return startTime
	}
	// Calculate the number of intervals needed to advance startTime to a future time
	intervals := math.Ceil(float64(now.Sub(startTime)) / float64(duration))
	return startTime.Add(time.Duration(intervals) * duration)
}

// Enqueue adds a new auto event to the executor
func (e *Executor) Enqueue(now time.Time, startTime time.Time, ae coreModels.AutoEvent) error {
	// check Frequency
	duration, err := time.ParseDuration(ae.Interval)
	if err != nil {
		return errors.NewCommonEdgeX(errors.KindServerError, fmt.Sprintf("failed to parse AutoEvent %s duration", ae.SourceName), err)
	}

	e.mutex.Lock()
	defer e.mutex.Unlock()

	nextDeadline := computeNextDeadline(now, startTime, duration)

	e.auto = append(e.auto, autoCommand{
		sourceName:        ae.SourceName,
		duration:          duration,
		deadline:          nextDeadline,
		onChange:          ae.OnChange,
		onChangeThreshold: ae.OnChangeThreshold,
	})

	sort.Slice(e.auto, func(i, j int) bool {
		return e.auto[i].deadline.Before(e.auto[j].deadline)
	})

	return nil
}

// WakeUp force the executor to wake up and process events if some are pending
func (e *Executor) WakeUp() {
	e.updated <- struct{}{}
}

func readResource(e *Executor, sourceNames []string, dic *di.Container) ([]common.EventResult, errors.EdgeX) {
	return e.application.GetCommands(context.Background(), e.deviceName, sourceNames, "", true, dic)
}

func logSkippedDeadlines(skippedDeadlines map[string]int, lc logger.LoggingClient) {
	if len(skippedDeadlines) != 0 {

		logBuilder := strings.Builder{}
		logBuilder.WriteString("AutoEvent - steps have been skipped for: {")
		first := true
		for sourceName, skippedDeadline := range skippedDeadlines {
			if !first {
				logBuilder.WriteString(", ")
			} else {
				first = false
			}
			logBuilder.WriteString(fmt.Sprintf("%s: %d", sourceName, skippedDeadline))
		}
		logBuilder.WriteString("}")
		lc.Warn(logBuilder.String())
	}
}

func (e *Executor) sendEvent(event *dtos.Event, sourceNames []string, sourceAutoEvents map[string]autoCommand, dic *di.Container, lc logger.LoggingClient) {
	if event != nil {

		// Send event if readings are different from the previous one
		sae := sourceAutoEvents[event.SourceName]
		if sae.onChange && e.config.Device.AutoEvents.SendChangedReadingsOnly && !e.readingsCache.UpdateReadingsFromSource(event.SourceName, event.Readings, sae) {
			lc.Debugf("AutoEvent - readings are the same as previous one")
		} else {
			correlationId := uuid.NewString()
			e.sender.SendEvent(event, correlationId, dic)
			lc.Tracef("AutoEvent - Sent new Event/Reading for '%s' source with Correlation Id '%s'", event.SourceName, correlationId)
		}
	} else {
		lc.Debugf("AutoEvent - no event generated when reading resource %v", sourceNames)
	}
}

func updateSourceAutoEvents(sourceAutoEvents *map[string]autoCommand, sourceNames *[]string, auto autoCommand) {
	if sourceAuto, ok := (*sourceAutoEvents)[auto.sourceName]; !ok {
		*sourceNames = append(*sourceNames, auto.sourceName)
		(*sourceAutoEvents)[auto.sourceName] = auto
	} else {
		sourceAuto.onChange = (sourceAuto.onChange && auto.onChange)
		(*sourceAutoEvents)[auto.sourceName] = sourceAuto
	}
}

func (e *Executor) setStatus(status ExecutorStatus) {
	e.muStatus.Lock()
	defer e.muStatus.Unlock()
	e.status = status
}

// Run the main loop of the executor
func (e *Executor) Run(ctx context.Context, wg *sync.WaitGroup, buffer chan bool, dic *di.Container) {
	lc := bootstrapContainer.LoggingClientFrom(dic.Get)

	e.setStatus(running)

	defer func() {
		e.setStatus(stopped)
	}()

	for {
		if e.Stopped() {
			lc.Debugf("Stop autoevent executor for %s", e.deviceName)
			return
		}

		// This is really far from now: year 146'138'514'283
		// without the shift, there is an overflow somewhere when writing nextDeadline.Sub(now)
		nextDeadline := time.Unix(math.MaxInt64>>1, 0)
		e.mutex.Lock()
		if len(e.auto) > 0 {
			nextDeadline = e.auto[0].deadline
		}
		e.mutex.Unlock()
		now := e.clock.Now()

		lc.Debugf("AutoEvent - next deadline: %v ; wait for %v", nextDeadline, nextDeadline.Sub(now))
		select {
		case <-ctx.Done():
			lc.Debugf("Cancel autoevent executor for %s", e.deviceName)
			return
		case <-e.updated:
			lc.Debugf("Update autoevent configuration for %s", e.deviceName)
			continue
		case <-e.clock.After(nextDeadline.Sub(now)):

			if e.Stopped() {
				lc.Debugf("Stop autoevent executor for %s", e.deviceName)
				return
			}

			nowWakeup := e.clock.Now()

			e.mutex.Lock()
			sourceAutoEvents := make(map[string]autoCommand, len(e.auto))
			sourceNames := make([]string, 0, len(e.auto))

			skippedDeadlines := map[string]int{}

			// Get all source names that have a dead line before current time
			for index, auto := range e.auto {
				if !nowWakeup.Before(auto.deadline) {
					updateSourceAutoEvents(&sourceAutoEvents, &sourceNames, auto)

					nextDeadline := auto.deadline

					skippedDeadline := -1
					for !nowWakeup.Before(nextDeadline) {
						nextDeadline = nextDeadline.Add(auto.duration)
						skippedDeadline += 1
					}

					if skippedDeadline > 0 {
						skippedDeadlines[auto.sourceName] = skippedDeadline
					}

					// Update dead line for next step
					e.auto[index].deadline = nextDeadline

				} else {
					break
				}
			}
			logSkippedDeadlines(skippedDeadlines, lc)

			// Sort the list of pending dead lines
			sort.Slice(e.auto, func(i, j int) bool {
				return e.auto[i].deadline.Before(e.auto[j].deadline)
			})

			e.mutex.Unlock()

			// If there is no source name to read, continue to the next loop
			if len(sourceNames) == 0 {
				continue
			}

			lc.Debugf("AutoEvent - reading %v", sourceNames)
			events, err := readResource(e, sourceNames, dic)

			if err != nil {
				lc.Errorf("AutoEvent - error occurs when reading sources %+v: %v", sourceNames, err)
				continue
			}

			if events != nil {
				// After the auto event executes a read command, it will create a goroutine to send out events.
				// When the concurrent auto event amount becomes large, core-data might be hard to handle so many HTTP requests at the same time.
				// The device service will get some network errors like EOF or Connection reset by peer.
				// By adding a buffer here, the user can use the Service.AsyncBufferSize configuration to control the goroutine for sending events.
				if err := e.pool.Submit(func() {
					buffer <- true
					for i := range events {

						event, err := events[i].Event, events[i].Error
						if err != nil {
							lc.Errorf("AutoEvent - error occurs when reading source %s: %v", sourceNames[i], err)
							continue
						}

						e.sendEvent(event, sourceNames, sourceAutoEvents, dic, lc)
					}
					<-buffer
				}); err != nil {
					lc.Errorf("AutoEvent - error occurs when send new event/reading for %s source: %v", sourceNames, err)
				}
			}
		}
	}
}

type autoCommand struct {
	sourceName        string
	onChange          bool
	onChangeThreshold float64
	duration          time.Duration
	deadline          time.Time
}

// Stopped returns true if the executor is stopped
func (e *Executor) Stopped() bool {
	e.muStatus.Lock()
	defer e.muStatus.Unlock()

	return e.status == stopped
}

// Stop marks this Executor stopped
func (e *Executor) Stop() {
	e.muStatus.Lock()
	defer e.muStatus.Unlock()
	e.status = stopped
	e.WakeUp()
}
