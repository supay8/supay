package pdf

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/adapters/siat"
	"github.com/brandsrx/supay/internal/models"
	corepdf "github.com/gpdf-dev/gpdf/pdf"
	"github.com/shopspring/decimal"
)

func TestGenerate_PDFValido(t *testing.T) {
	inv := sampleInvoice()
	data, err := Generate(InvoicePDFData{Invoice: inv})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(data) < 1000 {
		t.Fatalf("PDF demasiado pequeño: %d bytes", len(data))
	}
	if !bytes.HasPrefix(data, []byte("%PDF")) {
		t.Fatalf("el archivo no comienza con %%PDF: %q", data[:8])
	}
	// Debe contener la marca de fin de PDF.
	if !bytes.Contains(data, []byte("%%EOF")) {
		t.Fatalf("el PDF no termina con %%EOF")
	}
}

func TestGenerate_ConQR(t *testing.T) {
	// Un PNG 4x4 válido generado con image/png.
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			if (x+y)%2 == 0 {
				img.Set(x, y, color.Black)
			} else {
				img.Set(x, y, color.White)
			}
		}
	}
	var qr bytes.Buffer
	if err := png.Encode(&qr, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}

	inv := sampleInvoice()
	data, err := Generate(InvoicePDFData{Invoice: inv, QRImage: qr.Bytes()})
	if err != nil {
		t.Fatalf("Generate con QR: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF")) {
		t.Fatalf("el archivo no comienza con %%PDF")
	}
}

func TestGenerate_Validaciones(t *testing.T) {
	if _, err := Generate(InvoicePDFData{Invoice: nil}); err == nil {
		t.Fatal("se esperaba error con invoice nil")
	}
	if _, err := Generate(InvoicePDFData{Invoice: &models.Invoice{}}); err == nil {
		t.Fatal("se esperaba error con factura sin datos precargados")
	}
}

func TestInvoiceQRURL(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config models.SiatEnvironment
		legacy models.SiatEnvironment
		host   string
	}{
		{"produccion", models.EnvironmentProduccion, "", "siat.impuestos.gob.bo"},
		{"piloto", models.EnvironmentPiloto, "", "pilotosiat.impuestos.gob.bo"},
		{"config tiene prioridad", models.EnvironmentPiloto, models.EnvironmentProduccion, "pilotosiat.impuestos.gob.bo"},
		{"compatibilidad", "", models.EnvironmentPiloto, "pilotosiat.impuestos.gob.bo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := sampleInvoice()
			inv.Company.Config.Ambiente = tc.config
			inv.Company.Ambiente = tc.legacy
			pos := 7
			inv.PointOfSale.SiatCode = &pos
			u, err := url.Parse(invoiceQRURL(inv))
			if err != nil {
				t.Fatal(err)
			}
			if u.Scheme != "https" || u.Host != tc.host || u.Path != "/consulta/QR" {
				t.Fatalf("destino SIAT incorrecto: %s", u)
			}
			q := u.Query()
			if q.Get("nit") != inv.Company.Nit || q.Get("cuf") != *inv.Cuf || q.Get("numero") != "1001" {
				t.Fatalf("el QR no identifica la factura: %s", u)
			}
			if q.Get("t") != "2" || len(q) != 4 {
				t.Fatalf("t debe indicar media hoja, independientemente del punto de venta: %s", u)
			}
		})
	}
}

func TestInvoiceQRURLNoPublicaFacturasIncompletas(t *testing.T) {
	for _, mutate := range []func(*models.Invoice){
		func(inv *models.Invoice) { inv.Cuf = nil },
		func(inv *models.Invoice) { empty := "  "; inv.Cuf = &empty },
		func(inv *models.Invoice) { inv.Company.Nit = "" },
		func(inv *models.Invoice) { inv.InvoiceNumber = 0 },
	} {
		inv := sampleInvoice()
		mutate(inv)
		if got := invoiceQRURL(inv); got != "" {
			t.Fatalf("QR incompleto: %s", got)
		}
	}
}

func TestInvoiceQRURLEscapaParametros(t *testing.T) {
	inv := sampleInvoice()
	cuf := " A+B&C?D "
	inv.Cuf = &cuf
	u, err := url.Parse(invoiceQRURL(inv))
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Query().Get("cuf"); got != "A+B&C?D" {
		t.Fatalf("CUF modificado: %q", got)
	}
}

func TestFiscalRightLabel(t *testing.T) {
	if got := fiscalRightLabel(1); got != "Con derecho a crédito fiscal" {
		t.Fatal(got)
	}
	if got := fiscalRightLabel(2); got != "Sin derecho a crédito fiscal" {
		t.Fatal(got)
	}
}

func TestGenerateNumeracionMultipagina(t *testing.T) {
	inv := sampleInvoice()
	item := inv.Items[0]
	inv.Items = make([]models.InvoiceItem, 40)
	for i := range inv.Items {
		inv.Items[i] = item
	}
	data, err := Generate(InvoicePDFData{Invoice: inv})
	if err != nil {
		t.Fatal(err)
	}
	reader, err := corepdf.NewReader(data)
	if err != nil {
		t.Fatal(err)
	}
	count, err := reader.PageCount()
	if err != nil {
		t.Fatal(err)
	}
	if count < 2 {
		t.Fatal("la factura de prueba debería ocupar varias páginas")
	}
	for i := 0; i < count; i++ {
		page, err := reader.PageDict(i)
		if err != nil {
			t.Fatal(err)
		}
		contents, err := reader.Resolve(page[corepdf.Name("Contents")])
		if err != nil {
			t.Fatal(err)
		}
		streams, ok := contents.(corepdf.Array)
		if !ok {
			t.Fatalf("página %d sin streams de contenido", i+1)
		}
		want := []byte(fmt.Sprintf("(%d / %d) Tj", i+1, count))
		found := false
		for _, ref := range streams {
			obj, err := reader.Resolve(ref)
			if err != nil {
				t.Fatal(err)
			}
			if stream, ok := obj.(corepdf.Stream); ok && bytes.Contains(stream.Content, want) {
				found = true
			}
		}
		if !found {
			t.Fatalf("página %d sin su numeración correcta de %d páginas", i+1, count)
		}
	}
}

func TestTotalesSectoresPilotoCoincidenEnPDFBaseDeDatosYSIAT(t *testing.T) {
	fixtures := []struct {
		name   string
		sector int
		db     string
		items  []siat.ItemFactura
	}{
		{
			name: "sector 1 compra venta", sector: siat.SectorCompraVenta, db: "150.50",
			items: []siat.ItemFactura{
				{Cantidad: 1, PrecioUnitario: 100.25, SubTotal: 100.25},
				{Cantidad: 2, PrecioUnitario: 25.125, SubTotal: 50.25},
			},
		},
		{
			name: "sector 11 educativo", sector: 11, db: "229.90",
			items: []siat.ItemFactura{
				{Cantidad: 1, PrecioUnitario: 199.955, SubTotal: 199.96},
				{Cantidad: 3, PrecioUnitario: 9.98, SubTotal: 29.94},
			},
		},
	}
	for _, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			if _, err := siat.PerfilSector(fixture.sector); err != nil {
				t.Fatalf("sector piloto no registrado: %v", err)
			}
			dbTotal := decimal.RequireFromString(fixture.db)
			siatTotal, _ := siat.CalcularTotales(fixture.items, false)
			pdfTotal := formatMoney(dbTotal.InexactFloat64())
			if pdfTotal != dbTotal.StringFixed(2) || pdfTotal != formatMoney(siatTotal) {
				t.Fatalf("sector=%d total PDF=%s total DB=%s total SIAT=%s", fixture.sector, pdfTotal, dbTotal.StringFixed(2), formatMoney(siatTotal))
			}
		})
	}
}

func TestDecodeQR(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	valid := base64.StdEncoding.EncodeToString(buf.Bytes())
	if got := DecodeQR(&valid); len(got) == 0 {
		t.Fatal("DecodeQR no decodificó el PNG base64")
	}
	dataURL := "data:image/png;base64," + valid
	if got := DecodeQR(&dataURL); len(got) == 0 {
		t.Fatal("DecodeQR no decodificó el data URL")
	}
	empty := ""
	if got := DecodeQR(&empty); got != nil {
		t.Fatal("DecodeQR debía devolver nil para cadena vacía")
	}
	if got := DecodeQR(nil); got != nil {
		t.Fatal("DecodeQR debía devolver nil para puntero nil")
	}
}

func sampleInvoice() *models.Invoice {
	act := "461011"
	comp := "C1"
	siatCode := 1
	cuf := "8727F63A15F8976591FDDE5B387C5D015A29E06A1A19E23EF34124CD"
	unitCode := 1
	return &models.Invoice{
		ID:                     "factura-1",
		InvoiceNumber:          1001,
		EmissionType:           models.EmissionEnLinea,
		CodigoMetodoPago:       1,
		CodigoMoneda:           1,
		TipoCambio:             decimal.NewFromInt(1),
		IssueDate:              time.Date(2026, 8, 5, 14, 30, 0, 0, time.UTC),
		Subtotal:               decimal.NewFromFloat(150.50),
		Discount:               decimal.Zero,
		Total:                  decimal.NewFromFloat(150.50),
		Cuf:                    &cuf,
		CustomerId:             "customer-1",
		CustomerDocumentType:   models.DocNIT,
		CustomerDocumentNumber: "3456789012",
		CustomerComplement:     &comp,
		CustomerName:           "Cliente Supay S.A.",
		CustomerCode:           "NIT3456789012",
		Company: models.Company{
			ID:              "company-1",
			Nit:             "102965402",
			BusinessName:    "Supay SRL",
			Municipio:       "La Paz",
			Direccion:       "Av. Camacho 123",
			Telefono:        "2444444",
			CodigoActividad: &act,
			PiePagina:       "Ley Nro 453: Toda persona, natural o juridica, tiene derecho a la informacion.",
		},
		PointOfSale: models.PointOfSale{
			CodigoSucursal:   0,
			CodigoPuntoVenta: 1,
			SiatCode:         &siatCode,
			Description:      "Punto de venta principal",
		},
		CufdRecord: models.Cufd{
			Cufd:          "CUFD-ABC123",
			CodigoControl: "A19E23EF34124CD",
		},
		Items: []models.InvoiceItem{
			{
				Code:            "SRV-001",
				Description:     "Servicio de desarrollo de software a medida para plataformas de facturacion",
				CodigoActividad: nil,
				Quantity:        decimal.NewFromInt(1),
				UnitPrice:       decimal.NewFromFloat(100.25),
				Subtotal:        decimal.NewFromFloat(100.25),
				UnitCode:        &unitCode,
			},
			{
				Code:            "SRV-002",
				Description:     "Mantenimiento",
				CodigoActividad: &act,
				Quantity:        decimal.NewFromInt(2),
				UnitPrice:       decimal.NewFromFloat(25.125),
				Subtotal:        decimal.NewFromFloat(50.25),
			},
		},
	}
}

func TestOfflineDocumentNotice(t *testing.T) {
	for _, emission := range []models.EmissionType{models.EmissionOffline, models.EmissionContingencia} {
		if got := documentNotice(emission); !strings.Contains(got, "fuera de línea") || strings.Contains(got, "en línea") {
			t.Fatal(got)
		}
	}
	if got := documentNotice(models.EmissionEnLinea); got != digitalDocumentNotice {
		t.Fatal(got)
	}
}
