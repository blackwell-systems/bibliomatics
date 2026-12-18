//go:build !linux && !darwin

package cache

import "errors"

func startSleeper(string, bool) error { return errors.New("unsupported") }
func startIntermediate(string) error  { return errors.New("unsupported") }
func processAlive(int) bool           { return false }
func killProcess(int)                 {}
