"""Regression coverage for field drift hidden by complete route coverage."""

import copy
import json
import unittest
from pathlib import Path

from check import _check_evidence_export_contract, _check_operation_investigation_contract, _check_provider_verification_contract, _check_credential_health_contract, _check_policy_publication_contract, _check_overlay_authority_contract, _check_policy_history_contract, _check_policy_preview_contract, _check_connector_action_contract, _check_model_contract, _check_review_contract, _check_run_manifest_contract, _check_security_completion_contract, _check_security_posture_contract


class EvidenceExportContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi-admin.json").read_text())
        self.schemas = self.spec["components"]["schemas"]
        self.path = "/admin-api/operation-investigations/pending-actions/{id}/export"
        self.operation = self.spec["paths"][self.path]["get"]

    def problems(self):
        return _check_evidence_export_contract(self.spec)

    def test_current_contract_matches_go(self):
        self.assertEqual(self.problems(), [])

    def test_source_fields_and_required_terminal_cannot_drift(self):
        self.schemas["EvidenceExportSource"]["required"].remove("captured_version")
        self.schemas["EvidenceExportCompleteness"]["properties"].pop("collection_complete")
        self.assertTrue(any("fields or required fields differ" in problem for problem in self.problems()))

    def test_raw_storage_bags_and_identity_fields_are_forbidden(self):
        schema = self.schemas["EvidenceExportEvent"]
        schema["additionalProperties"] = True
        schema["properties"]["requester_identity"] = {"type": "string"}
        schema["properties"]["response_body"] = {"type": "object"}
        problems = self.problems()
        self.assertTrue(any("undeclared offline" in problem for problem in problems))
        self.assertTrue(any("forbidden offline" in problem for problem in problems))

    def test_terminal_never_claims_full_history_or_fixed_complete_collection(self):
        props = self.schemas["EvidenceExportCompleteness"]["properties"]
        props["history_complete"]["const"] = True
        props["collection_complete"]["const"] = True
        problems = self.problems()
        self.assertTrue(any("never claim complete history" in problem for problem in problems))
        self.assertTrue(any("distinct complete or partial" in problem for problem in problems))

    def test_generic_summary_or_event_cannot_replace_typed_metadata(self):
        self.schemas["EvidenceExportInvestigation"]["properties"]["summary"] = {"type": "object"}
        self.schemas["EvidenceExportEventRecord"]["properties"]["event"] = {"type": "object"}
        self.assertTrue(any("typed" in problem for problem in self.problems()))

    def test_fixed_row_byte_source_and_time_bounds_cannot_expand(self):
        props = self.schemas["EvidenceExportLimits"]["properties"]
        for field in ("max_bytes", "max_events", "per_action_events", "max_sources", "max_candidates", "deadline_seconds"):
            props[field]["const"] *= 100
        self.assertTrue(any("fixed server-side bounds" in problem for problem in self.problems()))

    def test_source_and_terminal_counters_cannot_lose_bounds(self):
        self.schemas["EvidenceExportSource"]["properties"]["rows_read"]["maximum"] = 10000
        self.schemas["EvidenceExportCompleteness"]["properties"]["records_before_terminal"]["minimum"] = 0
        self.assertTrue(any("bounded integer" in problem for problem in self.problems()))

    def test_versions_and_sequences_do_not_round_as_javascript_numbers(self):
        self.schemas["EvidenceExportSource"]["properties"]["captured_version"] = {"type": "integer", "format": "int64"}
        self.schemas["EvidenceExportEvent"]["properties"]["sequence"]["pattern"] = "^[0-9]+$"
        self.assertTrue(any("exact positive int64" in problem for problem in self.problems()))

    def test_nullable_signed_rpc_and_protocol_metadata_keep_shared_bounds(self):
        self.schemas["EvidenceExportEvent"]["properties"]["rpc_error_code"] = {"type": "integer"}
        self.schemas["EvidenceExportEvent"]["properties"]["http_status"] = {"type": "integer", "maximum": 9999}
        self.assertTrue(any("response metadata" in problem for problem in self.problems()))

    def test_nullable_sequence_and_event_fields_cannot_be_silently_required_values(self):
        self.schemas["EvidenceExportSource"]["properties"]["first_sequence"] = {"type": "string"}
        self.schemas["EvidenceExportEvent"]["properties"]["pending_action_id"] = {"type": "string"}
        self.assertTrue(any("required nullable" in problem for problem in self.problems()))

    def test_source_and_event_kinds_preserve_independent_observations(self):
        self.schemas["EvidenceExportEvent"]["properties"]["kind"]["enum"].append("business_success")
        self.schemas["EvidenceExportSource"]["properties"]["state"]["enum"].remove("changed")
        self.assertTrue(any("distinct fixed source/event" in problem for problem in self.problems()))

    def test_source_and_terminal_reasons_cannot_be_raw_free_text(self):
        self.schemas["EvidenceExportSource"]["properties"]["reason_codes"]["items"] = {"type": "string"}
        self.schemas["EvidenceExportCompleteness"]["properties"]["reason_codes"]["uniqueItems"] = False
        self.assertTrue(any("fixed bounded incompleteness" in problem for problem in self.problems()))

    def test_omitted_sources_and_time_window_do_not_become_full_archive(self):
        self.schemas["EvidenceExportManifest"]["properties"]["omitted_sources"]["const"].remove("general_audit")
        self.schemas["EvidenceExportManifest"]["properties"]["window_start"] = {"type": "string", "format": "date-time"}
        problems = self.problems()
        self.assertTrue(any("omitted sources" in problem for problem in problems))
        self.assertTrue(any("lower window" in problem for problem in problems))

    def test_digest_and_collection_correlation_remain_exact(self):
        self.schemas["EvidenceExportCompleteness"]["properties"]["prefix_sha256"]["pattern"] = ".*"
        self.schemas["EvidenceExportSource"]["properties"]["export_id"] = {"type": "string"}
        problems = self.problems()
        self.assertTrue(any("prefix SHA-256" in problem for problem in problems))
        self.assertTrue(any("canonical nonzero" in problem for problem in problems))

    def test_terminal_cannot_be_removed_from_union_or_wire_order(self):
        self.schemas["EvidenceExportRecord"]["oneOf"].pop()
        self.operation["x-runkite-terminal-required"] = False
        problems = self.problems()
        self.assertTrue(any("all typed record alternatives" in problem for problem in problems))
        self.assertTrue(any("final terminal ordering" in problem for problem in problems))

    def test_export_cannot_accept_review_or_legacy_open_authority(self):
        self.operation["security"].extend([{}, {"ReviewSessionAuth": []}])
        self.operation["x-runkite-access"]["verified_identity"] = False
        problems = self.problems()
        self.assertTrue(any("unauthenticated or Review" in problem for problem in problems))
        self.assertTrue(any("verified explicit Admin" in problem for problem in problems))

    def test_tenant_is_mandatory_and_cursors_or_filters_cannot_be_added(self):
        self.operation["parameters"][1]["required"] = False
        self.operation["parameters"].append({"name": "cursor", "in": "query", "schema": {"type": "string"}})
        self.operation["x-runkite-query-keys"].append("until")
        self.assertTrue(any("tenant selection without cursor/filter" in problem for problem in self.problems()))

    def test_no_review_export_or_mutation_route(self):
        self.spec["paths"]["/review-api/operation-investigations/pending-actions/{id}/export"] = {"get": copy.deepcopy(self.operation)}
        self.spec["paths"][self.path]["post"] = {}
        problems = self.problems()
        self.assertTrue(any("two Admin-only" in problem for problem in problems))
        self.assertTrue(any("no mutation" in problem for problem in problems))

    def test_request_body_large_response_or_csv_cannot_be_advertised(self):
        self.operation["requestBody"] = {"content": {"application/json": {"schema": {"type": "object"}}}}
        self.operation["x-runkite-max-response-bytes"] = 100000000
        self.operation["x-runkite-max-raw-query-bytes"] = 100000000
        self.operation["x-runkite-max-returned-source-event-rows"] = 100000000
        content = self.operation["responses"]["200"]["content"]
        content["text/csv"] = {"schema": {"type": "string"}}
        problems = self.problems()
        self.assertTrue(any("bounded read without request body" in problem for problem in problems))
        self.assertTrue(any("typed NDJSON" in problem for problem in problems))

    def test_downloads_and_denials_keep_no_store_nosniff_and_fixed_filename(self):
        self.operation["responses"]["401"]["headers"].pop("Cache-Control")
        self.operation["responses"]["200"]["headers"]["X-Content-Type-Options"]["schema"]["const"] = "sniff"
        self.operation["responses"]["200"]["headers"]["Content-Disposition"]["schema"] = {"type": "string"}
        self.operation["responses"]["200"]["headers"]["Content-Length"]["schema"]["maximum"] = 10000000
        problems = self.problems()
        self.assertTrue(any("uncached and non-sniffable" in problem for problem in problems))
        self.assertTrue(any("filename must remain fixed" in problem for problem in problems))
        self.assertTrue(any("bounded byte contract" in problem for problem in problems))

    def test_cursors_and_global_time_order_are_not_invented(self):
        self.operation["x-runkite-cursor-supported"] = True
        self.schemas["EvidenceExportManifest"]["properties"]["cursor_supported"]["const"] = True
        self.schemas["EvidenceExportManifest"]["properties"]["ordering"]["const"] = "global_timestamp_order"
        problems = self.problems()
        self.assertTrue(any("resumable cursor" in problem for problem in problems))
        self.assertTrue(any("global timeline" in problem for problem in problems))


class OperationInvestigationContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi-admin.json").read_text())
        self.schemas = self.spec["components"]["schemas"]
        self.admin_path = "/admin-api/operation-investigations/pending-actions/{id}"
        self.review_path = "/review-api/operation-investigations/connector-actions/{id}"

    def problems(self):
        return _check_operation_investigation_contract(self.spec)

    def test_current_contract_matches_go_and_ui(self):
        self.assertEqual(self.problems(), [])

    def test_projection_field_drift_cannot_hide_behind_route_coverage(self):
        shape = self.schemas["OperationInvestigationAttempt"]
        del shape["properties"]["original_run"]
        shape["required"].remove("generation")
        self.assertTrue(any("fields or required fields differ" in p for p in self.problems()))

    def test_argument_requester_or_conversation_bags_cannot_enter_summary(self):
        shape = self.schemas["OperationInvestigation"]
        shape["additionalProperties"] = True
        shape["properties"]["requester_identity"] = {"type": "string"}
        shape["properties"]["messages"] = {"type": "array"}
        problems = self.problems()
        self.assertTrue(any("undeclared investigation payloads" in p for p in problems))
        self.assertTrue(any("forbidden investigation data" in p for p in problems))

    def test_nullable_approval_and_original_run_observations_stay_required(self):
        self.schemas["OperationInvestigation"]["properties"]["approval"] = {"$ref": "#/components/schemas/OperationInvestigationApproval"}
        self.schemas["OperationInvestigationOriginalRun"]["properties"]["status"] = {"type": "string"}
        self.assertTrue(any("required nullable" in p for p in self.problems()))

    def test_nested_typed_evidence_cannot_become_generic_objects(self):
        self.schemas["OperationInvestigation"]["properties"]["coverage"] = {"type": "object"}
        self.schemas["OperationInvestigationAttempt"]["properties"]["next_step"] = {"type": "object"}
        self.assertTrue(any("typed evidence projection" in p for p in self.problems()))

    def test_nullable_values_retain_scalar_timestamp_and_http_bounds(self):
        self.schemas["OperationInvestigationOperation"]["properties"]["target_revision"] = {"anyOf": [{"type": "object"}, {"type": "null"}]}
        self.schemas["OperationInvestigationApproval"]["properties"]["expires_at"] = {"anyOf": [{"type": "string"}, {"type": "null"}]}
        self.schemas["OperationInvestigationAttempt"]["properties"]["http_status"]["anyOf"][0]["maximum"] = 9999
        problems = self.problems()
        for phrase in ("Go scalar evidence type", "timestamp evidence", "bounded protocol metadata"):
            self.assertTrue(any(phrase in p for p in problems))

    def test_legacy_open_admin_does_not_grant_investigation(self):
        operation = self.spec["paths"][self.admin_path]["get"]
        operation["security"].append({})
        operation["x-runkite-access"]["verified_identity"] = False
        problems = self.problems()
        self.assertTrue(any("independent of legacy mode" in p for p in problems))
        self.assertTrue(any("authenticated workspace" in p for p in problems))

    def test_review_cannot_accept_global_admin_auth_or_lose_tenant_scope(self):
        operation = self.spec["paths"][self.review_path]["get"]
        operation["security"] = [{"AdminSessionAuth": []}]
        operation["x-runkite-access"]["tenant_scoped"] = False
        problems = self.problems()
        self.assertTrue(any("authenticated workspace" in p for p in problems))
        self.assertTrue(any("scoped authority" in p for p in problems))

    def test_admin_tenant_selection_is_mandatory_review_selection_optional(self):
        for path in (self.admin_path, self.review_path):
            operation = self.spec["paths"][path]["get"]
            for parameter in operation["parameters"]:
                if parameter["name"] == "tenant_id":
                    parameter["required"] = not parameter["required"]
        self.assertTrue(any("tenant selection" in p for p in self.problems()))

    def test_ids_are_opaque_and_bounded_rather_than_uuid_only(self):
        identifier = self.spec["paths"][self.admin_path]["get"]["parameters"][0]["schema"]
        identifier["format"] = "uuid"
        identifier["maxLength"] = 4096
        self.assertTrue(any("opaque bounded non-UUID" in p for p in self.problems()))

    def test_id_schema_cannot_accept_path_separators_or_controls(self):
        identifier = self.spec["paths"][self.review_path]["get"]["parameters"][0]["schema"]
        identifier["pattern"] = ".*"
        identifier.pop("x-runkite-max-utf8-bytes")
        self.assertTrue(any("opaque bounded non-UUID" in p for p in self.problems()))

    def test_candidate_scan_and_retained_attempts_cannot_expand(self):
        self.schemas["OperationInvestigation"]["properties"]["attempts"]["maxItems"] = 10000
        props = self.schemas["OperationInvestigationCoverage"]["properties"]
        props["candidate_limit"]["const"] = 10000
        props["attempts_returned"]["maximum"] = 10000
        problems = self.problems()
        for phrase in ("bounded non-null", "fixed scan/attempt bounds", "bounded integers"):
            self.assertTrue(any(phrase in p for p in problems))

    def test_schema_check_and_matching_bindings_cannot_become_authority(self):
        self.schemas["OperationInvestigationCoverage"]["properties"]["current_tool"] = {"type": "string", "const": "verified"}
        self.schemas["OperationInvestigationApplicability"]["properties"]["state"]["enum"].append("authorized")
        problems = self.problems()
        self.assertTrue(any("live current tool-schema" in p for p in problems))
        self.assertTrue(any("distinct evidence states" in p for p in problems))

    def test_generations_versions_and_rpc_codes_keep_exact_int64_strings(self):
        for component, field in (("Operation", "generation"), ("Attempt", "generation"), ("Attempt", "version"), ("Attempt", "rpc_error_code"), ("OriginalRun", "current_generation")):
            with self.subTest(component=component, field=field):
                changed = copy.deepcopy(self.spec)
                changed["components"]["schemas"]["OperationInvestigation" + component]["properties"][field] = {"type": "integer", "format": "int64"}
                self.assertTrue(any("exact decimal int64" in p for p in _check_operation_investigation_contract(changed)))

    def test_overflow_leading_zeros_or_zero_versions_are_rejected(self):
        for component, field, pattern in (("Operation", "generation", "^[0-9]+$"), ("Attempt", "version", "^(?:0|[1-9][0-9]*)$")):
            with self.subTest(component=component, field=field):
                changed = copy.deepcopy(self.spec)
                changed["components"]["schemas"]["OperationInvestigation" + component]["properties"][field]["pattern"] = pattern
                self.assertTrue(any("exact decimal int64" in p for p in _check_operation_investigation_contract(changed)))

    def test_fixed_guidance_and_coverage_enums_follow_source(self):
        self.schemas["OperationInvestigationNextStep"]["properties"]["code"]["enum"].append("resume_automatically")
        self.schemas["OperationInvestigationCoverage"]["properties"]["attempts"]["enum"].remove("partial")
        problems = self.problems()
        self.assertTrue(any("fixed Go guidance" in p for p in problems))
        self.assertTrue(any("shared UI vocabulary" in p for p in problems))

    def test_nontransactional_and_external_effect_limits_are_required(self):
        limits = self.schemas["OperationInvestigation"]["properties"]["limitations"]
        limits["uniqueItems"] = False
        limits["items"]["enum"].remove("external_effects_not_verified")
        self.assertTrue(any("bounded nontransactional non-authorizing limits" in p for p in self.problems()))

    def test_mutations_and_unscoped_routes_are_not_added(self):
        self.spec["paths"][self.admin_path]["post"] = {}
        self.spec["paths"]["/operation-investigations/pending-actions/{id}"] = {}
        problems = self.problems()
        self.assertTrue(any("read-only GET" in p for p in problems))
        self.assertTrue(any("only four Admin/Review" in p for p in problems))

    def test_read_budget_no_override_query_and_typed_success_stay_fixed(self):
        operation = self.spec["paths"][self.admin_path]["get"]
        operation["x-runkite-read-deadline-seconds"] = 60
        operation["requestBody"] = {"required": True}
        operation["parameters"].append({"name": "callback_url", "in": "query"})
        operation["responses"]["200"]["content"]["application/json"]["schema"] = {"type": "object"}
        problems = self.problems()
        for phrase in ("five-second bounded reads", "tenant selection", "shared typed metadata"):
            self.assertTrue(any(phrase in p for p in problems))

    def test_failures_and_success_remain_uncached(self):
        for status in ("200", "403", "404", "503"):
            with self.subTest(status=status):
                changed = copy.deepcopy(self.spec)
                changed["paths"][self.review_path]["get"]["responses"][status].pop("headers")
                self.assertTrue(any("uncached generic evidence handling" in p for p in _check_operation_investigation_contract(changed)))


class PolicyPublicationContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi-admin.json").read_text())

    def problems(self):
        return _check_policy_publication_contract(self.spec)

    def test_current_contract(self):
        self.assertEqual(self.problems(), [])

    def test_expected_head_and_rows_cannot_be_optional_or_generic(self):
        schema = self.spec["components"]["schemas"]["PolicyPublicationExpected"]
        schema["required"].remove("head")
        schema["properties"]["head"] = {"$ref": "#/components/schemas/PolicyHistoryHead"}
        schema["properties"]["rows_fingerprint"] = {"type": "string"}
        problems = self.problems()
        for phrase in ("required fields differ", "positive-generation", "timestamp-bearing rows"):
            self.assertTrue(any(phrase in p for p in problems))

    def test_complete_preview_and_candidate_cannot_be_replaced_by_a_patch(self):
        schemas = self.spec["components"]["schemas"]
        schemas["PolicyPublicationRequest"]["properties"]["preview"] = {"type": "object"}
        schemas["PolicyPublicationOverlaySet"]["required"].remove("mandatory_hitl")
        schemas["PolicyPublicationOverlaySet"]["properties"]["grants"]["type"] = ["array", "null"]
        problems = self.problems()
        self.assertTrue(any("complete typed preview" in p for p in problems))
        self.assertTrue(any("both complete non-null" in p for p in problems))

    def test_no_body_actor_or_undeclared_authority_override(self):
        request = self.spec["components"]["schemas"]["PolicyPublicationRequest"]
        request["additionalProperties"] = True
        request["properties"]["actor"] = {"type": "string"}
        request["properties"]["ignore_source_conflict"] = {"type": "boolean"}
        problems = self.problems()
        self.assertTrue(any("fields or required fields differ" in p for p in problems))
        self.assertTrue(any("undeclared publication payloads" in p for p in problems))

    def test_operation_identity_cannot_be_an_arbitrary_string_or_nullable(self):
        for name in ("PolicyPublicationRequest", "PolicyPublicationReceipt"):
            with self.subTest(name=name):
                original = self.spec["components"]["schemas"][name]["properties"]["operation_id"]
                self.spec["components"]["schemas"][name]["properties"]["operation_id"] = {"type": ["string", "null"]}
                self.assertTrue(any("canonical nonzero operation UUIDs" in p for p in self.problems()))
                self.spec["components"]["schemas"][name]["properties"]["operation_id"] = original

    def test_restore_origin_stays_required_nullable_and_canonical(self):
        for name in ("PolicyPublicationRequest", "PolicyPublicationSource", "PolicyPublicationReceipt"):
            with self.subTest(name=name):
                changed = copy.deepcopy(self.spec)
                changed["components"]["schemas"][name]["required"].remove("restore_from_publication_id")
                changed["components"]["schemas"][name]["properties"]["restore_from_publication_id"] = {"type": "string"}
                problems = _check_policy_publication_contract(changed)
                self.assertTrue(any("required fields differ" in p for p in problems))
                self.assertTrue(any("required nullable canonical restore" in p for p in problems))

    def test_storage_receipt_cannot_be_promoted_to_execution_or_fleet_authority(self):
        schemas = self.spec["components"]["schemas"]
        schemas["PolicyPublicationResponse"]["properties"]["authorizes_execution"]["const"] = True
        schemas["PolicyPublicationResponse"]["properties"]["local_application"] = {"$ref": "#/components/schemas/PolicyPublicationReceipt"}
        schemas["PolicyPublicationApplication"]["properties"]["state"]["enum"].append("fleet_applied")
        problems = self.problems()
        for phrase in ("must not grant execution", "separate durable receipt", "matching receipt, newer state"):
            self.assertTrue(any(phrase in p for p in problems))

    def test_local_missing_authority_cannot_be_invented_by_generic_payload(self):
        schema = self.spec["components"]["schemas"]["PolicyPublicationApplication"]
        schema["properties"]["overlay_authority"] = {"type": "object"}
        schema["properties"]["policy_revision"] = {"type": "string"}
        self.assertTrue(any("separately nullable typed local authority" in p for p in self.problems()))

    def test_publication_keeps_stricter_sql_identity_bounds(self):
        for name in ("PolicyPublicationGrant", "PolicyPublicationHITL"):
            self.spec["components"]["schemas"][name]["properties"]["tenant_id"]["maxLength"] = 256
        self.assertTrue(any("SQL-compatible publication identity bounds" in p for p in self.problems()))

    def test_unknown_commit_requires_a_distinct_recovery_code(self):
        schema = self.spec["components"]["schemas"]["PolicyPublicationError"]
        schema["properties"]["code"]["enum"].remove("publication_commit_unknown")
        self.assertTrue(any("including commit-unknown" in p for p in self.problems()))

    def test_middleware_authorization_error_shape_stays_documented(self):
        route = self.spec["paths"]["/admin-api/policy-publication"]
        route["post"]["responses"]["403"]["content"]["application/json"]["schema"] = {"$ref": "#/components/schemas/PolicyPublicationError"}
        self.assertTrue(any("handler and middleware authorization errors" in p for p in self.problems()))

    def test_explicit_admin_and_cookie_csrf_remain_required(self):
        route = self.spec["paths"]["/admin-api/policy-publication"]
        route["get"]["x-runkite-access"]["explicit_admin"] = False
        route["post"]["security"] = [{"AdminSessionAuth": []}]
        problems = self.problems()
        self.assertTrue(any("independently of legacy mode" in p for p in problems))
        self.assertTrue(any("CSRF together with the Admin cookie" in p for p in problems))

    def test_publication_route_cannot_escape_admin_or_lose_typed_uncached_response(self):
        route = self.spec["paths"]["/admin-api/policy-publication"]
        route["delete"] = {}
        route["post"]["responses"]["200"] = {}
        route["post"]["requestBody"]["required"] = False
        self.spec["paths"]["/review-api/policy-publication"] = {}
        problems = self.problems()
        for phrase in ("only the Admin GET", "typed projection", "no-store", "strict typed JSON request", "tenant Review analogue"):
            self.assertTrue(any(phrase in p for p in problems))


class OverlayAuthorityContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi-admin.json").read_text())

    def test_current_contract(self):
        self.assertEqual(_check_overlay_authority_contract(self.spec), [])

    def test_unknown_authority_modes_and_payloads_are_rejected(self):
        authority = self.spec["components"]["schemas"]["OverlayAuthority"]
        authority["properties"]["mode"]["enum"].append("fleet_qualified")
        authority["additionalProperties"] = True
        authority["properties"]["execution_token"] = {"type": "string"}
        problems = _check_overlay_authority_contract(self.spec)
        for phrase in ("known content-only", "undeclared authority payloads", "fields or required fields differ"):
            self.assertTrue(any(phrase in p for p in problems))

    def test_nullable_head_must_still_be_present(self):
        self.spec["components"]["schemas"]["OverlayAuthority"]["required"].remove("head")
        self.assertTrue(any("required fields differ" in p for p in _check_overlay_authority_contract(self.spec)))

    def test_content_only_and_sql_head_shapes_cannot_be_interchanged(self):
        for index, head in ((0, {"$ref": "#/components/schemas/OverlayAuthorityHead"}), (1, {"type": "null"})):
            with self.subTest(index=index):
                changed = copy.deepcopy(self.spec)
                changed["components"]["schemas"]["OverlayAuthority"]["oneOf"][index]["properties"]["head"] = head
                self.assertTrue(any("mode must distinguish" in p for p in _check_overlay_authority_contract(changed)))

    def test_sql_head_is_closed_and_complete(self):
        head = self.spec["components"]["schemas"]["OverlayAuthorityHead"]
        head["required"].remove("committed_at")
        head["additionalProperties"] = True
        problems = _check_overlay_authority_contract(self.spec)
        self.assertTrue(any("required fields differ" in p for p in problems))
        self.assertTrue(any("undeclared authority payloads" in p for p in problems))

    def test_generation_cannot_round_overflow_or_accept_noncanonical_values(self):
        for replacement in ({"type": "integer"}, {"type": "string", "minLength": 1, "maxLength": 19, "pattern": "^[0-9]{1,19}$"},
                            {"type": "string", "minLength": 1, "maxLength": 19, "pattern": "^[1-9][0-9]{0,18}$"}):
            with self.subTest(replacement=replacement):
                changed = copy.deepcopy(self.spec)
                changed["components"]["schemas"]["OverlayAuthorityHead"]["properties"]["generation"] = replacement
                self.assertTrue(any("exact positive decimal" in p for p in _check_overlay_authority_contract(changed)))

    def test_head_identity_and_fingerprint_are_not_generic_text(self):
        head = self.spec["components"]["schemas"]["OverlayAuthorityHead"]["properties"]
        head["lineage_id"] = {"type": "string", "format": "uuid"}
        head["content_digest"] = {"type": "string"}
        head["rows_fingerprint"]["pattern"] = "^g:0|m:0$"
        head["committed_at"] = {"type": "string"}
        problems = _check_overlay_authority_contract(self.spec)
        for phrase in ("canonical nonzero UUID", "policy-content-v1", "literal separator", "commit timestamp"):
            self.assertTrue(any(phrase in p for p in problems))

    def test_consumers_keep_authority_optional_and_typed(self):
        for name, field in (("SecurityPosturePolicy", "overlay_authority"), ("PolicyPreviewSource", "overlay_authority"),
                            ("PolicyPreviewReport", "baseline_overlay_authority")):
            with self.subTest(name=name):
                changed = copy.deepcopy(self.spec)
                changed["components"]["schemas"][name]["required"].append(field)
                changed["components"]["schemas"][name]["properties"][field] = {"type": "object"}
                self.assertTrue(any("optional typed local" in p for p in _check_overlay_authority_contract(changed)))


class PolicyHistoryContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi-admin.json").read_text())

    def test_current_contract(self):
        self.assertEqual(_check_policy_history_contract(self.spec), [])

    def test_storage_cannot_claim_runtime_authority(self):
        self.spec["components"]["schemas"]["PolicyHistoryResponse"]["properties"]["runtime_authority_bound"]["const"] = True
        self.assertTrue(any("non-authorizing" in p for p in _check_policy_history_contract(self.spec)))

    def test_exact_generation_and_literal_fingerprint(self):
        head = self.spec["components"]["schemas"]["PolicyHistoryHead"]["properties"]
        head["generation"] = {"type": "integer"}
        head["rows_fingerprint"]["pattern"] = "^g:0|m:0$"
        problems = _check_policy_history_contract(self.spec)
        self.assertTrue(any("exact decimal" in p for p in problems))
        self.assertTrue(any("literal separator" in p for p in problems))

    def test_private_fields_cannot_leak(self):
        self.spec["components"]["schemas"]["PolicyHistoryEntry"]["properties"]["request_digest"] = {"type": "string"}
        self.assertTrue(any("fields differ" in p for p in _check_policy_history_contract(self.spec)))

    def test_only_authenticated_get_has_a_typed_uncached_response(self):
        operation = self.spec["paths"]["/admin-api/policy-history"]["get"]
        operation["security"] = [{"AdminCSRF": []}]
        operation["responses"]["200"] = {}
        self.spec["paths"]["/admin-api/policy-history"]["post"] = {}
        self.spec["paths"]["/review-api/policy-history"] = {}
        problems = _check_policy_history_contract(self.spec)
        for phrase in ("only the Admin GET", "Admin authentication", "typed projection", "no-store", "another API surface"):
            self.assertTrue(any(phrase in p for p in problems))


class PolicyPreviewContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi-admin.json").read_text())

    def test_current_contract(self):
        self.assertEqual(_check_policy_preview_contract(self.spec), [])

    def test_source_binding_and_candidate_pair_cannot_be_optional(self):
        request = self.spec["components"]["schemas"]["PolicyPreviewRequest"]
        request["required"].remove("expected_source_digest")
        request["properties"]["expected_policy_revision"] = {"type": "string"}
        self.spec["components"]["schemas"]["PolicyPreviewOverlaySet"]["properties"]["grants"]["type"] = ["array", "null"]
        problems = _check_policy_preview_contract(self.spec)
        self.assertTrue(any("required fields differ" in p for p in problems))
        self.assertTrue(any("source binding" in p for p in problems))
        self.assertTrue(any("replacement arrays" in p for p in problems))

    def test_no_publication_or_authorization_claim(self):
        report = self.spec["components"]["schemas"]["PolicyPreviewReport"]["properties"]
        report["applied"]["const"] = True
        report["authorizes_execution"]["const"] = True
        report["omitted_live_gates"]["const"].remove("credentials")
        problems = _check_policy_preview_contract(self.spec)
        for phrase in ("non-authorizing", "applied publication", "omitted live gates"):
            self.assertTrue(any(phrase in p for p in problems))

    def test_candidate_revision_cannot_claim_a_future_committed_publication(self):
        report = self.spec["components"]["schemas"]["PolicyPreviewReport"]
        report["required"].remove("candidate_revision_scope")
        report["properties"]["candidate_revision_scope"]["const"] = "committed_publication"
        problems = _check_policy_preview_contract(self.spec)
        self.assertTrue(any("required fields differ" in p for p in problems))
        self.assertTrue(any("explicitly hypothetical" in p for p in problems))

    def test_indeterminate_cannot_mean_allow(self):
        self.spec["components"]["schemas"]["PolicyPreviewOutcome"]["oneOf"].pop()
        self.assertTrue(any("indeterminate outcome" in p for p in _check_policy_preview_contract(self.spec)))

    def test_private_source_payload_cannot_leak(self):
        source = self.spec["components"]["schemas"]["PolicyPreviewSource"]
        source["properties"]["webhook_secret"] = {"type": "string"}
        source["additionalProperties"] = True
        problems = _check_policy_preview_contract(self.spec)
        self.assertTrue(any("fields differ" in p for p in problems))
        self.assertTrue(any("undeclared preview" in p for p in problems))

    def test_csrf_is_not_an_authentication_alternative(self):
        path = self.spec["paths"]["/admin-api/policy-preview"]
        for method in ("get", "post"):
            path[method]["security"] = [{"AdminCSRF": []}]
        problems = _check_policy_preview_contract(self.spec)
        self.assertEqual(sum("must retain Admin authentication" in p for p in problems), 2)

    def test_actual_endpoint_and_cookie_csrf_remain_checked(self):
        path = self.spec["paths"]["/admin-api/policy-preview"]
        path["post"]["security"] = [{"AdminSessionAuth": []}]
        path["post"]["requestBody"]["content"]["application/json"]["schema"] = {}
        path["get"]["responses"]["200"]["headers"] = {}
        self.spec["paths"]["/review-api/policy-preview"] = {}
        problems = _check_policy_preview_contract(self.spec)
        for phrase in ("CSRF", "typed source-bound request", "no-store", "another API surface"):
            self.assertTrue(any(phrase in p for p in problems))


class SecurityPostureContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi-admin.json").read_text())

    def test_current_contract(self):
        self.assertEqual(_check_security_posture_contract(self.spec), [])

    def test_check_start_cannot_disappear_behind_apply_time(self):
        del self.spec["components"]["schemas"]["SecurityPostureOverlays"]["properties"]["last_successful_check_started_at"]
        self.assertTrue(any("fields differ" in p for p in _check_security_posture_contract(self.spec)))

    def test_unobserved_application_time_cannot_be_required(self):
        self.spec["components"]["schemas"]["SecurityPostureOverlays"]["required"].append("last_applied_at")
        self.assertTrue(any("required fields differ" in p for p in _check_security_posture_contract(self.spec)))

    def test_unknown_worker_state_cannot_be_documented_as_healthy(self):
        self.spec["components"]["schemas"]["SecurityPostureWorkers"]["properties"]["state"] = {"type": "string"}
        self.assertTrue(any("unobserved readiness" in p for p in _check_security_posture_contract(self.spec)))

    def test_report_cannot_accept_arbitrary_payload_bags(self):
        self.spec["components"]["schemas"]["SecurityPosture"]["additionalProperties"] = True
        self.assertTrue(any("undeclared posture payloads" in p for p in _check_security_posture_contract(self.spec)))

    def test_posture_is_read_only_and_admin_only(self):
        self.spec["paths"]["/admin-api/security-posture"]["post"] = {}
        self.spec["paths"]["/review-api/security-posture"] = {}
        problems = _check_security_posture_contract(self.spec)
        self.assertTrue(any("only the Admin GET" in p for p in problems))
        self.assertTrue(any("another API surface" in p for p in problems))

    def test_version_scope_cache_and_actual_response_remain_typed(self):
        self.spec["components"]["schemas"]["SecurityPosture"]["properties"]["scope"] = {"type": "string"}
        response = self.spec["paths"]["/admin-api/security-posture"]["get"]["responses"]["200"]
        del response["headers"]
        response["content"]["application/json"]["schema"] = {}
        problems = _check_security_posture_contract(self.spec)
        self.assertTrue(any("HTTP-process" in p for p in problems))
        self.assertTrue(any("no-store" in p for p in problems))
        self.assertTrue(any("typed report" in p for p in problems))


class RunContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi.json").read_text())

    def test_current_contract_covers_go_models(self):
        self.assertEqual(_check_model_contract(self.spec), [])

    def test_missing_resume_capability_is_detected(self):
        del self.spec["components"]["schemas"]["RunCreate"]["properties"]["command"]
        self.assertTrue(any("RunCreate missing Go JSON field command" in p for p in _check_model_contract(self.spec)))

    def test_missing_output_is_detected(self):
        parts = self.spec["components"]["schemas"]["Run"]["allOf"]
        for part in parts:
            part.get("properties", {}).pop("output", None)
        self.assertTrue(any("Run missing Go JSON field output" in p for p in _check_model_contract(self.spec)))

    def test_stream_request_cannot_require_run_response_fields(self):
        schema = self.spec["components"]["schemas"]["RunStream"]["allOf"][1]
        schema["required"] = ["created_at", "status"]
        self.assertTrue(any("requires server-assigned field status" in p for p in _check_model_contract(self.spec)))

    def test_endpoint_drift_is_detected_independently(self):
        op = self.spec["paths"]["/runs/wait"]["post"]
        body = op["requestBody"]["content"]["application/json"]
        body["schema"] = copy.deepcopy(self.spec["components"]["schemas"]["RunCreate"])
        del body["schema"]["properties"]["checkpoint_ref"]
        self.assertTrue(
            any("POST /runs/wait request missing checkpoint_ref" in p for p in _check_model_contract(self.spec))
        )


class ConnectorActionContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi-admin.json").read_text())

    def test_current_metadata_contract_covers_go_models(self):
        self.assertEqual(_check_connector_action_contract(self.spec), [])

    def test_missing_immutable_run_identity_is_detected(self):
        del self.spec["components"]["schemas"]["ConnectorAction"]["properties"]["run_incarnation_id"]
        self.assertTrue(any("missing Go JSON field run_incarnation_id" in problem for problem in _check_connector_action_contract(self.spec)))

    def test_missing_required_evidence_fields_are_detected(self):
        self.spec["components"]["schemas"]["AdminConnectorActionDetail"]["required"].remove("run_available")
        self.assertTrue(any("must require Go JSON field run_available" in problem for problem in _check_connector_action_contract(self.spec)))

    def test_payload_bags_cannot_silently_expand_the_metadata_contract(self):
        action = self.spec["components"]["schemas"]["ConnectorAction"]
        action["additionalProperties"] = True
        action["properties"]["credentials"] = {"type": "object"}
        problems = _check_connector_action_contract(self.spec)
        self.assertTrue(any("must exclude undeclared payload fields" in problem for problem in problems))
        self.assertTrue(any("forbidden payload field credentials" in problem for problem in problems))

    def test_new_go_states_must_be_covered(self):
        self.spec["components"]["schemas"]["ConnectorActionEvent"]["properties"]["state"]["enum"].remove("outcome_unknown")
        self.assertTrue(any("states differ from Go constants" in problem for problem in _check_connector_action_contract(self.spec)))


class RunManifestContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi.json").read_text())

    def test_actual_response_metadata_matches_both_server_models(self):
        self.assertEqual(_check_run_manifest_contract(self.spec), [])
        admin = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi-admin.json").read_text())
        self.assertEqual(_check_run_manifest_contract(admin, "AdminRunView"), [])

    def test_missing_or_untyped_verified_identity_is_detected(self):
        principal = self.spec["components"]["schemas"]["RunManifestPrincipal"]
        del principal["properties"]["verified_identity"]
        problems = _check_run_manifest_contract(self.spec)
        self.assertTrue(any("RunManifestPrincipal fields differ" in problem for problem in problems))
        self.assertTrue(any("verified_identity" in problem for problem in problems))

    def test_unused_manifest_schema_does_not_hide_untyped_response_metadata(self):
        for part in self.spec["components"]["schemas"]["Run"]["allOf"]:
            if "metadata" in part.get("properties", {}):
                part["properties"]["metadata"] = {"type": "object"}
        self.assertTrue(any("response metadata" in problem for problem in _check_run_manifest_contract(self.spec)))

    def test_recovery_modes_cannot_be_required_on_legacy_or_broadened(self):
        manifest = self.spec["components"]["schemas"]["RunManifest"]
        manifest["required"].append("crash_recovery")
        manifest["properties"]["crash_recovery"]["enum"].append("retry_safe")
        problems = _check_run_manifest_contract(self.spec)
        for phrase in ("optional for legacy", "exact reclaim/reconcile"):
            self.assertTrue(any(phrase in problem for problem in problems))

    def test_recovery_evidence_cannot_drop_fields_or_accept_invented_authority(self):
        recovery = self.spec["components"]["schemas"]["RunCrashRecoveryDisposition"]
        recovery["required"].remove("reason")
        recovery["additionalProperties"] = True
        recovery["properties"]["force_resume"] = {"type": "boolean"}
        self.assertTrue(any("complete strict evidence" in p for p in _check_run_manifest_contract(self.spec)))

    def test_recovery_outcome_cannot_imply_known_effect_or_a_resume_handle(self):
        recovery = self.spec["components"]["schemas"]["RunCrashRecoveryDisposition"]["properties"]
        recovery["outcome"]["const"] = "not_executed"
        recovery["mode"]["const"] = "reclaim"
        recovery["observed_at"] = {"type": "string"}
        problems = _check_run_manifest_contract(self.spec)
        for phrase in ("outcome must retain", "mode must retain", "observation must retain"):
            self.assertTrue(any(phrase in p for p in problems))

    def test_recovery_generation_cannot_round_overflow_or_accept_noncanonical_strings(self):
        generation = self.spec["components"]["schemas"]["RunCrashRecoveryDisposition"]["properties"]["attempt_generation"]
        for unsafe in ({"type": "integer"}, {"type": "string", "pattern": "^[0-9]+$", "minLength": 1, "maxLength": 19}):
            with self.subTest(unsafe=unsafe):
                original = generation.copy()
                generation.clear()
                generation.update(unsafe)
                self.assertTrue(any("exact nonnegative int64" in p for p in _check_run_manifest_contract(self.spec)))
                generation.clear()
                generation.update(original)

    def test_unused_recovery_schema_cannot_hide_untyped_run_metadata(self):
        for part in self.spec["components"]["schemas"]["Run"]["allOf"]:
            if "metadata" in part.get("properties", {}):
                del part["properties"]["metadata"]["properties"]["_runkite_crash_recovery"]
        self.assertTrue(any("typed recovery disposition" in p for p in _check_run_manifest_contract(self.spec)))


class ReviewContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi-admin.json").read_text())

    def test_scoped_wire_contract_matches_go(self):
        self.assertEqual(_check_review_contract(self.spec), [])

    def test_missing_scope_or_projection_guard_is_detected(self):
        schema = self.spec["components"]["schemas"]["ReviewPendingAction"]
        del schema["properties"]["tenant_id"]
        schema["additionalProperties"] = True
        problems = _check_review_contract(self.spec)
        self.assertTrue(any("fields differ" in p for p in problems))
        self.assertTrue(any("exclude undeclared" in p for p in problems))

    def test_admin_auth_cannot_be_documented_as_review_auth(self):
        self.spec["paths"]["/review-api/pending-actions"]["get"]["security"] = [{"BearerAuth": []}]
        self.assertTrue(any("unscoped authentication" in p for p in _check_review_contract(self.spec)))

    def test_review_cookie_mutation_requires_csrf(self):
        op = self.spec["paths"]["/review-api/pending-actions/{id}/approve"]["post"]
        op["security"] = [{"ReviewSessionAuth": []}]
        self.assertTrue(any("missing CSRF" in p for p in _check_review_contract(self.spec)))

    def test_no_default_open_or_admin_cookie_alias(self):
        self.spec["components"]["schemas"]["ReviewSessionStatus"]["properties"]["auth_required"]["const"] = False
        self.spec["components"]["securitySchemes"]["ReviewSessionAuth"]["name"] = "runkite_admin_session"
        problems = _check_review_contract(self.spec)
        self.assertTrue(any("default-open" in p for p in problems))
        self.assertTrue(any("separate cookie" in p for p in problems))


class ProviderVerificationContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi-admin.json").read_text())

    def test_fixed_provider_contract_matches_source(self):
        self.assertEqual(_check_provider_verification_contract(self.spec), [])

    def test_provider_success_cannot_claim_current_database_access(self):
        props = self.spec["components"]["schemas"]["ProviderCheckReceipt"]["properties"]
        props["database_access"] = {"type": "string", "const": "verified"}
        props["scope"] = {"type": "string", "const": "current_fleet"}
        self.assertTrue(any("database access unverified" in p for p in _check_provider_verification_contract(self.spec)))

    def test_arbitrary_destinations_and_credentials_are_not_supported_inputs(self):
        self.spec["components"]["schemas"]["ProviderCheckRequest"]["properties"]["url"] = {"type": "string"}
        self.spec["components"]["schemas"]["ProviderCheckReceipt"]["properties"]["token"] = {"type": "string"}
        problems = _check_provider_verification_contract(self.spec)
        self.assertTrue(any("credential overrides" in p for p in problems))
        self.assertTrue(any("forbidden provider" in p for p in problems))

    def test_review_and_failure_evidence_stay_separate(self):
        self.spec["components"]["schemas"]["CredentialLeaseView"]["properties"]["provider_check"] = {"type": "object"}
        self.spec["paths"]["/admin-api/credential-leases/{id}/check-provider"]["post"]["responses"]["503"]["content"]["application/json"]["schema"] = {"type": "object"}
        problems = _check_provider_verification_contract(self.spec)
        self.assertTrue(any("Review lease view" in p for p in problems))
        self.assertTrue(any("preserve typed receipt" in p for p in problems))


class CredentialHealthContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi-admin.json").read_text())

    def test_safe_transient_evidence_matches_source(self):
        self.assertEqual(_check_credential_health_contract(self.spec), [])

    def test_health_cannot_claim_live_access_or_verification_time(self):
        access = self.spec["components"]["schemas"]["CredentialAccessVerificationEvidence"]["properties"]
        access["state"] = {"type": "string", "enum": ["verified", "unverified"]}
        access["checked_at"] = {"type": "string", "format": "date-time"}
        problems = _check_credential_health_contract(self.spec)
        self.assertTrue(any("remain unverified" in p for p in problems))
        self.assertTrue(any("cannot invent verification timestamps" in p for p in problems))

    def test_safe_record_and_projection_cannot_expose_provider_configuration(self):
        schemas = self.spec["components"]["schemas"]
        schemas["CredentialLeaseView"]["properties"]["protected_handle"] = {"type": "string"}
        schemas["CredentialProviderReferenceEvidence"]["properties"]["token_file"] = {"type": "string"}
        schemas["CredentialHealthEvidence"]["additionalProperties"] = True
        problems = _check_credential_health_contract(self.spec)
        self.assertTrue(any("only safe record fields" in p for p in problems))
        self.assertTrue(any("fields differ from Go health" in p for p in problems))
        self.assertTrue(any("exclude undeclared" in p for p in problems))

    def test_both_surfaces_must_return_scoped_typed_views(self):
        self.spec["paths"]["/review-api/credential-leases"]["get"]["responses"]["200"]["content"]["application/json"]["schema"] = {"type": "array", "items": {"type": "object"}}
        self.spec["components"]["schemas"]["CredentialHealthEvidence"]["properties"]["scope"] = {"type": "string", "const": "fleet"}
        problems = _check_credential_health_contract(self.spec)
        self.assertTrue(any("bounded typed" in p for p in problems))
        self.assertTrue(any("serving-replica scope" in p for p in problems))


class SecurityCompletionContractTests(unittest.TestCase):
    def setUp(self):
        self.spec = json.loads((Path(__file__).resolve().parents[2] / "spec/openapi-admin.json").read_text())

    def test_current_security_contract_matches_source(self):
        self.assertEqual(_check_security_completion_contract(self.spec), [])

    def test_missing_quorum_and_review_history_are_detected(self):
        del self.spec["components"]["schemas"]["PendingAction"]["properties"]["approvals"]
        self.spec["components"]["schemas"]["ReviewPendingAction"]["properties"]["required_approvals"]["maximum"] = 999
        problems = _check_security_completion_contract(self.spec)
        self.assertTrue(any("fields differ" in p for p in problems))
        self.assertTrue(any("quorum must remain bounded" in p for p in problems))

    def test_cleanup_and_delivery_authority_cannot_enter_public_metadata(self):
        for name, field in (("CredentialLease", "protected_handle"), ("ActionDelivery", "claim_token")):
            self.spec["components"]["schemas"][name]["properties"][field] = {"type": "string"}
        problems = _check_security_completion_contract(self.spec)
        self.assertTrue(any("forbidden secret/authority field protected_handle" in p for p in problems))
        self.assertTrue(any("forbidden secret/authority field claim_token" in p for p in problems))

    def test_export_payload_cannot_become_an_untyped_bag(self):
        self.spec["components"]["schemas"]["ActionDelivery"]["properties"]["payload"] = {"type": "object", "additionalProperties": True}
        self.assertTrue(any("bounded typed" in p for p in _check_security_completion_contract(self.spec)))

    def test_future_or_missing_revisions_cannot_be_documented_as_supported(self):
        self.spec["components"]["schemas"]["PendingAction"]["properties"]["target_revision"]["pattern"] = "^target-v[123456]-[0-9a-f]{64}$"
        del self.spec["components"]["schemas"]["ConnectorAction"]["properties"]["policy_revision"]
        problems = _check_security_completion_contract(self.spec)
        self.assertTrue(any("target revision" in p for p in problems))
        self.assertTrue(any("policy revision" in p for p in problems))

    def test_review_cannot_gain_lease_mutation_routes(self):
        self.spec["paths"]["/review-api/credential-leases/{id}"]["post"] = {"responses": {}}
        self.assertTrue(any("must not grant Review" in p for p in _check_security_completion_contract(self.spec)))

    def test_explicit_tenant_and_admin_cookie_csrf_are_required(self):
        op = self.spec["paths"]["/admin-api/action-deliveries/{id}/retry"]["post"]
        op["parameters"] = [p for p in op["parameters"] if p["name"] != "tenant_id"]
        op["security"] = [{"AdminSessionAuth": []}]
        problems = _check_security_completion_contract(self.spec)
        self.assertTrue(any("explicit tenant" in p for p in problems))
        self.assertTrue(any("missing CSRF" in p for p in problems))

    def test_unknown_lifecycle_states_and_unbounded_delivery_pages_are_detected(self):
        self.spec["components"]["schemas"]["CredentialLease"]["properties"]["state"]["enum"].remove("issuance_unknown")
        for param in self.spec["paths"]["/admin-api/action-deliveries"]["get"]["parameters"]:
            if param["name"] == "limit":
                param["schema"]["maximum"] = 10000
        problems = _check_security_completion_contract(self.spec)
        self.assertTrue(any("states differ" in p for p in problems))
        self.assertTrue(any("pagination must remain bounded" in p for p in problems))


if __name__ == "__main__":
    unittest.main()
