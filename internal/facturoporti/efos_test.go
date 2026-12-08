package facturoporti

import (
	"context"
	"net/http/httptest"
	"testing"
)

func TestParseEFOS(t *testing.T) {
	for name, c := range map[string]struct {
		resp    string
		outcome Outcome
		status  string
	}{
		"not listed":     {`[]`, Done, EFOSNotListed},
		"another RFC":    {`[{"rfc":"XYZ010101AAA","publicacion_DOF_Definitivos":"1"}]`, Done, EFOSNotListed},
		"presunto":       {`[{"rfc":"car191126qx6","publicacion_DOF_Presuntos":"01/02/2025","publicacion_DOF_Definitivos":null}]`, Done, EFOSPresunto},
		"definitivo":     {`[{"rfc":"CAR191126QX6","publicacion_DOF_Presuntos":"x","publicacion_Pagina_SAT_Definitivos":"y"}]`, Done, EFOSDefinitivo},
		"desvirtuado":    {`[{"rfc":"CAR191126QX6","publicacion_DOF_Presuntos":"x","publicacion_DOF_Desvirtuados":"y"}]`, Done, EFOSDesvirtuado},
		"sentencia":      {`[{"rfc":"CAR191126QX6","publicacion_DOF_Definitivos":"x","publicacion_DOF_Sentencia_Favorable":"y"}]`, Done, EFOSSentenciaFavorable},
		"found, unknown": {`[{"rfc":"CAR191126QX6","no_Localizado":"SI"}]`, Unknown, ""},
		"not an array":   {`{"codigo":"500"}`, Unknown, ""},
	} {
		got := parseEFOS("CAR191126QX6", []byte(c.resp))
		if got.Outcome != c.outcome || got.Status != c.status {
			t.Errorf("%s: %v %q, want %v %q", name, got.Outcome, got.Status, c.outcome, c.status)
		}
	}
}

func TestEFOSAgainstFake(t *testing.T) {
	f := NewFake()
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Token: "t", HTTP: srv.Client()}
	f.SetEFOS("CAR191126QX6", EFOSDefinitivo)
	if r := c.EFOS(context.Background(), "car191126qx6"); r.Outcome != Done || r.Status != EFOSDefinitivo {
		t.Errorf("listed = %+v", r)
	}
	if r := c.EFOS(context.Background(), "XAXX010101000"); r.Outcome != Done || r.Status != EFOSNotListed {
		t.Errorf("not listed = %+v", r)
	}
	f.SetSAT("ABC", "Cancelado")
	if r := c.Status(context.Background(), "abc", "X", "Y", "1.00"); r.Estado != "Cancelado" {
		t.Errorf("SAT of a supplier's CFDI = %+v", r)
	}
}
