//go:build goal

package goal

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestNoOutPath is the oracle of the row no-out-path: generate_image and
// generate_speech take no out_path and no overwrite. horus picks the place of
// the file. The result gives download_url over stdio and over HTTP, and GET
// download_url gives the file.
//
// The suite reads the schema of both tools over stdio. It sends a call of
// generate_image with an out_path, which must get INVALID_ARGUMENT that names
// out_path. Then it makes 3 calls with no path: generate_image over stdio,
// generate_speech over stdio and generate_speech over HTTP (/mcp of the main
// listener). For each call it checks the result with checkDownload: the URL
// is http://127.0.0.1:<HORUS_API_PORT>/files/<job id>, and the download is
// byte for byte the file at the path of the result on the PC.
func TestNoOutPath(t *testing.T) {
	needReady(t)
	token := stackToken(t)
	base := "http://127.0.0.1:" + portOf(t, "HORUS_API_PORT", "8190")

	overStdio, err := openStdio()
	if err != nil {
		t.Fatalf("docker exec -i %s horus mcp gives no session: %v", apiContainer, err)
	}
	defer overStdio.close()
	overHTTP, err := openSession(base+"/mcp", token)
	if err != nil {
		t.Fatalf("/mcp of the main listener gives no session: %v", err)
	}
	defer overHTTP.close()

	// 1. The schema: no argument that names a place of a file.
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	raw, err := overStdio.request(ctx, "tools/list", map[string]any{})
	if err != nil {
		t.Fatalf("tools/list over stdio: %v", err)
	}
	var list struct {
		Tools []struct {
			Name        string `json:"name"`
			InputSchema struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatalf("tools/list over stdio: %v: %.300s", err, raw)
	}
	seen := 0
	for _, tool := range list.Tools {
		if tool.Name != "generate_image" && tool.Name != "generate_speech" {
			continue
		}
		seen++
		for _, arg := range []string{"out_path", "overwrite"} {
			if _, has := tool.InputSchema.Properties[arg]; has {
				t.Errorf("the schema of %s has the argument %s: the caller must not give the place of the file", tool.Name, arg)
			}
		}
	}
	if seen != 2 {
		t.Fatalf("tools/list over stdio has %d of the 2 tools generate_image and generate_speech", seen)
	}

	// 2. An old caller that still sends out_path gets INVALID_ARGUMENT that
	// names it, and horus writes no file there.
	old := imageArgs(seedOf(0))
	old["out_path"] = `C:\horus-goal-suite\must-not-exist.png`
	a, _, err := call(overStdio, "generate_image", old, time.Minute)
	switch {
	case err != nil:
		t.Errorf("generate_image with out_path over stdio: %v", err)
	case a.OK:
		t.Errorf("generate_image with out_path over stdio: ok is true, want INVALID_ARGUMENT that names out_path (path %v)", a.Result["path"])
	case a.Error == nil || a.Error.Code != "INVALID_ARGUMENT" || !strings.Contains(a.Error.Message+fmt.Sprint(a.Error.Details), "out_path"):
		t.Errorf("generate_image with out_path over stdio: want INVALID_ARGUMENT that names out_path, got: %s", failText("generate_image", "stdio", a))
	default:
		t.Logf("generate_image with out_path over stdio: INVALID_ARGUMENT: %s", a.Error.Message)
	}

	// 3. Three calls with no path, then the download of each file.
	calls := []struct {
		way    string
		client mcpClient
		tool   string
		args   map[string]any
		within time.Duration
		kind   fileKind
	}{
		{"stdio (docker exec -i horus-api horus mcp)", overStdio, "generate_image", imageArgs(seedOf(1)), imageWithin, pngFile},
		{"stdio (docker exec -i horus-api horus mcp)", overStdio, "generate_speech", map[string]any{"workflow": speechWorkflow, "text": speechText}, speechWithin, wavFile},
		{"HTTP (/mcp of the main listener)", overHTTP, "generate_speech", map[string]any{"workflow": speechWorkflow, "text": speechText}, speechWithin, wavFile},
	}
	reached := 0
	for _, c := range calls {
		a, took, err := call(c.client, c.tool, c.args, c.within)
		if err != nil {
			t.Errorf("%s over %s: %v", c.tool, c.way, err)
			continue
		}
		if !a.OK {
			t.Error(failText(c.tool, c.way, a))
			continue
		}
		t.Logf("%s over %s: ok after %.1f s", c.tool, c.way, took.Seconds())
		path, bad := checkDownload(t, c.tool+" over "+c.way, a.Result, base, token, c.kind)
		keepOnFailure(t, path)
		if len(bad) > 0 {
			t.Errorf("%s over %s: %s", c.tool, c.way, strings.Join(bad, "; "))
			continue
		}
		reached++
	}
	t.Logf("calls with no path whose file came through download_url: %d of %d", reached, len(calls))
}
