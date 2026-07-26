package certificate

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

type CertFileAndKeyFile struct {
	Name        string
	Cert        []byte
	PrivateKey  []byte
	Fingerprint string
	NotAfter    time.Time
	Renewed     bool
}

type LocalCAOptions struct {
	Directory   string
	Name        string
	Validity    time.Duration
	RenewBefore time.Duration
	Now         time.Time
}

type CertificateSubject struct {
	// label
	CN string
	// cenc
	OU string
	// hpky
	O string
	// hpky
	L string
	// subj
	S string
	// cenc
	C string
}
type Certificate struct {
	Thumbprint string
	Subject    CertificateSubject
}

// 获取所有证书
func FetchCertificates() ([]Certificate, error) {
	return fetchCertificates()
}

// 根据名称检查是否存在指定证书
func CheckHasCertificate(cert_name string) (bool, error) {
	certificates, err := fetchCertificates()
	if err != nil {
		return false, err
	}
	for _, cert := range certificates {
		if cert.Subject.CN == cert_name {
			return true, nil
		}
	}
	return false, nil
}

// 安装指定证书
func InstallCertificate(cert_data []byte) error {
	return installCertificate(cert_data)
}

// IsCertificateInstalled reports whether the exact certificate is trusted.
// Matching only by common name is unsafe after a local CA is renewed.
func IsCertificateInstalled(certData []byte) (bool, error) {
	return isCertificateInstalled(certData)
}

// EnsureCertificateTrusted installs the exact certificate when needed and
// removes stale certificates with the same name only after the new trust is
// verified.
func EnsureCertificateTrusted(name string, certData []byte) error {
	installed, err := isCertificateInstalled(certData)
	if err != nil {
		return err
	}
	if !installed {
		if err := installCertificate(certData); err != nil {
			return err
		}
		installed, err = isCertificateInstalled(certData)
		if err != nil {
			return err
		}
		if !installed {
			return errors.New("certificate installation could not be verified")
		}
	}
	return removeStaleCertificates(name, certData)
}

// 卸载指定证书
func UninstallCertificate(name string) error {
	return uninstallCertificate(name)
}

func EnsureLocalCA(opts LocalCAOptions) (*CertFileAndKeyFile, error) {
	if opts.Directory == "" {
		return nil, errors.New("certificate directory is required")
	}
	if opts.Name == "" {
		opts.Name = "wx_channels_download Local CA"
	}
	if opts.Validity <= 0 {
		opts.Validity = 397 * 24 * time.Hour
	}
	if opts.RenewBefore <= 0 {
		opts.RenewBefore = 30 * 24 * time.Hour
	}
	if opts.Now.IsZero() {
		opts.Now = time.Now()
	}

	certPath := filepath.Join(opts.Directory, "local-ca.pem")
	keyPath := filepath.Join(opts.Directory, "local-ca-key.pem")
	if cert, err := loadLocalCA(certPath, keyPath, opts.Name); err == nil {
		if cert.NotAfter.After(opts.Now.Add(opts.RenewBefore)) {
			return cert, nil
		}
	}

	if err := os.MkdirAll(opts.Directory, 0700); err != nil {
		return nil, fmt.Errorf("create certificate directory: %w", err)
	}
	certPEM, keyPEM, parsed, err := generateLocalCA(opts.Name, opts.Validity, opts.Now)
	if err != nil {
		return nil, err
	}
	if err := writeAtomic(keyPath, keyPEM, 0600); err != nil {
		return nil, fmt.Errorf("write private key: %w", err)
	}
	if err := writeAtomic(certPath, certPEM, 0644); err != nil {
		return nil, fmt.Errorf("write certificate: %w", err)
	}
	return certFile(opts.Name, certPEM, keyPEM, parsed, true), nil
}

func loadLocalCA(certPath, keyPath, name string) (*CertFileAndKeyFile, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, err
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}
	parsed, err := parseCertificate(certPEM)
	if err != nil {
		return nil, err
	}
	if parsed.Subject.CommonName != name || !parsed.IsCA {
		return nil, errors.New("local certificate identity is invalid")
	}
	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return nil, errors.New("local private key is invalid")
	}
	key, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		return nil, err
	}
	rsaKey, ok := key.(*rsa.PrivateKey)
	if !ok || !bytes.Equal(parsed.RawSubjectPublicKeyInfo, publicKeyInfo(&rsaKey.PublicKey)) {
		return nil, errors.New("local certificate and private key do not match")
	}
	return certFile(name, certPEM, keyPEM, parsed, false), nil
}

// LoadCA validates an explicitly configured certificate and private key.
func LoadCA(name string, certPEM, keyPEM []byte) (*CertFileAndKeyFile, error) {
	if name == "" {
		return nil, errors.New("certificate name is required")
	}
	parsed, err := parseCertificate(certPEM)
	if err != nil {
		return nil, err
	}
	if !parsed.IsCA {
		return nil, errors.New("configured certificate is not a CA")
	}
	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return nil, errors.New("configured private key is invalid")
	}
	keyAny, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := keyAny.(*rsa.PrivateKey)
	if !ok || !bytes.Equal(parsed.RawSubjectPublicKeyInfo, publicKeyInfo(&key.PublicKey)) {
		return nil, errors.New("configured certificate and private key do not match")
	}
	return certFile(name, certPEM, keyPEM, parsed, false), nil
}

func generateLocalCA(name string, validity time.Duration, now time.Time) ([]byte, []byte, *x509.Certificate, error) {
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("generate private key: %w", err)
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("generate serial number: %w", err)
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: name, Organization: []string{"Local device only"}},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.Add(validity),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("create certificate: %w", err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}),
		parsed, nil
}

func parseCertificate(certPEM []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, errors.New("invalid certificate PEM")
	}
	return x509.ParseCertificate(block.Bytes)
}

func certFile(name string, certPEM, keyPEM []byte, parsed *x509.Certificate, renewed bool) *CertFileAndKeyFile {
	sum := sha256.Sum256(parsed.Raw)
	return &CertFileAndKeyFile{
		Name:        name,
		Cert:        certPEM,
		PrivateKey:  keyPEM,
		Fingerprint: hex.EncodeToString(sum[:]),
		NotAfter:    parsed.NotAfter,
		Renewed:     renewed,
	}
}

func publicKeyInfo(key *rsa.PublicKey) []byte {
	der, _ := x509.MarshalPKIXPublicKey(key)
	return der
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
