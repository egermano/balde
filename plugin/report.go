package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sync"
)

// Report is a presentation-neutral document. Cells contain plain text, never markup.
type Report struct {
	Title  string        `json:"title"`
	Source string        `json:"source"`
	Tables []ReportTable `json:"tables"`
}

type ReportTable struct {
	Title   string         `json:"title"`
	Columns []ReportColumn `json:"columns"`
	Rows    [][]ReportCell `json:"rows"`
}

type ReportColumn struct {
	Label   string `json:"label"`
	Numeric bool   `json:"numeric,omitempty"`
	Wide    bool   `json:"wide,omitempty"`
}

type ReportCell struct {
	Text     string `json:"text"`
	Negative bool   `json:"negative,omitempty"`
}

const maxReportBytes = 32 * 1024 * 1024
const maxArtifactChunk = 256 * 1024

type reportExchange struct {
	request json.RawMessage
	mu      sync.Mutex
	data    []byte
	failed  bool
	done    bool
}

// RenderReport runs a verified report renderer with just the selected data.
// No other host data or write methods are available during this invocation.
func (r Runner) RenderReport(command, format string, report Report) ([]byte, error) {
	if format != "html" && format != "pdf" {
		return nil, fmt.Errorf("plugin: unsupported report format")
	}
	allowed := false
	for _, cap := range r.Entry.Capabilities {
		allowed = allowed || (cap.Type == CapCommand && cap.ReportExport && cap.Name == command)
	}
	if !allowed || !r.permitted(hostFunc{scope: "reports"}) {
		return nil, fmt.Errorf("plugin: report export capability and reports read permission are required")
	}
	request, err := json.Marshal(struct {
		Format string `json:"format"`
		Report
	}{format, report})
	if err != nil {
		return nil, err
	}
	if len(request) > maxReportBytes {
		return nil, fmt.Errorf("report data exceeds the 32 MiB export limit")
	}
	exchange := &reportExchange{request: request}
	r.report = exchange
	result, err := r.Run(command, nil)
	if err != nil {
		return nil, err
	}
	exchange.mu.Lock()
	defer exchange.mu.Unlock()
	exchange.done = true
	var artifact struct {
		Format string `json:"format"`
		Size   int    `json:"size"`
	}
	if json.Unmarshal(result.JSON, &artifact) != nil || exchange.failed ||
		artifact.Format != format || artifact.Size == 0 || artifact.Size != len(exchange.data) {
		return nil, fmt.Errorf("plugin: incomplete or invalid report artifact")
	}
	signature := "<!doctype html>"
	if format == "pdf" {
		signature = "%PDF-"
	}
	if !bytes.HasPrefix(exchange.data, []byte(signature)) {
		return nil, fmt.Errorf("plugin: invalid %s artifact", format)
	}
	return exchange.data, nil
}

func (e *reportExchange) append(params json.RawMessage) (json.RawMessage, *WireError) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var chunk struct {
		Offset int    `json:"offset"`
		Data   []byte `json:"data"`
	}
	if e.done || e.failed || json.Unmarshal(params, &chunk) != nil || chunk.Offset != len(e.data) ||
		len(chunk.Data) == 0 || len(chunk.Data) > maxArtifactChunk {
		e.failed = true
		return nil, &WireError{Code: -32602, Message: "E_PARAMS: invalid artifact chunk"}
	}
	if len(chunk.Data) > maxReportBytes-len(e.data) {
		e.failed = true
		return nil, &WireError{Code: -32000, Message: "artifact exceeds the 32 MiB export limit"}
	}
	e.data = append(e.data, chunk.Data...)
	return mustJSON(struct{}{}), nil
}
