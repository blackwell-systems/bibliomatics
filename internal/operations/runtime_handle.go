package operations

// runtimeHandle is a typed internal projection of an exact, persisted
// runtime identity. Docker's v1 wire fields remain unchanged. Explicit
// profiles also persist backend kind and pin the scope in registration.
// New runtime kinds require reviewed encoding and reconciliation rules.
type runtimeHandle struct {
	Kind        string
	ScopeSHA256 string
	Name        string
	ID          string
}

func effectiveBackendKind(kind string) string {
	if kind == "" {
		return "docker"
	}
	return kind
}

func validRegisteredRuntime(kind, scope string) bool {
	return kind == "" && scope == "" || (kind == "docker" || kind == "podman") && digestPattern.MatchString(scope)
}

func runtimeMatchesRegistration(j Job, r Registration) bool {
	return j.BackendKind == r.BackendKind &&
		(r.BackendKind == "" || j.DaemonSHA256 == "" || j.DaemonSHA256 == r.RuntimeScope)
}

func (j Job) runtimeHandle() (runtimeHandle, error) {
	kind := effectiveBackendKind(j.BackendKind)
	if (kind != "docker" && kind != "podman") || !jobIDPattern.MatchString(j.ID) || j.ExecutionName != "booktool-job-"+j.ID ||
		!digestPattern.MatchString(j.ContainerID) || !digestPattern.MatchString(j.DaemonSHA256) {
		return runtimeHandle{}, ErrQuarantined
	}
	return runtimeHandle{Kind: kind, ScopeSHA256: j.DaemonSHA256, Name: j.ExecutionName, ID: j.ContainerID}, nil
}
