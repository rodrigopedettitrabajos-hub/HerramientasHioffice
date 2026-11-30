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
