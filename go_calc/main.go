// go_calc: a minimal MCP server (Streamable HTTP transport) exposing one
// "calc" tool for math expressions. No external dependencies.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const protocolVersion = "2025-06-18"

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Kept short on purpose: this text is sent to the model's context.
var calcTool = map[string]any{
	"name": "calc",
	"description": "Evaluate math expressions. Ops: + - * / % ^ ! (). " +
		"Funcs: sin cos tan asin acos atan atan2 sinh cosh tanh sqrt cbrt " +
		"ln log(x[,base]) log10 log2 exp pow abs floor ceil round trunc min max hypot fact rad deg. " +
		"Consts: pi e tau phi. Trig uses radians unless deg=true. Pure-integer expressions are exact.",
	"inputSchema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"expressions": map[string]any{
				"type":        "array",
				"items":       map[string]any{"type": "string"},
				"description": "One or more expressions; results returned one per line.",
			},
			"deg":    map[string]any{"type": "boolean", "description": "Use degrees for trig."},
			"digits": map[string]any{"type": "integer", "description": "Significant digits 1-17 (default 15)."},
		},
		"required": []string{"expressions"},
	},
}

func handle(req rpcRequest) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "go_calc", "version": "1.0.0"},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": []any{calcTool}}, nil
	case "tools/call":
		var p struct {
			Name      string `json:"name"`
			Arguments struct {
				Expressions []string `json:"expressions"`
				Deg         bool     `json:"deg"`
				Digits      int      `json:"digits"`
			} `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{-32602, "invalid params"}
		}
		if p.Name != "calc" {
			return nil, &rpcError{-32602, "unknown tool: " + p.Name}
		}
		lines := make([]string, len(p.Arguments.Expressions))
		anyErr := false
		for i, e := range p.Arguments.Expressions {
			v, err := Calc(e, p.Arguments.Deg, p.Arguments.Digits)
			if err != nil {
				lines[i] = "error: " + err.Error()
				anyErr = true
			} else {
				lines[i] = v
			}
		}
		return map[string]any{
			"content": []any{map[string]any{"type": "text", "text": strings.Join(lines, "\n")}},
			"isError": anyErr && len(lines) == 1,
		}, nil
	}
	return nil, &rpcError{-32601, "method not found: " + req.Method}
}

func mcpHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		// No server-initiated SSE stream; this server is request/response only.
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req rpcRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
		return
	}
	// Notifications (no id) get 202 Accepted with no body.
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	result, rerr := handle(req)
	writeJSON(w, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result, Error: rerr})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// runCLI evaluates expressions given as args (or stdin lines when the only
// arg is "-") and prints one result per line. Returns the process exit code.
func runCLI(exprs []string, deg bool, digits int) int {
	if len(exprs) == 1 && exprs[0] == "-" {
		exprs = nil
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			if line := strings.TrimSpace(sc.Text()); line != "" {
				exprs = append(exprs, line)
			}
		}
	}
	code := 0
	for _, e := range exprs {
		v, err := Calc(e, deg, digits)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %s: %v\n", e, err)
			code = 1
			continue
		}
		fmt.Println(v)
	}
	return code
}

func main() {
	host := flag.String("host", "127.0.0.1", "listen host (server mode)")
	port := flag.Int("p", 9908, "listen port (server mode)")
	deg := flag.Bool("deg", false, "use degrees for trig (CLI mode)")
	digits := flag.Int("digits", DefaultDigits, "significant digits 1-17 (CLI mode)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage:\n  go_calc [-p port] [-host host]              run MCP server\n  go_calc [-deg] [-digits N] [--] expr ...    evaluate expressions\n  go_calc [-deg] [-digits N] -                evaluate lines from stdin")
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() > 0 {
		os.Exit(runCLI(flag.Args(), *deg, *digits))
	}
	if *port < 1 || *port > 65535 {
		fmt.Fprintf(os.Stderr, "invalid port: %d\n", *port)
		os.Exit(2)
	}

	addr := net.JoinHostPort(*host, strconv.Itoa(*port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		// Port already taken (e.g. another go_calc instance): exit quietly.
		if c, derr := net.DialTimeout("tcp", addr, time.Second); derr == nil {
			c.Close()
			os.Exit(0)
		}
		log.Fatal(err)
	}

	http.HandleFunc("/mcp", mcpHandler)
	fmt.Printf("go_calc MCP server listening on http://%s/mcp\n", addr)
	log.Fatal(http.Serve(ln, nil))
}
