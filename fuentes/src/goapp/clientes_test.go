package main

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestDsnSQL(t *testing.T) {
	d := dsnSQL(`192.168.1.10\INSTANCIA`, "BASE1", "sa", "a@b/c")
	if !strings.HasPrefix(d, "sqlserver://sa:a%40b%2Fc@192.168.1.10/INSTANCIA?") || !strings.Contains(d, "database=BASE1") {
		t.Fatal(d)
	}
	if d := dsnSQL("srv,1433", "G", "u", ""); !strings.Contains(d, "@srv:1433?") {
		t.Fatal(d)
	}
}

func TestLeerXlsx(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for n, c := range map[string]string{
		"xl/sharedStrings.xml":     `<sst><si><t>Cliente</t></si><si><r><t>NI</t></r><r><t>F</t></r></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c></row><row r="2"><c r="B2" t="inlineStr"><is><t>Ñandú</t></is></c><c r="C2"><v>2179</v></c></row></sheetData></worksheet>`,
	} {
		f, _ := z.Create(n)
		f.Write([]byte(c))
	}
	z.Close()
	f, err := leerXlsx(buf.Bytes())
	if err != nil || len(f) != 2 || f[0][0] != "Cliente" || f[0][2] != "NIF" || f[1][1] != "Ñandú" || f[1][2] != "2179" {
		t.Fatal(err, f)
	}
}

func TestArmarXlsx(t *testing.T) {
	b, err := armarXlsx([]hojaXlsx{{Nombre: "Clientes", Cab: []string{"Nombre", "Dónde está"}, Filas: [][]string{{"A & B", "Solo Cloud"}, {"C", "En los 2"}, {"2017-06-15", ""}}}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := leerXlsx(b)
	if err != nil || len(f) != 4 || f[1][0] != "A & B" || f[2][1] != "En los 2" || f[3][0] != "42901" {
		t.Fatal(err, f)
	}
	zr, _ := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	h, _ := zr.Open("xl/worksheets/sheet1.xml")
	x, _ := io.ReadAll(h)
	if !bytes.Contains(x, []byte(`s="2"><is><t xml:space="preserve">Solo Cloud`)) {
		t.Fatal("falta el color de Solo Cloud")
	}
}

func TestArmarXlsxNumerosYTotales(t *testing.T) {
	b, err := armarXlsx([]hojaXlsx{{Nombre: "Resumen", Cab: []string{"x"}}, {Nombre: "Consumos", Cab: []string{"Empleado", "Importe"}, Filas: [][]string{{"Ana", "10.5"}, {"Total Ana", "10.5"}}, Num: []bool{false, true}}})
	if err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	h, _ := zr.Open("xl/worksheets/sheet2.xml")
	x, _ := io.ReadAll(h)
	if !bytes.Contains(x, []byte(`<c r="B2" s="6"><v>10.5</v>`)) || !bytes.Contains(x, []byte(`<c r="B3" s="7"><v>10.5</v>`)) || !bytes.Contains(x, []byte(`<c r="A3" t="inlineStr" s="1">`)) {
		t.Fatal(string(x))
	}
}
