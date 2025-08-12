// -*- Mode: Go; indent-tabs-mode: t -*-
//
// Copyright (C) 2019-2024 IOTech Ltd
// Copyright (C) 2025 Schneider Electric
//
// SPDX-License-Identifier: Apache-2.0

package autoevent

import (
	"context"
	"sync"
	"time"

	bootstrapContainer "github.com/edgexfoundry/go-mod-bootstrap/v4/bootstrap/container"
	"github.com/edgexfoundry/go-mod-bootstrap/v4/bootstrap/startup"
	"github.com/edgexfoundry/go-mod-bootstrap/v4/di"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/models"
	"github.com/panjf2000/ants/v2"

	"github.com/edgexfoundry/device-sdk-go/v4/internal/cache"
	"github.com/edgexfoundry/device-sdk-go/v4/internal/container"
)

type manager struct {
	executorMap      map[string]*Executor
	ctx              context.Context
	wg               *sync.WaitGroup
	mutex            sync.Mutex
	autoeventBuffer  chan bool
	dic              *di.Container
	application      Application
	sender           EventSender
	clock            Clock
	serviceStartTime time.Time
	pool             *ants.Pool
}

type managerConfig struct {
	application Application
	sender      EventSender
	clock       Clock
}

type Bootstrap struct {
	pool *ants.Pool
}

func NewBootstrap(p *ants.Pool) *Bootstrap {
	return &Bootstrap{
		pool: p,
	}
}

func (b *Bootstrap) BootstrapHandler(
	ctx context.Context,
	wg *sync.WaitGroup,
	timer startup.Timer,
	dic *di.Container) bool {
	return bootstrapHandlerWithCfg(
		ctx,
		wg,
		timer,
		managerConfig{
			application: NewDriverApplication(),
			sender:      NewBusEventSender(),
			clock:       NewWorldClock(),
		},
		dic,
		b.pool,
	)
}
func bootstrapHandlerWithCfg(
	ctx context.Context,
	wg *sync.WaitGroup,
	_ startup.Timer,
	cfg managerConfig,
	dic *di.Container, pool *ants.Pool) bool {
	config := container.ConfigurationFrom(dic.Get)
	m := &manager{
		ctx:              ctx,
		wg:               wg,
		executorMap:      make(map[string]*Executor),
		dic:              dic,
		autoeventBuffer:  make(chan bool, config.Device.AsyncBufferSize),
		application:      cfg.application,
		sender:           cfg.sender,
		clock:            cfg.clock,
		serviceStartTime: cfg.clock.Now(),
		pool:             pool,
	}

	dic.Update(di.ServiceConstructorMap{
		container.AutoEventManagerName: func(get di.Get) interface{} {
			return m
		},
	})

	return true
}

// autoEventStartTime get the created time of the device if the device has been created after service start time
//
//	or return the service start time
func (m *manager) autoEventStartTime(d models.Device) time.Time {
	created := time.UnixMilli(d.Created)

	if created.After(m.serviceStartTime) {
		return created
	}
	return m.serviceStartTime
}

func (m *manager) startAutoEventsForDevice(now time.Time, d models.Device) {
	lc := bootstrapContainer.LoggingClientFrom(m.dic.Get)

	executorIsNew := false
	if _, ok := m.executorMap[d.Name]; !ok {
		config := container.ConfigurationFrom(m.dic.Get)
		m.executorMap[d.Name] = NewExecutor(d.Name, m.application, m.sender, m.clock, config, m.pool)
		executorIsNew = true
	}

	m.executorMap[d.Name].Clear()

	if d.AdminState == models.Locked || len(d.ProfileName) == 0 {
		lc.Debugf("device %s is locked, skip starting AutoEvent", d.Name)
	} else {
		startTime := m.autoEventStartTime(d)

		for _, autoEvent := range d.AutoEvents {
			if err := m.executorMap[d.Name].Enqueue(now, startTime, autoEvent); err != nil {
				lc.Errorf("failed to enqueue AutoEvent %s for device %s: %v", autoEvent.SourceName, d.Name, err)
			}
		}
	}

	if executorIsNew {
		go m.executorMap[d.Name].Run(m.ctx, m.wg, m.autoeventBuffer, m.dic)
	} else {
		m.executorMap[d.Name].WakeUp()
	}
}

// StartAutoEvents start all configured auto events
func (m *manager) StartAutoEvents() {

	m.mutex.Lock()
	defer m.mutex.Unlock()

	for _, d := range cache.Devices().All() {
		m.startAutoEventsForDevice(m.serviceStartTime, d)
	}
}

// RestartForDevice restarts the auto events for a specific device
func (m *manager) RestartForDevice(deviceName string) {
	lc := bootstrapContainer.LoggingClientFrom(m.dic.Get)
	now := m.clock.Now()

	m.mutex.Lock()
	defer m.mutex.Unlock()

	d, ok := cache.Devices().ForName(deviceName)
	if !ok {
		lc.Errorf("failed to find device %s in cache to start AutoEvent", deviceName)
	}

	m.startAutoEventsForDevice(now, d)
}

// StopForDevice stops the auto events for a specific device
func (m *manager) StopForDevice(deviceName string) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	executor, ok := m.executorMap[deviceName]
	if ok {
		executor.Stop()
		delete(m.executorMap, deviceName)
	}
}

// Stop stops all executors for all devices
func (m *manager) Stop() {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	for _, executor := range m.executorMap {
		executor.Stop()
	}
}
