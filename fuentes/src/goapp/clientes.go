// Clientes de una base de ICG Manager (SQL Server) y lectura del Excel de clientes del cloud, para compararlos.
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	_ "github.com/microsoft/go-mssqldb"
)

// "servidor\instancia" o "servidor,puerto" → cadena de conexión de go-mssqldb.
func dsnSQL(servidor, base, usuario, clave string) string {
	host, inst := servidor, ""
	if i := strings.IndexByte(servidor, '\\'); i >= 0 {
		host, inst = servidor[:i], servidor[i+1:]
	}
	if i := strings.IndexByte(host, ','); i >= 0 {
		host = host[:i] + ":" + host[i+1:]
	}
	q := url.Values{"database": {base}, "encrypt": {"disable"}, "dial timeout": {"10"}, "app name": {"Herramientas HiOffice"}}
	u := url.URL{Scheme: "sqlserver", User: url.UserPassword(usuario, clave), Host: host, Path: inst, RawQuery: q.Encode()}
	return u.String()
}

func handleClientes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "método no permitido"})
		return
	}
	var q struct{ Servidor, Base, Usuario, Clave string }
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&q); err != nil {
		writeJSON(w, 200, map[string]string{"error": "petición inválida"})
		return
	}
	q.Servidor, q.Base, q.Usuario = strings.TrimSpace(q.Servidor), strings.TrimSpace(q.Base), strings.TrimSpace(q.Usuario)
	if q.Servidor == "" || q.Base == "" || q.Usuario == "" {
		writeJSON(w, 200, map[string]string{"error": "Faltan el servidor, la base o el usuario."})
		return
	}
	db, err := sql.Open("sqlserver", dsnSQL(q.Servidor, q.Base, q.Usuario, q.Clave))
	if err != nil {
		writeJSON(w, 200, map[string]string{"error": err.Error()})
		return
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		msg := "No se pudo conectar a la base: " + err.Error()
		if strings.Contains(q.Servidor, `\`) {
			msg += ". Si el nombre de la instancia no responde, prueba con IP y puerto (por ejemplo 192.168.1.10,1433)."
		}
		writeJSON(w, 200, map[string]string{"error": msg})
		return
	}
	rows, err := db.QueryContext(ctx, "SELECT CODCLIENTE, NOMBRECLIENTE, NOMBRECOMERCIAL, CIF, NIF20 FROM CLIENTES WHERE ISNULL(DESCATALOGADO, 'F') <> 'T' ORDER BY CODCLIENTE")
	if err != nil {
		writeJSON(w, 200, map[string]string{"error": "No se pudo leer la tabla CLIENTES: " + err.Error()})
		return
	}
	defer rows.Close()
	out := [][5]string{}
	for rows.Next() {
		var c [5]sql.NullString
		if err := rows.Scan(&c[0], &c[1], &c[2], &c[3], &c[4]); err != nil {
			writeJSON(w, 200, map[string]string{"error": err.Error()})
			return
		}
		var f [5]string
		for i := range c {
			f[i] = strings.TrimSpace(c[i].String)
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		writeJSON(w, 200, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"clientes": out})
}

// Primera hoja de un .xlsx como filas de texto. Recibe el archivo tal cual en el cuerpo.
func handleXlsx(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "método no permitido"})
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 50<<20))
	if err != nil {
		writeJSON(w, 200, map[string]string{"error": err.Error()})
		return
	}
	filas, err := leerXlsx(b)
	if err != nil {
		writeJSON(w, 200, map[string]string{"error": "No se pudo leer el Excel: " + err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"filas": filas})
}

func leerXlsx(b []byte) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, errors.New("no es un archivo .xlsx")
	}
	leer := func(nombre string, v any) error {
		f, err := zr.Open(nombre)
		if err != nil {
			return err
		}
		defer f.Close()
		return xml.NewDecoder(f).Decode(v)
	}
	type texto struct {
		T string `xml:"t"`
		R []struct {
			T string `xml:"t"`
		} `xml:"r"`
	}
	unir := func(t texto) string {
		s := t.T
		for _, r := range t.R {
			s += r.T
		}
		return s
	}
	var sst struct {
		SI []texto `xml:"si"`
	}
	leer("xl/sharedStrings.xml", &sst) // puede no existir
	// shortcut: siempre la primera hoja (sheet1.xml), que es la que exporta el cloud; si hiciera falta elegir hoja, leer workbook.xml.
	var hoja struct {
		Rows []struct {
			C []struct {
				R  string `xml:"r,attr"`
				T  string `xml:"t,attr"`
				V  string `xml:"v"`
				Is texto  `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := leer("xl/worksheets/sheet1.xml", &hoja); err != nil {
		return nil, err
	}
	filas := make([][]string, 0, len(hoja.Rows))
	for _, row := range hoja.Rows {
		var fila []string
		for i, c := range row.C {
			col := i
			if c.R != "" { // "AB12" → columna 27 (base 0)
				col = 0
				for _, ch := range c.R {
					if ch < 'A' || ch > 'Z' {
						break
					}
					col = col*26 + int(ch-'A'+1)
				}
				col--
			}
			v := c.V
			switch c.T {
			case "s":
				if n, err := strconv.Atoi(v); err == nil && n >= 0 && n < len(sst.SI) {
					v = unir(sst.SI[n])
				}
			case "inlineStr":
				v = unir(c.Is)
			}
			for len(fila) <= col {
				fila = append(fila, "")
			}
			fila[col] = v
		}
		filas = append(filas, fila)
	}
	return filas, nil
}

// Una hoja del Excel. Num marca las columnas que van como número; con Num, las filas con una celda «Total …» van en negrita (subtotales).
type hojaXlsx struct {
	Nombre string
	Cab    []string
	Filas  [][]string
	Num    []bool
}

// Arma un .xlsx con encabezado en negrita y autofiltro en cada hoja; las celdas «Solo Cloud», «Solo Manager» y «En los 2» van pintadas.
func armarXlsx(hojas []hojaXlsx) ([]byte, error) {
	estilo := map[string]int{"Solo Cloud": 2, "Solo Manager": 3, "En los 2": 4}
	col := func(i int) string {
		s := ""
		for i++; i > 0; i = (i - 1) / 26 {
			s = string(rune('A'+(i-1)%26)) + s
		}
		return s
	}
	hojaXML := func(h hojaXlsx) string {
		var hoja bytes.Buffer
		hoja.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
		fila := func(n int, vals []string, s int) {
			hoja.WriteString(`<row r="` + strconv.Itoa(n) + `">`)
			negrita := false
			for _, v := range vals {
				negrita = negrita || s == 0 && h.Num != nil && strings.HasPrefix(v, "Total ")
			}
			if negrita {
				s = 1
			}
			for i, v := range vals {
				if _, err := strconv.ParseFloat(v, 64); err == nil && i < len(h.Num) && h.Num[i] && n > 1 {
					hoja.WriteString(`<c r="` + col(i) + strconv.Itoa(n) + `" s="` + map[bool]string{false: "6", true: "7"}[negrita] + `"><v>` + v + `</v></c>`)
					continue
				}
				st := s
				if st == 0 {
					st = estilo[v]
				}
				// Fechas como fecha de Excel, para que su filtro agrupe por año, mes y día
				if d, err := time.Parse("2006-01-02", v); err == nil && s == 0 {
					dias := d.Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24
					hoja.WriteString(`<c r="` + col(i) + strconv.Itoa(n) + `" s="5"><v>` + strconv.Itoa(int(dias)) + `</v></c>`)
					continue
				}
				hoja.WriteString(`<c r="` + col(i) + strconv.Itoa(n) + `" t="inlineStr" s="` + strconv.Itoa(st) + `"><is><t xml:space="preserve">` + xmlEsc(v) + `</t></is></c>`)
			}
			hoja.WriteString(`</row>`)
		}
		fila(1, h.Cab, 1)
		for i, f := range h.Filas {
			fila(i+2, f, 0)
		}
		hoja.WriteString(`</sheetData><autoFilter ref="A1:` + col(len(h.Cab)-1) + strconv.Itoa(len(h.Filas)+1) + `"/></worksheet>`)
		return hoja.String()
	}
	relleno := func(rgb string) string {
		return `<fill><patternFill patternType="solid"><fgColor rgb="FF` + rgb + `"/></patternFill></fill>`
	}
	var tipos, lista, nombres, rels strings.Builder
	hojasXML := []struct{ n, c string }{}
	for i, h := range hojas {
		n := strconv.Itoa(i + 1)
		nom := xmlEsc(h.Nombre)
		tipos.WriteString(`<Override PartName="/xl/worksheets/sheet` + n + `.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`)
		lista.WriteString(`<sheet name="` + nom + `" sheetId="` + n + `" r:id="rId` + n + `"/>`)
		nombres.WriteString(`<definedName name="_xlnm._FilterDatabase" localSheetId="` + strconv.Itoa(i) + `" hidden="1">'` + nom + `'!$A$1:$` + col(len(h.Cab)-1) + `$` + strconv.Itoa(len(h.Filas)+1) + `</definedName>`)
		rels.WriteString(`<Relationship Id="rId` + n + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet` + n + `.xml"/>`)
		hojasXML = append(hojasXML, struct{ n, c string }{"xl/worksheets/sheet" + n + ".xml", hojaXML(h)})
	}
	partes := append([]struct{ n, c string }{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` + tipos.String() + `<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>` + lista.String() + `</sheets><definedNames>` + nombres.String() + `</definedNames></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + rels.String() + `<Relationship Id="rIdEstilos" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`},
		{"xl/styles.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts><fills count="5"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill>` +
			relleno("C6EFCE") + relleno("BDD7EE") + relleno("FFEB9C") + `</fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf/></cellStyleXfs><cellXfs count="8"><xf/><xf fontId="1" applyFont="1"/><xf fillId="2" applyFill="1"/><xf fillId="3" applyFill="1"/><xf fillId="4" applyFill="1"/><xf numFmtId="14" applyNumberFormat="1"/><xf numFmtId="4" applyNumberFormat="1"/><xf numFmtId="4" fontId="1" applyNumberFormat="1" applyFont="1"/></cellXfs></styleSheet>`},
	}, hojasXML...)
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, p := range partes {
		w, err := z.Create(p.n)
		if err != nil {
			return nil, err
		}
		io.WriteString(w, p.c)
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Recibe {cab, filas} (una hoja «Clientes») u {hojas: [{nombre, cab, filas, num}]}.
func handleXlsxSalida(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Cab   []string
		Filas [][]string
		Hojas []hojaXlsx
	}
	if r.Method != http.MethodPost || json.NewDecoder(io.LimitReader(r.Body, 100<<20)).Decode(&q) != nil {
		writeJSON(w, 400, map[string]string{"error": "petición inválida"})
		return
	}
	if len(q.Hojas) == 0 {
		q.Hojas = []hojaXlsx{{Nombre: "Clientes", Cab: q.Cab, Filas: q.Filas}}
	}
	for _, h := range q.Hojas {
		if len(h.Cab) == 0 || h.Nombre == "" {
			writeJSON(w, 400, map[string]string{"error": "petición inválida"})
			return
		}
	}
	b, err := armarXlsx(q.Hojas)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Write(b)
}
