package ui

import (
	"testing"
	"time"

	"github.com/tortoise10h/avo/internal/store"
)

func sampleTestCommands() []store.Command {
	return []store.Command{
		{
			ID:          "mysql-docker",
			Name:        "mysql-docker",
			Description: "Spin up local MySQL container with custom port & volume",
			Tags:        []string{"docker", "db", "mysql"},
			Template:    "docker run --name {name} -e MYSQL_ROOT_PASSWORD={password} {detached} -p {dest_port}:3306 {volume} mysql:{image_tag}",
			Confirm:     true,
			Params: []store.Param{
				{Key: "name", Type: store.ParamTypeText, Default: store.StringDefault("mysql-local")},
				{Key: "password", Type: store.ParamTypeText},
				{Key: "detached", Type: store.ParamTypeBoolean, Flag: "-d", Default: store.BoolDefault(true)},
				{Key: "dest_port", Type: store.ParamTypeCombobox, Default: store.StringDefault("3306"), Options: []string{"3306", "3307", "13306"}},
				{Key: "volume", Type: store.ParamTypeText, Optional: true, Flag: "-v", Default: store.StringDefault("mysql-vol:/var/lib/mysql")},
				{Key: "image_tag", Type: store.ParamTypeSelect, Default: store.StringDefault("8.4"), Options: []string{"8.4", "8.0", "latest"}},
			},
		},
		{
			ID:          "k8s-pod-logs",
			Name:        "k8s-pod-logs",
			Description: "Tail deployment logs in a chosen Kubernetes namespace",
			Tags:        []string{"k8s", "kubernetes", "logs"},
			Template:    "kubectl logs -n {namespace} deploy/{deployment} {tail}",
			Confirm:     false,
			Params: []store.Param{
				{Key: "namespace", Type: store.ParamTypeSelect, Default: store.StringDefault("prod"), Options: []string{"prod", "staging", "dev"}},
				{Key: "deployment", Type: store.ParamTypeText},
				{Key: "tail", Type: store.ParamTypeText, Optional: true, Format: "--tail={value}", Default: store.StringDefault("200")},
			},
		},
		{
			ID:          "ffmpeg-compress",
			Name:        "ffmpeg-compress",
			Description: "Compress & rescale a local video recording",
			Tags:        []string{"video", "media"},
			Template:    "ffmpeg -i {input} {scale} {output}",
			Confirm:     true,
			Params: []store.Param{
				{Key: "input", Type: store.ParamTypeFile},
				{Key: "scale", Type: store.ParamTypeSelect, Format: "-vf scale={value}", Default: store.StringDefault("1080:-2"), Options: []string{"1080:-2", "720:-2", "480:-2"}},
				{Key: "output", Type: store.ParamTypeText, Default: store.StringDefault("output.mp4")},
			},
		},
		{
			ID:          "ssh-tunnel-db",
			Name:        "ssh-tunnel-db",
			Description: "Open SSH port-forwarding tunnel to bastion database",
			Tags:        []string{"ssh", "network", "db"},
			Template:    "ssh -N -L {local_port}:{remote_host}:5432 {bastion}",
			Confirm:     true,
			Params: []store.Param{
				{Key: "local_port", Type: store.ParamTypeText, Default: store.StringDefault("15432")},
				{Key: "remote_host", Type: store.ParamTypeText},
				{Key: "bastion", Type: store.ParamTypeText},
			},
		},
		{
			ID:          "pg-dump-backup",
			Name:        "pg-dump-backup",
			Description: "Dump Postgres database to local timestamped SQL file",
			Tags:        []string{"postgres", "db", "backup"},
			Template:    "pg_dump -h {host} -U {user} {database} > {output}",
			Confirm:     true,
			Params: []store.Param{
				{Key: "host", Type: store.ParamTypeText, Default: store.StringDefault("localhost")},
				{Key: "user", Type: store.ParamTypeText, Default: store.StringDefault("postgres")},
				{Key: "database", Type: store.ParamTypeText},
				{Key: "output", Type: store.ParamTypeText, Default: store.StringDefault("backup.sql")},
			},
		},
	}
}

func TestFilterCommandsEmptyPreservesOrder(t *testing.T) {
	cmds := sampleTestCommands()
	for _, query := range []string{"", "   ", "\t"} {
		matches := FilterCommands(cmds, query)
		if len(matches) != len(cmds) {
			t.Fatalf("FilterCommands(%q) len = %d, want %d", query, len(matches), len(cmds))
		}
		for i, m := range matches {
			if m.Command.ID != cmds[i].ID || m.Index != i {
				t.Fatalf("FilterCommands(%q)[%d] = (%q, %d), want (%q, %d)", query, i, m.Command.ID, m.Index, cmds[i].ID, i)
			}
		}
	}
}

func TestFilterCommandsAcrossAllFields(t *testing.T) {
	cmds := sampleTestCommands()

	tests := []struct {
		name   string
		query  string
		wantID string
	}{
		{name: "by name exact", query: "k8s-pod-logs", wantID: "k8s-pod-logs"},
		{name: "by name acronym", query: "md", wantID: "mysql-docker"},
		{name: "by name case insensitive", query: "FFMPEG", wantID: "ffmpeg-compress"},
		{name: "by tag", query: "media", wantID: "ffmpeg-compress"},
		{name: "by description", query: "bastion", wantID: "ssh-tunnel-db"},
		{name: "by template port", query: "3306", wantID: "mysql-docker"},
		{name: "by template binary", query: "kubectl", wantID: "k8s-pod-logs"},
		{name: "by template token fuzzy", query: "pgdmp", wantID: "pg-dump-backup"},
		{name: "multi-term AND across name and template", query: "docker 3306", wantID: "mysql-docker"},
		{name: "multi-term AND across tag and description", query: "backup postgres", wantID: "pg-dump-backup"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			matches := FilterCommands(cmds, tc.query)
			if len(matches) == 0 {
				t.Fatalf("FilterCommands(%q) returned 0 matches, want top match %q", tc.query, tc.wantID)
			}
			if matches[0].Command.ID != tc.wantID {
				t.Fatalf("FilterCommands(%q)[0].ID = %q, want %q (all: %v)", tc.query, matches[0].Command.ID, tc.wantID, matchIDs(matches))
			}
		})
	}
}

func TestFilterCommandsRankingPriority(t *testing.T) {
	cmds := []store.Command{
		{ID: "in-template", Name: "alpha", Description: "utility", Template: "echo deploy"},
		{ID: "in-desc", Name: "beta", Description: "run deploy now", Template: "echo hi"},
		{ID: "in-tag", Name: "gamma", Description: "utility", Tags: []string{"deploy"}, Template: "echo hi"},
		{ID: "prefix-name", Name: "deploy-prod", Description: "utility", Template: "echo hi"},
		{ID: "exact-name", Name: "deploy", Description: "utility", Template: "echo hi"},
	}

	matches := FilterCommands(cmds, "deploy")
	wantOrder := []string{"exact-name", "prefix-name", "in-tag", "in-desc", "in-template"}
	gotOrder := matchIDs(matches)

	if len(gotOrder) != len(wantOrder) {
		t.Fatalf("got %v, want %v", gotOrder, wantOrder)
	}
	for i := range wantOrder {
		if gotOrder[i] != wantOrder[i] {
			t.Fatalf("ranking mismatch at %d: got %v, want %v", i, gotOrder, wantOrder)
		}
	}
}

func TestFuzzyScoreContiguousBeatsScatteredAndCamelCase(t *testing.T) {
	contig, ok1 := fuzzyScore("mysql", "my-mysql-docker")
	scatt, ok2 := fuzzyScore("mysql", "my-super-query-log")
	if !ok1 || !ok2 {
		t.Fatalf("expected both matches to succeed: ok1=%v ok2=%v", ok1, ok2)
	}
	if contig <= scatt {
		t.Fatalf("contiguous score (%d) should exceed scattered score (%d)", contig, scatt)
	}

	camel, ok := fuzzyScore("ds", "deployService")
	plain, okPlain := fuzzyScore("ds", "dxxxxsxxxxxxx")
	if !ok || !okPlain {
		t.Fatalf("expected both camel/plain matches to succeed")
	}
	if camel <= plain {
		t.Fatalf("camelCase boundary score (%d) should exceed plain score (%d)", camel, plain)
	}
}

func TestFilterCommandsNoMatchAndUnicode(t *testing.T) {
	cmds := append(sampleTestCommands(), store.Command{
		ID:          "cafe-sync",
		Name:        "café-sync",
		Description: "Synchronize café inventory",
		Template:    "rsync -av ./café/ remote:/café/",
	})

	if got := FilterCommands(cmds, "zzzz-no-match"); len(got) != 0 {
		t.Fatalf("expected 0 matches, got %v", matchIDs(got))
	}

	uni := FilterCommands(cmds, "CAFÉ")
	if len(uni) != 1 || uni[0].Command.ID != "cafe-sync" {
		t.Fatalf("unicode match got %v, want [cafe-sync]", matchIDs(uni))
	}

	// Ensure scattered cross-word noise in long descriptions/templates does not
	// produce false positives for specific tag queries like "media".
	media := FilterCommands(cmds, "media")
	if len(media) != 1 || media[0].Command.ID != "ffmpeg-compress" {
		t.Fatalf("FilterCommands(\"media\") = %v, want only [ffmpeg-compress]", matchIDs(media))
	}
}

func matchIDs(matches []SearchMatch) []string {
	ids := make([]string, len(matches))
	for i, m := range matches {
		ids[i] = m.Command.ID
	}
	return ids
}

func TestSearchModelSortsRecentlyRunCommandsToTop(t *testing.T) {
	t1 := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

	cmds := []store.Command{
		{ID: "never-1", Name: "alpha", Template: "echo alpha"},
		{ID: "older", Name: "beta", Template: "echo beta", LastRunAt: t1},
		{ID: "never-2", Name: "gamma", Template: "echo gamma"},
		{ID: "newest", Name: "delta", Template: "echo delta", LastRunAt: t2},
	}

	sm := newSearchModel(cmds)

	// Input slice must not be mutated in place.
	if cmds[0].ID != "never-1" || cmds[3].ID != "newest" {
		t.Fatalf("newSearchModel mutated caller slice: %+v", cmds)
	}

	wantOrder := []string{"newest", "older", "never-1", "never-2"}
	gotOrder := matchIDs(sm.matches)
	if len(gotOrder) != len(wantOrder) {
		t.Fatalf("got %v, want %v", gotOrder, wantOrder)
	}
	for i := range wantOrder {
		if gotOrder[i] != wantOrder[i] {
			t.Fatalf("recency order mismatch at %d: got %v, want %v", i, gotOrder, wantOrder)
		}
	}

	// On equal fuzzy scores, more recently run command breaks ties first.
	tieCmds := []store.Command{
		{ID: "cmd-a", Name: "run-a", Description: "utility", Tags: []string{"ops"}, Template: "echo a", LastRunAt: t1},
		{ID: "cmd-b", Name: "run-b", Description: "utility", Tags: []string{"ops"}, Template: "echo b", LastRunAt: t2},
	}
	tieModel := newSearchModel(tieCmds)
	tieMatches := FilterCommands(tieModel.commands, "ops")
	if len(tieMatches) != 2 || tieMatches[0].Command.ID != "cmd-b" {
		t.Fatalf("expected newer run cmd-b to win equal-score tie, got %v", matchIDs(tieMatches))
	}
}
