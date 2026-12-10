package main

import (
	_ "embed"
	"html/template"
	"io"
)

//go:embed report.html
var reportHTML string

var htmlReport = template.Must(template.New("report").Parse(reportHTML))

func renderHTML(w io.Writer, r report) error {
	return htmlReport.Execute(w, r)
}
