// SPDX-License-Identifier: Apache-2.0

//go:build !linux && !darwin && !windows

package ostrash

func move(string) error { return ErrUnavailable }
