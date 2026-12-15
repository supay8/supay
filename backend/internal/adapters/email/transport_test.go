package emailprovider

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
)

type smtpObservation struct {
	commands       []string
	payload        []byte
	credentialsTLS bool
	err            error
}
type smtpFixture struct {
	address   string
	roots     *x509.CertPool
	done      chan smtpObservation
	connected chan struct{}
}
type smtpFixtureOptions struct{ implicit, noTLS, rejectAuth, failQuit, stallGreeting bool }

func smtpTestServer(t *testing.T, options smtpFixtureOptions) *smtpFixture {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: AzureSMTPHost}, DNSNames: []string{AzureSMTPHost, "smtp.example.test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(parsed)
	tlsConfig := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	fixture := &smtpFixture{address: listener.Addr().String(), roots: roots, done: make(chan smtpObservation, 1), connected: make(chan struct{})}
	go func() {
		result := smtpObservation{}
		defer func() { fixture.done <- result }()
		conn, err := listener.Accept()
		if err != nil {
			result.err = err
			return
		}
		defer conn.Close()
		close(fixture.connected)
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		if options.stallGreeting {
			_, _ = conn.Read(make([]byte, 1))
			return
		}
		encrypted := false
		if options.implicit {
			secure := tls.Server(conn, tlsConfig)
			if err := secure.Handshake(); err != nil {
				result.err = err
				return
			}
			conn = secure
			encrypted = true
		}
		wire := textproto.NewConn(conn)
		_ = wire.PrintfLine("220 local SMTP fixture")
		for {
			line, err := wire.ReadLine()
			if err != nil {
				if !errors.Is(err, io.EOF) {
					result.err = err
				}
				return
			}
			fields := strings.Fields(line)
			if len(fields) == 0 {
				return
			}
			command := strings.ToUpper(fields[0])
			result.commands = append(result.commands, command)
			switch command {
			case "EHLO", "HELO":
				_ = wire.PrintfLine("250-fixture")
				if !encrypted && !options.noTLS {
					_ = wire.PrintfLine("250-STARTTLS")
				}
				_ = wire.PrintfLine("250 AUTH LOGIN PLAIN")
			case "STARTTLS":
				_ = wire.PrintfLine("220 ready for TLS")
				secure := tls.Server(conn, tlsConfig)
				if err := secure.Handshake(); err != nil {
					result.err = err
					return
				}
				conn = secure
				wire = textproto.NewConn(conn)
				encrypted = true
			case "AUTH":
				result.commands = append(result.commands, "AUTH "+fields[1])
				result.credentialsTLS = encrypted
				var username, password string
				if fields[1] == "LOGIN" {
					encoded := ""
					if len(fields) > 2 {
						encoded = fields[2]
					} else {
						_ = wire.PrintfLine("334 VXNlcm5hbWU6")
						encoded, err = wire.ReadLine()
						if err != nil {
							result.err = err
							return
						}
					}
					value, _ := base64.StdEncoding.DecodeString(encoded)
					username = string(value)
					_ = wire.PrintfLine("334 UGFzc3dvcmQ6")
					encoded, err = wire.ReadLine()
					if err != nil {
						result.err = err
						return
					}
					value, _ = base64.StdEncoding.DecodeString(encoded)
					password = string(value)
				} else {
					encoded := ""
					if len(fields) > 2 {
						encoded = fields[2]
					} else {
						_ = wire.PrintfLine("334 ")
						encoded, _ = wire.ReadLine()
					}
					value, _ := base64.StdEncoding.DecodeString(encoded)
					parts := strings.Split(string(value), "\x00")
					if len(parts) == 3 {
						username, password = parts[1], parts[2]
					}
				}
				if options.rejectAuth || username != "smtp-user" || password != "smtp-secret" {
					_ = wire.PrintfLine("535 authentication failed")
				} else {
					_ = wire.PrintfLine("235 authenticated")
				}
			case "MAIL", "RCPT", "NOOP", "RSET":
				_ = wire.PrintfLine("250 OK")
			case "DATA":
				_ = wire.PrintfLine("354 send mail")
				result.payload, err = wire.ReadDotBytes()
				if err != nil {
					result.err = err
					return
				}
				_ = wire.PrintfLine("250 accepted")
			case "QUIT":
				if !options.failQuit {
					_ = wire.PrintfLine("221 bye")
				}
				return
			default:
				_ = wire.PrintfLine("500 unsupported")
			}
		}
	}()
	return fixture
}

func (f *smtpFixture) connect(ctx context.Context, network, _ string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, network, f.address)
}
func (f *smtpFixture) observe(t *testing.T) smtpObservation {
	t.Helper()
	select {
	case got := <-f.done:
		return got
	case <-time.After(6 * time.Second):
		t.Fatal("SMTP fixture did not finish")
		return smtpObservation{}
	}
}

func TestAzureProviderSendsLOGINOverTLSWithInvoiceAttachments(t *testing.T) {
	for _, quitFails := range []bool{false, true} {
		fixture := smtpTestServer(t, smtpFixtureOptions{failQuit: quitFails})
		provider, err := NewAzure(SMTPConfig{Username: "smtp-user", Password: "smtp-secret", From: "billing@example.com"})
		if err != nil {
			t.Fatal(err)
		}
		provider.smtp.dialContext = fixture.connect
		provider.smtp.tlsConfig.RootCAs = fixture.roots
		message := domain.EmailMessage{To: "customer@example.com", Subject: "Factura N° 42", Text: "Su factura", HTML: "<p>Su factura</p>", Attachments: []domain.EmailAttachment{{Filename: "factura.pdf", ContentType: "application/pdf", Data: []byte("%PDF-test")}, {Filename: "factura.xml", ContentType: "application/xml", Data: []byte("<factura/>")}}}
		if err := provider.Send(context.Background(), message); err != nil {
			t.Fatal(err)
		}
		observed := fixture.observe(t)
		if observed.err != nil {
			t.Fatal(observed.err)
		}
		if !observed.credentialsTLS || !containsCommand(observed.commands, "AUTH LOGIN") {
			t.Fatalf("authentication=%v tls=%v", observed.commands, observed.credentialsTLS)
		}
		verifyInvoiceMIME(t, observed.payload)
	}
}

func verifyInvoiceMIME(t *testing.T, payload []byte) {
	t.Helper()
	message, err := mail.ReadMessage(bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	if message.Header.Get("Message-ID") == "" || message.Header.Get("Date") == "" {
		t.Fatal("required mail headers missing")
	}
	expected := map[string]string{"factura.pdf": "%PDF-test", "factura.xml": "<factura/>"}
	var walk func(string, io.Reader)
	walk = func(contentType string, body io.Reader) {
		media, params, err := mime.ParseMediaType(contentType)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(media, "multipart/") {
			return
		}
		parts := multipart.NewReader(body, params["boundary"])
		for {
			part, err := parts.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if name := part.FileName(); name != "" {
				data, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, part))
				if err != nil {
					t.Fatal(err)
				}
				want, ok := expected[name]
				if !ok || string(data) != want {
					t.Fatalf("attachment=%s content=%s", name, data)
				}
				delete(expected, name)
			} else {
				walk(part.Header.Get("Content-Type"), part)
			}
		}
	}
	walk(message.Header.Get("Content-Type"), message.Body)
	if len(expected) != 0 {
		t.Fatalf("missing attachments: %v", expected)
	}
	for _, line := range bytes.Split(payload, []byte("\n")) {
		if len(line) > 999 {
			t.Fatal("MIME line exceeds SMTP limit")
		}
	}
}

func containsCommand(commands []string, want string) bool {
	for _, command := range commands {
		if command == want {
			return true
		}
	}
	return false
}

func TestSMTPAlternativeSupportsPLAINAndImplicitTLS(t *testing.T) {
	fixture := smtpTestServer(t, smtpFixtureOptions{implicit: true})
	provider, err := New(Config{Provider: SMTP, SMTP: SMTPConfig{Host: "smtp.example.test", Port: 465, Username: "smtp-user", Password: "smtp-secret", From: "billing@example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	smtp := provider.(*SMTPProvider)
	smtp.dialContext = fixture.connect
	smtp.tlsConfig.RootCAs = fixture.roots
	if err := smtp.Send(context.Background(), domain.EmailMessage{To: "customer@example.com", Text: "test"}); err != nil {
		t.Fatal(err)
	}
	observed := fixture.observe(t)
	if !observed.credentialsTLS || !containsCommand(observed.commands, "AUTH PLAIN") {
		t.Fatalf("authentication=%v", observed.commands)
	}
}

func TestAzureNeverSendsCredentialsWithoutTrustedTLS(t *testing.T) {
	for _, noTLS := range []bool{false, true} {
		fixture := smtpTestServer(t, smtpFixtureOptions{noTLS: noTLS})
		provider, err := NewAzure(SMTPConfig{Username: "smtp-user", Password: "smtp-secret", From: "billing@example.com"})
		if err != nil {
			t.Fatal(err)
		}
		provider.smtp.dialContext = fixture.connect // intentionally do not trust fixture CA
		if err := provider.Send(context.Background(), domain.EmailMessage{To: "customer@example.com"}); err == nil {
			t.Fatal("untrusted or absent TLS accepted")
		}
		observed := fixture.observe(t)
		if containsCommand(observed.commands, "AUTH") {
			t.Fatal("credentials sent without trusted TLS")
		}
	}
}

func TestRejectedAzureAuthenticationDoesNotTryAnotherMechanism(t *testing.T) {
	fixture := smtpTestServer(t, smtpFixtureOptions{rejectAuth: true})
	provider, _ := NewAzure(SMTPConfig{Username: "smtp-user", Password: "smtp-secret", From: "billing@example.com"})
	provider.smtp.dialContext = fixture.connect
	provider.smtp.tlsConfig.RootCAs = fixture.roots
	if err := provider.Send(context.Background(), domain.EmailMessage{To: "customer@example.com"}); err == nil {
		t.Fatal("rejected authentication accepted")
	}
	observed := fixture.observe(t)
	if containsCommand(observed.commands, "AUTH PLAIN") || containsCommand(observed.commands, "DATA") {
		t.Fatal("retried authentication or delivered despite rejection")
	}
}

func TestSMTPInFlightCancellationClosesConnection(t *testing.T) {
	fixture := smtpTestServer(t, smtpFixtureOptions{stallGreeting: true})
	provider, _ := NewSMTP(SMTPConfig{Host: "smtp.example.test", Port: 587, From: "billing@example.com", Timeout: 30 * time.Second})
	provider.dialContext = fixture.connect
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- provider.Send(ctx, domain.EmailMessage{To: "customer@example.com"}) }()
	<-fixture.connected
	cancel()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("cancelled send succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled SMTP operation did not stop")
	}
	fixture.observe(t)
}
