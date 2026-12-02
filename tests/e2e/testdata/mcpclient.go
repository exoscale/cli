package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// Keep stdin open until each response arrives, as a real MCP client does.
func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "exo", append([]string{"mcp", "serve"}, os.Args[1:]...)...)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		_ = in.Close()
		cancel()
		_ = cmd.Wait()
	}()
	encoder, decoder := json.NewEncoder(in), json.NewDecoder(out)
	id := 0
	rpc := func(method string, params any) error {
		id++
		if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
			return err
		}
		for {
			var data json.RawMessage
			if err := decoder.Decode(&data); err != nil {
				return err
			}
			var response struct {
				ID     int             `json:"id"`
				Error  json.RawMessage `json:"error"`
				Result struct {
					IsError bool `json:"isError"`
				} `json:"result"`
			}
			if err := json.Unmarshal(data, &response); err != nil {
				return err
			}
			if err := json.NewEncoder(os.Stdout).Encode(data); err != nil {
				return err
			}
			if response.ID != id {
				continue
			}
			if len(response.Error) != 0 || response.Result.IsError {
				return fmt.Errorf("%s failed: %s", method, data)
			}
			return nil
		}
	}
	if err := rpc("initialize", map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "e2e", "version": "1"}}); err != nil {
		return err
	}
	if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); err != nil {
		return err
	}
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	requests := json.NewDecoder(strings.NewReader(os.ExpandEnv(string(data))))
	for {
		var request struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := requests.Decode(&request); err == io.EOF {
			break
		} else if err != nil {
			return err
		}
		if err := rpc(request.Method, request.Params); err != nil {
			return err
		}
	}
	if err := in.Close(); err != nil {
		return err
	}
	return cmd.Wait()
}
