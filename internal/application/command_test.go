// -*- Mode: Go; indent-tabs-mode: t -*-
//
// Copyright (C) 2025 IOTech Ltd
// Copyright (C) 2025 Schneider Electric
//
// SPDX-License-Identifier: Apache-2.0

package application

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/edgexfoundry/device-sdk-go/v4/internal/cache"
	"github.com/edgexfoundry/device-sdk-go/v4/internal/config"
	"github.com/edgexfoundry/device-sdk-go/v4/internal/container"
	sdkMocks "github.com/edgexfoundry/device-sdk-go/v4/pkg/interfaces/mocks"
	sdkModels "github.com/edgexfoundry/device-sdk-go/v4/pkg/models"

	bootstrapContainer "github.com/edgexfoundry/go-mod-bootstrap/v4/bootstrap/container"
	"github.com/edgexfoundry/go-mod-bootstrap/v4/di"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/clients/logger"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/common"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos"
	dtoCommon "github.com/edgexfoundry/go-mod-core-contracts/v4/dtos/common"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos/responses"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/models"

	bootstrapMocks "github.com/edgexfoundry/go-mod-bootstrap/v4/bootstrap/interfaces/mocks"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/clients/interfaces/mocks"
)

const (
	testServiceName = "a device service"
	testDeviceName  = "a device"
	testProfileName = "a device profile"
)

func TestNormalizeToObject(t *testing.T) {
	tests := []struct {
		name        string
		input       any
		expected    map[string]any
		expectError bool
	}{
		{
			name:        "nil input",
			input:       nil,
			expected:    nil,
			expectError: false,
		},
		{
			name:        "string input (valid JSON)",
			input:       `{"key1":"abc","key2":123}`,
			expected:    map[string]any{"key1": "abc", "key2": 123},
			expectError: false,
		},
		{
			name:        "string input (invalid JSON)",
			input:       `not a json`,
			expected:    nil,
			expectError: true,
		},
		{
			name:        "map[string]any input",
			input:       map[string]any{"key1": "abc", "key2": 123},
			expected:    map[string]any{"key1": "abc", "key2": 123},
			expectError: false,
		},
		{
			name:        "unsupported type",
			input:       12345,
			expected:    nil,
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := normalizeToObject(tt.input)
			if tt.expectError {
				require.Error(t, err)
				assert.Nil(t, result)
			} else {
				require.NoError(t, err)
				expectedJSON, err := json.Marshal(tt.expected)
				require.NoError(t, err)
				resultJSON, err := json.Marshal(result)
				require.NoError(t, err)
				assert.True(t, bytes.Equal(expectedJSON, resultJSON))
			}
		})
	}
}

func TestNormalizeToObjectArray(t *testing.T) {
	tests := []struct {
		name        string
		input       any
		expected    []map[string]any
		expectError bool
	}{
		{
			name:        "nil input",
			input:       nil,
			expected:    nil,
			expectError: false,
		},
		{
			name:        "string input (valid JSON)",
			input:       `[{"key1":"abc"},{"key2":123}]`,
			expected:    []map[string]any{{"key1": "abc"}, {"key2": 123}},
			expectError: false,
		},
		{
			name:        "string input (invalid JSON)",
			input:       `not a json`,
			expected:    nil,
			expectError: true,
		},
		{
			name:        "[]any input (all elements are map[string]any)",
			input:       []any{map[string]any{"x": 10}, map[string]any{"y": 20}},
			expected:    []map[string]any{{"x": 10}, {"y": 20}},
			expectError: false,
		},
		{
			name:        "[]any input (element is not map[string]any)",
			input:       []any{map[string]any{"x": 10}, "not a map"},
			expected:    nil,
			expectError: true,
		},
		{
			name:        "[]map[string]any input",
			input:       []map[string]any{{"foo": "bar"}, {"baz": 123}},
			expected:    []map[string]any{{"foo": "bar"}, {"baz": 123}},
			expectError: false,
		},
		{
			name:        "unsupported type",
			input:       12345,
			expected:    nil,
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := normalizeToObjectArray(tt.input)
			if tt.expectError {
				require.Error(t, err)
				assert.Nil(t, result)
			} else {
				require.NoError(t, err)
				expectedJSON, err := json.Marshal(tt.expected)
				require.NoError(t, err)
				resultJSON, err := json.Marshal(result)
				require.NoError(t, err)
				assert.True(t, bytes.Equal(expectedJSON, resultJSON))
			}
		})
	}
}

func buildCommandValuesFromDefault(regexpCmd bool, commandName string, profile dtos.DeviceProfile) []*sdkModels.CommandValue {

	for _, deviceCommand := range profile.DeviceCommands {
		if deviceCommand.Name == commandName {
			commandValues := make([]*sdkModels.CommandValue, 0)
			for _, deviceResource := range profile.DeviceResources {
				resourceIsInCommand := slices.ContainsFunc(
					deviceCommand.ResourceOperations,
					func(commandResource dtos.ResourceOperation) bool {
						return deviceResource.Name == commandResource.DeviceResource
					},
				)

				if resourceIsInCommand {
					commandValues = append(commandValues, &sdkModels.CommandValue{
						DeviceResourceName: deviceResource.Name,
						Type:               deviceResource.Properties.ValueType,
						Value:              deviceResource.Properties.DefaultValue,
					})
				}
			}
			return commandValues
		}
	}

	if regexpCmd {
		commandValues := make([]*sdkModels.CommandValue, 0)
		regex, _ := regexp.CompilePOSIX(commandName)
		for _, deviceResource := range profile.DeviceResources {

			if regex.MatchString(deviceResource.Name) {
				commandValues = append(commandValues, &sdkModels.CommandValue{
					DeviceResourceName: deviceResource.Name,
					Type:               deviceResource.Properties.ValueType,
					Value:              deviceResource.Properties.DefaultValue,
				})
			}
		}
		return commandValues
	} else {
		for _, deviceResource := range profile.DeviceResources {
			if deviceResource.Name == commandName {
				return []*sdkModels.CommandValue{
					{
						DeviceResourceName: deviceResource.Name,
						Type:               deviceResource.Properties.ValueType,
						Value:              deviceResource.Properties.DefaultValue,
					},
				}
			}
		}
	}
	return []*sdkModels.CommandValue{}
}

func setupEdgeXMocks(t *testing.T, testDeviceProfile dtos.DeviceProfile) (*sdkMocks.ProtocolDriver, *di.Container) {
	lc := logger.NewMockClient()

	mockDeviceClient := mocks.NewDeviceClient(t)
	mockDeviceProfileClient := mocks.NewDeviceProfileClient(t)

	mockDeviceClient.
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
		)

	mockDeviceProfileClient.
		On("DeviceProfileByName", context.Background(), testProfileName).
		Return(
			responses.DeviceProfileResponse{
				BaseResponse: dtoCommon.BaseResponse{},
				Profile:      testDeviceProfile,
			}, nil,
		)

	mockDriver := &sdkMocks.ProtocolDriver{}

	mockPwc := &mocks.ProvisionWatcherClient{}
	mockPwc.On("ProvisionWatchersByServiceName", context.Background(), testServiceName, 0, -1).Return(responses.MultiProvisionWatchersResponse{}, nil)

	mockMetricsManager := bootstrapMocks.NewMetricsManager(t)
	mockMetricsManager.On("Register", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	// metricsManager.On("Unregister", mock.Anything)

	dic := di.NewContainer(
		di.ServiceConstructorMap{
			bootstrapContainer.LoggingClientInterfaceName: func(get di.Get) interface{} {
				return lc
			},

			bootstrapContainer.DeviceClientName: func(get di.Get) interface{} {
				return mockDeviceClient
			},
			bootstrapContainer.DeviceProfileClientName: func(get di.Get) interface{} {
				return mockDeviceProfileClient
			},

			bootstrapContainer.MetricsManagerInterfaceName: func(get di.Get) interface{} {
				return mockMetricsManager
			},

			bootstrapContainer.ProvisionWatcherClientName: func(get di.Get) interface{} {
				return mockPwc
			},
			container.ProtocolDriverName: func(get di.Get) any {
				return mockDriver
			},
			container.ConfigurationName: func(get di.Get) interface{} {
				return &config.ConfigurationStruct{
					Device: config.DeviceInfo{
						MaxCmdOps: 10,
					},
				}
			},
			container.DeviceServiceName: func(get di.Get) interface{} {
				return &models.DeviceService{
					DBTimestamp: models.DBTimestamp{
						Created:  123456,
						Modified: 456789,
					},
					Id:          "device id",
					Name:        testDeviceName,
					Description: "device description",
					Labels:      []string{},
					BaseAddress: "address",
					AdminState:  models.Unlocked,
				}
			},
			container.AllowedRequestFailuresTrackerName: func(get di.Get) interface{} {
				return container.NewAllowedFailuresTracker()
			},
		},
	)

	return mockDriver, dic
}

func TestNewGetCommands(t *testing.T) {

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

	mockDriver, dic := setupEdgeXMocks(t, testDeviceProfile)
	ctx := context.Background()

	tests := []struct {
		Name                     string
		Commands                 []string
		RegexpCmd                bool
		ExpectedReadingsByEvents map[string][]string
	}{
		{
			Name:     "Get One Resource",
			Commands: []string{"res1"},
			ExpectedReadingsByEvents: map[string][]string{
				"res1": {"res1"},
			},
		}, {
			Name:     "Get One Command",
			Commands: []string{"command"},
			ExpectedReadingsByEvents: map[string][]string{
				"command": {"res10", "res11", "res12"},
			},
		}, {
			Name:     "Get Multi Resources",
			Commands: []string{"res0", "res1", "res2"},
			ExpectedReadingsByEvents: map[string][]string{
				"res0": {"res0"},
				"res1": {"res1"},
				"res2": {"res2"},
			},
		}, {
			Name:     "Get Mixed Resources and Commands",
			Commands: []string{"res0", "res1", "res2", "command"},
			ExpectedReadingsByEvents: map[string][]string{
				"res0":    {"res0"},
				"res1":    {"res1"},
				"res2":    {"res2"},
				"command": {"res10", "res11", "res12"},
			},
		}, {
			Name:     "Get Partial Overlap Resources and Commands",
			Commands: []string{"res1", "res10", "res11", "command"},
			ExpectedReadingsByEvents: map[string][]string{
				"res1":    {"res1"},
				"res10":   {"res10"},
				"res11":   {"res11"},
				"command": {"res10", "res11", "res12"},
			},
		}, {
			Name:     "Get Overlap Resources and Commands",
			Commands: []string{"res10", "res11", "res12", "command"},
			ExpectedReadingsByEvents: map[string][]string{
				"res10":   {"res10"},
				"res11":   {"res11"},
				"res12":   {"res12"},
				"command": {"res10", "res11", "res12"},
			},
		},
		{
			Name:      "Get Regex Resource",
			Commands:  []string{"res."},
			RegexpCmd: true,
			ExpectedReadingsByEvents: map[string][]string{
				"res.": {"res0", "res1", "res2"},
			},
		},
		{
			Name:      "Get Regex Mixed Commands",
			Commands:  []string{"res.", "command"},
			RegexpCmd: true,
			ExpectedReadingsByEvents: map[string][]string{
				"res.":    {"res0", "res1", "res2"},
				"command": {"res10", "res11", "res12"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.Name, func(t *testing.T) {
			cache.InitCache(testServiceName, testServiceName, dic)

			commandValues := make([]*sdkModels.CommandValue, 0)
			for _, command := range tt.Commands {
				commandValues = append(commandValues, buildCommandValuesFromDefault(tt.RegexpCmd, command, testDeviceProfile)...)
			}
			mockDriver.On("HandleReadCommands", mock.Anything, mock.Anything, mock.Anything).Return(commandValues, nil).Once()

			events, err := GetCommands(ctx, testDeviceName, tt.Commands, "", tt.RegexpCmd, dic)

			if err != nil {
				t.Fatalf("Expected no error; got %v", err)
			}

			if len(events) != len(tt.ExpectedReadingsByEvents) {
				t.Fatalf("Expected %+v events; got %+v", tt.ExpectedReadingsByEvents, len(events))
			}

			for i := range events {
				event, err := events[i].Event, events[i].Error

				if err != nil {
					t.Fatalf("Expected no error; got %v", err)
				}

				if event == nil {
					t.Fatalf("Unexpected nil event")
				}

				if _, ok := tt.ExpectedReadingsByEvents[event.SourceName]; !ok {
					t.Fatalf("Unexpected event %+v", event)
				}

				for _, reading := range event.Readings {
					if !slices.Contains(tt.ExpectedReadingsByEvents[event.SourceName], reading.ResourceName) {
						t.Fatalf("Unexpected reading %+v in event %s", reading, event.SourceName)
					}
				}
			}
		})
	}

	t.Run("Get Command Error", func(t *testing.T) {
		cache.InitCache(testServiceName, testServiceName, dic)
		mockDriver.On("HandleReadCommands", mock.Anything, mock.Anything, mock.Anything).Return(nil, fmt.Errorf("an error")).Once()
		_, err := GetCommands(ctx, testDeviceName, []string{"command"}, "", false, dic)

		if err == nil {
			t.Fatalf("Expected error on event; got none")
		}
	})

	t.Run("Get Command same command", func(t *testing.T) {
		cache.InitCache(testServiceName, testServiceName, dic)

		commandValues := buildCommandValuesFromDefault(false, "command", testDeviceProfile)

		mockDriver.On("HandleReadCommands", mock.Anything, mock.Anything, mock.Anything).Return(commandValues, nil).Once()
		events, err := GetCommands(ctx, testDeviceName, []string{"command", "command"}, "", false, dic)

		if err != nil {
			t.Fatalf("Expected no error; got %+v", err)
		}

		if len(events) != 2 {
			t.Fatalf("Expected 2 events; got %v", len(events))
		}

		if events[0].Error != nil || events[1].Error != nil {
			t.Fatalf("Expected no error on 'command' read; got [0] = %v, [1] = %v", events[0].Error, events[1].Error)
		}

		if events[0].Event == nil || events[1].Event == nil {
			t.Fatalf("Expected event on 'command' read to exist; got [0] = %v, [1] = %v", events[0].Event, events[1].Event)
		}

		if events[0].Event.SourceName != events[1].Event.SourceName {
			t.Fatalf("Expected event source on 'command' read to be consistent; got [0] = %v, [1] = %v", events[0].Event.SourceName, events[1].Event.SourceName)
		}
	})

	t.Run("Get Command Mixed known/unknown resources", func(t *testing.T) {
		cache.InitCache(testServiceName, testServiceName, dic)

		commandValues := buildCommandValuesFromDefault(false, "command", testDeviceProfile)

		mockDriver.On("HandleReadCommands", mock.Anything, mock.Anything, mock.Anything).Return(commandValues, nil).Once()
		events, err := GetCommands(ctx, testDeviceName, []string{"command", "unknown"}, "", false, dic)

		if err != nil {
			t.Fatalf("Expected error no error; got %+v", err)
		}

		if len(events) != 2 {
			t.Fatalf("Expected 2 events; got %v", len(events))
		}

		if events[0].Error != nil {
			t.Fatalf("Expected no error on 'command' read; got %v", events[0].Error)
		}

		if events[1].Error == nil {
			t.Fatalf("Expected error on 'unknown' read; got none")
		}

	})
}

func TestGetCommandsEmpty(t *testing.T) {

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
			{
				Name:               "non command",
				IsHidden:           false,
				ReadWrite:          common.ReadWrite_R,
				ResourceOperations: []dtos.ResourceOperation{},
			},
		},
	}

	mockDriver, dic := setupEdgeXMocks(t, testDeviceProfile)
	ctx := context.Background()

	emptyTestCases := []struct {
		Name      string
		Command   string
		RegexpCmd bool
	}{
		{
			Name:      "Empty command request",
			Command:   "non command",
			RegexpCmd: false,
		}, {
			Name:      "Empty resource regexp request",
			Command:   "non resource",
			RegexpCmd: true,
		},
	}

	for _, tt := range emptyTestCases {
		t.Run(tt.Name, func(t *testing.T) {
			cache.InitCache(testServiceName, testServiceName, dic)

			commandValues := []*sdkModels.CommandValue{}
			mockDriver.On("HandleReadCommands", mock.Anything, mock.Anything, mock.Anything).Return(commandValues, nil).Once()
			events, err := GetCommands(ctx, testDeviceName, []string{"command", tt.Command}, "", tt.RegexpCmd, dic)

			if err != nil {
				t.Fatalf("Expected no error; got %+v", err)
			}

			if len(events) != 2 {
				t.Fatalf("Expected 2 events; got %v", len(events))
			}

			if events[0].Error != nil {
				t.Fatalf("Expected no error on 'command' read; got %v", events[0].Error)
			}

			if events[1].Error == nil {
				t.Fatalf("Expected error on '%s' read; got none", tt.Command)
			}

		})
	}
}
