package server

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/norma/llm"
	"github.com/Autumn-27/norma/transcript"
)

func mainTestRecord(msg llm.Message) transcript.Record {
	return transcript.Record{Type: "message", Message: &msg}
}

func TestFindMainTurnRecordChoosesOccurrence(t *testing.T) {
	recs := []transcript.Record{
		mainTestRecord(llm.UserText("same")),
		mainTestRecord(llm.Message{Role: llm.RoleAssistant, Content: []llm.ContentBlock{llm.TextBlock("a")}}),
		mainTestRecord(llm.UserText("same")),
	}
	if got := findMainTurnRecord(recs, []string{"same"}, "same", 1); got != 0 {
		t.Fatalf("occurrence 1: got %d, want 0", got)
	}
	if got := findMainTurnRecord(recs, []string{"same"}, "same", 2); got != 2 {
		t.Fatalf("occurrence 2: got %d, want 2", got)
	}
	// An occurrence beyond the transcript still falls back to the last match.
	if got := findMainTurnRecord(recs, []string{"same"}, "same", 9); got != 2 {
		t.Fatalf("clamped occurrence: got %d, want 2", got)
	}
}

func TestFindMainTurnRecordMentionSnapshotFallback(t *testing.T) {
	raw := "look at @[漏洞#7 标题]"
	expanded := raw + "\n\n【用户引用的记录快照】\n{}"
	recs := []transcript.Record{mainTestRecord(llm.UserText(expanded))}
	if got := findMainTurnRecord(recs, []string{raw}, raw, 1); got != 0 {
		t.Fatalf("prefix fallback: got %d, want 0", got)
	}
	if got := findMainTurnRecord(recs, []string{raw}, raw, 1); got != 0 {
		t.Fatalf("raw candidate: got %d, want 0", got)
	}
	if got := findMainTurnRecord(recs, []string{"unrelated"}, "other", 1); got != -1 {
		t.Fatalf("missing match: got %d, want -1", got)
	}
}

func TestTrimTranscriptPrefixDropsOrphanedTail(t *testing.T) {
	assistantUse := llm.Message{Role: llm.RoleAssistant, Content: []llm.ContentBlock{{Type: llm.BlockToolUse, ID: "t1", Name: "Bash"}}}
	recs := []transcript.Record{
		mainTestRecord(llm.UserText("ok")),
		mainTestRecord(assistantUse),
		{Type: "boundary"},
	}
	got := trimTranscriptPrefix(recs)
	if len(got) != 1 || got[0].Message == nil || got[0].Message.Text() != "ok" {
		t.Fatalf("trimTranscriptPrefix=%+v, want only the user message", got)
	}
}

func TestRewriteTranscriptFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "exp1-main.jsonl")
	recs := []transcript.Record{
		mainTestRecord(llm.UserText("one")),
		mainTestRecord(llm.UserText("two")),
	}
	if err := rewriteTranscriptFile(path, recs[:1]); err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	store := transcript.NewStore(dir)
	loaded, err := store.Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded) != 1 || loaded[0].Message == nil || loaded[0].Message.Text() != "one" {
		t.Fatalf("loaded=%+v", loaded)
	}
}

func TestCopyMainTranscriptRecords(t *testing.T) {
	dir := t.TempDir()
	tx := transcript.NewStore(dir)
	source := tx.NewWriter("exp1-main", "")
	source.RecordMessage(llm.UserText("fork me"), llm.Usage{})
	if err := source.Err(); err != nil {
		t.Fatalf("write source: %v", err)
	}
	srcPath := tx.MainPath("exp1-main")
	recs, err := tx.Load(srcPath)
	if err != nil {
		t.Fatalf("load source: %v", err)
	}
	if err := copyMainTranscriptRecords(tx, recs, "exp1-main-s1"); err != nil {
		t.Fatalf("copy: %v", err)
	}
	copied, err := tx.Load(tx.MainPath("exp1-main-s1"))
	if err != nil {
		t.Fatalf("load copy: %v", err)
	}
	if len(copied) != len(recs) || copied[0].SessionID != "exp1-main-s1" || recs[0].SessionID != "exp1-main" {
		t.Fatalf("copied records=%+v source=%+v", copied, recs)
	}
	if copied[0].Message == nil || copied[0].Message.Text() != "fork me" {
		t.Fatalf("copied message=%+v", copied[0].Message)
	}
}

func TestParseMainUserActivity(t *testing.T) {
	plain := &db.Activity{Summary: "hello", Detail: "hello"}
	if text, atts := parseMainUserActivity(plain); text != "hello" || len(atts) != 0 {
		t.Fatalf("plain parse: %q %v", text, atts)
	}
	withFile := &db.Activity{
		Summary: "see file",
		Detail:  `{"text":"see file","attachments":[{"name":"a.txt","path":"uploads/a.txt","size":3}]}`,
	}
	text, atts := parseMainUserActivity(withFile)
	if text != "see file" || len(atts) != 1 || !strings.EqualFold(atts[0].Name, "a.txt") {
		t.Fatalf("attachment parse: %q %+v", text, atts)
	}
}
