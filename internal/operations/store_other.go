//go:build !linux

package operations

import "os"

func privateDirectory(os.FileInfo) bool { return false }
func privateFile(os.FileInfo) bool      { return false }

func verifyStoreStorage(string, *storageEnvelope, bool) error { return ErrBackendUnavailable }

func verifyStorageDemand(string, *storageEnvelope, uint64, uint64) error {
	return ErrBackendUnavailable
}

func verifySupervisor(required bool) error {
	if required {
		return ErrBackendUnavailable
	}
	return nil
}

func acquireStoreLock(string, bool) (*os.File, error) {
	return nil, ErrBackendUnavailable
}

func dedicatedStoreEnvelope(string) (*storageEnvelope, error) { return nil, ErrBackendUnavailable }

func bindPostgresLocalOwner(string, *os.File, string) (string, error) {
	return "", ErrBackendUnavailable
}

func bindPostgresLocalOwnerAt(string, *os.File, string, string) (string, error) {
	return "", ErrBackendUnavailable
}
