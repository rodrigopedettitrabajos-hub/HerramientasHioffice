// Clientes de Manager (SQL Server local, tabla CLIENTES) y lectura de un .xlsx, para comparar con los clientes del cloud.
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
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "github.com/microsoft/go-mssqldb"
)

// Arma la conexión con "equipo", "equipo,puerto" o "equipo\instancia" (como en SQL Server Management Studio).
func mssqlURL(servidor, base, usuario, clave string) string {
	u := &url.URL{Scheme: "sqlserver", User: url.UserPassword(usuario, clave)}
	host, port := servidor, ""
	if i := strings.LastIndex(host, ","); i >= 0 {
		host, port = strings.TrimSpace(host[:i]), strings.TrimSpace(host[i+1:])
	}
	if i := strings.Index(host, `\`); i >= 0 {
		host, u.Path = host[:i], host[i+1:]
	}
	u.Host = host
	if port != "" {
		u.Host = net.JoinHostPort(host, port)
	}
	q := url.Values{"database": {base}, "app name": {"Herramientas HiOffice"}, "dial timeout": {"10"}, "TrustServerCertificate": {"true"}}
	u.RawQuery = q.Encode()
	return u.String()
}

var reNombreBase = regexp.MustCompile(`^[\w\- ]{1,128}$`)

// Lee los clientes de Manager. Solo esta consulta fija: no se ejecuta SQL que venga de la página.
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
	if q.Servidor == "" || q.Usuario == "" || !reNombreBase.MatchString(q.Base) {
		writeJSON(w, 200, map[string]string{"error": "Faltan el servidor, la base o el usuario."})
		return
	}
	db, err := sql.Open("sqlserver", mssqlURL(q.Servidor, q.Base, q.Usuario, q.Clave))
	if err != nil {
		writeJSON(w, 200, map[string]string{"error": err.Error()})
		return
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, `SELECT CODCLIENTE, ISNULL(NOMBRECLIENTE,''), ISNULL(NOMBRECOMERCIAL,''), ISNULL(CIF,''), ISNULL(NIF20,''), ISNULL(DESCATALOGADO,'') FROM CLIENTES`)
	if err != nil {
		msg := err.Error()
		if strings.Contains(q.Servidor, `\`) {
			msg += ` — Si el nombre de la instancia no responde, prueba con el puerto: "equipo,1433".`
		}
		writeJSON(w, 200, map[string]string{"error": "No se pudo leer la base: " + msg})
		return
	}
	defer rows.Close()
	out := [][]string{}
	for rows.Next() {
		var cod int64
		var n, c, cif, nif, baja string
		if err := rows.Scan(&cod, &n, &c, &cif, &nif, &baja); err != nil {
			writeJSON(w, 200, map[string]string{"error": err.Error()})
			return
		}
		out = append(out, []string{strconv.FormatInt(cod, 10), n, c, cif, nif, baja})
	}
	if err := rows.Err(); err != nil {
		writeJSON(w, 200, map[string]string{"error": err.Error()})
		return
	}
	log.Printf("clientes %s/%s -> %d", q.Servidor, q.Base, len(out))
	writeJSON(w, 200, map[string]any{"clientes": out})
}

// Devuelve las filas de la primera hoja de un .xlsx (el archivo va en el cuerpo de la petición).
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
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	leer := func(name string, v any) error {
		f := files[name]
		if f == nil {
			return errors.New("falta " + name)
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		return xml.NewDecoder(io.LimitReader(rc, 200<<20)).Decode(v)
	}
	var ss struct {
		SI []struct {
			T string   `xml:"t"`
			R []string `xml:"r>t"`
		} `xml:"si"`
	}
	if files["xl/sharedStrings.xml"] != nil {
		if err := leer("xl/sharedStrings.xml", &ss); err != nil {
			return nil, err
		}
	}
	// La primera hoja según el libro (no siempre se llama sheet1.xml).
	var wb struct {
		Sheets []struct {
			RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	var rels struct {
		R []struct {
			Id     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	hoja := "xl/worksheets/sheet1.xml"
	if leer("xl/workbook.xml", &wb) == nil && leer("xl/_rels/workbook.xml.rels", &rels) == nil && len(wb.Sheets) > 0 {
		for _, x := range rels.R {
			if x.Id == wb.Sheets[0].RID {
				hoja = "xl/" + strings.TrimPrefix(strings.TrimPrefix(x.Target, "/xl/"), "/")
			}
		}
	}
	var sh struct {
		Rows []struct {
			C []struct {
				R  string `xml:"r,attr"`
				T  string `xml:"t,attr"`
				V  string `xml:"v"`
				IS string `xml:"is>t"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := leer(hoja, &sh); err != nil {
		return nil, err
	}
	out := make([][]string, 0, len(sh.Rows))
	for _, row := range sh.Rows {
		fila := []string{}
		for _, c := range row.C {
			col := 0
			for _, ch := range c.R {
				if ch < 'A' || ch > 'Z' {
					break
				}
				col = col*26 + int(ch-'A'+1)
			}
			if col == 0 {
				col = len(fila) + 1
			}
			for len(fila) < col {
				fila = append(fila, "")
			}
			v := c.V
			switch c.T {
			case "s":
				if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(ss.SI) {
					v = ss.SI[i].T + strings.Join(ss.SI[i].R, "")
				}
			case "inlineStr":
				v = c.IS
			}
			fila[col-1] = v
		}
		out = append(out, fila)
	}
	return out, nil
}
