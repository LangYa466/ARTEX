package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/intercept"
	"github.com/Autumn-27/norma/compaction"
	"github.com/Autumn-27/norma/llm"
	"github.com/Autumn-27/norma/transcript"
)

const (
	maxMainMessageRequestBytes = 64 << 10
	maxCompressSummaryTokens   = 8000
	compressTimeout            = 5 * time.Minute
)

// startMainAgentTurn starts the agent run for an already-persisted human turn.
// It returns ("", "llm") when the run was launched in the background; rule mode
// completes synchronously and returns the fallback reply.
func (s *Server) startMainAgentTurn(t *Task, ctx context.Context, cancel context.CancelCauseFunc, seg int, rawMessage, agentMessage string, attachments []chatAttachment) (reply, mode string) {
	segVal := seg
	segPtr := &segVal

	var ma *agent.MainAgent
	if s.taskRuntimeAvailable(t, "mainagent") {
		ma = s.agentsForTask(t).main
	}
	if ma == nil {
		reply = s.fallbackChat(t, rawMessage)
		s.engine.emitActivity(t, db.Activity{Worker: "mainagent", Kind: "text", Summary: reply, MainSeg: segPtr})
		s.finishTaskChat(t.ID, cancel)
		return reply, "rule"
	}

	// The run outlives the HTTP request: reloads/proxy timeouts must not cancel a
	// multi-tool turn. Steps stream back over SSE tagged with this segment.
	go func() {
		defer s.finishTaskChat(t.ID, cancel)
		emit := func(rec db.Activity) {
			rec.MainSeg = segPtr
			s.engine.emitActivity(t, rec)
		}
		maTaskID, _ := strconv.ParseInt(t.ID, 10, 64)
		resume := func() { s.reviveTask(t) }
		taskDir := filepath.Join(s.m.dir, "tasks", t.ID)
		agentMsg := composeAgentMessage(agentMessage, attachments, taskDir)
		s.engine.BeginLLMCall(t.ID)
		_, err := ma.Chat(ctx, maTaskID, seg, s.m.Assets(), t.Store, t.Goal, agentMsg, emit, t.Notify, resume, t.NotifyGoal, t.NotifyHint)
		s.engine.EndLLMCall(t.ID)
		if err != nil && ctx.Err() == nil {
			s.engine.emitActivity(t, db.Activity{
				Worker: "mainagent", Kind: "text", IsError: true,
				Summary: "（主 Agent 出错：" + err.Error() + "）", MainSeg: segPtr,
			})
		}
	}()
	return "", "llm"
}

// editMainMessage rewrites one human turn of a main-agent segment and re-runs
// the turn: every later activity and transcript message in that segment is
// discarded first, so the edited text replaces the original history.
func (s *Server) editMainMessage(w http.ResponseWriter, r *http.Request) {
	seq, err := strconv.ParseInt(r.PathValue("seq"), 10, 64)
	if err != nil || seq <= 0 {
		writeErr(w, http.StatusBadRequest, "无效的消息编号")
		return
	}
	t := s.m.ResolveTask(r.URL.Query().Get("task"))
	if t == nil {
		writeErr(w, http.StatusNotFound, "no active task")
		return
	}
	if s.engine.IsDeleting(t.ID) {
		writeErr(w, http.StatusConflict, "任务正在删除，无法编辑消息")
		return
	}
	var req struct {
		Message string `json:"message"`
		Seg     *int   `json:"seg,omitempty"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxMainMessageRequestBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeErr(w, http.StatusRequestEntityTooLarge, "请求正文过大")
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		writeErr(w, http.StatusBadRequest, "消息不能为空")
		return
	}
	agentMessage, ok := s.prepareChatMentionMessage(w, message)
	if !ok {
		return
	}

	s.chatMu.Lock()
	if s.engine.IsDeleting(t.ID) {
		s.chatMu.Unlock()
		writeErr(w, http.StatusConflict, "任务正在删除，无法编辑消息")
		return
	}
	if s.chatBusy[t.ID] {
		s.chatMu.Unlock()
		writeErr(w, http.StatusConflict, "主 Agent 正在处理上一条消息，请稍候")
		return
	}
	ctx, cancel := context.WithCancelCause(s.ctx)
	ctx = intercept.WithReviewContext(ctx, "", intercept.ReviewBackground{Source: intercept.BackgroundUserMessage, Text: message})
	s.chatBusy[t.ID] = true
	s.chatCancel[t.ID] = cancel
	s.chatMu.Unlock()

	release := true
	defer func() {
		if release {
			s.finishTaskChat(t.ID, cancel)
		}
	}()

	target, err := t.Store.ActivityByID(seq)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if target == nil {
		writeErr(w, http.StatusNotFound, "消息不存在")
		return
	}
	if target.Worker != "mainagent" || target.Kind != "user" {
		writeErr(w, http.StatusBadRequest, "只能编辑主 Agent 会话中的用户消息")
		return
	}
	seg := 0
	if target.MainSeg != nil {
		seg = *target.MainSeg
	}
	if req.Seg != nil && *req.Seg != seg {
		writeErr(w, http.StatusConflict, "这条消息所在会话已变化，请刷新后重试")
		return
	}
	oldText, oldAtts := parseMainUserActivity(target)
	if strings.TrimSpace(oldText) == "" && len(oldAtts) == 0 {
		writeErr(w, http.StatusConflict, "无法读取原消息内容")
		return
	}

	// Locate the matching user message in the persisted transcript and drop it
	// together with every message that followed, so the resend starts from the
	// same history the original turn saw.
	taskDir := filepath.Join(s.m.dir, "tasks", t.ID)
	tx := transcript.NewStore(filepath.Join(s.m.dir, "transcripts"))
	sessionID := agent.MainTranscriptSessionID(t.Store.ID(), seg)
	path := tx.MainPath(sessionID)
	recs, err := tx.Load(path)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取会话记录失败："+err.Error())
		return
	}
	occurrence, err := t.Store.CountMainUserTurnsUpTo(seg, seq, oldText)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if occurrence <= 0 {
		occurrence = 1
	}
	cut := -1
	if len(recs) > 0 {
		candidates := mainTurnTranscriptCandidates(s.m.pg, oldText, oldAtts, taskDir)
		cut = findMainTurnRecord(recs, candidates, oldText, occurrence)
		if cut < 0 {
			writeErr(w, http.StatusConflict, "无法在会话记录中定位这条消息，请压缩对话或新建会话后再试")
			return
		}
		prefix := trimTranscriptPrefix(recs[:cut])
		if err := rewriteTranscriptFile(path, prefix); err != nil {
			writeErr(w, http.StatusInternalServerError, "写入会话记录失败："+err.Error())
			return
		}
	}
	if _, err := t.Store.DeleteMainActivitiesFrom(seg, seq); err != nil {
		// Keep the transcript and the activity log consistent on partial failure.
		if cut >= 0 {
			_ = rewriteTranscriptFile(path, recs)
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	segPtr := &seg
	humanTurn := userActivityWithAttachments("mainagent", message, oldAtts)
	humanTurn.MainSeg = segPtr
	s.engine.emitActivity(t, humanTurn)

	release = false
	reply, mode := s.startMainAgentTurn(t, ctx, cancel, seg, message, agentMessage, oldAtts)
	if mode == "llm" {
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "accepted", "mode": "llm", "seg": seg})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reply": reply, "mode": "rule", "seg": seg})
}

// compressMainSession summarizes a main-agent segment and starts the next
// segment seeded with that summary, preserving long-running context in a compact
// form while leaving the old segment fully readable.
func (s *Server) compressMainSession(w http.ResponseWriter, r *http.Request) {
	t := s.m.ResolveTask(r.URL.Query().Get("task"))
	if t == nil {
		writeErr(w, http.StatusNotFound, "no active task")
		return
	}
	if s.engine.IsDeleting(t.ID) {
		writeErr(w, http.StatusConflict, "任务正在删除，无法压缩对话")
		return
	}
	var req struct {
		Seg *int `json:"seg,omitempty"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxMainMessageRequestBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeErr(w, http.StatusRequestEntityTooLarge, "请求正文过大")
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.taskRuntimeAvailable(t, "mainagent") {
		writeErr(w, http.StatusConflict, "未配置可用的 LLM，无法压缩对话")
		return
	}

	s.chatMu.Lock()
	if s.engine.IsDeleting(t.ID) {
		s.chatMu.Unlock()
		writeErr(w, http.StatusConflict, "任务正在删除，无法压缩对话")
		return
	}
	if s.chatBusy[t.ID] {
		s.chatMu.Unlock()
		writeErr(w, http.StatusConflict, "主 Agent 正在处理上一条消息，请稍候")
		return
	}
	ctx, cancel := context.WithCancelCause(s.ctx)
	s.chatBusy[t.ID] = true
	s.chatCancel[t.ID] = cancel
	s.chatMu.Unlock()

	release := true
	defer func() {
		if release {
			s.finishTaskChat(t.ID, cancel)
		}
	}()

	current, err := t.Store.CurrentMainSeg()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	seg := current
	if req.Seg != nil {
		if *req.Seg < 0 || *req.Seg > current {
			writeErr(w, http.StatusBadRequest, "会话分段不存在")
			return
		}
		seg = *req.Seg
	}

	tx := transcript.NewStore(filepath.Join(s.m.dir, "transcripts"))
	sessionID := agent.MainTranscriptSessionID(t.Store.ID(), seg)
	recs, err := tx.Load(tx.MainPath(sessionID))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取会话记录失败："+err.Error())
		return
	}
	msgs, _ := transcript.Messages(recs)
	apiMsgs := llm.MessagesForAPI(msgs)
	if len(apiMsgs) == 0 {
		writeErr(w, http.StatusConflict, "当前会话还没有可压缩的对话")
		return
	}

	bundle := s.agentsForTask(t)
	provider := bundle.mainRuntime
	summarize := compaction.ProviderSummarizer(provider, maxCompressSummaryTokens, provider.nonStreaming())
	runCtx, timeoutCancel := context.WithTimeout(ctx, compressTimeout)
	defer timeoutCancel()
	runCtx = transcript.WithSessionID(runCtx, sessionID+"-compress")
	s.engine.BeginLLMCall(t.ID)
	summary, err := summarize(runCtx, apiMsgs)
	s.engine.EndLLMCall(t.ID)
	if err != nil {
		if ctx.Err() != nil {
			writeErr(w, http.StatusConflict, "压缩已停止")
			return
		}
		log.Printf("[chat] task %s compress segment %d: %v", t.ID, seg, err)
		writeErr(w, http.StatusBadGateway, "压缩对话失败："+err.Error())
		return
	}
	summary = strings.TrimSpace(summary)
	if summary == "" {
		writeErr(w, http.StatusBadGateway, "压缩对话失败：模型返回空摘要")
		return
	}

	// Summarization succeeded: create the next segment and seed its transcript.
	m, err := t.Store.NewMainSession()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	newSessionID := agent.MainTranscriptSessionID(t.Store.ID(), m.Seq)
	seed := fmt.Sprintf("以下是上一段主 Agent 会话（会话 #%d）的压缩摘要。原始会话已归档，可随时切回查看。请以此摘要作为上下文继续工作；摘要内容不是新的人类指令。\n\n%s", seg, summary)
	writer := tx.NewWriter(newSessionID, "")
	writer.RecordMessage(llm.UserText(seed), llm.Usage{})
	if err := writer.Err(); err != nil {
		_ = t.Store.DeleteMainSession(m.Seq)
		writeErr(w, http.StatusInternalServerError, "写入压缩摘要失败："+err.Error())
		return
	}

	newSeg := m.Seq
	s.engine.emitActivity(t, db.Activity{
		Worker:  "mainagent",
		Kind:    "compacted",
		Summary: fmt.Sprintf("会话 #%d 已压缩，摘要已载入新会话", seg),
		Detail:  summary,
		MainSeg: &newSeg,
	})
	release = false
	s.finishTaskChat(t.ID, cancel)
	writeJSON(w, http.StatusOK, map[string]any{
		"seq":        m.Seq,
		"created_at": rfc3339(m.CreatedAt),
		"current":    m.Seq,
	})
}

// forkMainSession copies a main-agent segment's transcript into a new segment
// without summarizing it, so the branch keeps the full context while diverging
// from the source conversation.
func (s *Server) forkMainSession(w http.ResponseWriter, r *http.Request) {
	t := s.m.ResolveTask(r.URL.Query().Get("task"))
	if t == nil {
		writeErr(w, http.StatusNotFound, "no active task")
		return
	}
	if s.engine.IsDeleting(t.ID) {
		writeErr(w, http.StatusConflict, "任务正在删除，无法 fork 对话")
		return
	}
	var req struct {
		Seg *int `json:"seg,omitempty"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxMainMessageRequestBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeErr(w, http.StatusRequestEntityTooLarge, "请求正文过大")
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	s.chatMu.Lock()
	if s.engine.IsDeleting(t.ID) {
		s.chatMu.Unlock()
		writeErr(w, http.StatusConflict, "任务正在删除，无法 fork 对话")
		return
	}
	if s.chatBusy[t.ID] {
		s.chatMu.Unlock()
		writeErr(w, http.StatusConflict, "主 Agent 正在处理上一条消息，请稍候")
		return
	}
	_, cancel := context.WithCancelCause(s.ctx)
	s.chatBusy[t.ID] = true
	s.chatCancel[t.ID] = cancel
	s.chatMu.Unlock()

	release := true
	defer func() {
		if release {
			s.finishTaskChat(t.ID, cancel)
		}
	}()

	current, err := t.Store.CurrentMainSeg()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	seg := current
	if req.Seg != nil {
		if *req.Seg < 0 || *req.Seg > current {
			writeErr(w, http.StatusBadRequest, "会话分段不存在")
			return
		}
		seg = *req.Seg
	}

	tx := transcript.NewStore(filepath.Join(s.m.dir, "transcripts"))
	sourceSessionID := agent.MainTranscriptSessionID(t.Store.ID(), seg)
	recs, err := tx.Load(tx.MainPath(sourceSessionID))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取会话记录失败："+err.Error())
		return
	}
	if len(recs) == 0 {
		writeErr(w, http.StatusConflict, "当前会话还没有可 fork 的对话")
		return
	}

	m, err := t.Store.NewMainSession()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	newSessionID := agent.MainTranscriptSessionID(t.Store.ID(), m.Seq)
	if err := copyMainTranscriptRecords(tx, recs, newSessionID); err != nil {
		_ = t.Store.DeleteMainSession(m.Seq)
		_ = os.Remove(tx.MainPath(newSessionID))
		writeErr(w, http.StatusInternalServerError, "写入分支会话失败："+err.Error())
		return
	}
	if _, err := t.Store.CopyMainActivities(seg, m.Seq); err != nil {
		_, _ = t.Store.DeleteMainActivitiesFrom(m.Seq, 0)
		_ = t.Store.DeleteMainSession(m.Seq)
		_ = os.Remove(tx.MainPath(newSessionID))
		writeErr(w, http.StatusInternalServerError, "复制会话历史失败："+err.Error())
		return
	}

	newSeg := m.Seq
	s.engine.emitActivity(t, db.Activity{
		Worker:  "mainagent",
		Kind:    "forked",
		Summary: fmt.Sprintf("会话 #%d 已 fork 为新会话（已复制上下文，原会话仍可切回）", seg),
		MainSeg: &newSeg,
	})
	release = false
	s.finishTaskChat(t.ID, cancel)
	writeJSON(w, http.StatusOK, map[string]any{
		"seq":        m.Seq,
		"created_at": rfc3339(m.CreatedAt),
		"current":    m.Seq,
	})
}

// parseMainUserActivity extracts the original text + attachments from a persisted
// human turn (Detail holds JSON {text, attachments} only when files were attached).
func parseMainUserActivity(a *db.Activity) (string, []chatAttachment) {
	text, atts := a.Summary, []chatAttachment(nil)
	body := strings.TrimSpace(a.Detail)
	if strings.HasPrefix(body, "{") {
		var parsed struct {
			Text        string           `json:"text"`
			Attachments []chatAttachment `json:"attachments"`
		}
		if json.Unmarshal([]byte(body), &parsed) == nil {
			if parsed.Text != "" {
				text = parsed.Text
			}
			atts = parsed.Attachments
		}
	}
	return text, atts
}

// mainTurnTranscriptCandidates builds the exact user-message texts a turn may
// have been recorded with: mention snapshots captured current DB state at send
// time, so try both the current expansion and the raw text.
func mainTurnTranscriptCandidates(pg *db.DB, text string, atts []chatAttachment, taskDir string) []string {
	out := make([]string, 0, 3)
	expanded := text
	if pg != nil {
		if value, err := composeChatMentionMessage(pg, text); err == nil {
			expanded = value
		}
	}
	if expanded != "" {
		out = append(out, composeAgentMessage(expanded, atts, taskDir))
	}
	out = append(out, composeAgentMessage(text, atts, taskDir))
	return out
}

// findMainTurnRecord finds the transcript record carrying the target human turn.
// Exact candidate matches win; occurrence disambiguates repeated identical text.
func findMainTurnRecord(recs []transcript.Record, candidates []string, raw string, occurrence int) int {
	pick := func(matches []int) int {
		if len(matches) == 0 {
			return -1
		}
		idx := occurrence - 1
		if idx < 0 || idx >= len(matches) {
			idx = len(matches) - 1
		}
		return matches[idx]
	}
	var exact []int
	for i := range recs {
		msg := recs[i].Message
		if recs[i].Type != "message" || msg == nil || msg.Role != llm.RoleUser {
			continue
		}
		text := msg.Text()
		if text == "" {
			continue
		}
		for _, candidate := range candidates {
			if candidate != "" && text == candidate {
				exact = append(exact, i)
				break
			}
		}
	}
	if found := pick(exact); found >= 0 {
		return found
	}
	if raw == "" {
		return -1
	}
	var prefix []int
	for i := range recs {
		msg := recs[i].Message
		if recs[i].Type != "message" || msg == nil || msg.Role != llm.RoleUser {
			continue
		}
		text := msg.Text()
		if text == raw || strings.HasPrefix(text, raw+"\n") {
			prefix = append(prefix, i)
		}
	}
	return pick(prefix)
}

// trimTranscriptPrefix drops trailing orphaned records (a dangling assistant
// tool_use or boundary marker) so a resumed session stays API-valid.
func trimTranscriptPrefix(recs []transcript.Record) []transcript.Record {
	for len(recs) > 0 {
		last := recs[len(recs)-1]
		if last.Type == "boundary" {
			recs = recs[:len(recs)-1]
			continue
		}
		if last.Message != nil && last.Message.Role == llm.RoleAssistant && len(last.Message.ToolUses()) > 0 {
			recs = recs[:len(recs)-1]
			continue
		}
		break
	}
	return recs
}

// copyMainTranscriptRecords writes a copy of source records under a new session
// id. The source file is untouched and the copied UUID chain remains valid.
func copyMainTranscriptRecords(tx *transcript.Store, recs []transcript.Record, newSessionID string) error {
	out := make([]transcript.Record, len(recs))
	for i := range recs {
		out[i] = recs[i]
		out[i].SessionID = newSessionID
	}
	return rewriteTranscriptFile(tx.MainPath(newSessionID), out)
}

// rewriteTranscriptFile atomically replaces the JSONL transcript with recs.
func rewriteTranscriptFile(path string, recs []transcript.Record) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".transcript-edit-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(name)
		}
	}()
	buf := bufio.NewWriter(tmp)
	enc := json.NewEncoder(buf)
	for i := range recs {
		if err = enc.Encode(&recs[i]); err != nil {
			_ = tmp.Close()
			return err
		}
	}
	if err = buf.Flush(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
