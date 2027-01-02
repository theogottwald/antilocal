//go:build windows

package version

import (
	"bytes"
	"crypto/x509"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"syscall"
	"unsafe"
)

const (
	wtdUINone               = 2
	wtdRevokeWholeChain     = 1
	wtdChoiceFile           = 1
	wtdStateActionVerify    = 1
	wtdStateActionClose     = 2
	wtdRevocationCheckChain = 0x00000040
	wtdLifetimeSigningFlag  = 0x00000800

	certQueryObjectFile                  = 1
	certQueryContentFlagPKCS7SignedEmbed = 1 << 10
	certQueryFormatFlagBinary            = 1 << 1
	cmsgSignerInfoParam                  = 6
)

var (
	modWintrust = syscall.NewLazyDLL("wintrust.dll")
	modCrypt32  = syscall.NewLazyDLL("crypt32.dll")

	procWinVerifyTrust   = modWintrust.NewProc("WinVerifyTrust")
	procCryptQueryObject = modCrypt32.NewProc("CryptQueryObject")
	procCryptMsgGetParam = modCrypt32.NewProc("CryptMsgGetParam")
	procCryptMsgClose    = modCrypt32.NewProc("CryptMsgClose")

	winTrustActionGenericVerifyV2 = winGUID{
		Data1: 0x00AAC56B,
		Data2: 0xCD44,
		Data3: 0x11D0,
		Data4: [8]byte{0x8C, 0xC2, 0x00, 0xC0, 0x4F, 0xC2, 0x95, 0xEE},
	}
)

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type winTrustFileInfo struct {
	cbStruct       uint32
	pcwszFilePath  *uint16
	hFile          uintptr
	pgKnownSubject *winGUID
}

type winTrustData struct {
	cbStruct            uint32
	pPolicyCallbackData uintptr
	pSIPClientData      uintptr
	dwUIChoice          uint32
	fdwRevocationChecks uint32
	dwUnionChoice       uint32
	pFile               *winTrustFileInfo
	dwStateAction       uint32
	hWVTStateData       uintptr
	pwszURLReference    *uint16
	dwProvFlags         uint32
	dwUIContext         uint32
	pSignatureSettings  uintptr
}

type cryptoBlob struct {
	cbData uint32
	pbData uintptr
}

type cmsgSignerInfoHeader struct {
	dwVersion    uint32
	issuer       cryptoBlob
	serialNumber cryptoBlob
}

// VerifyBinarySignature verifies that binaryPath carries a valid, OS-trusted
// Windows Authenticode signature issued to the expected AntiLocal publisher
// (ExpectedSignerCN / ExpectedSignerCountry). Any unsigned, tampered, revoked,
// untrusted, or differently-signed executable is rejected.
func VerifyBinarySignature(binaryPath string) error {
	if strings.TrimSpace(binaryPath) == "" {
		return errors.New("authenticode verification failed: empty binary path")
	}
	pathPtr, err := syscall.UTF16PtrFromString(binaryPath)
	if err != nil {
		return fmt.Errorf("authenticode verification failed: invalid path: %w", err)
	}

	if err := winVerifyTrustFile(pathPtr); err != nil {
		return err
	}

	cert, err := extractEmbeddedSignerCert(pathPtr)
	if err != nil {
		return err
	}

	if !slices.Contains(cert.ExtKeyUsage, x509.ExtKeyUsageCodeSigning) {
		return fmt.Errorf("authenticode verification failed: signer certificate %q lacks Code Signing EKU", cert.Subject.CommonName)
	}
	if wantCN := strings.TrimSpace(ExpectedSignerCN); wantCN != "" {
		if !strings.EqualFold(strings.TrimSpace(cert.Subject.CommonName), wantCN) {
			return fmt.Errorf("authenticode verification failed: untrusted publisher %q (expected %q)", cert.Subject.CommonName, wantCN)
		}
	}
	if wantCountry := strings.TrimSpace(ExpectedSignerCountry); wantCountry != "" {
		matched := false
		for _, c := range cert.Subject.Country {
			if strings.EqualFold(strings.TrimSpace(c), wantCountry) {
				matched = true
				break
			}
		}
		if !matched {
			return fmt.Errorf("authenticode verification failed: untrusted publisher country %v (expected %q)", cert.Subject.Country, wantCountry)
		}
	}
	return nil
}

func winVerifyTrustFile(pathPtr *uint16) error {
	fileInfo := winTrustFileInfo{
		cbStruct:      uint32(unsafe.Sizeof(winTrustFileInfo{})),
		pcwszFilePath: pathPtr,
	}
	trustData := winTrustData{
		cbStruct:            uint32(unsafe.Sizeof(winTrustData{})),
		dwUIChoice:          wtdUINone,
		fdwRevocationChecks: wtdRevokeWholeChain,
		dwUnionChoice:       wtdChoiceFile,
		pFile:               &fileInfo,
		dwStateAction:       wtdStateActionVerify,
		dwProvFlags:         wtdRevocationCheckChain | wtdLifetimeSigningFlag,
	}
	action := winTrustActionGenericVerifyV2

	r1, _, _ := procWinVerifyTrust.Call(
		0,
		uintptr(unsafe.Pointer(&action)),
		uintptr(unsafe.Pointer(&trustData)),
	)
	trustData.dwStateAction = wtdStateActionClose
	_, _, _ = procWinVerifyTrust.Call(
		0,
		uintptr(unsafe.Pointer(&action)),
		uintptr(unsafe.Pointer(&trustData)),
	)

	status := uint32(r1)
	if status != 0 {
		return fmt.Errorf("authenticode verification rejected binary (%s, status=0x%08X)", describeWinTrustError(status), status)
	}
	return nil
}

func describeWinTrustError(code uint32) string {
	switch code {
	case 0x800B0003:
		return "TRUST_E_SUBJECT_FORM_UNKNOWN (not a valid signed Windows executable)"
	case 0x800B0100:
		return "TRUST_E_NOSIGNATURE (binary is not digitally signed)"
	case 0x80096010:
		return "TRUST_E_BAD_DIGEST (binary was tampered with or corrupted)"
	case 0x800B0109:
		return "CERT_E_UNTRUSTEDROOT (untrusted certificate authority)"
	case 0x800B010C:
		return "CERT_E_REVOKED (certificate revoked)"
	case 0x800B0101:
		return "CERT_E_EXPIRED (certificate expired)"
	case 0x800B0111:
		return "TRUST_E_EXPLICIT_DISTRUST (signer explicitly distrusted)"
	case 0x800B010E:
		return "CERT_E_REVOCATION_FAILURE (revocation check failed)"
	default:
		return "signature trust check failed"
	}
}

func blobSliceInBuf(buf []byte, blob cryptoBlob) ([]byte, error) {
	if blob.cbData == 0 || blob.pbData == 0 {
		return nil, errors.New("empty crypto blob")
	}
	base := uintptr(unsafe.Pointer(&buf[0]))
	if blob.pbData < base {
		return nil, errors.New("crypto blob pointer precedes buffer")
	}
	off := blob.pbData - base
	end := off + uintptr(blob.cbData)
	if end < off || end > uintptr(len(buf)) {
		return nil, errors.New("crypto blob exceeds buffer bounds")
	}
	return buf[off:end], nil
}

func extractEmbeddedSignerCert(pathPtr *uint16) (*x509.Certificate, error) {
	var hStore, hMsg uintptr
	ok, _, lastErr := procCryptQueryObject.Call(
		certQueryObjectFile,
		uintptr(unsafe.Pointer(pathPtr)),
		certQueryContentFlagPKCS7SignedEmbed,
		certQueryFormatFlagBinary,
		0,
		0,
		0,
		0,
		uintptr(unsafe.Pointer(&hStore)),
		uintptr(unsafe.Pointer(&hMsg)),
		0,
	)
	if ok == 0 {
		return nil, fmt.Errorf("authenticode verification failed: CryptQueryObject: %w", lastErr)
	}
	defer func() {
		if hMsg != 0 {
			_, _, _ = procCryptMsgClose.Call(hMsg)
		}
		if hStore != 0 {
			_ = syscall.CertCloseStore(syscall.Handle(hStore), 0)
		}
	}()

	var signerInfoSize uint32
	ok, _, lastErr = procCryptMsgGetParam.Call(
		hMsg,
		cmsgSignerInfoParam,
		0,
		0,
		uintptr(unsafe.Pointer(&signerInfoSize)),
	)
	if ok == 0 || signerInfoSize < uint32(unsafe.Sizeof(cmsgSignerInfoHeader{})) {
		return nil, fmt.Errorf("authenticode verification failed: read signer info size: %w", lastErr)
	}

	buf := make([]byte, signerInfoSize)
	ok, _, lastErr = procCryptMsgGetParam.Call(
		hMsg,
		cmsgSignerInfoParam,
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&signerInfoSize)),
	)
	if ok == 0 {
		return nil, fmt.Errorf("authenticode verification failed: read signer info: %w", lastErr)
	}

	signerHdr := (*cmsgSignerInfoHeader)(unsafe.Pointer(&buf[0]))
	wantIssuer, err := blobSliceInBuf(buf, signerHdr.issuer)
	if err != nil {
		return nil, fmt.Errorf("authenticode verification failed: signer issuer blob: %w", err)
	}
	serialLE, err := blobSliceInBuf(buf, signerHdr.serialNumber)
	if err != nil {
		return nil, fmt.Errorf("authenticode verification failed: signer serial blob: %w", err)
	}
	serialBE := make([]byte, len(serialLE))
	for i := range serialLE {
		serialBE[len(serialLE)-1-i] = serialLE[i]
	}
	wantSerial := new(big.Int).SetBytes(serialBE)

	var prev *syscall.CertContext
	for {
		ctx, enumErr := syscall.CertEnumCertificatesInStore(syscall.Handle(hStore), prev)
		if ctx == nil || enumErr != nil {
			break
		}
		prev = ctx
		if ctx.EncodedCert == nil || ctx.Length == 0 {
			continue
		}
		der := make([]byte, ctx.Length)
		copy(der, unsafe.Slice(ctx.EncodedCert, ctx.Length))
		cert, parseErr := x509.ParseCertificate(der)
		if parseErr != nil {
			continue
		}
		if bytes.Equal(cert.RawIssuer, wantIssuer) && cert.SerialNumber != nil && cert.SerialNumber.Cmp(wantSerial) == 0 {
			_ = syscall.CertFreeCertificateContext(ctx)
			return cert, nil
		}
	}
	return nil, errors.New("authenticode verification failed: signer certificate not found in embedded signature store")
}
