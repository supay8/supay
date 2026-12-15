package app

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Only SIN is simulated; the SDK, persistence and request pipeline stay real.
type renewalSOAPFixture struct {
	mu    sync.Mutex
	calls map[string]int
}

func (f *renewalSOAPFixture) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, v := range f.calls {
		n += v
	}
	return n
}
func (f *renewalSOAPFixture) serve(w http.ResponseWriter, raw []byte) bool {
	decoder := xml.NewDecoder(bytes.NewReader(raw))
	inBody := false
	method := ""
	for {
		tok, e := decoder.Token()
		if e != nil {
			break
		}
		if start, ok := tok.(xml.StartElement); ok {
			if inBody {
				method = start.Name.Local
				break
			}
			if start.Name.Local == "Body" {
				inBody = true
			}
		}
	}
	if method == "recepcionFactura" {
		return false
	}
	f.mu.Lock()
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[method]++
	f.mu.Unlock()
	future := time.Now().Add(48 * time.Hour).Format(time.RFC3339)
	response := ""
	switch method {
	case "cuis":
		response = fmt.Sprintf(`<RespuestaCuis><transaccion>true</transaccion><codigo>CUIS-RENEWED</codigo><fechaVigencia>%s</fechaVigencia></RespuestaCuis>`, time.Now().Add(365*24*time.Hour).Format(time.RFC3339))
	case "cufd":
		response = fmt.Sprintf(`<RespuestaCufd><transaccion>true</transaccion><codigo>CUFD-RENEWED</codigo><codigoControl>ABCD</codigoControl><direccion>Prueba</direccion><fechaVigencia>%s</fechaVigencia></RespuestaCufd>`, future)
	case "sincronizarActividades":
		response = `<RespuestaListaActividades><transaccion>true</transaccion><listaActividades><codigoCaeb>101010</codigoCaeb><descripcion>E2E</descripcion><tipoActividad>P</tipoActividad></listaActividades></RespuestaListaActividades>`
	case "sincronizarListaProductosServicios":
		response = `<RespuestaListaProductos><transaccion>true</transaccion><listaCodigos><codigoActividad>101010</codigoActividad><codigoProducto>5113100</codigoProducto><descripcionProducto>E2E</descripcionProducto></listaCodigos></RespuestaListaProductos>`
	case "sincronizarListaLeyendasFactura":
		response = `<RespuestaListaParametricasLeyendas><transaccion>true</transaccion><listaLeyendas><codigoActividad>101010</codigoActividad><descripcionLeyenda>Ley 453</descripcionLeyenda></listaLeyendas></RespuestaListaParametricasLeyendas>`
	case "sincronizarListaActividadesDocumentoSector":
		response = `<RespuestaListaActividadesDocumentoSector><transaccion>true</transaccion>`
		for i := 51; i <= 55; i++ {
			response += fmt.Sprintf(`<listaActividadesDocumentoSector><codigoActividad>101010</codigoActividad><codigoDocumentoSector>%d</codigoDocumentoSector><tipoDocumentoSector>E2E</tipoDocumentoSector></listaActividadesDocumentoSector>`, i)
		}
		response += `</RespuestaListaActividadesDocumentoSector>`
	default:
		response = `<RespuestaListaParametricas><transaccion>true</transaccion><listaCodigos><codigoClasificador>1</codigoClasificador><descripcion>E2E</descripcion></listaCodigos></RespuestaListaParametricas>`
	}
	w.Header().Set("Content-Type", "application/xml")
	fmt.Fprintf(w, `<Envelope><Body><%sResponse>%s</%sResponse></Body></Envelope>`, method, response, method)
	return true
}
