//go:build !linux && !darwin

package cache

import "time"

var sampleInterval = time.Second

type descendantTracker struct{}

func trackDescendants(int) *descendantTracker { return &descendantTracker{} }

func (*descendantTracker) finish() map[int]string { return nil }

func stopRecorded(map[int]string) (int, []int) { return 0, nil }
