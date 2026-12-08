package facturacion

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gerrygoo/cladex-web/internal/facturoporti"
	"github.com/gerrygoo/cladex-web/internal/store"
)

// The SAT checks of the suppliers' CFDIs and RFCs (#94 C), through Facturoporti. They work
// whenever this instance has Facturoporti's token; when it doesn't, or Facturoporti doesn't
// answer, the result says so and nothing is blocked.

// SATStatus asks the SAT for the estado of a CFDI someone else issued: its folio fiscal, the
// emisor's and receptor's RFC, and its Total exactly as the XML writes it.
func (s *Service) SATStatus(ctx context.Context, uuid, rfcEmisor, rfcReceptor, total string) store.SATCheck {
	if !s.Enabled() {
		return store.SATCheck{Nota: "No se revisó ante el SAT: la facturación está apagada en este servidor (" + s.Status.Problem + ")."}
	}
	if total == "" {
		total = "0"
	}
	res := s.Client.Status(ctx, uuid, rfcEmisor, rfcReceptor, json.Number(total))
	if res.Outcome != facturoporti.Done {
		nota := "No se pudo revisar ante el SAT"
		if m := strings.TrimSpace(res.Message); m != "" {
			nota += ": " + m
		}
		if s.Sandbox() {
			nota += " (ambiente de pruebas: el SAT solo conoce CFDI reales)"
		}
		return store.SATCheck{Nota: nota + "."}
	}
	switch {
	case strings.EqualFold(res.Estado, store.SATVigente):
		return store.SATCheck{Estado: store.SATVigente}
	case strings.EqualFold(res.Estado, store.SATCancelado):
		return store.SATCheck{Estado: store.SATCancelado}
	case strings.EqualFold(strings.ReplaceAll(res.Estado, " ", ""), "NoEncontrado"):
		return store.SATCheck{Estado: store.SATNoEncontrado}
	}
	return store.SATCheck{Nota: "El SAT respondió algo que no se entiende: " + res.Estado + "."}
}

// EFOS asks whether rfc is on the SAT's lista de EFOS.
func (s *Service) EFOS(ctx context.Context, rfc string) store.EFOSCheck {
	if !s.Enabled() {
		return store.EFOSCheck{Nota: "No se revisó la lista negra del SAT: la facturación está apagada en este servidor (" + s.Status.Problem + ")."}
	}
	res := s.Client.EFOS(ctx, rfc)
	if res.Outcome != facturoporti.Done {
		nota := "No se pudo revisar la lista negra del SAT"
		if m := strings.TrimSpace(res.Message); m != "" {
			nota += ": " + m
		}
		return store.EFOSCheck{Nota: nota + "."}
	}
	return store.EFOSCheck{Checked: true, Status: res.Status}
}
