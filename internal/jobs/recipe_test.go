package jobs

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// The two workflow revisions of the vectors: WorkflowRev of a small manifest
// and graph (TestWorkflowRev checks them).
const (
	revA = "dd1d52408eb4e198491c6226f216f36cff1d362059f7dfcc314e0b6aa16a3c79"
	revB = "f558df07ffd5c763567e9ee1e174ed45f2d0d918873296504a9ecb267de2b573"
)

func u64(v uint64) *uint64 { return &v }
func i64(v int64) *int64   { return &v }

// base is the request of the vectors. Each vector changes one part.
func base() Request {
	return Request{Tool: "generate_image", Workflow: "it-illustration", WorkflowRev: revA,
		Subject: "A flat vector illustration: a message queue & 3 laptops", DefaultWidth: 1024, DefaultHeight: 1024}
}

func with(f func(r *Request)) Request {
	r := base()
	f(&r)
	return r
}

// vector is one fixed vector of recipe version 1: the input, the exact JSON
// text, its SHA-256 and the key. The Go code is the source of the values
// (ADR 0027): a change of a value is a change of the recipe, and needs a new
// version.
type vector struct {
	name string
	in   Request
	text string
	sha  string
	key  string
}

var vectors = []vector{
	{
		name: "a seed",
		in:   with(func(r *Request) { r.Seed = u64(42) }),
		text: `{"v":2,"tool":"generate_image","workflow":"it-illustration","workflow_rev":"dd1d52408eb4e198491c6226f216f36cff1d362059f7dfcc314e0b6aa16a3c79","subject":"A flat vector illustration: a message queue & 3 laptops","seed":"42","width":1024,"height":1024}`,
		sha:  "5009691a693a01a5639a35c0f130b18da5d2eb50db12fe769269d634c0b0ad0e",
		key:  "f1:5009691a693a01a5639a35c0f130b18da5d2eb50db12fe769269d634c0b0ad0e",
	},
	{
		name: "no seed",
		in:   base(),
		text: `{"v":2,"tool":"generate_image","workflow":"it-illustration","workflow_rev":"dd1d52408eb4e198491c6226f216f36cff1d362059f7dfcc314e0b6aa16a3c79","subject":"A flat vector illustration: a message queue & 3 laptops","seed":null,"width":1024,"height":1024}`,
		sha:  "b6001edf963f91ae577807b7fd7e6cb41bb87404fa002b0637a82993f8895679",
		key:  "",
	},
	{
		name: "a caller key",
		in:   with(func(r *Request) { r.Seed = u64(42); r.CallerKey = "blog-header-7" }),
		text: `{"v":2,"tool":"generate_image","workflow":"it-illustration","workflow_rev":"dd1d52408eb4e198491c6226f216f36cff1d362059f7dfcc314e0b6aa16a3c79","subject":"A flat vector illustration: a message queue & 3 laptops","seed":"42","width":1024,"height":1024}`,
		sha:  "5009691a693a01a5639a35c0f130b18da5d2eb50db12fe769269d634c0b0ad0e",
		key:  "k1:9afca5d3ea9f66d40dd9a6d9855e76b8876b01a340524fc932177341b921b00e",
	},
	{
		name: "spaces in the subject",
		in: with(func(r *Request) {
			r.Seed = u64(42)
			r.Subject = "  A flat   vector illustration:\ta message queue\n& 3 laptops  "
		}),
		text: `{"v":2,"tool":"generate_image","workflow":"it-illustration","workflow_rev":"dd1d52408eb4e198491c6226f216f36cff1d362059f7dfcc314e0b6aa16a3c79","subject":"A flat vector illustration: a message queue & 3 laptops","seed":"42","width":1024,"height":1024}`,
		sha:  "5009691a693a01a5639a35c0f130b18da5d2eb50db12fe769269d634c0b0ad0e",
		key:  "f1:5009691a693a01a5639a35c0f130b18da5d2eb50db12fe769269d634c0b0ad0e",
	},
	{
		name: "the default size",
		in:   with(func(r *Request) { r.Seed = u64(7) }),
		text: `{"v":2,"tool":"generate_image","workflow":"it-illustration","workflow_rev":"dd1d52408eb4e198491c6226f216f36cff1d362059f7dfcc314e0b6aa16a3c79","subject":"A flat vector illustration: a message queue & 3 laptops","seed":"7","width":1024,"height":1024}`,
		sha:  "4e473b5dc6d66a738453b3d51de8325be6d13575a4068b516c0e7016eac412bb",
		key:  "f1:4e473b5dc6d66a738453b3d51de8325be6d13575a4068b516c0e7016eac412bb",
	},
	{
		name: "the same size given",
		in:   with(func(r *Request) { r.Seed = u64(7); r.Width = i64(1024); r.Height = i64(1024) }),
		text: `{"v":2,"tool":"generate_image","workflow":"it-illustration","workflow_rev":"dd1d52408eb4e198491c6226f216f36cff1d362059f7dfcc314e0b6aa16a3c79","subject":"A flat vector illustration: a message queue & 3 laptops","seed":"7","width":1024,"height":1024}`,
		sha:  "4e473b5dc6d66a738453b3d51de8325be6d13575a4068b516c0e7016eac412bb",
		key:  "f1:4e473b5dc6d66a738453b3d51de8325be6d13575a4068b516c0e7016eac412bb",
	},
	{
		name: "another workflow_rev",
		in:   with(func(r *Request) { r.Seed = u64(42); r.WorkflowRev = revB }),
		text: `{"v":2,"tool":"generate_image","workflow":"it-illustration","workflow_rev":"f558df07ffd5c763567e9ee1e174ed45f2d0d918873296504a9ecb267de2b573","subject":"A flat vector illustration: a message queue & 3 laptops","seed":"42","width":1024,"height":1024}`,
		sha:  "ed55737814fa6d7def0e05b2a7866f1e05d439fba3fb279f3b6ffd88a246bafa",
		key:  "f1:ed55737814fa6d7def0e05b2a7866f1e05d439fba3fb279f3b6ffd88a246bafa",
	},
	{
		name: "the seed 2^64-1",
		in:   with(func(r *Request) { r.Seed = u64(18446744073709551615) }),
		text: `{"v":2,"tool":"generate_image","workflow":"it-illustration","workflow_rev":"dd1d52408eb4e198491c6226f216f36cff1d362059f7dfcc314e0b6aa16a3c79","subject":"A flat vector illustration: a message queue & 3 laptops","seed":"18446744073709551615","width":1024,"height":1024}`,
		sha:  "2f5ae31919962e39e816961a9e056fba2687a06f91977a37f75f45480cfc4a5f",
		key:  "f1:2f5ae31919962e39e816961a9e056fba2687a06f91977a37f75f45480cfc4a5f",
	},
}

// TestRecipeVectors checks the 8 fixed vectors of recipe version 2. The goal
// row idempotency-recorded counts its 12 passing subtests.
func TestRecipeVectors(t *testing.T) {
	if len(vectors) != 8 {
		t.Fatalf("%d vectors, want 8", len(vectors))
	}
	for _, v := range vectors {
		t.Run(v.name, func(t *testing.T) {
			// The SHA-256 of the fixed text, apart from the code under test.
			sum := sha256.Sum256([]byte(v.text))
			if hex.EncodeToString(sum[:]) != v.sha {
				t.Fatalf("the vector is wrong: SHA-256 of its text is %x, the vector says %s", sum, v.sha)
			}
			f, err := Recipe(v.in)
			if err != nil {
				t.Fatal(err)
			}
			if f.Text != v.text {
				t.Errorf("text:\n%s\nwant:\n%s", f.Text, v.text)
			}
			if f.Hash != v.sha {
				t.Errorf("hash %q, want %q", f.Hash, v.sha)
			}
			if f.Key != v.key {
				t.Errorf("key %q, want %q", f.Key, v.key)
			}
		})
	}
}

// TestRecipeRelations checks what the vectors mean together: the same request
// written two ways has one fingerprint, and each other change gives another.
func TestRecipeRelations(t *testing.T) {
	byName := map[string]vector{}
	for _, v := range vectors {
		byName[v.name] = v
	}
	same := [][2]string{
		{"a seed", "spaces in the subject"},
		{"the default size", "the same size given"},
		{"a seed", "a caller key"}, // the caller key changes the key, not the fingerprint
	}
	for _, p := range same {
		if byName[p[0]].sha != byName[p[1]].sha {
			t.Errorf("%q and %q must have one fingerprint", p[0], p[1])
		}
	}
	for _, other := range []string{"no seed", "another workflow_rev", "the seed 2^64-1", "the default size"} {
		if byName[other].sha == byName["a seed"].sha {
			t.Errorf("%q must have another fingerprint than %q", other, "a seed")
		}
	}
	for _, v := range vectors {
		switch {
		case v.in.CallerKey != "":
			if !strings.HasPrefix(v.key, "k1:") {
				t.Errorf("%s: a caller key gives k1:, got %q", v.name, v.key)
			}
		case v.in.Seed != nil:
			if v.key != "f1:"+v.sha {
				t.Errorf("%s: a seed gives f1: and the fingerprint, got %q", v.name, v.key)
			}
		default:
			if v.key != "" {
				t.Errorf("%s: no seed and no caller key gives no key, got %q", v.name, v.key)
			}
		}
	}
}

func TestWorkflowRev(t *testing.T) {
	if got := WorkflowRev([]byte(`{"name":"it-illustration"}`), []byte(`{"nodes":[]}`)); got != revA {
		t.Errorf("revision A %s, want %s", got, revA)
	}
	if got := WorkflowRev([]byte(`{"name":"it-illustration","version":2}`), []byte(`{"nodes":[]}`)); got != revB {
		t.Errorf("revision B %s, want %s", got, revB)
	}
	// The 0 byte keeps the two files apart: "ab"+"c" is not "a"+"bc".
	if WorkflowRev([]byte("ab"), []byte("c")) == WorkflowRev([]byte("a"), []byte("bc")) {
		t.Error("the revision does not keep the two files apart")
	}
}

// speechBase is the request of the speech vectors. Each vector changes one
// part.
func speechBase() SpeechRequest {
	return SpeechRequest{Workflow: "vi-speech", WorkflowRev: revA, Text: "Máy chủ nhận yêu cầu & trả lời <ngay>.", Voice: "Hải Đăng"}
}

func withSpeech(f func(r *SpeechRequest)) SpeechRequest {
	r := speechBase()
	f(&r)
	return r
}

// speechVector is one fixed vector of the recipe of generate_speech, version
// 1: the input, the exact JSON text and its SHA-256. The key is always "".
// The Go code is the source of the values (ADR 0027).
type speechVector struct {
	name string
	in   SpeechRequest
	text string
	sha  string
}

var speechVectors = []speechVector{
	{
		name: "no out_path",
		in:   speechBase(),
		text: `{"v":2,"tool":"generate_speech","workflow":"vi-speech","workflow_rev":"dd1d52408eb4e198491c6226f216f36cff1d362059f7dfcc314e0b6aa16a3c79","text":"Máy chủ nhận yêu cầu & trả lời <ngay>.","voice":"Hải Đăng"}`,
		sha:  "a76131c1a89df5f74eaa8bef61c37f38192af139e5a3248842e689753d642ae0",
	},
	{
		name: "spaces in the text",
		in:   withSpeech(func(r *SpeechRequest) { r.Text = "  Máy chủ   nhận yêu cầu\t&\ntrả lời <ngay>.  " }),
		text: `{"v":2,"tool":"generate_speech","workflow":"vi-speech","workflow_rev":"dd1d52408eb4e198491c6226f216f36cff1d362059f7dfcc314e0b6aa16a3c79","text":"Máy chủ nhận yêu cầu & trả lời <ngay>.","voice":"Hải Đăng"}`,
		sha:  "a76131c1a89df5f74eaa8bef61c37f38192af139e5a3248842e689753d642ae0",
	},
	{
		name: "a tag in the text",
		in:   withSpeech(func(r *SpeechRequest) { r.Text = "[cười] Máy chủ nhận yêu cầu & trả lời <ngay>." }),
		text: `{"v":2,"tool":"generate_speech","workflow":"vi-speech","workflow_rev":"dd1d52408eb4e198491c6226f216f36cff1d362059f7dfcc314e0b6aa16a3c79","text":"[cười] Máy chủ nhận yêu cầu & trả lời <ngay>.","voice":"Hải Đăng"}`,
		sha:  "6288aa60dcff0f088e5dcfd72cc384a0fa020f9e2f4d9f692a69214845b1fb00",
	},
	{
		name: "another voice",
		in:   withSpeech(func(r *SpeechRequest) { r.Voice = "Mai Anh" }),
		text: `{"v":2,"tool":"generate_speech","workflow":"vi-speech","workflow_rev":"dd1d52408eb4e198491c6226f216f36cff1d362059f7dfcc314e0b6aa16a3c79","text":"Máy chủ nhận yêu cầu & trả lời <ngay>.","voice":"Mai Anh"}`,
		sha:  "8b53f7718671f5461726895e5a1b2cef41d00b992849c509d014cdd987b36b6e",
	},
	{
		name: "another workflow_rev",
		in:   withSpeech(func(r *SpeechRequest) { r.WorkflowRev = revB }),
		text: `{"v":2,"tool":"generate_speech","workflow":"vi-speech","workflow_rev":"f558df07ffd5c763567e9ee1e174ed45f2d0d918873296504a9ecb267de2b573","text":"Máy chủ nhận yêu cầu & trả lời <ngay>.","voice":"Hải Đăng"}`,
		sha:  "b91a17643fc446988cb449b93d816845e67c0b47a560a997e65766ed1c4e6da1",
	},
}

// TestSpeechRecipeVectors checks the 5 fixed vectors of the recipe of
// generate_speech, version 2, and what they mean together: the same text
// with other white space has one fingerprint, each other change gives
// another, and no call has a key.
func TestSpeechRecipeVectors(t *testing.T) {
	if len(speechVectors) != 5 {
		t.Fatalf("%d vectors, want 5", len(speechVectors))
	}
	for _, v := range speechVectors {
		t.Run(v.name, func(t *testing.T) {
			// The SHA-256 of the fixed text, apart from the code under test.
			sum := sha256.Sum256([]byte(v.text))
			if hex.EncodeToString(sum[:]) != v.sha {
				t.Fatalf("the vector is wrong: SHA-256 of its text is %x, the vector says %s", sum, v.sha)
			}
			f, err := SpeechRecipe(v.in)
			if err != nil {
				t.Fatal(err)
			}
			if f.Text != v.text {
				t.Errorf("text:\n%s\nwant:\n%s", f.Text, v.text)
			}
			if f.Hash != v.sha {
				t.Errorf("hash %q, want %q", f.Hash, v.sha)
			}
			if f.Key != "" {
				t.Errorf("key %q, want none: generate_speech has no idempotency_key and no seed", f.Key)
			}
		})
	}
	seen := map[string]string{}
	for _, v := range speechVectors {
		if other, ok := seen[v.sha]; ok && !(other == "no out_path" && v.name == "spaces in the text") {
			t.Errorf("%q and %q have one fingerprint, want two", other, v.name)
		}
		if _, ok := seen[v.sha]; !ok {
			seen[v.sha] = v.name
		}
	}
	if speechVectors[0].sha != speechVectors[1].sha {
		t.Error("the same text with other white space must have one fingerprint")
	}
	// An image call and a speech call never share a fingerprint: the tool is in the text.
	for _, v := range vectors {
		if _, ok := seen[v.sha]; ok {
			t.Errorf("the image vector %q has the fingerprint of a speech vector", v.name)
		}
	}
	// The revision of a speech workflow: its manifest.json and one 0 byte.
	manifest := []byte(`{"name":"vi-speech","kind":"speech"}`)
	sum := sha256.Sum256(append(append([]byte{}, manifest...), 0))
	if got := WorkflowRev(manifest, nil); got != hex.EncodeToString(sum[:]) {
		t.Errorf("WorkflowRev of a manifest and no graph %s, want the SHA-256 of the manifest and one 0 byte %x", got, sum)
	}
}
