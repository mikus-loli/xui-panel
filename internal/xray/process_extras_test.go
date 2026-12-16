package xray

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

func TestTransferNodeOnlineStateCopiesTreesAndSamples(t *testing.T) {
	src := NewProcess(&Config{})
	dst := NewProcess(&Config{})
	now := time.Now()
	poll := src.BeginNodeOnlinePoll(7)
	poll.Publish(src,
		map[string][]string{"guid-7": {"a@example.com"}},
		map[string][]string{"guid-7": {"tag-7"}},
		"guid-7", 1, now, "")
	poll = src.BeginNodeOnlinePoll(8)
	poll.Publish(src,
		map[string][]string{"guid-8": {"b@example.com"}},
		map[string][]string{"guid-8": {"tag-8"}},
		"guid-8", 1, now, "")

	src.TransferNodeOnlineState(dst)

	if got := dst.GetMergedNodeTrees()["guid-7"]; len(got) != 1 || got[0] != "a@example.com" {
		t.Fatalf("transferred online tree = %v, want a@example.com", got)
	}
	if got := dst.GetMergedActiveInboundTrees()["guid-7"]; len(got) != 1 || got[0] != "tag-7" {
		t.Fatalf("transferred active tree = %v, want tag-7", got)
	}
	if got := dst.GetNodeOnlineTotals()[7]; got != 1 {
		t.Fatalf("transferred total = %d, want 1", got)
	}
	if got := dst.GetNodeOnlineObservations(now)[7]; got.Status != "fresh" || got.Total != 1 {
		t.Fatalf("transferred observation = %+v, want fresh/1", got)
	}

	// Clearing the destination drops that node's tree, total, sample and poll
	// generation without disturbing the other node or the source process.
	stalePoll := dst.BeginNodeOnlinePoll(7)
	dst.ClearNodeOnlineClients(7)
	if _, ok := dst.GetMergedNodeTrees()["guid-7"]; ok {
		t.Fatal("clear on the destination kept the migrated online tree")
	}
	if _, ok := dst.GetNodeOnlineTotals()[7]; ok {
		t.Fatal("clear on the destination kept the migrated total")
	}
	if _, ok := dst.GetNodeOnlineObservations(now)[7]; ok {
		t.Fatal("clear on the destination kept the migrated observation")
	}
	if got := dst.GetNodeOnlineObservations(now)[8]; got.Status != "fresh" || got.Total != 1 {
		t.Fatalf("clear touched another node's observation: %+v", got)
	}
	if _, ok := dst.GetMergedNodeTrees()["guid-8"]; !ok {
		t.Fatal("clear touched another node's online tree")
	}
	if _, ok := dst.GetMergedNodeTrees()["guid-7"]; ok {
		t.Fatal("clear kept the migrated online tree")
	}
	stalePoll.Publish(dst, map[string][]string{"guid-7": {"stale@example.com"}}, nil, "guid-7", 1, now, "")
	if _, ok := dst.GetMergedNodeTrees()["guid-7"]; ok {
		t.Fatal("a poll begun before clear resurrected the node")
	}
	// A poll begun before the clear must not resurrect the node afterwards.
	poll = dst.BeginNodeOnlinePoll(8)
	dst.InvalidateNodeOnlinePolls(8)
	poll.Publish(dst, map[string][]string{"guid-8": {"c@example.com"}}, nil, "guid-8", 2, now, "")
	if _, ok := dst.GetNodeOnlineObservations(now)[8]; ok {
		t.Fatal("invalidate kept the migrated observation")
	}
	if _, ok := src.GetMergedNodeTrees()["guid-7"]; !ok {
		t.Fatal("transfer mutated the source process")
	}

	// A nil transfer target/source is a no-op and must not panic.
	var nilProcess *Process
	src.TransferNodeOnlineState(nilProcess)
	nilProcess.TransferNodeOnlineState(dst)
}

func TestBinaryNameFor32BitARMVariants(t *testing.T) {
	cases := []struct {
		goos, goarch, goarm string
		want                string
	}{
		{"linux", "amd64", "", "xray-linux-amd64"},
		{"linux", "arm", "", "xray-linux-arm32-v7a"},
		{"linux", "arm", "7", "xray-linux-arm32-v7a"},
		{"linux", "arm", "6", "xray-linux-arm32-v6"},
		{"linux", "arm", "5", "xray-linux-arm32-v5"},
		{"windows", "386", "", "xray-windows-386"},
		{"darwin", "arm64", "", "xray-darwin-arm64"},
	}
	for _, tc := range cases {
		if got := BinaryNameFor(tc.goos, tc.goarch, tc.goarm); got != tc.want {
			t.Errorf("BinaryNameFor(%s,%s,%s) = %q, want %q", tc.goos, tc.goarch, tc.goarm, got, tc.want)
		}
	}
}

func countLoggerLines(substr string) int {
	n := 0
	for _, line := range logger.GetLogs(100000, "WARNING") {
		if strings.Contains(line, substr) {
			n++
		}
	}
	return n
}

func TestGetLogPathMissingConfigDoesNotWarn(t *testing.T) {
	t.Setenv("XUI_BIN_FOLDER", t.TempDir())
	before := countLoggerLines("Failed to read configuration file")

	if _, err := getLogPath("access"); !os.IsNotExist(err) {
		t.Fatalf("getLogPath on a missing config = %v, want not-exist", err)
	}
	if after := countLoggerLines("Failed to read configuration file"); after != before {
		t.Fatalf("missing config logged %d new warning(s); a first-run box without config.json should stay quiet", after-before)
	}
}

func TestGetLogPathInvalidConfigStillWarns(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XUI_BIN_FOLDER", dir)
	before := countLoggerLines("Failed to parse JSON configuration")

	if _, err := getLogPath("access"); err == nil {
		t.Fatal("getLogPath accepted invalid JSON")
	}
	if after := countLoggerLines("Failed to parse JSON configuration"); after <= before {
		t.Fatal("invalid config must still produce a warning")
	}
}

func TestTransferNodeOnlineStateReplacesClearedNodes(t *testing.T) {
	standing := NewProcess(&Config{})
	live := NewProcess(&Config{})
	now := time.Now()
	poll := live.BeginNodeOnlinePoll(7)
	poll.Publish(live,
		map[string][]string{"guid-7": {"a@example.com"}},
		map[string][]string{"guid-7": {"tag-7"}},
		"guid-7", 1, now, "")
	poll = live.BeginNodeOnlinePoll(8)
	poll.Publish(live,
		map[string][]string{"guid-8": {"b@example.com"}},
		map[string][]string{"guid-8": {"tag-8"}},
		"guid-8", 1, now, "")

	live.TransferNodeOnlineState(standing)
	live.ClearNodeOnlineClients(7)
	live.TransferNodeOnlineState(standing)
	next := NewProcess(&Config{})
	standing.TransferNodeOnlineState(next)

	if _, ok := next.GetMergedNodeTrees()["guid-7"]; ok {
		t.Fatal("cleared node 7 came back after process->standing->process transfer")
	}
	if _, ok := next.GetNodeOnlineTotals()[7]; ok {
		t.Fatal("cleared node 7 total came back after transfer")
	}
	if got := next.GetMergedNodeTrees()["guid-8"]; len(got) != 1 || got[0] != "b@example.com" {
		t.Fatalf("remaining node 8 tree = %v, want b@example.com", got)
	}
	// A destination key that does not exist on the source must be dropped,
	// not merged with the source's current state.
	extra := NewProcess(&Config{})
	extra.BeginNodeOnlinePoll(9).Publish(extra,
		map[string][]string{"guid-9": {"stale@example.com"}},
		map[string][]string{"guid-9": {"tag-9"}},
		"guid-9", 1, now, "")
	live.TransferNodeOnlineState(extra)
	if _, ok := extra.GetMergedNodeTrees()["guid-9"]; ok {
		t.Fatal("transfer kept destination-only node 9 alongside source state")
	}
	if _, ok := extra.GetNodeOnlineTotals()[9]; ok {
		t.Fatal("transfer kept destination-only node 9 total")
	}
}
