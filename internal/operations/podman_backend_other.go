//go:build !linux

package operations

import "context"

func selectPodmanBackend(parserProfile) parserBackend {
	return nil
}

func newParallelPodmanBackend(parserProfile) parserBackend {
	return nil
}

func reconcileParallelPodman(context.Context, parserProfile, Config, storedState, string) (recoveryObservation, error) {
	return recoveryObservation{}, ErrBackendUnavailable
}
