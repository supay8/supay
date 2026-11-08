package sandbox

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"github.com/brandsrx/supay/internal/ports"
	"io"
	"testing"
)

func TestEmittedArtifactRoundTrip(t *testing.T) {
	s := NewFiscalService()
	r, err := s.Emit(context.Background(), ports.FiscalDocument{Nit: "900000001", NumeroFactura: 42, MontoTotal: 15})
	if err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(r.Archivo)
	if err != nil {
		t.Fatal(err)
	}
	if r.XmlHash != fmt.Sprintf("%x", sha256.Sum256(data)) {
		t.Fatal("hash incorrecto")
	}
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	xml, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if string(xml) != r.Xml || !bytes.Contains(xml, []byte(r.Cuf)) {
		t.Fatal("el archivo no conserva el XML/CUF emitido")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Emit(ctx, ports.FiscalDocument{}); err == nil {
		t.Fatal("se ignoró la cancelación")
	}
}

func TestSandboxLifecycleAndScenarios(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{records: make(map[string]ports.SandboxRecord)}
	first := NewWorkspaceService("workspace-a", store, nil, "")
	result, err := first.Emit(ctx, ports.FiscalDocument{})
	if err != nil {
		t.Fatal(err)
	}
	// A new service instance represents another API replica or a restart.
	next := NewWorkspaceService("workspace-a", store, nil, "")
	query := ports.FiscalDocumentQuery{Cuf: result.Cuf}
	annulled, err := next.Annul(ctx, query, 1)
	if err != nil || annulled.CodigoEstado != 905 {
		t.Fatalf("annulment: %+v %v", annulled, err)
	}
	state, err := first.VerifyStatus(ctx, query)
	if err != nil || state.CodigoEstado != 905 {
		t.Fatalf("state: %+v %v", state, err)
	}
	duplicate, err := first.Annul(ctx, query, 1)
	if err != nil || duplicate.Transaccion {
		t.Fatal("duplicate annulment accepted")
	}
	other := NewWorkspaceService("workspace-b", store, nil, "")
	state, err = other.VerifyStatus(ctx, query)
	if err != nil || state.Transaccion {
		t.Fatal("cross-workspace state leak")
	}
	rejected := NewWorkspaceService("workspace-a", store, nil, "rejected")
	r, err := rejected.Emit(ctx, ports.FiscalDocument{})
	if err != nil || r.Transaccion || r.CodigoEstado != 902 {
		t.Fatalf("rejection: %+v %v", r, err)
	}
	unavailable := NewWorkspaceService("workspace-a", store, nil, "unavailable")
	if _, err := unavailable.Emit(ctx, ports.FiscalDocument{}); err != context.DeadlineExceeded {
		t.Fatalf("unavailable: %v", err)
	}
	if _, err := next.Synchronize(ctx, ports.FiscalSyncRequest{}, "unknown"); err == nil {
		t.Fatal("unknown catalog operation accepted")
	}
}

func TestSandboxSigningPreservesXMLDeclaration(t *testing.T) {
	signed, err := NewFiscalService().SignXML(context.Background(), ports.FiscalSignRequest{Xml: `<?xml version="1.0" encoding="UTF-8"?><invoice/>`})
	if err != nil {
		t.Fatal(err)
	}
	var root struct{ XMLName xml.Name }
	if err := xml.Unmarshal([]byte(signed.XmlFirmado), &root); err != nil {
		t.Fatalf("simulated signature produced invalid XML: %v", err)
	}
	if root.XMLName.Local != "invoice" {
		t.Fatal("signing changed the document root")
	}
}
