// The arguments of a tool call: checked against the fields of the tool.
package mcpserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/hieplam/horus/internal/herr"
)

// args holds the checked arguments. A missing optional argument holds its default.
type args map[string]any

func (a args) str(name string) string {
	s, _ := a[name].(string)
	return s
}

func (a args) strPtr(name string) *string {
	if s, ok := a[name].(string); ok {
		return &s
	}
	return nil
}

func (a args) boolean(name string) bool {
	b, _ := a[name].(bool)
	return b
}

func (a args) intPtr(name string) *int64 {
	if n, ok := a[name].(int64); ok {
		return &n
	}
	return nil
}

// removedArgs are the arguments that horus no longer takes: the caller gives
// no file path and no overwrite flag (ADR 0054). A call with one of them gets
// INVALID_ARGUMENT, so that an old caller learns the change at once.
var removedArgs = []string{"out_path", "overwrite"}

// removedArgument gives INVALID_ARGUMENT for the first removed argument in
// raw, or nil.
func removedArgument(raw json.RawMessage) *herr.Error {
	in := map[string]json.RawMessage{}
	if t := bytes.TrimSpace(raw); len(t) > 0 && string(t) != "null" {
		if err := json.Unmarshal(t, &in); err != nil {
			return nil
		}
	}
	for _, name := range removedArgs {
		if _, ok := in[name]; ok {
			e := herr.New("INVALID_ARGUMENT", name+" is not an argument of this tool: horus writes the file into its output folder, and the result gives download_url for the file",
				map[string]any{"field": name})
			e.NextStep = "Remove " + name + " from the call. Then call again, and download the file from download_url when path is not on your machine."
			return e
		}
	}
	return nil
}

// maxKeyChars is the most characters of idempotency_key (ADR 0067).
const maxKeyChars = 200

// problem is one argument that fails the check, in details.problems.
type problem struct {
	Field   string `json:"field"`
	Problem string `json:"problem"`
}

// parseArgs checks the raw arguments against the fields (ADR 0067). An
// argument that the tool does not have, a missing required argument and a
// value of a wrong type give INVALID_ARGUMENT: the tool does no work.
func parseArgs(raw json.RawMessage, fields []field) (args, *herr.Error) {
	names := make([]string, len(fields))
	known := map[string]bool{}
	for i, x := range fields {
		names[i], known[x.name] = x.name, true
	}
	use := "This tool takes no arguments. Call it again with none."
	if len(names) > 0 {
		use = "Use only these arguments: " + strings.Join(names, ", ") + ". Then call the tool again."
	}
	in := map[string]json.RawMessage{}
	if t := bytes.TrimSpace(raw); len(t) > 0 && string(t) != "null" {
		if err := json.Unmarshal(t, &in); err != nil {
			e := herr.New("INVALID_ARGUMENT", "the arguments must be one JSON object", map[string]any{"field": "arguments", "arguments": names})
			e.NextStep = use
			return nil, e
		}
	}
	var unknown []string
	for name := range in {
		if !known[name] {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		e := herr.New("INVALID_ARGUMENT", unknown[0]+" is not an argument of this tool",
			map[string]any{"field": unknown[0], "got": gotOf(in[unknown[0]]), "unknown": unknown, "arguments": names})
		e.NextStep = use
		return nil, e
	}
	out := args{}
	var problems []problem
	for _, x := range fields {
		v, present := in[x.name]
		if !present {
			if !x.optional {
				problems = append(problems, problem{x.name, "is required"})
				continue
			}
			out[x.name] = x.def
			continue
		}
		val, msg := checkValue(v, x)
		if s, ok := val.(string); ok && msg == "" && x.name == "idempotency_key" && utf8.RuneCountInString(s) > maxKeyChars {
			msg = fmt.Sprintf("has %d characters; the most is %d", utf8.RuneCountInString(s), maxKeyChars)
		}
		if msg != "" {
			if strings.HasPrefix(msg, "must be ") {
				msg += ", not " + short(string(v), 40)
			}
			problems = append(problems, problem{x.name, msg})
			continue
		}
		out[x.name] = val
	}
	if len(problems) > 0 {
		e := herr.New("INVALID_ARGUMENT", problems[0].Field+" "+problems[0].Problem,
			map[string]any{"field": problems[0].Field, "problems": problems})
		if v, ok := in[problems[0].Field]; ok {
			e.Details["got"] = gotOf(v)
		}
		e.NextStep = "Correct each argument of details.problems. Then call the tool again."
		return nil, e
	}
	return out, nil
}

// gotOf gives the value that came, for the details of a refusal. A long value
// comes back as the start of its JSON text.
func gotOf(raw json.RawMessage) any {
	const most = 200
	if text := short(string(raw), most); text != string(raw) {
		return text
	}
	return raw
}

// short gives text, or its first most characters and three dots.
func short(text string, most int) string {
	if r := []rune(text); len(r) > most {
		return string(r[:most]) + "..."
	}
	return text
}

func checkValue(raw json.RawMessage, x field) (any, string) {
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, "is not valid JSON"
	}
	if v == nil {
		if x.nullable {
			return nil, ""
		}
	}
	switch x.base["type"] {
	case "string":
		if s, ok := v.(string); ok {
			return s, ""
		}
		return nil, "must be a string"
	case "boolean":
		if b, ok := v.(bool); ok {
			return b, ""
		}
		return nil, "must be true or false"
	case "array":
		if list, ok := v.([]any); ok {
			return list, ""
		}
		return nil, "must be a list"
	case "number":
		if n, ok := v.(json.Number); ok {
			if _, err := n.Float64(); err == nil {
				return n, ""
			}
		}
		return nil, "must be a number"
	case "integer":
		if n, ok := v.(json.Number); ok {
			if i, err := n.Int64(); err == nil {
				return i, ""
			}
			if b, ok := new(big.Int).SetString(n.String(), 10); ok {
				return b, "" // a whole number of any size is kept; the tool checks the range
			}
			if fl, err := n.Float64(); err == nil && fl == math.Trunc(fl) && math.Abs(fl) < 1<<53 {
				return int64(fl), ""
			}
			return nil, "must be an integer"
		}
		return nil, "must be an integer"
	}
	return v, ""
}
