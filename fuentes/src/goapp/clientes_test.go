package main

import (
	"archive/zip"
	"bytes"
	"net/url"
	"reflect"
	"testing"
)

func TestMssqlURL(t *testing.T) {
	for in, host := range map[string]string{`10.0.0.1,1433`: "10.0.0.1:1433", `10.0.0.1\ICGHIOPOS`: "10.0.0.1", `equipo`: "equipo"} {
		u, err := url.Parse(mssqlURL(in, "G002", "sa", "a;b@c"))
		if err != nil || u.Host != host || u.Query().Get("database") != "G002" {
			t.Fatal(in, u, err)
		}
		if p, _ := u.User.Password(); p != "a;b@c" {
			t.Fatal("clave", p)
		}
	}
	if u, _ := url.Parse(mssqlURL(`h\INST`, "G", "u", "")); u.Path != "/INST" {
		t.Fatal(u.Path)
	}
}

func TestLeerXlsx(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	add := func(n, s string) { w, _ := z.Create(n); w.Write([]byte(s)) }
	add("xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Clientes" sheetId="1" r:id="rId3"/></sheets></workbook>`)
	add("xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId3" Target="worksheets/hoja.xml"/></Relationships>`)
	add("xl/sharedStrings.xml", `<sst><si><t>NIF</t></si><si><r><t>Caña </t></r><r><t>S.A.</t></r></si></sst>`)
	add("xl/worksheets/hoja.xml", `<worksheet><sheetData><row r="1"><c r="B1" t="s"><v>0</v></c></row><row r="2"><c r="A2" t="s"><v>1</v></c><c r="C2"><v>217628490019</v></c><c r="D2" t="inlineStr"><is><t>x</t></is></c></row></sheetData></worksheet>`)
	z.Close()
	got, err := leerXlsx(b.Bytes())
	want := [][]string{{"", "NIF"}, {"Caña S.A.", "", "217628490019", "x"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := leerXlsx([]byte("no")); err == nil {
		t.Fatal("debía fallar")
	}
}
