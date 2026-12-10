package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
)

type report struct {
	Format string
	Title  string
	Source string
	Tables []table
}

type table struct {
	Title   string
	Columns []column
	Rows    [][]cell
}

type column struct {
	Label   string
	Numeric bool
	Wide    bool
}

type cell struct {
	Text     string
	Negative bool
}

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func main() {
	if len(os.Args) != 3 || os.Args[1] != "--balde-protocol" || os.Args[2] != "1" {
		fmt.Fprintln(os.Stderr, "Run this plugin through balde export --help.")
		os.Exit(1)
	}
	if err := serve(os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
}

func serve(in io.Reader, out io.Writer) error {
	dec, enc := json.NewDecoder(in), json.NewEncoder(out)
	var init message
	if err := dec.Decode(&init); err != nil {
		return err
	}
	var handshake struct{ Protocol int }
	if init.Method != "initialize" || json.Unmarshal(init.Params, &handshake) != nil || handshake.Protocol != 1 {
		return fmt.Errorf("invalid initialization")
	}
	if err := enc.Encode(message{JSONRPC: "2.0", ID: init.ID, Result: map[string]any{"name": "export", "protocol": 1}}); err != nil {
		return err
	}
	var request message
	if err := dec.Decode(&request); err != nil {
		return err
	}
	reply := message{JSONRPC: "2.0", ID: request.ID}
	var params struct {
		Command string
		Report  report
	}
	var err error
	if request.Method != "command/execute" || json.Unmarshal(request.Params, &params) != nil || params.Command != "export" {
		err = fmt.Errorf("invalid report export request")
	} else {
		var data bytes.Buffer
		if err = render(&data, params.Report); err == nil {
			err = sendArtifact(dec, enc, data.Bytes())
			reply.Result = map[string]any{"text": "", "json": map[string]any{"format": params.Report.Format, "size": data.Len()}}
		}
	}
	if err != nil {
		reply.Result = nil
		reply.Error = &rpcError{Code: -32000, Message: err.Error()}
	}
	return enc.Encode(reply)
}

func render(w io.Writer, r report) error {
	for _, table := range r.Tables {
		if len(table.Columns) == 0 {
			return fmt.Errorf("report table has no columns")
		}
		for _, row := range table.Rows {
			if len(row) != len(table.Columns) {
				return fmt.Errorf("invalid report row width")
			}
		}
	}
	switch r.Format {
	case "html":
		return renderHTML(w, r)
	case "pdf":
		return renderPDF(w, r)
	default:
		return fmt.Errorf("unsupported report format")
	}
}

func sendArtifact(dec *json.Decoder, enc *json.Encoder, data []byte) error {
	if len(data) > 32*1024*1024 {
		return fmt.Errorf("artifact exceeds the 32 MiB export limit")
	}
	id, offset := int64(100), 0
	for chunk := range slices.Chunk(data, 256*1024) {
		params, err := json.Marshal(struct {
			Offset int    `json:"offset"`
			Data   []byte `json:"data"`
		}{offset, chunk})
		if err != nil {
			return err
		}
		if err := enc.Encode(message{JSONRPC: "2.0", ID: id, Method: "host/appendArtifact", Params: params}); err != nil {
			return err
		}
		var reply message
		if err := dec.Decode(&reply); err != nil || reply.ID != id {
			return fmt.Errorf("artifact transfer interrupted")
		}
		if reply.Error != nil {
			return fmt.Errorf("host rejected artifact transfer")
		}
		offset += len(chunk)
		id++
	}
	return nil
}
