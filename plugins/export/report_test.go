package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

func TestPDFIncludesFinalRowAndRepeatsTableHeaders(t *testing.T) {
	tx := table{
		Title: "Transactions", Columns: []column{{Label: "Description", Wide: true}, {Label: "Amount", Numeric: true}},
	}
	for i := 1; i <= 100; i++ {
		tx.Rows = append(tx.Rows, []cell{{Text: fmt.Sprintf("Transação %03d", i)}, {Text: "-€123,45", Negative: true}})
	}
	var pdf bytes.Buffer
	if err := render(&pdf, report{Format: "pdf", Title: "Transactions", Source: "view transactions", Tables: []table{tx}}); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf.Bytes(), []byte("%PDF-")) {
		t.Fatal("artifact is not a PDF")
	}
	reader, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not available for extraction assertions")
	}
	cmd := exec.Command(reader, "-enc", "UTF-8", "-", "-")
	cmd.Stdin = &pdf
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Count(text, "Description") < 2 || !strings.Contains(text, "-€123,45") {
		t.Fatalf("expected repeated headers and selectable currency text:\n%s", text)
	}
	for i := 1; i <= 100; i++ {
		if !strings.Contains(text, fmt.Sprintf("Transação %03d", i)) {
			t.Fatalf("PDF omitted row %d", i)
		}
	}
}
