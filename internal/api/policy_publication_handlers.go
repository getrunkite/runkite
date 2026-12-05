package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
)

type publicationProblem struct {
	status int
	code   string
}

func (problem *publicationProblem) Error() string { return problem.code }
func publicationError(status int, code string) error {
	return &publicationProblem{status: status, code: code}
}

func writePolicyPublicationError(w http.ResponseWriter, err error) {
	status, code := http.StatusServiceUnavailable, "publication_unavailable"
	var problem *publicationProblem
	var conflict *state.ErrConflict
	switch {
	case errors.As(err, &problem):
		status, code = problem.status, problem.code
	case errors.Is(err, state.ErrPolicyCommitUnknown):
		code = "publication_commit_unknown"
	case errors.As(err, &conflict):
		status, code = http.StatusConflict, "publication_conflict"
	case errors.Is(err, state.ErrPolicyLedgerInvalid):
		status, code = http.StatusUnprocessableEntity, "publication_invalid"
	}
	message := "Publication could not be confirmed. Keep the exact request and operation ID, then explicitly retry that same request or investigate recorded history. Do not assume rollback."
	switch code {
	case "publication_admin_required":
		message = "Policy publication requires an authenticated identity with explicit Admin permission, including on legacy or open deployments."
	case "publication_content_type":
		message = "Policy publication requires application/json."
	case "publication_too_large":
		message = "The complete policy publication request is limited to one MiB."
	case "publication_invalid":
		message = "Invalid publication request. Check exact supported fields, bounds, durable preconditions and canonical candidate ordering. Normalize the draft explicitly and review it again when needed."
	case "publication_source_unavailable":
		message = "An enabled, supported and bounded active policy source is required. No new publication was attempted."
	case "publication_source_changed":
		message = "The active source and observed SQL snapshot do not match the request. Load the source again and review the draft before a new operation."
	case "publication_conflict":
		message = "The expected SQL head, rows or operation identity changed. Investigate recorded history before starting a new operation."
	case "publication_drift":
		message = "Untracked SQL policy changes block publication and restore. Resolve drift through the documented operator procedure."
	case "publication_restore_unavailable":
		message = "The selected record has no complete supported After snapshot. No empty or truncated replacement was substituted."
	case "publication_restore_changed":
		message = "The restore source belongs to another lineage or its recorded content does not match this candidate."
	case "publication_operation_conflict":
		message = "This operation ID was already used for different input or a different caller. Keep the original request and inspect recorded history."
	case "publication_unsupported":
		message = "Conditional publication requires the supported SQL snapshot and policy ledger interfaces."
	}
	writeJSON(w, status, policyPublicationError{Code: code, Message: message})
}

func policyPublicationAccess(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	result := auth.FromContext(r.Context())
	if !auth.AllowsAdminAccess(result, true) || !auth.HasVerifiedIdentity(result) {
		writePolicyPublicationError(w, publicationError(http.StatusForbidden, "publication_admin_required"))
		return false
	}
	return true
}

func writePolicyPublicationJSON(w http.ResponseWriter, value any) {
	raw, err := json.Marshal(value)
	if err != nil || len(raw) > 2<<20 {
		writePolicyPublicationError(w, publicationError(http.StatusServiceUnavailable, "publication_unavailable"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func samePublicationHead(expected *policyHistoryHead, actual *models.PolicyPublicationHead) bool {
	if expected == nil || actual == nil {
		return expected == nil && actual == nil
	}
	return expected.LineageID == actual.LineageID && expected.Generation == strconv.FormatInt(actual.Generation, 10) && expected.PublicationID == actual.PublicationID && expected.ContentDigest == actual.ContentDigest && expected.RowsFingerprint == actual.RowsFingerprint && expected.CommittedAt.Equal(actual.CommittedAt)
}

func publicationAuthorityMatches(source *policy.PreviewSource, snapshot *models.PolicyOverlaySnapshot) bool {
	if source == nil || source.OverlayAuthority == nil || snapshot == nil {
		return false
	}
	authority := source.OverlayAuthority
	if snapshot.Head == nil {
		if authority.Mode != "content_only" || authority.Head != nil {
			return false
		}
	} else {
		if authority.Mode != "sql_publication" || authority.Head == nil {
			return false
		}
		head := authority.Head
		if !samePublicationHead(&policyHistoryHead{LineageID: head.LineageID, Generation: head.Generation, PublicationID: head.PublicationID, ContentDigest: head.ContentDigest, RowsFingerprint: head.RowsFingerprint, CommittedAt: head.CommittedAt}, snapshot.Head) {
			return false
		}
	}
	activeDigest, err := models.PolicyOverlayContentDigest(publicationContent(source.Overlays))
	if err != nil {
		return false
	}
	rows, err := models.PolicyOverlayContentFromSnapshot(snapshot)
	if err != nil {
		return false
	}
	rowsDigest, err := models.PolicyOverlayContentDigest(rows)
	return err == nil && activeDigest == rowsDigest
}

// Caller holds policyOverlayMu. Reads never initialize history or reload the
// engine. SQL CAS still decides whether these observations remain current.
func (s *Server) capturePublicationSource(ctx context.Context, ledger state.PolicyLedgerStore, restore *string) (*policyPublicationSourceResponse, *policy.PreviewSource, error) {
	store, ok := s.store.(state.PolicyOverlayStore)
	if !ok {
		return nil, nil, publicationError(http.StatusNotImplemented, "publication_unsupported")
	}
	engine := s.activePolicyEngine()
	source, err := engine.CapturePreviewSource()
	if err != nil {
		return nil, nil, publicationError(http.StatusConflict, "publication_source_unavailable")
	}
	snapshot, err := store.LoadPolicyOverlaySnapshot(tenant.SystemContext(ctx))
	if err != nil || snapshot == nil {
		return nil, nil, publicationError(http.StatusServiceUnavailable, "publication_unavailable")
	}
	fingerprint := models.PolicyOverlaySnapshotFingerprint(snapshot)
	if !models.ValidPolicyRowsFingerprint(fingerprint) {
		return nil, nil, publicationError(http.StatusServiceUnavailable, "publication_unavailable")
	}
	if snapshot.Head != nil && snapshot.Head.RowsFingerprint != fingerprint {
		return nil, nil, publicationError(http.StatusConflict, "publication_drift")
	}
	if !publicationAuthorityMatches(source, snapshot) {
		return nil, nil, publicationError(http.StatusConflict, "publication_source_changed")
	}
	content, err := models.PolicyOverlayContentFromSnapshot(snapshot)
	if err != nil {
		return nil, nil, publicationError(http.StatusServiceUnavailable, "publication_unavailable")
	}
	if restore != nil {
		previous, err := ledger.GetPolicyPublication(tenant.SystemContext(ctx), *restore)
		var missing *state.ErrNotFound
		if errors.As(err, &missing) || (err == nil && (previous == nil || previous.SnapshotMetadataOnly || previous.After == nil || previous.After.MetadataOnly || previous.After.Content == nil)) {
			return nil, nil, publicationError(http.StatusUnprocessableEntity, "publication_restore_unavailable")
		}
		if err != nil {
			return nil, nil, publicationError(http.StatusServiceUnavailable, "publication_unavailable")
		}
		if snapshot.Head == nil || previous.Head.LineageID != snapshot.Head.LineageID || previous.Head.Generation > snapshot.Head.Generation {
			return nil, nil, publicationError(http.StatusConflict, "publication_restore_changed")
		}
		content = models.CanonicalPolicyOverlayContent(*previous.After.Content)
	}
	candidate := publicationOverlays(content)
	if models.ValidatePolicyOverlayContent(content) != nil || policy.ValidatePreviewOverlaySet(candidate) != nil {
		if restore == nil {
			return nil, nil, publicationError(http.StatusConflict, "publication_source_unavailable")
		}
		return nil, nil, publicationError(http.StatusUnprocessableEntity, "publication_restore_unavailable")
	}
	matches, err := engine.PreviewSourceMatches(source.SourceDigest)
	if err != nil || !matches || s.activePolicyEngine() != engine {
		return nil, nil, publicationError(http.StatusConflict, "publication_source_changed")
	}
	sampled := time.Now().UTC()
	response := &policyPublicationSourceResponse{SchemaVersion: 1, Source: policyPublicationSource, InstanceID: s.postureInstanceID, SampledAt: sampled, Expected: policyPublicationExpected{RowsFingerprint: fingerprint}, Candidate: candidate, RestoreFromPublicationID: restore}
	if snapshot.Head != nil {
		head := historyHead(*snapshot.Head)
		response.Expected.Head = &head
	}
	response.PreviewSource = &policyPreviewSourceResponse{SchemaVersion: 1, Source: "active_http_process_policy", InstanceID: s.postureInstanceID, SampledAt: sampled, PreviewOnly: true, SourceDigest: source.SourceDigest, PolicyRevision: source.PolicyRevision, OverlayDigest: source.OverlayDigest, Overlays: source.Overlays, RemotePolicy: source.RemotePolicy, RemotePolicyRevision: source.RemotePolicyRevision, OverlayAuthority: source.OverlayAuthority}
	return response, source, nil
}

func (s *Server) handleAdminPolicyPublicationSource(w http.ResponseWriter, r *http.Request) {
	if !policyPublicationAccess(w, r) {
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(r.URL.RawQuery) > 256 {
		writePolicyPublicationError(w, publicationError(http.StatusUnprocessableEntity, "publication_invalid"))
		return
	}
	var restore *string
	if len(query) != 0 {
		values, ok := query["restore_from_publication_id"]
		if len(query) != 1 || !ok || len(values) != 1 || !models.ValidPolicyPublicationID(values[0]) {
			writePolicyPublicationError(w, publicationError(http.StatusUnprocessableEntity, "publication_invalid"))
			return
		}
		restore = &values[0]
	}
	ledger, ok := s.store.(state.PolicyLedgerStore)
	if !ok {
		writePolicyPublicationError(w, publicationError(http.StatusNotImplemented, "publication_unsupported"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	s.policyOverlayMu.Lock()
	source, _, err := s.capturePublicationSource(ctx, ledger, restore)
	s.policyOverlayMu.Unlock()
	if err != nil {
		writePolicyPublicationError(w, err)
		return
	}
	writePolicyPublicationJSON(w, source)
}

func (s *Server) commitPolicyPublication(ctx context.Context, request *policyPublicationRequest, preview *policy.PreviewRequest, commit state.PolicyCommitRequest) (receipt *models.PolicyCommitReceipt, err error) {
	s.policyOverlayMu.Lock()
	defer s.policyOverlayMu.Unlock()
	ledger, ok := s.store.(state.PolicyLedgerStore)
	if !ok {
		return nil, publicationError(http.StatusNotImplemented, "publication_unsupported")
	}
	// Replay is read-only and deliberately precedes current-source checks. A
	// previous successful commit changed its own source, and later writes may
	// have advanced it again. Never use the mutating commit API as a probe.
	receipt, err = ledger.FindPolicyCommitReceipt(ctx, commit)
	if err != nil {
		var conflict *state.ErrConflict
		if errors.As(err, &conflict) {
			return nil, publicationError(http.StatusConflict, "publication_operation_conflict")
		}
		return nil, err
	}
	if receipt != nil {
		return receipt, nil
	}
	// A peer can commit this exact operation after the first lookup missed but
	// before our source/CAS check. Resolve that race with another immutable
	// lookup, never by attempting an extra mutation with stale preconditions.
	defer func() {
		if err == nil {
			return
		}
		var problem *publicationProblem
		var conflict *state.ErrConflict
		sourceConflict := errors.As(err, &problem) && problem.status == http.StatusConflict
		if !sourceConflict && !errors.As(err, &conflict) {
			return
		}
		found, lookupErr := ledger.FindPolicyCommitReceipt(ctx, commit)
		if lookupErr == nil && found != nil {
			receipt, err = found, nil
		} else if lookupErr != nil {
			if errors.As(lookupErr, &conflict) {
				err = publicationError(http.StatusConflict, "publication_operation_conflict")
			} else {
				err = lookupErr
			}
		}
	}()
	observed, source, err := s.capturePublicationSource(ctx, ledger, request.RestoreFromPublicationID)
	if err != nil {
		return nil, err
	}
	if observed.Expected.RowsFingerprint != request.Expected.RowsFingerprint || !sameExpectedPublicationHead(observed.Expected.Head, request.Expected.Head) {
		return nil, publicationError(http.StatusConflict, "publication_source_changed")
	}
	if request.RestoreFromPublicationID != nil {
		digest, err := models.PolicyOverlayContentDigest(commit.Candidate)
		archived, archiveErr := models.PolicyOverlayContentDigest(publicationContent(observed.Candidate))
		if err != nil || archiveErr != nil || digest != archived {
			return nil, publicationError(http.StatusConflict, "publication_restore_changed")
		}
	}
	if _, err := source.Preview(ctx, preview); err != nil {
		if errors.Is(err, policy.ErrPreviewConflict) {
			return nil, publicationError(http.StatusConflict, "publication_source_changed")
		}
		if errors.Is(err, policy.ErrPreviewInvalid) {
			return nil, publicationError(http.StatusUnprocessableEntity, "publication_invalid")
		}
		return nil, publicationError(http.StatusServiceUnavailable, "publication_unavailable")
	}
	engine := s.activePolicyEngine()
	matches, err := engine.PreviewSourceMatches(source.SourceDigest)
	if err != nil || !matches || ctx.Err() != nil {
		return nil, publicationError(http.StatusConflict, "publication_source_changed")
	}
	return ledger.CommitPolicyOverlaySet(ctx, commit)
}

func sameExpectedPublicationHead(a, b *policyHistoryHead) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b || (a.LineageID == b.LineageID && a.Generation == b.Generation && a.PublicationID == b.PublicationID && a.ContentDigest == b.ContentDigest && a.RowsFingerprint == b.RowsFingerprint && a.CommittedAt.Equal(b.CommittedAt))
}

func (s *Server) publicationApplication(head models.PolicyPublicationHead) policyPublicationApplication {
	result := policyPublicationApplication{State: "unavailable"}
	engine := s.activePolicyEngine()
	if !engine.Enabled() {
		return result
	}
	posture := engine.Posture()
	if !models.ValidPolicyRevision(posture.Revision) {
		return result
	}
	result.State, result.PolicyRevision, result.OverlayAuthority = "pending", historyNullable(posture.Revision), &posture.OverlayAuthority
	active := posture.OverlayAuthority.Head
	if active == nil {
		return result
	}
	projection := &policyHistoryHead{LineageID: active.LineageID, Generation: active.Generation, PublicationID: active.PublicationID, ContentDigest: active.ContentDigest, RowsFingerprint: active.RowsFingerprint, CommittedAt: active.CommittedAt}
	if samePublicationHead(projection, &head) {
		result.State = "receipt_applied"
	} else if generation, ok := validPolicyHistoryGeneration(active.Generation); ok && active.LineageID == head.LineageID && generation > head.Generation {
		result.State = "newer_applied"
	}
	return result
}

// A plausible head is insufficient evidence for this requested publication.
// Pin the receipt to its complete validated CAS intent before reporting commit.
func validPublicationReceipt(receipt *models.PolicyCommitReceipt, commit *state.PolicyCommitRequest) bool {
	if receipt == nil || commit == nil || commit.ExpectedGeneration == math.MaxInt64 {
		return false
	}
	head := historyHead(receipt.Head)
	if !validPublicationExpected(policyPublicationExpected{Head: &head, RowsFingerprint: head.RowsFingerprint}) || receipt.Head.Generation != commit.ExpectedGeneration+1 || (commit.ExpectedLineageID != "" && receipt.Head.LineageID != commit.ExpectedLineageID) || receipt.Head.PublicationID == commit.ExpectedPublicationID {
		return false
	}
	digest, err := models.PolicyOverlayContentDigest(commit.Candidate)
	return err == nil && receipt.Head.ContentDigest == digest
}

func (s *Server) handleAdminPolicyPublication(w http.ResponseWriter, r *http.Request) {
	if !policyPublicationAccess(w, r) {
		return
	}
	if r.URL.RawQuery != "" {
		writePolicyPublicationError(w, publicationError(http.StatusUnprocessableEntity, "publication_invalid"))
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		writePolicyPublicationError(w, publicationError(http.StatusUnsupportedMediaType, "publication_content_type"))
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, policy.MaxPreviewBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		status, code := http.StatusUnprocessableEntity, "publication_invalid"
		if errors.As(err, &tooLarge) {
			status, code = http.StatusRequestEntityTooLarge, "publication_too_large"
		}
		writePolicyPublicationError(w, publicationError(status, code))
		return
	}
	request, preview, commit, err := parsePolicyPublication(raw)
	if err != nil {
		writePolicyPublicationError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(policyWriterContext(r), 10*time.Second)
	defer cancel()
	receipt, err := s.commitPolicyPublication(ctx, request, preview, *commit)
	if err != nil {
		writePolicyPublicationError(w, err)
		return
	}
	if !validPublicationReceipt(receipt, commit) {
		writePolicyPublicationError(w, state.ErrPolicyCommitUnknown)
		return
	}
	// A known durable receipt is never turned into an HTTP failure because
	// local refresh failed. Refresh reads the latest head, not the old receipt.
	reloadCtx, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	_, _, reloadErr := s.RefreshPolicyOverlays(reloadCtx)
	stop()
	application := s.publicationApplication(receipt.Head)
	if reloadErr != nil || application.State == "unavailable" {
		w.Header().Set("X-Runkite-Policy-Reload", "pending")
	} else {
		w.Header().Set("X-Runkite-Policy-Reload", "checked")
	}
	writeJSON(w, http.StatusOK, policyPublicationResponse{SchemaVersion: 1, Source: policyPublicationSource, InstanceID: s.postureInstanceID, SampledAt: time.Now().UTC(), Receipt: policyPublicationReceipt{Head: historyHead(receipt.Head), OperationID: request.OperationID, Replayed: receipt.Replayed, RestoreFromPublicationID: request.RestoreFromPublicationID}, LocalApplication: application})
}
