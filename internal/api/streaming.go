package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/getrunkite/runkite/internal/jsonvalue"
	"github.com/getrunkite/runkite/internal/metrics"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/transport"
)

// Keep application command arguments lossless without changing typed command
// IDs or method parsing. Shared by the HTTP and WebSocket command doors.
type streamingCommandRequest struct {
	*models.StreamingCommand
	Params json.RawMessage `json:"params"`
}

func (wire *streamingCommandRequest) decodeParams() error {
	if len(wire.Params) == 0 {
		return nil
	}
	return jsonvalue.Unmarshal(wire.Params, &wire.StreamingCommand.Params)
}

// POST /threads/{threadID}/stream -- Open SSE event stream
func (s *Server) handleOpenThreadStream(w http.ResponseWriter, r *http.Request) {
	threadID := r.PathValue("threadID")

	var req models.EventStreamRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Verify thread exists
	if _, err := s.store.GetThread(r.Context(), threadID); err != nil {
		handleStoreError(w, err)
		return
	}

	// Find active runs on this thread
	runs, err := s.store.SearchRuns(r.Context(), &models.RunSearchRequest{
		ThreadID: threadID,
		Limit:    10,
	})
	if err != nil {
		handleStoreError(w, err)
		return
	}

	// Find the most recent non-terminal run
	var activeRunID, activeIncarnation string
	for _, run := range runs {
		if !isTerminalStatus(run.Status) {
			activeRunID = run.RunID
			activeIncarnation = state.RunIdentity(run)
			break
		}
	}

	if activeRunID == "" {
		// No active run -- return empty stream that waits for one
		// For now, return an error (full implementation would use ThreadEventSession)
		writeError(w, http.StatusNotFound, "no active run on this thread")
		return
	}

	// Subscribe FIRST so live events aren't missed, then replay history
	// (same pattern as streamExistingRun / waitExistingRun).
	streamCtx, stopStream := context.WithCancel(r.Context())
	defer stopStream()
	eventCh, err := s.broker.Subscribe(streamCtx, activeRunID, activeIncarnation)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to subscribe")
		return
	}

	metrics.ActiveSSEConnections.Inc()
	defer metrics.ActiveSSEConnections.Dec()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)

	flusher, ok := w.(http.Flusher)
	if !ok {
		return
	}

	channelSet := make(map[string]bool)
	for _, ch := range req.Channels {
		channelSet[ch] = true
	}

	sseEmit := func(event *transport.RunEvent, streamEvent *models.StreamingEvent) error {
		eventJSON, _ := json.Marshal(streamEvent)
		if _, err := fmt.Fprintf(w, "id: %s\nevent: %s\ndata: %s\n\n", event.EventID, event.Method, string(eventJSON)); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	}

	_ = s.replayAndTail(streamCtx, activeRunID, activeIncarnation, req.Since, channelSet, eventCh, sseEmit)
}

// replayAndTail is the transport-agnostic core of "replay history, then tail
// live events, converting each to a StreamingEvent, until a terminal event."
// Shared by SSE (handleOpenThreadStream) and WebSocket (handleThreadWebSocket)
// so the two transports can never drift in replay/dedup/channel-filter
// semantics -- only how a converted event gets put on the wire differs.
func (s *Server) replayAndTail(
	ctx context.Context,
	runID, incarnation string,
	since *int64,
	channelSet map[string]bool,
	eventCh <-chan *transport.RunEvent,
	emit func(event *transport.RunEvent, streamEvent *models.StreamingEvent) error,
) error {
	seq := int64(0)
	toStreamEvent := func(event *transport.RunEvent) (*models.StreamingEvent, bool) {
		method := event.Method
		// tool_auth is control-plane policy deny DX — always forward like
		// lifecycle/end/error so channel filters don't hide denials.
		if method != "lifecycle" && method != "end" && method != "error" && method != "tool_auth" {
			if len(channelSet) > 0 && !channelSet[method] && !channelSet["*"] {
				return nil, false
			}
		}
		seq++
		return &models.StreamingEvent{
			Type:    "event",
			EventID: event.EventID,
			Seq:     seq,
			Method:  method,
			Params: map[string]interface{}{
				"namespace": event.Namespace,
				"timestamp": event.Ts,
				"data":      json.RawMessage(event.Data),
			},
		}, true
	}

	return s.replayRunEvents(ctx, runID, incarnation, since, eventCh, func(event *transport.RunEvent) error {
		if se, ok := toStreamEvent(event); ok {
			return emit(event, se)
		}
		return nil
	})
}

// POST /threads/{threadID}/commands -- Send streaming command
func (s *Server) handleThreadCommand(w http.ResponseWriter, r *http.Request) {
	threadID := r.PathValue("threadID")

	var cmd models.StreamingCommand
	wire := streamingCommandRequest{StreamingCommand: &cmd}
	if err := readJSON(r, &wire); err != nil {
		writeError(w, http.StatusBadRequest, "invalid command")
		return
	}
	if err := wire.decodeParams(); err != nil {
		writeError(w, http.StatusBadRequest, "invalid command")
		return
	}

	// Verify thread exists
	if _, err := s.store.GetThread(r.Context(), threadID); err != nil {
		handleStoreError(w, err)
		return
	}

	// Handle command based on method
	switch cmd.Method {
	case "run.start":
		run, err := s.runStartCommandCore(r, threadID, &cmd)
		writeCommandResult(w, cmd.ID, "run_start_failed", run, err)
	case "input.respond":
		run, err := s.inputRespondCommandCore(r, threadID, &cmd)
		writeCommandResult(w, cmd.ID, "resume_failed", run, err)
	default:
		writeJSON(w, http.StatusOK, models.StreamingCommandResponse{
			Type:    "error",
			ID:      cmd.ID,
			Error:   "unknown_method",
			Message: fmt.Sprintf("unknown command method: %s", cmd.Method),
		})
	}
}

// writeCommandResult formats a StreamingCommandResponse for the REST
// /threads/{id}/commands endpoint from a (run, err) pair. Shared shape with
// the WebSocket command dispatcher (see websocket.go), which formats the
// same core-function results as WS frames instead of an HTTP response body.
func writeCommandResult(w http.ResponseWriter, id int, failErrCode string, run *models.Run, err error) {
	if err != nil {
		writeJSON(w, http.StatusOK, models.StreamingCommandResponse{
			Type:    "error",
			ID:      id,
			Error:   failErrCode,
			Message: err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, models.StreamingCommandResponse{
		Type: "success",
		ID:   id,
		Result: map[string]interface{}{
			"run_id": run.RunID,
		},
	})
}

// runStartCommandCore creates and enqueues a run from a "run.start" command's
// params. HTTP-independent so both the REST commands endpoint and the
// WebSocket handler can share it.
func (s *Server) runStartCommandCore(r *http.Request, threadID string, cmd *models.StreamingCommand) (*models.Run, error) {
	agentID, _ := cmd.Params["agent_id"].(string)
	input, _ := json.Marshal(cmd.Params["input"])

	req := &models.RunCreate{
		AgentID: agentID,
		Input:   input,
	}

	run, assignment, err := s.createRun(r, threadID, req)
	if err != nil {
		return nil, err
	}
	if err := s.enqueue(r.Context(), assignment); err != nil {
		s.rollbackCreatedRun(r.Context(), run)
		return nil, err
	}
	return run, nil
}

// inputRespondCommandCore creates a resume run from an "input.respond"
// command's params. HTTP-independent, same sharing rationale as above.
//
// Interrupt double-respond guard: requires the thread's most recent run
// to actually be interrupted before proceeding, closing two real gaps a
// bare "find the latest run" had -- responding when there's genuinely
// nothing interrupted (the previous version silently carried on with an
// empty agent_id, which only failed later and confusingly, at agent
// lookup inside createRunCtx) and a STALE respond (a client retry, or
// simply a duplicate/late message) arriving after the interrupt it was
// meant for has already been resolved and the thread moved on to
// running/idle/success -- previously this created a second, spurious
// resume run using an old response payload against whatever the
// thread's CURRENT latest run happened to be, not the interrupt the
// client actually thinks it's answering.
//
// TryClaimThread's own atomicity (inside createRunCtx) already prevents
// two genuinely CONCURRENT respond calls from both succeeding -- exactly
// one claims the thread and creates the resume run, the other gets a
// clean conflict. This check closes the complementary, non-concurrent
// case: a respond that arrives (whether concurrently or much later)
// once the interrupt it was answering no longer exists.
func (s *Server) inputRespondCommandCore(r *http.Request, threadID string, cmd *models.StreamingCommand) (*models.Run, error) {
	response, present := cmd.Params["response"]
	if !present {
		return nil, fmt.Errorf("input.respond requires response; null is an explicit response")
	}
	resume := map[string]any{"response": response}
	if interruptID, present := cmd.Params["interrupt_id"]; present {
		resume["interrupt_id"] = interruptID
	}
	responseJSON, err := json.Marshal(resume)
	if err != nil {
		return nil, fmt.Errorf("encode input.respond response: %w", err)
	}

	// Find the agent_id from the interrupted run
	runs, _ := s.store.SearchRuns(r.Context(), &models.RunSearchRequest{
		ThreadID: threadID,
		Limit:    1,
	})
	if len(runs) == 0 || runs[0].Status != models.RunStatusInterrupted {
		return nil, &state.ErrConflict{
			Resource: "thread",
			ID:       threadID,
			Reason:   "has no interrupted run to respond to (already resolved, or nothing was ever interrupted)",
		}
	}
	agentID := runs[0].AgentID

	req := &models.RunCreate{
		AgentID:       agentID,
		ResumeCommand: responseJSON,
	}

	run, assignment, err := s.createRun(r, threadID, req)
	if err != nil {
		return nil, err
	}
	if err := s.enqueue(r.Context(), assignment); err != nil {
		s.rollbackCreatedRun(r.Context(), run)
		return nil, err
	}
	return run, nil
}
