#!/usr/bin/env python3
"""Build three OpenAPI 3.1.0 JSON spec files from the existing base spec
plus programmatic additions for every registered route.

Outputs:
  spec/openapi.json          — PUBLIC client API (Agent Protocol + Runkite extensions)
  spec/openapi-admin.json    — /admin-api/* Admin API
  spec/openapi-internal.json — /internal/* Runner/A2A surface
"""

import copy
import json
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent.parent
SPEC_DIR = REPO_ROOT / "spec"

# ---------------------------------------------------------------------------
# Reusable fragments
# ---------------------------------------------------------------------------

_ERR_404 = {
    "description": "Not Found",
    "content": {"application/json": {"schema": {"$ref": "#/components/schemas/ErrorResponse"}}},
}
_ERR_409 = {
    "description": "Conflict",
    "content": {"application/json": {"schema": {"$ref": "#/components/schemas/ErrorResponse"}}},
}
_ERR_422 = {
    "description": "Validation Error",
    "content": {"application/json": {"schema": {"$ref": "#/components/schemas/ErrorResponse"}}},
}


def _connector_destination_schema() -> dict:
    return {
        "type": "object",
        "additionalProperties": False,
        "description": "Supported configured destination policy on this replica for connector MCP and OAuth HTTP only. This is not a connection health check, fleet rollout acknowledgement, worker network policy or global Vault-client policy. Absence means no supported policy metadata was reported.",
        "required": ["name", "revision", "proxy_mode", "scope"],
        "properties": {
            "name": {"type": "string", "minLength": 1, "maxLength": 128},
            "revision": {"type": "string", "minLength": 1, "maxLength": 128},
            "proxy_mode": {"type": "string", "const": "direct"},
            "scope": {"type": "string", "const": "mcp_oauth_http"},
        },
    }


def _positive_int64_pattern() -> str:
    """Exact decimal range without leading zeros or lookaround extensions."""
    maximum = "9223372036854775807"
    alternatives = [r"[1-9][0-9]{0,17}"]
    for index, character in enumerate(maximum):
        minimum, upper = (1 if index == 0 else 0), int(character) - 1
        if upper < minimum:
            continue
        digit = str(minimum) if minimum == upper else f"[{minimum}-{upper}]"
        remaining = len(maximum) - index - 1
        suffix = f"[0-9]{{{remaining}}}" if remaining else ""
        alternatives.append(maximum[:index] + digit + suffix)
    alternatives.append(maximum)
    return "^(?:" + "|".join(alternatives) + ")$"


def _overlay_authority_schemas() -> dict:
    def obj(properties):
        return {"type": "object", "additionalProperties": False,
                "properties": properties, "required": list(properties)}

    identifier = {"type": "string", "format": "uuid",
                  "pattern": "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$",
                  "not": {"const": "00000000-0000-0000-0000-000000000000"}}
    return {
        "OverlayAuthorityHead": obj({
            "lineage_id": identifier,
            "generation": {"type": "string", "minLength": 1, "maxLength": 19,
                           "pattern": _positive_int64_pattern(),
                           "description": "Exact positive decimal SQL publication generation, at most 9223372036854775807. This is the binding observed by this HTTP process, not a fleet or current-SQL observation."},
            "publication_id": identifier,
            "content_digest": {"type": "string", "pattern": "^policy-content-v1-[0-9a-f]{64}$"},
            "rows_fingerprint": {"type": "string", "pattern": "^g:(0|[0-9a-f]{64})\\|m:(0|[0-9a-f]{64})$"},
            "committed_at": {"type": "string", "format": "date-time"},
        }),
        "OverlayAuthority": {
            **obj({"mode": {"type": "string", "enum": ["content_only", "sql_publication"]},
                   "head": {"anyOf": [_ref("OverlayAuthorityHead"), {"type": "null"}]}}),
            "description": "Active local engine binding. Content-only policy has no durable publication binding. SQL publication mode identifies the exact checked rows applied in this HTTP process. Neither mode attests fleet convergence or grants execution authority.",
            "oneOf": [
                {"properties": {"mode": {"const": "content_only"}, "head": {"type": "null"}}},
                {"properties": {"mode": {"const": "sql_publication"}, "head": _ref("OverlayAuthorityHead")}},
            ],
        },
    }


def _security_posture_schemas() -> dict:
    def obj(properties, optional=()):
        return {"type": "object", "additionalProperties": False, "properties": properties,
                "required": [name for name in properties if name not in optional]}

    text = {"type": "string"}
    flag = {"type": "boolean"}
    stamp = {"type": "string", "format": "date-time"}
    revision = {"type": "string", "pattern": "^policy-v1-[0-9a-f]{64}$"}
    return {
        "SecurityPosture": obj({
            "schema_version": {"type": "integer", "const": 1},
            "scope": {"type": "string", "const": "http_process"},
            "instance_id": {"type": "string", "format": "uuid"},
            "instance_started_at": stamp, "sampled_at": stamp,
            "caller": _ref("SecurityPostureCaller"), "backend": _ref("SecurityPostureBackend"),
            "policy": _ref("SecurityPosturePolicy"), "overlays": _ref("SecurityPostureOverlays"),
            "audit": _ref("SecurityPostureAudit"), "action_evidence": _ref("SecurityPostureEvidence"),
            "workers": _ref("SecurityPostureWorkers"), "qualification": _ref("SecurityPostureUnknown"),
        }),
        "SecurityPostureCaller": obj({
            "authenticated": flag, "strict_permissions": flag,
            "management_access": {"type": "string", "enum": ["explicit_admin", "legacy_unrestricted", "open"]},
            "can_manage_governance": flag,
        }),
        "SecurityPostureBackend": obj({
            "overlay_snapshots": flag, "decision_audit": flag, "protected_actions": flag, "action_deliveries": flag,
        }),
        "SecurityPosturePolicy": obj({
            "configured": flag,
            "state": {"type": "string", "enum": ["active", "disabled", "unknown"]},
            "reason_code": text, "source": {"type": "string", "const": "local_policy_engine"}, "revision": revision,
            "overlay_authority": _ref("OverlayAuthority"),
        }, ("revision", "overlay_authority")),
        "SecurityPostureOverlays": obj({
            "supported": flag,
            "state": {"type": "string", "enum": ["recent", "stale", "unavailable", "unknown", "disabled", "unsupported"]},
            "reason_code": text, "source": {"type": "string", "const": "http_process_policy_loader"},
            "freshness_window_seconds": {"type": "integer", "const": 60, "description": "Informational age threshold measured from the successful check start. It is not a revocation deadline or authorization setting."},
            "applied_fingerprint": text, "applied_policy_revision": revision,
            "last_attempt_started_at": stamp, "last_attempt_completed_at": stamp,
            "last_attempt_outcome": {"type": "string", "enum": ["never_observed", "checking", "applied", "unchanged", "failed", "manual_applied", "disabled", "unsupported"]},
            "last_successful_check_started_at": stamp, "last_successful_check_at": stamp,
            "last_applied_at": stamp,
        }, ("applied_fingerprint", "applied_policy_revision", "last_attempt_started_at", "last_attempt_completed_at",
            "last_successful_check_started_at", "last_successful_check_at", "last_applied_at")),
        "SecurityPostureAudit": obj({
            "required": flag, "auditor_attached": flag,
            "enforcement": {"type": "string", "enum": ["required", "best_effort", "disabled"]},
            "last_write": _ref("SecurityPostureAuditWrite"),
        }),
        "SecurityPostureAuditWrite": obj({
            "result": {"type": "string", "enum": ["not_observed", "succeeded", "failed", "unknown"]},
            "started_at": stamp, "observed_at": stamp, "last_success_at": stamp, "last_failure_at": stamp,
            "policy_revision": revision, "clock_anomaly": flag,
        }, ("started_at", "observed_at", "last_success_at", "last_failure_at", "policy_revision")),
        "SecurityPostureEvidence": obj({
            "configured": flag, "store_supported": flag,
            "state": {"type": "string", "enum": ["disabled", "configured", "unavailable"]}, "reason_code": text,
        }),
        "SecurityPostureWorkers": obj({
            "state": {"type": "string", "const": "unknown"}, "reason_code": {"type": "string", "const": "no_worker_observation_feed"},
            "required_assignment_identity_version": {"type": "integer", "const": 1, "description": "Required bridge contract, not an observation of a connected worker."},
        }),
        "SecurityPostureUnknown": obj({
            "state": {"type": "string", "const": "unknown"}, "reason_code": {"type": "string", "const": "no_live_qualification_feed"},
        }),
    }


def _policy_preview_schemas() -> dict:
    def obj(properties, optional=()):
        return {"type": "object", "additionalProperties": False, "properties": properties,
                "required": [name for name in properties if name not in optional]}

    text = {"type": "string", "maxLength": 256}
    identity = {"type": "string", "minLength": 1, "maxLength": 256, "description": "Exact identity bytes are retained; this is not whitespace normalization."}
    stamp = {"type": "string", "format": "date-time"}
    source_id = {"type": "string", "pattern": "^preview-source-v1-[0-9a-f]{64}$"}
    policy_id = {"type": "string", "pattern": "^policy-v1-[0-9a-f]{64}$"}
    overlay_id = {"type": "string", "pattern": "^preview-overlays-v1-[0-9a-f]{64}$"}
    tools = {"type": "array", "items": identity, "maxItems": 128, "uniqueItems": True}
    rows = lambda name: {"type": "array", "items": _ref(name), "maxItems": 256}
    ids = {"type": "array", "items": identity, "maxItems": 256}
    effects = {"type": "string", "enum": ["allow", "deny", "pending"]}
    return {
        "PolicyPreviewGrant": obj({"id": identity, "tenant_id": identity, "agent_id": identity,
                                   "connector": identity, "tools": _ref("PolicyPreviewToolFilter")}, ("tools",)),
        "PolicyPreviewToolFilter": obj({"allow": tools, "deny": tools}, ("allow", "deny")),
        "PolicyPreviewHITL": obj({"id": identity, "tenant_id": identity, "agent_id": text,
                                  "connector": identity, "tools": tools}, ("agent_id", "tools")),
        "PolicyPreviewOverlaySet": obj({"grants": rows("PolicyPreviewGrant"), "mandatory_hitl": rows("PolicyPreviewHITL")}),
        "PolicyPreviewSource": obj({
            "schema_version": {"type": "integer", "const": 1},
            "source": {"type": "string", "const": "active_http_process_policy"},
            "instance_id": {"type": "string", "format": "uuid"}, "sampled_at": stamp,
            "preview_only": {"type": "boolean", "const": True}, "authorizes_execution": {"type": "boolean", "const": False},
            "source_digest": source_id, "policy_revision": policy_id, "overlay_digest": overlay_id,
            "overlays": _ref("PolicyPreviewOverlaySet"), "remote_policy": {"type": "boolean"}, "remote_policy_revision": text,
            "overlay_authority": _ref("OverlayAuthority"),
        }, ("overlay_authority",)),
        "PolicyPreviewRequest": obj({
            "schema_version": {"type": "integer", "const": 1},
            "expected_source_digest": source_id, "expected_policy_revision": policy_id,
            "candidate": _ref("PolicyPreviewOverlaySet"),
            "cases": {"type": "array", "minItems": 1, "maxItems": 256, "items": _ref("PolicyPreviewCase")},
        }),
        "PolicyPreviewCase": obj({"id": identity, "input": _ref("PolicyPreviewInput"),
                                  "baseline_remote": _ref("PolicyPreviewRemoteFixture"), "candidate_remote": _ref("PolicyPreviewRemoteFixture")},
                                 ("baseline_remote", "candidate_remote")),
        "PolicyPreviewInput": obj({
            "stage": {"type": "string", "enum": ["run.create", "connector.session", "tool.call"]},
            "tenant_id": identity, "principal": identity, "agent_id": identity, "connector": identity, "tool": identity,
            "args": {"type": "object", "description": "Tool-call JSON object, at most 64 KiB and depth 32. Duplicate keys reject. Send exact JSON numbers without browser reserialization."},
        }, ("connector", "tool", "args")),
        "PolicyPreviewRemoteFixture": obj({"contract_revision": text, "effect": effects, "reason_code": text, "rule_id": text},
                                          ("reason_code", "rule_id")),
        "PolicyPreviewResponse": obj({
            "schema_version": {"type": "integer", "const": 1},
            "source": {"type": "string", "const": "active_http_process_policy"},
            "instance_id": {"type": "string", "format": "uuid"}, "sampled_at": stamp, "preview": _ref("PolicyPreviewReport"),
        }),
        "PolicyPreviewReport": obj({
            "schema_version": {"type": "integer", "const": 1},
            "preview_only": {"type": "boolean", "const": True}, "applied": {"type": "boolean", "const": False},
            "authorizes_execution": {"type": "boolean", "const": False},
            "evaluation_scope": {"type": "string", "const": "active_policy_evaluator"},
            "omitted_live_gates": {"type": "array", "const": ["admission", "audit_persistence", "credentials", "tool_execution", "fleet_rollout"], "items": {"type": "string"}},
            "source_digest": source_id, "baseline_policy_revision": policy_id, "candidate_policy_revision": policy_id,
            "baseline_overlay_authority": _ref("OverlayAuthority"),
            "candidate_revision_scope": {"type": "string", "const": "hypothetical_from_baseline",
                                         "description": "The candidate revision is evaluated with the captured baseline descriptor. It predicts no future committed publication ID or generation."},
            "baseline_overlay_digest": overlay_id, "candidate_overlay_digest": overlay_id,
            "diff": _ref("PolicyPreviewDiff"), "cases": rows("PolicyPreviewCaseResult"),
        }, ("baseline_overlay_authority",)),
        "PolicyPreviewDiff": obj({"grants": _ref("PolicyPreviewRowDiff"), "mandatory_hitl": _ref("PolicyPreviewRowDiff")}),
        "PolicyPreviewRowDiff": obj({"added": ids, "removed": ids, "changed": ids}),
        "PolicyPreviewCaseResult": obj({"id": identity, "baseline": _ref("PolicyPreviewOutcome"), "candidate": _ref("PolicyPreviewOutcome")}),
        "PolicyPreviewOutcome": {
            **obj({"status": {"type": "string", "enum": ["determinate", "indeterminate"]},
                   "effect": effects, "reason_code": text, "rule_id": text, "remote_fixture": {"type": "boolean"}},
                  ("effect", "reason_code", "rule_id")),
            "oneOf": [{"properties": {"status": {"const": "determinate"}}, "required": ["effect"]},
                      {"properties": {"status": {"const": "indeterminate"}}, "not": {"required": ["effect"]}}],
        },
        "PolicyPreviewError": obj({"code": text, "message": {"type": "string"}}),
    }



def _policy_publication_schemas() -> dict:
    def obj(properties, optional=()):
        return {"type": "object", "additionalProperties": False, "properties": properties,
                "required": [name for name in properties if name not in optional]}
    def nullable(schema):
        return {"anyOf": [schema, {"type": "null"}]}

    identifier = {"type": "string", "format": "uuid",
                  "pattern": "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$",
                  "not": {"const": "00000000-0000-0000-0000-000000000000"}}
    identity = {"type": "string", "minLength": 1, "maxLength": 255,
                "description": "Exact identity bytes; publication does not trim or repair legacy values."}
    text = {"type": "string", "maxLength": 255}
    tool = {"type": "string", "minLength": 1, "maxLength": 256}
    tools = {"type": "array", "items": tool, "maxItems": 128, "uniqueItems": True}
    revision = {"type": "string", "pattern": "^policy-v1-[0-9a-f]{64}$"}
    stamp = {"type": "string", "format": "date-time"}
    flags = {"schema_version": {"type": "integer", "const": 1},
             "source": {"type": "string", "const": "conditional_sql_policy_publication"},
             "instance_id": {"type": "string", "format": "uuid"}, "sampled_at": stamp,
             "authorizes_execution": {"type": "boolean", "const": False}}
    return {
        "PolicyPublicationGrant": obj({"id": identity, "tenant_id": identity, "agent_id": identity,
                                       "connector": identity, "tools": _ref("PolicyPreviewToolFilter")}, ("tools",)),
        "PolicyPublicationHITL": obj({"id": identity, "tenant_id": identity, "agent_id": text,
                                      "connector": identity, "tools": tools}, ("agent_id", "tools")),
        "PolicyPublicationOverlaySet": {**obj({
            "grants": {"type": "array", "items": _ref("PolicyPublicationGrant"), "maxItems": 256},
            "mandatory_hitl": {"type": "array", "items": _ref("PolicyPublicationHITL"), "maxItems": 256}}),
            "description": "Full canonical SQL pair. Sort rows by exact UTF-8 tenant_id then id, omit empty grant tool filters and retain exact identity/tool bytes. Noncanonical input rejects instead of being silently rewritten; re-evaluate after explicit normalization."},
        "PolicyPublicationExpected": obj({
            "head": nullable(_ref("OverlayAuthorityHead")),
            "rows_fingerprint": {"type": "string", "pattern": "^g:(0|[0-9a-f]{64})\\|m:(0|[0-9a-f]{64})$"}}),
        "PolicyPublicationSource": obj({**flags, "expected": _ref("PolicyPublicationExpected"),
            "preview_source": _ref("PolicyPreviewSource"), "candidate": _ref("PolicyPublicationOverlaySet"),
            "restore_from_publication_id": nullable(identifier)}),
        "PolicyPublicationRequest": obj({
            "schema_version": {"type": "integer", "const": 1}, "operation_id": identifier,
            "reason": {"type": "string", "minLength": 1, "maxLength": 1024},
            "expected": _ref("PolicyPublicationExpected"),
            "preview": {"allOf": [_ref("PolicyPreviewRequest"), {"type": "object", "properties": {"candidate": _ref("PolicyPublicationOverlaySet")}}],
                        "description": "Exact submitted detached preview request, including candidate and declared cases. The server re-evaluates it without live providers before a fresh CAS. One MiB limit covers the entire outer request."},
            "restore_from_publication_id": nullable(identifier)}),
        "PolicyPublicationReceipt": obj({"head": _ref("OverlayAuthorityHead"), "operation_id": identifier,
            "replayed": {"type": "boolean"}, "restore_from_publication_id": nullable(identifier)}),
        "PolicyPublicationApplication": obj({
            "state": {"type": "string", "enum": ["receipt_applied", "newer_applied", "pending", "unavailable"],
                      "description": "One process's current sampled application relative to the original receipt. A successful reload may observe a newer head; no fleet acknowledgement is implied."},
            "policy_revision": nullable(revision), "overlay_authority": nullable(_ref("OverlayAuthority"))}),
        "PolicyPublicationResponse": obj({**flags, "receipt": _ref("PolicyPublicationReceipt"),
                                           "local_application": _ref("PolicyPublicationApplication")}),
        "PolicyPublicationError": obj({"code": {"type": "string", "enum": [
            "publication_admin_required", "publication_content_type", "publication_too_large", "publication_invalid",
            "publication_restore_unavailable", "publication_source_changed", "publication_source_unavailable", "publication_conflict",
            "publication_drift", "publication_restore_changed", "publication_operation_conflict", "publication_unsupported",
            "publication_unavailable", "publication_commit_unknown"]}, "message": {"type": "string"}}),
    }

def _policy_history_schemas() -> dict:
    def obj(properties, optional=()):
        return {"type": "object", "additionalProperties": False, "properties": properties, "required": [name for name in properties if name not in optional]}
    def nullable(schema):
        return {"anyOf": [schema, {"type": "null"}]}
    text = {"type": "string"}
    identifier = {"type": "string", "format": "uuid"}
    generation = {"type": "string", "pattern": "^(0|[1-9][0-9]{0,18})$", "description": "Exact decimal storage generation, at most 9223372036854775807. Not active runtime authority."}
    stamp = {"type": "string", "format": "date-time"}
    flags = {"schema_version": {"type": "integer", "const": 1}, "source": {"type": "string", "const": "durable_sql_overlay_history"}, "sampled_at": stamp,
             "runtime_authority_bound": {"type": "boolean", "const": False}, "authorizes_execution": {"type": "boolean", "const": False}}
    grant = {"id": text, "tenant_id": text, "agent_id": text, "connector": text, "tools": _ref("PolicyHistoryToolFilter")}
    hitl = {"id": text, "tenant_id": text, "agent_id": text, "connector": text, "tools": {"type": "array", "items": text}}
    return {
        "PolicyHistoryHead": obj({"lineage_id": identifier, "generation": generation, "publication_id": identifier,
            "content_digest": {"type": "string", "pattern": "^policy-content-v1-[0-9a-f]{64}$"},
            "rows_fingerprint": {"type": "string", "pattern": "^g:(0|[0-9a-f]{64})\\|m:(0|[0-9a-f]{64})$"}, "committed_at": stamp}),
        "PolicyHistoryActor": obj({"identity": nullable(text), "provenance": {"type": "string", "enum": ["unknown", "authenticated", "internal"]}, "auth_mode": nullable(text)}),
        "PolicyHistoryEntry": obj({"head": _ref("PolicyHistoryHead"), "parent_publication_id": nullable(identifier),
            "kind": {"type": "string", "enum": ["bootstrap", "grant_upsert", "grant_delete", "hitl_upsert", "hitl_delete", "replace", "reconcile"]},
            "actor": _ref("PolicyHistoryActor"), "reason": nullable(text), "operation_id": nullable(identifier),
            "snapshot_state": {"type": "string", "enum": ["available", "metadata_only"]}, "snapshot_reason": nullable(text),
            "restore_from_publication_id": identifier}, ("restore_from_publication_id",)),
        "PolicyHistoryPage": obj({"upper_generation": nullable(generation), "entries": {"type": "array", "maxItems": 100, "items": _ref("PolicyHistoryEntry")},
            "next_cursor": nullable({"type": "string", "maxLength": 2048})}),
        "PolicyHistoryResponse": obj({**flags, "state": {"type": "string", "enum": ["uninitialized", "recorded", "drift"]}, "head": nullable(_ref("PolicyHistoryHead")), "page": _ref("PolicyHistoryPage")}),
        "PolicyHistoryPair": obj({"grants": {"type": "array", "items": _ref("PolicyHistoryGrant")}, "mandatory_hitl": {"type": "array", "items": _ref("PolicyHistoryHITL")}}),
        "PolicyHistoryGrant": {**obj(grant), "required": ["id", "tenant_id", "agent_id", "connector"]},
        "PolicyHistoryHITL": {**obj(hitl), "required": ["id", "tenant_id", "connector"]},
        "PolicyHistoryToolFilter": {**obj({"allow": {"type": "array", "items": text}, "deny": {"type": "array", "items": text}}), "required": []},
        "PolicyHistoryDetailResponse": obj({**flags, "entry": _ref("PolicyHistoryEntry"), "before": nullable(_ref("PolicyHistoryPair")), "after": nullable(_ref("PolicyHistoryPair"))}),
        "PolicyHistoryError": obj({"code": text, "message": text}),
    }


def _path_param(name: str, desc: str, fmt: str = "uuid") -> dict:
    schema: dict = {"type": "string", "title": name.replace("_", " ").title()}
    if fmt:
        schema["format"] = fmt
    return {
        "description": desc,
        "required": True,
        "schema": schema,
        "name": name,
        "in": "path",
    }


def _json_response(status: str, desc: str, schema: dict) -> dict:
    return {status: {"description": desc, "content": {"application/json": {"schema": schema}}}}


def _ref(name: str) -> dict:
    return {"$ref": f"#/components/schemas/{name}"}


def _array_of(ref: dict) -> dict:
    return {"type": "array", "items": ref}


_THREAD_ID_PARAM = _path_param("thread_id", "The ID of the thread.")
_RUN_ID_PARAM = _path_param("run_id", "The ID of the run.")
_AGENT_ID_PARAM = _path_param("agent_id", "The ID of the agent.", fmt="")
_NAME_PARAM = _path_param("name", "The registry entry name.", fmt="")
_VERSION_PARAM = _path_param("version", "The version number.", fmt="")

# ---------------------------------------------------------------------------
# New component schemas to add
# ---------------------------------------------------------------------------


def _run_manifest_schemas() -> dict:
    return {
        "RunManifestPrincipal": {
            "type": "object",
            "additionalProperties": False,
            "description": "Frozen run principal. A nonempty identity alone is not proof that a primary authentication provider verified it.",
            "properties": {
                "identity": {"type": "string"},
                "verified_identity": {
                    "type": "boolean",
                    "description": "True only when the server captured an explicit authenticated primary identity. Omitted or false is not sufficient for requester-exclusion authority.",
                },
                "permissions": {"type": "array", "items": {"type": "string"}},
            },
        },
        "RunManifest": {
            "type": "object",
            "additionalProperties": False,
            "description": "Server-created dispatch authorization snapshot. This is not runtime attestation or a client-supplied authority override.",
            "required": ["schema_version", "captured_at", "tenant_id", "agent_id", "runner_kind", "policy_fail_closed"],
            "properties": {
                "schema_version": {"type": "integer"},
                "captured_at": {"type": "string", "format": "date-time"},
                "tenant_id": {"type": "string"},
                "agent_id": {"type": "string"},
                "requested_alias": {"type": "string"},
                "agent_version": {"type": "integer"},
                "runner_kind": {"type": "string"},
                "crash_recovery": {
                    "type": "string", "enum": ["reclaim", "reconcile"],
                    "description": "Trusted recovery mode frozen at admission. New admissions normalize omission to reclaim; a missing field on a legacy manifest retains reclaim. Reconcile first recovers matching delivered terminal proof, otherwise refuses another uncertain executable dispatch. Neither mode proves external-effect idempotency.",
                },
                "connector_needs": {"type": "array", "items": {"type": "string"}},
                "allowed_tools": {"type": "array", "items": {"type": "string"}},
                "policy_fail_closed": {"type": "boolean"},
                "principal": _ref("RunManifestPrincipal"),
                "parent_run_id": {"type": "string"},
                "depth": {"type": "integer"},
            },
        },
        "RunCrashRecoveryDisposition": {
            "type": "object", "additionalProperties": False,
            "description": "Server-owned recovery disposition committed atomically with an error terminal. Unknown does not establish whether an external effect occurred. Known stored usage is retained; unfinished business values are not promoted. This is not a client authority override or a resume handle.",
            "required": ["schema_version", "mode", "disposition", "outcome", "attempt_generation", "observed_at", "reason"],
            "properties": {
                "schema_version": {"type": "integer", "const": 1},
                "mode": {"type": "string", "const": "reconcile"},
                "disposition": {"type": "string", "const": "reconciliation_required"},
                "outcome": {"type": "string", "const": "unknown"},
                "attempt_generation": {
                    "type": "string", "minLength": 1, "maxLength": 19,
                    "pattern": "^(?:0|" + _positive_int64_pattern()[4:-2] + ")$",
                    "description": "Exact recorded dispatch generation, zero through MaxInt64, without JSON-number rounding or leading zeros.",
                },
                "observed_at": {"type": "string", "format": "date-time"},
                "reason": {"type": "string", "const": "prior_dispatch_may_have_executed"},
            },
        },
    }


def _run_metadata_schema() -> dict:
    return {
        "type": "object",
        "properties": {"run_manifest": _ref("RunManifest"), "_runkite_crash_recovery": _ref("RunCrashRecoveryDisposition")},
        "additionalProperties": True,
        "description": "Run metadata, including the server's frozen dispatch manifest when available. Other metadata keys remain application-defined.",
    }


def _new_schemas() -> dict:
    return {
        **_run_manifest_schemas(),
        "AgentVersion": {
            "type": "object",
            "required": ["agent_id", "version", "name", "capabilities", "created_at"],
            "properties": {
                "agent_id": {"type": "string"},
                "version": {"type": "integer"},
                "name": {"type": "string"},
                "description": {"type": "string"},
                "metadata": {"type": "object"},
                "capabilities": {"type": "object"},
                "created_at": {"type": "string", "format": "date-time"},
            },
            "title": "AgentVersion",
            "description": "One immutable snapshot of an agent definition at a specific version.",
        },
        "Assistant": {
            "type": "object",
            "required": ["assistant_id", "graph_id", "config", "metadata", "name", "version"],
            "properties": {
                "assistant_id": {"type": "string", "description": "Same as agent_id."},
                "graph_id": {"type": "string"},
                "config": {"type": "object"},
                "metadata": {"type": "object"},
                "name": {"type": "string"},
                "description": {"type": "string"},
                "version": {"type": "integer"},
                "created_at": {"type": "string", "format": "date-time"},
                "updated_at": {"type": "string", "format": "date-time"},
            },
            "title": "Assistant",
            "description": "LangGraph SDK compatibility view of an agent.",
        },
        "GraphSchema": {
            "type": "object",
            "required": ["graph_id", "input_schema", "output_schema"],
            "properties": {
                "graph_id": {"type": "string"},
                "input_schema": {"type": "object"},
                "output_schema": {"type": "object"},
                "state_schema": {"type": "object"},
                "config_schema": {"type": "object"},
            },
            "title": "GraphSchema",
            "description": "LangGraph SDK graph schema view.",
        },
        "RegistryEntry": {
            "type": "object",
            "required": ["name", "source_type", "source_ref", "version", "created_at", "updated_at"],
            "properties": {
                "name": {"type": "string"},
                "display_name": {"type": "string"},
                "description": {"type": "string"},
                "author": {"type": "string"},
                "tags": {"type": "array", "items": {"type": "string"}},
                "source_type": {"type": "string", "enum": ["git", "url", "inline"]},
                "source_ref": {"type": "string"},
                "metadata": {"type": "object"},
                "version": {"type": "integer"},
                "created_at": {"type": "string", "format": "date-time"},
                "updated_at": {"type": "string", "format": "date-time"},
            },
            "title": "RegistryEntry",
        },
        "RegistryEntryVersion": {
            "type": "object",
            "required": ["name", "version", "source_type", "source_ref", "created_at"],
            "properties": {
                "name": {"type": "string"},
                "version": {"type": "integer"},
                "display_name": {"type": "string"},
                "description": {"type": "string"},
                "author": {"type": "string"},
                "tags": {"type": "array", "items": {"type": "string"}},
                "source_type": {"type": "string"},
                "source_ref": {"type": "string"},
                "metadata": {"type": "object"},
                "created_at": {"type": "string", "format": "date-time"},
            },
            "title": "RegistryEntryVersion",
        },
        "RegistrySearchRequest": {
            "type": "object",
            "properties": {
                "name": {"type": "string", "description": "Substring match, case-insensitive."},
                "tags": {"type": "array", "items": {"type": "string"}, "description": "Entry must have ALL listed tags."},
                "author": {"type": "string", "description": "Exact match."},
                "limit": {"type": "integer", "default": 10, "minimum": 1},
                "offset": {"type": "integer", "default": 0, "minimum": 0},
            },
            "title": "RegistrySearchRequest",
        },
        "ThreadUpdateStateResponse": {
            "type": "object",
            "required": ["checkpoint"],
            "properties": {
                "checkpoint": {"$ref": "#/components/schemas/ThreadCheckpoint"},
            },
            "title": "ThreadUpdateStateResponse",
        },
        "ThreadHistoryRequest": {
            "type": "object",
            "properties": {
                "limit": {"type": "integer", "default": 10},
                "before": {"type": "object", "description": "Checkpoint to paginate before."},
            },
            "title": "ThreadHistoryRequest",
        },
        "VectorUpsertRequest": {
            "type": "object",
            "required": ["namespace", "id", "embedding"],
            "properties": {
                "namespace": {"type": "string"},
                "id": {"type": "string"},
                "content": {"type": "string"},
                "embedding": {"type": "array", "items": {"type": "number"}},
                "metadata": {"type": "object"},
            },
            "title": "VectorUpsertRequest",
        },
        "VectorDeleteRequest": {
            "type": "object",
            "required": ["namespace", "id"],
            "properties": {
                "namespace": {"type": "string"},
                "id": {"type": "string"},
            },
            "title": "VectorDeleteRequest",
        },
        "VectorSearchRequest": {
            "type": "object",
            "required": ["namespace", "embedding"],
            "properties": {
                "namespace": {"type": "string"},
                "embedding": {"type": "array", "items": {"type": "number"}},
                "top_k": {"type": "integer", "default": 10},
                "filter": {"type": "object"},
            },
            "title": "VectorSearchRequest",
        },
        "VectorSearchResponse": {
            "type": "object",
            "required": ["results"],
            "properties": {
                "results": {
                    "type": "array",
                    "items": {
                        "type": "object",
                        "properties": {
                            "item": {
                                "type": "object",
                                "properties": {
                                    "namespace": {"type": "string"},
                                    "id": {"type": "string"},
                                    "content": {"type": "string"},
                                    "metadata": {"type": "object"},
                                    "created_at": {"type": "string", "format": "date-time"},
                                    "updated_at": {"type": "string", "format": "date-time"},
                                },
                            },
                            "score": {"type": "number"},
                        },
                    },
                },
            },
            "title": "VectorSearchResponse",
        },
        "RunCostSummary": {
            "type": "object",
            "required": ["root_run_id", "run_count", "usage", "runs"],
            "properties": {
                "root_run_id": {"type": "string"},
                "run_count": {"type": "integer"},
                "usage": {"$ref": "#/components/schemas/RunUsage"},
                "runs": {"type": "array", "items": {"$ref": "#/components/schemas/RunCostDetail"}},
            },
            "title": "RunCostSummary",
        },
        "RunUsage": {
            "type": "object",
            "properties": {
                "prompt_tokens": {"type": "integer"},
                "completion_tokens": {"type": "integer"},
                "total_tokens": {"type": "integer"},
                "cost_usd": {"type": "number"},
            },
            "title": "RunUsage",
        },
        "RunCostDetail": {
            "type": "object",
            "required": ["run_id", "agent_id", "depth", "usage"],
            "properties": {
                "run_id": {"type": "string"},
                "agent_id": {"type": "string"},
                "depth": {"type": "integer"},
                "usage": {"$ref": "#/components/schemas/RunUsage"},
            },
            "title": "RunCostDetail",
        },
        "GovernanceDecideRequest": {
            "type": "object",
            "required": ["agent_id", "connector", "tool"],
            "properties": {
                "agent_id": {
                    "type": "string",
                    "maxLength": 256,
                    "description": "Caller-supplied, at most 256 UTF-8 bytes. Not looked up in the agents table. Matched against grants as a string.",
                },
                "connector": {
                    "type": "string",
                    "maxLength": 256,
                    "description": "Grant key, at most 256 UTF-8 bytes. May be a logical name with no MCP server behind it.",
                },
                "tool": {"type": "string", "maxLength": 256, "description": "Tool name, at most 256 UTF-8 bytes."},
                "args": {"description": "Tool arguments retain exact JSON numbers and submitted JSON type. Duplicate members and invalid Unicode are rejected. Omitted or null is treated as {}."},
                "run_id": {
                    "type": "string",
                    "maxLength": 256,
                    "description": "Opaque id of at most 256 UTF-8 bytes, stored on the audit row and used to dedupe a pending action. Does not create a thread or a run. Required when the decision is pending. May be empty for allow or deny.",
                },
                "tenant_id": {
                    "type": "string",
                    "description": "Not used to select the tenant. If present and different from the authenticated key's tenant, the call is 403.",
                },
            },
            "title": "GovernanceDecideRequest",
        },
        "GovernanceDecideResponse": {
            "type": "object",
            "required": ["effect"],
            "properties": {
                "effect": {"type": "string", "enum": ["allow", "deny", "pending"]},
                "reason": {"type": "string"},
                "reason_code": {"type": "string"},
                "action_id": {
                    "type": "string",
                    "description": "Set when effect is pending. Poll GET /governance/actions/{action_id}.",
                },
            },
            "title": "GovernanceDecideResponse",
        },
        "GovernanceActionResponse": {
            "type": "object",
            "required": ["action_id", "status"],
            "properties": {
                "action_id": {"type": "string"},
                "status": {
                    "type": "string",
                    "enum": ["pending", "approved", "rejected", "consumed"],
                    "description": "Operator deny is rejected. consumed means a runner already used the one-shot approval.",
                },
                "reason": {"type": "string"},
                "reason_code": {
                    "type": "string",
                    "description": "pending_expired when a pending row passes its 24h ceiling; approval_requirements_changed when its immutable separation/quorum plan is obsolete.",
                },
            },
            "title": "GovernanceActionResponse",
        },
    }


# ---------------------------------------------------------------------------
# PUBLIC spec builder
# ---------------------------------------------------------------------------


def _build_public_spec() -> dict:
    base_path = SPEC_DIR / "openapi.json"
    spec = json.loads(base_path.read_text())

    # -- info --
    spec["info"]["description"] = (
        "Agent Protocol v0.1.6 plus Runkite platform extensions. "
        "Path parameter names in this document use snake_case (e.g. {agent_id}); "
        "Go net/http mux uses camelCase (e.g. {agentID}). Wire paths are identical."
    )

    # -- tags --
    existing_tag_names = {t["name"] for t in spec.get("tags", [])}
    for tag in [
        {"name": "Assistants", "description": "LangGraph SDK compatibility endpoints (/assistants/*)."},
        {"name": "Registry", "description": "Agent marketplace / registry: publish, discover, version agent definitions."},
        {"name": "Vectors", "description": "Semantic vector store for embeddings-based retrieval."},
        {"name": "Health", "description": "Liveness, readiness, and legacy health probes."},
        {"name": "Cost", "description": "A2A delegation cost attribution."},
        {"name": "Platform", "description": "Infrastructure: MCP server, custom routes, metrics, pprof, admin UI."},
        {"name": "Governance", "description": "Embedded allow/deny for an in-process tool call. Does not create a run."},
    ]:
        if tag["name"] not in existing_tag_names:
            spec["tags"].append(tag)

    # -- securitySchemes --
    # Matches internal/auth/apikey.go: Authorization Bearer OR X-API-Key.
    # JWT auth uses Authorization Bearer as well.
    spec.setdefault("components", {})
    spec["components"]["securitySchemes"] = {
        "BearerAuth": {
            "type": "http",
            "scheme": "bearer",
            "description": (
                "JWT (auth.type=jwt) or opaque API key (auth.type=api_key) "
                "presented as Authorization: Bearer <token>."
            ),
        },
        "ApiKeyAuth": {
            "type": "apiKey",
            "in": "header",
            "name": "X-API-Key",
            "description": (
                "Opaque API key via X-API-Key header (auth.type=api_key). "
                "Accepted as an alternative to Authorization: Bearer."
            ),
        },
    }
    # Either scheme satisfies auth when configured; listed as alternatives.
    spec["security"] = [{"BearerAuth": []}, {"ApiKeyAuth": []}]

    # -- add new component schemas --
    for name, schema in _new_schemas().items():
        spec["components"]["schemas"][name] = schema

    # -- fix if_match_version on ThreadPatch --
    tp = spec["components"]["schemas"].get("ThreadPatch", {}).get("properties", {})
    if "if_match_version" not in tp:
        tp["if_match_version"] = {
            "type": "integer",
            "title": "If Match Version",
            "description": "Optimistic concurrency: update only if the thread's current version equals this value.",
        }

    # -- extend Run schema with A2A fields --
    run_extra_props = spec["components"]["schemas"].get("Run", {})
    # Run is allOf — find the second element's properties
    if "allOf" in run_extra_props:
        for part in run_extra_props["allOf"]:
            props = part.get("properties", {})
            if "run_id" in props:
                props["metadata"] = _run_metadata_schema()
                if "parent_run_id" not in props:
                    props["parent_run_id"] = {"type": "string", "format": "uuid", "description": "Parent run in an A2A delegation chain."}
                if "root_run_id" not in props:
                    props["root_run_id"] = {"type": "string", "format": "uuid", "description": "Root of the delegation tree."}
                if "depth" not in props:
                    props["depth"] = {"type": "integer", "description": "Delegation depth (0 for top-level runs)."}
                if "assistant_id" not in props:
                    props["assistant_id"] = {"type": "string", "description": "SDK compat: mirrors agent_id."}
                break

    # Keep request-only capabilities discoverable for generated clients.
    rc = spec["components"]["schemas"].get("RunCreate", {}).get("properties", {})
    if "run_id" not in rc:
        rc["run_id"] = {"type": "string", "description": "Client-supplied run ID for idempotent creation."}
    if "assistant_id" not in rc:
        rc["assistant_id"] = {"type": "string", "description": "SDK compat alias for agent_id."}
    rc.update(
        {
            "stream_mode": {
                "anyOf": [{"type": "string"}, {"type": "array", "items": {"type": "string"}}],
                "description": "Requested event modes. Unknown modes are forwarded to the runner.",
                "default": ["values", "updates"],
            },
            "checkpoint_ref": {
                "type": ["string", "null"],
                "description": "Opaque checkpoint ID for LangGraph time travel. Absent, null or blank resumes latest. Other runners reject a nonempty ID.",
            },
            "resume_command": {
                "type": ["object", "null"],
                "description": 'Resume an interrupted run, for example {"response": true}.',
            },
            "command": {
                "type": ["object", "null"],
                "properties": {"resume": {}},
                "description": "LangGraph SDK compatibility form. command.resume maps to resume_command.response when resume_command is absent.",
            },
        }
    )
    # The imported base had response-only required fields on RunStream.
    # It is a request schema and inherits the same modes as RunCreate.
    for part in spec["components"]["schemas"].get("RunStream", {}).get("allOf", []):
        if "properties" in part:
            part.pop("required", None)
            part["title"] = "RunStream"
            part["properties"]["stream_mode"] = copy.deepcopy(rc["stream_mode"])
    for part in run_extra_props.get("allOf", []):
        if "run_id" in part.get("properties", {}):
            part["properties"].update(
                {
                    "output": {"description": "Final JSON output reported by the runner."},
                    "error": {"type": "string", "description": "Run failure message, when present."},
                }
            )

    # -- correct cancel_run responses + honest rollback wording --
    # Implementation returns 200+Run when an updated run is available, else 204.
    cancel_op = spec["paths"].get("/runs/{run_id}/cancel", {}).get("post")
    if cancel_op is not None:
        cancel_op["description"] = (
            "Cancel a background run. `wait` controls whether the HTTP response waits for "
            "the post-cancel grace window; `action=interrupt` (default) cancels only; "
            "`action=rollback` also deletes the run record. Checkpoints are NOT deleted on "
            "rollback — they are keyed by thread_id with no per-run attribution, and in "
            "direct mode live in LangGraph's own tables outside this control plane's state store."
        )
        for param in cancel_op.get("parameters", []):
            if param.get("name") == "action":
                param["description"] = (
                    "interrupt: cancel only. rollback: cancel and delete the run record "
                    "(does not delete checkpoints — see operation description)."
                )
        cancel_op["responses"] = {
            **_json_response("200", "Cancelled; returns the updated run when available.", _ref("Run")),
            "204": {"description": "Cancelled; no run body to return (e.g. already terminal / deleted)."},
            "404": _ERR_404,
            "422": _ERR_422,
        }

    # -- fix WebSocket path --
    # Remove GET from /threads/{thread_id}/stream if present
    thread_stream = spec["paths"].get("/threads/{thread_id}/stream", {})
    ws_op = thread_stream.pop("get", None)

    # Add /threads/{thread_id}/websocket with the ws operation
    if ws_op:
        ws_op["operationId"] = "open_thread_websocket_stream"
        ws_op["description"] = (
            "Upgrade to a WebSocket connection for a thread. "
            "After the connection is upgraded, clients send streaming protocol commands in-band "
            "and receive command responses plus unsolicited events on the same connection."
        )
        spec["paths"]["/threads/{thread_id}/websocket"] = {"get": ws_op}

    # -- add missing PUBLIC paths --
    paths = spec["paths"]

    # Thread runs
    paths.setdefault("/threads/{thread_id}/runs", {})["post"] = {
        "tags": ["Runs"],
        "summary": "Create Thread Run",
        "operationId": "create_thread_run",
        "parameters": [_THREAD_ID_PARAM],
        "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("RunCreate")}}},
        "responses": {**_json_response("200", "Success", _ref("Run")), "404": _ERR_404, "409": _ERR_409, "422": _ERR_422},
    }
    paths.setdefault("/threads/{thread_id}/runs", {})["get"] = {
        "tags": ["Runs"],
        "summary": "List Thread Runs",
        "operationId": "list_thread_runs",
        "parameters": [_THREAD_ID_PARAM],
        "responses": {**_json_response("200", "Success", _array_of(_ref("Run"))), "404": _ERR_404},
    }
    paths["/threads/{thread_id}/runs/stream"] = {
        "post": {
            "tags": ["Runs"],
            "summary": "Create Thread Run, Stream Output",
            "operationId": "create_and_stream_thread_run",
            "parameters": [_THREAD_ID_PARAM],
            "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("RunStream")}}},
            "responses": {
                "200": {"description": "SSE event stream", "content": {"text/event-stream": {"schema": {"type": "string"}}}},
                "404": _ERR_404, "409": _ERR_409, "422": _ERR_422,
            },
        }
    }
    paths["/threads/{thread_id}/runs/wait"] = {
        "post": {
            "tags": ["Runs"],
            "summary": "Create Thread Run, Wait for Output",
            "operationId": "create_and_wait_thread_run",
            "parameters": [_THREAD_ID_PARAM],
            "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("RunCreate")}}},
            "responses": {**_json_response("200", "Success", _ref("RunWaitResponse")), "404": _ERR_404, "409": _ERR_409, "422": _ERR_422},
        }
    }
    paths["/threads/{thread_id}/runs/{run_id}"] = {
        "get": {
            "tags": ["Runs"],
            "summary": "Get Thread Run",
            "operationId": "get_thread_run",
            "parameters": [_THREAD_ID_PARAM, _RUN_ID_PARAM],
            "responses": {**_json_response("200", "Success", _ref("Run")), "404": _ERR_404},
        },
        "delete": {
            "tags": ["Runs"],
            "summary": "Delete Thread Run",
            "operationId": "delete_thread_run",
            "parameters": [_THREAD_ID_PARAM, _RUN_ID_PARAM],
            "responses": {"204": {"description": "Success"}, "404": _ERR_404},
        },
    }
    paths["/threads/{thread_id}/runs/{run_id}/stream"] = {
        "get": {
            "tags": ["Runs"],
            "summary": "Stream Thread Run Output",
            "operationId": "stream_thread_run",
            "parameters": [_THREAD_ID_PARAM, _RUN_ID_PARAM],
            "responses": {
                "200": {"description": "SSE event stream", "content": {"text/event-stream": {"schema": {"type": "string"}}}},
                "404": _ERR_404,
            },
        }
    }
    paths["/threads/{thread_id}/runs/{run_id}/wait"] = {
        "get": {
            "tags": ["Runs"],
            "summary": "Wait for Thread Run Output",
            "operationId": "wait_thread_run",
            "parameters": [_THREAD_ID_PARAM, _RUN_ID_PARAM],
            "responses": {**_json_response("200", "Success", _ref("RunWaitResponse")), "404": _ERR_404},
        }
    }
    paths["/threads/{thread_id}/runs/{run_id}/cancel"] = {
        "post": {
            "tags": ["Runs"],
            "summary": "Cancel Thread Run",
            "description": (
                "Cancel a run on a thread. Query params match POST /runs/{run_id}/cancel: "
                "`wait` controls whether the HTTP response waits for the post-cancel grace "
                "window; `action=interrupt` (default) cancels only; `action=rollback` also "
                "deletes the run record. Checkpoints are NOT deleted on rollback — they are "
                "keyed by thread_id with no per-run attribution, and in direct mode live in "
                "LangGraph's own tables outside this control plane's state store."
            ),
            "operationId": "cancel_thread_run",
            "parameters": [
                _THREAD_ID_PARAM, _RUN_ID_PARAM,
                {
                    "name": "wait",
                    "in": "query",
                    "required": False,
                    "schema": {"type": "boolean", "default": False},
                    "description": "If true, wait for the post-cancel grace window before responding.",
                },
                {
                    "name": "action",
                    "in": "query",
                    "required": False,
                    "schema": {"type": "string", "enum": ["interrupt", "rollback"], "default": "interrupt"},
                    "description": (
                        "interrupt: cancel only. rollback: cancel and delete the run record "
                        "(does not delete checkpoints — see operation description)."
                    ),
                },
            ],
            "responses": {
                **_json_response("200", "Cancelled; returns the updated run when available.", _ref("Run")),
                "204": {"description": "Cancelled; no run body to return (e.g. already terminal / deleted)."},
                "404": _ERR_404,
            },
        }
    }

    # Thread state/history
    paths["/threads/{thread_id}/state"] = {
        "get": {
            "tags": ["Threads"],
            "summary": "Get Thread State",
            "operationId": "get_thread_state",
            "parameters": [_THREAD_ID_PARAM],
            "responses": {**_json_response("200", "Success", _ref("ThreadState")), "404": _ERR_404},
        },
        "post": {
            "tags": ["Threads"],
            "summary": "Update Thread State",
            "operationId": "update_thread_state",
            "parameters": [_THREAD_ID_PARAM],
            "requestBody": {
                "required": True,
                "content": {"application/json": {"schema": {
                    "type": "object",
                    "properties": {
                        "values": {"type": "object"},
                        "as_node": {"type": "string"},
                        "checkpoint_id": {"type": "string"},
                    },
                }}},
            },
            "responses": {**_json_response("200", "Success", _ref("ThreadUpdateStateResponse")), "404": _ERR_404, "422": _ERR_422},
        },
    }

    # POST /threads/{thread_id}/history
    hist = paths.get("/threads/{thread_id}/history", {})
    hist["post"] = {
        "tags": ["Threads"],
        "summary": "Search Thread History",
        "description": "Search thread history with a request body (limit, before checkpoint).",
        "operationId": "search_thread_history",
        "parameters": [_THREAD_ID_PARAM],
        "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("ThreadHistoryRequest")}}},
        "responses": {**_json_response("200", "Success", _array_of(_ref("ThreadState"))), "404": _ERR_404, "422": _ERR_422},
    }
    paths["/threads/{thread_id}/history"] = hist

    # Agent versions
    paths["/agents/{agent_id}/versions"] = {
        "get": {
            "tags": ["Agents"],
            "summary": "List Agent Versions",
            "operationId": "list_agent_versions",
            "parameters": [_AGENT_ID_PARAM],
            "responses": {**_json_response("200", "Success", _array_of(_ref("AgentVersion"))), "404": _ERR_404},
        }
    }
    paths["/agents/{agent_id}/versions/{version}/rollback"] = {
        "post": {
            "tags": ["Agents"],
            "summary": "Rollback Agent to Version",
            "operationId": "rollback_agent_version",
            "parameters": [_AGENT_ID_PARAM, _VERSION_PARAM],
            "responses": {**_json_response("200", "Success", _ref("Agent")), "404": _ERR_404},
        }
    }

    # Assistants (LangGraph SDK aliases). Go mux param is {agentID} →
    # document as {agent_id} for coverage parity; value is the assistant/agent id.
    # Drop any stale {assistant_id} paths from earlier builds (duplicate operationIds).
    paths.pop("/assistants/{assistant_id}", None)
    paths.pop("/assistants/{assistant_id}/schemas", None)
    paths["/assistants/search"] = {
        "post": {
            "tags": ["Assistants"],
            "summary": "Search Assistants",
            "description": "LangGraph SDK compatibility alias for POST /agents/search. Returns Assistant views.",
            "operationId": "search_assistants",
            "requestBody": {"required": True, "content": {"application/json": {"schema": {
                "type": "object",
                "properties": {
                    "name": {"type": "string"},
                    "metadata": {"type": "object"},
                    "limit": {"type": "integer", "default": 10},
                    "offset": {"type": "integer", "default": 0},
                },
            }}}},
            "responses": {**_json_response("200", "Success", _array_of(_ref("Assistant")))},
        }
    }
    paths["/assistants/{agent_id}"] = {
        "get": {
            "tags": ["Assistants"],
            "summary": "Get Assistant",
            "description": "LangGraph SDK compatibility alias for GET /agents/{agent_id}.",
            "operationId": "get_assistant",
            "parameters": [_AGENT_ID_PARAM],
            "responses": {**_json_response("200", "Success", _ref("Assistant")), "404": _ERR_404},
        }
    }
    paths["/assistants/{agent_id}/schemas"] = {
        "get": {
            "tags": ["Assistants"],
            "summary": "Get Assistant Schemas",
            "description": "LangGraph SDK compatibility alias for GET /agents/{agent_id}/schemas.",
            "operationId": "get_assistant_schemas",
            "parameters": [_AGENT_ID_PARAM],
            "responses": {**_json_response("200", "Success", _ref("GraphSchema")), "404": _ERR_404},
        }
    }

    # Registry
    paths["/registry/entries/{name}"] = {
        "put": {
            "tags": ["Registry"],
            "summary": "Publish Registry Entry",
            "operationId": "publish_registry_entry",
            "parameters": [_NAME_PARAM],
            "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("RegistryEntry")}}},
            "responses": {**_json_response("200", "Success", _ref("RegistryEntry")), "422": _ERR_422},
        },
        "get": {
            "tags": ["Registry"],
            "summary": "Get Registry Entry",
            "operationId": "get_registry_entry",
            "parameters": [_NAME_PARAM],
            "responses": {**_json_response("200", "Success", _ref("RegistryEntry")), "404": _ERR_404},
        },
        "delete": {
            "tags": ["Registry"],
            "summary": "Delete Registry Entry",
            "operationId": "delete_registry_entry",
            "parameters": [_NAME_PARAM],
            "responses": {"204": {"description": "Success"}, "404": _ERR_404},
        },
    }
    paths["/registry/search"] = {
        "post": {
            "tags": ["Registry"],
            "summary": "Search Registry",
            "operationId": "search_registry",
            "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("RegistrySearchRequest")}}},
            "responses": {**_json_response("200", "Success", _array_of(_ref("RegistryEntry")))},
        }
    }
    paths["/registry/entries/{name}/versions"] = {
        "get": {
            "tags": ["Registry"],
            "summary": "List Registry Entry Versions",
            "operationId": "list_registry_entry_versions",
            "parameters": [_NAME_PARAM],
            "responses": {**_json_response("200", "Success", _array_of(_ref("RegistryEntryVersion"))), "404": _ERR_404},
        }
    }
    paths["/registry/entries/{name}/versions/{version}"] = {
        "get": {
            "tags": ["Registry"],
            "summary": "Get Registry Entry Version",
            "operationId": "get_registry_entry_version",
            "parameters": [_NAME_PARAM, _VERSION_PARAM],
            "responses": {**_json_response("200", "Success", _ref("RegistryEntryVersion")), "404": _ERR_404},
        }
    }

    # Vectors
    paths["/vectors/items"] = {
        "put": {
            "tags": ["Vectors"],
            "summary": "Upsert Vector Item",
            "operationId": "upsert_vector_item",
            "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("VectorUpsertRequest")}}},
            "responses": {"204": {"description": "Success"}, "422": _ERR_422},
        },
        "delete": {
            "tags": ["Vectors"],
            "summary": "Delete Vector Item",
            "operationId": "delete_vector_item",
            "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("VectorDeleteRequest")}}},
            "responses": {"204": {"description": "Success"}, "404": _ERR_404},
        },
    }
    paths["/vectors/search"] = {
        "post": {
            "tags": ["Vectors"],
            "summary": "Search Vectors",
            "operationId": "search_vectors",
            "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("VectorSearchRequest")}}},
            "responses": {**_json_response("200", "Success", _ref("VectorSearchResponse"))},
        }
    }

    # Embedded governance: allow/deny for one tool call, no run.
    paths["/governance/decide"] = {
        "post": {
            "tags": ["Governance"],
            "summary": "Decide a tool call",
            "description": (
                "Allow or deny one tool call for an in-process app. Does not create a run, "
                "dispatch a job, or apply kill switches or spend caps. The caller executes the tool. "
                "Requires permission governance:decide (admin implies it; write, read, and agents:<id>:run do not). "
                "Tenant is the authenticated key's tenant. "
                "An engine effect of pending is returned as pending with action_id when run_id is set. "
                "The same run_id, generation 0, connector, tool, argument digest, captured local policy revision and immutable requester/review plan reuse the open row. "
                "Poll GET /governance/actions/{action_id}. Admin or an own-tenant approver records review; partial quorum remains pending. "
                "Embedded rows expire after 24h if still pending. Connector HITL rows do not."
            ),
            "operationId": "governance_decide",
            "requestBody": {
                "required": True,
                "content": {"application/json": {"schema": _ref("GovernanceDecideRequest")}},
            },
            "responses": {
                **_json_response("200", "Allow, deny, or pending.", _ref("GovernanceDecideResponse")),
                "400": {
                    "description": "Invalid JSON, missing agent_id/connector/tool, an id longer than 256 characters, or run_id missing when the decision is pending",
                    "content": {"application/json": {"schema": _ref("ErrorResponse")}},
                },
                "403": {
                    "description": "tenant_id does not match the authenticated tenant, or the caller lacks governance:decide",
                    "content": {"application/json": {"schema": _ref("ErrorResponse")}},
                },
                "409": {
                    "description": "Policy engine is not enabled, or its revision changed before a pending decision could be captured",
                    "content": {"application/json": {"schema": _ref("ErrorResponse")}},
                },
                "429": {
                    "description": "Per-agent rate limit exceeded",
                    "content": {"application/json": {"schema": _ref("ErrorResponse")}},
                },
                "501": {
                    "description": "Pending actions require a SQL state backend",
                    "content": {"application/json": {"schema": _ref("ErrorResponse")}},
                },
            },
        }
    }
    paths["/governance/actions/{action_id}"] = {
        "get": {
            "tags": ["Governance"],
            "summary": "Poll a governance action",
            "description": (
                "Returns the operator decision for one embedded pending row. "
                "Does not consume the approval and does not execute the tool. "
                "Requires governance:decide. Another tenant's id is 404. "
                "A row still pending after 24h is rejected with reason_code pending_expired. "
                "Legacy pending/approved rows return rejected with reason_code "
                "approval_binding_legacy; resubmit the operation for fresh review. A changed "
                "separation/quorum plan returns HTTP 200 with status rejected and "
                "reason_code approval_requirements_changed, including formerly approved rows. "
                "Unreleased RFE #119 also binds app-owned rows to the decision's exact local policy revision: "
                "an unavailable engine returns rejected with policy_unavailable; changed revision returns "
                "rejected with policy_revision_changed. Empty/unsupported legacy policy bindings are rejected. "
                "This poll checks revision and review plan only; it does not call the PDP, reevaluate tool grants, "
                "verify provider health, consume authority or revoke a result already returned to an app."
            ),
            "operationId": "governance_get_action",
            "parameters": [_path_param("action_id", "The pending action id.", fmt="")],
            "responses": {
                **_json_response("200", "Current status.", _ref("GovernanceActionResponse")),
                "403": {
                    "description": "Caller lacks governance:decide",
                    "content": {"application/json": {"schema": _ref("ErrorResponse")}},
                },
                "404": {
                    "description": "No such action in the caller's tenant",
                    "content": {"application/json": {"schema": _ref("ErrorResponse")}},
                },
                "501": {
                    "description": "Pending actions require a SQL state backend",
                    "content": {"application/json": {"schema": _ref("ErrorResponse")}},
                },
            },
        }
    }

    # Health
    paths["/health"] = {
        "get": {
            "tags": ["Health"],
            "summary": "Health Check",
            "operationId": "health_check",
            "security": [],
            "responses": {**_json_response("200", "Success", {"type": "object", "properties": {"status": {"type": "string"}}})},
        }
    }
    paths["/livez"] = {
        "get": {
            "tags": ["Health"],
            "summary": "Liveness Probe",
            "operationId": "liveness_probe",
            "security": [],
            "responses": {**_json_response("200", "Success", {"type": "object", "properties": {"status": {"type": "string"}}})},
        }
    }
    paths["/readyz"] = {
        "get": {
            "tags": ["Health"],
            "summary": "Readiness Probe",
            "description": "Verifies connectivity to all backend dependencies (store, queue, broker). Returns 503 if any check fails.",
            "operationId": "readiness_probe",
            "security": [],
            "responses": {
                "200": {"description": "Ready", "content": {"application/json": {"schema": {
                    "type": "object",
                    "properties": {
                        "status": {"type": "string"},
                        "checks": {"type": "object", "additionalProperties": {"type": "string"}},
                    },
                }}}},
                "503": {"description": "Not Ready", "content": {"application/json": {"schema": {
                    "type": "object",
                    "properties": {
                        "status": {"type": "string"},
                        "checks": {"type": "object", "additionalProperties": {"type": "string"}},
                    },
                }}}},
            },
        }
    }

    # Cost
    paths["/runs/{run_id}/cost"] = {
        "get": {
            "tags": ["Cost"],
            "summary": "Get Run Cost Summary",
            "description": "Aggregate token usage and cost across an entire A2A delegation tree. Any run in the tree resolves to the same root and the same rollup.",
            "operationId": "get_run_cost",
            "parameters": [_RUN_ID_PARAM],
            "responses": {**_json_response("200", "Success", _ref("RunCostSummary")), "404": _ERR_404},
        }
    }

    # Platform: metrics
    paths["/metrics"] = {
        "get": {
            "tags": ["Platform"],
            "summary": "Prometheus Metrics",
            "description": "Prometheus-format metrics endpoint. Served outside client auth middleware. When RUNKITE_METRICS_TOKEN is set, requires Authorization: Bearer <token> or X-Runkite-Metrics-Token.",
            "operationId": "get_metrics",
            "security": [],
            "responses": {"200": {"description": "Prometheus text exposition format", "content": {"text/plain": {"schema": {"type": "string"}}}}},
        }
    }
    paths["/metrics/"] = {
        "get": {
            "tags": ["Platform"],
            "summary": "Prometheus Metrics (trailing slash)",
            "operationId": "get_metrics_slash",
            "security": [],
            "responses": {"200": {"description": "Prometheus text exposition format", "content": {"text/plain": {"schema": {"type": "string"}}}}},
        }
    }

    # Platform: MCP
    paths["/mcp"] = {
        "get": {
            "tags": ["Platform"],
            "summary": "MCP SSE Stream",
            "description": "MCP Streamable HTTP transport — optional Server-Sent Events stream for server-initiated notifications.",
            "operationId": "mcp_sse",
            "responses": {"200": {"description": "SSE stream", "content": {"text/event-stream": {"schema": {"type": "string"}}}}},
        },
        "post": {
            "tags": ["Platform"],
            "summary": "MCP JSON-RPC Request",
            "description": "MCP Streamable HTTP transport — POST for JSON-RPC requests to Runkite's MCP server surface (agents exposed as MCP tools).",
            "operationId": "mcp_rpc",
            "requestBody": {"required": True, "content": {"application/json": {"schema": {"type": "object"}}}},
            "responses": {**_json_response("200", "Success", {"type": "object"})},
        },
        "delete": {
            "tags": ["Platform"],
            "summary": "MCP Session Close",
            "description": "MCP Streamable HTTP transport — DELETE to close an MCP session.",
            "operationId": "mcp_close",
            "responses": {"204": {"description": "Session closed"}},
        },
    }

    # Platform: custom routes
    paths["/custom/"] = {
        "get": {
            "tags": ["Platform"],
            "summary": "Custom Routes (proxy)",
            "description": "Reverse-proxy prefix for user-defined HTTP endpoints (default mount /custom; configurable via custom_routes.mount). All methods are proxied; GET is representative. Identity is injected as X-Runkite-* headers. 404 if custom_routes is not configured.",
            "operationId": "custom_routes_proxy",
            "responses": {"200": {"description": "Proxied response"}, "404": _ERR_404},
        }
    }

    # Platform: admin UI
    paths["/admin/"] = {
        "get": {
            "tags": ["Platform"],
            "summary": "Admin UI",
            "description": "Serves the embedded React admin dashboard. Public at the HTTP layer; the dashboard's own login screen gates access via /admin-api/*.",
            "operationId": "admin_ui",
            "security": [],
            "responses": {"200": {"description": "HTML page", "content": {"text/html": {"schema": {"type": "string"}}}}},
        }
    }

    # Platform: pprof
    for pprof_path, op_id, summary in [
        ("/debug/pprof/", "pprof_index", "pprof Index"),
        ("/debug/pprof/cmdline", "pprof_cmdline", "pprof Cmdline"),
        ("/debug/pprof/profile", "pprof_profile", "pprof CPU Profile"),
        ("/debug/pprof/symbol", "pprof_symbol", "pprof Symbol Lookup"),
        ("/debug/pprof/trace", "pprof_trace", "pprof Execution Trace"),
    ]:
        paths[pprof_path] = {
            "get": {
                "tags": ["Platform"],
                "summary": summary,
                "description": "Go runtime profiling endpoint. Only registered when RUNKITE_PPROF=1.",
                "operationId": op_id,
                "security": [],
                "responses": {"200": {"description": "Profile data"}},
            }
        }

    return spec


# ---------------------------------------------------------------------------
# ADMIN spec builder
# ---------------------------------------------------------------------------


def _admin_agent_view() -> dict:
    return {
        "type": "object",
        "properties": {
            "agent_id": {"type": "string"},
            "name": {"type": "string"},
            "description": {"type": "string"},
            "metadata": {"type": "object"},
            "capabilities": {"type": "object"},
            "version": {"type": "integer"},
            "tenant_id": {"type": "string"},
        },
        "title": "AdminAgentView",
    }


def _admin_thread_view() -> dict:
    return {
        "type": "object",
        "properties": {
            "thread_id": {"type": "string", "format": "uuid"},
            "created_at": {"type": "string", "format": "date-time"},
            "updated_at": {"type": "string", "format": "date-time"},
            "metadata": {"type": "object"},
            "status": {"type": "string"},
            "values": {"type": "object"},
            "version": {"type": "integer"},
            "tenant_id": {"type": "string"},
        },
        "title": "AdminThreadView",
    }


def _admin_run_view() -> dict:
    return {
        "type": "object",
        "properties": {
            "run_id": {"type": "string", "format": "uuid"},
            "incarnation_id": {"type": "string", "description": "Opaque, non-reused database identity of this stored SQL run. Absent on unsupported stores; never supplied as client authority."},
            "thread_id": {"type": "string"},
            "agent_id": {"type": "string"},
            "status": {"type": "string"},
            "created_at": {"type": "string", "format": "date-time"},
            "updated_at": {"type": "string", "format": "date-time"},
            "metadata": _run_metadata_schema(),
            "error": {"type": "string"},
            "tenant_id": {"type": "string"},
        },
        "title": "AdminRunView",
    }


_CONNECTOR_ACTION_STATES = [
    "received", "blocked", "approval_required", "ready", "not_dispatched",
    "dispatch_intent", "response_observed", "outcome_unknown",
]


def _connector_action_schemas() -> dict:
    """Explicit metadata-only response contracts for managed connector evidence."""
    action = {
        "action_id": {"type": "string", "description": "Server-assigned connector action ID, distinct from any approval ID."},
        "tenant_id": {"type": "string"},
        "run_id": {"type": "string"},
        "run_incarnation_id": {"type": "string", "minLength": 1, "description": "Opaque, non-reused database identity of the original stored run. Compare exactly; timestamps and reusable run IDs are insufficient proof."},
        "run_created_at": {"type": "string", "format": "date-time", "description": "Original run creation time for display, not an incarnation proof."},
        "thread_id": {"type": "string"},
        "generation": {"type": "integer", "format": "int64", "minimum": 0},
        "agent_id": {"type": "string"},
        "agent_version": {"type": "integer"},
        "principal": {"type": "string"},
        "connector": {"type": "string"},
        "tool": {"type": "string"},
        "transport": {"type": "string", "enum": ["json", "streamable_http"]},
        "args_digest": {"type": "string", "description": "Versioned digest binding the submitted arguments. Argument values are excluded."},
        "state": {"type": "string", "enum": _CONNECTOR_ACTION_STATES, "description": "Dispatch intent does not establish upstream receipt. response_observed records a reply, not business success. outcome_unknown means a side effect may have occurred."},
        "version": {"type": "integer", "format": "int64", "minimum": 1},
        "created_at": {"type": "string", "format": "date-time"},
        "updated_at": {"type": "string", "format": "date-time"},
        "decision": {"type": "string", "enum": ["allow", "deny", "pending"], "description": "Recorded gate decision. Separate approved-capability or break-glass authority can authorize forwarding while this remains pending or deny."},
        "reason_code": {"type": "string"},
        "rule_id": {"type": "string"},
        "authorization_source": {"type": "string", "enum": ["policy", "approved_capability", "break_glass"], "description": "Final authority source, separate from the recorded decision."},
        "break_glass_id": {"type": "string", "description": "Reference to the authorizing break-glass window, when used."},
        "pending_action_id": {"type": "string", "description": "Reference to an existing approval record, not this connector action ID."},
        "policy_revision": {"type": "string", "description": "Optional authoritative revision reference. Omitted when unavailable; absence does not establish revision pinning."},
        "target_revision": {"type": "string", "pattern": "^target-v[12345]-[0-9a-f]{64}$", "minLength": 74, "maxLength": 74, "description": "Fingerprint of the configured MCP target snapshot used for this attempt. Secret values are excluded. Omitted on historical records; this does not attest remote implementation or tool schema."},
        "tool_revision": {"type": "string", "description": "Optional tool revision reference. Omitted when unavailable."},
        "credential_ref": {"type": "string", "description": "Optional safe credential provenance reference. Never a credential value; omitted when unavailable."},
        "trace_id": {"type": "string"},
        "dispatch_id": {"type": "string", "description": "Persistence correlation receipt, not permission to execute or retry a tool."},
        "dispatch_deadline_at": {"type": "string", "format": "date-time"},
        "response_kind": {"type": "string", "description": "Bounded response classification. Contains no upstream response text."},
        "http_status": {"type": "integer"},
        "rpc_error_code": {"type": "integer", "format": "int64"},
        "response_digest": {"type": "string"},
        "response_bytes": {"type": "integer", "format": "int64"},
    }
    event = {
        "action_id": copy.deepcopy(action["action_id"]),
        "tenant_id": {"type": "string"},
        "sequence": {"type": "integer", "format": "int64", "minimum": 1},
        "mutation_id": {"type": "string", "description": "Opaque persistence mutation identity. It does not authorize downstream execution."},
        "kind": {"type": "string"},
        "observed_at": {"type": "string", "format": "date-time"},
        "observer": {"type": "string", "description": "Provenance of this control-plane observation, such as the connector proxy or reconciler."},
    }
    for name in (
        "state", "decision", "reason_code", "rule_id", "authorization_source",
        "break_glass_id", "pending_action_id", "dispatch_id", "response_kind",
        "http_status", "rpc_error_code", "response_digest", "response_bytes",
    ):
        event[name] = copy.deepcopy(action[name])
    return {
        "ConnectorAction": {
            "type": "object", "additionalProperties": False,
            "required": ["action_id", "tenant_id", "run_id", "run_incarnation_id", "run_created_at", "thread_id", "generation", "agent_id", "agent_version", "connector", "tool", "transport", "args_digest", "state", "version", "created_at", "updated_at"],
            "properties": action,
            "description": "Retained metadata for one managed MCP tools/call request. Excludes arguments, request/response bodies, provider diagnostics and secret material. Independent of ordinary run retention. Standalone governance decisions and local tools are outside this history.",
        },
        "ConnectorActionEvent": {
            "type": "object", "additionalProperties": False,
            "required": ["action_id", "tenant_id", "sequence", "mutation_id", "kind", "observed_at", "observer", "state"],
            "properties": event,
            "description": "Append-only, sequence-ordered metadata snapshot. Recording a response does not prove the intended business effect succeeded.",
        },
        "AdminConnectorActionDetail": {
            "type": "object", "additionalProperties": False,
            "required": ["action", "events", "run_available"],
            "properties": {
                "action": _ref("ConnectorAction"),
                "events": {"type": "array", "items": _ref("ConnectorActionEvent"), "maxItems": 200, "description": "First 200 retained events in ascending sequence order."},
                "run_available": {"type": "boolean", "description": "The current stored run still matches the original database incarnation, tenant, agent and thread. False after deletion, pruning or ID reuse. This is a read-time observation."},
                "events_truncated": {"type": "boolean", "description": "True when additional recorded events were not returned by the bounded detail view. Omitted when false."},
            },
        },
    }


def _build_admin_spec() -> dict:
    a_id = _path_param("agent_id", "Agent ID.", fmt="")
    t_id = _path_param("thread_id", "Thread ID.")
    r_id = _path_param("run_id", "Run ID.")
    n_param = _path_param("name", "Registry entry name.", fmt="")
    dl_id = _path_param("id", "Dead letter ID.", fmt="")
    # Matches adminListPaging in internal/api/admin.go (default 50, max 200).
    # cursor and offset are mutually exclusive; X-Next-Cursor resumes keyset pages.
    admin_page = (
        {"name": "limit", "in": "query", "required": False, "schema": {"type": "integer", "default": 50, "maximum": 200}},
        {"name": "offset", "in": "query", "required": False, "schema": {"type": "integer", "default": 0, "minimum": 0},
         "description": "Offset paging (mutually exclusive with cursor)."},
        {"name": "cursor", "in": "query", "required": False, "schema": {"type": "string"},
         "description": "Opaque keyset resume token from a prior X-Next-Cursor response (mutually exclusive with offset)."},
    )
    admin_list_headers = {
        "X-Next-Cursor": {
            "description": "Opaque resume token when another page exists (len(items) == limit).",
            "schema": {"type": "string"},
        }
    }

    return {
        "openapi": "3.1.0",
        "info": {"title": "Runkite Admin API", "version": "0.1.0", "description": "Cross-tenant administrative API for the Runkite control plane. Requires admin permission."},
        "tags": [{"name": "Admin", "description": "Administrative endpoints for managing the Runkite deployment."}],
        "security": [{"BearerAuth": []}, {"ApiKeyAuth": []}],
        "components": {
            "securitySchemes": {
                "BearerAuth": {
                    "type": "http",
                    "scheme": "bearer",
                    "description": "Admin key (auth.admin_keys) or primary auth credential with admin permission.",
                },
                "ApiKeyAuth": {
                    "type": "apiKey",
                    "in": "header",
                    "name": "X-API-Key",
                    "description": "Admin API key via X-API-Key (alternative to Bearer).",
                },
                "AdminSessionAuth": {
                    "type": "apiKey", "in": "cookie", "name": "runkite_admin_session",
                    "description": "Existing httpOnly Admin session. These read-only endpoints do not require a CSRF header.",
                },
            },
            "schemas": {
                "AdminOverview": {
                    "type": "object",
                    "properties": {
                        "total_agents": {"type": "integer"},
                        "total_threads": {"type": "integer"},
                        "threads_by_status": {"type": "object", "additionalProperties": {"type": "integer"}},
                        "total_runs": {"type": "integer"},
                        "runs_by_status": {"type": "object", "additionalProperties": {"type": "integer"}},
                        "connector_count": {"type": "integer"},
                        "cron_schedule_count": {"type": "integer"},
                    },
                    "title": "AdminOverview",
                },
                "AdminAgentView": _admin_agent_view(),
                "AdminThreadView": _admin_thread_view(),
                "AdminRunView": _admin_run_view(),
                **_run_manifest_schemas(),
                **_connector_action_schemas(),
                "AdminRegistryEntryView": {
                    "type": "object",
                    "required": ["metadata_json"],
                    "properties": {
                        "name": {"type": "string"}, "display_name": {"type": "string"},
                        "description": {"type": "string"}, "author": {"type": "string"},
                        "tags": {"type": "array", "items": {"type": "string"}},
                        "source_type": {"type": "string"}, "source_ref": {"type": "string"},
                        "metadata": {"type": "object"}, "version": {"type": "integer"},
                        "metadata_json": {"type": "string", "description": "Stored metadata encoded as a JSON string for lossless browser replacement PUT. Validate as an object or null and retain the string without re-encoding parsed numbers. Storage precision limits still apply."},
                        "created_at": {"type": "string", "format": "date-time"},
                        "updated_at": {"type": "string", "format": "date-time"},
                        "tenant_id": {"type": "string"},
                    },
                    "title": "AdminRegistryEntryView",
                },
                "AdminRegistryEntryBody": {
                    "type": "object",
                    "required": ["source_type", "source_ref"],
                    "properties": {
                        "display_name": {"type": "string"},
                        "description": {"type": "string"},
                        "author": {"type": "string"},
                        "tags": {"type": "array", "items": {"type": "string"}},
                        "source_type": {"type": "string", "enum": ["git", "url", "inline"]},
                        "source_ref": {"type": "string"},
                        "metadata": {"type": "object"},
                    },
                    "title": "AdminRegistryEntryBody",
                },
                "AgentSchema": {
                    "type": "object",
                    "required": ["agent_id", "input_schema", "output_schema"],
                    "properties": {
                        "agent_id": {"type": "string"},
                        "input_schema": {"type": "object"},
                        "output_schema": {"type": "object"},
                        "state_schema": {"type": "object"},
                        "config_schema": {"type": "object"},
                    },
                    "title": "AgentSchema",
                },
                "RedeliverWebhookResponse": {
                    "type": "object",
                    "properties": {
                        "delivered": {"type": "boolean"},
                        "status_code": {"type": "integer"},
                        "error": {"type": "string"},
                    },
                    "title": "RedeliverWebhookResponse",
                },
                "ErrorResponse": {"type": "object", "properties": {"message": {"type": "string"}}, "title": "ErrorResponse"},
                **_overlay_authority_schemas(),
                **_security_posture_schemas(),
                **_policy_preview_schemas(),
                **_policy_history_schemas(),
                **_policy_publication_schemas(),
                "ConnectorDestinationPolicy": _connector_destination_schema(),
                "ConnectorInfo": {
                    "type": "object",
                    "properties": {
                        "name": {"type": "string"}, "type": {"type": "string"},
                        "destination_policy": _ref("ConnectorDestinationPolicy"),
                        "mcp": {"type": "string"}, "mcp_tools_only": {"type": "boolean", "description": "Configured tools-only MCP method profile on this replica; false or absent preserves the existing transport behavior."}, "circuit_breaker_state": {"type": "string"},
                    },
                    "title": "ConnectorInfo",
                },
                "CronSchedule": {
                    "type": "object",
                    "properties": {
                        "name": {"type": "string"}, "agent_id": {"type": "string"},
                        "expression": {"type": "string"}, "timezone": {"type": "string"},
                        "enabled": {"type": "boolean"},
                        "created_at": {"type": "string", "format": "date-time"},
                        "updated_at": {"type": "string", "format": "date-time"},
                    },
                    "title": "CronSchedule",
                },
                "WebhookDeadLetter": {
                    "type": "object",
                    "properties": {
                        "id": {"type": "string"}, "tenant_id": {"type": "string"},
                        "url": {"type": "string"}, "event_type": {"type": "string"},
                        "run_id": {"type": "string"}, "payload": {"type": "object"},
                        "error": {"type": "string"}, "attempts": {"type": "integer"},
                        "failed_at": {"type": "string", "format": "date-time"},
                    },
                    "title": "WebhookDeadLetter",
                },
                "AuditEvent": {
                    "type": "object",
                    "properties": {
                        "id": {"type": "string"},
                        "ts": {"type": "string", "format": "date-time"},
                        "tenant_id": {"type": "string"},
                        "actor": {"type": "string"},
                        "action": {"type": "string"},
                        "resource_type": {"type": "string"},
                        "resource_id": {"type": "string"},
                        "decision": {"type": "string"},
                        "reason_code": {"type": "string"},
                        "rule_id": {"type": "string"},
                        "latency_ms": {"type": "integer"},
                        "run_id": {"type": "string"},
                        "generation": {"type": "integer"},
                        "agent_id": {"type": "string"},
                        "connector": {"type": "string"},
                        "tool": {"type": "string"},
                        "attrs": {"type": "object"},
                        "trace_id": {"type": "string"},
                    },
                    "title": "AuditEvent",
                },
                "PolicyGrant": {
                    "type": "object",
                    "required": ["tenant_id", "agent_id", "connector"],
                    "properties": {
                        "id": {"type": "string"},
                        "tenant_id": {"type": "string"},
                        "agent_id": {"type": "string"},
                        "connector": {"type": "string"},
                        "tools": {
                            "type": "object",
                            "properties": {
                                "allow": {"type": "array", "items": {"type": "string"}},
                                "deny": {"type": "array", "items": {"type": "string"}},
                            },
                        },
                        "created_at": {"type": "string", "format": "date-time"},
                        "updated_at": {"type": "string", "format": "date-time"},
                    },
                    "title": "PolicyGrant",
                },
                "PendingAction": {
                    "type": "object",
                    "properties": {
                        "id": {"type": "string"},
                        "run_id": {"type": "string"},
                        "run_incarnation_id": {"type": "string", "description": "Opaque database identity of the original managed run. Absent on standalone decision operations and legacy unbound rows; managed approval authority requires an exact match to the current stored incarnation."},
                        "target_revision": {"type": "string", "pattern": "^target-v[12345]-[0-9a-f]{64}$", "minLength": 74, "maxLength": 74, "description": "Configured target fingerprint for a managed MCP approval. A missing, malformed or changed managed target requires fresh submission and review. Absent on standalone expiring decisions and historical unbound rows. Credential values are excluded; remote implementation changes require the operator's mcp.revision update."},
                        "generation": {"type": "integer", "format": "int64"},
                        "tenant_id": {"type": "string"},
                        "agent_id": {"type": "string"},
                        "connector": {"type": "string"},
                        "tool": {"type": "string"},
                        "rule_id": {"type": "string"},
                        "reason": {"type": "string"},
                        "reason_code": {"type": "string"},
                        "status": {
                            "type": "string",
                            "description": "pending | approved | denied | consumed",
                        },
                        "args_digest": {
                            "type": "string",
                            "description": "SHA-256 binding of the exact validated tool arguments. Legacy rows without a trusted digest binding cannot authorize execution and require fresh submission and review.",
                        },
                        "args": {
                            "type": "object",
                            "additionalProperties": True,
                            "description": "Size-capped, secret-stripped display map persisted for the approver. Not the raw blob.",
                        },
                        "decided_by": {
                            "type": "string",
                            "description": "Admin identity that approved, when request auth carries one.",
                        },
                        "expires_at": {"type": "string", "format": "date-time", "description": "Present for standalone decision approvals, which use a separate namespace and do not create a managed run. Absent for managed connector approvals."},
                        "created_at": {"type": "string", "format": "date-time"},
                        "updated_at": {"type": "string", "format": "date-time"},
                    },
                    "title": "PendingAction",
                },
                "KillSwitch": {
                    "type": "object",
                    "properties": {
                        "id": {"type": "string"},
                        "tenant_id": {"type": "string"},
                        "agent_id": {
                            "type": "string",
                            "description": "Empty = whole tenant",
                        },
                        "pause_only": {
                            "type": "boolean",
                            "description": "true = refuse creates only; false = also cancel non-terminal runs",
                        },
                        "reason": {"type": "string"},
                        "created_by": {"type": "string"},
                        "created_at": {"type": "string", "format": "date-time"},
                        "updated_at": {"type": "string", "format": "date-time"},
                    },
                    "required": ["tenant_id"],
                    "title": "KillSwitch",
                },
                "MandatoryHITLRule": {
                    "type": "object",
                    "properties": {
                        "id": {"type": "string"},
                        "tenant_id": {"type": "string"},
                        "agent_id": {
                            "type": "string",
                            "description": "Empty = whole tenant",
                        },
                        "connector": {"type": "string"},
                        "tools": {
                            "type": "array",
                            "items": {"type": "string"},
                            "description": "Empty = all tools on the connector",
                        },
                        "created_at": {"type": "string", "format": "date-time"},
                        "updated_at": {"type": "string", "format": "date-time"},
                    },
                    "required": ["tenant_id", "connector"],
                    "title": "MandatoryHITLRule",
                },
                "BreakGlassWindow": {
                    "type": "object",
                    "properties": {
                        "id": {"type": "string"},
                        "tenant_id": {"type": "string"},
                        "agent_id": {
                            "type": "string",
                            "description": "Empty = whole tenant",
                        },
                        "reason": {"type": "string"},
                        "created_by": {"type": "string"},
                        "starts_at": {"type": "string", "format": "date-time"},
                        "expires_at": {"type": "string", "format": "date-time"},
                        "created_at": {"type": "string", "format": "date-time"},
                        "updated_at": {"type": "string", "format": "date-time"},
                    },
                    "required": ["tenant_id", "reason", "expires_at"],
                    "title": "BreakGlassWindow",
                },
                "UsageSummaryRow": {
                    "type": "object",
                    "properties": {
                        "day": {"type": "string", "description": "UTC calendar day YYYY-MM-DD"},
                        "tenant_id": {"type": "string"},
                        "agent_id": {"type": "string"},
                        "tokens_in": {"type": "integer"},
                        "tokens_out": {"type": "integer"},
                        "usd_estimate": {"type": "number"},
                        "run_count": {"type": "integer"},
                    },
                    "required": ["day", "tenant_id", "agent_id", "tokens_in", "tokens_out", "usd_estimate", "run_count"],
                    "title": "UsageSummaryRow",
                },
                "UsageHoldsSummary": {
                    "type": "object",
                    "properties": {
                        "count": {"type": "integer"},
                        "usd_hold": {"type": "number"},
                        "tokens_hold": {"type": "integer"},
                    },
                    "required": ["count", "usd_hold", "tokens_hold"],
                    "title": "UsageHoldsSummary",
                },
                "FinOpsBudgetCap": {
                    "type": "object",
                    "properties": {
                        "max_usd_per_day": {"type": "number"},
                        "max_tokens_per_day": {"type": "integer"},
                        "max_runs_per_day": {"type": "integer"},
                        "soft": {"type": "boolean", "description": "true = allow + audit budget_soft; false = hard deny budget_exceeded."},
                    },
                    "title": "FinOpsBudgetCap",
                },
                "FinOpsConfigPatch": {
                    "type": "object",
                    "description": "Partial finops.Config JSON — same shape as the file langgraph.json finops section. Any field omitted is left to the other side of the merge (file baseline for GET's overlay/effective view, or 'no change' semantics do not apply on PUT — PUT replaces the entire stored overlay document).",
                    "properties": {
                        "pricebook": {
                            "type": "object",
                            "additionalProperties": {
                                "type": "object",
                                "properties": {"input_per_1k": {"type": "number"}, "output_per_1k": {"type": "number"}},
                                "title": "FinOpsModelPrice",
                            },
                        },
                        "budgets": {
                            "type": "object",
                            "properties": {
                                "tenants": {"type": "object", "additionalProperties": _ref("FinOpsBudgetCap"), "description": "Keyed by tenant_id."},
                                "agents": {"type": "object", "additionalProperties": _ref("FinOpsBudgetCap"), "description": "Keyed by tenant_id/agent_id."},
                            },
                        },
                        "alerts": {"type": "object", "properties": {"soft_pct": {"type": "number", "minimum": 0, "maximum": 100}}},
                        "reservation": {
                            "type": "object",
                            "properties": {
                                "usd_per_run": {"type": "number"},
                                "tokens_per_run": {"type": "integer"},
                                "hold_ttl": {"type": "string", "description": "Go duration string, e.g. \"24h\"."},
                                "agents": {"type": "object", "additionalProperties": {"type": "object", "properties": {"usd_per_run": {"type": "number"}, "tokens_per_run": {"type": "integer"}}}, "description": "Keyed by tenant_id/agent_id."},
                            },
                        },
                        "routing": {
                            "type": "object",
                            "properties": {
                                "enabled": {"type": "boolean"},
                                "soft_pct": {"type": "number", "minimum": 0, "maximum": 100},
                                "aliases": {"type": "object", "additionalProperties": {"type": "array", "items": {"type": "string"}}},
                            },
                        },
                        "on_hard_breach": {"type": "string", "enum": ["", "cancel_inflight"]},
                    },
                    "title": "FinOpsConfigPatch",
                },
                "AdminFinOpsView": {
                    "type": "object",
                    "description": "File baseline, live SQL overlay, and the merged effective config the control plane actually applies (file ∪ overlay, overlay wins on set keys).",
                    "properties": {
                        "file": _ref("FinOpsConfigPatch"),
                        "overlay": _ref("FinOpsConfigPatch"),
                        "effective": _ref("FinOpsConfigPatch"),
                        "has_overlay": {"type": "boolean"},
                        "meta": {
                            "type": "object",
                            "properties": {
                                "id": {"type": "string"},
                                "updated_at": {"type": "string", "format": "date-time"},
                                "updated_by": {"type": "string"},
                            },
                        },
                    },
                    "required": ["file", "overlay", "effective", "has_overlay"],
                    "title": "AdminFinOpsView",
                },
            },
        },
        "paths": {
            "/admin-api/session": {
                "post": {
                    "tags": ["Admin"],
                    "summary": "Create Admin Session",
                    "description": "Exchange an API key/JWT for an httpOnly session cookie + CSRF token. The credential is not retained by the browser afterward.",
                    "operationId": "admin_create_session",
                    "requestBody": {
                        "required": True,
                        "content": {
                            "application/json": {
                                "schema": {
                                    "type": "object",
                                    "properties": {"credential": {"type": "string"}},
                                }
                            }
                        },
                    },
                    "responses": {
                        **_json_response(
                            "200",
                            "Session created (Set-Cookie: runkite_admin_session)",
                            {
                                "type": "object",
                                "properties": {
                                    "csrf_token": {"type": "string"},
                                    "identity": {"type": "string"},
                                    "auth_required": {"type": "boolean"},
                                },
                            },
                        ),
                        "401": {"description": "Unauthorized", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                        "403": {"description": "Forbidden", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    },
                },
                "get": {
                    "tags": ["Admin"],
                    "summary": "Admin Session Status",
                    "description": "Bootstrap probe: returns whether a session cookie is active (and its CSRF token), or whether auth is required at all.",
                    "operationId": "admin_session_status",
                    "responses": {
                        **_json_response(
                            "200",
                            "Success",
                            {
                                "type": "object",
                                "properties": {
                                    "authenticated": {"type": "boolean"},
                                    "auth_required": {"type": "boolean"},
                                    "csrf_token": {"type": "string"},
                                    "identity": {"type": "string"},
                                },
                            },
                        )
                    },
                },
                "delete": {
                    "tags": ["Admin"],
                    "summary": "Destroy Admin Session",
                    "description": "Logout only after confirmed backend revocation. Failure returns 503 admin_session_revoke_failed without falsely clearing the cookie. Requires the session cookie and X-CSRF-Token (unlike Bearer machine clients).",
                    "operationId": "admin_destroy_session",
                    "parameters": [
                        {
                            "name": "X-CSRF-Token",
                            "in": "header",
                            "required": True,
                            "schema": {"type": "string"},
                        }
                    ],
                    "responses": {
                        "204": {"description": "Logged out after confirmed revocation"},
                        "503": {"description": "Revocation unconfirmed; retry after session storage recovers", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                        "403": {"description": "Invalid or missing CSRF token", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    },
                },
            },
            "/admin-api/overview": {"get": {"tags": ["Admin"], "summary": "Admin Overview", "operationId": "admin_overview", "responses": {**_json_response("200", "Success", _ref("AdminOverview"))}}},
            "/admin-api/policy-history": {
                "get": {"tags": ["Admin"], "summary": "Read recorded SQL overlay changes", "operationId": "admin_policy_history",
                    "security": [{"BearerAuth": []}, {"ApiKeyAuth": []}, {"AdminSessionAuth": []}],
                    "description": "GET only. Unreleased RFE #121 storage history, never current runtime or fleet authority. Head and bounded page are captured together. Reads never bootstrap, repair or reload policy. Drift is unknown-origin row change, not a new runtime deny gate. All writers must be upgraded before relying on cooperative history.",
                    "parameters": [{"name": "limit", "in": "query", "schema": {"type": "integer", "minimum": 1, "maximum": 100, "default": 25}}, {"name": "cursor", "in": "query", "schema": {"type": "string", "maxLength": 2048}, "description": "Opaque lineage and fixed-upper-generation keyset. Explicit reload required after stale lineage."}],
                    "responses": {"200": {"description": "Observed durable storage history", "headers": {"Cache-Control": {"schema": {"type": "string", "const": "no-store"}}}, "content": {"application/json": {"schema": _ref("PolicyHistoryResponse")}}},
                        **_json_response("400", "Unsupported query or cursor", _ref("PolicyHistoryError")), **_json_response("401", "Authentication required", _ref("ErrorResponse")), **_json_response("403", "Admin required", _ref("ErrorResponse")),
                        **_json_response("409", "Cursor no longer describes this lineage; reload manually", _ref("PolicyHistoryError")), **_json_response("501", "Unsupported store", _ref("PolicyHistoryError")), **_json_response("503", "Read unavailable or outside bounds", _ref("PolicyHistoryError"))}},
            },
            "/admin-api/policy-history/{publication_id}": {
                "get": {"tags": ["Admin"], "summary": "Read one recorded policy change", "operationId": "admin_policy_history_detail",
                    "security": [{"BearerAuth": []}, {"ApiKeyAuth": []}, {"AdminSessionAuth": []}], "parameters": [_path_param("publication_id", "Opaque recorded storage publication ID.")],
                    "description": "Explicit bounded historical content only. Bootstrap has no known prior content. Metadata-only archives expose no truncated replacement; null content means not recorded, never an empty policy. No publish/restore authority or action is exposed.",
                    "responses": {"200": {"description": "Recorded metadata and available content", "headers": {"Cache-Control": {"schema": {"type": "string", "const": "no-store"}}}, "content": {"application/json": {"schema": _ref("PolicyHistoryDetailResponse")}}},
                        **_json_response("400", "Invalid recorded ID or query", _ref("PolicyHistoryError")), **_json_response("401", "Authentication required", _ref("ErrorResponse")), **_json_response("403", "Admin required", _ref("ErrorResponse")),
                        **_json_response("404", "Recorded publication not found", _ref("PolicyHistoryError")), **_json_response("501", "Unsupported store", _ref("PolicyHistoryError")), **_json_response("503", "Read unavailable or outside bounds", _ref("PolicyHistoryError"))}},
            },
            "/admin-api/policy-publication": {
                "get": {"security": [{"BearerAuth": []}, {"ApiKeyAuth": []}, {"AdminSessionAuth": []}],
                    "x-runkite-access": {"explicit_admin": True, "verified_identity": True},
                    "tags": ["Admin"], "summary": "Observe a conditional SQL policy publication source", "operationId": "admin_policy_publication_source",
                    "description": "Authenticated explicit Admin read of coherent SQL preconditions and a matching process-local preview source. Optional restore source loads complete historical After content as a candidate only. GET never initializes history, publishes, restores, repairs SQL or reloads the engine. Source JSON is bounded to two MiB. Observations are not future readiness or fleet authority.",
                    "parameters": [{"name": "restore_from_publication_id", "in": "query", "required": False,
                                    "schema": {"type": "string", "format": "uuid"},
                                    "description": "Canonical nonzero recorded publication UUID whose available After snapshot is proposed. Metadata-only, invalid or cross-lineage content is refused, never truncated."}],
                    "responses": {"200": {"description": "Observed conditional source, not publication authority", "headers": {"Cache-Control": {"schema": {"type": "string", "const": "no-store"}}}, "content": {"application/json": {"schema": _ref("PolicyPublicationSource")}}},
                        **_json_response("401", "Authentication required", _ref("ErrorResponse")), **_json_response("403", "Verified explicit Admin required", {"anyOf": [_ref("PolicyPublicationError"), _ref("ErrorResponse")]}),
                        **_json_response("409", "Source stale, drifted or unavailable", _ref("PolicyPublicationError")), **_json_response("422", "Invalid query, unavailable restore archive or candidate outside supported bounds", _ref("PolicyPublicationError")),
                        **_json_response("501", "Unsupported SQL publication store", _ref("PolicyPublicationError")), **_json_response("503", "Read unavailable", _ref("PolicyPublicationError"))}},
                "post": {"security": [{"BearerAuth": []}, {"ApiKeyAuth": []}, {"AdminSessionAuth": [], "AdminCSRF": []}],
                    "x-runkite-access": {"explicit_admin": True, "verified_identity": True},
                    "tags": ["Admin"], "summary": "Conditionally publish or restore a complete SQL overlay pair", "operationId": "admin_policy_publication",
                    "description": "Unreleased RFE #125. Requires authenticated explicit Admin even in legacy/open deployments and normal session CSRF. No query string is accepted. Strict one-MiB unique-key version-1 JSON carries operation UUID, reason, exact observed head/rows, complete preview and required nullable restore origin. Replay-only same-input/caller lookup precedes current-source checks, without writing on a miss. A fresh operation re-evaluates detached preview and uses SQL CAS; restore validates matching complete archived After content and creates a new generation. Receipt is distinct from current local application and grants no execution or fleet authority. On unknown commit outcome retain the exact operation and body; retry only that same intent, never automatically create a new UUID.",
                    "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("PolicyPublicationRequest")}}},
                    "responses": {"200": {"description": "Original durable receipt and separately sampled local application", "headers": {"Cache-Control": {"schema": {"type": "string", "const": "no-store"}}, "X-Runkite-Policy-Reload": {"schema": {"type": "string", "enum": ["checked", "pending"]}, "description": "checked means a latest-snapshot reload succeeded, not that the original receipt is current or fleet-applied. Read local_application separately."}}, "content": {"application/json": {"schema": _ref("PolicyPublicationResponse")}}},
                        **_json_response("401", "Authentication required", _ref("ErrorResponse")), **_json_response("403", "Verified explicit Admin or CSRF denied", {"anyOf": [_ref("PolicyPublicationError"), _ref("ErrorResponse")]}),
                        **_json_response("409", "Source/precondition changed, row drift, restore mismatch or operation reused", _ref("PolicyPublicationError")),
                        **_json_response("413", "Entire request exceeds one MiB", _ref("PolicyPublicationError")), **_json_response("415", "application/json required", _ref("PolicyPublicationError")), **_json_response("422", "Invalid request or unrestorable snapshot", _ref("PolicyPublicationError")),
                        **_json_response("501", "Unsupported SQL publication store", _ref("PolicyPublicationError")), **_json_response("503", "Interrupted, unavailable or commit unknown; preserve exact operation/body", _ref("PolicyPublicationError"))}},
            },
            "/admin-api/policy-preview": {
                "get": {"security": [{"BearerAuth": []}, {"ApiKeyAuth": []}, {"AdminSessionAuth": []}], "tags": ["Admin"], "summary": "Capture an active local policy preview source", "operationId": "admin_policy_preview_source",
                        "description": "Captures the current engine's separate configured baseline and applied overlay layers. It performs no SQL read, reload, audit or upstream call, and does not attest latest durable state or fleet convergence.",
                        "responses": {"200": {"description": "Preview-only source", "headers": {"Cache-Control": {"schema": {"type": "string", "const": "no-store"}}}, "content": {"application/json": {"schema": _ref("PolicyPreviewSource")}}},
                                      **_json_response("401", "Authentication required", _ref("ErrorResponse")), **_json_response("403", "Admin access required", _ref("ErrorResponse")), **_json_response("409", "Preview source unavailable", _ref("PolicyPreviewError"))}},
                "post": {"security": [{"BearerAuth": []}, {"ApiKeyAuth": []}, {"AdminSessionAuth": [], "AdminCSRF": []}], "tags": ["Admin"], "summary": "Evaluate a candidate overlay without applying it", "operationId": "admin_policy_preview",
                         "description": "One-MiB strict version-1 JSON request. Exact schema keys, unique object keys, bounded depth/rules/cases and full non-null candidate arrays are required. Reuses the existing policy evaluator without live cache, audit, exports, SQL, model, Vault, tool or PDP calls. Reached remote dependencies stay indeterminate without a declared per-side fixture. Pending creates no approval. Normal Admin cookie CSRF applies.",
                         "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("PolicyPreviewRequest")}}},
                         "responses": {"200": {"description": "Non-authorizing preview", "headers": {"Cache-Control": {"schema": {"type": "string", "const": "no-store"}}}, "content": {"application/json": {"schema": _ref("PolicyPreviewResponse")}}},
                                       **_json_response("401", "Authentication required", _ref("ErrorResponse")), **_json_response("403", "Admin access or CSRF denied", _ref("ErrorResponse")),
                                       **_json_response("409", "Source changed or unavailable; explicit reload required", _ref("PolicyPreviewError")), **_json_response("413", "Request exceeds one MiB", _ref("PolicyPreviewError")),
                                       **_json_response("415", "application/json required", _ref("PolicyPreviewError")), **_json_response("422", "Invalid preview request", _ref("PolicyPreviewError")), **_json_response("503", "Preview interrupted", _ref("PolicyPreviewError"))}},
            },
            "/admin-api/security-posture": {"get": {
                "tags": ["Admin"], "summary": "Read local security posture observations", "operationId": "admin_security_posture",
                "description": "Read-only cached observations for the responding HTTP process. Performs no store or upstream probe. Configured controls, active local policy and observation freshness are separate facts. Recent synchronization is not fleet acknowledgement or current provider health; unknown worker/profile and qualification observations remain unknown. Open and legacy Admin conventions are reported explicitly.",
                "responses": {
                    "200": {"description": "Versioned process-local report", "headers": {"Cache-Control": {"schema": {"type": "string", "const": "no-store"}}}, "content": {"application/json": {"schema": _ref("SecurityPosture")}}},
                    **_json_response("401", "Authentication required", _ref("ErrorResponse")),
                    **_json_response("403", "Admin access required", _ref("ErrorResponse")),
                },
            }},
            "/admin-api/agents": {"get": {"tags": ["Admin"], "summary": "List All Agents", "operationId": "admin_list_agents", "parameters": list(admin_page), "responses": {"200": {"description": "Success", "headers": admin_list_headers, "content": {"application/json": {"schema": _array_of(_ref("AdminAgentView"))}}}, "400": {"description": "Invalid cursor or cursor+offset", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}}},
            "/admin-api/agents/{agent_id}": {"get": {"tags": ["Admin"], "summary": "Get Agent (admin)", "operationId": "admin_get_agent", "parameters": [a_id, {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}}], "responses": {**_json_response("200", "Success", _ref("AdminAgentView")), "404": _ERR_404}}},
            "/admin-api/agents/{agent_id}/schemas": {"get": {"tags": ["Admin"], "summary": "Get Agent Schemas (admin)", "operationId": "admin_get_agent_schemas", "parameters": [a_id, {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}}], "responses": {**_json_response("200", "Success", _ref("AgentSchema")), "404": _ERR_404}}},
            "/admin-api/agents/{agent_id}/versions": {"get": {"tags": ["Admin"], "summary": "List Agent Versions (admin)", "operationId": "admin_list_agent_versions", "parameters": [a_id, {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}}], "responses": {**_json_response("200", "Success", _array_of({"type": "object"}))}}},
            "/admin-api/registry": {"get": {"tags": ["Admin"], "summary": "List Registry Entries", "operationId": "admin_list_registry", "parameters": list(admin_page), "responses": {"200": {"description": "Success", "headers": admin_list_headers, "content": {"application/json": {"schema": _array_of(_ref("AdminRegistryEntryView"))}}}, "400": {"description": "Invalid cursor or cursor+offset", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}}},
            "/admin-api/registry/{name}": {
                "get": {"tags": ["Admin"], "summary": "Get Registry Entry (admin)", "operationId": "admin_get_registry_entry", "parameters": [n_param, {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}}], "responses": {**_json_response("200", "Success", _ref("AdminRegistryEntryView")), "404": _ERR_404}},
                "put": {"tags": ["Admin"], "summary": "Publish Registry Entry (admin)", "operationId": "admin_put_registry_entry", "parameters": [n_param, {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}}], "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("AdminRegistryEntryBody")}}}, "responses": {**_json_response("200", "Success", _ref("AdminRegistryEntryView")), "400": {"description": "Invalid body", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}, "404": _ERR_404}},
                "delete": {"tags": ["Admin"], "summary": "Delete Registry Entry (admin)", "operationId": "admin_delete_registry_entry", "parameters": [n_param, {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}}], "responses": {"204": {"description": "Deleted"}, "404": _ERR_404}},
            },
            "/admin-api/registry/{name}/versions": {"get": {"tags": ["Admin"], "summary": "List Registry Versions (admin)", "operationId": "admin_list_registry_versions", "parameters": [n_param, {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}}], "responses": {**_json_response("200", "Success", _array_of({"type": "object"}))}}},
            "/admin-api/threads": {
                "get": {"tags": ["Admin"], "summary": "List All Threads", "operationId": "admin_list_threads", "parameters": [{"name": "status", "in": "query", "required": False, "schema": {"type": "string"}}, *admin_page], "responses": {"200": {"description": "Success", "headers": admin_list_headers, "content": {"application/json": {"schema": _array_of(_ref("AdminThreadView"))}}}, "400": {"description": "Invalid cursor or cursor+offset", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}},
                "post": {"tags": ["Admin"], "summary": "Create Thread (admin try)", "description": "Creates a thread in ?tenant_id= (default 'default') for the Admin Try-agent playground. Same body as public POST /threads.", "operationId": "admin_create_thread", "parameters": [{"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string", "default": "default"}}], "requestBody": {"required": False, "content": {"application/json": {"schema": {"type": "object"}}}}, "responses": {**_json_response("200", "Success", _ref("AdminThreadView"))}},
            },
            "/admin-api/threads/{thread_id}": {
                "get": {"tags": ["Admin"], "summary": "Get Thread (admin)", "operationId": "admin_get_thread", "parameters": [t_id], "responses": {**_json_response("200", "Success", _ref("AdminThreadView")), "404": _ERR_404}},
                "delete": {"tags": ["Admin"], "summary": "Delete Thread (admin)", "operationId": "admin_delete_thread", "parameters": [t_id], "responses": {"204": {"description": "Success"}, "404": _ERR_404}},
            },
            "/admin-api/threads/{thread_id}/runs": {"get": {"tags": ["Admin"], "summary": "List Thread Runs (admin)", "operationId": "admin_list_thread_runs", "parameters": [t_id, *admin_page], "responses": {"200": {"description": "Success", "headers": admin_list_headers, "content": {"application/json": {"schema": _array_of(_ref("AdminRunView"))}}}, "400": {"description": "Invalid cursor or cursor+offset", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}}},
            "/admin-api/threads/{thread_id}/runs/stream": {"post": {"tags": ["Admin"], "summary": "Create And Stream Thread Run (admin try)", "description": "Same as public POST /threads/{id}/runs/stream, scoped to ?tenant_id=. Used by the Admin Try-agent playground (Admin session cookie is Path=/admin-api only).", "operationId": "admin_create_and_stream_thread_run", "parameters": [t_id, {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string", "default": "default"}}], "requestBody": {"required": True, "content": {"application/json": {"schema": {"type": "object", "description": "Same shape as public RunCreate (agent_id, input, command, stream_mode, ...)"}}}}, "responses": {"200": {"description": "SSE stream", "content": {"text/event-stream": {"schema": {"type": "string"}}}}, "400": {"description": "Invalid body", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}}},
            "/admin-api/runs": {"get": {"tags": ["Admin"], "summary": "List All Runs", "operationId": "admin_list_runs", "parameters": [
                {"name": "status", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "agent_id", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "thread_id", "in": "query", "required": False, "schema": {"type": "string"}},
                *admin_page,
            ], "responses": {"200": {"description": "Success", "headers": admin_list_headers, "content": {"application/json": {"schema": _array_of(_ref("AdminRunView"))}}}, "400": {"description": "Invalid cursor or cursor+offset", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}}},
            "/admin-api/runs/{run_id}": {"get": {"tags": ["Admin"], "summary": "Get Run (admin)", "description": "Optional exact retained-record selectors must be supplied together. The same fetched row must match before any run payload is returned. These selectors are identity preconditions, not authorization. Retained-reference UI views are read-only; bare-ID stream/cancel operations are unavailable there.", "operationId": "admin_get_run", "parameters": [r_id,
                {"name": "expected_tenant_id", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "expected_incarnation_id", "in": "query", "required": False, "schema": {"type": "string", "minLength": 1}},
            ], "responses": {**_json_response("200", "Success", _ref("AdminRunView")), "400": {"description": "Incomplete or duplicate retained reference selectors", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}, "404": _ERR_404, "409": _ERR_409}}},
            "/admin-api/runs/{run_id}/stream": {"get": {"tags": ["Admin"], "summary": "Stream Run (admin)", "operationId": "admin_stream_run", "parameters": [r_id], "responses": {"200": {"description": "SSE event stream", "content": {"text/event-stream": {"schema": {"type": "string"}}}}}}},
            "/admin-api/runs/{run_id}/cancel": {"post": {"tags": ["Admin"], "summary": "Cancel Run (admin)", "operationId": "admin_cancel_run", "parameters": [r_id], "responses": {"204": {"description": "Success"}, "404": _ERR_404}}},
            "/admin-api/policy-grants": {
                "get": {"tags": ["Admin"], "summary": "List Policy Grants", "description": "Durable connector grant overlays (SQL backends). Deployment defaults in langgraph.json are not listed here.", "operationId": "admin_list_policy_grants", "parameters": [
                    {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}},
                    {"name": "agent_id", "in": "query", "required": False, "schema": {"type": "string"}},
                    {"name": "connector", "in": "query", "required": False, "schema": {"type": "string"}},
                    *admin_page,
                ], "responses": {
                    "200": {"description": "Success", "headers": admin_list_headers, "content": {"application/json": {"schema": _array_of(_ref("PolicyGrant"))}}},
                    "400": {"description": "Invalid cursor or cursor+offset", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                }},
                "post": {"tags": ["Admin"], "summary": "Create Policy Grant", "operationId": "admin_create_policy_grant", "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("PolicyGrant")}}}, "responses": {
                    "201": {"description": "Created", "content": {"application/json": {"schema": _ref("PolicyGrant")}}},
                    "400": {"description": "Invalid body", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    "409": {"description": "Policy engine not enabled", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                }},
            },
            "/admin-api/policy-grants/{id}": {
                "get": {"tags": ["Admin"], "summary": "Get Policy Grant", "operationId": "admin_get_policy_grant", "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}], "responses": {**_json_response("200", "Success", _ref("PolicyGrant")), "404": _ERR_404, "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}},
                "put": {"tags": ["Admin"], "summary": "Update Policy Grant", "operationId": "admin_update_policy_grant", "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}], "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("PolicyGrant")}}}, "responses": {**_json_response("200", "Success", _ref("PolicyGrant")), "400": {"description": "Invalid body", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}, "404": _ERR_404, "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}},
                "delete": {"tags": ["Admin"], "summary": "Delete Policy Grant", "operationId": "admin_delete_policy_grant", "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}], "responses": {"204": {"description": "Deleted"}, "404": _ERR_404, "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}},
            },
            "/admin-api/mandatory-hitl": {
                "get": {"tags": ["Admin"], "summary": "List Mandatory HITL Rules", "description": "Durable overlays that force matching tool.call allows to pending (SQL backends). Config baselines in langgraph.json are not listed.", "operationId": "admin_list_mandatory_hitl", "parameters": [
                    {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}},
                    {"name": "agent_id", "in": "query", "required": False, "schema": {"type": "string"}},
                    {"name": "connector", "in": "query", "required": False, "schema": {"type": "string"}},
                    *admin_page,
                ], "responses": {
                    "200": {"description": "Success", "headers": admin_list_headers, "content": {"application/json": {"schema": _array_of(_ref("MandatoryHITLRule"))}}},
                    "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                }},
                "post": {"tags": ["Admin"], "summary": "Create Mandatory HITL Rule", "operationId": "admin_create_mandatory_hitl", "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("MandatoryHITLRule")}}}, "responses": {
                    "201": {"description": "Created", "content": {"application/json": {"schema": _ref("MandatoryHITLRule")}}},
                    "400": {"description": "Invalid body", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    "409": {"description": "Policy engine not enabled", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                }},
            },
            "/admin-api/mandatory-hitl/{id}": {
                "get": {"tags": ["Admin"], "summary": "Get Mandatory HITL Rule", "operationId": "admin_get_mandatory_hitl", "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}], "responses": {**_json_response("200", "Success", _ref("MandatoryHITLRule")), "404": _ERR_404, "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}},
                "put": {"tags": ["Admin"], "summary": "Update Mandatory HITL Rule", "operationId": "admin_update_mandatory_hitl", "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}], "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("MandatoryHITLRule")}}}, "responses": {**_json_response("200", "Success", _ref("MandatoryHITLRule")), "400": {"description": "Invalid body", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}, "404": _ERR_404, "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}},
                "delete": {"tags": ["Admin"], "summary": "Delete Mandatory HITL Rule", "operationId": "admin_delete_mandatory_hitl", "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}], "responses": {"204": {"description": "Deleted"}, "404": _ERR_404, "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}},
            },
            "/admin-api/pending-actions": {
                "get": {"tags": ["Admin"], "summary": "List Pending Actions", "description": "Connector tool calls awaiting HITL approval (SQL backends). Approve mints a one-shot capability bound to that row's args_digest.", "operationId": "admin_list_pending_actions", "parameters": [
                    {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}},
                    {"name": "status", "in": "query", "required": False, "schema": {"type": "string"}, "description": "pending | approved | denied | consumed"},
                    {"name": "run_id", "in": "query", "required": False, "schema": {"type": "string"}},
                    {"name": "connector", "in": "query", "required": False, "schema": {"type": "string"}},
                    *admin_page,
                ], "responses": {
                    "200": {"description": "Success", "headers": admin_list_headers, "content": {"application/json": {"schema": _array_of(_ref("PendingAction"))}}},
                    "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                }},
            },
            "/admin-api/pending-actions/{id}": {
                "get": {"tags": ["Admin"], "summary": "Get Pending Action", "operationId": "admin_get_pending_action", "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}], "responses": {**_json_response("200", "Success", _ref("PendingAction")), "404": _ERR_404, "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}},
            },
            "/admin-api/pending-actions/{id}/approve": {
                "post": {"tags": ["Admin"], "summary": "Approve Pending Action", "description": "Re-evaluates policy with the stored args_digest and display map; hard deny refuses. Otherwise status becomes approved (one-shot capability for the next matching call, subject to current explicit deny). Managed approvals also bind the configured MCP target. Missing, malformed, legacy or changed bindings return 409 and require fresh submission/review. Standalone expiring decisions do not bind a managed target. Approval does not execute or retry the operation.", "operationId": "admin_approve_pending_action", "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}], "responses": {
                    "200": {"description": "Approved", "content": {"application/json": {"schema": _ref("PendingAction")}}},
                    "409": {"description": "Not pending, expired, policy denies, or managed argument/run/target binding is invalid or changed. Resubmit for fresh review; do not automatically replay tools.", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                }},
            },
            "/admin-api/pending-actions/{id}/deny": {
                "post": {"tags": ["Admin"], "summary": "Deny Pending Action", "operationId": "admin_deny_pending_action", "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}], "responses": {
                    "200": {"description": "Denied", "content": {"application/json": {"schema": _ref("PendingAction")}}},
                    "409": {"description": "Not pending", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                }},
            },
            "/admin-api/kill-switches": {
                "get": {"tags": ["Admin"], "summary": "List Kill Switches", "description": "Tenant/agent kill or pause flags (SQL backends). Active flags refuse new run creates; non-pause kills also cancel in-flight runs on activate.", "operationId": "admin_list_kill_switches", "parameters": [
                    {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}},
                    {"name": "agent_id", "in": "query", "required": False, "schema": {"type": "string"}},
                    *admin_page,
                ], "responses": {
                    "200": {"description": "Success", "headers": admin_list_headers, "content": {"application/json": {"schema": _array_of(_ref("KillSwitch"))}}},
                    "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                }},
                "post": {"tags": ["Admin"], "summary": "Create Kill Switch", "operationId": "admin_create_kill_switch", "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("KillSwitch")}}}, "responses": {
                    "201": {"description": "Created (body includes kill_switch + cancelled count)", "content": {"application/json": {"schema": {"type": "object"}}}},
                    "400": {"description": "Invalid body", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                }},
            },
            "/admin-api/kill-switches/{id}": {
                "get": {"tags": ["Admin"], "summary": "Get Kill Switch", "operationId": "admin_get_kill_switch", "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}], "responses": {**_json_response("200", "Success", _ref("KillSwitch")), "404": _ERR_404, "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}},
                "delete": {"tags": ["Admin"], "summary": "Delete Kill Switch", "operationId": "admin_delete_kill_switch", "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}], "responses": {"204": {"description": "Deleted"}, "404": _ERR_404, "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}},
            },
            "/admin-api/break-glass": {
                "get": {"tags": ["Admin"], "summary": "List Break-Glass Windows", "description": "Time-bounded policy bypass windows (SQL backends). Active windows short-circuit policy Decide for run.create / connector.session / tool.call; they do not override kill, agent authz, or admission_limits. Max duration 24h on mint.", "operationId": "admin_list_break_glass", "parameters": [
                    {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}},
                    {"name": "agent_id", "in": "query", "required": False, "schema": {"type": "string"}},
                    *admin_page,
                ], "responses": {
                    "200": {"description": "Success", "headers": admin_list_headers, "content": {"application/json": {"schema": _array_of(_ref("BreakGlassWindow"))}}},
                    "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                }},
                "post": {"tags": ["Admin"], "summary": "Mint Break-Glass Window", "operationId": "admin_create_break_glass", "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("BreakGlassWindow")}}}, "responses": {
                    "201": {"description": "Created", "content": {"application/json": {"schema": _ref("BreakGlassWindow")}}},
                    "400": {"description": "Invalid body (missing fields, expiry not in future, or duration > 24h)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                }},
            },
            "/admin-api/break-glass/{id}": {
                "get": {"tags": ["Admin"], "summary": "Get Break-Glass Window", "operationId": "admin_get_break_glass", "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}], "responses": {**_json_response("200", "Success", _ref("BreakGlassWindow")), "404": _ERR_404, "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}},
                "delete": {"tags": ["Admin"], "summary": "Revoke Break-Glass Window", "operationId": "admin_delete_break_glass", "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}], "responses": {"204": {"description": "Revoked"}, "404": _ERR_404, "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}},
            },
            "/admin-api/audit-events": {"get": {"tags": ["Admin"], "summary": "List Audit Events", "description": "Policy decisions newest-first. SQL state backends (Postgres/MySQL/SQLite); Mongo returns 501.", "operationId": "admin_list_audit_events", "parameters": [
                {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "decision", "in": "query", "required": False, "schema": {"type": "string"}, "description": "allow | deny | pending"},
                {"name": "action", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "run_id", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "agent_id", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "connector", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "tool", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "since", "in": "query", "required": False, "schema": {"type": "string", "format": "date-time"}, "description": "Inclusive lower bound on ts (RFC3339)."},
                {"name": "until", "in": "query", "required": False, "schema": {"type": "string", "format": "date-time"}, "description": "Exclusive upper bound on ts (RFC3339)."},
                *admin_page,
            ], "responses": {
                "200": {"description": "Success", "headers": admin_list_headers, "content": {"application/json": {"schema": _array_of(_ref("AuditEvent"))}}},
                "400": {"description": "Invalid cursor, cursor+offset, or since/until", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                "501": {"description": "State backend is Mongo (governance durability requires SQL)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
            }}},
            "/admin-api/connector-actions": {"get": {
                "tags": ["Admin"], "summary": "List Managed Connector Actions",
                "operationId": "admin_list_connector_actions",
                "description": "Metadata-only managed MCP tools/call evidence, newest-first by immutable created_at and action_id. SQL capability required even when recording is currently disabled. Retained rows remain readable after run pruning or recording is disabled. Admin is global; tenant/run filters select records and do not grant scoped reviewer permissions.",
                "security": [{"BearerAuth": []}, {"ApiKeyAuth": []}, {"AdminSessionAuth": []}],
                "parameters": [
                    {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}},
                    {"name": "run_id", "in": "query", "required": False, "schema": {"type": "string"}, "description": "Original reusable run ID. Inspect run_incarnation_id to distinguish retained run instances."},
                    {"name": "agent_id", "in": "query", "required": False, "schema": {"type": "string"}},
                    {"name": "connector", "in": "query", "required": False, "schema": {"type": "string"}},
                    {"name": "state", "in": "query", "required": False, "schema": {"type": "string", "enum": ["", *_CONNECTOR_ACTION_STATES]}, "description": "Empty or omitted selects all evidence states."},
                    *[copy.deepcopy(parameter) for parameter in admin_page if parameter["name"] != "cursor"],
                    {"name": "cursor", "in": "query", "required": False, "schema": {"type": "string", "maxLength": 4096}, "description": "Opaque keyset cursor from X-Next-Cursor. Mutually exclusive with offset. The same selection filters must be sent on subsequent requests."},
                ],
                "responses": {
                    "200": {"description": "Retained metadata rows; an empty array does not establish that no actions occurred.", "headers": {
                        "X-Next-Cursor": {"description": "Opaque continuation cursor, emitted only when an additional matching row exists.", "schema": {"type": "string"}},
                        "X-Runkite-Action-Evidence": {"description": "Whether this replica currently has action recording enabled. Does not describe historical coverage.", "schema": {"type": "string", "enum": ["true", "false"]}},
                    }, "content": {"application/json": {"schema": _array_of(_ref("ConnectorAction"))}}},
                    **_json_response("400", "Invalid state, invalid or oversized cursor, or cursor combined with offset", _ref("ErrorResponse")),
                    **_json_response("401", "Admin authentication required", _ref("ErrorResponse")),
                    **_json_response("403", "Admin permission required", _ref("ErrorResponse")),
                    **_json_response("500", "State backend unavailable or query failed", _ref("ErrorResponse")),
                    **_json_response("501", "Connector action history requires a supported SQL backend: Postgres, MySQL or SQLite", _ref("ErrorResponse")),
                },
            }},
            "/admin-api/connector-actions/{action_id}": {"get": {
                "tags": ["Admin"], "summary": "Get Managed Connector Action Evidence",
                "operationId": "admin_get_connector_action",
                "description": "Retained metadata and the first 200 events in ascending sequence order. run_available verifies the original non-reused database incarnation, not just the reusable run ID or timestamp. No tool execution, automatic retry, approval or credential material is exposed by this read.",
                "security": [{"BearerAuth": []}, {"ApiKeyAuth": []}, {"AdminSessionAuth": []}],
                "parameters": [
                    _path_param("action_id", "Server-assigned connector action ID, distinct from an approval ID.", fmt=""),
                    {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}, "description": "If supplied, must match the record or the response is 404."},
                    {"name": "run_id", "in": "query", "required": False, "schema": {"type": "string"}, "description": "If supplied, must match the original recorded run ID or the response is 404."},
                ],
                "responses": {
                    **_json_response("200", "Action metadata and bounded recorded timeline", _ref("AdminConnectorActionDetail")),
                    **_json_response("401", "Admin authentication required", _ref("ErrorResponse")),
                    **_json_response("403", "Admin permission required", _ref("ErrorResponse")),
                    **_json_response("404", "Action absent, pruned or outside the supplied selection filters", _ref("ErrorResponse")),
                    **_json_response("500", "State backend unavailable or query failed", _ref("ErrorResponse")),
                    **_json_response("501", "Connector action history requires a supported SQL backend: Postgres, MySQL or SQLite", _ref("ErrorResponse")),
                },
            }},
            "/admin-api/connectors": {"get": {"tags": ["Admin"], "summary": "List Connectors (admin)", "operationId": "admin_list_connectors", "responses": {**_json_response("200", "Success", _array_of(_ref("ConnectorInfo")))}}},
            "/admin-api/connectors/{name}": {"get": {"tags": ["Admin"], "summary": "Get Connector (admin)", "operationId": "admin_get_connector", "parameters": [n_param], "responses": {**_json_response("200", "Success", _ref("ConnectorInfo")), "404": _ERR_404}}},
            "/admin-api/cron": {"get": {"tags": ["Admin"], "summary": "List Cron Schedules (admin)", "operationId": "admin_list_cron", "responses": {**_json_response("200", "Success", _array_of(_ref("CronSchedule")))}}},
            "/admin-api/usage/summary": {"get": {"tags": ["Admin"], "summary": "Usage Summary", "description": "Per-day token/cost rollups from usage_events. SQL state backends only.", "operationId": "admin_usage_summary", "parameters": [
                {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "agent_id", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "from", "in": "query", "required": False, "schema": {"type": "string", "format": "date-time"}, "description": "Inclusive lower bound on event ts (RFC3339)."},
                {"name": "to", "in": "query", "required": False, "schema": {"type": "string", "format": "date-time"}, "description": "Exclusive upper bound on event ts (RFC3339)."},
            ], "responses": {
                "200": {"description": "Success", "content": {"application/json": {"schema": _array_of(_ref("UsageSummaryRow"))}}},
                "400": {"description": "Invalid from/to", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                "501": {"description": "State backend is non-SQL (usage requires Postgres/MySQL/SQLite)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
            }}},
            "/admin-api/usage/alerts": {"get": {"tags": ["Admin"], "summary": "Usage Budget Alerts", "description": "Recent budget_soft / budget_exceeded / budget_alert / budget_kill / budget_route audit rows.", "operationId": "admin_usage_alerts", "parameters": [
                {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "agent_id", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "limit", "in": "query", "required": False, "schema": {"type": "integer", "default": 50, "maximum": 200}},
            ], "responses": {
                "200": {"description": "Success", "content": {"application/json": {"schema": _array_of(_ref("AuditEvent"))}}},
                "501": {"description": "State backend is non-SQL (usage alerts require Postgres/MySQL/SQLite)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
            }}},
            "/admin-api/usage/export": {"get": {"tags": ["Admin"], "summary": "Export Usage Summary", "description": "Same rollup as /usage/summary as CSV (default) or JSON attachment.", "operationId": "admin_usage_export", "parameters": [
                {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "agent_id", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "from", "in": "query", "required": False, "schema": {"type": "string", "format": "date-time"}},
                {"name": "to", "in": "query", "required": False, "schema": {"type": "string", "format": "date-time"}},
                {"name": "format", "in": "query", "required": False, "schema": {"type": "string", "enum": ["csv", "json"]}, "description": "Defaults to csv unless Accept prefers JSON."},
            ], "responses": {
                "200": {"description": "CSV or JSON attachment", "content": {
                    "text/csv": {"schema": {"type": "string"}},
                    "application/json": {"schema": _array_of(_ref("UsageSummaryRow"))},
                }},
                "400": {"description": "Invalid from/to", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                "501": {"description": "State backend is non-SQL (usage requires Postgres/MySQL/SQLite)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
            }}},
            "/admin-api/usage/holds": {"get": {"tags": ["Admin"], "summary": "Open Usage Holds", "description": "Optimistic reservation totals for the current UTC day (open holds only).", "operationId": "admin_usage_holds", "parameters": [
                {"name": "tenant_id", "in": "query", "required": False, "schema": {"type": "string"}},
                {"name": "agent_id", "in": "query", "required": False, "schema": {"type": "string"}},
            ], "responses": {
                "200": {"description": "Success", "content": {"application/json": {"schema": _ref("UsageHoldsSummary")}}},
                "501": {"description": "State backend is non-SQL (usage holds require Postgres/MySQL/SQLite)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
            }}},
            "/admin-api/finops": {
                "get": {"tags": ["Admin"], "summary": "Get Live FinOps Config", "description": "File baseline, live SQL overlay, and merged effective finops config (pricebook/budgets/alerts/reservation/routing). SQL state backends only.", "operationId": "admin_get_finops", "responses": {
                    "200": {"description": "Success", "content": {"application/json": {"schema": _ref("AdminFinOpsView")}}},
                    "501": {"description": "State backend is non-SQL (finops overlay requires Postgres/MySQL/SQLite)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                }},
                "put": {"tags": ["Admin"], "summary": "Replace Live FinOps Overlay", "description": "Replaces the entire stored overlay document with the given partial finops.Config (full replace, not a deep merge onto the previous overlay; omit a key to remove it from the overlay). Validated server-side (rate/budget bounds, agent key shape tenant_id/agent_id, swapped-rate heuristics). Reloads the effective config on this replica immediately; siblings converge within ~15s via poll.", "operationId": "admin_put_finops", "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("FinOpsConfigPatch")}}}, "responses": {
                    "200": {"description": "Success: returns the updated view (same shape as GET)", "content": {"application/json": {"schema": _ref("AdminFinOpsView")}}},
                    "400": {"description": "Invalid JSON or a value failed validation (out-of-range rate/budget, malformed agent key, swapped input/output rate heuristic, etc.)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    "501": {"description": "State backend is non-SQL (finops overlay requires Postgres/MySQL/SQLite)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                }},
                "delete": {"tags": ["Admin"], "summary": "Clear Live FinOps Overlay", "description": "Deletes the stored overlay; effective config reverts to the file langgraph.json baseline on this replica immediately, siblings within ~15s.", "operationId": "admin_delete_finops", "responses": {
                    "204": {"description": "Cleared"},
                    "501": {"description": "State backend is non-SQL (finops overlay requires Postgres/MySQL/SQLite)", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                }},
            },
            "/admin-api/webhooks/dead-letters": {"get": {"tags": ["Admin"], "summary": "List Dead Letters", "operationId": "admin_list_dead_letters", "parameters": [{"name": "limit", "in": "query", "required": False, "schema": {"type": "integer", "default": 50}}], "responses": {**_json_response("200", "Success", _array_of(_ref("WebhookDeadLetter")))}}},
            "/admin-api/webhooks/dead-letters/{id}/redeliver": {"post": {"tags": ["Admin"], "summary": "Redeliver Dead Letter", "operationId": "admin_redeliver_dead_letter", "parameters": [dl_id], "responses": {**_json_response("200", "Success", _ref("RedeliverWebhookResponse")), "404": _ERR_404}}},
        },
    }


# ---------------------------------------------------------------------------
# INTERNAL spec builder
# ---------------------------------------------------------------------------


def _build_internal_spec() -> dict:
    r_id = _path_param("run_id", "Run ID.")
    a_id = _path_param("agent_id", "Agent ID.", fmt="")
    n_param = _path_param("name", "Connector name.", fmt="")

    t_id = _path_param("thread_id", "Thread ID.", fmt="")
    cp_id = _path_param("checkpoint_id", "Opaque checkpoint ID (may include framework namespace encoding).", fmt="")
    meta_list = {
        "type": "object",
        "required": ["checkpoint_id", "created_at"],
        "properties": {
            "checkpoint_id": {"type": "string"},
            "created_at": {"type": "string", "format": "date-time"},
            "framework": {"type": "string"},
            "size_bytes": {"type": "integer"},
            "version": {"type": "integer"},
        },
    }

    return {
        "openapi": "3.1.0",
        "info": {"title": "Runkite Internal (Runner) API", "version": "0.1.0", "description": "Runner-facing internal API. Authenticated via X-Runner-Kind + X-Runner-Token headers. Run-bound proxy routes require the original X-Runkite-Run-Incarnation from the dispatch, X-Runkite-Generation and exactly one public run identity header: X-Runkite-Run-Id or X-Runkite-Run-Id-B64 (canonical unpadded base64url of UTF-8). Unbound tenant-scoped routes accept X-Runkite-Tenant-Id or X-Runkite-Tenant-Id-B64; missing tenant means default. Do not send raw and encoded forms together. Bound routes derive the exact tenant from the assignment. Use matching proof-aware planes and runners. Missing or mismatched original record identity is rejected; never derive it from a newly looked-up run."},
        "tags": [
            {"name": "Runner", "description": "Endpoints consumed by runner processes."},
            {"name": "Store", "description": "Proxy-mode store access for runners."},
            {"name": "Vectors", "description": "Proxy-mode vector store access for runners."},
            {"name": "Checkpoints", "description": "Opaque framework checkpoint blobs (proxy mode)."},
        ],
        "security": [{"RunnerAuth": []}],
        "components": {
            "securitySchemes": {
                "RunnerAuth": {
                    "type": "apiKey",
                    "in": "header",
                    "name": "X-Runner-Token",
                    "description": "Runner authentication token. Must also include X-Runner-Kind header.",
                },
            },
            "schemas": {
                "A2ARunRequest": {
                    "type": "object",
                    "required": ["agent_id", "parent_run_id"],
                    "properties": {
                        "agent_id": {"type": "string"},
                        "thread_id": {"type": "string"},
                        "input": {"type": "object"},
                        "config": {"type": "object"},
                        "parent_run_id": {"type": "string"},
                        "on_behalf_of": {"type": "object", "description": "Optional attenuation of the authenticated parent identity. Omit to inherit. Identity and claims cannot be replaced; permissions may only narrow the parent's authority. An empty list cannot remove existing restrictions. Null is rejected."},
                        "wait": {"type": "boolean", "default": False},
                    },
                    "title": "A2ARunRequest",
                },
                "AgentSchema": {
                    "type": "object",
                    "required": ["agent_id", "input_schema", "output_schema"],
                    "properties": {
                        "agent_id": {"type": "string"},
                        "input_schema": {"type": "object"},
                        "output_schema": {"type": "object"},
                        "state_schema": {"type": "object"},
                        "config_schema": {"type": "object"},
                    },
                    "title": "AgentSchema",
                },
                "AgentSchemaReport": {
                    "type": "object",
                    "description": "Schema publication body. The path determines agent_id; a supplied body agent_id cannot select another agent. Schema fields are optional in the existing handler. Definitions can contain sensitive annotations, defaults and examples.",
                    "properties": {
                        "agent_id": {"type": "string", "description": "Ignored for identity; the path is authoritative."},
                        "input_schema": {"type": "object"},
                        "output_schema": {"type": "object"},
                        "state_schema": {"type": "object"},
                        "config_schema": {"type": "object"},
                    },
                    "title": "AgentSchemaReport",
                },
                "ConnectorDestinationPolicy": _connector_destination_schema(),
                "ConnectorInfo": {
                    "type": "object",
                    "properties": {
                        "name": {"type": "string"}, "type": {"type": "string"},
                        "destination_policy": _ref("ConnectorDestinationPolicy"),
                        "mcp": {"type": "string"}, "mcp_tools_only": {"type": "boolean", "description": "Configured tools-only MCP method profile on this replica; false or absent preserves the existing transport behavior."}, "circuit_breaker_state": {"type": "string"},
                    },
                    "title": "ConnectorInfo",
                },
                "ConnectorDetail": {
                    "type": "object",
                    "properties": {
                        "name": {"type": "string"}, "type": {"type": "string"},
                        "destination_policy": _ref("ConnectorDestinationPolicy"),
                        "mcp": {"type": "string"}, "mcp_tools_only": {"type": "boolean", "description": "Configured tools-only MCP method profile on this replica."}, "errors": {"type": "object"},
                        "tools": {"type": "object"}, "circuit_breaker_state": {"type": "string"},
                    },
                    "title": "ConnectorDetail",
                },
                "CronSchedule": {
                    "type": "object",
                    "properties": {
                        "name": {"type": "string"}, "agent_id": {"type": "string"},
                        "expression": {"type": "string"}, "timezone": {"type": "string"},
                        "enabled": {"type": "boolean"},
                        "created_at": {"type": "string", "format": "date-time"},
                        "updated_at": {"type": "string", "format": "date-time"},
                    },
                    "title": "CronSchedule",
                },
                "WebhookDeadLetter": {
                    "type": "object",
                    "properties": {
                        "id": {"type": "string"}, "url": {"type": "string"},
                        "event_type": {"type": "string"}, "run_id": {"type": "string"},
                        "payload": {"type": "object"}, "error": {"type": "string"},
                        "attempts": {"type": "integer"},
                        "failed_at": {"type": "string", "format": "date-time"},
                    },
                    "title": "WebhookDeadLetter",
                },
                "Run": {"type": "object", "properties": {"run_id": {"type": "string"}, "status": {"type": "string"}}, "title": "Run"},
                "RunWaitResponse": {"type": "object", "properties": {"run": {"$ref": "#/components/schemas/Run"}, "values": {"type": "object"}}, "title": "RunWaitResponse"},
                "ErrorResponse": {"type": "object", "properties": {"message": {"type": "string"}}, "title": "ErrorResponse"},
            },
        },
        "paths": {
            "/internal/runs/{run_id}/status": {"get": {"tags": ["Runner"], "summary": "Get Run Status", "operationId": "get_run_status", "parameters": [r_id], "responses": {**_json_response("200", "Success", {"type": "object", "properties": {"status": {"type": "string"}}}), "404": _ERR_404}}},
            "/internal/agents/{agent_id}/schema": {
                "put": {
                    "tags": ["Runner"],
                    "summary": "Report Agent Schema",
                    "description": "Replace the schema for an existing agent in the effective tenant. This retains startup publication's replacement semantics. When authenticated runner-kind context and a configured agent runner_kind are both known, they must match. No-token local mode retains its existing behavior. Publication is not code, reporter-version or readiness attestation.",
                    "operationId": "report_agent_schema",
                    "parameters": [a_id],
                    "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("AgentSchemaReport")}}},
                    "responses": {
                        "204": {"description": "Schema published"},
                        "400": {"description": "Invalid request body", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                        "401": {"description": "Missing or invalid required runner credentials", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                        "403": {"description": "Known configured runner-kind mismatch or denied runner/pool scope", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                        "404": _ERR_404,
                    },
                },
            },
            "/internal/agents/{agent_id}/schema/recover": {
                "post": {
                    "tags": ["Runner"],
                    "summary": "Recover Bootstrap Agent Schema (Unreleased)",
                    "description": "Atomically fill an existing tenant-scoped schema row only when all four stored fields are exactly {\"type\":\"object\"}. Does not insert a missing row or replace useful, annotated or partial reports. An incoming all-stub report is a no-op. A 204 response does not distinguish a recovered row from an unchanged row. Requires the optional AgentSchemaRecoveryStore extension, implemented by the four built-in stores. Older planes do not support this route; clients must not fall back to replacement PUT. Known configured runner-kind checks match startup publication. This does not establish code freshness or refresh an existing MCP session catalog.",
                    "operationId": "recover_agent_schema",
                    "parameters": [a_id],
                    "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("AgentSchemaReport")}}},
                    "responses": {
                        "204": {"description": "Recovery evaluated; bootstrap schema recovered or existing schema left unchanged"},
                        "400": {"description": "Invalid request body", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                        "401": {"description": "Missing or invalid required runner credentials", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                        "403": {"description": "Known configured runner-kind mismatch or denied runner/pool scope", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                        "404": _ERR_404,
                        "501": {"description": "State store does not implement atomic bootstrap schema recovery", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    },
                },
            },
            "/internal/connectors": {"get": {"tags": ["Runner"], "summary": "List Connectors", "operationId": "list_connectors", "responses": {**_json_response("200", "Success", _array_of(_ref("ConnectorInfo")))}}},
            "/internal/connectors/{name}": {"get": {"tags": ["Runner"], "summary": "Get Connector", "operationId": "get_connector", "parameters": [n_param], "responses": {**_json_response("200", "Success", _ref("ConnectorDetail")), "404": _ERR_404}}},
            "/internal/connectors/{name}/session": {"post": {"tags": ["Runner"], "summary": "Get Connector Session", "operationId": "get_connector_session", "parameters": [n_param], "requestBody": {"content": {"application/json": {"schema": {"type": "object", "properties": {"user_context": {"type": "object"}}}}}}, "responses": {**_json_response("200", "Success", {"type": "object"}), "404": _ERR_404, "502": {"description": "Bad Gateway", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}}},
            "/internal/connectors/{name}/mcp": {"post": {"tags": ["Runner"], "summary": "Proxy MCP Request", "description": "Proxy one unambiguous JSON-RPC request through connector policy. Unreleased mcp.tools_only limits inbound methods to initialize, notifications/initialized, ping, tools/list and tools/call. Other requests return a local JSON-RPC method-not-found error; denied notifications return HTTP 202 without forwarding. Denied proxy methods do no downstream credential work. Initialization advertises only the upstream tools capability without listChanged. Session issuance can independently acquire credentials. Tool arguments must be an object when present. Managed tool calls pin a configured target snapshot before policy evaluation. Approval for another target is not consumed; changed targets need a new pending action and fresh review, including when action capture is off. Only a pre-dispatch 401 connector_session_invalid permits capability renewal. Upstream 401 returns 502 connector_upstream_unauthorized and may follow execution; do not automatically replay.", "operationId": "proxy_mcp_request", "parameters": [n_param], "requestBody": {"required": True, "content": {"application/json": {"schema": {"type": "object"}}}}, "responses": {**_json_response("200", "Success", {"type": "object"}), "404": _ERR_404, "409": {"description": "Pinned target binding changed before dispatch. Fresh review is required; no automatic retry.", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}, "502": {"description": "Bad Gateway", "content": {"application/json": {"schema": _ref("ErrorResponse")}}}}}},
            "/internal/cron": {"get": {"tags": ["Runner"], "summary": "List Cron Schedules", "operationId": "list_cron_schedules", "responses": {**_json_response("200", "Success", _array_of(_ref("CronSchedule")))}}},
            "/internal/store/items": {
                "put": {"tags": ["Store"], "summary": "Put Store Item (internal)", "operationId": "internal_put_item", "requestBody": {"required": True, "content": {"application/json": {"schema": {"type": "object"}}}}, "responses": {"204": {"description": "Success"}}},
                "get": {"tags": ["Store"], "summary": "Get Store Item (internal)", "operationId": "internal_get_item", "parameters": [{"name": "key", "in": "query", "required": True, "schema": {"type": "string"}}], "responses": {**_json_response("200", "Success", {"type": "object"}), "404": _ERR_404}},
                "delete": {"tags": ["Store"], "summary": "Delete Store Item (internal)", "operationId": "internal_delete_item", "requestBody": {"required": True, "content": {"application/json": {"schema": {"type": "object"}}}}, "responses": {"204": {"description": "Success"}}},
            },
            "/internal/store/items/search": {"post": {"tags": ["Store"], "summary": "Search Store Items (internal)", "operationId": "internal_search_items", "requestBody": {"required": True, "content": {"application/json": {"schema": {"type": "object"}}}}, "responses": {**_json_response("200", "Success", {"type": "object"})}}},
            "/internal/store/namespaces": {"post": {"tags": ["Store"], "summary": "List Namespaces (internal)", "operationId": "internal_list_namespaces", "requestBody": {"required": True, "content": {"application/json": {"schema": {"type": "object"}}}}, "responses": {**_json_response("200", "Success", {"type": "array", "items": {"type": "array", "items": {"type": "string"}}})}}},
            "/internal/vectors/items": {
                "put": {"tags": ["Vectors"], "summary": "Upsert Vector Item (internal)", "operationId": "internal_upsert_vector", "requestBody": {"required": True, "content": {"application/json": {"schema": {"type": "object"}}}}, "responses": {"204": {"description": "Success"}}},
                "delete": {"tags": ["Vectors"], "summary": "Delete Vector Item (internal)", "operationId": "internal_delete_vector", "requestBody": {"required": True, "content": {"application/json": {"schema": {"type": "object"}}}}, "responses": {"204": {"description": "Success"}}},
            },
            "/internal/vectors/search": {"post": {"tags": ["Vectors"], "summary": "Search Vectors (internal)", "operationId": "internal_search_vectors", "requestBody": {"required": True, "content": {"application/json": {"schema": {"type": "object"}}}}, "responses": {**_json_response("200", "Success", {"type": "object"})}}},
            "/internal/webhooks/dead-letters": {"get": {"tags": ["Runner"], "summary": "List Dead Letters", "operationId": "list_dead_letters", "parameters": [{"name": "limit", "in": "query", "required": False, "schema": {"type": "integer", "default": 50}}], "responses": {**_json_response("200", "Success", _array_of(_ref("WebhookDeadLetter")))}}},
            "/internal/a2a/runs": {"post": {
                "tags": ["Runner"], "summary": "Create A2A Delegated Run",
                "description": "Create a child of the currently assigned parent. Requires exact run/generation binding, including generation zero only for an actual zero assignment. parent_run_id must match the run header. Tenant and principal come from the active assignment and frozen parent manifest; on_behalf_of can only narrow authority. Depth and breadth limits still apply. This does not provide per-worker isolation within a trusted runner kind.",
                "operationId": "create_a2a_run",
                "parameters": [
                    {"name": "X-Runkite-Generation", "in": "header", "required": True, "description": "Current parent assignment generation. Duplicate values are rejected.", "schema": {"type": "integer", "format": "int64"}},
                    {"name": "X-Runkite-Run-Id", "in": "header", "required": False, "description": "Exact parent run ID. Supply exactly one raw or encoded run identity header.", "schema": {"type": "string"}},
                    {"name": "X-Runkite-Run-Id-B64", "in": "header", "required": False, "description": "Canonical unpadded base64url of the UTF-8 parent run ID. Use instead of the raw header.", "schema": {"type": "string"}},
                ],
                "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("A2ARunRequest")}}},
                "responses": {
                    **_json_response("200", "Success", _ref("Run")),
                    "400": {"description": "Invalid body or delegation limit exceeded", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    "401": {"description": "Missing or invalid runner/run binding", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    "403": {"description": "Parent, generation, tenant or delegated authority mismatch", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                    "503": {"description": "Parent assignment lookup unavailable", "content": {"application/json": {"schema": _ref("ErrorResponse")}}},
                },
            }},
            "/internal/checkpoints/{thread_id}": {
                "get": {
                    "tags": ["Checkpoints"],
                    "summary": "List opaque checkpoints for a thread (proxy mode)",
                    "description": "Returns newest-first metadata for framework-owned opaque blobs. Requires run binding; path thread_id must match the in-flight assignment.",
                    "operationId": "internal_list_checkpoints",
                    "parameters": [
                        t_id,
                        {"name": "limit", "in": "query", "required": False, "schema": {"type": "integer", "minimum": 1, "default": 1000}},
                    ],
                    "responses": {
                        "200": {"description": "Success", "content": {"application/json": {"schema": _array_of(meta_list)}}},
                        "401": {"description": "Run binding required"},
                        "403": {"description": "thread_id does not match run binding"},
                    },
                }
            },
            "/internal/checkpoints/{thread_id}/{checkpoint_id}": {
                "put": {
                    "tags": ["Checkpoints"],
                    "summary": "Put opaque checkpoint blob (proxy mode)",
                    "description": "Stores framework-owned bytes. Soft size cap 16 MiB (413 if exceeded). checkpoint_id is opaque (may contain framework encoding such as namespace prefixes).",
                    "operationId": "internal_put_checkpoint",
                    "parameters": [
                        t_id,
                        cp_id,
                        {"name": "X-Runkite-Checkpoint-Framework", "in": "header", "required": False, "schema": {"type": "string"}},
                        {
                            "name": "If-Match",
                            "in": "header",
                            "required": False,
                            "schema": {"type": "string"},
                            "description": 'Strong numeric ETag from a prior GET/PUT. Weak (W/"…") or malformed → 400. Mismatch → 412.',
                        },
                        {
                            "name": "If-None-Match",
                            "in": "header",
                            "required": False,
                            "schema": {"type": "string"},
                            "description": "Use * for create-only. If the checkpoint_id already exists → 412. Cannot combine with If-Match.",
                        },
                    ],
                    "requestBody": {"required": True, "content": {"application/octet-stream": {"schema": {"type": "string", "format": "binary"}}}},
                    "responses": {
                        "204": {"description": "Stored", "headers": {"ETag": {"schema": {"type": "string"}, "description": "New version token"}}},
                        "401": {"description": "Run binding required"},
                        "403": {"description": "thread_id does not match run binding"},
                        "413": {"description": "Blob exceeds size cap"},
                        "412": {"description": "If-Match version mismatch, or If-None-Match:* when the id already exists"},
                        "400": {"description": 'Reserved checkpoint_id "latest"; weak/malformed If-Match; or If-Match combined with If-None-Match:*'},
                    },
                },
                "get": {
                    "tags": ["Checkpoints"],
                    "summary": "Get opaque checkpoint blob (proxy mode)",
                    "operationId": "internal_get_checkpoint",
                    "parameters": [t_id, cp_id],
                    "responses": {
                        "200": {
                            "description": "Blob",
                            "content": {"application/octet-stream": {"schema": {"type": "string", "format": "binary"}}},
                            "headers": {"ETag": {"schema": {"type": "string"}}},
                        },
                        "401": {"description": "Run binding required"},
                        "403": {"description": "thread_id does not match run binding"},
                        "404": {"description": "Not found"},
                    },
                },
                "delete": {
                    "tags": ["Checkpoints"],
                    "summary": "Delete opaque checkpoint blob (proxy mode)",
                    "operationId": "internal_delete_checkpoint",
                    "parameters": [t_id, cp_id],
                    "responses": {
                        "204": {"description": "Deleted"},
                        "401": {"description": "Run binding required"},
                        "403": {"description": "thread_id does not match run binding"},
                        "404": {"description": "Not found"},
                    },
                },
            },
            "/internal/checkpoints/{thread_id}/latest": {
                "get": {
                    "tags": ["Checkpoints"],
                    "summary": "Get latest opaque checkpoint for a namespace (proxy mode)",
                    "description": "Returns the newest blob for the thread. Optional ns selects subgraph namespace (empty = root). X-Runkite-Checkpoint-Id is path-escaped.",
                    "operationId": "internal_get_latest_checkpoint",
                    "parameters": [
                        t_id,
                        {
                            "name": "ns",
                            "in": "query",
                            "required": False,
                            "schema": {"type": "string"},
                            "description": "Checkpoint namespace; empty/absent = root graph",
                        },
                    ],
                    "responses": {
                        "200": {
                            "description": "Blob",
                            "headers": {
                                "ETag": {"schema": {"type": "string"}},
                                "X-Runkite-Checkpoint-Id": {
                                    "schema": {"type": "string"},
                                    "description": "Path-escaped checkpoint_id",
                                },
                            },
                            "content": {"application/octet-stream": {"schema": {"type": "string", "format": "binary"}}},
                        },
                        "401": {"description": "Run binding required"},
                        "403": {"description": "thread_id does not match run binding"},
                        "404": {"description": "Not found"},
                    },
                }
            },
        },
    }


# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------


def _count_ops(spec: dict) -> int:
    count = 0
    for path_item in spec.get("paths", {}).values():
        for method in ("get", "put", "post", "delete", "patch", "head", "options", "trace"):
            if method in path_item:
                count += 1
    return count


def _strip_id_formats(value) -> None:
    if isinstance(value, dict):
        if value.get("format") == "uuid":
            value.pop("format")
        for nested in value.values():
            _strip_id_formats(nested)
    elif isinstance(value, list):
        for nested in value:
            _strip_id_formats(nested)


def _normalize_resource_ids(value) -> None:
    """Run/thread identifiers are custom strings, not restricted to UUIDs."""
    identifiers = {"thread_id", "run_id", "parent_run_id", "root_run_id"}
    if isinstance(value, dict):
        properties = value.get("properties", {})
        for name, schema in properties.items():
            if name in identifiers and isinstance(schema, dict):
                _strip_id_formats(schema)
                sentence = "Custom string identifier; new run/thread IDs must not be '.' or '..'."
                current = schema.get("description", "").replace(chr(0x2014), ";")
                if sentence not in current:
                    current = (current + " " + sentence).strip()
                extra = "New run IDs also reject control characters and leading/trailing whitespace; Unicode is supported."
                if name == "run_id" and extra not in current:
                    current = (current + " " + extra).strip()
                schema["description"] = current
        if value.get("in") == "path" and value.get("name") in identifiers:
            value.get("schema", {}).pop("format", None)
        for nested in value.values():
            _normalize_resource_ids(nested)
    elif isinstance(value, list):
        for nested in value:
            _normalize_resource_ids(nested)


def _write_spec(spec: dict, path: Path) -> int:
    spec["info"]["license"] = {
        "name": "Apache License, Version 2.0",
        "url": "https://www.apache.org/licenses/LICENSE-2.0",
    }
    if path.name == "openapi.json":
        # The standalone public download must carry the upstream MIT notice,
        # even when no repository or release archive accompanies it.
        spec["x-third-party-notices"] = [{
            "name": "Agent Protocol API definitions",
            "source": "https://github.com/langchain-ai/agent-protocol",
            "license": "MIT",
            "notice": (SPEC_DIR / "third-party" / "agent-protocol-MIT.txt").read_text(),
        }]
    _normalize_resource_ids(spec)
    path.parent.mkdir(parents=True, exist_ok=True)
    text = json.dumps(spec, indent=2, ensure_ascii=False) + "\n"
    path.write_text(text)
    return _count_ops(spec)


def _add_credential_health(spec: dict) -> None:
    """Transient, metadata-only lease reads are separate from durable records."""
    schemas = spec["components"]["schemas"]

    def obj(properties, description):
        return {"type": "object", "additionalProperties": False,
                "required": list(properties), "properties": properties,
                "description": description}

    def states(values):
        return {"type": "string", "enum": values.split()}

    nullable_revision = {"type": ["string", "null"], "minLength": 1, "maxLength": 128}
    schemas["CredentialBindingRegistrationEvidence"] = obj({
        "state": states("current superseded retired_only unregistered inconsistent"),
        "recorded_revision_registered": {"type": "boolean"},
        "active_revision": nullable_revision,
    }, "Registration on this serving replica only. Matching configuration does not prove credentials work or fleet convergence. A missing or retired binding does not prove revocation.")
    schemas["CredentialProviderReferenceEvidence"] = obj({
        "kind": states("vault_database unreported"), "revision": nullable_revision,
    }, "Opaque reference for the exact locally registered historical binding. Never a provider URL, namespace, mount, role, credential path or token-file reference. Custom providers remain unreported.")
    schemas["CredentialRecordedTTLEvidence"] = obj({
        "state": states("not_established within_recorded_ttl elapsed"),
    }, "Comparison with the recorded expiry, not a live provider lookup. Elapsed TTL neither changes lifecycle state nor confirms revocation.")
    schemas["CredentialRevocationEvidence"] = obj({
        "state": states("not_requested cleanup_requested intent_recorded unconfirmed provider_confirmed_revoked provider_confirmed_absent not_issued unknown"),
    }, "Evidence from the exact recorded lifecycle state and reason pair. Saved intent is not proof a provider request was sent; confirmed absent and confirmed revoke remain distinct historical outcomes.")
    schemas["CredentialAccessVerificationEvidence"] = obj({
        "state": {"type": "string", "const": "unverified"},
        "reason_code": {"type": "string", "const": "no_scoped_check_recorded"},
        "checked_at": {"type": "null"}, "valid_until": {"type": "null"},
    }, "No exact downstream target, credential generation, grant and permissions were verified by this metadata read. No supported access probe is implemented in this slice.")
    schemas["CredentialHealthEvidence"] = obj({
        "schema_version": {"type": "integer", "const": 1},
        "evaluated_at": {"type": "string", "format": "date-time"},
        "scope": {"type": "string", "const": "serving_replica"},
        "binding_registration": _ref("CredentialBindingRegistrationEvidence"),
        "provider_reference": _ref("CredentialProviderReferenceEvidence"),
        "recorded_ttl": _ref("CredentialRecordedTTLEvidence"),
        "revocation": _ref("CredentialRevocationEvidence"),
        "access_verification": _ref("CredentialAccessVerificationEvidence"),
    }, "Versioned transient projection for registered database lease metadata. Evaluated at is page projection time, not provider-check time. Reads call no credential providers or authority checker and mutate no lease records. KV, OAuth, IdP, Admin/runner and model-provider credentials are outside this view.")
    view = copy.deepcopy(schemas["CredentialLease"])
    view["properties"]["health"] = _ref("CredentialHealthEvidence")
    view["required"].append("health")
    view["description"] = "Safe durable lifecycle metadata plus transient serving-replica evidence. Metadata updated_at and version are store/CAS observations, not provider verification time or credential generation. use_started_at records consumer invocation intent, not successful access."
    schemas["CredentialLeaseView"] = view
    for prefix in ("/admin-api", "/review-api"):
        for suffix, many in (("", True), ("/{id}", False)):
            op = spec["paths"][prefix + "/credential-leases" + suffix]["get"]
            shape = {"type": "array", "maxItems": 100, "items": _ref("CredentialLeaseView")} if many else _ref("CredentialLeaseView")
            op["responses"]["200"]["content"]["application/json"]["schema"] = shape
            op["description"] = op.get("description", "") + " Metadata-only read. Does not issue, renew, revoke or look up a provider lease, read provider token files, test downstream access or mutate lifecycle records. Access verification remains unverified."


def _add_provider_verification(spec: dict) -> None:
    schemas = spec["components"]["schemas"]

    def obj(properties, description):
        return {"type": "object", "additionalProperties": False, "required": list(properties),
                "properties": properties, "description": description}

    text = {"type": "string", "minLength": 1, "maxLength": 128}
    stamp = {"type": "string", "format": "date-time"}
    nullable_stamp = {"anyOf": [stamp, {"type": "null"}]}
    capability = {"type": "string", "enum": ["not_observed", "reported_present", "reported_missing"]}
    schemas["ProviderCheckAvailability"] = obj({
        "schema_version": {"type": "integer", "const": 1},
        "state": {"type": "string", "enum": ["available", "disabled", "unregistered", "inconsistent"]},
        "profile_revision": {"type": ["string", "null"], "minLength": 1, "maxLength": 128},
        "can_check": {"type": "boolean"},
    }, "Pure serving-replica registration and strict verified Admin authority. No token files, clients, providers or audits are accessed to construct availability. Omitted from Review.")
    view = copy.deepcopy(schemas["CredentialLeaseView"])
    view["properties"]["provider_check"] = _ref("ProviderCheckAvailability")
    view["required"].append("provider_check")
    schemas["AdminCredentialLeaseView"] = view
    for suffix, many in (("", True), ("/{id}", False)):
        response = spec["paths"]["/admin-api/credential-leases" + suffix]["get"]["responses"]["200"]["content"]["application/json"]
        response["schema"] = {"type": "array", "maxItems": 100, "items": _ref("AdminCredentialLeaseView")} if many else _ref("AdminCredentialLeaseView")
    schemas["ProviderCheckCapabilities"] = obj({name: copy.deepcopy(capability) for name in ("issue", "lease_lookup", "renew", "revoke")}, "Reported fixed path capabilities only. Parameter constraints are not evaluated and no lifecycle operation is executed.")
    receipt = {name: copy.deepcopy(text) for name in ("check_id", "snapshot_id", "tenant_id", "lease_ref", "binding_revision", "profile_revision", "reason_code")}
    for name in ("check_id", "snapshot_id"):
        receipt[name]["format"] = "uuid"
    receipt.update({
        "schema_version": {"type": "integer", "const": 1},
        "scope": {"type": "string", "const": "historical_serving_replica"},
        "started_at": stamp, "completed_at": nullable_stamp, "evidence_expires_at": nullable_stamp,
        "self_lookup": {"type": "string", "enum": ["not_checked", "accepted", "denied", "unavailable", "malformed", "limited_use", "unsupported_token"]},
        "capabilities": _ref("ProviderCheckCapabilities"),
        "database_access": {"type": "string", "const": "unverified"},
        "applicability": {"type": "string", "enum": ["snapshot", "superseded", "expired"]},
    })
    schemas["ProviderCheckReceipt"] = obj(receipt, "Immutable observation of one captured Vault management token and exact registered profile. The random snapshot ID identifies this check, not a durable token generation. Expiry bounds evidence age, not future access. No token, accessor, policies, paths, URLs, handles or diagnostics are returned. No current downstream database access is established.")
    schemas["ProviderCheckRequest"] = obj({
        "schema_version": {"type": "integer", "const": 1},
        "expected_binding_revision": copy.deepcopy(text), "expected_profile_revision": copy.deepcopy(text),
    }, "Existing tenant-owned lease only. The server resolves its exact retained binding. No URL, token, path, scope, namespace or consumer override is accepted. Duplicate JSON members are rejected.")
    response = obj({
        "schema_version": {"type": "integer", "const": 1},
        "receipt": {"anyOf": [_ref("ProviderCheckReceipt"), {"type": "null"}]},
        "audit_state": {"type": "string", "enum": ["not_started", "recorded", "unconfirmed"]},
        "serving_context": {"type": "string", "enum": ["unchanged", "superseded"]},
        "reason_code": {"type": ["string", "null"], "maxLength": 128},
        "message": {"type": "string"},
    }, "Explicit check response, including partial observations. HTTP 503 with a receipt may describe external work that ran before result audit failed. Do not automatically retry after a lost acknowledgement.")
    response["required"].remove("message")
    schemas["ProviderCheckResponse"] = response
    op = {
        "tags": ["Admin"], "operationId": "admin_check_credential_provider",
        "summary": "Explicitly inspect the exact registered Vault management-token snapshot",
        "description": "Requires explicit verified Admin even in open/legacy mode and an operator-enabled HTTPS destination profile with an unlimited-use token contract. Required audit intent precedes token resolution/network. Fixed self-lookup and capabilities-self only; no issuance, renewal, revocation, lease lookup or database operation is requested. Authenticated requests may consume limited token uses if the configured contract is wrong. One check per binding and four globally in flight per replica, 60-second binding cooldown including failures, 10-second total provider deadline, 64 KiB per response and no retries. Review has no trigger or provider-check projection. Existing lease lifecycle metadata is unchanged.",
        "security": [{"BearerAuth": []}, {"ApiKeyAuth": []}, {"AdminSessionAuth": [], "AdminCSRF": []}],
        "parameters": [_path_param("id", "Tenant-owned opaque lease reference, never a provider handle.", fmt=""), {"in": "query", "name": "tenant_id", "required": True, "schema": {"type": "string", "minLength": 1}}],
        "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("ProviderCheckRequest")}}},
        "responses": {"400": {"description": "Invalid or oversized check request."}, "401": {"description": "Authentication required."}, "403": {"description": "Explicit verified Admin or cookie CSRF required."}, "404": _ERR_404, "501": {"description": "Credential lifecycle not configured."}},
    }
    for code, description in (("200", "Historical complete or partial observation, not database verification"), ("409", "Binding/profile precondition changed or concurrency limit reached"), ("429", "Binding cooldown; no automatic retry"), ("503", "Unavailable or audit unconfirmed; inspect any receipt before retrying")):
        op["responses"].update(_json_response(code, description, _ref("ProviderCheckResponse")))
    op["responses"]["429"]["headers"] = {"Retry-After": {"schema": {"type": "string", "const": "60"}}}
    spec["paths"]["/admin-api/credential-leases/{id}/check-provider"] = {"post": op}


def _add_security_completion(spec: dict) -> None:
    """Approval authority and metadata lifecycle contracts available from v0.7.0."""
    schemas = spec["components"]["schemas"]
    stamp = {"type": "string", "format": "date-time"}
    text = {"type": "string"}
    revision = lambda prefix: {"type": "string", "pattern": f"^{prefix}-[0-9a-f]{{64}}$", "minLength": len(prefix) + 65, "maxLength": len(prefix) + 65}
    target = revision("target-v[12345]")
    target.update(minLength=74, maxLength=74)
    policy = revision("policy-v1")
    tool = {"type": "string", "pattern": "^(?:|tool-v1-[0-9a-f]{64})$", "maxLength": 72, "description": "Optional actual MCP tool contract digest. Empty means no pinned schema, never a wildcard. Does not attest remote implementation."}
    schemas["PendingActionApproval"] = {"type": "object", "additionalProperties": False, "required": ["pending_action_id", "reviewer_identity", "reviewed_at"], "properties": {"pending_action_id": text, "reviewer_identity": {"type": "string", "description": "Exact authenticated identity, without case normalization. Empty only in legacy default-one local mode."}, "reviewed_at": stamp}}
    pending = schemas["PendingAction"]
    pending["additionalProperties"] = False
    pending["properties"].update({
        "target_revision": target, "policy_revision": policy, "tool_revision": tool,
        "requester_identity": {"type": "string", "description": "Immutable durable managed-run principal or authenticated standalone requester."},
        "required_approvals": {"type": "integer", "minimum": 1, "maximum": 5, "default": 1},
        "exclude_requester": {"type": "boolean"}, "approval_count": {"type": "integer", "minimum": 0},
        "approvals": {"type": "array", "maxItems": 5, "items": _ref("PendingActionApproval"), "description": "Retained exact reviewer history on detail. Lists provide a derived approval_count."},
    })
    pending["required"] = ["id", "run_id", "required_approvals", "approval_count", "generation", "tenant_id", "agent_id", "connector", "tool", "status", "created_at", "updated_at"]
    pending["description"] = "Immutable held operation and quorum plan. Approve records one vote and may return pending until quorum. Historical managed missing revisions require fresh submission; standalone plan changes require fresh review. No tool executes during review."
    action = schemas["ConnectorAction"]["properties"]
    action.update({"export_sink_id": {"type": "string", "maxLength": 64, "description": "Immutable effective destination identity. Current HTTP exporter derives SHA-256(name, exact URL, envelope schema); endpoint and HMAC key are excluded from this response."}, "target_revision": target, "policy_revision": policy, "tool_revision": tool})
    owner = {name: copy.deepcopy(text) for name in ("tenant_id", "run_id", "run_incarnation_id", "action_id", "consumer_id")}
    owner["generation"] = {"type": "integer", "format": "int64", "minimum": 1}
    schemas["CredentialLeaseOwner"] = {"type": "object", "additionalProperties": False, "required": list(owner), "properties": owner}
    lease = {name: copy.deepcopy(text) for name in ("lease_ref", "binding_id", "binding_revision", "reason_code")}
    lease["lease_ref"].update(pattern="^cred-[0-9a-f]{56}$", minLength=61, maxLength=61)
    lease.update({"owner": _ref("CredentialLeaseOwner"), "state": {"type": "string", "enum": ["issuance_intent", "active", "issuance_unknown", "not_issued", "renewal_intent", "renewal_unknown", "revocation_intent", "revocation_unknown", "revoked"]}, "version": {"type": "integer", "format": "int64"}, "granted_ttl_seconds": {"type": "integer", "format": "int64"}, "renewable": {"type": "boolean"}, "cleanup_requested": {"type": "boolean"}})
    for name in ("created_at", "updated_at", "operation_deadline", "expires_at", "use_started_at"):
        lease[name] = copy.deepcopy(stamp)
    schemas["CredentialLease"] = {"type": "object", "additionalProperties": False, "properties": lease, "required": [name for name in lease if name not in {"reason_code", "use_started_at"}], "description": "Metadata only. No database credential, workload token or protected/raw provider lease handle. Unknown states do not establish absence or revocation. Actual grant TTL bounds a consumer callback; no automatic renewal."}
    envelope = {"schema": {"type": "string", "const": "runkite.action-event.v1"}, "delivery_id": text, "sink_id": text, "action": _ref("ConnectorAction"), "event": _ref("ConnectorActionEvent")}
    schemas["ActionDeliveryPayload"] = {"type": "object", "additionalProperties": False, "required": list(envelope), "properties": envelope, "description": "Typed metadata envelope, bounded to 64 KiB in storage. At-least-once receivers deduplicate delivery_id and order by action/event sequence. Never a tool execution request."}
    delivery = {name: copy.deepcopy(text) for name in ("id", "sink_id", "tenant_id", "action_id", "last_reason_code")}
    delivery.update({"sequence": {"type": "integer", "format": "int64"}, "payload": _ref("ActionDeliveryPayload"), "attempts": {"type": "integer", "minimum": 0}, "status": {"type": "string", "enum": ["pending", "delivered", "dead_letter"]}})
    for name in ("available_at", "created_at", "updated_at", "claim_until"):
        delivery[name] = copy.deepcopy(stamp)
    schemas["ActionDelivery"] = {"type": "object", "additionalProperties": False, "properties": delivery, "required": [name for name in delivery if name not in {"claim_until", "last_reason_code"}], "description": "Retained action-event delivery metadata. Claim-token authority is private. Retrying a dead letter resends the same evidence ID and never executes or retries a tool."}
    schemes = spec["components"]["securitySchemes"]
    schemes["AdminCSRF"] = {"type": "apiKey", "in": "header", "name": "X-CSRF-Token", "description": "Synchronizer token required for Admin-cookie mutations."}
    read_auth = [{"BearerAuth": []}, {"ApiKeyAuth": []}, {"AdminSessionAuth": []}]
    write_auth = [{"BearerAuth": []}, {"ApiKeyAuth": []}, {"AdminSessionAuth": [], "AdminCSRF": []}]
    tenant_param = {"name": "tenant_id", "in": "query", "required": True, "schema": {"type": "string", "minLength": 1}, "description": "Explicit tenant. Admin authority remains deployment-wide; this route requires a selected tenant."}
    def add(method, path, name, summary, schema, params, mutate=False):
        operation = {"tags": ["Admin"], "operationId": name, "summary": summary, "security": copy.deepcopy(write_auth if mutate else read_auth), "parameters": params, "responses": {**_json_response("200", "Recorded operation or metadata", schema), "400": {"description": "Missing explicit tenant, invalid filters/pagination or nonempty operation body."}, "401": {"description": "Admin authentication required."}, "403": {"description": "Admin authority or cookie CSRF required."}, "404": _ERR_404, "409": _ERR_409, "501": {"description": "Required SQL capability or credential lifecycle configuration unavailable."}, "503": {"description": "Credential metadata or lifecycle provider operation unavailable/unconfirmed."}}}
        if mutate:
            operation["description"] = "Accepts an empty body or {} only. Tenant and authority cannot be supplied in the body. Inspect current metadata after an unconfirmed response; do not automatically replay effects."
        spec["paths"].setdefault(path, {})[method] = operation
        return operation
    page = [{"name": "limit", "in": "query", "schema": {"type": "integer", "minimum": 1, "maximum": 100, "default": 50}}, {"name": "offset", "in": "query", "schema": {"type": "integer", "minimum": 0, "maximum": 10000, "default": 0}}]
    filters = [{"name": "status", "in": "query", "schema": delivery["status"]}, {"name": "sink_id", "in": "query", "schema": text}]
    op = add("get", "/admin-api/action-deliveries", "admin_list_action_deliveries", "List selected tenant's action evidence deliveries", _array_of(_ref("ActionDelivery")), [tenant_param] + page + filters)
    op["description"] = "Bounded offset paging, without a cursor or stable-page guarantee during updates. Retained metadata and typed evidence payload; no claim tokens."
    op = add("post", "/admin-api/action-deliveries/{id}/retry", "admin_retry_action_delivery", "Queue a dead-letter evidence delivery without retrying its tool", {"type": "object", "required": ["status", "message"], "additionalProperties": False, "properties": {"status": {"type": "string", "const": "pending"}, "message": text}}, [_path_param("id", "Stable evidence delivery ID.", fmt=""), tenant_param], True)
    op["description"] += " Only dead_letter can be queued; ID, payload and cumulative attempts are retained."
    add("get", "/admin-api/credential-leases", "admin_list_credential_leases", "List at most 100 selected-tenant credential metadata records", {"type": "array", "maxItems": 100, "items": _ref("CredentialLease")}, [tenant_param])
    lease_id = _path_param("id", "Opaque lease_ref, never a provider cleanup handle.", fmt="")
    add("get", "/admin-api/credential-leases/{id}", "admin_get_credential_lease", "Read one selected-tenant lease lifecycle", _ref("CredentialLease"), [lease_id, tenant_param])
    op_param = {"name": "operation", "in": "path", "required": True, "schema": {"type": "string", "enum": ["renew", "revoke"]}}
    op = add("post", "/admin-api/credential-leases/{id}/{operation}", "admin_mutate_credential_lease", "Renew current-owner authority or request exact-lease revocation", _ref("CredentialLease"), [lease_id, op_param, tenant_param], True)
    op["description"] += " Uses only the stored original owner and registered provider. Renewal cannot extend an already released callback. Revocation does not undo completed business effects."
    approve = spec["paths"]["/admin-api/pending-actions/{id}/approve"]["post"]
    approve["description"] = "Record one exact authenticated reviewer vote after rechecking current policy and immutable operation/plan/revision bindings. HTTP 200 can return pending until quorum. Requester exclusion and distinct identities are enforced. Missing or obsolete managed authority and changed standalone review plans require fresh submission. This does not execute a tool."
    approve["responses"]["200"]["description"] = "Review recorded; inspect status and approval_count/required_approvals"


def _add_review_spec(spec: dict) -> None:
    """Keep tenant review separate from the deployment-wide Admin contract."""
    spec["info"]["description"] += (
        " The separate /review-api surface requires primary authentication, an explicit "
        "identity and tenant, and governance:read or governance:approve. It never grants "
        "global Admin or conversation access. Available from v0.7.0."
    )
    spec["tags"].append({"name": "Review", "description": "Authenticated-tenant approval and metadata evidence."})
    schemes = spec["components"]["securitySchemes"]
    schemes.update({
        "ReviewBearerAuth": {"type": "http", "scheme": "bearer", "description": "Primary API key or JWT with explicit identity/tenant and governance:read or governance:approve. auth.admin_keys is not accepted."},
        "ReviewApiKeyAuth": {"type": "apiKey", "in": "header", "name": "X-API-Key", "description": "Primary API key with scoped review permission; no empty-permission fallback."},
        "ReviewSessionAuth": {"type": "apiKey", "in": "cookie", "name": "runkite_review_session", "description": "Separate httpOnly tenant Review cookie, at most 15 minutes absolute lifetime. Never an Admin session."},
        "ReviewCSRF": {"type": "apiKey", "in": "header", "name": "X-CSRF-Token", "description": "Required with cookie authentication on review mutations."},
    })
    schemas = spec["components"]["schemas"]
    session_fields = {
        "authenticated": {"type": "boolean"}, "auth_required": {"type": "boolean", "const": True},
        "configured": {"type": "boolean"}, "identity": {"type": "string"}, "tenant_id": {"type": "string"},
        "can_read": {"type": "boolean"}, "can_approve": {"type": "boolean"}, "csrf_token": {"type": "string"},
        "expires_at": {"type": ["string", "null"], "format": "date-time", "description": "Absolute cookie-session expiry; null when unauthenticated or inspecting a bearer credential."},
    }
    schemas["ReviewSessionStatus"] = {"type": "object", "additionalProperties": False, "properties": session_fields, "required": list(session_fields)}
    pending = copy.deepcopy(schemas["PendingAction"])
    pending.get("properties", {}).pop("reason", None)
    pending["additionalProperties"] = False
    pending["description"] = "Scoped approval metadata. Free-form reason is excluded. Only an approver receives the existing capped/redacted args display. Read-only evidence permission receives no args."
    pending["required"] = ["id", "run_id", "required_approvals", "approval_count", "generation", "tenant_id", "agent_id", "connector", "tool", "status", "created_at", "updated_at"]
    schemas["ReviewPendingAction"] = pending
    schemas["ReviewConnectorActionDetail"] = {
        "type": "object", "additionalProperties": False, "required": ["action", "events"],
        "properties": {"action": _ref("ConnectorAction"), "events": _array_of(_ref("ConnectorActionEvent")), "events_truncated": {"type": "boolean"}},
        "description": "Metadata only. No conversation payload or privileged run-navigation capability. At most 200 ordered events, with explicit truncation.",
    }
    read_auth = [{"ReviewBearerAuth": []}, {"ReviewApiKeyAuth": []}, {"ReviewSessionAuth": []}]
    write_auth = [{"ReviewBearerAuth": []}, {"ReviewApiKeyAuth": []}, {"ReviewSessionAuth": [], "ReviewCSRF": []}]
    errors = {
        "400": {"description": "Invalid filter, cursor, limit or decision body."},
        "401": {"description": "Invalid/missing credentials or expired review session."},
        "403": {"description": "Missing review permission, explicit identity/tenant, CSRF or attempted tenant override."},
        "404": {"description": "Resource missing or not in the authenticated tenant."},
        "409": {"description": "Approval binding/status/expiry or current policy prevents the operation."},
        "501": {"description": "Review evidence and approvals require SQL capability."},
        "503": {"description": "Required authentication/session storage or durable audit unavailable."},
    }
    def operation(method: str, path: str, name: str, summary: str, schema: dict, parameters=(), mutation=False):
        responses = _json_response("200", "OK", schema)
        responses.update(copy.deepcopy(errors))
        out = {"tags": ["Review"], "operationId": name, "summary": summary,
               "description": "Tenant is fixed by verified primary identity. Request headers, filters and IDs cannot widen it. Responses are not cacheable.",
               "security": copy.deepcopy(write_auth if mutation else read_auth), "responses": responses}
        if parameters:
            out["parameters"] = list(parameters)
        spec["paths"].setdefault(path, {})[method] = out
        return out
    page = [
        {"name": "limit", "in": "query", "schema": {"type": "integer", "default": 50, "minimum": 1, "maximum": 100}},
        {"name": "cursor", "in": "query", "schema": {"type": "string", "maxLength": 4096}, "description": "Opaque X-Next-Cursor value; mutually exclusive with offset."},
        {"name": "offset", "in": "query", "schema": {"type": "integer", "minimum": 0, "default": 0}},
    ]
    def query(name: str):
        return {"name": name, "in": "query", "schema": {"type": "string"}}
    for collection, component, filters in (
        ("pending-actions", "ReviewPendingAction", ["status", "run_id", "connector"]),
        ("connector-actions", "ConnectorAction", ["state", "run_id", "agent_id", "connector"]),
    ):
        op = operation("get", "/review-api/" + collection, "review_list_" + collection.replace("-", "_"),
                       "List own tenant's " + collection, _array_of(_ref(component)), page + [query(f) for f in filters])
        op["responses"]["200"]["headers"] = {"X-Next-Cursor": {"schema": {"type": "string"}, "description": "Present only when a lookahead row establishes another page."}}
    id_param = [_path_param("id", "Opaque pending approval ID, not a connector action ID.", fmt="")]
    operation("get", "/review-api/pending-actions/{id}", "review_get_pending_action", "Read an own-tenant approval", _ref("ReviewPendingAction"), id_param)
    for decision in ("approve", "deny"):
        op = operation("post", "/review-api/pending-actions/{id}/" + decision, "review_" + decision + "_pending_action",
                       decision.title() + " an own-tenant pending action", _ref("ReviewPendingAction"), id_param, mutation=True)
        op["description"] += " Requires governance:approve. Accepts an empty body or {} only; authority and tenant cannot be supplied. Existing hard-deny, argument/incarnation, expiry and one-shot checks remain in force. Managed approval also checks the configured MCP target; invalid, legacy or changed bindings return 409 and require fresh submission/review. Standalone expiring decisions keep their own namespace. Approval records one vote and can remain pending until quorum. Policy/tool revision drift and changed standalone review plans require fresh review. Approval does not execute the tool."
    operation("get", "/review-api/connector-actions/{action_id}", "review_get_connector_action", "Read own-tenant action metadata and events", _ref("ReviewConnectorActionDetail"), [_path_param("action_id", "Connector action UUID.")])
    operation("get", "/review-api/credential-leases", "review_list_credential_leases", "Read at most 100 own-tenant lease metadata records", {"type": "array", "maxItems": 100, "items": _ref("CredentialLease")})
    operation("get", "/review-api/credential-leases/{id}", "review_get_credential_lease", "Read own-tenant credential lifecycle metadata", _ref("CredentialLease"), [_path_param("id", "Opaque lease_ref, never a provider handle.", fmt="")])
    status = operation("get", "/review-api/session", "review_session_status", "Inspect Review session or optional primary bearer", _ref("ReviewSessionStatus"))
    status["security"] = [{}] + copy.deepcopy(read_auth)
    status["description"] = "Public bootstrap returns authenticated=false without a valid Review cookie. No provider reports configured=false. Optional bearer inspection authenticates only through the primary provider. Never exposes forwarded claims or credentials."
    login = operation("post", "/review-api/session", "review_create_session", "Create a separate tenant Review session", _ref("ReviewSessionStatus"))
    login["security"] = [{}, {"ReviewBearerAuth": []}, {"ReviewApiKeyAuth": []}]
    login["description"] = "Exchange a primary credential for attenuated Review authority. Body credential or Authorization/X-API-Key is accepted. Explicit identity, tenant and review permission are mandatory even when strict_permissions is false. Separate cookie/storage namespace, fixed absolute expiry at most 15 minutes. No provider fails closed."
    login["requestBody"] = {"required": False, "content": {"application/json": {"schema": {"type": "object", "properties": {"credential": {"type": "string", "writeOnly": True}}, "additionalProperties": False}}}}
    login["responses"]["200"]["headers"] = {"Set-Cookie": {"schema": {"type": "string"}, "description": "runkite_review_session; Path=/review-api; HttpOnly; SameSite=Lax; Secure under HTTPS."}}
    login["responses"]["429"] = {"description": "Shared login rate limit exceeded."}
    logout = operation("delete", "/review-api/session", "review_delete_session", "Revoke the current Review browser session", _ref("ReviewSessionStatus"), mutation=True)
    logout["responses"].pop("200")
    logout["responses"]["204"] = {"description": "Review cookie session revoked; bearer-only requests with no cookie are a no-op and do not revoke the API key/JWT."}
    logout["description"] += " Cookie logout needs CSRF. Mixed bearer plus browser cookie is rejected rather than falsely confirming browser revocation. Failed store deletion returns503 and leaves logout unconfirmed."


# ---------------------------------------------------------------------------
# Identity and usage follow-up contracts
# ---------------------------------------------------------------------------


def _add_identity_and_usage(spec: dict, internal: bool = False) -> None:
    schemas = spec.setdefault("components", {}).setdefault("schemas", {})
    text = {"type": "string", "maxLength": 1024}
    stamp = {"type": "string", "format": "date-time"}
    schemas["IdentityProvenance"] = {
        "type": "object", "additionalProperties": False,
        "required": ["issuer", "subject", "audience", "expires_at"],
        "properties": {
            "issuer": text, "subject": text, "audience": text,
            "expires_at": stamp,
            "issuer_asserted_actors": {"type": "array", "maxItems": 4, "items": {
                "type": "object", "additionalProperties": False, "required": ["subject"],
                "properties": {"subject": text, "issuer": text},
            }},
        },
        "description": "Bounded claims captured after strict admission JWT validation. Actor entries are assertions by that issuer, not proof of actor key possession. No bearer values or arbitrary claims.",
    }
    schemas["WorkloadProvenance"] = {
        "type": "object", "additionalProperties": False,
        "required": ["uri", "key_sha256", "not_after"],
        "properties": {"uri": text, "key_sha256": {"type": "string", "pattern": "^[0-9a-f]{64}$"}, "not_after": stamp},
        "description": "Public facts from the verified certificate bound to this dispatch. Not accepted from client headers or JSON.",
    }
    schemas["DelegationContract"] = {
        "type": "object", "additionalProperties": False,
        "required": ["scopes", "max_ttl_seconds"],
        "properties": {
            "audiences": {"type": "array", "items": text, "maxItems": 16},
            "resources": {"type": "array", "items": text, "maxItems": 16},
            "scopes": {"type": "array", "items": text, "maxItems": 32},
            "configured_actor": text,
            "max_ttl_seconds": {"type": "integer", "minimum": 1, "maximum": 86400},
        },
        "description": "Registered exchange intent. Does not establish that an exchange or downstream operation ran, or that the configured actor possessed a key.",
    }
    if "RunManifestPrincipal" in schemas:
        schemas["RunManifestPrincipal"]["properties"]["identity_provenance"] = _ref("IdentityProvenance")
    if "ConnectorAction" in schemas:
        schemas["ConnectorAction"]["properties"].update({
            "identity_provenance": _ref("IdentityProvenance"),
            "workload_identity": _ref("WorkloadProvenance"),
            "delegation_contract": _ref("DelegationContract"),
            "vault_issue_request_id": {"type": "string", "format": "uuid"},
        })
        schemas["ConnectorActionEvent"]["properties"]["vault_issue_request_id"] = {"type": "string", "format": "uuid"}
    if "CredentialLease" in schemas:
        schemas["CredentialLease"]["properties"].update({
            "vault_issue_request_id": {"type": "string", "format": "uuid"},
            "vault_last_renew_request_id": {"type": "string", "format": "uuid"},
        })
    if "RunUsage" in schemas:
        schemas["RunUsage"]["properties"].update({
            "unmetered": {"type": "boolean"},
            "reporting_status": {"type": "string", "enum": ["unknown", "reported"]},
            "reporting_source": {"type": "string", "const": "isolated_workload"},
            "complete": {"type": "boolean"}, "cost_reported": {"type": "boolean"},
            "sequence": {"type": "integer"}, "reported_generation": {"type": "integer", "format": "int64"},
            "reported_workload": _ref("WorkloadProvenance"),
        })
    if not internal:
        return
    report = {
        "schema_version": {"type": "integer", "const": 1},
        "sequence": {"type": "integer", "minimum": 1, "maximum": 1000000},
        "status": {"type": "string", "enum": ["unknown", "reported"]},
        "complete": {"type": "boolean"},
        "prompt_tokens": {"type": "integer", "minimum": 0, "maximum": 9007199254740991},
        "completion_tokens": {"type": "integer", "minimum": 0, "maximum": 9007199254740991},
        "cost_usd": {"type": "number", "minimum": 0, "maximum": 1e12},
        "model": {"type": "string", "maxLength": 256},
    }
    required = ["schema_version", "sequence", "status", "complete"]
    unknown = {"type": "object", "additionalProperties": False, "required": required,
               "properties": {key: copy.deepcopy(report[key]) for key in required}}
    unknown["properties"]["status"] = {"const": "unknown"}
    unknown["properties"]["complete"] = {"const": False}
    reported = {"type": "object", "additionalProperties": False,
                "required": required + ["prompt_tokens", "completion_tokens"], "properties": copy.deepcopy(report)}
    reported["properties"]["status"] = {"const": "reported"}
    schemas["RunUsageReport"] = {"oneOf": [unknown, reported], "description": "Cumulative self-reported usage for one logical isolated execution, including across reclaim. Sequence reuse requires identical content. Counters and known cost cannot regress. A final report cannot be extended. Total tokens must fit the supported integer range. Not provider-verified billing."}
    snapshots = copy.deepcopy([unknown, reported])
    for branch in snapshots:
        branch["required"] = branch["required"] + ["source", "reported_generation", "reported_at"]
        branch["properties"].update({"source": {"const": "isolated_workload"}, "reported_generation": {"type": "integer", "format": "int64"}, "reported_at": stamp, "workload_owner": _ref("WorkloadProvenance")})
    schemas["RunUsageSnapshot"] = {"oneOf": snapshots}
    response = {"type": "object", "required": ["snapshot"], "properties": {"snapshot": {"oneOf": [_ref("RunUsageSnapshot"), {"type": "null"}]}}}
    auth_description = "Requires the exact active tenant/run incarnation/generation and, when enabled, the verified workload owner. SQL only. The body cannot select tenant, source, generation or authority. Latest acknowledged durable report is settled on completion/cancel; later reports are rejected."
    common = {"tags": ["Runner"], "parameters": [_path_param("run_id", "Exact bound run ID", fmt="")], "description": auth_description}
    spec["paths"]["/internal/runs/{run_id}/usage"] = {
        "get": {**copy.deepcopy(common), "summary": "Read current cumulative usage snapshot", "operationId": "get_run_usage_snapshot", "responses": {**_json_response("200", "Current snapshot or null", response), "403": {"description": "Run or workload authority refused"}, "501": {"description": "Supported SQL store required"}}},
        "post": {**copy.deepcopy(common), "summary": "Commit a cumulative isolated usage report", "operationId": "report_run_usage", "requestBody": {"required": True, "content": {"application/json": {"schema": _ref("RunUsageReport")}}}, "responses": {**_json_response("200", "Durable snapshot and idempotent applied flag", {"type": "object", "required": ["snapshot", "applied"], "properties": {"snapshot": _ref("RunUsageSnapshot"), "applied": {"type": "boolean"}}}), "400": {"description": "Malformed, ambiguous or contradictory report"}, "403": {"description": "Run or workload authority refused"}, "409": {"description": "Sequence conflict, regressed report or completed run"}, "501": {"description": "Supported SQL store required"}}},
    }


def _add_cron_history(admin: dict) -> None:
    schemas = admin["components"]["schemas"]
    schemas["CronSchedule"]["properties"]["tenant_id"] = {"type": "string"}
    schemas["AdminCronHistoryView"] = {
        "allOf": [_ref("CronSchedule"), {
            "type": "object",
            "required": ["thread_id", "thread_available", "history_status"],
            "properties": {
                "thread_id": {"type": "string"},
                "thread_available": {"type": "boolean"},
                "history_status": {"type": "string", "enum": ["available", "empty", "unavailable"]},
                "latest_run": {
                    "type": "object",
                    "required": ["run_id", "agent_id", "status", "created_at", "updated_at"],
                    "properties": {
                        "run_id": {"type": "string"},
                        "incarnation_id": {"type": "string", "description": "Retained SQL insertion identity. Only link to a result when this reference is available."},
                        "agent_id": {"type": "string"}, "status": {"type": "string"},
                        "created_at": {"type": "string", "format": "date-time"},
                        "updated_at": {"type": "string", "format": "date-time"},
                    },
                },
            },
        }],
    }
    schemas["CronNextFirePreview"] = {
        "type": "object",
        "required": ["computed_at", "status"],
        "properties": {
            "computed_at": {"type": "string", "format": "date-time", "description": "One request-wide UTC calculation time."},
            "status": {"type": "string", "enum": ["scheduled", "disabled", "invalid_expression", "no_future_fire", "relative_interval_unavailable"]},
            "next_fire_at": {"type": "string", "format": "date-time", "description": "UTC expression occurrence strictly after computed_at. Present only for scheduled previews; this is not a dispatch promise."},
            "effective_timezone": {"type": "string", "description": "Effective calendar location, including expression timezone precedence. Local means server-local time."},
            "timezone_fallback": {"type": "boolean", "description": "True when an invalid configured timezone causes the calendar calculation to use UTC. An explicit valid expression timezone takes precedence."},
        },
        "description": "Advisory next calendar occurrence from the scheduler's shared parser. Disabled/invalid/impossible/relative definitions do not invent a timestamp. No claim, run, catch-up or execution readiness is read or inferred.",
    }
    for name, base in (("AdminCronPreviewView", "CronSchedule"), ("AdminCronHistoryPreviewView", "AdminCronHistoryView")):
        schemas[name] = {"allOf": [_ref(base), {
            "type": "object", "required": ["next_fire_preview"],
            "properties": {"next_fire_preview": _ref("CronNextFirePreview")},
        }]}
    operation = admin["paths"]["/admin-api/cron"]["get"]
    operation["parameters"] = [{"name": name, "in": "query", "required": False,
                                "schema": {"type": "boolean", "default": False}}
                               for name in ("include_history", "include_preview")]
    operation["description"] = (
        "Definitions only by default. Literal include_history=true adds each schedule's "
        "exact-tenant thread availability and latest retained run metadata. Independently, "
        "literal include_preview=true adds next_fire_preview, computed once per request "
        "without history or claim reads. Request both flags to receive both extensions. "
        "A preview is an expression projection, not a dispatch guarantee or fire ledger. "
        "History does not record skips or failures before run creation."
    )
    operation["responses"]["200"]["content"]["application/json"]["schema"] = {
        "anyOf": [_array_of(_ref(name)) for name in
                  ("CronSchedule", "AdminCronHistoryView", "AdminCronPreviewView", "AdminCronHistoryPreviewView")]
    }
    for path, methods in (
        ("/admin-api/threads/{thread_id}", ("get", "delete")),
        ("/admin-api/threads/{thread_id}/runs", ("get",)),
    ):
        for method in methods:
            admin["paths"][path][method].setdefault("parameters", []).append({
                "name": "tenant_id", "in": "query", "required": False,
                "schema": {"type": "string"},
                "description": "Exact tenant selection without trimming. Empty selects default; omission preserves global Admin behavior.",
            })


def _add_assignment_binding(spec: dict) -> None:
    """Describe the exact original assignment proof required on internal calls."""
    headers = [
        {"name": "X-Runkite-Run-Incarnation", "in": "header", "required": True,
         "description": "Exact original record proof from RunAssignment.run_incarnation_id. Compare without normalization. This continuity value is not a secret or workload attestation.",
         "schema": {"type": "string", "minLength": 1, "maxLength": 256, "pattern": "^[!-~]+$"}},
        {"name": "X-Runkite-Generation", "in": "header", "required": True,
         "description": "Exact assigned attempt generation. Zero matches only an actual zero assignment.",
         "schema": {"type": "integer", "format": "int64"}},
        {"name": "X-Runkite-Run-Id", "in": "header", "required": False,
         "description": "Exact public run ID. Supply exactly one raw or encoded run ID header.",
         "schema": {"type": "string"}},
        {"name": "X-Runkite-Run-Id-B64", "in": "header", "required": False,
         "description": "Canonical unpadded base64url of the UTF-8 public run ID, instead of the raw header.",
         "schema": {"type": "string"}},
    ]
    for path, operations in spec["paths"].items():
        bound = (
            path.startswith(("/internal/checkpoints/", "/internal/store/", "/internal/vectors/"))
            or path == "/internal/a2a/runs"
            or (path.startswith("/internal/connectors/") and path.endswith(("/session", "/mcp")))
            or (path.startswith("/internal/runs/") and path.endswith(("/usage", "/status")))
        )
        if not bound:
            continue
        for method, operation in operations.items():
            if method not in {"get", "post", "put", "delete", "patch"}:
                continue
            parameters = operation.setdefault("parameters", [])
            names = {parameter.get("name") for parameter in parameters}
            parameters.extend(copy.deepcopy(header) for header in headers if header["name"] not in names)
            if path.endswith("/status"):
                operation["description"] = (
                    "Validate the original stored record, generation, frozen runner kind, pool and optional workload owner. "
                    "A matching terminal record remains readable after lease removal. Authentication or binding denial must stop execution."
                )
                operation["responses"]["401"] = {"description": "Original run binding or runner authentication missing"}
                operation["responses"]["403"] = {"description": "Original record, generation, kind, pool or workload authority refused"}


def _add_operation_investigation(spec: dict) -> None:
    """Bounded metadata projections, separate from approval and execution APIs."""
    schemas = spec["components"]["schemas"]

    def obj(properties, description=""):
        return {"type": "object", "additionalProperties": False,
                "required": list(properties), "properties": properties, "description": description}

    def states(values):
        return {"type": "string", "enum": values.split()}

    def nullable(shape):
        return {"anyOf": [copy.deepcopy(shape), {"type": "null"}]}

    def text(maximum=256):
        return {"type": "string", "minLength": 1, "maxLength": maximum,
                "pattern": r"^[^\u0000-\u001f\u007f-\u009f]+$",
                "x-runkite-max-utf8-bytes": maximum}

    identifier = {**text(), "pattern": r"^[^/\\\u0000-\u001f\u007f-\u009f]+$",
                  "not": {"enum": [".", ".."]},
                  "description": "Opaque ID, at most 256 UTF-8 bytes. No slash, backslash or control character. Not limited to UUIDs."}
    positive = _positive_int64_pattern()[4:-2]
    generation = {"type": "string", "minLength": 1, "maxLength": 19,
                  "pattern": "^(?:0|" + positive + ")$"}
    version = {"type": "string", "minLength": 1, "maxLength": 19,
               "pattern": _positive_int64_pattern()}
    signed = {"type": "string", "minLength": 1, "maxLength": 20,
              "pattern": "^(?:0|" + positive + "|-(?:" + positive + ")|-9223372036854775808)$"}
    stamp = {"type": "string", "format": "date-time"}
    coverage = states("complete partial not_found unavailable unsupported not_applicable not_checked")
    pending = states("pending approved consumed denied unsupported")
    actions = states("received blocked approval_required ready not_dispatched dispatch_intent response_observed outcome_unknown unsupported")
    limitations = ["read_only_no_execution_authority", "nontransactional_snapshot", "bounded_recorded_evidence",
                   "response_not_business_effect", "tool_schema_not_checked", "external_effects_not_verified"]
    schemas["OperationInvestigationSubject"] = obj({
        "kind": states("pending-actions connector-actions"), "id": identifier})
    schemas["OperationInvestigationOperation"] = obj({
        **{name: text(255) for name in ("agent_id", "connector", "tool", "run_id")},
        "run_incarnation_id": nullable(text()), "generation": generation,
        "args_digest": {"type": "string", "pattern": "^(?:|[0-9a-f]{64})$"},
        "policy_revision": nullable({"type": "string", "pattern": "^policy-v1-[0-9a-f]{64}$"}),
        "target_revision": nullable({"type": "string", "pattern": "^target-v[1-5]-[0-9a-f]{64}$"}),
        "tool_revision": nullable({"type": "string", "pattern": "^tool-v1-[0-9a-f]{64}$"}),
    }, "Recorded identities only. App-owned run_id is correlation and never selects a managed run. Missing/unsupported digests are empty or null, not verified.")
    schemas["OperationInvestigationApplicability"] = obj({
        "state": states("recorded_bindings_match stale unavailable unsupported"),
        "reason_codes": {"type": "array", "items": states("unsupported_recorded_binding invalid_approval_quorum inconsistent_approval_status unsupported_approval_status policy_unavailable policy_revision_changed approval_requirements_changed target_unavailable target_revision_changed original_run_unavailable attempt_state_unavailable original_run_not_continuable attempt_superseded approval_expired")},
    }, "Local recorded policy/quorum/target observations, not current authority. Tool schema is not checked.")
    schemas["OperationInvestigationApproval"] = obj({
        "id": copy.deepcopy(identifier), "recorded_status": pending,
        "effective_status": states("pending approved consumed denied unsupported expired"),
        "required_approvals": {"type": "integer", "format": "int64"},
        "approval_count": {"type": "integer", "format": "int64"},
        "exclude_requester": {"type": "boolean"}, "created_at": stamp, "updated_at": stamp,
        "expires_at": nullable(stamp), "expiry": states("not_applicable within_window elapsed"),
        "applicability": _ref("OperationInvestigationApplicability"),
    }, "Approval and every action attempt remain separate. Elapsed pending app expiry can be effective expired; an already-approved row is not silently revoked. Invalid stored quorum remains unsupported evidence.")
    schemas["OperationInvestigationOriginalRun"] = obj({
        "state": states("matched missing replaced unavailable unsupported not_applicable not_checked"),
        "status": nullable(states("pending running error success timeout interrupted")),
        "current_generation": nullable(generation), "attempt_state": states("current superseded unknown"),
        "recovery": states("absent required unknown"),
    }, "Status is exposed only for the exact original run incarnation. Recovery required also matches original operation/current/completion/marker generations; no raw metadata or replacement-run details.")
    schemas["OperationInvestigationNextStep"] = obj({
        "owner": states("application managed_caller operator none unknown"),
        "code": states("reconcile_external_outcome response_observed_effect_unverified unsupported_continuation investigate_original_run caller_must_reinvoke_exact_operation fresh_review_required await_review review_recorded_denial inspect_caller_records inspect_recorded_attempts decision_denied application_owns_execution"),
    }, "Fixed advisory only, never execution or approval authority, a callback or universal Resume. Incomplete managed-attempt coverage suppresses caller continuation advice.")
    schemas["OperationInvestigationAttempt"] = obj({
        "action_id": {**copy.deepcopy(identifier), "maxLength": 64, "x-runkite-max-utf8-bytes": 64},
        "version": version, "generation": generation, "recorded_state": actions,
        "evidence_state": states("received awaiting_review approved_awaiting_caller dispatch_recorded response_observed outcome_unknown blocked not_dispatched ready unsupported"),
        "created_at": stamp, "updated_at": stamp, "dispatch_id": nullable(text()),
        "response_kind": nullable(states("jsonrpc_error tool_error_reported jsonrpc_result sdk_jsonrpc_error sdk_tool_error_reported sdk_jsonrpc_result unverified_response")),
        "http_status": nullable({"type": "integer", "minimum": 100, "maximum": 599}),
        "rpc_error_code": nullable(signed), "original_run": _ref("OperationInvestigationOriginalRun"),
        "next_step": _ref("OperationInvestigationNextStep"),
    }, "One retained attempt, not effect idempotency. Response observed includes errors and does not prove business success. No events, arguments, requester identity, response bodies or provider diagnostics.")
    schemas["OperationInvestigationCoverage"] = obj({
        **{name: copy.deepcopy(coverage) for name in ("approval", "attempts", "original_run", "current_policy", "current_target")},
        "current_tool": {"type": "string", "const": "not_checked"},
        "candidate_limit": {"type": "integer", "const": 100},
        "candidates_observed": {"type": "integer", "minimum": 0, "maximum": 100},
        "attempt_limit": {"type": "integer", "const": 20},
        "attempts_returned": {"type": "integer", "minimum": 0, "maximum": 20},
    }, "Independent source observations. Scan reads at most 100 candidates plus one lookahead, joins exact bindings after the scan and retains at most 20 attempts including an action anchor first. Unrelated rows may hide later matches. Partial/capped is not full history or proof of absent effects.")
    schemas["OperationInvestigation"] = obj({
        "schema_version": {"type": "integer", "const": 1}, "evaluated_at": stamp, "tenant_id": text(255),
        "subject": _ref("OperationInvestigationSubject"), "ownership": states("managed app_owned unsupported"),
        "operation": _ref("OperationInvestigationOperation"),
        "approval": nullable(_ref("OperationInvestigationApproval")),
        "attempts": {"type": "array", "maxItems": 20, "items": _ref("OperationInvestigationAttempt")},
        "original_run": _ref("OperationInvestigationOriginalRun"), "next_step": _ref("OperationInvestigationNextStep"),
        "coverage": _ref("OperationInvestigationCoverage"),
        "limitations": {"type": "array", "minItems": len(limitations), "maxItems": len(limitations),
                        "uniqueItems": True, "items": {"type": "string", "enum": limitations}},
    }, "Unreleased RFE #138. Bounded nontransactional metadata snapshot; approval is not execution, response is not business effect and matching recorded bindings are not current authority. Same allowlist for Admin/Review, including Review approvers. No arguments, free-form reason, requester identity, conversations, raw run metadata, global leases, live tool/PDP/provider requests, mutations or automatic continuation.")
    cache = {"Cache-Control": {"schema": {"type": "string", "const": "no-store"}}}
    for surface in ("admin", "review"):
        review = surface == "review"
        for subject in ("pending-actions", "connector-actions"):
            operation = {
                "tags": ["Review" if review else "Admin"],
                "summary": "Investigate one " + subject.removesuffix("s") + " from bounded metadata",
                "operationId": surface + "_investigate_" + subject.replace("-", "_"),
                "description": "GET or HEAD only; five-second read deadline. Only tenant_id query is accepted, duplicates/invalid values refused. " +
                    ("Verified tenant governance:read (governance:approve includes read), with optional exactly matching tenant_id; foreign IDs are 404. " if review else
                     "Verified explicit Admin even in legacy/default-open deployments, with exactly one mandatory nonempty tenant_id. ") +
                    "No live tool discovery, policy decision, credential/provider operation, approval change, dispatch or execution. Secondary-source failures remain explicit in a 200 partial snapshot; missing/foreign anchors do not return a summary. HEAD has the same authorization and read behavior with no response body.",
                "security": ([{"ReviewBearerAuth": []}, {"ReviewApiKeyAuth": []}, {"ReviewSessionAuth": []}] if review else
                             [{"BearerAuth": []}, {"ApiKeyAuth": []}, {"AdminSessionAuth": []}]),
                "x-runkite-access": {"verified_identity": True, **({"governance_read": True, "tenant_scoped": True} if review else {"explicit_admin": True})},
                "x-runkite-read-deadline-seconds": 5,
                "x-runkite-allowed-methods": ["GET", "HEAD"],
                "x-runkite-query-keys": ["tenant_id"],
                "parameters": [{"name": "id", "in": "path", "required": True, "schema": copy.deepcopy(identifier)},
                               {"name": "tenant_id", "in": "query", "required": not review, "schema": text(255),
                                "description": "Exact tenant identity, no trimming. One value only; nonempty and not whitespace-only. Optional in Review and must match its authenticated tenant."}],
                "responses": {},
            }
            for status, description in (("200", "Bounded metadata snapshot with independent coverage, not execution authority"),
                                        ("400", "Invalid identifier, tenant selection or unsupported query"),
                                        ("401", "Authentication missing or invalid"),
                                        ("403", "Verified explicit Admin or scoped Review identity/permission required; tenant mismatch refused"),
                                        ("404", "Anchor missing or outside selected/authenticated tenant"),
                                        ("405", "Read-only endpoint; method refused"),
                                        ("501", "Anchor evidence capability unsupported by store"),
                                        ("503", "Anchor source unavailable or safe projection unavailable")):
                operation["responses"].update(_json_response(status, description, _ref("OperationInvestigation" if status == "200" else "ErrorResponse")))
                operation["responses"][status]["headers"] = copy.deepcopy(cache)
                if status == "405":
                    # ServeMux can reject a method before the JSON handler.
                    operation["responses"][status].pop("content")
            spec["paths"][f"/{surface}-api/operation-investigations/{subject}/{{id}}"] = {"get": operation}


def _add_evidence_export(spec: dict) -> None:
    """One bounded Admin NDJSON batch with a mandatory final completeness record."""
    schemas = spec["components"]["schemas"]

    def obj(properties, description=""):
        return {"type": "object", "additionalProperties": False, "required": list(properties),
                "properties": properties, "description": description}

    def enum(values):
        return {"type": "string", "enum": values.split()}

    def nullable(shape):
        return {"anyOf": [copy.deepcopy(shape), {"type": "null"}]}

    def bounded(maximum):
        return {"type": "integer", "minimum": 0, "maximum": maximum}

    stamp = {"type": "string", "format": "date-time"}
    identifier = copy.deepcopy(schemas["OperationInvestigationSubject"]["properties"]["id"])
    action_id = {**copy.deepcopy(identifier), "maxLength": 64, "x-runkite-max-utf8-bytes": 64}
    tenant = copy.deepcopy(schemas["OperationInvestigation"]["properties"]["tenant_id"])
    export_id = {"type": "string", "format": "uuid", "minLength": 36, "maxLength": 36,
                 "pattern": "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$",
                 "not": {"const": "00000000-0000-0000-0000-000000000000"}}
    positive = {"type": "string", "minLength": 1, "maxLength": 19, "pattern": _positive_int64_pattern()}
    rpc = copy.deepcopy(schemas["OperationInvestigationAttempt"]["properties"]["rpc_error_code"])
    response_kind = copy.deepcopy(schemas["OperationInvestigationAttempt"]["properties"]["response_kind"])
    reasons = "investigation_partial source_not_found source_unavailable source_changed source_unsupported source_not_collected source_invalid source_version_mismatch source_limit unexpected_source duplicate_source event_limit byte_limit event_gap event_invalid event_outside_window collection_deadline"
    reason_codes = {"type": "array", "maxItems": 17, "uniqueItems": True, "items": enum(reasons)}
    omitted = ["general_audit", "credential_leases", "conversations", "provider_receipts", "push_delivery_state"]
    schemas["EvidenceExportLimits"] = obj({
        field: {"type": "integer", "const": value} for field, value in (
            ("max_bytes", 1048576), ("max_events", 1000), ("per_action_events", 200),
            ("max_sources", 20), ("max_candidates", 100), ("deadline_seconds", 5))
    }, "Fixed server-side collection bounds; no request overrides. max_bytes limits decoded NDJSON file bytes, not an HTTP-compressed transfer size. max_events limits retained file events, not total raw reads: up to 20 sources can each return 201 rows including lookahead, or 4,020 returned event rows. Source rows_read is not a database-internal scan count.")
    schemas["EvidenceExportManifest"] = obj({
        "type": {"type": "string", "const": "manifest"}, "schema_version": {"type": "integer", "const": 1},
        "export_id": export_id, "tenant_id": tenant, "subject": _ref("OperationInvestigationSubject"),
        "started_at": stamp, "window_start": {"type": "null"}, "window_end": stamp,
        "limits": _ref("EvidenceExportLimits"),
        "ordering": {"type": "string", "const": "investigation_attempt_order_then_sequence_asc"},
        "cursor_supported": {"type": "boolean", "const": False},
        "omitted_sources": {"type": "array", "minItems": 5, "maxItems": 5, "const": omitted,
                            "items": {"type": "string", "enum": omitted}},
    }, "First record. One tenant/subject and exclusive server-captured upper event time, not a transactional snapshot. Late commits and retention can change later reads. Attempts retain investigation order and each action's events retain durable sequence order; no global chronology or resumable cursor.")
    schemas["EvidenceExportInvestigation"] = obj({
        "type": {"type": "string", "const": "investigation"}, "export_id": copy.deepcopy(export_id),
        "summary": _ref("OperationInvestigation"),
    }, "Second record, same strict metadata allowlist as investigation. App-owned IDs are correlation only; no manufactured run or execution history.")
    schemas["EvidenceExportSource"] = obj({
        "type": {"type": "string", "const": "source"}, "export_id": copy.deepcopy(export_id),
        "action_id": copy.deepcopy(action_id), "captured_version": copy.deepcopy(positive),
        "state": enum("complete partial not_found unavailable changed unsupported not_collected"),
        "rows_read": bounded(201), "events_returned": bounded(200),
        "first_sequence": nullable(positive), "last_sequence": nullable(positive),
        "reason_codes": copy.deepcopy(reason_codes),
    }, "One declared action source in investigation order before its event records. Parent original identity and captured version are rechecked around the bounded event read. Complete means the selected source's contiguous prefix is available, not full operation history. Rows read includes lookahead; events returned cannot exceed rows read. Changed/unavailable source events are not borrowed from another parent.")
    schemas["EvidenceExportEvent"] = obj({
        "action_id": copy.deepcopy(action_id), "sequence": copy.deepcopy(positive),
        "kind": enum("received decision dispatch_intent observation observation_missing"),
        "observed_at": stamp,
        "state": enum("received blocked approval_required ready not_dispatched dispatch_intent response_observed outcome_unknown"),
        "decision": nullable(enum("allow deny pending")),
        "authorization_source": nullable(enum("policy approved_capability break_glass")),
        "pending_action_id": nullable(identifier), "dispatch_id": nullable(identifier),
        "response_kind": response_kind, "http_status": nullable({"type": "integer", "minimum": 100, "maximum": 599}),
        "rpc_error_code": rpc,
    }, "Explicit safe event projection. Sequence uses exact decimal int64 and observed_at is strictly before the manifest upper window. No mutation ID, observer/free-form reason, requester/reviewer, arguments, result, credential reference, lease, provider URL or diagnostic is exported. Decision, dispatch and observation kinds remain distinct; response does not establish business success.")
    schemas["EvidenceExportEventRecord"] = obj({
        "type": {"type": "string", "const": "event"}, "export_id": copy.deepcopy(export_id),
        "event": _ref("EvidenceExportEvent"),
    })
    schemas["EvidenceExportCompleteness"] = obj({
        "type": {"type": "string", "const": "completeness"}, "schema_version": {"type": "integer", "const": 1},
        "export_id": copy.deepcopy(export_id), "tenant_id": copy.deepcopy(tenant),
        "subject": _ref("OperationInvestigationSubject"), "completed_at": stamp,
        "collection_complete": {"type": "boolean"}, "history_complete": {"type": "boolean", "const": False},
        "sources_declared": bounded(20), "sources_complete": bounded(20), "events_returned": bounded(1000),
        "records_before_terminal": {"type": "integer", "minimum": 2, "maximum": 1022},
        "prefix_bytes": {"type": "integer", "minimum": 1, "maximum": 1048575},
        "prefix_sha256": {"type": "string", "minLength": 64, "maxLength": 64, "pattern": "^[0-9a-f]{64}$"},
        "reason_codes": copy.deepcopy(reason_codes),
    }, "Exactly one required last record, followed only by its LF. Digest/counts cover exact preceding UTF-8 bytes including all LFs, excluding this line. Missing/duplicate/trailing/mismatched terminals invalidate the received collection regardless of HTTP 200. collection_complete applies only to declared bounded reads; any incompleteness reason makes it false. history_complete is always false. Same-file SHA-256 is not a signature, independent attestation, authorization or business-effect proof.")
    record_names = ["EvidenceExportManifest", "EvidenceExportInvestigation", "EvidenceExportSource", "EvidenceExportEventRecord", "EvidenceExportCompleteness"]
    schemas["EvidenceExportRecord"] = {"oneOf": [_ref(name) for name in record_names],
                                      "discriminator": {"propertyName": "type"},
                                      "description": "NDJSON record union, not a JSON array. Record order and terminal constraints are additional wire-level invariants."}
    response_headers = {"Cache-Control": {"schema": {"type": "string", "const": "no-store"}},
                        "X-Content-Type-Options": {"schema": {"type": "string", "const": "nosniff"}}}
    for kind in ("pending-actions", "connector-actions"):
        operation = {
            "tags": ["Admin"], "operationId": "admin_export_" + kind.replace("-", "_"),
            "summary": "Download one bounded investigation metadata collection",
            "description": "Unreleased CPH-08. Verified explicit Admin and exactly one tenant selection, including in legacy/open mode. One fully buffered bounded NDJSON batch before output, no body and no cursor/offset/format/window/limit overrides. Every request reauthorizes; Review has no export. GET and implicit HEAD share authorized collection, with no HEAD body. A completed server collection can still be disconnected in transport: a client must validate the mandatory final completeness record, exact scope, counts and prefix digest before Save. Saved metadata outlives the session. No provider/PDP/schema request, approval, dispatch, outbox operation or execution occurs.",
            "security": [{"BearerAuth": []}, {"ApiKeyAuth": []}, {"AdminSessionAuth": []}],
            "x-runkite-access": {"verified_identity": True, "explicit_admin": True},
            "x-runkite-allowed-methods": ["GET", "HEAD"], "x-runkite-query-keys": ["tenant_id"],
            "x-runkite-request-body": "rejected", "x-runkite-read-deadline-seconds": 5,
            "x-runkite-max-response-bytes": 1048576, "x-runkite-max-raw-query-bytes": 1024,
            "x-runkite-max-returned-source-event-rows": 4020,
            "x-runkite-record-order": ["manifest", "investigation", "(source,event*)*", "completeness"],
            "x-runkite-terminal-required": True, "x-runkite-cursor-supported": False,
            "parameters": [{"name": "id", "in": "path", "required": True, "schema": copy.deepcopy(identifier)},
                           {"name": "tenant_id", "in": "query", "required": True, "schema": copy.deepcopy(tenant),
                            "description": "Exactly one exact nonempty tenant; scope selection never creates permission."}],
            "responses": {},
        }
        for status, description in (
            ("400", "Invalid body, identifier, tenant selection or any unsupported/duplicate query"),
            ("401", "Missing, expired or invalid authentication"),
            ("403", "Verified explicit Admin required, including when other Admin routes permit legacy reads"),
            ("404", "Anchor missing or outside the exact selected tenant"),
            ("405", "Read-only endpoint; unsupported method refused"),
            ("501", "Anchor evidence capability unsupported by state backend"),
            ("503", "Anchor, bounded collection or safe projection unavailable before publication"),
        ):
            operation["responses"].update(_json_response(status, description, _ref("ErrorResponse")))
            operation["responses"][status]["headers"] = copy.deepcopy(response_headers)
            if status == "405":
                operation["responses"][status].pop("content")
        operation["responses"]["200"] = {
            "description": "Complete wire collection with explicit complete/partial selected-source result, never complete history",
            "headers": {**copy.deepcopy(response_headers),
                        "Content-Disposition": {"schema": {"type": "string", "const": 'attachment; filename="runkite-evidence.ndjson"'}},
                        "Content-Length": {"schema": {"type": "integer", "minimum": 1, "maximum": 1048576}}},
            "content": {"application/x-ndjson": {"schema": {
                "type": "string", "minLength": 1, "maxLength": 1048576, "x-runkite-max-utf8-bytes": 1048576,
                "x-runkite-ndjson-record-schema": _ref("EvidenceExportRecord"),
                "description": "UTF-8 LF-delimited typed records with one completeness record last. The 1 MiB bound and digest apply to decoded NDJSON file bytes, not HTTP content-encoded transfer bytes. Validate exact prefix bytes, scope and counts; an interrupted prefix is not a complete download.",
            }}},
        }
        spec["paths"][f"/admin-api/operation-investigations/{kind}/{{id}}/export"] = {"get": operation}


def main() -> None:
    public = _build_public_spec()
    for path in ("/runs/{run_id}", "/runs/{run_id}/wait"):
        operation = public["paths"][path]["get"]
        marker = " Exact retained run observation accepts ordinary read/write/admin or "
        operation["description"] = operation.get("description", "").split(marker, 1)[0] + (
            " Exact retained run observation accepts ordinary read/write/admin or "
            "agents:<stored-agent-id>:observe. The latter is agent-wide within the tenant, "
            "not requester-private, and requires a durable SQL run incarnation. "
            "Runkite-Expected-Run-Reference is an identity precondition, not authorization. "
            "Scoped wait requires it; scoped GET can acquire the first reference. "
            "First acquisition cannot prove the ID was never recreated before that read."
        )
        operation["parameters"] = [parameter for parameter in operation.get("parameters", [])
                                   if not (parameter.get("in") == "header" and
                                           parameter.get("name", "").lower() == "runkite-expected-run-reference")]
        operation["parameters"].append({
            "in": "header", "name": "Runkite-Expected-Run-Reference", "required": False,
            "description": "Previously saved Runkite-Run-Reference. Required for scoped wait. Applies to broad callers too when supplied.",
            "schema": {"type": "string"},
        })
        operation["responses"]["200"]["headers"] = {"Runkite-Run-Reference": {
            "description": "Nonsecret durable row identity. Preserve it for later observation; not an HTTP ETag or permanent deduplication key.",
            "schema": {"type": "string"},
        }}
        operation["responses"].update({
            "403": {"description": "Stored agent observation is not permitted"},
            "412": {"description": "Reference mismatch or multiple precondition headers"},
            "503": {"description": "Durable observation or required SQL incarnation unavailable"},
        })
        if path.endswith("/wait"):
            operation["responses"]["428"] = {"description": "Scoped wait requires a previously acquired run reference"}
    admin = _build_admin_spec()
    _add_cron_history(admin)
    for collection in ("policy-grants", "mandatory-hitl"):
        for suffix, method, status in (("", "post", "201"), ("/{id}", "put", "200"), ("/{id}", "delete", "204")):
            response = admin["paths"][f"/admin-api/{collection}{suffix}"][method]["responses"][status]
            response.setdefault("headers", {})["X-Runkite-Policy-Reload"] = {
                "description": (
                    "The SQL mutation committed. Local policy refresh is applied, "
                    "pending after a load failure, or disabled. A pending refresh "
                    "retains the last applied snapshot and retries in the background. "
                    "This is not fleet-wide enforcement acknowledgement."
                ),
                "schema": {"type": "string", "enum": ["applied", "pending", "disabled"]},
            }
    # A present empty selector is default, while omission retains legacy global reads.
    for path in (
        "/admin-api/agents/{agent_id}",
        "/admin-api/agents/{agent_id}/schemas",
        "/admin-api/agents/{agent_id}/versions",
        "/admin-api/registry/{name}",
        "/admin-api/registry/{name}/versions",
    ):
        for method, operation in admin["paths"][path].items():
            for parameter in operation.get("parameters", []):
                if parameter.get("name") == "tenant_id":
                    parameter["description"] = (
                        "Exact tenant identity without trimming. An explicitly empty "
                        "value selects default. "
                        + ("Omission retains the legacy global read; select a tenant "
                           "to disambiguate same-named records." if method == "get" else
                           "Omission also selects default for mutations.")
                    )
    _add_security_completion(admin)
    _add_review_spec(admin)
    internal = _build_internal_spec()
    # Additive schemas are included in every surface that can reference them.
    _add_identity_and_usage(public)
    _add_identity_and_usage(admin)
    _add_identity_and_usage(internal, internal=True)
    _add_assignment_binding(internal)
    _add_credential_health(admin)
    _add_provider_verification(admin)
    _add_operation_investigation(admin)
    _add_evidence_export(admin)

    n_pub = _write_spec(public, SPEC_DIR / "openapi.json")
    n_admin = _write_spec(admin, SPEC_DIR / "openapi-admin.json")
    n_internal = _write_spec(internal, SPEC_DIR / "openapi-internal.json")

    print(f"spec/openapi.json          : {n_pub} operations, {len(public['paths'])} paths")
    print(f"spec/openapi-admin.json    : {n_admin} operations, {len(admin['paths'])} paths")
    print(f"spec/openapi-internal.json : {n_internal} operations, {len(internal['paths'])} paths")


if __name__ == "__main__":
    main()
