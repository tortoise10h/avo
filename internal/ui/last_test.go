package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/tortoise10h/avo/internal/history"
)

func sampleHistoryEntries(now time.Time) []history.Entry {
	return []history.Entry{
		{
			Command:   "docker run --name mysql-staging -e MYSQL_ROOT_PASSWORD=dev-secret-99 -d -p 3307:3306 -v mysql-vol:/var/lib/mysql mysql:8.4",
			CommandID: "mysql-docker",
			RanAt:     now.Add(-2 * time.Minute),
		},
		{
			Command:   `kubectl logs -n prod deploy/payments-api --tail=200 | jq 'select(.level == "error")'`,
			CommandID: "k8s-logs",
			RanAt:     now.Add(-18 * time.Minute),
		},
		{
			Command:   "ffmpeg -i ./avo-demo-final.mov -vf scale=1080:-2 avo-demo-compressed.mp4",
			CommandID: "ffmpeg-compress",
			RanAt:     now.Add(-2 * time.Hour),
		},
	}
}

func TestLastSelectorNavigationAndSelection(t *testing.T) {
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC)
	entries := sampleHistoryEntries(now)

	m := NewLastModel(entries, false)
	m.now = func() time.Time { return now }

	var tm tea.Model = m
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 24})

	view := tm.View()
	if view.AltScreen {
		t.Fatal("View().AltScreen = true, want false")
	}
	plain := stripANSI(view.Content)
	for _, want := range []string{
		"avo / last",
		"❯ 2m",
		"18m",
		"2h",
		"↑↓ select",
		"↵ run",
		"esc quit",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("selector view missing %q\n--- rendered ---\n%s", want, plain)
		}
	}

	// Navigate down with j, then wrap past the end and back up.
	tm, _ = tm.Update(keyText("j"))
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // wraps to 0
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyUp})   // wraps to 2
	tm, _ = tm.Update(keyText("k"))                       // moves to 1

	// Press Enter to select item 1 (kubectl logs).
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd == nil {
		t.Fatal("Enter on selector should quit when confirm=false")
	}
	final := tm.(LastModel)
	res := final.Result()
	if res.Cancelled || res.Selected == nil {
		t.Fatalf("unexpected Result: %+v", res)
	}
	if res.Selected.Command != entries[1].Command || res.Selected.CommandID != entries[1].CommandID {
		t.Fatalf("selected = %+v, want %+v", res.Selected, entries[1])
	}
	if final.View().Content != "" {
		t.Fatalf("expected empty final view on quit, got %q", final.View().Content)
	}
}

func TestLastSelectorWithConfirmAndBack(t *testing.T) {
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC)
	entries := sampleHistoryEntries(now)

	m := NewLastModel(entries, true)
	m.now = func() time.Time { return now }

	var tm tea.Model = m
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 24})

	if plain := stripANSI(tm.View().Content); !strings.Contains(plain, "↵ confirm") {
		t.Fatalf("expected selector footer to show '↵ confirm', got:\n%s", plain)
	}

	// Move to entry 1 and press Enter -> opens LastScreenConfirm.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd != nil {
		t.Fatal("Enter with confirm=true should open confirm screen, not quit")
	}
	if tm.(LastModel).Screen() != LastScreenConfirm {
		t.Fatalf("Screen() = %v, want LastScreenConfirm", tm.(LastModel).Screen())
	}

	confirmPlain := stripANSI(tm.View().Content)
	for _, want := range []string{
		"avo / confirm",
		"$ " + entries[1].Command,
		"↵ run",
		"esc back",
	} {
		if !strings.Contains(confirmPlain, want) {
			t.Fatalf("confirm view missing %q\n--- rendered ---\n%s", want, confirmPlain)
		}
	}

	// Esc returns to selector with cursor preserved on entry 1.
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if teaCmd != nil {
		t.Fatal("Esc on confirm from selector should return to selector, not quit")
	}
	if tm.(LastModel).Screen() != LastScreenSelect || tm.(LastModel).cursor != 1 {
		t.Fatalf("after Esc: screen=%v cursor=%d, want LastScreenSelect & cursor=1", tm.(LastModel).Screen(), tm.(LastModel).cursor)
	}

	// Enter -> confirm -> Enter -> quit with entry 1.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd == nil {
		t.Fatal("Enter on confirm screen should quit")
	}
	res := tm.(LastModel).Result()
	if res.Cancelled || res.Selected == nil || res.Selected.Command != entries[1].Command {
		t.Fatalf("unexpected Result: %+v", res)
	}
}

func TestLastConfirmStandaloneFlow(t *testing.T) {
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC)
	entry := sampleHistoryEntries(now)[0]

	t.Run("esc cancels standalone confirm", func(t *testing.T) {
		var tm tea.Model = NewLastConfirmModel(entry)
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 24})

		plain := stripANSI(tm.View().Content)
		if !strings.Contains(plain, "avo / confirm") || !strings.Contains(plain, "esc quit") {
			t.Fatalf("unexpected standalone confirm view:\n%s", plain)
		}

		tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
		if teaCmd == nil {
			t.Fatal("Esc on standalone confirm should quit")
		}
		res := tm.(LastModel).Result()
		if !res.Cancelled || res.Selected != nil {
			t.Fatalf("Result() = %+v, want Cancelled=true", res)
		}
	})

	t.Run("enter accepts standalone confirm", func(t *testing.T) {
		var tm tea.Model = NewLastConfirmModel(entry)
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 24})

		tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if teaCmd == nil {
			t.Fatal("Enter on standalone confirm should quit")
		}
		res := tm.(LastModel).Result()
		if res.Cancelled || res.Selected == nil || res.Selected.Command != entry.Command {
			t.Fatalf("Result() = %+v, want selected entry", res)
		}
	})
}

func TestLastSelectorCancelAndEmpty(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{
		{Code: tea.KeyEsc},
		{Code: 'c', Mod: tea.ModCtrl},
		keyText("q"),
	} {
		var tm tea.Model = NewLastModel(sampleHistoryEntries(time.Now()), false)
		tm, teaCmd := tm.Update(key)
		if teaCmd == nil {
			t.Fatalf("key %q should quit", key.String())
		}
		if res := tm.(LastModel).Result(); !res.Cancelled || res.Selected != nil {
			t.Fatalf("key %q Result() = %+v, want Cancelled=true", key.String(), res)
		}
	}

	// Empty entries renders gracefully and ignores Enter.
	var tm tea.Model = NewLastModel(nil, false)
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if plain := stripANSI(tm.View().Content); !strings.Contains(plain, "No recent runs yet.") {
		t.Fatalf("expected empty state message, got:\n%s", plain)
	}
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd != nil {
		t.Fatal("Enter on empty list should not quit")
	}
}

func TestLastSelectorScrollingOnLongList(t *testing.T) {
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC)
	entries := make([]history.Entry, 20)
	for i := range entries {
		entries[i] = history.Entry{
			Command: fmt.Sprintf("echo item-%02d", i+1),
			RanAt:   now.Add(-time.Duration(i+1) * time.Minute),
		}
	}

	m := NewLastModel(entries, false)
	m.now = func() time.Time { return now }

	var tm tea.Model = m
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 12}) // visibleRows = 6

	// Move down past viewport to index 12.
	for range 12 {
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	plain := stripANSI(tm.View().Content)
	if !strings.Contains(plain, "❯ 13m   echo item-13") {
		t.Fatalf("expected scrolled view to show item-13 selected:\n%s", plain)
	}
	if strings.Contains(plain, "echo item-01") {
		t.Fatalf("expected item-01 to be scrolled out of view:\n%s", plain)
	}

	// PageUp moves back toward top.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	if tm.(LastModel).cursor >= 12 {
		t.Fatalf("expected PgUp to move cursor up, got %d", tm.(LastModel).cursor)
	}
}

func TestLastFormatRelativeAge(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{-5 * time.Second, "now"},
		{0, "now"},
		{500 * time.Millisecond, "now"},
		{42 * time.Second, "42s"},
		{2 * time.Minute, "2m"},
		{59 * time.Minute, "59m"},
		{2 * time.Hour, "2h"},
		{3 * 24 * time.Hour, "3d"},
		{400 * 24 * time.Hour, "1y"},
	}
	for _, tc := range cases {
		if got := formatRelativeAge(tc.d); got != tc.want {
			t.Errorf("formatRelativeAge(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestLastAlignmentAndNoLeakedANSIAcrossWidths(t *testing.T) {
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC)
	entries := append(sampleHistoryEntries(now), history.Entry{
		Command: "echo 'line1'\n\techo '日本語テスト with wide chars and a very very long trailing argument'",
		RanAt:   now.Add(-5 * 24 * time.Hour),
	})

	cases := []struct {
		name      string
		width     int
		wantOuter int
	}{
		{name: "below floor clamps to 60", width: 48, wantOuter: 60},
		{name: "narrow 60 cols", width: 60, wantOuter: 60},
		{name: "standard 80 cols", width: 80, wantOuter: 80},
		{name: "wide 140 cols", width: 140, wantOuter: 140},
	}

	for _, tc := range cases {
		t.Run("select/"+tc.name, func(t *testing.T) {
			m := NewLastModel(entries, false)
			m.now = func() time.Time { return now }
			var tm tea.Model = m
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: tc.width, Height: 24})

			assertInlineFrameAlignment(t, tm.View(), tc.wantOuter)
		})

		t.Run("confirm/"+tc.name, func(t *testing.T) {
			var tm tea.Model = NewLastConfirmModel(entries[0])
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: tc.width, Height: 24})

			assertInlineFrameAlignment(t, tm.View(), tc.wantOuter)
		})
	}
}

func assertInlineFrameAlignment(t *testing.T, view tea.View, wantOuter int) {
	t.Helper()
	if view.AltScreen {
		t.Fatal("AltScreen must remain false")
	}

	raw := strings.TrimSuffix(view.Content, "\n")
	lines := strings.Split(raw, "\n")
	if len(lines) < 5 {
		t.Fatalf("expected full bordered frame, got %d lines", len(lines))
	}

	for i, line := range lines {
		if w := lipgloss.Width(line); w != wantOuter {
			t.Errorf("line %d display width = %d, want %d\nline: %q", i, w, wantOuter, stripANSI(line))
		}
		stripped := stripANSI(line)
		if loc := reLeakedANSI.FindString(stripped); loc != "" {
			t.Errorf("line %d has leaked ANSI fragment %q in stripped text %q", i, loc, stripped)
		}
	}
}
