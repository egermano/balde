package main

import (
	"io"
	"strings"

	"github.com/go-pdf/fpdf"
	"golang.org/x/image/font/gofont/goregular"
)

const (
	pdfMargin = 13.0
	pdfLine   = 5.0
)

func renderPDF(w io.Writer, r report) error {
	p := fpdf.New("L", "mm", "A4", "")
	p.SetMargins(pdfMargin, pdfMargin, pdfMargin)
	p.SetAutoPageBreak(false, pdfMargin)
	p.AddUTF8FontFromBytes("Go", "", goregular.TTF)
	p.SetTitle(r.Title, true)
	width, height := p.GetPageSize()
	bottom := height - pdfMargin
	addPage := func() {
		p.AddPage()
		p.SetTextColor(43, 53, 65)
		p.SetFont("Go", "", 10)
		p.CellFormat(0, 6, "BALDE / "+r.Source, "", 1, "L", false, 0, "")
		p.SetFont("Go", "", 18)
		p.CellFormat(0, 10, r.Title, "", 1, "L", false, 0, "")
		p.Ln(4)
	}
	addPage()
	for _, t := range r.Tables {
		if p.GetY()+24 > bottom {
			addPage()
		}
		if len(t.Rows) == 0 {
			p.SetFont("Go", "", 11)
			p.CellFormat(0, 7, t.Title, "", 1, "L", false, 0, "")
			p.SetFont("Go", "", 9)
			p.CellFormat(0, 7, "No rows to display.", "", 1, "L", false, 0, "")
			p.Ln(5)
			continue
		}

		widths := pdfColumnWidths(width-2*pdfMargin, t.Columns)
		header := func() {
			p.SetFont("Go", "", 11)
			p.SetTextColor(43, 53, 65)
			p.CellFormat(0, 7, t.Title, "", 1, "L", false, 0, "")
			p.SetFont("Go", "", 9)
			p.SetFillColor(238, 241, 245)
			for i, col := range t.Columns {
				p.CellFormat(widths[i], 6, col.Label, "", 0, pdfAlign(col), true, 0, "")
			}
			p.Ln(6)
		}
		header()
		for rowIndex, row := range t.Rows {
			lines := make([][]string, len(row))
			lineCount := 1
			for i, cell := range row {
				// Split paragraphs separately so embedded newlines aren't lost.
				for paragraph := range strings.SplitSeq(strings.ReplaceAll(cell.Text, "\r", ""), "\n") {
					split := p.SplitText(paragraph, widths[i]-3)
					if len(split) == 0 {
						split = []string{""}
					}
					lines[i] = append(lines[i], split...)
				}
				lineCount = max(lineCount, len(lines[i]))
			}
			room := int((bottom - p.GetY()) / pdfLine)
			freshPageRoom := int((bottom - (pdfMargin + 33)) / pdfLine)
			if lineCount > room && (room == 0 || lineCount <= freshPageRoom) {
				addPage()
				header()
			}
			for line := range lineCount {
				if p.GetY()+pdfLine > bottom {
					addPage()
					header()
				}
				p.SetFillColor(247, 249, 251)
				for i, columnLines := range lines {
					var text string
					if line < len(columnLines) {
						text = columnLines[line]
					}
					p.SetTextColor(36, 41, 47)
					if row[i].Negative {
						p.SetTextColor(155, 35, 35)
					}
					p.CellFormat(widths[i], pdfLine, text, "", 0, pdfAlign(t.Columns[i]), rowIndex%2 == 0, 0, "")
				}
				p.Ln(pdfLine)
			}
		}
		p.Ln(6)
	}
	return p.Output(w)
}

func pdfColumnWidths(width float64, columns []column) []float64 {
	weights := make([]float64, len(columns))
	total := 0.0
	for i, col := range columns {
		weights[i] = 1
		if col.Wide {
			weights[i] = 2.25
		}
		total += weights[i]
	}
	for i := range weights {
		weights[i] *= width / total
	}
	return weights
}

func pdfAlign(col column) string {
	if col.Numeric {
		return "R"
	}
	return "L"
}
