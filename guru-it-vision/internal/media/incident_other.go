//go:build !windows

package media

// killWithParent is only needed on Windows, the only system the incident watch runs on.
func killWithParent(int) {}
