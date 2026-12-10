package main

import "testing"

// Generar pedidos: el último ID enviado bien y la plantilla quedan en la base.
func TestPedidosDB(t *testing.T) {
	dataDir = t.TempDir()
	if err := openDB(); err != nil {
		t.Fatal(err)
	}
	defer func() { db.Close(); db = nil }()
	for _, q := range []dbReq{
		{Op: "pedidoEnvio", ID: 10, Fecha: "x", Resultado: "ok", OK: true},
		{Op: "pedidoEnvio", ID: 11, Fecha: "x", Resultado: "error", OK: false},
		{Op: "pedidoPlantilla", Plantilla: `{"code":"1"}`},
	} {
		if _, err := dbOp(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := dbOp(dbReq{Op: "pedidoPlantilla", Plantilla: "{roto"}); err == nil {
		t.Error("aceptó una plantilla inválida")
	}
	r, err := dbOp(dbReq{Op: "pedidos"})
	if err != nil {
		t.Fatal(err)
	}
	m := r.(map[string]any)
	if m["ultimoId"] != int64(10) || m["plantilla"] != `{"code":"1"}` || len(m["items"].([]map[string]any)) != 2 {
		t.Errorf("pedidos = %v", m)
	}
}
