package invoice

import "github.com/brandsrx/supay/internal/domain/fiscal"

func estadoSectorMVP(p *fiscal.SectorProfile) string {
	if p.Experimental {
		return "experimental"
	}
	return estadoSectorBeta(p.Soportado)
}
