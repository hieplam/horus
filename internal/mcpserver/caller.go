package mcpserver

import (
	"context"
	"errors"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// rootsWithin is how long callerOf waits for the roots of a client. A client
// that does not answer (a raw JSON-RPC client that ignores requests of the
// server) gives a caller without the folder. The wait comes before the insert
// of the job, so it also delays a call that gets QUEUE_FULL: it must stay far
// under the 2 s of the goal row cancel-and-deadline.
const rootsWithin = 500 * time.Millisecond

// inputRequestsFrom is the first protocol version where a server cannot send
// roots/list while a request runs. The server asks for the roots in the
// result of the call instead: an input request (multi round-trip, SEP-2322).
const inputRequestsFrom = "2026-07-28"

// rootsInput is the id of the input request roots/list. The client answers in
// the next call, in inputResponses under this id, and it sends this id back as
// requestState.
const rootsInput = "roots"

// errAskRoots tells guard to end the call with askRoots: the client must give
// its roots first. No job exists yet.
var errAskRoots = errors.New("ask the client for its roots")

// askRoots is the result that asks the client for its roots: an input request
// roots/list (SEP-2322), with no content. The client sends roots/list to
// itself, then calls the tool again with the same arguments and its roots.
func askRoots() *mcp.CallToolResult {
	return &mcp.CallToolResult{InputRequests: mcp.InputRequestMap{rootsInput: &mcp.ListRootsParams{}}, RequestState: rootsInput}
}

// rootsCache keeps the caller text of each session, so that a client that
// never answers costs rootsWithin one time, not at each call. A client that
// changes its roots keeps the text of its first call until the session ends.
var rootsCache struct {
	sync.Mutex
	m map[*mcp.ServerSession]string
}

const rootsCacheMax = 256

// callerOf names the client of the session, for the column caller of the
// Horus UI: the title of the client (else its name), then " · folder " and
// the last element of the first root of the client, when the client gives a
// root. A session without a client name gives "".
//
// A client on the protocol version 2026-07-28 or later that has the
// capability roots gets errAskRoots at its first call of the session. Its
// next call has the roots in inputResponses.
func callerOf(ctx context.Context, c *call) (string, error) {
	if c.req == nil || c.req.Session == nil {
		return "", nil
	}
	p := c.req.Session.InitializeParams()
	if p == nil || p.ClientInfo == nil {
		return "", nil
	}
	name := strings.TrimSpace(p.ClientInfo.Title)
	if name == "" {
		name = strings.TrimSpace(p.ClientInfo.Name)
	}
	if name == "" {
		return "", nil
	}
	var text string
	if res, ok := c.req.Params.InputResponses[rootsInput].(*mcp.ListRootsResult); ok {
		text = name + folderText(res)
	} else {
		rootsCache.Lock()
		cached, ok := rootsCache.m[c.req.Session]
		rootsCache.Unlock()
		if ok {
			return cached, nil
		}
		switch {
		case p.ProtocolVersion < inputRequestsFrom:
			text = withFolder(ctx, c, name)
		case p.Capabilities != nil && p.Capabilities.RootsV2 != nil && c.req.Params.RequestState != rootsInput:
			return "", errAskRoots
		default:
			// A client without roots, or a client that called again
			// without an answer.
			text = name
		}
	}
	rootsCache.Lock()
	if rootsCache.m == nil || len(rootsCache.m) >= rootsCacheMax {
		rootsCache.m = map[*mcp.ServerSession]string{}
	}
	rootsCache.m[c.req.Session] = text
	rootsCache.Unlock()
	return text, nil
}

// withFolder is name, then " · folder " and the first root of the client when
// the client answers roots/list in time. It is for a client on a protocol
// version before 2026-07-28: the server sends roots/list while the call runs.
func withFolder(ctx context.Context, c *call, name string) string {
	// The server cannot tell from the capabilities of the client whether it
	// has roots, so it asks. A client without roots answers with an error,
	// and the caller is the name only.
	rctx, cancel := context.WithTimeout(ctx, rootsWithin)
	defer cancel()
	res, err := c.req.Session.ListRoots(rctx, nil)
	if err != nil || res == nil {
		return name
	}
	return name + folderText(res)
}

// folderText is " · folder " and the last element of the first root of res,
// or "" when the first root has no folder.
func folderText(res *mcp.ListRootsResult) string {
	for _, r := range res.Roots {
		if r == nil {
			continue
		}
		if f := folderOfRoot(r.URI); f != "" {
			return " · folder " + f
		}
		break // only the first root counts
	}
	return ""
}

// folderOfRoot is the last element of the path of a root URI
// (file:///C:/work/blog gives "blog"), or "" when the URI has none.
func folderOfRoot(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return ""
	}
	p := strings.TrimRight(strings.ReplaceAll(u.Path, `\`, "/"), "/")
	if p == "" {
		return ""
	}
	b := path.Base(p)
	if b == "." || b == "/" || strings.HasSuffix(b, ":") {
		return ""
	}
	return b
}
