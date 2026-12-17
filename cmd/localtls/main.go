// Command localtls creates a local CA and server certificate for Beauty Hub.
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"flag"
	"fmt"
	"log"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

func main() {
	out := flag.String("out", "local-tls", "new directory for local HTTPS files")
	flag.Parse()
	if err := generate(*out); err != nil {
		log.Fatal(err)
	}
}

func generate(out string) error {
	addresses := []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}
	interfaces, err := net.Interfaces()
	if err != nil {
		return err
	}
	for _, adapter := range interfaces {
		if adapter.Flags&net.FlagUp == 0 || adapter.Flags&net.FlagLoopback != 0 {
			continue
		}
		assigned, err := adapter.Addrs()
		if err != nil {
			return err
		}
		for _, address := range assigned {
			ip, _, err := net.ParseCIDR(address.String())
			if err == nil && ip.IsPrivate() && ip.To4() != nil {
				addresses = append(addresses, ip)
			}
		}
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	caSerial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return err
	}
	serverSerial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return err
	}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serverKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	now := time.Now()
	ca := &x509.Certificate{
		SerialNumber: caSerial, Subject: pkix.Name{CommonName: "Beauty Hub Local Development CA"},
		NotBefore: now.Add(-5 * time.Minute), NotAfter: now.AddDate(2, 0, 0),
		IsCA: true, BasicConstraintsValid: true, MaxPathLenZero: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	leaf := &x509.Certificate{
		SerialNumber: serverSerial, Subject: pkix.Name{CommonName: "Beauty Hub Local HTTPS"},
		NotBefore: ca.NotBefore, NotAfter: now.AddDate(1, 0, 0),
		DNSNames: []string{"localhost"}, IPAddresses: addresses,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, ca, &serverKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(serverKey)
	if err != nil {
		return err
	}
	// Do not save the CA signing key. A replacement certificate requires a new CA.
	if err := os.Mkdir(out, 0700); err != nil {
		return fmt.Errorf("create a new certificate directory: %w", err)
	}
	if err := os.WriteFile(filepath.Join(out, "beauty-hub-local-ca.cer"), caDER, 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "server.pem"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER}), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "server.key"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0600); err != nil {
		return err
	}
	fmt.Printf("Trust %s on each development device.\n", filepath.Join(out, "beauty-hub-local-ca.cer"))
	for _, ip := range addresses {
		fmt.Println("https://" + net.JoinHostPort(ip.String(), "4200") + "/")
	}
	return nil
}
