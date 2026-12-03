// horus install-comfy-mcp and horus register: the handlers of the two MCP
// steps of a setup. The work is in the
// service internal/provision, which runs its programs through the
// provision.Programs that cmd/horus gives.
//
// Exit code 0 = done, 1 = the step failed, 2 = a flag that does not parse.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/hieplam/horus/internal/provision"
	"github.com/hieplam/horus/internal/settings"
)

// InstallComfyMCP is horus install-comfy-mcp.
func InstallComfyMCP(ctx context.Context, args []string, out, errOut io.Writer, programs provision.Programs) int {
	var o provision.ComfyMCPOptions
	fs := newFlags("horus install-comfy-mcp", errOut)
	fs.StringVar(&o.VenvPath, "venv-path", "", "folder of the virtual environment (default: <home>/.venvs/comfy-mcp)")
	fs.StringVar(&o.PythonVersion, "python-version", "3.12", "Python version for the Python Launcher (py.exe), or python<version> elsewhere")
	if code, done := parse(fs, args); done {
		return code
	}
	o.Stdout, o.Stderr = out, errOut
	if o.VenvPath == "" {
		o.VenvPath = settings.ComfyMCPVenv()
	}
	if err := provision.InstallComfyMCP(ctx, programs, o); err != nil {
		fmt.Fprintln(errOut, "horus install-comfy-mcp:", err)
		return 1
	}
	return 0
}

// ComfyMCP is horus comfy-mcp, the command of the comfy-mcp entry of
// .mcp.json. It runs the comfy MCP server with the streams in, out and
// errOut, and gives its exit code. It writes nothing to out itself: an MCP
// client reads out. The arguments after the flags (or after --) go to
// comfy-mcp.
func ComfyMCP(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, programs provision.Programs) int {
	var r provision.ComfyMCPRun
	fs := newFlags("horus comfy-mcp", errOut)
	fs.StringVar(&r.VenvPath, "venv-path", "", "folder of the venv of horus install-comfy-mcp (default: <home>/.venvs/comfy-mcp)")
	fs.Usage = func() {
		fmt.Fprintln(errOut, "Usage: horus comfy-mcp [flags] [-- arguments for comfy-mcp]")
		fmt.Fprintln(errOut, "")
		fmt.Fprintln(errOut, "Runs the comfy MCP server (comfy-mcp) over stdio, for the comfy-mcp entry of .mcp.json.")
		fmt.Fprintln(errOut, "It finds comfy-mcp in the venv of horus install-comfy-mcp, then on the PATH.")
		fmt.Fprintln(errOut, "It sets COMFY_BIN to the comfy next to comfy-mcp when COMFY_BIN is not set.")
		fmt.Fprintln(errOut, "The exit code is the exit code of comfy-mcp.")
		fmt.Fprintln(errOut, "")
		fs.PrintDefaults()
	}
	if code, done := parse(fs, args); done {
		return code
	}
	if r.VenvPath == "" {
		r.VenvPath = settings.ComfyMCPVenv()
	}
	r.Args = fs.Args()
	r.ComfyBinSet = os.Getenv("COMFY_BIN") != ""
	r.Stdin, r.Stdout, r.Stderr = in, out, errOut
	code, err := provision.RunComfyMCP(ctx, programs, r)
	if err != nil {
		fmt.Fprintln(errOut, "horus comfy-mcp:", err)
	}
	return code
}

// Register is horus register. Exit code 2 is a flag that does not parse, or a
// client name that is not claude or codex.
func Register(ctx context.Context, args []string, out, errOut io.Writer, programs provision.Programs) int {
	fs := newFlags("horus register", errOut)
	client := fs.String("client", provision.ClientClaude, "the client to register the server for: "+provision.ClientNames)
	rootFlag := fs.String("root", "", "the horus repo folder (with workflows/) to pass as HORUS_ROOT (default: the repo found from the current folder; none when there is no repo)")
	horus := fs.String("horus-path", "", "path of the horus program to register (default: this program)")
	docker := fs.Bool("docker", false, "register horus mcp in the stack: docker exec -i <stack>-api horus mcp (no -root, no -horus-path)")
	stack := fs.String("stack", settings.Stack(), "with -docker: the name of the stack (HORUS_STACK); the container is <stack>-api")
	overHTTP := fs.Bool("http", false, "register /mcp of horus api in the stack: http://127.0.0.1:<HORUS_API_PORT>/mcp, with the bearer token of the variable "+settings.APITokenVar+" (the config names the variable, not the token)")
	urlFlag := fs.String("url", "", "with -http: the address of /mcp of horus api on another device, for example http://192.168.1.20:8191/mcp (default: http://127.0.0.1:<HORUS_API_PORT>/mcp). No user part, no query and no fragment.")
	if code, done := parse(fs, args); done {
		return code
	}
	if *urlFlag != "" && !*overHTTP {
		fmt.Fprintln(errOut, "horus register: -url works only with -http.")
		return 2
	}
	if *client != provision.ClientClaude && *client != provision.ClientCodex {
		fmt.Fprintf(errOut, "horus register: unknown client %q. The clients are: %s.\n", *client, provision.ClientNames)
		return 2
	}
	root := *rootFlag
	if root == "" {
		root = settings.Root()
	}
	if root != "" {
		if abs, err := filepath.Abs(root); err == nil {
			root = abs
		}
	}
	o := provision.RegisterOptions{Client: *client, HorusPath: *horus, Root: root, AskDir: os.TempDir(), Stdout: out, Stderr: errOut}
	if *docker && *overHTTP {
		fmt.Fprintln(errOut, "horus register: -docker and -http are two ways in to the stack. Give one of them.")
		return 2
	}
	if *overHTTP && *urlFlag != "" {
		if err := provision.CheckMCPURL(*urlFlag); err != nil {
			fmt.Fprintln(errOut, "horus register:", err)
			return 2
		}
		o.URL, o.TokenVar, o.Root, o.HorusPath = *urlFlag, settings.APITokenVar, "", ""
	} else if *overHTTP {
		port, err := settings.APIPort()
		if err != nil {
			fmt.Fprintln(errOut, "horus register:", err)
			return 1
		}
		o.URL, o.TokenVar, o.Root, o.HorusPath = "http://127.0.0.1:"+strconv.Itoa(port)+"/mcp", settings.APITokenVar, "", ""
	}
	if *docker {
		if *stack == "" {
			fmt.Fprintln(errOut, "horus register: -stack is empty. Give the name of the stack, for example horus.")
			return 2
		}
		o.Container, o.Root, o.HorusPath = *stack+"-api", "", ""
	}
	if o.HorusPath == "" && o.Container == "" && o.URL == "" {
		self, err := os.Executable()
		if err != nil {
			fmt.Fprintln(errOut, "horus register:", err)
			return 1
		}
		o.HorusPath = self
	}
	if err := provision.Register(ctx, programs, o); err != nil {
		fmt.Fprintln(errOut, "horus register:", err)
		return 1
	}
	return 0
}
