//go:build !unix

package discord

// Directory fsync is not portable to Windows. File contents are flushed before
// replacement, but power-loss durability depends on the operating system.
func syncOwnershipDirectory(string) error {
	return nil
}
