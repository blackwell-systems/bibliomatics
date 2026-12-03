//go:build !linux

package operations

func selectPodmanBackend(parserProfile) parserBackend {
	return nil
}
