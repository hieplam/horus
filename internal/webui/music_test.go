package webui

import (
	"strings"
	"testing"
	"time"

	"github.com/hieplam/horus/internal/brokertest"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/jobs"
	"github.com/hieplam/horus/internal/settings"
)

// TestMusicJobsOnThePage: the page shows the style of a music job in the place
// of the subject. A running music job has a step bar, and a finished one has
// the pill FLAC and its host path.
func TestMusicJobsOnThePage(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	store := brokertest.NewStore()
	const style = "Acoustic folk, nylon guitar"
	payload := `{"workflow":"music-fast","style":"` + style + `","theme":"","lyrics":"","duration_seconds":60,"path":"/shared/outputs/music-fast/a.flac"}`
	ended := insertJob(t, store, speechPageJob{n: 1, tool: jobdata.ToolMusic, state: jobdata.Succeeded, created: now.Add(-9 * time.Minute),
		started: now.Add(-9 * time.Minute), finished: now.Add(-8 * time.Minute), payload: payload, result: `{"path":"/shared/outputs/music-fast/a.flac"}`})
	running := insertJob(t, store, speechPageJob{n: 2, tool: jobdata.ToolMusic, state: jobdata.Running, created: now.Add(-5 * time.Second),
		started: now.Add(-4 * time.Second), payload: payload, progress: &jobdata.Progress{Value: 4, Total: 8, Message: "rendering, step 4 of 8, 4 s"}})
	s := settingsOf()
	s.Paths = jobs.PathsOf([]settings.SharedDir{{Host: `C:\Users\you\horus\outputs`, Container: "/shared/outputs"}}, "windows")
	_, html := send(t, stackHandler(t, store, s, now), "GET", "127.0.0.1:8190", "/?tz=UTC")
	if b := runJobOf(html, running); !strings.Contains(b, style) || !strings.Contains(b, `style="width:50%"`) {
		t.Errorf("the block of the running music job has no style or no bar of 50%%:\n%s", b)
	}
	if row := rowOf(html, ended); !strings.Contains(text(row), " FLAC ") || !strings.Contains(row, `title="C:\Users\you\horus\outputs\music-fast\a.flac"`) {
		t.Errorf("the row of the finished music job has no pill FLAC or no host path:\n%s", row)
	}
}
