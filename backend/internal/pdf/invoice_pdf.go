// Package pdf genera representaciones gráficas de facturas SIAT en blanco y negro.
package pdf

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/brandsrx/supay/internal/domain/fiscal"
	"github.com/brandsrx/supay/internal/models"
	gpdf "github.com/gpdf-dev/gpdf"
	"github.com/gpdf-dev/gpdf/document"
	"github.com/gpdf-dev/gpdf/pdf"
	"github.com/gpdf-dev/gpdf/template"
)

// InvoicePDFData agrupa la información necesaria para renderizar el PDF.
type InvoicePDFData struct {
	Invoice *models.Invoice
	// QRImage se conserva por compatibilidad. El QR fiscal se genera siempre
	// desde la factura: el QR del CUFD no identifica este documento.
	QRImage []byte
}

const (
	invoiceLegalNotice    = "ESTA FACTURA CONTRIBUYE AL DESARROLLO DEL PAÍS, EL USO ILÍCITO SERÁ SANCIONADO PENALMENTE DE ACUERDO A LEY"
	defaultConsumerLegend = "Ley N° 453: Puedes acceder a la reclamación cuando tus derechos han sido vulnerados."
	digitalDocumentNotice = "Este documento es la Representación Gráfica de un Documento Fiscal Digital emitido en una modalidad de facturación en línea"
)

var (
	ink   = pdf.Black
	muted = pdf.RGBHex(0x555555)
	rule  = pdf.RGBHex(0xDDDDDD)
)

// Generate renderiza una factura A4 minimalista, con datos fiscales completos.
func Generate(data InvoicePDFData) ([]byte, error) {
	if data.Invoice == nil {
		return nil, fmt.Errorf("pdf: invoice es obligatoria")
	}
	inv := data.Invoice
	if inv.Company.ID == "" || inv.CustomerName == "" {
		return nil, fmt.Errorf("pdf: factura sin datos de empresa o cliente precargados")
	}

	doc := gpdf.NewDocument(
		gpdf.WithPageSize(document.A4),
		gpdf.WithMargins(document.Edges{Top: document.Mm(17), Right: document.Mm(17), Bottom: document.Mm(14), Left: document.Mm(17)}),
		gpdf.WithMetadata(document.DocumentMetadata{
			Title:  fmt.Sprintf("Factura %d - %s", inv.InvoiceNumber, inv.Company.BusinessName),
			Author: inv.Company.BusinessName, Subject: "Representación gráfica de documento fiscal SIAT", Creator: "Supay",
		}),
		template.WithFont("DejaVu", dejaVuRegular),
		template.WithFont("DejaVu-Bold", dejaVuBold),
		template.WithDefaultFont("DejaVu", 8),
	)
	// La cabecera y el número de página también identifican las continuaciones.
	doc.Header(func(p *template.PageBuilder) { drawHeader(p, inv) })
	doc.Footer(func(p *template.PageBuilder) {
		p.AutoRow(func(r *template.RowBuilder) {
			r.Col(9, func(c *template.ColBuilder) {
				c.Text(fmt.Sprintf("NIT %s  /  Factura Nº %d", inv.Company.Nit, inv.InvoiceNumber), template.FontSize(6.5), template.TextColor(muted))
			})
		})
	})

	page := doc.AddPage()
	drawParties(page, inv)
	drawCUF(page, inv)
	drawItems(page, inv)
	drawTotals(page, inv)
	drawVerification(page, inv)
	out, err := doc.Generate()
	if err != nil {
		return nil, fmt.Errorf("pdf: generar: %w", err)
	}
	return addPageNumbers(out)
}

// La versión actual de gpdf comparte los nodos de Footer entre páginas;
// PageNumber resuelve ese mismo placeholder a "1" en todas ellas. Se añade
// la numeración al PDF ya paginado para usar el índice real de cada página.
func addPageNumbers(data []byte) ([]byte, error) {
	doc, err := gpdf.Open(data)
	if err != nil {
		return nil, fmt.Errorf("pdf: abrir para numerar: %w", err)
	}
	count, err := doc.PageCount()
	if err != nil {
		return nil, fmt.Errorf("pdf: contar páginas: %w", err)
	}
	for i := 0; i < count; i++ {
		err := doc.Overlay(i, func(p *template.PageBuilder) {
			p.Absolute(document.Mm(170), document.Mm(280), func(c *template.ColBuilder) {
				c.Text(fmt.Sprintf("%d / %d", i+1, count), template.FontSize(6.5), template.TextColor(muted), template.AlignRight())
			}, template.AbsoluteOriginPage(), template.AbsoluteWidth(document.Mm(23)))
		})
		if err != nil {
			return nil, fmt.Errorf("pdf: numerar página: %w", err)
		}
	}
	out, err := doc.Save()
	if err != nil {
		return nil, fmt.Errorf("pdf: guardar páginas numeradas: %w", err)
	}
	return out, nil
}

func text(c *template.ColBuilder, value string, size float64, bold bool, align document.TextAlign) {
	opts := []template.TextOption{template.FontSize(size), template.TextColor(ink)}
	if align == document.AlignRight {
		opts = append(opts, template.AlignRight())
	}
	if bold {
		opts = append(opts, template.FontFamily("DejaVu-Bold"))
	}
	c.Text(value, opts...)
}

func label(c *template.ColBuilder, value string) {
	c.Text(value, template.FontSize(6.8), template.TextColor(muted))
	c.Spacer(document.Mm(1.3))
}

func space(page *template.PageBuilder, mm float64) {
	page.AutoRow(func(r *template.RowBuilder) {
		r.Col(12, func(c *template.ColBuilder) { c.Spacer(document.Mm(mm)) })
	})
}

func drawHeader(page *template.PageBuilder, inv *models.Invoice) {
	page.AutoRow(func(r *template.RowBuilder) {
		r.Col(7, func(c *template.ColBuilder) {
			text(c, "Factura", 23, true, document.AlignLeft)
			c.Spacer(document.Mm(2))
			text(c, fiscalRightLabel(inv.CodigoTipoFactura), 8, false, document.AlignLeft)
			if inv.Status == models.StatusSending {
				text(c, "PENDIENTE DE CONFIRMACIÓN DEL SIAT", 7, true, document.AlignLeft)
			}
			if inv.EmissionType == models.EmissionOffline {
				text(c, "EMITIDA FUERA DE LÍNEA", 7, true, document.AlignLeft)
			}
			if inv.Status == models.StatusCancelled {
				text(c, "ANULADA", 10, true, document.AlignLeft)
			}
			if inv.Cuf == nil || strings.TrimSpace(*inv.Cuf) == "" {
				text(c, "PENDIENTE DE EMISIÓN - SIN VALIDEZ FISCAL", 7, true, document.AlignLeft)
			}
		})
		r.Col(5, func(c *template.ColBuilder) {
			text(c, fmt.Sprintf("Nº %d", inv.InvoiceNumber), 13, true, document.AlignRight)
			c.Spacer(document.Mm(2))
			text(c, "NIT: "+inv.Company.Nit, 8, true, document.AlignRight)
			c.Spacer(document.Mm(1))
			text(c, "Emisión: "+inv.IssueDate.In(fiscal.LaPaz).Format("02/01/2006 15:04:05"), 7.5, false, document.AlignRight)
			text(c, "Hora de Bolivia (UTC-4)", 6.5, false, document.AlignRight)
			if inv.Company.Sandbox {
				text(c, "SANDBOX - SIN VALIDEZ FISCAL", 7, true, document.AlignRight)
			} else if invoiceEnvironment(inv) == models.EnvironmentPiloto {
				text(c, "AMBIENTE PILOTO", 6.5, true, document.AlignRight)
			}
		})
	})
	space(page, 9)
}

func drawParties(page *template.PageBuilder, inv *models.Invoice) {
	page.AutoRow(func(r *template.RowBuilder) {
		r.Col(6, func(c *template.ColBuilder) {
			// El margen derecho deja aire entre emisor y receptor.
			c.Box(func(c *template.ColBuilder) {
				label(c, "EMISOR")
				text(c, inv.Company.BusinessName, 9, true, document.AlignLeft)
				c.Spacer(document.Mm(2))
				sucursal := "Casa matriz"
				if inv.PointOfSale.CodigoSucursal > 0 {
					sucursal = fmt.Sprintf("Sucursal %d", inv.PointOfSale.CodigoSucursal)
				}
				if b := inv.PointOfSale.Branch; b != nil && strings.TrimSpace(b.Name) != "" {
					sucursal += " - " + strings.TrimSpace(b.Name)
				}
				text(c, sucursal, 8, false, document.AlignLeft)
				text(c, fmt.Sprintf("Punto de venta %d", codigoPuntoVenta(inv)), 8, false, document.AlignLeft)
				address := strings.TrimSpace(inv.Company.Direccion)
				if b := inv.PointOfSale.Branch; b != nil && strings.TrimSpace(b.Address) != "" {
					address = strings.TrimSpace(b.Address)
				}
				if address != "" {
					text(c, address, 8, false, document.AlignLeft)
				}
				if inv.Company.Municipio != "" {
					text(c, inv.Company.Municipio+", Bolivia", 8, false, document.AlignLeft)
				}
				if inv.Company.Telefono != "" {
					text(c, "Teléfono: "+inv.Company.Telefono, 8, false, document.AlignLeft)
				}
				if a := inv.Company.CodigoActividad; a != nil && strings.TrimSpace(*a) != "" {
					text(c, "Actividad económica: "+*a, 7, false, document.AlignLeft)
				}
			}, template.WithBoxPadding(document.Edges{Right: document.Mm(10)}))
		})
		r.Col(6, func(c *template.ColBuilder) {
			label(c, "CLIENTE")
			// Los datos del receptor proceden del snapshot fiscal de la factura.
			text(c, inv.CustomerName, 9, true, document.AlignLeft)
			c.Spacer(document.Mm(2))
			documento := inv.CustomerDocumentNumber
			if v := inv.CustomerComplement; v != nil && strings.TrimSpace(*v) != "" {
				documento += " " + strings.TrimSpace(*v)
			}
			text(c, fmt.Sprintf("%s: %s", inv.CustomerDocumentType, documento), 8, false, document.AlignLeft)
			if inv.CustomerCode != "" {
				text(c, "Código cliente: "+inv.CustomerCode, 8, false, document.AlignLeft)
			}
			if e := inv.CustomerEmail; e != nil && strings.TrimSpace(*e) != "" {
				text(c, strings.TrimSpace(*e), 8, false, document.AlignLeft)
			}
			if v := inv.NombreEstudiante; v != nil && strings.TrimSpace(*v) != "" {
				text(c, "Estudiante: "+*v, 8, false, document.AlignLeft)
			}
			if v := inv.PeriodoFacturado; v != nil && strings.TrimSpace(*v) != "" {
				text(c, "Periodo facturado: "+*v, 8, false, document.AlignLeft)
			}
		})
	})
	space(page, 8)
}

func drawCUF(page *template.PageBuilder, inv *models.Invoice) {
	page.AutoRow(func(r *template.RowBuilder) {
		r.Col(12, func(c *template.ColBuilder) {
			label(c, "CÓDIGO ÚNICO DE FACTURA (CUF)")
			text(c, cufText(inv), 7, false, document.AlignLeft)
			c.Spacer(document.Mm(5))
			text(c, "Total "+currencySymbol(inv.CodigoMoneda)+" "+inv.Total.StringFixed(2), 14, true, document.AlignLeft)
			c.Spacer(document.Mm(1.3))
			label(c, "Importes expresados en "+currencyText(inv.CodigoMoneda))
		})
	})
	space(page, 5)
}

func drawItems(page *template.PageBuilder, inv *models.Invoice) {
	// Cada producto es una fila atómica para mantener juntos descripción e
	// importes al paginar. La descripción y los códigos nunca se truncan.
	columns := []int{5, 1, 1, 2, 1, 2}
	header := []string{"Descripción / código", "Cant.", "Unidad¹", "Precio unit.", "Desc.", "Subtotal"}
	addRow := func(item *models.InvoiceItem, first bool) {
		page.AutoRow(func(r *template.RowBuilder) {
			for i, span := range columns {
				r.Col(span, func(c *template.ColBuilder) {
					align := document.AlignRight
					if i == 0 {
						align = document.AlignLeft
					}
					if first {
						text(c, header[i], 6.8, true, align)
						c.Spacer(document.Mm(2))
						c.Line(template.LineColor(ink), template.LineThickness(document.Pt(0.65)))
						c.Spacer(document.Mm(3))
					}
					if item == nil {
						return
					}
					if i == 0 {
						c.Box(func(c *template.ColBuilder) {
							text(c, item.Description, 8, false, align)
							c.Spacer(document.Mm(1))
							label(c, item.Code)
							if v := item.CodigoProductoSin; v != nil && strings.TrimSpace(*v) != "" {
								label(c, "Código SIN: "+*v)
							}
						}, template.WithBoxPadding(document.Edges{Right: document.Mm(4)}))
					} else {
						unit := "-"
						if item.UnitCode != nil {
							unit = strconv.Itoa(*item.UnitCode)
						}
						values := []string{"", item.Quantity.String(), unit, item.UnitPrice.String(), item.Discount.StringFixed(2), item.Subtotal.StringFixed(2)}
						text(c, values[i], 8, false, align)
					}
				})
			}
		})
		if item != nil {
			page.AutoRow(func(r *template.RowBuilder) {
				r.Col(12, func(c *template.ColBuilder) {
					c.Spacer(document.Mm(2))
					c.Line(template.LineColor(rule), template.LineThickness(document.Pt(0.35)))
					c.Spacer(document.Mm(3))
				})
			})
		}
	}
	for i := range inv.Items {
		addRow(&inv.Items[i], i == 0)
	}
	if len(inv.Items) == 0 {
		addRow(nil, true)
	}
	page.AutoRow(func(r *template.RowBuilder) {
		r.Col(12, func(c *template.ColBuilder) { label(c, "¹ Código de unidad de medida del catálogo SIAT.") })
	})
}

func drawTotals(page *template.PageBuilder, inv *models.Invoice) {
	space(page, 3)
	page.AutoRow(func(r *template.RowBuilder) {
		r.Col(6, func(c *template.ColBuilder) {})
		r.Col(6, func(c *template.ColBuilder) {
			// Una tabla sin bordes alinea etiquetas e importes en la misma línea.
			c.Table(nil, [][]string{
				{"Subtotal", inv.Subtotal.StringFixed(2)},
				{"Descuento adicional", inv.Discount.StringFixed(2)},
			}, template.ColumnWidths(65, 35), template.ColumnAlign(document.AlignLeft, document.AlignRight))
			c.Spacer(document.Mm(2))
			c.Line(template.LineColor(ink), template.LineThickness(document.Pt(0.65)))
			c.Spacer(document.Mm(2))
			text(c, "TOTAL  "+currencySymbol(inv.CodigoMoneda)+" "+inv.Total.StringFixed(2), 11, true, document.AlignRight)
		})
	})
	space(page, 10)
}

func drawVerification(page *template.PageBuilder, inv *models.Invoice) {
	if inv.Company.Sandbox {
		page.AutoRow(func(r *template.RowBuilder) {
			r.Col(12, func(c *template.ColBuilder) {
				text(c, "DOCUMENTO DE PRUEBA - SIN VALIDEZ FISCAL", 9, true, document.AlignLeft)
				text(c, "Emitido en el sandbox de Supay. No fue enviado al SIAT.", 8, false, document.AlignLeft)
			})
		})
		return
	}

	verificationURL := invoiceQRURL(inv)
	page.AutoRow(func(r *template.RowBuilder) {
		r.Col(9, func(c *template.ColBuilder) {
			c.Box(func(c *template.ColBuilder) {
				text(c, invoiceLegalNotice, 6.8, true, document.AlignLeft)
				c.Spacer(document.Mm(3))
				legend := strings.TrimSpace(inv.Company.PiePagina)
				if legend == "" {
					legend = defaultConsumerLegend
				}
				text(c, legend, 7, false, document.AlignLeft)
				c.Spacer(document.Mm(3))
				text(c, documentNotice(inv.EmissionType), 6.8, false, document.AlignLeft)
				if verificationURL != "" {
					c.Spacer(document.Mm(3))
					label(c, "Escanea el QR para consultar esta factura en el SIAT.")
				}
			}, template.WithBoxPadding(document.Edges{Right: document.Mm(7)}))
		})
		r.Col(3, func(c *template.ColBuilder) {
			if verificationURL != "" {
				// Incluye zona blanca de seguridad; tamaño mayor al mínimo de 3 cm.
				c.QRCode(verificationURL, template.QRSize(document.Mm(34)), template.QRMinSize(document.Mm(34)))
			}
		})
	})
}

func invoiceEnvironment(inv *models.Invoice) models.SiatEnvironment {
	if inv.Company.Config.Ambiente != "" {
		return inv.Company.Config.Ambiente
	}
	return inv.Company.Ambiente
}

// invoiceQRURL usa t=2 (media hoja). t NO es el código de punto de venta.
// No se reutiliza el QR del CUFD ni se publica un enlace con CUF pendiente.
func invoiceQRURL(inv *models.Invoice) string {
	if inv.Cuf == nil || strings.TrimSpace(*inv.Cuf) == "" || strings.TrimSpace(inv.Company.Nit) == "" || inv.InvoiceNumber <= 0 {
		return ""
	}
	host := "siat.impuestos.gob.bo"
	if inv.Company.Sandbox {
		return ""
	} else if invoiceEnvironment(inv) == models.EnvironmentPiloto {
		host = "pilotosiat.impuestos.gob.bo"
	}
	return "https://" + host + "/consulta/QR?nit=" + url.QueryEscape(strings.TrimSpace(inv.Company.Nit)) + "&cuf=" + url.QueryEscape(strings.TrimSpace(*inv.Cuf)) + "&numero=" + strconv.Itoa(inv.InvoiceNumber) + "&t=2"
}

func fiscalRightLabel(code int) string {
	switch code {
	case 2:
		return "Sin derecho a crédito fiscal"
	case 3:
		return "Documento de ajuste"
	default:
		return "Con derecho a crédito fiscal"
	}
}

func codigoPuntoVenta(inv *models.Invoice) int {
	if inv.PointOfSale.SiatCode != nil {
		return *inv.PointOfSale.SiatCode
	}
	return inv.PointOfSale.CodigoPuntoVenta
}

func cufText(inv *models.Invoice) string {
	if inv.Cuf != nil && strings.TrimSpace(*inv.Cuf) != "" {
		return strings.TrimSpace(*inv.Cuf)
	}
	return "PENDIENTE DE EMISIÓN"
}

func currencySymbol(code int) string {
	switch code {
	case 2:
		return "USD"
	case 3:
		return "EUR"
	default:
		return "Bs"
	}
}

func currencyText(code int) string {
	switch code {
	case 2:
		return "Dólares Americanos (USD)"
	case 3:
		return "Euros (EUR)"
	default:
		return "Bolivianos (Bs)"
	}
}

func formatMoney(v float64) string { return fmt.Sprintf("%.2f", v) }

// DecodeQR extrae una imagen PNG base64 para consumidores existentes.
func DecodeQR(codigoQR *string) []byte {
	if codigoQR == nil || strings.TrimSpace(*codigoQR) == "" {
		return nil
	}
	data := strings.TrimPrefix(strings.TrimSpace(*codigoQR), "data:image/png;base64,")
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil
	}
	return decoded
}

func documentNotice(emission models.EmissionType) string {
	if emission == models.EmissionOffline || emission == models.EmissionContingencia {
		return "Este documento es la Representación Gráfica de un Documento Fiscal Digital emitido fuera de línea"
	}
	return digitalDocumentNotice
}
