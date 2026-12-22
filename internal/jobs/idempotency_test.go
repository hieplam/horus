package jobs_test

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/jobs"
)

// showRequest is a request as the text of a failure: each value that the
// caller gave, also the values behind a pointer.
func showRequest(r jobs.Request) string {
	opt := func(p *int64) string {
		if p == nil {
			return "none"
		}
		return strconv.FormatInt(*p, 10)
	}
	seed := "none"
	if r.Seed != nil {
		seed = strconv.FormatUint(*r.Seed, 10)
	}
	return fmt.Sprintf("{tool %q, workflow %q, subject %q, seed %s, width %s, height %s, idempotency_key %q}",
		r.Tool, r.Workflow, r.Subject, seed, opt(r.Width), opt(r.Height), r.CallerKey)
}

// TestIdempotencyKeyKeepsTheContract gives the job queue generated calls of
// generate_image and reads the job rows. Two calls with the same
// idempotency_key give one key, and the same call two times gives the same
// result of the recipe (the first half). Two calls with two different values
// of idempotency_key give two keys (the second half). The dedupe is off
// (ADR 0027), so each call makes its own job row: the property is the key of
// the rows, which the later dedupe reads.
func TestIdempotencyKeyKeepsTheContract(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	ctx := context.Background()
	pick := func(vocab []string, n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = vocab[r.Intn(len(vocab))]
		}
		return out
	}
	subjectWords := strings.Fields("một con chim ưng trên nền xanh, a message queue & 3 laptops <b> flat vector Hà Nội.")
	spaces := []string{" ", "  ", "\t", "\n"}
	keyParts := []string{"blog", "header", "7", "Ảnh bìa", "cover 42", "a\nb", "generate_image", "K", "k", "é", "0"}
	sizes := []int64{512, 768, 1024, 1536}
	seeds := []uint64{0, 1, 42, math.MaxUint64}
	// body makes the arguments of one call, with no key of the caller.
	body := func() jobs.Request {
		q := jobs.Request{Tool: jobdata.ToolImage, Workflow: "it-illustration", WorkflowRev: "rev-" + strconv.Itoa(r.Intn(2)),
			DefaultWidth: 1024, DefaultHeight: 1024}
		for i, w := range pick(subjectWords, 1+r.Intn(12)) {
			if i > 0 {
				q.Subject += spaces[r.Intn(len(spaces))]
			}
			q.Subject += w
		}
		switch r.Intn(3) {
		case 0:
			s := seeds[r.Intn(len(seeds))]
			q.Seed = &s
		case 1:
			s := r.Uint64()
			q.Seed = &s
		}
		if r.Intn(2) == 0 {
			w, h := sizes[r.Intn(len(sizes))], sizes[r.Intn(len(sizes))]
			q.Width, q.Height = &w, &h
		}
		return q
	}
	callerKey := func() string {
		return strings.Join(pick(keyParts, 1+r.Intn(4)), []string{"", "-", " "}[r.Intn(3)])
	}
	// otherKey gives a key of the caller that is not k. It is often close to k.
	otherKey := func(k string) string {
		for {
			o := callerKey()
			switch r.Intn(6) {
			case 0:
				o = k + " "
			case 1:
				o = k + "\n"
			case 2:
				o = strings.ToUpper(k)
			case 3:
				o = " " + k
			case 4:
				o = jobdata.ToolImage + "\n" + k
			}
			if o != k {
				return o
			}
		}
	}
	for run := 0; run < 300; run++ {
		e := newEnv(t, jobs.Config{QueueTimeout: time.Hour, QueueMax: 100})
		first := body()
		first.CallerKey = callerKey()
		sameKey := body()
		sameKey.CallerKey = first.CallerKey
		otherKeyCall := first
		otherKeyCall.CallerKey = otherKey(first.CallerKey)
		// The calls: the first call, the first call again, another request
		// with the same key, and the first request with another key.
		calls := []jobs.Request{first, first, sameKey, otherKeyCall}
		prints := make([]jobs.Fingerprint, len(calls))
		keys := make([]string, len(calls))
		for i, c := range calls {
			fp, err := jobs.Recipe(c)
			if err != nil {
				t.Fatalf("run %d: the recipe of the request %s: %v", run, showRequest(c), err)
			}
			j := request()
			j.RequestHash, j.IdempotencyKey = fp.Hash, fp.Key
			j, err = e.svc.Submit(ctx, j)
			if err != nil {
				t.Fatalf("run %d: Submit of the request %s: %v", run, showRequest(c), err)
			}
			prints[i], keys[i] = fp, get(t, e, j.ID).IdempotencyKey
		}

		// The first half: the same key of the caller gives one key.
		if !strings.HasPrefix(keys[0], "k1:") || len(keys[0]) != len("k1:")+64 {
			t.Fatalf("run %d: first half: the job row has the key %q, want k1: and 64 hex characters, for the request %s",
				run, keys[0], showRequest(first))
		}
		if keys[1] != keys[0] || prints[1] != prints[0] {
			t.Fatalf("run %d: first half: the same call two times gives the keys %q and %q and the fingerprints %q and %q, want one key and one fingerprint, for the request %s",
				run, keys[0], keys[1], prints[0].Hash, prints[1].Hash, showRequest(first))
		}
		if keys[2] != keys[0] {
			t.Fatalf("run %d: first half: two calls with the same idempotency_key give the keys %q and %q, want one key, for the requests %s and %s",
				run, keys[0], keys[2], showRequest(first), showRequest(sameKey))
		}

		// The second half: two keys of the caller give two keys.
		if keys[3] == keys[0] || !strings.HasPrefix(keys[3], "k1:") {
			t.Fatalf("run %d: second half: two calls with two different values of idempotency_key give the keys %q and %q, want two keys that start with k1:, for the requests %s and %s",
				run, keys[0], keys[3], showRequest(first), showRequest(otherKeyCall))
		}

		// The queue counts the same: 3 of the 4 jobs share a key.
		sum, err := e.svc.Summary(ctx, t0)
		if err != nil {
			t.Fatalf("run %d: Summary: %v", run, err)
		}
		if sum.SameKeyToday != 3 {
			t.Fatalf("run %d: the queue counts %d jobs that share a key, want 3 of the 4 jobs, for the requests %s, %s and %s",
				run, sum.SameKeyToday, showRequest(first), showRequest(sameKey), showRequest(otherKeyCall))
		}
	}
}
