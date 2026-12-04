//go:build !windows

package policy

// NewSystemProvider returns a read-only Provider on non-Windows hosts that reads
// only DefaultPolicyFilePath().
func NewSystemProvider() Provider {
	return systemProvider{
		filePath: DefaultPolicyFilePath(),
	}
}
