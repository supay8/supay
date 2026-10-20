package siat

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
)

type eventQueryCufdKey struct{}

// go-siat v2.1.1 omits CUFD from SolicitudConsultaEvento and its builder.
// Supply that missing field at the transport boundary while retaining the
// SDK's authentication, dynamic identity, response parsing and retry policy.
type eventQueryTransport struct{ base http.RoundTripper }

func (t eventQueryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	cufd, _ := req.Context().Value(eventQueryCufdKey{}).(string)
	if cufd == "" {
		return t.base.RoundTrip(req)
	}
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	_ = req.Body.Close()
	if !bytes.Contains(body, []byte("<SolicitudConsultaEvento>")) {
		return nil, fmt.Errorf("consulta de eventos: solicitud SOAP inesperada")
	}
	if !bytes.Contains(body, []byte("<cufd>")) {
		var encoded bytes.Buffer
		if err := xml.EscapeText(&encoded, []byte(cufd)); err != nil {
			return nil, err
		}
		if !bytes.Contains(body, []byte("<cuis>")) {
			return nil, fmt.Errorf("consulta de eventos: solicitud SOAP sin CUIS")
		}
		body = bytes.Replace(body, []byte("<cuis>"), []byte("<cufd>"+encoded.String()+"</cufd><cuis>"), 1)
	}
	clone := req.Clone(req.Context())
	clone.Body = io.NopCloser(bytes.NewReader(body))
	clone.ContentLength = int64(len(body))
	clone.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
	return t.base.RoundTrip(clone)
}

func withEventQueryCufd(ctx context.Context, cufd string) context.Context {
	return context.WithValue(ctx, eventQueryCufdKey{}, SanitizeCufd(cufd))
}
