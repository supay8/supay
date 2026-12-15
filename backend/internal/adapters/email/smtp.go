package emailprovider

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/emersion/go-sasl"
)

type SMTPConfig struct {
	Host     string
	Port     int
	Auth     string
	Username string
	Password string
	From     string
	FromName string
	Timeout  time.Duration
}

func (c SMTPConfig) Validate() error {
	if strings.TrimSpace(c.Host) == "" || strings.ContainsAny(c.Host, "/\\\r\n\t ") || c.Port <= 0 || c.Port > 65535 {
		return errors.New("SMTP_HOST válido y SMTP_PORT entre 1 y 65535 son obligatorios")
	}
	if _, err := strictAddress(c.From); err != nil {
		return errors.New("EMAIL_FROM debe contener una dirección válida sin nombre ni headers")
	}
	if (c.Username == "") != (c.Password == "") {
		return errors.New("SMTP_USERNAME y SMTP_PASSWORD deben configurarse juntos")
	}
	switch c.Auth {
	case "", "auto", "plain", "login":
	default:
		return errors.New("SMTP_AUTH debe ser auto, plain o login")
	}
	return nil
}

type SMTPProvider struct {
	cfg       SMTPConfig
	tlsConfig *tls.Config
	// Tests can redirect the connection to a trusted local TLS SMTP fixture.
	dialContext func(context.Context, string, string) (net.Conn, error)
}

var _ ports.EmailProvider = (*SMTPProvider)(nil)

func NewSMTP(cfg SMTPConfig) (*SMTPProvider, error) {
	cfg.Host = strings.ToLower(strings.TrimSpace(cfg.Host))
	cfg.Auth = strings.ToLower(strings.TrimSpace(cfg.Auth))
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &SMTPProvider{cfg: cfg, tlsConfig: &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}}, nil
}

func (p *SMTPProvider) Send(parent context.Context, message domain.EmailMessage) error {
	payload, err := buildMIMEMessage(p.cfg, message)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, p.cfg.Timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	address := net.JoinHostPort(p.cfg.Host, fmt.Sprint(p.cfg.Port))
	dial := p.dialContext
	if dial == nil {
		dialer := &net.Dialer{Timeout: p.cfg.Timeout}
		dial = dialer.DialContext
	}
	conn, err := dial(ctx, "tcp", address)
	if err != nil {
		return err
	}
	defer conn.Close()
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopClose()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	wire := conn
	if p.cfg.Port == 465 {
		secured := tls.Client(conn, p.tlsConfig.Clone())
		if err := secured.HandshakeContext(ctx); err != nil {
			return err
		}
		wire = secured
	}
	client, err := smtp.NewClient(wire, p.cfg.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if p.cfg.Port != 465 {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("el servidor SMTP no ofrece STARTTLS obligatorio")
		}
		if err := client.StartTLS(p.tlsConfig.Clone()); err != nil {
			return err
		}
	}
	if p.cfg.Username != "" {
		_, advertised := client.Extension("AUTH")
		auth, err := selectAuth(p.cfg, advertised)
		if err != nil {
			return err
		}
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err := client.Mail(p.cfg.From); err != nil {
		return err
	}
	if err := client.Rcpt(message.To); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(payload); err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	// DATA acceptance is the delivery boundary. A failed QUIT after acceptance
	// must not request another email through Cloud Tasks.
	_ = client.Quit()
	return nil
}

func selectAuth(cfg SMTPConfig, advertised string) (smtp.Auth, error) {
	methods := strings.Fields(strings.ToUpper(advertised))
	supports := func(want string) bool {
		for _, method := range methods {
			if method == want {
				return true
			}
		}
		return false
	}
	method := cfg.Auth
	if method == "" || method == "auto" {
		switch {
		case supports("PLAIN"):
			method = "plain"
		case supports("LOGIN"):
			method = "login"
		default:
			return nil, errors.New("el servidor SMTP no ofrece PLAIN ni LOGIN; configure un provider compatible")
		}
	}
	switch {
	case method == "plain" && supports("PLAIN"):
		return smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host), nil
	case method == "login" && supports("LOGIN"):
		return &loginAuth{host: cfg.Host, client: sasl.NewLoginClient(cfg.Username, cfg.Password)}, nil
	default:
		return nil, fmt.Errorf("el servidor SMTP no ofrece el mecanismo configurado %s", method)
	}
}

func strictAddress(value string) (string, error) {
	if strings.ContainsAny(value, "\r\n") {
		return "", errors.New("headers en dirección de email")
	}
	parsed, err := netmail.ParseAddress(value)
	if err != nil || parsed.Address != strings.TrimSpace(value) {
		return "", errors.New("dirección de email inválida")
	}
	return parsed.Address, nil
}

// loginAuth adapts the MIT SASL client to Go SMTP without allowing credentials
// on unencrypted connections or for a different hostname.
type loginAuth struct {
	host   string
	client sasl.Client
}

func (a *loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS || server.Name != a.host {
		return "", nil, errors.New("LOGIN requiere TLS y el hostname configurado")
	}
	return a.client.Start()
}
func (a *loginAuth) Next(challenge []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	return a.client.Next(challenge)
}

func buildMIMEMessage(cfg SMTPConfig, message domain.EmailMessage) ([]byte, error) {
	if _, err := strictAddress(message.To); err != nil {
		return nil, err
	}
	if _, err := strictAddress(cfg.From); err != nil {
		return nil, err
	}
	sanitize := func(value string) string { return strings.NewReplacer("\r", "", "\n", "").Replace(value) }
	var body bytes.Buffer
	mixed := multipart.NewWriter(&body)
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	from := (&netmail.Address{Name: sanitize(cfg.FromName), Address: cfg.From}).String()
	_, domainName, _ := strings.Cut(cfg.From, "@")
	fmt.Fprintf(&body, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=%q\r\n\r\n", from, message.To, mime.QEncoding.Encode("utf-8", sanitize(message.Subject)), time.Now().Format(time.RFC1123Z), hex.EncodeToString(id), domainName, mixed.Boundary())
	writeText := func(writer *multipart.Writer, kind, content string) error {
		headers := textproto.MIMEHeader{"Content-Type": {kind + "; charset=utf-8"}, "Content-Transfer-Encoding": {"quoted-printable"}}
		part, err := writer.CreatePart(headers)
		if err != nil {
			return err
		}
		encoded := quotedprintable.NewWriter(part)
		if _, err := io.WriteString(encoded, content); err != nil {
			return err
		}
		return encoded.Close()
	}
	if strings.TrimSpace(message.HTML) != "" {
		var alternatives bytes.Buffer
		alternative := multipart.NewWriter(&alternatives)
		if err := writeText(alternative, "text/plain", message.Text); err != nil {
			return nil, err
		}
		if err := writeText(alternative, "text/html", message.HTML); err != nil {
			return nil, err
		}
		if err := alternative.Close(); err != nil {
			return nil, err
		}
		part, err := mixed.CreatePart(textproto.MIMEHeader{"Content-Type": {mime.FormatMediaType("multipart/alternative", map[string]string{"boundary": alternative.Boundary()})}})
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(alternatives.Bytes()); err != nil {
			return nil, err
		}
	} else if err := writeText(mixed, "text/plain", message.Text); err != nil {
		return nil, err
	}
	for _, attachment := range message.Attachments {
		if attachment.Filename == "" || strings.ContainsAny(attachment.Filename, "\r\n") {
			return nil, errors.New("nombre de adjunto inválido")
		}
		if strings.ContainsAny(attachment.ContentType, "\r\n") {
			return nil, errors.New("tipo de adjunto inválido")
		}
		if _, _, err := mime.ParseMediaType(attachment.ContentType); err != nil {
			return nil, errors.New("tipo de adjunto inválido")
		}
		part, err := mixed.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {attachment.ContentType},
			"Content-Disposition":       {mime.FormatMediaType("attachment", map[string]string{"filename": attachment.Filename})},
			"Content-Transfer-Encoding": {"base64"},
		})
		if err != nil {
			return nil, err
		}
		encoded := base64.StdEncoding.EncodeToString(attachment.Data)
		for len(encoded) > 0 {
			count := min(76, len(encoded))
			if _, err := io.WriteString(part, encoded[:count]+"\r\n"); err != nil {
				return nil, err
			}
			encoded = encoded[count:]
		}
	}
	if err := mixed.Close(); err != nil {
		return nil, err
	}
	return body.Bytes(), nil
}
