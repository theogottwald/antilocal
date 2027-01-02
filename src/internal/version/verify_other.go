//go:build !windows

package version

// VerifyBinarySignature is a no-op on non-Windows platforms where Authenticode
// PE signatures do not apply (SHA-256 verification against the release checksum
// manifest still applies).
func VerifyBinarySignature(_ string) error {
	return nil
}
