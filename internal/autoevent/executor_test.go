// -*- Mode: Go; indent-tabs-mode: t -*-
//
// Copyright (C) 2019-2021 IOTech Ltd
// Copyright (C) 2025 Schneider Electric
//
// SPDX-License-Identifier: Apache-2.0

package autoevent

import (
	"context"
	"fmt"
	"reflect"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/panjf2000/ants/v2"
	"github.com/stretchr/testify/mock"
	"github.com/test-go/testify/require"

	"github.com/edgexfoundry/go-mod-bootstrap/v4/bootstrap/container"
	"github.com/edgexfoundry/go-mod-bootstrap/v4/di"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/clients/logger"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos"

	mocks "github.com/edgexfoundry/device-sdk-go/v4/internal/autoevent/mocks"
	"github.com/edgexfoundry/device-sdk-go/v4/internal/common"
	"github.com/edgexfoundry/device-sdk-go/v4/internal/config"
	coreModels "github.com/edgexfoundry/go-mod-core-contracts/v4/models"
)

func yield() {
	time.Sleep(25 * time.Millisecond)
}

var defaultConfig *config.ConfigurationStruct = &config.ConfigurationStruct{
	Device: config.DeviceInfo{
		AutoEvents: config.AutoEventInfo{
			SendChangedReadingsOnly: true,
		},
	},
}

func TestNewExecutorWithoutAutoEvent(t *testing.T) {
	lc := logger.NewMockClient()

	mockApplication := mocks.NewApplication(t)
	mockSender := mocks.NewEventSender(t)
	startTime, _ := time.Parse(time.RFC3339, "2006-01-02T15:04:05Z")

	clock := NewFakeClock(startTime)

	pool, err := ants.NewPool(runtime.GOMAXPROCS(0), ants.WithNonblocking(true))
	require.NoError(t, err)
	exec := NewExecutor("a device", mockApplication, mockSender, clock, defaultConfig, pool)

	buffer := make(chan bool, 1)
	dic := di.NewContainer(
		di.ServiceConstructorMap{
			container.LoggingClientInterfaceName: func(get di.Get) interface{} {
				return lc
			},
		},
	)
	ctx, cancelCtx := context.WithCancel(context.Background())
	go exec.Run(ctx, nil, buffer, dic)
	yield()

	endTime, _ := time.Parse(time.RFC3339, "3006-01-02T15:04:05Z")
	clock.SetTime(endTime)
	yield()
	cancelCtx()
	yield()
	if !exec.Stopped() {
		t.Error("Executor should be stopped")
	}
}

// resource "one", "two", "three" have a polling rate of 1s
// executor should read each resource in one command
//                t0        t1        t2        t3        t4        t5
// one            +---------+---------+---------+---------+---------+
// two            +---------+---------+---------+---------+---------+
// three          +---------+---------+---------+---------+---------+
// for            +---------+---------+---------+---------+---------+
// five           +---------+---------+---------+---------+---------+
// six            +---------+---------+---------+---------+---------+
// seven          +---------+---------+---------+---------+---------+
// eight          +---------+---------+---------+---------+---------+
// nine           +---------+---------+---------+---------+---------+
// ten            +---------+---------+---------+---------+---------+
// expected reads x         x         x         x         x         x
//   of all       |         |         |         |         |         |
//   resources    v         v         v         v         v         v

// Advance time to 15s

// Then clear the executor and configure the auto events with only three source names with a polling rate of 10s
//    each read should be aligned with 10s since the start
//                t15       t16       t17       t18       t19       t20
// one            --------------------------------------------------+
// two            --------------------------------------------------+
// three          --------------------------------------------------+
// for            --------------------------------------------------+
// five           --------------------------------------------------+
// six            --------------------------------------------------+
// seven          --------------------------------------------------+
// eight          --------------------------------------------------+
// nine           --------------------------------------------------+
// ten            --------------------------------------------------+
// expected reads                                                   x
//   of all                                                         |
//   resources                                                      v

func TestNewExecutorOnePollingRate(t *testing.T) {
	lc := logger.NewMockClient()

	mockApplication := mocks.NewApplication(t)
	mockSender := mocks.NewEventSender(t)
	startTime, _ := time.Parse(time.RFC3339, "2006-01-02T15:04:05Z")
	clock := NewFakeClock(startTime)

	pool, err := ants.NewPool(runtime.GOMAXPROCS(0), ants.WithNonblocking(true))
	require.NoError(t, err)
	exec := NewExecutor("a device", mockApplication, mockSender, clock, defaultConfig, pool)

	buffer := make(chan bool, 1)
	dic := di.NewContainer(
		di.ServiceConstructorMap{
			container.LoggingClientInterfaceName: func(get di.Get) interface{} {
				return lc
			},
		},
	)

	// Configure auto events with ten source names
	for i := range 10 {
		autoevent := coreModels.AutoEvent{
			Interval:          "1s",
			SourceName:        fmt.Sprintf("%d", i+1),
			OnChange:          false,
			OnChangeThreshold: 1,
		}
		exec.Enqueue(startTime, startTime, autoevent)
	}

	ctx, cancelCtx := context.WithCancel(context.Background())

	// Get command will be called only once at start time
	mockApplication.On("GetCommands",
		mock.Anything,
		"a device",
		[]string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"},
		mock.Anything,
		mock.Anything,
		mock.Anything,
	).
		Return(nil, nil).
		Times(1)

	go exec.Run(ctx, nil, buffer, dic)
	yield()

	// Execute 5 times to ensure that all the ten commands are executed
	for i := 0; i < 5; i++ {
		clock.AdvanceTime(999 * time.Millisecond)
		if !mockApplication.AssertExpectations(t) {
			t.Fatal("No command should have been executed")
		}

		mockApplication.On("GetCommands",
			mock.Anything,
			"a device",
			[]string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"},
			mock.Anything,
			mock.Anything,
			mock.Anything,
		).
			Return(nil, nil).
			Times(1)

		clock.AdvanceTime(1 * time.Millisecond)

		yield()
		if !mockApplication.AssertExpectations(t) {
			t.Fatal("Only one command should have been executed containing all ten source names")
		}
	}

	// Clear the pending auto events, no command should be executed
	exec.Clear()
	yield()

	clock.AdvanceTime(10 * time.Second) // current date is 15s after the start time
	yield()
	if !mockApplication.AssertExpectations(t) {
		t.Fatal("Only one command should have been executed containing all ten source names")
	}

	now := clock.Now()
	// Configure the auto events again with only three source names
	for i := range 3 {
		autoevent := coreModels.AutoEvent{
			Interval:          "10s",
			SourceName:        fmt.Sprintf("%d", i+1),
			OnChange:          false,
			OnChangeThreshold: 1,
		}
		exec.Enqueue(now, startTime, autoevent)
	}

	exec.WakeUp()
	yield()

	// current time is 19s999ms after the start time
	clock.AdvanceTime(4999 * time.Millisecond)
	yield()
	if !mockApplication.AssertExpectations(t) {
		t.Fatal("No command should have been executed between 15s and 19s999ms after the start time")
	}

	// current time is 20s after the start time
	mockApplication.On("GetCommands",
		mock.Anything,
		"a device",
		[]string{"1", "2", "3"},
		mock.Anything,
		mock.Anything,
		mock.Anything,
	).
		Return(nil, nil).
		Times(1)

	clock.AdvanceTime(1 * time.Millisecond)
	yield()

	if !mockApplication.AssertExpectations(t) {
		t.Fatal("A command should have been executed at 20s after the start time")
	}

	// Execute 5 times to ensure that all the ten commands are executed
	for i := 0; i < 10; i++ {
		clock.AdvanceTime(9999 * time.Millisecond)
		if !mockApplication.AssertExpectations(t) {
			t.Fatal("No command should have been executed")
		}
		mockApplication.On("GetCommands",
			mock.Anything,
			"a device",
			[]string{"1", "2", "3"},
			mock.Anything,
			mock.Anything,
			mock.Anything,
		).
			Return(nil, nil).
			Times(1)

		clock.AdvanceTime(1 * time.Millisecond)
		yield()
		if !mockApplication.AssertExpectations(t) {
			t.Fatal("Only one command should have been executed containing all three source names")
		}
	}

	cancelCtx()
	yield()
	if !exec.Stopped() {
		t.Error("Executor should be stopped")
	}
}

type expected struct {
	timestamp         time.Time
	sourceNames       []string
	events            []*dtos.Event
	expectedSendEvent map[string]map[string]struct{}
}

type Scenario struct {
	t           *testing.T
	application *mocks.Application
	sender      *mocks.EventSender
	clock       *FakeClock
	expected    []expected
}

func NewScenario(t *testing.T, application *mocks.Application, clock *FakeClock) *Scenario {
	return &Scenario{
		t:           t,
		application: application,
		clock:       clock,
		expected:    make([]expected, 0),
	}
}

func NewScenarioWithSender(t *testing.T, sender *mocks.EventSender, application *mocks.Application, clock *FakeClock) *Scenario {
	return &Scenario{
		t:           t,
		application: application,
		sender:      sender,
		clock:       clock,
		expected:    make([]expected, 0),
	}
}
func (s *Scenario) Expect(fmtDelay string, sourceNames []string) *Scenario {
	delay, _ := time.ParseDuration(fmtDelay)
	s.expected = append(s.expected, expected{
		timestamp:   s.clock.Now().Add(delay),
		sourceNames: sourceNames,
	})
	return s
}

func (s *Scenario) ExpectRead(fmtDelay string, sourceNames []string, events []*dtos.Event, expectedSendEvent map[string]map[string]struct{}) *Scenario {
	delay, _ := time.ParseDuration(fmtDelay)
	s.expected = append(s.expected, expected{
		timestamp:         s.clock.Now().Add(delay),
		sourceNames:       sourceNames,
		events:            events,
		expectedSendEvent: expectedSendEvent,
	})
	return s
}

func (s *Scenario) Execute() error {
	mutexTestData := sync.Mutex{}

	countCall := 0
	if s.sender != nil {
		s.sender.On("SendEvent", mock.Anything, mock.Anything, mock.Anything).
			Run(func(args mock.Arguments) {
				mutexTestData.Lock()
				testDataExpected, ok := s.sender.TestData()["expectedSendEvents"].([]map[string]map[string]struct{})
				mutexTestData.Unlock()
				if !ok {
					s.t.Fatalf("No expected send event")
				}

				if countCall >= len(testDataExpected) {
					s.t.Fatalf("Unexpected number of send events")
				}

				expectedSendEvent := testDataExpected[countCall]
				countCall += 1
				event := args.Get(0).(*dtos.Event)
				if expectedEvent, ok := expectedSendEvent[event.SourceName]; !ok {
					s.t.Fatalf("Unexpected event source %s", event.SourceName)
				} else {
					if len(expectedEvent) != len(event.Readings) {
						s.t.Fatalf("Unexpected number of readings for source %s", event.SourceName)
					}

					for _, reading := range event.Readings {
						if _, ok := expectedEvent[reading.ResourceName]; !ok {
							s.t.Fatalf("Unexpected resource %s for source %s", reading.ResourceName, event.SourceName)
						}
					}
				}
			})
	}

	for index, e := range s.expected {
		events := make([]common.EventResult, 0, len(e.events))
		for _, event := range e.events {
			events = append(events, common.EventResult{Event: event, Error: nil})
		}

		s.application.On("GetCommands",
			mock.Anything,
			mock.Anything,
			e.sourceNames,
			mock.Anything,
			mock.Anything,
			mock.Anything,
		).
			Return(events, nil).
			Times(1)

		if e.expectedSendEvent != nil {
			mutexTestData.Lock()
			testDataExpected, ok := s.sender.TestData()["expectedSendEvents"].([]map[string]map[string]struct{})
			mutexTestData.Unlock()
			if !ok {
				testDataExpected = make([]map[string]map[string]struct{}, 0)
			}

			for i := 0; i < len(e.expectedSendEvent); i++ {
				testDataExpected = append(testDataExpected, e.expectedSendEvent)
			}
			mutexTestData.Lock()
			s.sender.TestData()["expectedSendEvents"] = testDataExpected
			mutexTestData.Unlock()
		}
		s.clock.SetTime(e.timestamp)
		yield()
		if !s.application.AssertExpectations(s.t) {
			return fmt.Errorf("Command not executed at %s [%d]: ", e.timestamp, index)
		}
	}
	return nil
}

// Test that the executor is able to read the resources at the right time with different polling rates
//
//	t0        t1        t2        t3        t4        t5        t6        t7        t8        t9        t10       t11       t12
//
// one            +---------+---------+---------+---------+---------+---------+---------+---------+---------+---------+---------+---------+
// two            +-------------------+-------------------+-------------------+-------------------+-------------------+-------------------+
// three          +-----------------------------+-----------------------------+-----------------------------+-----------------------------+
// five           +-------------------------------------------------+-------------------------------------------------+--------------------
// seven          +---------------------------------------------------------------------+--------------------------------------------------
// eleven         +-------------------------------------------------------------------------------------------------------------+----------
// thirteen       +------------------------------------------------------------------------------------------------------------------------
// seventeen      +------------------------------------------------------------------------------------------------------------------------
// nineteen       +------------------------------------------------------------------------------------------------------------------------
// twenty-three   +------------------------------------------------------------------------------------------------------------------------
// expected reads x         x         x         x         x         x         x         x         x         x         x         x         x
//
//	  |         |         |         |         |         |         |         |         |         |         |         |         |
//	  v         v         v         v         v         v         v         v         v         v         v         v         v
//	 one       one       one       one       one       one       one       one       one       one       one       one       one
//	 two                 two      three      two       five      two      seven      two      three      two      eleve      two
//	three                                                       three                                    five               three
//	 five
//	seven
//	eleven
//	thirteen
//	seventeen
//	nineteen
//	twenty-three
func TestNewExecutorMultiplePollingRate(t *testing.T) {
	lc := logger.NewMockClient()

	mockApplication := mocks.NewApplication(t)
	mockSender := mocks.NewEventSender(t)
	startTime, _ := time.Parse(time.RFC3339, "2006-01-02T15:04:05Z")
	clock := NewFakeClock(startTime)

	pool, err := ants.NewPool(runtime.GOMAXPROCS(0), ants.WithNonblocking(true))
	require.NoError(t, err)
	exec := NewExecutor("a device", mockApplication, mockSender, clock, defaultConfig, pool)

	buffer := make(chan bool, 1)
	dic := di.NewContainer(
		di.ServiceConstructorMap{
			container.LoggingClientInterfaceName: func(get di.Get) interface{} {
				return lc
			},
		},
	)

	// Configure auto events with ten source names

	intervals := []string{"1", "2", "3", "5", "7", "11", "13", "17", "19", "23"}
	for _, num := range intervals {
		autoevent := coreModels.AutoEvent{
			Interval:          fmt.Sprintf("%ss", num),
			SourceName:        num,
			OnChange:          false,
			OnChangeThreshold: 1,
		}
		exec.Enqueue(startTime, startTime, autoevent)
	}

	// All the auto even should be called at start time
	mockApplication.On("GetCommands",
		mock.Anything,
		mock.Anything,
		intervals,
		mock.Anything,
		mock.Anything,
		mock.Anything,
	).
		Return(nil, nil).
		Times(1)

	ctx, cancelCtx := context.WithCancel(context.Background())
	go exec.Run(ctx, nil, buffer, dic)
	yield()

	err = NewScenario(t, mockApplication, clock).
		Expect("1s", []string{"1"}).
		Expect("2s", []string{"1", "2"}).
		Expect("3s", []string{"1", "3"}).
		Expect("4s", []string{"1", "2"}).
		Expect("5s", []string{"1", "5"}).
		Expect("6s", []string{"1", "2", "3"}).
		Expect("7s", []string{"1", "7"}).
		Expect("8s", []string{"1", "2"}).
		Expect("9s", []string{"1", "3"}).
		Expect("10s", []string{"1", "2", "5"}).
		Expect("11s", []string{"1", "11"}).
		Expect("12s", []string{"1", "2", "3"}).
		Expect("13s", []string{"1", "13"}).
		Expect("14s", []string{"1", "2", "7"}).
		Expect("15s", []string{"1", "3", "5"}).
		Expect("16s", []string{"1", "2"}).
		Expect("17s", []string{"1", "17"}).
		Expect("18s", []string{"1", "2", "3"}).
		Expect("19s", []string{"1", "19"}).
		Expect("20s", []string{"1", "2", "5"}).
		Expect("21s", []string{"1", "3", "7"}).
		Expect("22s", []string{"1", "2", "11"}).
		Expect("23s", []string{"1", "23"}).
		Execute()

	if err != nil {
		t.Fatal(err)
	}

	cancelCtx()
	yield()
	if !exec.Stopped() {
		t.Error("Executor should be stopped")
	}
}

// Test that executor is ble to skip deadlines when the read are late, do not try to read missed deadlines
//
//	t0        t1        t2        t3        t4        t5        t6        t7        t8        t9        t10       t11       t12
//
// one            +---------+---------+---------+---------+---------+---------+---------+---------+---------+---------+---------+---------+
//
//	\_________________________________________skip 10 seconds__________________________________________/
//
// expected reads |                                                                                                   |         |
//
//	 v                                                                                                   v         v
//	one                                                                                                 one       one
func TestNewExecutorSkipDeadline(t *testing.T) {
	lc := logger.NewMockClient()

	mockApplication := mocks.NewApplication(t)
	mockSender := mocks.NewEventSender(t)
	startTime, _ := time.Parse(time.RFC3339, "2006-01-02T15:04:05Z")
	clock := NewFakeClock(startTime)

	pool, err := ants.NewPool(runtime.GOMAXPROCS(0), ants.WithNonblocking(true))
	require.NoError(t, err)
	exec := NewExecutor("a device", mockApplication, mockSender, clock, defaultConfig, pool)

	buffer := make(chan bool, 1)
	dic := di.NewContainer(
		di.ServiceConstructorMap{
			container.LoggingClientInterfaceName: func(get di.Get) interface{} {
				return lc
			},
		},
	)

	// Configure auto events with one source name
	autoevent1 := coreModels.AutoEvent{
		Interval:          "1s",
		SourceName:        "one",
		OnChange:          false,
		OnChangeThreshold: 1,
	}
	exec.Enqueue(startTime, startTime, autoevent1)

	// All the auto even should be called at start time
	mockApplication.On("GetCommands",
		mock.Anything,
		mock.Anything,
		[]string{"one"},
		mock.Anything,
		mock.Anything,
		mock.Anything,
	).
		Return(nil, nil).
		Times(1)

	ctx, cancelCtx := context.WithCancel(context.Background())
	go exec.Run(ctx, nil, buffer, dic)
	yield()

	// Advance time to 10s, the executor should skip multiple deadlines
	err = NewScenario(t, mockApplication, clock).
		Expect("10s", []string{"one"}).
		Expect("11s", []string{"one"}).
		Execute()

	if err != nil {
		t.Fatal(err)
	}

	cancelCtx()
	yield()
	if !exec.Stopped() {
		t.Error("Executor should be stopped")
	}
}

// resource "one" has a polling rate of 1s, read takes 2.1s to complete
// The executor should skip the late deadline and execute the command as soon as possible
//
//	t0        t1        t2        t3        t4        t5        t6        t7
//
// time           +---------+---------+---------+---------+---------+---------+---------+
// expected reads x         x         x         x         x         x         x         x
//
//	\________2.1s________/\________2.1s________/\________2.1s________/
//	|                    |                     |                      |
//	v                    v                     v                      v
//	0                    2.1                   4.2                    6.3...
func TestNewExecutorReadTakeMoreTimeThanPollingRate(t *testing.T) {
	lc := logger.NewMockClient()

	mockApplication := mocks.NewApplication(t)
	mockSender := mocks.NewEventSender(t)
	startTime, _ := time.Parse(time.RFC3339, "2006-01-02T15:04:05Z")
	clock := NewFakeClock(startTime)

	pool, err := ants.NewPool(runtime.GOMAXPROCS(0), ants.WithNonblocking(true))
	require.NoError(t, err)
	exec := NewExecutor("a device", mockApplication, mockSender, clock, defaultConfig, pool)

	buffer := make(chan bool, 1)
	dic := di.NewContainer(
		di.ServiceConstructorMap{
			container.LoggingClientInterfaceName: func(get di.Get) interface{} {
				return lc
			},
		},
	)

	// Configure auto events with one source name
	autoevent1 := coreModels.AutoEvent{
		Interval:          "1s",
		SourceName:        "one",
		OnChange:          false,
		OnChangeThreshold: 1,
	}
	exec.Enqueue(startTime, startTime, autoevent1)

	// Store all the read times to check if the executor is skipping deadlines
	readTimes := make([]time.Duration, 0)

	mockApplication.On("GetCommands",
		mock.Anything,
		mock.Anything,
		[]string{"one"},
		mock.Anything,
		mock.Anything,
		mock.Anything,
	).
		Run(func(mock.Arguments) {
			readTimes = append(readTimes, clock.Now().Sub(startTime))
			clock.AdvanceTime(2100 * time.Millisecond)
			if len(readTimes) == 5 {
				exec.Stop()
			}
		}).
		Return(nil, nil)

	exec.Run(context.Background(), nil, buffer, dic)

	expectedReadTimes := []time.Duration{
		0,
		2100 * time.Millisecond,
		4200 * time.Millisecond,
		6300 * time.Millisecond,
		8400 * time.Millisecond,
	}

	if !reflect.DeepEqual(readTimes, expectedReadTimes) {
		t.Fatalf("Read didn't occured at right times. got %v, expected %v", readTimes, expectedReadTimes)
	}

	if !exec.Stopped() {
		t.Error("Executor should be stopped")
	}
}

// resource "one" has a polling rate of 1s, read takes 3.1s to complete
// The executor should skip the late deadline and execute the command as soon as possible
//
//	t0        t1        t2        t3        t4        t5        t6        t7
//
// time           +---------+---------+---------+---------+---------+---------+---------+
// expected reads x         x         x         x         x         x         x         x
//
//	\_____________3.1s_____________/\_____________3.1s_____________/
//	|                              |                               |
//	v                              v                               v
//	0                              3.1                             6.2...
func TestNewExecutorReadTakeWayMoreTimeThanPollingRate(t *testing.T) {
	lc := logger.NewMockClient()

	mockApplication := mocks.NewApplication(t)
	mockSender := mocks.NewEventSender(t)
	startTime, _ := time.Parse(time.RFC3339, "2006-01-02T15:04:05Z")
	clock := NewFakeClock(startTime)

	pool, err := ants.NewPool(runtime.GOMAXPROCS(0), ants.WithNonblocking(true))
	require.NoError(t, err)
	exec := NewExecutor("a device", mockApplication, mockSender, clock, defaultConfig, pool)

	buffer := make(chan bool, 1)
	dic := di.NewContainer(
		di.ServiceConstructorMap{
			container.LoggingClientInterfaceName: func(get di.Get) interface{} {
				return lc
			},
		},
	)

	// Configure auto events with one source name
	autoevent1 := coreModels.AutoEvent{
		Interval:          "1s",
		SourceName:        "one",
		OnChange:          false,
		OnChangeThreshold: 1,
	}
	exec.Enqueue(startTime, startTime, autoevent1)

	// Store all the read times to check if the executor is skipping deadlines
	readTimes := make([]time.Duration, 0)

	mockApplication.On("GetCommands",
		mock.Anything,
		mock.Anything,
		[]string{"one"},
		mock.Anything,
		mock.Anything,
		mock.Anything,
	).Run(func(mock.Arguments) {
		readTimes = append(readTimes, clock.Now().Sub(startTime))
		clock.AdvanceTime(3100 * time.Millisecond)
		if len(readTimes) == 4 {
			exec.Stop()
		}
	}).
		Return(nil, nil)

	exec.Run(context.Background(), nil, buffer, dic)

	expectedReadTimes := []time.Duration{
		0,
		3100 * time.Millisecond,
		6200 * time.Millisecond,
		9300 * time.Millisecond,
	}

	if !reflect.DeepEqual(readTimes, expectedReadTimes) {
		t.Fatalf("Read didn't occured at right times. got %v, expected %v", readTimes, expectedReadTimes)
	}

	if !exec.Stopped() {
		t.Error("Executor should be stopped")
	}
}

// Test that when a resource is read, an event is always send when configured when onChange as false
//
//	t0        t1        t2        t3        t4        t5
//
// one            +---------+---------+---------+---------+---------+
// expected reads x         x         x         x         x         x
// send event     |         |         |         |         |         |
//
//	v         v         v         v         v         v
func TestNewExecutorSendEventAlways(t *testing.T) {
	lc := logger.NewMockClient()

	mockApplication := mocks.NewApplication(t)
	mockSender := mocks.NewEventSender(t)
	startTime, _ := time.Parse(time.RFC3339, "2006-01-02T15:04:05Z")
	clock := NewFakeClock(startTime)

	pool, err := ants.NewPool(runtime.GOMAXPROCS(0), ants.WithNonblocking(true))
	require.NoError(t, err)
	exec := NewExecutor("a device", mockApplication, mockSender, clock, defaultConfig, pool)

	buffer := make(chan bool, 1)
	dic := di.NewContainer(
		di.ServiceConstructorMap{
			container.LoggingClientInterfaceName: func(get di.Get) interface{} {
				return lc
			},
		},
	)

	// Configure auto events with ten source names
	autoevent1 := coreModels.AutoEvent{
		Interval:          "1s",
		SourceName:        "one",
		OnChange:          false,
		OnChangeThreshold: 1,
	}
	exec.Enqueue(startTime, startTime, autoevent1)

	// All the auto even should be called at start time
	mockApplication.On("GetCommands",
		mock.Anything,
		mock.Anything,
		[]string{"one"},
		mock.Anything,
		mock.Anything,
		mock.Anything,
	).
		Return(nil, nil).
		Times(1)

	ctx, cancelCtx := context.WithCancel(context.Background())
	go exec.Run(ctx, nil, buffer, dic)
	yield()

	err = NewScenarioWithSender(t, mockSender, mockApplication, clock).
		ExpectRead("1s", []string{"one"},
			[]*dtos.Event{
				{
					DeviceName: "a device",
					SourceName: "one",
					Readings: []dtos.BaseReading{
						{
							DeviceName:   "a device",
							ResourceName: "one",
							SimpleReading: dtos.SimpleReading{
								Value: "1",
							},
						},
					},
				},
			},
			// Expected one Send Event with source name "one" and resource name "one"
			map[string]map[string]struct{}{
				"one": {
					"one": {},
				},
			},
		).
		ExpectRead("2s", []string{"one"},
			[]*dtos.Event{
				{
					DeviceName: "a device",
					SourceName: "one",
					Readings: []dtos.BaseReading{
						{
							DeviceName:   "a device",
							ResourceName: "one",
							SimpleReading: dtos.SimpleReading{
								Value: "1",
							},
						},
					},
				},
			},
			// Expected one Send Event with source name "one" and resource name "one"
			map[string]map[string]struct{}{
				"one": {
					"one": {},
				},
			},
		).
		Execute()

	if err != nil {
		t.Fatal(err)
	}

	cancelCtx()
	yield()
	if !exec.Stopped() {
		t.Error("Executor should be stopped")
	}
}

// Test that when a resource is read, an event is sent only when it changed when onChange is true
//                t0        t1        t2        t3
// one            +---------+---------+---------+
// expected reads x         x         x         x
//   values read  1         1         3         4
// send event     |                   |         |
//                v                   v         v

func TestNewExecutorSendEventOnChange(t *testing.T) {
	lc := logger.NewMockClient()

	mockApplication := mocks.NewApplication(t)
	mockSender := mocks.NewEventSender(t)
	startTime, _ := time.Parse(time.RFC3339, "2006-01-02T15:04:05Z")
	clock := NewFakeClock(startTime)

	pool, err := ants.NewPool(runtime.GOMAXPROCS(0), ants.WithNonblocking(true))
	require.NoError(t, err)
	exec := NewExecutor("a device", mockApplication, mockSender, clock, defaultConfig, pool)

	buffer := make(chan bool, 1)
	dic := di.NewContainer(
		di.ServiceConstructorMap{
			container.LoggingClientInterfaceName: func(get di.Get) interface{} {
				return lc
			},
		},
	)

	// Configure auto events with ten source names
	autoevent1 := coreModels.AutoEvent{
		Interval:          "1s",
		SourceName:        "one",
		OnChange:          true,
		OnChangeThreshold: 1,
	}
	exec.Enqueue(startTime, startTime, autoevent1)

	// All the auto even should be called at start time
	mockApplication.On("GetCommands",
		mock.Anything,
		mock.Anything,
		[]string{"one"},
		mock.Anything,
		mock.Anything,
		mock.Anything,
	).
		Return(nil, nil).
		Times(1)

	ctx, cancelCtx := context.WithCancel(context.Background())
	go exec.Run(ctx, nil, buffer, dic)
	yield()

	// Advance time to 10s, the executor should skip multiple deadlines
	err = NewScenarioWithSender(t, mockSender, mockApplication, clock).
		ExpectRead("1s", []string{"one"},
			[]*dtos.Event{
				{
					DeviceName: "a device",
					SourceName: "one",
					Readings: []dtos.BaseReading{
						{
							DeviceName:   "a device",
							ResourceName: "one",
							SimpleReading: dtos.SimpleReading{
								Value: "1",
							},
						},
					},
				},
			},
			// Expected one Send Event with source name "one" and resource name "one"
			map[string]map[string]struct{}{
				"one": {
					"one": {},
				},
			},
		).
		ExpectRead("2s", []string{"one"},
			[]*dtos.Event{
				{
					DeviceName: "a device",
					SourceName: "one",
					Readings: []dtos.BaseReading{
						{
							DeviceName:   "a device",
							ResourceName: "one",
							SimpleReading: dtos.SimpleReading{
								Value: "1",
							},
						},
					},
				},
			},
			// Expected no Send Event because value didn't changed
			map[string]map[string]struct{}{},
		).
		ExpectRead("3s", []string{"one"},
			[]*dtos.Event{
				{
					DeviceName: "a device",
					SourceName: "one",
					Readings: []dtos.BaseReading{
						{
							DeviceName:   "a device",
							ResourceName: "one",
							SimpleReading: dtos.SimpleReading{
								Value: "3",
							},
						},
					},
				},
			},
			// Expected one Send Event with source name "one" and resource name "one" because value changed
			map[string]map[string]struct{}{
				"one": {
					"one": {},
				},
			},
		).
		ExpectRead("4s", []string{"one"},
			[]*dtos.Event{
				{
					DeviceName: "a device",
					SourceName: "one",
					Readings: []dtos.BaseReading{
						{
							DeviceName:   "a device",
							ResourceName: "one",
							SimpleReading: dtos.SimpleReading{
								Value: "4",
							},
						},
					},
				},
			},
			// Expected one Send Event with source name "one" and resource name "one" because value changed
			map[string]map[string]struct{}{
				"one": {
					"one": {},
				},
			},
		).
		Execute()

	if err != nil {
		t.Fatal(err)
	}

	cancelCtx()
	yield()
	if !exec.Stopped() {
		t.Error("Executor should be stopped")
	}
}

// Test that when a resource is read, an event is sent only when it changed when onChange is true even with different
//     configurations for different auto events on the same resource
//                                  t0        t1        t2        t3
// one (onChange == true)           +---------+---------+---------+
// one (onChange == false)          +-------------------+----------
// expected reads                   x         x         x         x
//   values read                    1         1         1         1
// send event                       |                   |
//                                  v                   v

// in t1 and t3, the auto event is configured as onChange == true, so the event should be not be sent if resource didn't change
// in t0 and t2, the auto events are not consistently configured. We use the onChange == false configure and we send the event
func TestNewExecutorSendEventMixedOnChange(t *testing.T) {
	lc := logger.NewMockClient()

	mockApplication := mocks.NewApplication(t)
	mockSender := mocks.NewEventSender(t)
	startTime, _ := time.Parse(time.RFC3339, "2006-01-02T15:04:05Z")
	clock := NewFakeClock(startTime)

	pool, err := ants.NewPool(runtime.GOMAXPROCS(0), ants.WithNonblocking(true))
	require.NoError(t, err)
	exec := NewExecutor("a device", mockApplication, mockSender, clock, defaultConfig, pool)

	buffer := make(chan bool, 1)
	dic := di.NewContainer(
		di.ServiceConstructorMap{
			container.LoggingClientInterfaceName: func(get di.Get) interface{} {
				return lc
			},
		},
	)

	// Configure auto events with ten source names
	autoevent1 := coreModels.AutoEvent{
		Interval:          "1s",
		SourceName:        "one",
		OnChange:          true,
		OnChangeThreshold: 1,
	}
	autoevent2 := coreModels.AutoEvent{
		Interval:          "2s",
		SourceName:        "one",
		OnChange:          false,
		OnChangeThreshold: 1,
	}
	exec.Enqueue(startTime, startTime, autoevent1)
	exec.Enqueue(startTime, startTime, autoevent2)

	// All the auto even should be called at start time
	mockApplication.On("GetCommands",
		mock.Anything,
		mock.Anything,
		[]string{"one"},
		mock.Anything,
		mock.Anything,
		mock.Anything,
	).
		Return(nil, nil).
		Times(1)

	ctx, cancelCtx := context.WithCancel(context.Background())
	go exec.Run(ctx, nil, buffer, dic)
	yield()

	// Advance time to 10s, the executor should skip multiple deadlines
	err = NewScenarioWithSender(t, mockSender, mockApplication, clock).
		ExpectRead("1s", []string{"one"},
			[]*dtos.Event{
				{
					DeviceName: "a device",
					SourceName: "one",
					Readings: []dtos.BaseReading{
						{
							DeviceName:   "a device",
							ResourceName: "one",
							SimpleReading: dtos.SimpleReading{
								Value: "1",
							},
						},
					},
				},
			},
			// Expected one Send Event with source name "one" and resource name "one"
			map[string]map[string]struct{}{
				"one": {
					"one": {},
				},
			},
		).
		ExpectRead("2s", []string{"one"},
			[]*dtos.Event{
				{
					DeviceName: "a device",
					SourceName: "one",
					Readings: []dtos.BaseReading{
						{
							DeviceName:   "a device",
							ResourceName: "one",
							SimpleReading: dtos.SimpleReading{
								Value: "1",
							},
						},
					},
				},
			},
			// Expected no Send Event because 2s polling rate require no change
			map[string]map[string]struct{}{
				"one": {
					"one": {},
				},
			},
		).
		ExpectRead("3s", []string{"one"},
			[]*dtos.Event{
				{
					DeviceName: "a device",
					SourceName: "one",
					Readings: []dtos.BaseReading{
						{
							DeviceName:   "a device",
							ResourceName: "one",
							SimpleReading: dtos.SimpleReading{
								Value: "1",
							},
						},
					},
				},
			},
			// Expected one Send Event with source name "one" and resource name "one" because value didn't change and
			// 	1s polling rate require no change
			map[string]map[string]struct{}{},
		).
		ExpectRead("4s", []string{"one"},
			[]*dtos.Event{
				{
					DeviceName: "a device",
					SourceName: "one",
					Readings: []dtos.BaseReading{
						{
							DeviceName:   "a device",
							ResourceName: "one",
							SimpleReading: dtos.SimpleReading{
								Value: "1",
							},
						},
					},
				},
			},
			// Expected no Send Event because 2s polling rate require no change
			map[string]map[string]struct{}{
				"one": {
					"one": {},
				},
			},
		).
		Execute()

	if err != nil {
		t.Fatal(err)
	}

	cancelCtx()
	yield()
	if !exec.Stopped() {
		t.Error("Executor should be stopped")
	}
}

// resource "one" has a polling rate of 1s, resource "two" has a polling rate of 2s,  read takes 2.4s to complete
// The executor should skip the late deadline and execute the command as soon as possible
//
//	t0        t1        t2        t3        t4        t5        t6        t7
//
// time       +---------+---------+---------+---------+---------+---------+---------+----
// one        x         o         x         o         x         o         o         x
// two        x                   x                   x                   x
//
//	 \__________2.4s_________/\_________2.4s__________/\_________2.4s__________/
//	 |                       |                        |                        |
//	 v                       v                        v                        v
//	one                     one                      one                      one
//	two                     two                      two                      two
func TestNewExecutorReadTakeMoreTimeThanOneOfThePollingRates(t *testing.T) {
	lc := logger.NewMockClient()

	mockApplication := mocks.NewApplication(t)
	mockSender := mocks.NewEventSender(t)
	startTime, _ := time.Parse(time.RFC3339, "2006-01-02T15:04:05Z")
	clock := NewFakeClock(startTime)

	pool, err := ants.NewPool(runtime.GOMAXPROCS(0), ants.WithNonblocking(true))
	require.NoError(t, err)
	exec := NewExecutor("a device", mockApplication, mockSender, clock, defaultConfig, pool)

	buffer := make(chan bool, 1)
	dic := di.NewContainer(
		di.ServiceConstructorMap{
			container.LoggingClientInterfaceName: func(get di.Get) interface{} {
				return lc
			},
		},
	)

	// Configure auto events with one source name
	autoevent1 := coreModels.AutoEvent{
		Interval:          "1s",
		SourceName:        "one",
		OnChange:          false,
		OnChangeThreshold: 1,
	}
	autoevent2 := coreModels.AutoEvent{
		Interval:          "2s",
		SourceName:        "two",
		OnChange:          false,
		OnChangeThreshold: 1,
	}
	exec.Enqueue(startTime, startTime, autoevent1)
	exec.Enqueue(startTime, startTime, autoevent2)

	// Store all the read times to check if the executor is skipping deadlines
	readTimes := make([]time.Duration, 0)

	mockApplication.On("GetCommands",
		mock.Anything,
		mock.Anything,
		[]string{"one", "two"},
		mock.Anything,
		mock.Anything,
		mock.Anything,
	).
		Run(func(mock.Arguments) {
			readTimes = append(readTimes, clock.Now().Sub(startTime))
			clock.AdvanceTime(2100 * time.Millisecond)
			if len(readTimes) == 4 {
				exec.Stop()
			}
		}).
		Return(nil, nil)

	exec.Run(context.Background(), nil, buffer, dic)

	expectedReadTimes := []time.Duration{
		0,
		2100 * time.Millisecond,
		4200 * time.Millisecond,
		6300 * time.Millisecond,
	}

	if !reflect.DeepEqual(readTimes, expectedReadTimes) {
		t.Fatalf("Read didn't occured at right times. got %v, expected %v", readTimes, expectedReadTimes)
	}

	if !exec.Stopped() {
		t.Error("Executor should be stopped")
	}
}
