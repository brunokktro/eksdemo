package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"reflect"
	"testing"
)

// config runs `eksdemo mcp config` with the flags given and returns what it printed, decoded.
func config(t *testing.T, flags ...string) (command string, args []string) {
	t.Helper()

	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = write
	cmd := newCmdMcpConfig()
	cmd.SetArgs(flags)
	runErr := cmd.Execute()
	write.Close()
	os.Stdout = stdout
	if runErr != nil {
		t.Fatal(runErr)
	}

	var out bytes.Buffer
	io.Copy(&out, read)

	var decoded struct {
		McpServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("the output is not JSON: %v\n%s", err, out.String())
	}
	server, ok := decoded.McpServers["eksdemo"]
	if !ok || len(decoded.McpServers) != 1 {
		t.Fatalf("expected one server named eksdemo: %s", out.String())
	}

	return server.Command, server.Args
}

func TestMcpConfig(t *testing.T) {
	command, args := config(t)
	if command == "" || !reflect.DeepEqual(args, []string{"mcp"}) {
		t.Errorf("default: command %q, args %v", command, args)
	}
	if _, err := os.Stat(command); err != nil {
		t.Errorf("the command is not a file that exists: %v", err)
	}

	// The configuration of a read-only server must not carry the flag that allows changes.
	_, args = config(t, "--allow-changes")
	if !reflect.DeepEqual(args, []string{"mcp", "--allow-changes"}) {
		t.Errorf("with --allow-changes: args %v", args)
	}
}
