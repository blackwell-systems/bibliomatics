//go:build !linux

package operations

import "context"

func InspectPodmanOperator(context.Context, PodmanPreflightConfig) (PodmanPreflightReport, error) {
	return PodmanPreflightReport{}, ErrBackendUnavailable
}
