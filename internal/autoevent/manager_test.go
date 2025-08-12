// -*- Mode: Go; indent-tabs-mode: t -*-
//
// Copyright (C) 2025 Schneider Electric
//
// SPDX-License-Identifier: Apache-2.0

package autoevent

import (
	"context"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/panjf2000/ants/v2"
	"github.com/stretchr/testify/mock"
	"github.com/test-go/testify/require"

	"github.com/edgexfoundry/device-sdk-go/v4/internal/config"
	"github.com/edgexfoundry/device-sdk-go/v4/internal/container"
	bootstrapContainer "github.com/edgexfoundry/go-mod-bootstrap/v4/bootstrap/container"
	"github.com/edgexfoundry/go-mod-bootstrap/v4/di"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/clients/logger"

	"github.com/edgexfoundry/go-mod-bootstrap/v4/bootstrap/startup"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/common"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos"
	dtoCommon "github.com/edgexfoundry/go-mod-core-contracts/v4/dtos/common"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos/responses"

	mocks "github.com/edgexfoundry/device-sdk-go/v4/internal/autoevent/mocks"
	"github.com/edgexfoundry/device-sdk-go/v4/internal/cache"
	bootstrapMocks "github.com/edgexfoundry/go-mod-bootstrap/v4/bootstrap/interfaces/mocks"
	clientMocks "github.com/edgexfoundry/go-mod-core-contracts/v4/clients/interfaces/mocks"

	"github.com/edgexfoundry/go-mod-core-contracts/v4/models"
)

const (
	testServiceName = "a device service"
	testDeviceName  = "a device"
	testProfileName = "a device profile"
)

type test struct {
	dic              *di.Container
	mockApplication  *mocks.Application
	mockDeviceClient *clientMocks.DeviceClient
	cfg              managerConfig
}

func expectDelayBetweenCalls(firstCallTime, secondCallTime time.Time, expectedDelay time.Duration) time.Duration {
	return secondCallTime.Sub(firstCallTime) - expectedDelay
}

func new(t *testing.T) test {
	testDeviceProfile := dtos.DeviceProfile{
		DeviceProfileBasicInfo: dtos.DeviceProfileBasicInfo{Name: testProfileName},
		DeviceResources: []dtos.DeviceResource{
			{
				Name: "res0",
				Properties: dtos.ResourceProperties{
					ValueType:    common.ValueTypeString,
					ReadWrite:    common.ReadWrite_R,
					DefaultValue: "1",
				},
			},
			{
				Name: "res1",
				Properties: dtos.ResourceProperties{
					ValueType:    common.ValueTypeString,
					ReadWrite:    common.ReadWrite_R,
					DefaultValue: "2",
				},
			},
			{
				Name: "res2",
				Properties: dtos.ResourceProperties{
					ValueType:    common.ValueTypeString,
					ReadWrite:    common.ReadWrite_R,
					DefaultValue: "3",
				},
			},
			{
				Name: "res10",
				Properties: dtos.ResourceProperties{
					ValueType:    common.ValueTypeString,
					ReadWrite:    common.ReadWrite_R,
					DefaultValue: "4",
				},
			},
			{
				Name: "res11",
				Properties: dtos.ResourceProperties{
					ValueType:    common.ValueTypeString,
					ReadWrite:    common.ReadWrite_R,
					DefaultValue: "5",
				},
			},
			{
				Name: "res12",
				Properties: dtos.ResourceProperties{
					ValueType:    common.ValueTypeString,
					ReadWrite:    common.ReadWrite_R,
					DefaultValue: "6",
				},
			},
		},
		DeviceCommands: []dtos.DeviceCommand{
			{
				Name:      "command",
				IsHidden:  false,
				ReadWrite: common.ReadWrite_R,
				ResourceOperations: []dtos.ResourceOperation{
					{
						DeviceResource: "res10",
					},
					{
						DeviceResource: "res11",
					},
					{
						DeviceResource: "res12",
					},
				},
			},
		},
	}

	mockApplication := mocks.NewApplication(t)
	mockSender := mocks.NewEventSender(t)

	cfg := managerConfig{
		application: mockApplication,
		sender:      mockSender,
		clock:       NewWorldClock(),
	}

	lc := logger.NewMockClient()

	mockDeviceClient := clientMocks.NewDeviceClient(t)

	mockDeviceProfileClient := clientMocks.NewDeviceProfileClient(t)
	mockDeviceProfileClient.
		On("DeviceProfileByName", context.Background(), testProfileName).
		Return(
			responses.DeviceProfileResponse{
				BaseResponse: dtoCommon.BaseResponse{},
				Profile:      testDeviceProfile,
			}, nil,
		)

	mockMetricsManager := bootstrapMocks.NewMetricsManager(t)
	mockMetricsManager.On("Register", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	mockMetricsManager.On("Unregister", mock.Anything)

	mockPwc := &clientMocks.ProvisionWatcherClient{}
	mockPwc.On("ProvisionWatchersByServiceName", context.Background(), testServiceName, 0, -1).Return(responses.MultiProvisionWatchersResponse{}, nil)

	dic := di.NewContainer(
		di.ServiceConstructorMap{
			bootstrapContainer.LoggingClientInterfaceName: func(get di.Get) interface{} {
				return lc
			},

			container.ConfigurationName: func(get di.Get) interface{} {
				return &config.ConfigurationStruct{
					Device: config.DeviceInfo{
						MaxCmdOps:       10,
						AsyncBufferSize: 1,
					},
				}
			},

			bootstrapContainer.DeviceClientName: func(get di.Get) interface{} {
				return mockDeviceClient
			},

			bootstrapContainer.ProvisionWatcherClientName: func(get di.Get) interface{} {
				return mockPwc
			},

			bootstrapContainer.DeviceProfileClientName: func(get di.Get) interface{} {
				return mockDeviceProfileClient
			},

			bootstrapContainer.MetricsManagerInterfaceName: func(get di.Get) interface{} {
				return mockMetricsManager
			},
		},
	)

	return test{
		dic:              dic,
		mockApplication:  mockApplication,
		mockDeviceClient: mockDeviceClient,
		cfg:              cfg,
	}
}

func TestExecutorManagerNoAutoEvent(t *testing.T) {
	tt := new(t)

	tt.mockDeviceClient.
		On("DevicesByServiceName", context.Background(), testServiceName, 0, -1).
		Return(
			responses.MultiDevicesResponse{
				Devices: []dtos.Device{
					{
						Name:        testDeviceName,
						ProfileName: testProfileName,
					},
				},
			},
			nil,
		).
		Times(1)

	cache.InitCache(testServiceName, testServiceName, tt.dic)

	ctx := context.Background()
	wg := &sync.WaitGroup{}
	pool, err := ants.NewPool(runtime.GOMAXPROCS(0), ants.WithNonblocking(true))
	require.NoError(t, err)
	success := bootstrapHandlerWithCfg(ctx, wg, startup.Timer{}, tt.cfg, tt.dic, pool)
	if !success {
		t.Fatal("Failed to bootstrap handler")
	}

	manager := container.AutoEventManagerFrom(tt.dic.Get)

	if manager == nil {
		t.Fatal("Failed to get AutoEventManager from container")
	}

	defer manager.Stop()
	defer cache.Devices().RemoveByName(testDeviceName)
	manager.StartAutoEvents()
	time.Sleep(1 * time.Second)
	if !tt.mockApplication.AssertExpectations(t) {
		t.Fatal("Failed to start manager without any auto events")
	}
}

func TestExecutorManagerStartAutoEvents(t *testing.T) {
	tt := new(t)

	tt.mockDeviceClient.
		On("DevicesByServiceName", context.Background(), testServiceName, 0, -1).
		Return(
			responses.MultiDevicesResponse{
				Devices: []dtos.Device{
					{
						Name:        testDeviceName,
						ProfileName: testProfileName,
						AutoEvents: []dtos.AutoEvent{
							{
								Interval:   "1s",
								OnChange:   false,
								SourceName: "res1",
							}, {
								Interval:   "1s",
								OnChange:   false,
								SourceName: "res2",
							}, {
								Interval:   "1s",
								OnChange:   false,
								SourceName: "res3",
							},
						},
					},
				},
			},
			nil,
		).
		Times(1)

	cache.InitCache(testServiceName, testServiceName, tt.dic)

	ctx := context.Background()
	wg := &sync.WaitGroup{}
	pool, err := ants.NewPool(runtime.GOMAXPROCS(0), ants.WithNonblocking(true))
	require.NoError(t, err)
	success := bootstrapHandlerWithCfg(ctx, wg, startup.Timer{}, tt.cfg, tt.dic, pool)
	if !success {
		t.Fatal("Failed to bootstrap handler")
	}

	manager := container.AutoEventManagerFrom(tt.dic.Get)

	if manager == nil {
		t.Fatal("Failed to get AutoEventManager from container")
	}

	// Check that the application is called to get the command each 500ms
	tt.mockApplication.On("GetCommands",
		mock.Anything,
		testDeviceName,
		[]string{"res1", "res2", "res3"},
		mock.Anything,
		true,
		mock.Anything,
	).
		Return(nil, nil).
		Times(2)

	defer manager.Stop()
	manager.StartAutoEvents()
	time.Sleep(1500 * time.Millisecond)
	if !tt.mockApplication.AssertExpectations(t) {
		t.Fatal("Failed to start manager without any auto events")
	}

	cache.Devices().Update(models.Device{
		Name:        testDeviceName,
		ProfileName: testProfileName,
	})

	// Check that the application is not called anymore when the device has no auto event configured
	manager.RestartForDevice(testDeviceName)
	time.Sleep(1 * time.Second)

	if !tt.mockApplication.AssertExpectations(t) {
		t.Fatal("Failed to update the event manager with no event")
	}

	cache.Devices().Update(models.Device{
		Name:        testDeviceName,
		ProfileName: testProfileName,
		AutoEvents: []models.AutoEvent{
			{
				Interval:   "1s",
				OnChange:   false,
				SourceName: "command",
			},
		},
	})

	// Check that the application is called to get the command each 500ms
	tt.mockApplication.On("GetCommands",
		mock.Anything,
		testDeviceName,
		[]string{"command"},
		mock.Anything,
		true,
		mock.Anything,
	).
		Return(nil, nil).
		Times(1)

	manager.RestartForDevice(testDeviceName)
	time.Sleep(750 * time.Millisecond)

	if !tt.mockApplication.AssertExpectations(t) {
		t.Fatal("Failed to update the event manager with no event")
	}
}

func TestExecutorManagerLockedDevice(t *testing.T) {
	tt := new(t)

	tt.mockDeviceClient.
		On("DevicesByServiceName", context.Background(), testServiceName, 0, -1).
		Return(
			responses.MultiDevicesResponse{
				Devices: []dtos.Device{
					{
						Name:        testDeviceName,
						ProfileName: testProfileName,
						AutoEvents: []dtos.AutoEvent{
							{
								Interval:   "500ms",
								OnChange:   false,
								SourceName: "res1",
							}, {
								Interval:   "500ms",
								OnChange:   false,
								SourceName: "res2",
							}, {
								Interval:   "500ms",
								OnChange:   false,
								SourceName: "res3",
							},
						},
						AdminState: models.Locked,
					},
				},
			},
			nil,
		).
		Times(1)

	cache.InitCache(testServiceName, testServiceName, tt.dic)

	ctx := context.Background()
	wg := &sync.WaitGroup{}
	pool, err := ants.NewPool(runtime.GOMAXPROCS(0), ants.WithNonblocking(true))
	require.NoError(t, err)
	success := bootstrapHandlerWithCfg(ctx, wg, startup.Timer{}, tt.cfg, tt.dic, pool)
	if !success {
		t.Fatal("Failed to bootstrap handler")
	}

	manager := container.AutoEventManagerFrom(tt.dic.Get)

	if manager == nil {
		t.Fatal("Failed to get AutoEventManager from container")
	}

	defer manager.Stop()
	manager.StartAutoEvents()
	time.Sleep(1 * time.Second)
	if !tt.mockApplication.AssertExpectations(t) {
		t.Fatal("Auto event started even if the device is locked")
	}

	cache.Devices().Update(models.Device{
		Name:        testDeviceName,
		ProfileName: testProfileName,
		AutoEvents: []models.AutoEvent{
			{
				Interval:   "500ms",
				OnChange:   false,
				SourceName: "command",
			},
		},
		AdminState: models.Unlocked,
	})

	// Check that the application is called to get the command each 500ms betcause it has been unlocked
	tt.mockApplication.On("GetCommands",
		mock.Anything,
		testDeviceName,
		[]string{"command"},
		mock.Anything,
		true,
		mock.Anything,
	).
		Return(nil, nil).
		Times(1)
	manager.RestartForDevice(testDeviceName)
	time.Sleep(750 * time.Millisecond)
	if !tt.mockApplication.AssertExpectations(t) {
		t.Fatal("Auto event didn't start even if the device is unlocked")
	}
}

func TestExecutorManagerUpdateDoesntRestartTimers(t *testing.T) {
	tt := new(t)

	tt.mockDeviceClient.
		On("DevicesByServiceName", context.Background(), testServiceName, 0, -1).
		Return(
			responses.MultiDevicesResponse{
				Devices: []dtos.Device{
					{
						Name:        testDeviceName,
						ProfileName: testProfileName,
						AutoEvents: []dtos.AutoEvent{
							{
								Interval:   "2s",
								OnChange:   false,
								SourceName: "res1",
							},
						},
					},
				},
			},
			nil,
		).
		Times(1)

	cache.InitCache(testServiceName, testServiceName, tt.dic)

	ctx := context.Background()
	wg := &sync.WaitGroup{}
	pool, err := ants.NewPool(runtime.GOMAXPROCS(0), ants.WithNonblocking(true))
	require.NoError(t, err)
	success := bootstrapHandlerWithCfg(ctx, wg, startup.Timer{}, tt.cfg, tt.dic, pool)
	if !success {
		t.Fatal("Failed to bootstrap handler")
	}

	manager := container.AutoEventManagerFrom(tt.dic.Get)

	if manager == nil {
		t.Fatal("Failed to get AutoEventManager from container")
	}

	var firstCallTime time.Time
	var secondCallTime time.Time

	tt.mockApplication.On("GetCommands",
		mock.Anything,
		testDeviceName,
		[]string{"res1"},
		mock.Anything,
		true,
		mock.Anything,
	).
		Run(func(mock.Arguments) {
			firstCallTime = time.Now()
		}).
		Return(nil, nil).
		Times(1)

	defer manager.Stop()
	manager.StartAutoEvents()
	time.Sleep(1500 * time.Millisecond)
	if !tt.mockApplication.AssertExpectations(t) {
		t.Fatal("Auto event triggered before the interval")
	}

	cache.Devices().Update(models.Device{
		Name:        testDeviceName,
		ProfileName: testProfileName,
		AutoEvents: []models.AutoEvent{
			{
				Interval:   "2s",
				OnChange:   false,
				SourceName: "res1",
			},
		},
		AdminState: models.Unlocked,
	})

	// Check that the application is called to get the command at t=2s even if the device has been updated
	tt.mockApplication.On("GetCommands",
		mock.Anything,
		testDeviceName,
		[]string{"res1"},
		mock.Anything,
		true,
		mock.Anything,
	).
		Run(func(mock.Arguments) {
			secondCallTime = time.Now()
		}).
		Return(nil, nil).
		Times(1)

	manager.RestartForDevice(testDeviceName)
	time.Sleep(1 * time.Second)
	if !tt.mockApplication.AssertExpectations(t) {
		t.Fatal("Didn't trigger the auto event after the update")
	}

	epsilon := 50 * time.Millisecond
	if expectDelayBetweenCalls(firstCallTime, secondCallTime, 2*time.Second) > epsilon {
		t.Fatal("Calls should be espace from 2 seconds")
	}
}
