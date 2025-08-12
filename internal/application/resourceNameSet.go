// -*- Mode: Go; indent-tabs-mode: t -*-
//
// Copyright (C) 2025 Schneider Electric
//
// SPDX-License-Identifier: Apache-2.0

package application

type resourceNameSet map[string]struct{}

func newResourceNamesSet(capacity int) resourceNameSet {
	return make(map[string]struct{}, capacity)
}

func newSingletonResourceNameSet(commandName string) resourceNameSet {
	return map[string]struct{}{commandName: {}}
}

func (s *resourceNameSet) Insert(name string) {
	(*s)[name] = struct{}{}
}

func (s resourceNameSet) Contains(name string) bool {
	_, ok := (s)[name]
	return ok
}

func (s resourceNameSet) Size() int {
	return len(s)
}
