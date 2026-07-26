//go:build darwin

package certificate

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

func userKeychain() (string, error) {
	output, err := exec.Command("security", "default-keychain", "-d", "user").Output()
	if err != nil {
		return "", fmt.Errorf("读取用户钥匙串失败: %w", err)
	}
	path := strings.Trim(strings.TrimSpace(string(output)), `"`)
	if path == "" {
		return "", errors.New("没有找到用户默认钥匙串")
	}
	return path, nil
}

func fetchCertificates() ([]Certificate, error) {
	cmd := exec.Command("security", "find-certificate", "-a")
	output, err2 := cmd.Output()
	if err2 != nil {
		return nil, errors.New(fmt.Sprintf("获取证书时发生错误，%v\n", err2.Error()))
	}
	var certificates []Certificate
	lines := strings.Split(string(output), "\n")
	for i := 0; i < len(lines)-1; i += 13 {
		if lines[i] == "" {
			continue
		}
		// if i > len(lines)-1 {
		// 	continue
		// }
		cenc := lines[i+5]
		ctyp := lines[i+6]
		hpky := lines[i+7]
		labl := lines[i+9]
		subj := lines[i+12]
		re := regexp.MustCompile(`="([^"]{1,})"`)
		// 找到匹配的字符串
		matches := re.FindStringSubmatch(labl)
		if len(matches) < 1 {
			continue
		}
		label := matches[1]
		certificates = append(certificates, Certificate{
			Thumbprint: "",
			Subject: CertificateSubject{
				CN: label,
				OU: cenc,
				O:  ctyp,
				L:  hpky,
				S:  subj,
				C:  cenc,
			},
		})
	}
	return certificates, nil
}

func installCertificate(cert_data []byte) error {
	cert_file, err := os.CreateTemp("", "wx-channels-local-ca-*.cer")
	if err != nil {
		return errors.New(fmt.Sprintf("没有创建证书的权限，%v\n", err.Error()))
	}
	defer os.Remove(cert_file.Name())
	if _, err := cert_file.Write(cert_data); err != nil {
		return errors.New(fmt.Sprintf("获取证书失败，%v\n", err.Error()))
	}
	if err := cert_file.Close(); err != nil {
		return errors.New(fmt.Sprintf("生成证书失败，%v\n", err.Error()))
	}
	keychain, err := userKeychain()
	if err != nil {
		return err
	}
	ps := exec.Command("security", "add-trusted-cert", "-r", "trustRoot", "-k", keychain, cert_file.Name())
	output, err2 := ps.CombinedOutput()
	if err2 != nil {
		return errors.New(fmt.Sprintf("安装证书时发生错误，%v\n", string(output)))
	}
	return nil
}

func isCertificateInstalled(certData []byte) (bool, error) {
	target, err := parseCertificate(certData)
	if err != nil {
		return false, err
	}
	keychain, err := userKeychain()
	if err != nil {
		return false, err
	}
	output, err := exec.Command(
		"security", "find-certificate", "-a", "-c", target.Subject.CommonName,
		"-p", keychain,
	).Output()
	if err != nil {
		if _, ok := err.(*exec.ExitError); ok {
			return false, nil
		}
		return false, err
	}
	for rest := output; len(rest) > 0; {
		block, next := pem.Decode(rest)
		if block == nil {
			break
		}
		rest = next
		if block.Type == "CERTIFICATE" && bytes.Equal(block.Bytes, target.Raw) {
			return true, nil
		}
	}
	return false, nil
}

func removeStaleCertificates(name string, keepCertData []byte) error {
	keep, err := parseCertificate(keepCertData)
	if err != nil {
		return err
	}
	keychain, err := userKeychain()
	if err != nil {
		return err
	}
	output, err := exec.Command("security", "find-certificate", "-a", "-c", name, "-p", keychain).Output()
	if err != nil {
		if _, ok := err.(*exec.ExitError); ok {
			return nil
		}
		return err
	}
	for rest := output; len(rest) > 0; {
		block, next := pem.Decode(rest)
		if block == nil {
			break
		}
		rest = next
		if block.Type != "CERTIFICATE" || bytes.Equal(block.Bytes, keep.Raw) {
			continue
		}
		sum := sha256.Sum256(block.Bytes)
		hash := strings.ToUpper(hex.EncodeToString(sum[:]))
		if deleteOutput, deleteErr := exec.Command(
			"security", "delete-certificate", "-t", "-Z", hash, keychain,
		).CombinedOutput(); deleteErr != nil {
			return fmt.Errorf("删除过期证书失败: %s", strings.TrimSpace(string(deleteOutput)))
		}
	}
	return nil
}

func uninstallCertificate(certificate_name string) error {
	keychain, err := userKeychain()
	if err != nil {
		return err
	}
	ps := exec.Command("security", "delete-certificate", "-t", "-c", certificate_name, keychain)
	output, err2 := ps.CombinedOutput()
	if err2 != nil {
		return errors.New(fmt.Sprintf("删除证书时发生错误，%v\n", string(output)))
	}
	return nil
}
