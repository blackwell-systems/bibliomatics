//go:build !linux

package cache

// Only Linux has a child subreaper; elsewhere a descendant that leaves its
// process group (for example a browser launched with setsid) escapes.
func enableSubreaper() bool { return false }

func sweepOrphans() int { return 0 }
