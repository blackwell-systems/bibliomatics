package driver

import "syscall"

// dieWithParent does nothing on darwin, which has no parent-death signal.
// A browser whose bibliomatics process is killed outright is expected to
// exit when its DevTools pipe closes (not verified by this package);
// otherwise the #49 scheduler's descendant tracking or the user stops it.
func dieWithParent(*syscall.SysProcAttr) {}
