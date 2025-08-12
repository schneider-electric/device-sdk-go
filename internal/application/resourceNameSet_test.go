// -*- Mode: Go; indent-tabs-mode: t -*-
//
// Copyright (C) 2025 Schneider Electric
//
// SPDX-License-Identifier: Apache-2.0

package application

import (
	"testing"
)

func TestResourceNameSet(t *testing.T) {
	set := newResourceNamesSet(0)
	if set.Size() != 0 {
		t.Fatalf("Expected size of set to be 0, got %d", set.Size())
	}

	if set.Contains("test") {
		t.Fatalf("Expected set to not contain 'test'")
	}

	// Insert element "test" into set, then check if set contains "test"
	set.Insert("test")
	if set.Size() != 1 {
		t.Fatalf("Expected size of set to be 1, got %d", set.Size())
	}

	if !set.Contains("test") {
		t.Fatalf("Expected set to contain 'test'")
	}

	// Insert element "test" into set, then check if set size changed
	set.Insert("test")
	if set.Size() != 1 {
		t.Fatalf("Expected size of set to be 1, got %d", set.Size())
	}
}

func TestSingletonResourceNameSet(t *testing.T) {
	set := newSingletonResourceNameSet("test")
	if set.Size() != 1 {
		t.Fatalf("Expected size of set to be 1, got %d", set.Size())
	}

	if !set.Contains("test") {
		t.Fatalf("Expected set to contain 'test'")
	}
}
