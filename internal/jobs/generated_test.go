// Generated tests of the pure rules of the job queue. A generated test makes
// many random inputs from a seed, and one law judges each result. The tests
// of paths_test.go, recipe_test.go and rules_test.go give fixed cases. These
// tests give the laws that hold for each input.
//
// Each law runs two times: with the seed 1, and with a seed from the clock.
// A failure prints its seed and its input. To run a law again with that
// seed:
//
//	HORUS_GEN_SEED=<seed> go test ./internal/jobs -run <test name>

package jobs

import (
	"fmt"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hieplam/horus/internal/settings"
)

// genRuns is the count of inputs of one seed.
const genRuns = 2000

// generated runs law with genRuns inputs for each seed: the seed of
// HORUS_GEN_SEED when it is set, else the seed 1 and a seed from the clock.
// law makes one input from r and returns "" when the law holds, else the
// input and the difference.
func generated(t *testing.T, law func(r *rand.Rand) string) {
	t.Helper()
	seeds := []int64{1, time.Now().UnixNano()}
	if s := os.Getenv("HORUS_GEN_SEED"); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			t.Fatalf("HORUS_GEN_SEED=%q is not a whole number", s)
		}
		seeds = []int64{n}
	}
	for _, seed := range seeds {
		r := rand.New(rand.NewSource(seed))
		for i := 0; i < genRuns; i++ {
			if fault := law(r); fault != "" {
				t.Fatalf("input %d of the seed %d breaks the law:\n%s\nrun it again: HORUS_GEN_SEED=%d go test ./internal/jobs -run '^%s$'", i+1, seed, fault, seed, t.Name())
			}
		}
	}
}

// pick gives one of the values.
func pick[T any](r *rand.Rand, values ...T) T { return values[r.Intn(len(values))] }

// The parts of a generated path: names in both cases, a name with a space,
// a name with a letter that is not ASCII, the "." part, the ".." part and
// the empty part (two separators).
var genParts = []string{"a", "A", "b", "Out", "out", "my pictures", "é", "É", "x.png", ".", "..", ""}

// genRest gives 0 to 5 path parts, joined with "/".
func genRest(r *rand.Rand) string {
	parts := make([]string, r.Intn(6))
	for i := range parts {
		parts[i] = pick(r, genParts...)
	}
	return strings.Join(parts, "/")
}

// genName gives a path of 1 to 3 names with no ".", ".." or empty part.
func genName(r *rand.Rand) string {
	parts := make([]string, 1+r.Intn(3))
	for i := range parts {
		parts[i] = pick(r, "a", "A", "b", "Out", "my pictures", "é", "x.png")
	}
	return strings.Join(parts, "/")
}

// genRoot gives the start of an absolute host path of the style.
func genRoot(r *rand.Rand, style PathStyle) string {
	if style != PathWindows {
		return "/"
	}
	return pick(r, "C:/", "c:/", "D:/", "//nas/share/", "//NAS/Share/")
}

// separators writes a Windows path with "\", "/" or both. A path of another
// style stays as it is.
func separators(r *rand.Rand, p string, style PathStyle) string {
	if style != PathWindows {
		return p
	}
	b := []byte(p)
	back := r.Intn(3) // 0: each "/", 1: each "\", 2: a mix
	for i := range b {
		if b[i] == '/' && (back == 1 || back == 2 && r.Intn(2) == 0) {
			b[i] = '\\'
		}
	}
	return string(b)
}

// genBelow gives an absolute host path of the style below the folder dir:
// dir, a separator and 0 to 5 parts.
func genBelow(r *rand.Rand, style PathStyle, dir string) string {
	return separators(r, strings.TrimRight(dir, `/\`)+"/"+genRest(r), style)
}

var genStyles = []PathStyle{PathWindows, PathMacOS, PathLinux}

// isDrive tells if the Windows path p starts with a drive letter.
func isDrive(p string) bool { return len(p) >= 2 && p[1] == ':' }

// respell gives a second spelling of the absolute host path p that names the
// same file: after a separator a part that changes nothing (one more
// separator, a "." part, a name and ".."), and on Windows the other
// separator. The case stays.
func respell(r *rand.Rand, p string, style PathStyle) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		b.WriteByte(p[i])
		// The start \\server\share\ of a Windows path is its volume, not a
		// list of parts: it ends at the 4th separator.
		volume := style == PathWindows && !isDrive(p) && strings.Count(strings.ReplaceAll(p[:i+1], `\`, "/"), "/") < 4
		if (p[i] == '/' || style == PathWindows && p[i] == '\\') && !volume {
			b.WriteString(pick(r, "", "", "/", "./", "zz/../"))
		}
	}
	return separators(r, b.String(), style)
}

// TestGeneratedCleanPath gives the laws of the clean of a host path, through
// ToContainer, for each style.
//
// Law 1: a clean path is clean. ToContainer of the host path that ToContainer
// gave gives the same two paths.
//
// Law 2: the spelling does not count. A second spelling of the same path (see
// respell) gets the same answer: the same two paths, or a refusal for both.
// On Windows and macOS the case can also differ: the two answers are then the
// same but for the case.
//
// Law 3: a ".." part at the root stays at the root. On Windows the root is
// the drive or the share \\server\share, so no ".." part leaves the share.
func TestGeneratedCleanPath(t *testing.T) {
	generated(t, func(r *rand.Rand) string {
		style := pick(r, genStyles...)
		s := genPaths(r, style)
		d := pick(r, s.Dirs...)
		p := genBelow(r, style, d.Host)
		c, host, ok := s.ToContainer(p)
		what := fmt.Sprintf("the shared folders %+v (%s): ToContainer(%q) = %q %q %v", s.Dirs, style, p, c, host, ok)

		if ok {
			if c2, host2, ok := s.ToContainer(host); !ok || c2 != c || host2 != host {
				return fmt.Sprintf("%s\nToContainer(%q) = %q %q %v: a clean path is not clean", what, host, c2, host2, ok)
			}
		}

		other := respell(r, p, style)
		same := func(a, b string) bool { return a == b }
		if s.fold() && r.Intn(2) == 0 {
			other = pick(r, strings.ToUpper, strings.ToLower)(other)
			same = strings.EqualFold
		}
		c2, host2, ok2 := s.ToContainer(other)
		if ok2 != ok || !same(c2, c) || !same(host2, host) {
			return fmt.Sprintf("%s\nToContainer(%q) = %q %q %v\nthe two spellings name one path", what, other, c2, host2, ok2)
		}

		// genPaths starts each host folder with a root of genRoot: the drive
		// (3 bytes), the share or "/".
		slash := strings.ReplaceAll(d.Host, `\`, "/")
		root := slash[:1]
		switch {
		case style == PathWindows && isDrive(slash):
			root = slash[:3]
		case style == PathWindows:
			parts := strings.SplitN(slash, "/", 5) // "", "", server, share, rest
			root = strings.Join(parts[:4], "/") + "/"
		}
		rest := strings.TrimRight(slash[len(root):], "/") + "/" + genName(r)
		in, inHost, ok := s.ToContainer(separators(r, root+rest, style))
		up := separators(r, root+pick(r, "../", "../../", "a/../../")+rest, style)
		if got, gotHost, gotOK := s.ToContainer(up); !ok || !gotOK || got != in || gotHost != inHost {
			return fmt.Sprintf("the shared folders %+v (%s): ToContainer(%q) = %q %q %v, want %q %q: a \"..\" part at the root %q stays at the root", s.Dirs, style, up, got, gotHost, gotOK, in, inHost, root)
		}
		return ""
	})
}

// genPaths gives 1 to 3 shared folders of the style. No host folder is in
// another one, and each container folder is its own folder.
func genPaths(r *rand.Rand, style PathStyle) Paths {
	n := 1 + r.Intn(3)
	dirs := make([]settings.SharedDir, n)
	for i := range dirs {
		// The first part has the number of the folder, so that no folder is
		// in another one, also when the case does not count.
		host := genRoot(r, style) + fmt.Sprintf("dir%d/", i) + genName(r)
		if r.Intn(2) == 0 {
			host += "/"
		}
		dirs[i] = settings.SharedDir{Host: separators(r, host, style), Container: fmt.Sprintf("/shared/d%d", i)}
	}
	return Paths{Dirs: dirs, Style: style}
}

// TestGeneratedPathsRoundTrip gives the laws of ToContainer and ToHost for a
// host path in a shared folder, in each style.
//
// Law 1: the container path is the container folder of the shared folder,
// then the names after the shared folder, in the case that the caller wrote.
//
// Law 2: there and back. ToHost of the container path gives the host path
// that ToContainer cleaned. On Windows and macOS the case of the shared
// folder can differ, because the host path of ToHost has the case of
// HORUS_SHARED_DIRS.
//
// Law 3: the host path of ToHost goes to the same container path again.
//
// Law 4: a host path has the form of the host. A host path of a Windows PC
// has "\" between its parts and no "/", and its drive letter is a capital.
func TestGeneratedPathsRoundTrip(t *testing.T) {
	generated(t, func(r *rand.Rand) string {
		style := pick(r, genStyles...)
		s := genPaths(r, style)
		d := pick(r, s.Dirs...)
		folder, name := strings.TrimRight(d.Host, `/\`), genName(r)
		if s.fold() && r.Intn(2) == 0 {
			write := pick(r, strings.ToUpper, strings.ToLower)
			folder, name = write(folder), write(name)
		}
		p := folder + "/" + name
		p = separators(r, p, style)
		what := fmt.Sprintf("the shared folders %+v (%s), the host path %q", s.Dirs, style, p)

		c, host, ok := s.ToContainer(p)
		if !ok {
			return what + ": ToContainer says that the path is not in a shared folder"
		}
		if want := d.Container + "/" + name; c != want {
			return fmt.Sprintf("%s: the container path is %q, want %q", what, c, want)
		}
		back, ok := s.ToHost(c)
		if !ok {
			return fmt.Sprintf("%s: ToHost(%q) says that the path is not in a shared folder", what, c)
		}
		if back != host && !(s.fold() && strings.EqualFold(back, host)) {
			return fmt.Sprintf("%s: ToContainer cleaned it to %q, but ToHost(%q) = %q", what, host, c, back)
		}
		if style == PathWindows && strings.Contains(host+back, "/") {
			return fmt.Sprintf("%s: the host paths %q and %q of a Windows PC have a \"/\"", what, host, back)
		}
		if style == PathWindows && isDrive(host) && host[:1] != strings.ToUpper(host[:1]) {
			return fmt.Sprintf("%s: the drive letter of the host path %q is not a capital", what, host)
		}
		c2, _, ok := s.ToContainer(back)
		if !ok || c2 != c {
			return fmt.Sprintf("%s: the container path is %q, but ToContainer(%q) = %q, %v", what, c, back, c2, ok)
		}
		return ""
	})
}

// TestGeneratedPathsStayInside gives the law of a host path that leaves its
// shared folder: when the path has more ".." parts than names after the
// folder, ToContainer refuses it, or its container path is in the container
// folder of a shared folder. No host path gives a container path outside
// each container folder.
//
// A folder beside a shared folder, whose name starts with the name of the
// shared folder (pictures-2 beside pictures), is not in the shared folder.
func TestGeneratedPathsStayInside(t *testing.T) {
	generated(t, func(r *rand.Rand) string {
		style := pick(r, genStyles...)
		s := genPaths(r, style)
		d := pick(r, s.Dirs...)
		beside := separators(r, strings.TrimRight(d.Host, `/\`)+pick(r, "-2", "2", " copy")+"/"+genName(r), style)
		if c, _, ok := s.ToContainer(beside); ok {
			return fmt.Sprintf("the shared folders %+v (%s): ToContainer(%q) = %q, but the path is in a folder beside the shared folder", s.Dirs, style, beside, c)
		}
		p := separators(r, strings.TrimRight(d.Host, `/\`)+"/"+genRest(r), style)
		c, _, ok := s.ToContainer(p)
		if !ok {
			return ""
		}
		for _, dir := range s.Dirs {
			if c == dir.Container || strings.HasPrefix(c, dir.Container+"/") {
				return ""
			}
		}
		return fmt.Sprintf("the shared folders %+v (%s): ToContainer(%q) = %q, which is in no container folder", s.Dirs, style, p, c)
	})
}

// modelStart is the model of EstimateStart: a second way to get the same
// answer. Each slot can start a job at the time when it is free, and then
// again after each run. The queued job at the place pos starts at the
// pos-th earliest of those times of all slots.
func modelStart(now time.Time, pos, slots int, running []time.Time, run time.Duration) time.Time {
	slots = max(slots, len(running), 1)
	var starts []time.Time
	for i := 0; i < slots; i++ {
		free := now
		if i < len(running) && running[i].Add(run).After(now) {
			free = running[i].Add(run)
		}
		for k := 0; k < pos; k++ {
			starts = append(starts, free.Add(time.Duration(k)*run))
		}
	}
	sort.Slice(starts, func(a, b int) bool { return starts[a].Before(starts[b]) })
	return starts[pos-1]
}

// TestGeneratedEstimateStart gives the laws of EstimateStart.
//
// Law 1: the estimated start is the start of the model (modelStart).
//
// Law 2: no start is in the past, and the job at the next place does not
// start before the job at this place.
func TestGeneratedEstimateStart(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	generated(t, func(r *rand.Rand) string {
		run := time.Duration(1+r.Intn(600)) * time.Second
		slots := r.Intn(5) // 0 is a wrong setting: it counts as 1
		running := make([]time.Time, r.Intn(5))
		for i := range running {
			// A running job started up to 2 runs before now: a job can run
			// for longer than the mean run time.
			running[i] = now.Add(-time.Duration(r.Int63n(int64(2 * run))))
		}
		pos := 1 + r.Intn(40)
		what := fmt.Sprintf("pos %d, slots %d, run %s, running since %v before now", pos, slots, run, ages(now, running))

		got := EstimateStart(now, pos, slots, running, run)
		if want := modelStart(now, pos, slots, running, run); !got.Equal(want) {
			return fmt.Sprintf("%s: the start is %s after now, the model says %s", what, got.Sub(now), want.Sub(now))
		}
		if got.Before(now) {
			return fmt.Sprintf("%s: the start is %s before now", what, now.Sub(got))
		}
		if next := EstimateStart(now, pos+1, slots, running, run); next.Before(got) {
			return fmt.Sprintf("%s: the start is %s after now, but the next place starts %s after now", what, got.Sub(now), next.Sub(now))
		}
		return ""
	})
}

// ages gives how long before now each job started.
func ages(now time.Time, starts []time.Time) []time.Duration {
	out := make([]time.Duration, len(starts))
	for i, s := range starts {
		out[i] = now.Sub(s)
	}
	return out
}

// TestGeneratedCheckQueue gives the laws of CheckQueue.
//
// Law 1: the queue is full only when max jobs wait (the reason count), or
// when the estimated start is after the deadline (the reason deadline). The
// count is checked first.
//
// Law 2: a full queue gives a wait in whole seconds of at least 1 s. For the
// reason deadline, the wait is the time by which the start is late, rounded
// up: a call after the wait is not late. A queue that is not full gives no
// wait.
func TestGeneratedCheckQueue(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	generated(t, func(r *rand.Rand) string {
		queued, limit := r.Intn(12), r.Intn(12)
		run := time.Duration(r.Int63n(int64(10 * time.Minute)))
		slots := r.Intn(5)
		start := now.Add(time.Duration(r.Int63n(int64(time.Hour))))
		deadline := now.Add(time.Duration(r.Int63n(int64(time.Hour))))
		if r.Intn(8) == 0 {
			deadline = start // the edge: a start at the deadline is in time
		}
		got := CheckQueue(queued, limit, start, deadline, run, slots)
		what := fmt.Sprintf("queued %d, max %d, the start %s after now, the deadline %s after now, run %s, slots %d: %+v", queued, limit, start.Sub(now), deadline.Sub(now), run, slots, got)

		late := start.Sub(deadline)
		wantReason := ""
		switch {
		case queued >= limit:
			wantReason = FullCount
		case late > 0:
			wantReason = FullDeadline
		}
		if got.Reason != wantReason || got.Full != (wantReason != "") {
			return fmt.Sprintf("%s\nwant the reason %q", what, wantReason)
		}
		if !got.Full {
			if got.RetryAfter != 0 {
				return what + "\na queue that is not full gives no wait"
			}
			return ""
		}
		if got.RetryAfter < time.Second || got.RetryAfter%time.Second != 0 {
			return what + "\nwant a wait in whole seconds of at least 1 s"
		}
		if wantReason == FullDeadline && (got.RetryAfter < late || got.RetryAfter-late >= time.Second) {
			return fmt.Sprintf("%s\nthe start is %s late: want that time, rounded up to whole seconds", what, late)
		}
		if wantReason == FullCount {
			one := run / time.Duration(max(slots, 1))
			if got.RetryAfter < one || got.RetryAfter-one > time.Second {
				return fmt.Sprintf("%s\none job leaves the queue each %s: want that time, rounded up to whole seconds", what, one)
			}
		}
		return ""
	})
}

// genText gives 1 to 4 words.
func genText(r *rand.Rand) []string {
	words := make([]string, 1+r.Intn(4))
	for i := range words {
		words[i] = pick(r, "a", "cat", "Cat", "on", "<b>", "&", "mèo", `"red"`, "1024")
	}
	return words
}

// genRequest gives a request of generate_image after the argument check.
func genRequest(r *rand.Rand) Request {
	q := Request{
		Tool:          "generate_image",
		Workflow:      pick(r, "it-illustration", "photo"),
		WorkflowRev:   pick(r, "rev-a", "rev-b"),
		Subject:       strings.Join(genText(r), " "),
		DefaultWidth:  1024,
		DefaultHeight: 768,
	}
	if r.Intn(2) == 0 {
		seed := pick(r, uint64(0), 1, 42, 1<<53+1, 1<<64-1)
		q.Seed = &seed
	}
	if r.Intn(2) == 0 {
		w := pick(r, int64(512), 1024, 2048)
		q.Width = &w
	}
	if r.Intn(2) == 0 {
		h := pick(r, int64(512), 768, 2048)
		q.Height = &h
	}
	if r.Intn(3) == 0 {
		q.CallerKey = pick(r, "k", "key-2")
	}
	return q
}

// TestGeneratedRecipe gives the laws of Recipe for a request of
// generate_image. TestIdempotencyKeyKeepsTheContract proves the key of a
// request with an idempotency_key: it starts with "k1:", it does not change
// with the other arguments, and another key of the caller gives another one.
// These laws do not say that again.
//
// Law 1: the same request in another spelling gives the same fingerprint
// and the same key. Another spelling: more white space between the words of
// the subject, and the default size as numbers.
//
// Law 2: a request with one argument that differs gives another
// fingerprint. So horus never gives the image of one request to a call with
// another request.
//
// Law 3: the idempotency_key of the caller is not a part of the fingerprint.
//
// Law 4: with no idempotency_key, the key of a request with a seed is "f1:"
// and the fingerprint, and a request with no seed has no key.
func TestGeneratedRecipe(t *testing.T) {
	generated(t, func(r *rand.Rand) string {
		q := genRequest(r)
		f, err := Recipe(q)
		if err != nil {
			return fmt.Sprintf("Recipe(%s): %v", showRecipe(q), err)
		}

		// Law 1.
		same := q
		same.Subject = pick(r, " ", "\t", "") + strings.Join(strings.Fields(q.Subject), pick(r, "  ", "\n", " \t ")) + pick(r, " ", "\n", "")
		if q.Width == nil && r.Intn(2) == 0 {
			same.Width = &same.DefaultWidth
		}
		if q.Height == nil && r.Intn(2) == 0 {
			same.Height = &same.DefaultHeight
		}
		g, err := Recipe(same)
		if err != nil || g != f {
			return fmt.Sprintf("one request in two spellings gives two results:\n%s\n-> %+v\n%s\n-> %+v (%v)", showRecipe(q), f, showRecipe(same), g, err)
		}

		// Law 2.
		other := q
		var changed string
		switch r.Intn(6) {
		case 0:
			changed, other.Workflow = "workflow", q.Workflow+"-2"
		case 1:
			changed, other.WorkflowRev = "workflow_rev", q.WorkflowRev+"2"
		case 2:
			changed, other.Subject = "subject (one more word)", q.Subject+" dog"
		case 3:
			changed = "seed"
			seed := uint64(7)
			if q.Seed != nil {
				seed = *q.Seed ^ 1<<uint(r.Intn(64)) // one bit of the 64 bits
			}
			other.Seed = &seed
		case 4:
			changed = "width"
			w := 640 + int64(r.Intn(100))
			other.Width = &w
		case 5:
			changed = "height"
			h := 640 + int64(r.Intn(100))
			other.Height = &h
		}
		h, err := Recipe(other)
		if err != nil {
			return fmt.Sprintf("Recipe(%s): %v", showRecipe(other), err)
		}
		if h.Hash == f.Hash || h.Text == f.Text {
			return fmt.Sprintf("two requests that differ in %s give one fingerprint %s:\n%s\n%s", changed, f.Text, showRecipe(q), showRecipe(other))
		}

		// Law 3.
		keyed := q
		keyed.CallerKey += "x"
		if k, err := Recipe(keyed); err != nil || k.Hash != f.Hash || k.Text != f.Text {
			return fmt.Sprintf("another idempotency_key changes the fingerprint %s to %s (%v):\n%s\n%s", f.Text, k.Text, err, showRecipe(q), showRecipe(keyed))
		}

		// Law 4.
		switch {
		case q.CallerKey != "":
		case q.Seed != nil:
			if f.Key != "f1:"+f.Hash {
				return fmt.Sprintf("a request with a seed and no key of the caller: want the key f1: and the fingerprint, got %q\n%s", f.Key, showRecipe(q))
			}
		default:
			if f.Key != "" {
				return fmt.Sprintf("a request with no seed and no key of the caller asks for a new image: want no key, got %q\n%s", f.Key, showRecipe(q))
			}
		}
		return ""
	})
}

// showRecipe prints a request with its workflow revision and the values of
// its pointers.
func showRecipe(q Request) string {
	num := func(p *int64) string {
		if p == nil {
			return "none"
		}
		return strconv.FormatInt(*p, 10)
	}
	seed := "none"
	if q.Seed != nil {
		seed = strconv.FormatUint(*q.Seed, 10)
	}
	return fmt.Sprintf("{workflow %q rev %q subject %q seed %s width %s height %s key %q}",
		q.Workflow, q.WorkflowRev, q.Subject, seed, num(q.Width), num(q.Height), q.CallerKey)
}
