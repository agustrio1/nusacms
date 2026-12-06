package blocks

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
)

const (
	maxTableRows = 50
	maxTableCols = 8
	maxTableCell = 2000
)

type tableData struct {
	Header  bool       `json:"header"`
	Caption string     `json:"caption,omitempty"`
	Rows    [][]string `json:"rows"`
}

// TableType adalah blok tabel: baris x kolom berisi HTML inline terbatas,
// dengan baris pertama opsional sebagai judul kolom.
func TableType() BlockType {
	return Func{TypeName: "table", NormalizeFn: normTable, RenderFn: renderTable, TextFn: textTable}
}

func normTable(e *Env, raw json.RawMessage) (json.RawMessage, error) {
	var d tableData
	if err := decode(raw, &d); err != nil {
		return nil, err
	}
	if len(d.Rows) < 1 || len(d.Rows) > maxTableRows {
		return nil, invalidf("tabel harus punya 1-%d baris", maxTableRows)
	}
	cols := 0
	for _, r := range d.Rows {
		if len(r) > maxTableCols {
			return nil, invalidf("tabel maksimal %d kolom", maxTableCols)
		}
		if len(r) > cols {
			cols = len(r)
		}
	}
	if cols == 0 {
		return nil, invalidf("tabel tidak boleh kosong")
	}

	// Semua baris disamakan lebarnya agar tabel selalu persegi.
	rows := make([][]string, len(d.Rows))
	for i, r := range d.Rows {
		out := make([]string, cols)
		for j := range r {
			s, err := e.inline(r[j], maxTableCell)
			if err != nil {
				return nil, err
			}
			out[j] = s
		}
		rows[i] = out
	}
	d.Rows = rows

	var err error
	if d.Caption, err = line(d.Caption, 300); err != nil {
		return nil, err
	}
	return marshal(d)
}

func renderTable(e *Env, w *strings.Builder, raw json.RawMessage) error {
	var d tableData
	if err := decode(raw, &d); err != nil {
		return err
	}
	if len(d.Rows) < 1 || len(d.Rows) > maxTableRows {
		return invalidf("jumlah baris tabel tidak valid")
	}

	empty := true
	writeRow := func(b *strings.Builder, r []string, tag string) {
		b.WriteString("<tr>")
		for i, c := range r {
			if i >= maxTableCols {
				break
			}
			text := e.Reg.inline.Sanitize(c) // sanitasi ulang saat render
			if strings.TrimSpace(text) != "" {
				empty = false
			}
			if tag == "th" {
				b.WriteString(`<th scope="col">`)
			} else {
				b.WriteString("<td>")
			}
			b.WriteString(text)
			b.WriteString("</" + tag + ">")
		}
		b.WriteString("</tr>")
	}

	var head, body strings.Builder
	for i, r := range d.Rows {
		if d.Header && i == 0 {
			writeRow(&head, r, "th")
		} else {
			writeRow(&body, r, "td")
		}
	}
	if empty {
		return nil
	}

	w.WriteString(`<figure class="nusa-block nusa-table"><div class="nusa-table-scroll"><table>`)
	if d.Caption != "" {
		fmt.Fprintf(w, "<caption>%s</caption>", html.EscapeString(d.Caption))
	}
	if head.Len() > 0 {
		w.WriteString("<thead>" + head.String() + "</thead>")
	}
	if body.Len() > 0 {
		w.WriteString("<tbody>" + body.String() + "</tbody>")
	}
	w.WriteString("</table></div></figure>\n")
	return nil
}

func textTable(e *Env, raw json.RawMessage) string {
	var d tableData
	if decode(raw, &d) != nil {
		return ""
	}
	var lines []string
	for _, r := range d.Rows {
		var cells []string
		for _, c := range r {
			if s := e.stripHTML(c); s != "" {
				cells = append(cells, s)
			}
		}
		if len(cells) > 0 {
			lines = append(lines, strings.Join(cells, " "))
		}
	}
	return strings.Join(lines, "\n")
}
