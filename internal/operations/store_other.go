//go:build !linux

package operations

import "os"

func privateDirectory(os.FileInfo) bool { return false }
func privateFile(os.FileInfo) bool      { return false }

func verifyStoreStorage(string, *storageEnvelope, bool) error { return ErrBackendUnavailable }

func acquireStoreLock(string, bool) (*os.File, error) {
	return nil, ErrBackendUnavailable
}
