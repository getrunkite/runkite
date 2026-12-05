package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/jsonvalue"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/google/uuid"
)

const policyHistorySource = "durable_sql_overlay_history"

type policyHistoryHead struct {
	LineageID       string    `json:"lineage_id"`
	Generation      string    `json:"generation"`
	PublicationID   string    `json:"publication_id"`
	ContentDigest   string    `json:"content_digest"`
	RowsFingerprint string    `json:"rows_fingerprint"`
	CommittedAt     time.Time `json:"committed_at"`
}

type policyHistoryActor struct {
	Identity   *string `json:"identity"`
	Provenance string  `json:"provenance"`
	AuthMode   *string `json:"auth_mode"`
}

type policyHistoryEntry struct {
	Head                     policyHistoryHead  `json:"head"`
	ParentPublicationID      *string            `json:"parent_publication_id"`
	Kind                     string             `json:"kind"`
	Actor                    policyHistoryActor `json:"actor"`
	Reason                   *string            `json:"reason"`
	OperationID              *string            `json:"operation_id"`
	SnapshotState            string             `json:"snapshot_state"`
	SnapshotReason           *string            `json:"snapshot_reason"`
	RestoreFromPublicationID *string            `json:"restore_from_publication_id,omitempty"`
}

type policyHistoryPage struct {
	UpperGeneration *string              `json:"upper_generation"`
	Entries         []policyHistoryEntry `json:"entries"`
	NextCursor      *string              `json:"next_cursor"`
}

type policyHistoryResponse struct {
	SchemaVersion         int                `json:"schema_version"`
	Source                string             `json:"source"`
	SampledAt             time.Time          `json:"sampled_at"`
	RuntimeAuthorityBound bool               `json:"runtime_authority_bound"`
	AuthorizesExecution   bool               `json:"authorizes_execution"`
	State                 string             `json:"state"`
	Head                  *policyHistoryHead `json:"head"`
	Page                  policyHistoryPage  `json:"page"`
}

type policyHistoryPair struct {
	Grants        []models.PolicyGrantContent `json:"grants"`
	MandatoryHITL []models.PolicyHITLContent  `json:"mandatory_hitl"`
}

type policyHistoryDetailResponse struct {
	SchemaVersion         int                `json:"schema_version"`
	Source                string             `json:"source"`
	SampledAt             time.Time          `json:"sampled_at"`
	RuntimeAuthorityBound bool               `json:"runtime_authority_bound"`
	AuthorizesExecution   bool               `json:"authorizes_execution"`
	Entry                 policyHistoryEntry `json:"entry"`
	Before                *policyHistoryPair `json:"before"`
	After                 *policyHistoryPair `json:"after"`
}

type policyHistoryError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type policyHistoryCursor struct {
	Version   int    `json:"v"`
	LineageID string `json:"lineage_id"`
	Upper     string `json:"upper"`
	Before    string `json:"before"`
}

func validPolicyHistoryGeneration(value string) (int64, bool) {
	number, err := strconv.ParseInt(value, 10, 64)
	return number, err == nil && number >= 0 && strconv.FormatInt(number, 10) == value
}

func decodePolicyHistoryCursor(value string) (*policyHistoryCursor, error) {
	if len(value) > 2048 || !strings.HasPrefix(value, "policy-history-v1-") {
		return nil, errors.New("invalid history cursor")
	}
	encoded := strings.TrimPrefix(value, "policy-history-v1-")
	raw, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil || base64.RawURLEncoding.EncodeToString(raw) != encoded {
		return nil, errors.New("invalid history cursor")
	}
	unique, err := jsonvalue.DecodeUnique(raw)
	if err != nil {
		return nil, errors.New("invalid history cursor")
	}
	fields, ok := unique.(map[string]any)
	if !ok || len(fields) != 4 {
		return nil, errors.New("invalid history cursor")
	}
	for key := range fields {
		if key != "v" && key != "lineage_id" && key != "upper" && key != "before" {
			return nil, errors.New("invalid history cursor")
		}
	}
	var cursor policyHistoryCursor
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cursor); err != nil {
		return nil, errors.New("invalid history cursor")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, errors.New("invalid history cursor")
	}
	upper, upperOK := validPolicyHistoryGeneration(cursor.Upper)
	before, beforeOK := validPolicyHistoryGeneration(cursor.Before)
	parsed, err := uuid.Parse(cursor.LineageID)
	if err != nil || parsed.String() != cursor.LineageID || parsed == uuid.Nil || cursor.Version != 1 || !upperOK || !beforeOK || before > upper {
		return nil, errors.New("invalid history cursor")
	}
	return &cursor, nil
}

func encodePolicyHistoryCursor(lineage string, upper, before int64) string {
	raw, _ := json.Marshal(policyHistoryCursor{Version: 1, LineageID: lineage, Upper: strconv.FormatInt(upper, 10), Before: strconv.FormatInt(before, 10)})
	return "policy-history-v1-" + base64.RawURLEncoding.EncodeToString(raw)
}

func historyNullable(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func policyHistoryAccess(w http.ResponseWriter, r *http.Request, strict bool) bool {
	w.Header().Set("Cache-Control", "no-store")
	if !auth.AllowsAdminAccess(auth.FromContext(r.Context()), strict) {
		writeJSON(w, http.StatusForbidden, policyHistoryError{"admin_required", "Policy history requires Admin access."})
		return false
	}
	return true
}

func writePolicyHistoryJSON(w http.ResponseWriter, value any) {
	raw, err := json.Marshal(value)
	if err != nil || len(raw) > 2<<20 {
		writeJSON(w, http.StatusServiceUnavailable, policyHistoryError{"history_unavailable", "Policy history could not be read within its supported bounds."})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func historyHead(value models.PolicyPublicationHead) policyHistoryHead {
	return policyHistoryHead{LineageID: value.LineageID, Generation: strconv.FormatInt(value.Generation, 10), PublicationID: value.PublicationID, ContentDigest: value.ContentDigest, RowsFingerprint: value.RowsFingerprint, CommittedAt: value.CommittedAt.UTC()}
}

func historyEntry(value models.PolicyPublicationSummary) policyHistoryEntry {
	provenance := "unknown"
	if value.Actor.Verified && strings.TrimSpace(value.Actor.Identity) != "" {
		provenance = "authenticated"
	} else if value.Actor.Source == "internal" {
		provenance = "internal"
	}
	actor := policyHistoryActor{Identity: historyNullable(value.Actor.Identity), Provenance: provenance, AuthMode: historyNullable(value.Actor.Source)}
	if provenance == "unknown" {
		actor.Identity = nil
		actor.AuthMode = nil
	}
	snapshotState := "available"
	var snapshotReason *string
	if value.SnapshotMetadataOnly {
		snapshotState = "metadata_only"
		snapshotReason = historyNullable(value.SnapshotReason)
	}

	kind := value.Kind
	switch kind {
	case "legacy_grant_upsert":
		kind = "grant_upsert"
	case "legacy_grant_delete":
		kind = "grant_delete"
	case "legacy_hitl_upsert":
		kind = "hitl_upsert"
	case "legacy_hitl_delete":
		kind = "hitl_delete"
	case "commit":
		kind = "replace"
	}
	var restore *string
	if value.PublicationBinding != nil {
		restore = historyNullable(value.PublicationBinding.RestorePublicationID)
	}
	return policyHistoryEntry{Head: historyHead(value.Head), ParentPublicationID: historyNullable(value.ParentPublicationID), Kind: kind, Actor: actor, Reason: historyNullable(value.Reason), OperationID: historyNullable(value.OperationID), SnapshotState: snapshotState, SnapshotReason: snapshotReason, RestoreFromPublicationID: restore}
}

func historyPair(archive *models.PolicyOverlayArchive) *policyHistoryPair {
	if archive == nil || archive.MetadataOnly || archive.Content == nil {
		return nil
	}
	grants, rules := archive.Content.Grants, archive.Content.MandatoryHITL
	if grants == nil {
		grants = []models.PolicyGrantContent{}
	}
	if rules == nil {
		rules = []models.PolicyHITLContent{}
	}
	return &policyHistoryPair{Grants: grants, MandatoryHITL: rules}
}

func writePolicyHistoryReadError(w http.ResponseWriter, err error) {
	var notFound *state.ErrNotFound
	var conflict *state.ErrConflict
	switch {
	case errors.As(err, &notFound):
		writeJSON(w, http.StatusNotFound, policyHistoryError{"history_not_found", "The recorded policy change was not found."})
	case errors.As(err, &conflict):
		writeJSON(w, http.StatusConflict, policyHistoryError{"history_cursor_changed", "The recorded history changed or this cursor is no longer supported. Load history again."})
	default:
		writeJSON(w, http.StatusServiceUnavailable, policyHistoryError{"history_unavailable", "Recorded policy history is unavailable. No repair or initialization was attempted."})
	}
}

// Read-only: the store supplies page and storage head from one transaction.
// A recorded generation is deliberately not active runtime policy authority.
func (s *Server) handleAdminPolicyHistory(w http.ResponseWriter, r *http.Request) {
	if !policyHistoryAccess(w, r, s.strictPermissions) {
		return
	}
	ledger, ok := s.store.(state.PolicyLedgerStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, policyHistoryError{"history_unsupported", "Recorded policy history requires a supported SQL backend."})
		return
	}

	query, queryErr := url.ParseQuery(r.URL.RawQuery)
	if queryErr != nil {
		writeJSON(w, http.StatusBadRequest, policyHistoryError{"history_query_invalid", "The query is malformed."})
		return
	}

	for key, values := range query {
		if (key != "limit" && key != "cursor") || len(values) != 1 {
			writeJSON(w, http.StatusBadRequest, policyHistoryError{"history_query_invalid", "Use one limit and optional history cursor only."})
			return
		}
	}
	limit := 25
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			writeJSON(w, http.StatusBadRequest, policyHistoryError{"history_query_invalid", "History limit must be between 1 and 100."})
			return
		}
		limit = n
	}
	req := state.PolicyPublicationListRequest{Limit: limit}
	if raw := query.Get("cursor"); raw != "" {
		cursor, err := decodePolicyHistoryCursor(raw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, policyHistoryError{"history_cursor_invalid", "The history cursor is not supported. Load history again."})
			return
		}
		upper, _ := validPolicyHistoryGeneration(cursor.Upper)
		before, _ := validPolicyHistoryGeneration(cursor.Before)
		req.LineageID, req.UpperGeneration, req.BeforeGeneration = cursor.LineageID, &upper, &before
	}
	ctx, cancel := context.WithTimeout(tenant.SystemContext(r.Context()), 5*time.Second)
	defer cancel()
	page, err := ledger.ListPolicyPublications(ctx, req)
	if err != nil {
		writePolicyHistoryReadError(w, err)
		return
	}
	if page == nil {
		writePolicyHistoryReadError(w, errors.New("missing history page"))
		return
	}
	response := policyHistoryResponse{SchemaVersion: 1, Source: policyHistorySource, SampledAt: time.Now().UTC(), State: "uninitialized", Page: policyHistoryPage{Entries: []policyHistoryEntry{}}}
	if page.State.Head != nil {
		head := historyHead(*page.State.Head)
		response.Head = &head
		response.State = "recorded"
		if page.State.Drift {
			response.State = "drift"
		}
		upper := strconv.FormatInt(page.UpperGeneration, 10)
		response.Page.UpperGeneration = &upper
		for _, entry := range page.Items {
			response.Page.Entries = append(response.Page.Entries, historyEntry(entry))
		}
		if page.HasMore && page.NextBeforeGeneration != nil {
			cursor := encodePolicyHistoryCursor(page.LineageID, page.UpperGeneration, *page.NextBeforeGeneration)
			response.Page.NextCursor = &cursor
		}
	} else if len(page.Items) != 0 || page.HasMore {
		writePolicyHistoryReadError(w, errors.New("uninitialized history has entries"))
		return
	}
	writePolicyHistoryJSON(w, response)
}

func (s *Server) handleAdminPolicyHistoryDetail(w http.ResponseWriter, r *http.Request) {
	if !policyHistoryAccess(w, r, s.strictPermissions) {
		return
	}
	ledger, ok := s.store.(state.PolicyLedgerStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, policyHistoryError{"history_unsupported", "Recorded policy history requires a supported SQL backend."})
		return
	}
	if r.URL.RawQuery != "" {
		writeJSON(w, http.StatusBadRequest, policyHistoryError{"history_query_invalid", "Policy history detail does not accept query parameters."})
		return
	}
	id := r.PathValue("publication_id")
	parsed, err := uuid.Parse(id)
	if err != nil || parsed == uuid.Nil || parsed.String() != id {
		writeJSON(w, http.StatusBadRequest, policyHistoryError{"history_id_invalid", "A supported recorded publication ID is required."})
		return
	}
	ctx, cancel := context.WithTimeout(tenant.SystemContext(r.Context()), 5*time.Second)
	defer cancel()
	publication, err := ledger.GetPolicyPublication(ctx, id)
	if err != nil {
		writePolicyHistoryReadError(w, err)
		return
	}
	if publication == nil {
		writePolicyHistoryReadError(w, errors.New("missing publication"))
		return
	}
	response := policyHistoryDetailResponse{SchemaVersion: 1, Source: policyHistorySource, SampledAt: time.Now().UTC(), Entry: historyEntry(publication.PolicyPublicationSummary)}
	if !publication.SnapshotMetadataOnly {
		response.Before = historyPair(publication.Before)
		response.After = historyPair(publication.After)
	}
	writePolicyHistoryJSON(w, response)
}

// The identity is observed by authentication middleware, not by request data.
// This records the principal without guessing API-key/JWT/session mechanism.
func policyWriterContext(r *http.Request) context.Context {
	actor := models.PolicyPublicationActor{Source: "internal_unknown"}
	if result := auth.FromContext(r.Context()); auth.HasVerifiedIdentity(result) {
		actor = models.PolicyPublicationActor{Identity: result.Identity, Verified: true, Source: "verified_principal"}
	}
	return state.WithPolicyPublicationActor(tenant.SystemContext(r.Context()), actor)
}
