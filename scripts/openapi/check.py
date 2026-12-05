#!/usr/bin/env python3
"""Verify every Go route extracted by extract.py appears in the appropriate
OpenAPI spec (after path-param normalization).

Exit 0 if complete; exit 1 with a missing-route listing otherwise.
"""

import copy
import json
import re
import sys
from pathlib import Path

# Allow importing extract from the same directory
sys.path.insert(0, str(Path(__file__).resolve().parent))
from extract import extract_routes  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parent.parent.parent
SPEC_DIR = REPO_ROOT / "spec"


def _spec_methods_paths(spec: dict) -> set[str]:
    """Return a set of 'METHOD /path' from an OpenAPI spec."""
    result: set[str] = set()
    for path, item in spec.get("paths", {}).items():
        for method in ("get", "put", "post", "delete", "patch", "head", "options", "trace"):
            if method in item:
                result.add(f"{method.upper()} {path}")
    return result


def _load_spec(name: str) -> dict:
    p = SPEC_DIR / name
    if not p.exists():
        print(f"ERROR: {p} not found — run `python3 scripts/openapi/build.py` first", file=sys.stderr)
        sys.exit(1)
    return json.loads(p.read_text())


def _collect_refs(obj, acc: set[str] | None = None) -> set[str]:
    if acc is None:
        acc = set()
    if isinstance(obj, dict):
        if "$ref" in obj and isinstance(obj["$ref"], str):
            acc.add(obj["$ref"])
        for v in obj.values():
            _collect_refs(v, acc)
    elif isinstance(obj, list):
        for v in obj:
            _collect_refs(v, acc)
    return acc


def _check_spec_integrity(name: str, spec: dict) -> list[str]:
    """Return human-readable integrity problems (duplicate operationIds, broken $refs)."""
    problems: list[str] = []
    seen: dict[str, str] = {}
    for path, item in spec.get("paths", {}).items():
        for method, op in item.items():
            if method not in ("get", "put", "post", "delete", "patch", "head", "options", "trace"):
                continue
            if not isinstance(op, dict):
                continue
            parameters: set[tuple[str, str]] = set()
            for parameter in op.get("parameters", []):
                location, param_name = parameter.get("in", ""), parameter.get("name", "")
                if not location or not param_name:
                    continue
                key = (location, param_name.lower() if location == "header" else param_name)
                if key in parameters:
                    problems.append(f"{name}: {method.upper()} {path} duplicates parameter {param_name!r}")
                parameters.add(key)
            oid = op.get("operationId")
            if not oid:
                problems.append(f"{name}: {method.upper()} {path} missing operationId")
                continue
            prev = seen.get(oid)
            if prev:
                problems.append(f"{name}: duplicate operationId {oid!r} ({prev} and {method.upper()} {path})")
            else:
                seen[oid] = f"{method.upper()} {path}"

    schemas = set(spec.get("components", {}).get("schemas", {}))
    responses = set(spec.get("components", {}).get("responses", {}))
    for ref in _collect_refs(spec):
        if ref.startswith("#/components/schemas/"):
            n = ref.rsplit("/", 1)[-1]
            if n not in schemas:
                problems.append(f"{name}: broken $ref {ref}")
        elif ref.startswith("#/components/responses/"):
            n = ref.rsplit("/", 1)[-1]
            if n not in responses:
                problems.append(f"{name}: broken $ref {ref}")
    return problems


def _schema_shape(spec: dict, schema: dict, seen: frozenset[str] = frozenset()) -> tuple[set[str], set[str]]:
    """Collect object properties and requirements through local refs/allOf."""
    fields = set(schema.get("properties", {}))
    required = set(schema.get("required", []))
    ref = schema.get("$ref", "")
    if ref.startswith("#/components/schemas/") and ref not in seen:
        target = spec.get("components", {}).get("schemas", {}).get(ref.rsplit("/", 1)[-1], {})
        nested_fields, nested_required = _schema_shape(spec, target, seen | {ref})
        fields.update(nested_fields)
        required.update(nested_required)
    for part in schema.get("allOf", []):
        nested_fields, nested_required = _schema_shape(spec, part, seen)
        fields.update(nested_fields)
        required.update(nested_required)
    return fields, required


def _check_model_contract(spec: dict) -> list[str]:
    """Catch field drift that route coverage cannot detect."""
    source = (REPO_ROOT / "internal" / "models" / "models.go").read_text()
    schemas = spec.get("components", {}).get("schemas", {})
    problems = []
    for model in ("RunCreate", "Run"):
        match = re.search(r"^type " + model + r" struct \{\n(.*?)^\}", source, re.M | re.S)
        if match is None:
            problems.append(f"cannot find Go model {model}")
            continue
        wire = set(re.findall(r'`json:"([^",]+)', match.group(1))) - {"-"}
        fields, _ = _schema_shape(spec, schemas.get(model, {}))
        for field in sorted(wire - fields):
            problems.append(f"openapi.json: {model} missing Go JSON field {field}")

    # Validate the actual endpoint request schema, including inherited fields.
    paths = (
        "/runs",
        "/runs/stream",
        "/runs/wait",
        "/threads/{thread_id}/runs",
        "/threads/{thread_id}/runs/stream",
        "/threads/{thread_id}/runs/wait",
    )
    expected, _ = _schema_shape(spec, schemas.get("RunCreate", {}))
    for path in paths:
        request = spec.get("paths", {}).get(path, {}).get("post", {}).get("requestBody", {})
        body = request.get("content", {}).get("application/json", {}).get("schema", {})
        fields, required = _schema_shape(spec, body)
        for field in sorted(expected - fields):
            problems.append(f"openapi.json: POST {path} request missing {field}")
        for field in sorted(required & {"created_at", "updated_at", "status", "run_id"}):
            problems.append(f"openapi.json: POST {path} requires server-assigned field {field}")
    return problems


def _check_run_manifest_contract(spec: dict, run_model: str = "Run") -> list[str]:
    """Keep the authenticated principal marker visible in actual response metadata."""
    source = (REPO_ROOT / "internal/models/models.go").read_text()
    schemas = spec.get("components", {}).get("schemas", {})
    problems = []
    for model in ("RunManifest", "RunManifestPrincipal"):
        match = re.search(r"^type " + model + r" struct \{\n(.*?)^\}", source, re.M | re.S)
        if not match:
            problems.append(f"cannot find Go model {model}")
            continue
        tags = re.findall(r'`json:"([^"`]+)"', match.group(1))
        expected = {tag.split(",", 1)[0] for tag in tags} - {"-"}
        expected_required = {tag.split(",", 1)[0] for tag in tags if "omitempty" not in tag.split(",")[1:]} - {"-"}
        schema = schemas.get(model, {})
        fields, required = _schema_shape(spec, schema)
        if fields != expected:
            problems.append(f"{model} fields differ from Go model")
        if required != expected_required:
            problems.append(f"{model} required fields differ from Go model")
        if schema.get("additionalProperties") is not False:
            problems.append(f"{model} must exclude undeclared authority fields")
    verified = schemas.get("RunManifestPrincipal", {}).get("properties", {}).get("verified_identity", {})
    if verified.get("type") != "boolean":
        problems.append("RunManifestPrincipal verified_identity must remain an optional boolean")
    principal = schemas.get("RunManifest", {}).get("properties", {}).get("principal", {})
    if principal.get("$ref") != "#/components/schemas/RunManifestPrincipal":
        problems.append("RunManifest principal must use the typed principal contract")
    mode = schemas.get("RunManifest", {}).get("properties", {}).get("crash_recovery", {})
    if mode.get("type") != "string" or mode.get("enum") != ["reclaim", "reconcile"]:
        problems.append("RunManifest crash recovery modes must remain exact reclaim/reconcile strings")
    if "crash_recovery" in schemas.get("RunManifest", {}).get("required", []):
        problems.append("RunManifest crash recovery must remain optional for legacy records")
    recovery = schemas.get("RunCrashRecoveryDisposition", {})
    expected_recovery = {"schema_version", "mode", "disposition", "outcome", "attempt_generation", "observed_at", "reason"}
    fields, required = _schema_shape(spec, recovery)
    if fields != expected_recovery or required != expected_recovery or recovery.get("additionalProperties") is not False:
        problems.append("run recovery disposition must retain its complete strict evidence shape")
    props = recovery.get("properties", {})
    for name, value in (("schema_version", 1), ("mode", "reconcile"), ("disposition", "reconciliation_required"),
                        ("outcome", "unknown"), ("reason", "prior_dispatch_may_have_executed")):
        if props.get(name, {}).get("const") != value or props.get(name, {}).get("type") != ("integer" if name == "schema_version" else "string"):
            problems.append(f"run recovery disposition {name} must retain its exact evidence value")
    generation = props.get("attempt_generation", {})
    pattern = generation.get("pattern", "")
    try:
        exact = (isinstance(pattern, str) and pattern.startswith("^") and pattern.endswith("$")
                 and all(re.fullmatch(pattern, v) for v in ("0", "1", "9007199254740993", "9223372036854775807"))
                 and all(not re.fullmatch(pattern, v) for v in ("", "-1", "+1", "01", "1.0", "1e3", " 1", "1 ", "١", "9223372036854775808", "10000000000000000000")))
    except re.error:
        exact = False
    if generation.get("type") != "string" or generation.get("minLength") != 1 or generation.get("maxLength") != 19 or not exact:
        problems.append("run recovery generation must retain exact nonnegative int64 decimal strings")
    if props.get("observed_at") != {"type": "string", "format": "date-time"}:
        problems.append("run recovery observation must retain its timestamp")

    def response_metadata(schema: dict, seen: frozenset[str] = frozenset()) -> list[dict]:
        result = [schema["properties"]["metadata"]] if "metadata" in schema.get("properties", {}) else []
        ref = schema.get("$ref", "")
        if ref.startswith("#/components/schemas/") and ref not in seen:
            result.extend(response_metadata(schemas.get(ref.rsplit("/", 1)[-1], {}), seen | {ref}))
        for part in schema.get("allOf", []):
            result.extend(response_metadata(part, seen))
        return result

    metadata = response_metadata(schemas.get(run_model, {}))
    if not any(item.get("properties", {}).get("run_manifest", {}).get("$ref") == "#/components/schemas/RunManifest" for item in metadata):
        problems.append(f"{run_model} response metadata must expose the typed RunManifest")
    if not any(item.get("properties", {}).get("_runkite_crash_recovery", {}).get("$ref") == "#/components/schemas/RunCrashRecoveryDisposition" for item in metadata):
        problems.append(f"{run_model} response metadata must expose the typed recovery disposition")
    return problems


def _check_connector_action_contract(spec: dict) -> list[str]:
    """Check metadata response coverage against Go tags, including required fields."""
    root = REPO_ROOT
    model_source = (root / "internal/models/connector_action.go").read_text()
    detail_source = (root / "internal/api/admin_connector_actions.go").read_text()
    schemas = spec.get("components", {}).get("schemas", {})
    problems = []
    for model, schema_name, source in (
        ("ConnectorAction", "ConnectorAction", model_source),
        ("ConnectorActionEvent", "ConnectorActionEvent", model_source),
        ("adminConnectorActionDetail", "AdminConnectorActionDetail", detail_source),
    ):
        match = re.search(r"^type " + model + r" struct \{\n(.*?)^\}", source, re.M | re.S)
        if match is None:
            problems.append(f"cannot find Go model {model}")
            continue
        tags = re.findall(r'`json:"([^"`]+)"', match.group(1))
        wire = {tag.split(",", 1)[0] for tag in tags} - {"-"}
        expected_required = {tag.split(",", 1)[0] for tag in tags if "omitempty" not in tag.split(",")[1:]} - {"-"}
        schema = schemas.get(schema_name, {})
        fields, required = _schema_shape(spec, schema)
        for field in sorted(wire - fields):
            problems.append(f"openapi-admin.json: {schema_name} missing Go JSON field {field}")
        for field in sorted(expected_required - required):
            problems.append(f"openapi-admin.json: {schema_name} must require Go JSON field {field}")
        for field in sorted(required - expected_required):
            problems.append(f"openapi-admin.json: {schema_name} incorrectly requires optional field {field}")
        if schema.get("additionalProperties") is not False:
            problems.append(f"openapi-admin.json: {schema_name} must exclude undeclared payload fields")
        if schema_name != "AdminConnectorActionDetail":
            forbidden = fields & {"args", "arguments", "payload", "request_body", "response_body", "credentials", "access_token", "refresh_token", "authorization"}
            for field in sorted(forbidden):
                problems.append(f"openapi-admin.json: {schema_name} exposes forbidden payload field {field}")
    states = set(re.findall(r'ConnectorAction\w+\s*=\s*"([^"\n]+)"', model_source))
    for name in ("ConnectorAction", "ConnectorActionEvent"):
        documented = set(schemas.get(name, {}).get("properties", {}).get("state", {}).get("enum", []))
        if documented != states:
            problems.append(f"openapi-admin.json: {name} states differ from Go constants")
    if "incarnation_id" not in schemas.get("AdminRunView", {}).get("properties", {}):
        problems.append("openapi-admin.json: AdminRunView missing SQL incarnation_id")
    return problems


def _check_overlay_authority_contract(spec: dict) -> list[str]:
    """Keep local runtime binding typed, closed and exact across consumers."""
    source = (REPO_ROOT / "internal/policy/overlay_authority.go").read_text()
    schemas = spec.get("components", {}).get("schemas", {})
    problems = []
    for model, name in (("OverlayAuthoritySnapshot", "OverlayAuthority"),
                        ("OverlayAuthorityHead", "OverlayAuthorityHead")):
        match = re.search(r"^type " + model + r" struct \{\n(.*?)^\}", source, re.M | re.S)
        if not match:
            problems.append(f"cannot find Go authority projection {model}")
            continue
        tags = re.findall(r'`json:"([^"`]+)"', match.group(1))
        expected = {tag.split(",", 1)[0] for tag in tags}
        required = {tag.split(",", 1)[0] for tag in tags if "omitempty" not in tag.split(",")[1:]}
        schema = schemas.get(name, {})
        fields, documented_required = _schema_shape(spec, schema)
        if fields != expected or documented_required != required:
            problems.append(f"{name} fields or required fields differ from Go authority projection")
        if schema.get("type") != "object" or schema.get("additionalProperties") is not False:
            problems.append(f"{name} must exclude undeclared authority payloads")
    authority = schemas.get("OverlayAuthority", {})
    properties = authority.get("properties", {})
    if properties.get("mode") != {"type": "string", "enum": ["content_only", "sql_publication"]}:
        problems.append("overlay authority must retain only known content-only and SQL publication modes")
    head_ref = {"$ref": "#/components/schemas/OverlayAuthorityHead"}
    if properties.get("head") != {"anyOf": [head_ref, {"type": "null"}]}:
        problems.append("overlay authority must retain its required nullable typed head")
    variants = [
        {"properties": {"mode": {"const": "content_only"}, "head": {"type": "null"}}},
        {"properties": {"mode": {"const": "sql_publication"}, "head": head_ref}},
    ]
    if authority.get("oneOf") != variants:
        problems.append("overlay authority mode must distinguish null content-only head from complete SQL publication head")
    head = schemas.get("OverlayAuthorityHead", {}).get("properties", {})
    for name in ("lineage_id", "publication_id"):
        identifier = head.get(name, {})
        if identifier.get("type") != "string" or identifier.get("format") != "uuid" or identifier.get("pattern") != "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$" or identifier.get("not") != {"const": "00000000-0000-0000-0000-000000000000"}:
            problems.append(f"overlay authority {name} must retain canonical nonzero UUID identity")
    generation = head.get("generation", {})
    pattern = generation.get("pattern", "")
    valid = ("1", "2", "9", "10", "99", "100", "9007199254740992", "9007199254740993", "1000000000000000000", "9223372036854775806", "9223372036854775807")
    invalid = ("", "0", "-1", "+1", "01", "1.0", "1e3", " 1", "1 ", "١", "9223372036854775808", "9999999999999999999", "10000000000000000000")
    try:
        exact_range = isinstance(pattern, str) and pattern.startswith("^") and pattern.endswith("$") and all(re.fullmatch(pattern, value) for value in valid) and all(not re.fullmatch(pattern, value) for value in invalid)
    except re.error:
        exact_range = False
    if generation.get("type") != "string" or generation.get("minLength") != 1 or generation.get("maxLength") != 19 or not exact_range:
        problems.append("overlay authority generation must retain exact positive decimal strings through MaxInt64")
    if head.get("content_digest", {}).get("pattern") != "^policy-content-v1-[0-9a-f]{64}$" or head.get("content_digest", {}).get("type") != "string":
        problems.append("overlay authority content digest must retain its exact policy-content-v1 binding")
    if head.get("rows_fingerprint", {}).get("type") != "string" or head.get("rows_fingerprint", {}).get("pattern") != "^g:(0|[0-9a-f]{64})\\|m:(0|[0-9a-f]{64})$":
        problems.append("overlay authority rows fingerprint must retain exact hashes and a literal separator")
    if head.get("committed_at") != {"type": "string", "format": "date-time"}:
        problems.append("overlay authority must retain its typed SQL commit timestamp")
    for name, field in (("SecurityPosturePolicy", "overlay_authority"),
                        ("PolicyPreviewSource", "overlay_authority"),
                        ("PolicyPreviewReport", "baseline_overlay_authority")):
        parent = schemas.get(name, {})
        if parent.get("properties", {}).get(field) != {"$ref": "#/components/schemas/OverlayAuthority"} or field in parent.get("required", []):
            problems.append(f"{name}.{field} must remain optional typed local overlay authority")
    return problems


def _check_security_posture_contract(spec: dict) -> list[str]:
    """Keep the global read-only report bounded and its missing evidence optional."""
    source = (REPO_ROOT / "internal/api/security_posture.go").read_text()
    schemas = spec.get("components", {}).get("schemas", {})
    problems = []
    models = {
        "securityPostureResponse": "SecurityPosture", "securityPostureCaller": "SecurityPostureCaller",
        "securityPostureBackend": "SecurityPostureBackend", "securityPosturePolicy": "SecurityPosturePolicy",
        "securityPostureOverlays": "SecurityPostureOverlays", "securityPostureAudit": "SecurityPostureAudit",
        "securityPostureAuditWrite": "SecurityPostureAuditWrite", "securityPostureEvidence": "SecurityPostureEvidence",
        "securityPostureUnknown": "SecurityPostureUnknown", "securityPostureWorkers": "SecurityPostureWorkers",
    }
    for model, name in models.items():
        match = re.search(r"^type " + model + r" struct \{\n(.*?)^\}", source, re.M | re.S)
        if not match:
            problems.append(f"cannot find Go posture projection {model}")
            continue
        tags = re.findall(r'`json:"([^"`]+)"', match.group(1))
        expected = {tag.split(",", 1)[0] for tag in tags}
        expected_required = {tag.split(",", 1)[0] for tag in tags if "omitempty" not in tag.split(",")[1:]}
        schema = schemas.get(name, {})
        fields, required = _schema_shape(spec, schema)
        if fields != expected:
            problems.append(f"{name} fields differ from Go posture projection")
        if required != expected_required:
            problems.append(f"{name} required fields differ from Go posture projection")
        if schema.get("additionalProperties") is not False:
            problems.append(f"{name} must exclude undeclared posture payloads")
    report = schemas.get("SecurityPosture", {}).get("properties", {})
    if report.get("schema_version", {}).get("const") != 1 or report.get("scope", {}).get("const") != "http_process":
        problems.append("posture must remain a versioned HTTP-process observation")
    for name in ("SecurityPostureWorkers", "SecurityPostureUnknown"):
        if schemas.get(name, {}).get("properties", {}).get("state", {}).get("const") != "unknown":
            problems.append(f"{name} must not invent unobserved readiness")
    path = spec.get("paths", {}).get("/admin-api/security-posture", {})
    methods = set(path) & {"get", "post", "put", "patch", "delete", "head", "options", "trace"}
    if methods != {"get"}:
        problems.append("posture must expose only the Admin GET operation")
    response = path.get("get", {}).get("responses", {}).get("200", {})
    if response.get("content", {}).get("application/json", {}).get("schema", {}).get("$ref") != "#/components/schemas/SecurityPosture":
        problems.append("posture GET must return its typed report")
    if response.get("headers", {}).get("Cache-Control", {}).get("schema", {}).get("const") != "no-store":
        problems.append("posture GET must document no-store")
    for other in spec.get("paths", {}):
        if other != "/admin-api/security-posture" and other.endswith("/security-posture"):
            problems.append("posture must not be exposed through another API surface")
    return problems


def _check_policy_preview_contract(spec: dict) -> list[str]:
    """Keep the offline preview bound to exact source identities and Admin auth."""
    api = (REPO_ROOT / "internal/api/policy_preview.go").read_text()
    core = (REPO_ROOT / "internal/policy/preview_types.go").read_text()
    schemas = spec.get("components", {}).get("schemas", {})
    problems = []
    models = [("policyPreviewSourceResponse", "PolicyPreviewSource", api),
              ("policyPreviewResponse", "PolicyPreviewResponse", api),
              ("policyPreviewError", "PolicyPreviewError", api)]
    models.extend((name, "Policy" + name, core) for name in (
        "PreviewOverlaySet", "PreviewRequest", "PreviewCase", "PreviewInput",
        "PreviewRemoteFixture", "PreviewReport", "PreviewDiff", "PreviewRowDiff",
        "PreviewCaseResult", "PreviewOutcome"))
    for model, name, source in models:
        match = re.search(r"^type " + model + r" struct \{\n(.*?)^\}", source, re.M | re.S)
        if not match:
            problems.append(f"cannot find Go preview projection {model}")
            continue
        tags = re.findall(r'`json:"([^"`]+)"', match.group(1))
        expected = {tag.split(",", 1)[0] for tag in tags}
        expected_required = {tag.split(",", 1)[0] for tag in tags if "omitempty" not in tag.split(",")[1:]}
        schema = schemas.get(name, {})
        fields, required = _schema_shape(spec, schema)
        if fields != expected:
            problems.append(f"{name} fields differ from Go preview projection")
        if required != expected_required:
            problems.append(f"{name} required fields differ from Go preview projection")
        if schema.get("additionalProperties") is not False:
            problems.append(f"{name} must exclude undeclared preview payloads")
    for name in ("PolicyPreviewSource", "PolicyPreviewReport"):
        properties = schemas.get(name, {}).get("properties", {})
        for flag, expected in (("preview_only", True), ("authorizes_execution", False)):
            if properties.get(flag, {}).get("const") is not expected:
                problems.append(f"{name} must remain non-authorizing: {flag}")
    report = schemas.get("PolicyPreviewReport", {}).get("properties", {})
    if report.get("candidate_revision_scope", {}).get("type") != "string" or report.get("candidate_revision_scope", {}).get("const") != "hypothetical_from_baseline":
        problems.append("preview candidate revision must remain explicitly hypothetical from its baseline")
    if report.get("applied", {}).get("const") is not False:
        problems.append("preview must never claim applied publication")
    if report.get("evaluation_scope", {}).get("const") != "active_policy_evaluator":
        problems.append("preview must identify its bounded evaluation scope")
    if report.get("omitted_live_gates", {}).get("const") != ["admission", "audit_persistence", "credentials", "tool_execution", "fleet_rollout"]:
        problems.append("preview must declare omitted live gates")
    for name in ("PolicyPreviewSource", "PolicyPreviewResponse", "PolicyPreviewRequest", "PolicyPreviewReport"):
        if schemas.get(name, {}).get("properties", {}).get("schema_version", {}).get("const") != 1:
            problems.append(f"{name} must retain its supported schema version")
    for name in ("PolicyPreviewSource", "PolicyPreviewResponse"):
        if schemas.get(name, {}).get("properties", {}).get("source", {}).get("const") != "active_http_process_policy":
            problems.append(f"{name} must identify the active HTTP process source")
    for name, field, prefix in (
        ("PolicyPreviewRequest", "expected_source_digest", "preview-source-v1-"),
        ("PolicyPreviewRequest", "expected_policy_revision", "policy-v1-"),
        ("PolicyPreviewSource", "source_digest", "preview-source-v1-"),
        ("PolicyPreviewReport", "source_digest", "preview-source-v1-"),
        ("PolicyPreviewReport", "baseline_policy_revision", "policy-v1-"),
        ("PolicyPreviewReport", "candidate_policy_revision", "policy-v1-"),
        ("PolicyPreviewReport", "baseline_overlay_digest", "preview-overlays-v1-"),
        ("PolicyPreviewReport", "candidate_overlay_digest", "preview-overlays-v1-"),
    ):
        if schemas.get(name, {}).get("properties", {}).get(field, {}).get("pattern") != "^" + prefix + "[0-9a-f]{64}$":
            problems.append(f"{name} {field} must retain exact versioned source binding")
    overlay = schemas.get("PolicyPreviewOverlaySet", {})
    for field in ("grants", "mandatory_hitl"):
        if overlay.get("properties", {}).get(field, {}).get("type") != "array" or field not in overlay.get("required", []):
            problems.append("preview candidate must require both non-null replacement arrays")
    outcome = schemas.get("PolicyPreviewOutcome", {})
    expected_outcomes = [{"properties": {"status": {"const": "determinate"}}, "required": ["effect"]},
                         {"properties": {"status": {"const": "indeterminate"}}, "not": {"required": ["effect"]}}]
    if outcome.get("oneOf") != expected_outcomes:
        problems.append("preview indeterminate outcome must forbid an effect")
    path = spec.get("paths", {}).get("/admin-api/policy-preview", {})
    if set(path) & {"get", "post", "put", "patch", "delete", "head", "options", "trace"} != {"get", "post"}:
        problems.append("preview must expose only Admin GET and offline POST")
    for method, response_name in (("get", "PolicyPreviewSource"), ("post", "PolicyPreviewResponse")):
        operation = path.get(method, {})
        response = operation.get("responses", {}).get("200", {})
        if response.get("content", {}).get("application/json", {}).get("schema", {}).get("$ref") != "#/components/schemas/" + response_name:
            problems.append(f"preview {method.upper()} must return its typed projection")
        if response.get("headers", {}).get("Cache-Control", {}).get("schema", {}).get("const") != "no-store":
            problems.append(f"preview {method.upper()} must document no-store")
        security = operation.get("security", [])
        allowed = {"BearerAuth", "ApiKeyAuth", "AdminSessionAuth", "AdminCSRF"}
        if not security or any(not (set(alternative) & {"BearerAuth", "ApiKeyAuth", "AdminSessionAuth"}) or set(alternative) - allowed for alternative in security):
            problems.append(f"preview {method.upper()} must retain Admin authentication")
        if method == "post" and any("AdminSessionAuth" in alternative and "AdminCSRF" not in alternative for alternative in security):
            problems.append("preview cookie POST missing CSRF")
    request = path.get("post", {}).get("requestBody", {})
    if request.get("required") is not True or request.get("content", {}).get("application/json", {}).get("schema", {}).get("$ref") != "#/components/schemas/PolicyPreviewRequest":
        problems.append("preview POST must require its typed source-bound request")
    for other in spec.get("paths", {}):
        if other != "/admin-api/policy-preview" and other.endswith("/policy-preview"):
            problems.append("preview must not be exposed through another API surface")
    return problems



def _check_policy_publication_contract(spec: dict) -> list[str]:
    """Keep conditional writes, exact retry and local observations distinct."""
    source = (REPO_ROOT / "internal/api/policy_publication.go").read_text()
    schemas = spec.get("components", {}).get("schemas", {})
    problems = []
    for model, name in (
        ("policyPublicationExpected", "PolicyPublicationExpected"),
        ("policyPublicationSourceResponse", "PolicyPublicationSource"),
        ("policyPublicationRequest", "PolicyPublicationRequest"),
        ("policyPublicationReceipt", "PolicyPublicationReceipt"),
        ("policyPublicationApplication", "PolicyPublicationApplication"),
        ("policyPublicationResponse", "PolicyPublicationResponse"),
        ("policyPublicationError", "PolicyPublicationError"),
    ):
        match = re.search(r"^type " + model + r" struct \{\n(.*?)^\}", source, re.M | re.S)
        if not match:
            problems.append(f"cannot find Go publication projection {model}")
            continue
        tags = re.findall(r'`json:"([^"`]+)"', match.group(1))
        expected = {tag.split(",", 1)[0] for tag in tags}
        required = {tag.split(",", 1)[0] for tag in tags if "omitempty" not in tag.split(",")[1:]}
        schema = schemas.get(name, {})
        fields, documented_required = _schema_shape(spec, schema)
        if fields != expected or documented_required != required:
            problems.append(f"{name} fields or required fields differ from Go publication projection")
        if schema.get("type") != "object" or schema.get("additionalProperties") is not False:
            problems.append(f"{name} must reject undeclared publication payloads")
    for name in ("PolicyPublicationSource", "PolicyPublicationResponse"):
        props = schemas.get(name, {}).get("properties", {})
        if props.get("authorizes_execution", {}).get("const") is not False:
            problems.append(f"{name} must not grant execution or fleet authority")
        if props.get("source", {}).get("const") != "conditional_sql_policy_publication" or props.get("schema_version", {}).get("const") != 1:
            problems.append(f"{name} must identify its supported conditional publication source")
    expected = schemas.get("PolicyPublicationExpected", {}).get("properties", {})
    if expected.get("head") != {"anyOf": [{"$ref": "#/components/schemas/OverlayAuthorityHead"}, {"type": "null"}]}:
        problems.append("publication precondition must retain a required nullable positive-generation typed head")
    if expected.get("rows_fingerprint") != {"type": "string", "pattern": "^g:(0|[0-9a-f]{64})\\|m:(0|[0-9a-f]{64})$"}:
        problems.append("publication precondition must retain its exact timestamp-bearing rows fingerprint")
    request = schemas.get("PolicyPublicationRequest", {}).get("properties", {})
    if request.get("schema_version", {}).get("const") != 1:
        problems.append("publication request must retain schema version 1")
    nested = [{"$ref": "#/components/schemas/PolicyPreviewRequest"}, {"type": "object", "properties": {"candidate": {"$ref": "#/components/schemas/PolicyPublicationOverlaySet"}}}]
    if request.get("preview", {}).get("allOf") != nested:
        problems.append("publication must bind the complete typed preview and bounded full candidate")
    for name in ("PolicyPublicationGrant", "PolicyPublicationHITL"):
        props = schemas.get(name, {}).get("properties", {})
        for field in ("id", "tenant_id", "agent_id", "connector"):
            if props.get(field, {}).get("type") != "string" or props.get(field, {}).get("maxLength") != 255:
                problems.append(f"{name}.{field} must keep SQL-compatible publication identity bounds")
    candidate = schemas.get("PolicyPublicationOverlaySet", {})
    for field, row in (("grants", "PolicyPublicationGrant"), ("mandatory_hitl", "PolicyPublicationHITL")):
        expected_rows = {"type": "array", "items": {"$ref": "#/components/schemas/" + row}, "maxItems": 256}
        if candidate.get("properties", {}).get(field) != expected_rows or field not in candidate.get("required", []):
            problems.append("publication candidate must require both complete non-null bounded row collections")
    for name in ("PolicyPublicationRequest", "PolicyPublicationReceipt"):
        operation = schemas.get(name, {}).get("properties", {}).get("operation_id", {})
        if operation.get("type") != "string" or operation.get("format") != "uuid" or operation.get("not") != {"const": "00000000-0000-0000-0000-000000000000"} or operation.get("pattern") != "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$":
            problems.append(f"{name} must keep canonical nonzero operation UUIDs for exact retry")
    for name in ("PolicyPublicationRequest", "PolicyPublicationSource", "PolicyPublicationReceipt"):
        restore = schemas.get(name, {}).get("properties", {}).get("restore_from_publication_id", {})
        variants = restore.get("anyOf", [])
        if len(variants) != 2 or variants[1] != {"type": "null"} or variants[0].get("format") != "uuid" or variants[0].get("not") != {"const": "00000000-0000-0000-0000-000000000000"}:
            problems.append(f"{name} must retain its required nullable canonical restore identity")
    receipt = schemas.get("PolicyPublicationReceipt", {}).get("properties", {})
    if receipt.get("head") != {"$ref": "#/components/schemas/OverlayAuthorityHead"} or receipt.get("replayed") != {"type": "boolean"}:
        problems.append("publication receipt must retain original durable identity and replay observation")
    application = schemas.get("PolicyPublicationApplication", {}).get("properties", {})
    if application.get("state", {}).get("enum") != ["receipt_applied", "newer_applied", "pending", "unavailable"]:
        problems.append("publication application must distinguish matching receipt, newer state and pending/unavailable observations")
    if application.get("overlay_authority") != {"anyOf": [{"$ref": "#/components/schemas/OverlayAuthority"}, {"type": "null"}]} or application.get("policy_revision") != {"anyOf": [{"type": "string", "pattern": "^policy-v1-[0-9a-f]{64}$"}, {"type": "null"}]}:
        problems.append("publication application must retain separately nullable typed local authority and revision")
    props = schemas.get("PolicyPublicationResponse", {}).get("properties", {})
    if props.get("receipt") != {"$ref": "#/components/schemas/PolicyPublicationReceipt"} or props.get("local_application") != {"$ref": "#/components/schemas/PolicyPublicationApplication"}:
        problems.append("publication response must separate durable receipt from sampled local application")
    expected_codes = {"publication_admin_required", "publication_content_type", "publication_too_large", "publication_invalid",
                      "publication_restore_unavailable", "publication_source_changed", "publication_source_unavailable", "publication_conflict",
                      "publication_drift", "publication_restore_changed", "publication_operation_conflict", "publication_unsupported",
                      "publication_unavailable", "publication_commit_unknown"}
    if set(schemas.get("PolicyPublicationError", {}).get("properties", {}).get("code", {}).get("enum", [])) != expected_codes:
        problems.append("publication errors must retain supported fixed recovery codes including commit-unknown")
    path = spec.get("paths", {}).get("/admin-api/policy-publication", {})
    if set(path) & {"get", "post", "put", "patch", "delete", "head", "options", "trace"} != {"get", "post"}:
        problems.append("publication must expose only the Admin GET source and conditional POST")
    for method, response_name in (("get", "PolicyPublicationSource"), ("post", "PolicyPublicationResponse")):
        operation = path.get(method, {})
        response = operation.get("responses", {}).get("200", {})
        if response.get("content", {}).get("application/json", {}).get("schema", {}).get("$ref") != "#/components/schemas/" + response_name:
            problems.append(f"publication {method.upper()} must return its typed projection")
        if response.get("headers", {}).get("Cache-Control", {}).get("schema", {}).get("const") != "no-store":
            problems.append(f"publication {method.upper()} must document no-store")
        if operation.get("x-runkite-access") != {"explicit_admin": True, "verified_identity": True}:
            problems.append(f"publication {method.upper()} must require verified explicit Admin independently of legacy mode")
        forbidden = operation.get("responses", {}).get("403", {}).get("content", {}).get("application/json", {}).get("schema", {})
        if forbidden != {"anyOf": [{"$ref": "#/components/schemas/PolicyPublicationError"}, {"$ref": "#/components/schemas/ErrorResponse"}]}:
            problems.append(f"publication {method.upper()} must cover handler and middleware authorization errors")
        security = operation.get("security", [])
        allowed = {"BearerAuth", "ApiKeyAuth", "AdminSessionAuth", "AdminCSRF"}
        if not security or any(not (set(alternative) & {"BearerAuth", "ApiKeyAuth", "AdminSessionAuth"}) or set(alternative) - allowed for alternative in security):
            problems.append(f"publication {method.upper()} must retain Admin authentication")
        if method == "post" and any("AdminSessionAuth" in alternative and "AdminCSRF" not in alternative for alternative in security):
            problems.append("publication POST must require CSRF together with the Admin cookie")
    post = path.get("post", {})
    if post.get("requestBody", {}).get("required") is not True or post.get("requestBody", {}).get("content", {}).get("application/json", {}).get("schema") != {"$ref": "#/components/schemas/PolicyPublicationRequest"}:
        problems.append("publication POST must document its strict typed JSON request")
    for other in spec.get("paths", {}):
        if other != "/admin-api/policy-publication" and other.endswith("/policy-publication"):
            problems.append("publication must not acquire a public or tenant Review analogue")
    return problems

def _check_policy_history_contract(spec: dict) -> list[str]:
    """Keep recorded storage history typed, read-only and separate from authority."""
    source = (REPO_ROOT / "internal/api/policy_history.go").read_text()
    schemas = spec.get("components", {}).get("schemas", {})
    problems = []
    for model in ("Head", "Actor", "Entry", "Page", "Response", "Pair", "DetailResponse", "Error"):
        go_name, name = "policyHistory" + model, "PolicyHistory" + model
        match = re.search(r"^type " + go_name + r" struct \{\n(.*?)^\}", source, re.M | re.S)
        if not match:
            problems.append(f"cannot find history projection {go_name}")
            continue
        tags = re.findall(r'`json:"([^"`]+)"', match.group(1))
        expected = {tag.split(",", 1)[0] for tag in tags}
        required = {tag.split(",", 1)[0] for tag in tags if "omitempty" not in tag.split(",")[1:]}
        schema = schemas.get(name, {})
        fields, documented_required = _schema_shape(spec, schema)
        if fields != expected or documented_required != required:
            problems.append(f"{name} fields or required fields differ from Go history projection")
        if schema.get("additionalProperties") is not False:
            problems.append(f"{name} must exclude undeclared history payloads")
    for name in ("PolicyHistoryResponse", "PolicyHistoryDetailResponse"):
        props = schemas.get(name, {}).get("properties", {})
        for flag in ("runtime_authority_bound", "authorizes_execution"):
            if props.get(flag, {}).get("const") is not False:
                problems.append(f"{name} must remain non-authorizing: {flag}")
        if props.get("schema_version", {}).get("const") != 1 or props.get("source", {}).get("const") != "durable_sql_overlay_history":
            problems.append(f"{name} must retain its versioned storage history source")
    head = schemas.get("PolicyHistoryHead", {}).get("properties", {})
    if head.get("generation", {}).get("type") != "string" or head.get("generation", {}).get("pattern") != "^(0|[1-9][0-9]{0,18})$":
        problems.append("history generation must retain its exact decimal string contract")
    pattern = head.get("rows_fingerprint", {}).get("pattern", "")
    if not re.fullmatch(pattern, "g:0|m:0") or re.fullmatch(pattern, "g:0Xm:0"):
        problems.append("history rows fingerprint must retain its literal separator")
    for path, response_name in (("/admin-api/policy-history", "PolicyHistoryResponse"), ("/admin-api/policy-history/{publication_id}", "PolicyHistoryDetailResponse")):
        item = spec.get("paths", {}).get(path, {})
        if set(item) & {"get", "post", "put", "patch", "delete", "head", "options", "trace"} != {"get"}:
            problems.append(f"history must expose only the Admin GET: {path}")
        operation = item.get("get", {})
        response = operation.get("responses", {}).get("200", {})
        if response.get("content", {}).get("application/json", {}).get("schema", {}).get("$ref") != "#/components/schemas/" + response_name:
            problems.append(f"history must return its typed projection: {path}")
        if response.get("headers", {}).get("Cache-Control", {}).get("schema", {}).get("const") != "no-store":
            problems.append(f"history must document no-store: {path}")
        security = operation.get("security", [])
        if not security or any(not (set(alt) & {"BearerAuth", "ApiKeyAuth", "AdminSessionAuth"}) or set(alt) - {"BearerAuth", "ApiKeyAuth", "AdminSessionAuth", "AdminCSRF"} for alt in security):
            problems.append(f"history must retain Admin authentication: {path}")
        if "requestBody" in operation:
            problems.append(f"history GET must not accept mutation payloads: {path}")
    for path in spec.get("paths", {}):
        if "/policy-history" in path and not path.startswith("/admin-api/policy-history"):
            problems.append("history must not be exposed through another API surface")
    return problems


def _check_review_contract(spec: dict) -> list[str]:
    """Guard the scoped response projection and credential boundary."""
    schemas = spec.get("components", {}).get("schemas", {})
    problems: list[str] = []
    for model, schema_name, filename in (
        ("reviewPendingAction", "ReviewPendingAction", "internal/api/review.go"),
        ("reviewConnectorActionDetail", "ReviewConnectorActionDetail", "internal/api/review.go"),
        ("reviewSessionStatus", "ReviewSessionStatus", "internal/auth/reviewsession_http.go"),
    ):
        source = (REPO_ROOT / filename).read_text()
        match = re.search(r"^type " + model + r" struct \{\n(.*?)^\}", source, re.M | re.S)
        if not match:
            problems.append(f"cannot find Go review model {model}")
            continue
        tags = re.findall(r'`json:"([^"`]+)"', match.group(1))
        wire = {tag.split(",", 1)[0] for tag in tags} - {"-"}
        expected_required = {tag.split(",", 1)[0] for tag in tags if "omitempty" not in tag.split(",")[1:]} - {"-"}
        schema = schemas.get(schema_name, {})
        fields, required = _schema_shape(spec, schema)
        if fields != wire:
            problems.append(f"{schema_name} fields differ from Go review projection")
        if required != expected_required:
            problems.append(f"{schema_name} required fields differ from Go review projection")
        if schema.get("additionalProperties") is not False:
            problems.append(f"{schema_name} must exclude undeclared fields")
        if fields & {"reason", "extra", "permissions", "credentials", "response_body", "run_available"}:
            problems.append(f"{schema_name} exposes privileged or free-form fields")
    for path, methods in spec.get("paths", {}).items():
        if not path.startswith("/review-api/") or path == "/review-api/session":
            continue
        for method, operation in methods.items():
            if method not in {"get", "post", "put", "delete", "patch", "head"}:
                continue
            security = operation.get("security", spec.get("security", []))
            if not security:
                problems.append(f"{method.upper()} {path} must require scoped review authentication")
            for requirement in security:
                names = set(requirement)
                if not names or not names <= {"ReviewBearerAuth", "ReviewApiKeyAuth", "ReviewSessionAuth", "ReviewCSRF"}:
                    problems.append(f"{method.upper()} {path} permits unscoped authentication")
                if method in {"post", "put", "delete", "patch"} and "ReviewSessionAuth" in names and "ReviewCSRF" not in names:
                    problems.append(f"{method.upper()} {path} cookie mutation is missing CSRF")
    session = schemas.get("ReviewSessionStatus", {}).get("properties", {})
    if session.get("auth_required", {}).get("const") is not True:
        problems.append("ReviewSessionStatus must never document default-open review")
    if spec.get("components", {}).get("securitySchemes", {}).get("ReviewSessionAuth", {}).get("name") != "runkite_review_session":
        problems.append("Review must use its separate cookie name")
    return problems



def _check_security_completion_contract(spec: dict) -> list[str]:
    """Keep new credential/export responses metadata-only and source aligned."""
    schemas = spec.get("components", {}).get("schemas", {})
    problems = []
    contracts = (
        ("PendingAction", "PendingAction", "internal/models/pending.go"),
        ("PendingActionApproval", "PendingActionApproval", "internal/models/pending.go"),
        ("Owner", "CredentialLeaseOwner", "internal/credentials/types.go"),
        ("Record", "CredentialLease", "internal/credentials/types.go"),
        ("ActionDelivery", "ActionDelivery", "internal/state/action_delivery.go"),
        ("ActionDeliveryPayload", "ActionDeliveryPayload", "internal/state/action_delivery.go"),
    )
    for model, name, filename in contracts:
        source = (REPO_ROOT / filename).read_text()
        match = re.search(r"^type " + model + r" struct \{\n(.*?)^\}", source, re.M | re.S)
        if not match:
            problems.append(f"cannot find security model {model}")
            continue
        tags = re.findall(r'`json:"([^"`]+)"', match.group(1))
        wire = {tag.split(",", 1)[0] for tag in tags} - {"-"}
        expected_required = {tag.split(",", 1)[0] for tag in tags if "omitempty" not in tag.split(",")[1:]} - {"-"}
        schema = schemas.get(name, {})
        fields, required = _schema_shape(spec, schema)
        if fields != wire:
            problems.append(f"{name} fields differ from Go security model")
        if required != expected_required:
            problems.append(f"{name} required fields differ from Go security model")
        if schema.get("additionalProperties") is not False:
            problems.append(f"{name} must exclude undeclared security fields")
        forbidden = fields & {"protected_handle", "claim_token", "password", "username", "handle", "token", "credentials", "provider_error", "authorization"}
        for field in sorted(forbidden):
            problems.append(f"{name} exposes forbidden secret/authority field {field}")
    expected_refs = {("ActionDelivery", "payload"): "ActionDeliveryPayload", ("ActionDeliveryPayload", "action"): "ConnectorAction", ("ActionDeliveryPayload", "event"): "ConnectorActionEvent", ("CredentialLease", "owner"): "CredentialLeaseOwner"}
    for (name, field), target in expected_refs.items():
        if schemas.get(name, {}).get("properties", {}).get(field) != {"$ref": f"#/components/schemas/{target}"}:
            problems.append(f"{name}.{field} must use bounded typed {target} metadata")
    for name in ("ConnectorAction", "PendingAction", "ReviewPendingAction"):
        props = schemas.get(name, {}).get("properties", {})
        if props.get("target_revision", {}).get("pattern") != "^target-v[12345]-[0-9a-f]{64}$":
            problems.append(f"{name} target revision must accept exactly supported v1/v2/v3/v4/v5")
        if props.get("policy_revision", {}).get("pattern") != "^policy-v1-[0-9a-f]{64}$":
            problems.append(f"{name} policy revision must bind the configured v1 policy")
        if props.get("tool_revision", {}).get("pattern") != "^(?:|tool-v1-[0-9a-f]{64})$":
            problems.append(f"{name} tool revision must be optional exact v1 schema identity")
    for name in ("PendingAction", "ReviewPendingAction"):
        props = schemas.get(name, {}).get("properties", {})
        quorum = props.get("required_approvals", {})
        if quorum.get("minimum") != 1 or quorum.get("maximum") != 5:
            problems.append(f"{name} quorum must remain bounded one through five")
    lease_source = (REPO_ROOT / "internal/credentials/types.go").read_text()
    states = set(re.findall(r'State\w+\s+State\s*=\s*"([^"\n]+)"', lease_source))
    if set(schemas.get("CredentialLease", {}).get("properties", {}).get("state", {}).get("enum", [])) != states:
        problems.append("CredentialLease lifecycle states differ from Go constants")
    delivery_states = {"pending", "delivered", "dead_letter"}
    if set(schemas.get("ActionDelivery", {}).get("properties", {}).get("status", {}).get("enum", [])) != delivery_states:
        problems.append("ActionDelivery states differ from Go constants")
    for path, methods in spec.get("paths", {}).items():
        is_admin = path.startswith(("/admin-api/action-deliveries", "/admin-api/credential-leases"))
        is_review_lease = path.startswith("/review-api/credential-leases")
        for method, operation in methods.items():
            if method not in {"get", "post", "put", "delete", "patch"}:
                continue
            if is_review_lease and method != "get":
                problems.append(f"{method.upper()} {path} must not grant Review lifecycle mutation")
            if not is_admin:
                continue
            if not any(p.get("in") == "query" and p.get("name") == "tenant_id" and p.get("required") is True for p in operation.get("parameters", [])):
                problems.append(f"{method.upper()} {path} requires an explicit tenant parameter")
            for requirement in operation.get("security", []):
                if method != "get" and "AdminSessionAuth" in requirement and "AdminCSRF" not in requirement:
                    problems.append(f"{method.upper()} {path} Admin cookie mutation missing CSRF")
    query = spec.get("paths", {}).get("/admin-api/action-deliveries", {}).get("get", {}).get("parameters", [])
    bounds = {p.get("name"): p.get("schema", {}) for p in query}
    if bounds.get("limit", {}).get("maximum") != 100 or bounds.get("offset", {}).get("maximum") != 10000:
        problems.append("Action delivery pagination must remain bounded")
    return problems

def _check_credential_health_contract(spec: dict) -> list[str]:
    schemas = spec.get("components", {}).get("schemas", {})
    problems = []
    source = (REPO_ROOT / "internal/credentials/health.go").read_text()
    for model, schema_name in (
        ("HealthEvidence", "CredentialHealthEvidence"),
        ("BindingRegistrationEvidence", "CredentialBindingRegistrationEvidence"),
        ("ProviderReferenceEvidence", "CredentialProviderReferenceEvidence"),
        ("RecordedTTLEvidence", "CredentialRecordedTTLEvidence"),
        ("RevocationEvidence", "CredentialRevocationEvidence"),
        ("AccessVerificationEvidence", "CredentialAccessVerificationEvidence"),
    ):
        match = re.search(r"^type " + model + r" struct \{\n(.*?)^\}", source, re.M | re.S)
        wire = set(re.findall(r'`json:"([^",`]+)', match.group(1))) if match else set()
        schema = schemas.get(schema_name, {})
        fields, required = _schema_shape(spec, schema)
        if not wire or fields != wire or required != wire:
            problems.append(f"{schema_name} fields differ from Go health model")
        if schema.get("additionalProperties") is not False:
            problems.append(f"{schema_name} must exclude undeclared credential fields")
    view = schemas.get("CredentialLeaseView", {})
    expected = copy.deepcopy(schemas.get("CredentialLease", {}))
    expected.setdefault("properties", {})["health"] = {"$ref": "#/components/schemas/CredentialHealthEvidence"}
    expected.setdefault("required", []).append("health")
    if any(view.get(key) != expected.get(key) for key in ("type", "properties", "required", "additionalProperties")):
        problems.append("CredentialLeaseView must contain only safe record fields and typed health")
    health = schemas.get("CredentialHealthEvidence", {}).get("properties", {})
    if health.get("schema_version") != {"type": "integer", "const": 1} or health.get("scope") != {"type": "string", "const": "serving_replica"}:
        problems.append("Credential health must declare schema 1 and serving-replica scope")
    access = schemas.get("CredentialAccessVerificationEvidence", {}).get("properties", {})
    for field, value in (("state", "unverified"), ("reason_code", "no_scoped_check_recorded")):
        if access.get(field) != {"type": "string", "const": value}:
            problems.append("Metadata-only credential health must remain unverified")
    for field in ("checked_at", "valid_until"):
        if access.get(field) != {"type": "null"}:
            problems.append("Metadata-only credential health cannot invent verification timestamps")
    for prefix in ("/admin-api", "/review-api"):
        for suffix, many in (("", True), ("/{id}", False)):
            path = prefix + "/credential-leases" + suffix
            shape = spec.get("paths", {}).get(path, {}).get("get", {}).get("responses", {}).get("200", {}).get("content", {}).get("application/json", {}).get("schema", {})
            expected_ref = {"$ref": "#/components/schemas/" + ("AdminCredentialLeaseView" if prefix == "/admin-api" else "CredentialLeaseView")}
            if many:
                expected_ref = {"type": "array", "maxItems": 100, "items": expected_ref}
            if shape != expected_ref:
                problems.append(f"GET {path} must return bounded typed lease evidence")
    return problems


def _check_provider_verification_contract(spec: dict) -> list[str]:
    schemas = spec.get("components", {}).get("schemas", {})
    problems = []
    for filename, model, name in (
        ("internal/credentials/provider_verification.go", "ProviderCheckReceipt", "ProviderCheckReceipt"),
        ("internal/credentials/provider_verification.go", "ProviderCheckCapabilities", "ProviderCheckCapabilities"),
        ("internal/api/credential_provider_check.go", "credentialProviderCheckRequest", "ProviderCheckRequest"),
        ("internal/api/credential_provider_check.go", "credentialProviderCheckResponse", "ProviderCheckResponse"),
    ):
        source = (REPO_ROOT / filename).read_text()
        match = re.search(r"^type " + model + r" struct \{\n(.*?)^\}", source, re.M | re.S)
        tags = re.findall(r'`json:"([^"`]+)"', match.group(1)) if match else []
        fields = {t.split(",")[0] for t in tags}
        required = {t.split(",")[0] for t in tags if "omitempty" not in t}
        schema = schemas.get(name, {})
        actual_fields, actual_required = _schema_shape(spec, schema)
        if not fields or fields != actual_fields or required != actual_required:
            problems.append(f"{name} fields differ from provider-check source")
        if schema.get("additionalProperties") is not False:
            problems.append(f"{name} must exclude undeclared provider fields")
    request = schemas.get("ProviderCheckRequest", {}).get("properties", {})
    if set(request) != {"schema_version", "expected_binding_revision", "expected_profile_revision"}:
        problems.append("Provider check request must not accept destination or credential overrides")
    receipt = schemas.get("ProviderCheckReceipt", {}).get("properties", {})
    if receipt.get("database_access") != {"type": "string", "const": "unverified"} or receipt.get("scope") != {"type": "string", "const": "historical_serving_replica"}:
        problems.append("Provider check must remain historical and database access unverified")
    for name in ("ProviderCheckReceipt", "ProviderCheckRequest", "ProviderCheckResponse", "ProviderCheckAvailability", "ProviderCheckCapabilities"):
        properties = schemas.get(name, {}).get("properties", {})
        if set(properties) & {"token", "password", "username", "url", "address", "path", "paths", "accessor", "policies", "handle", "token_file", "provider_error"}:
            problems.append(f"{name} contains forbidden provider or credential data")
    if "provider_check" in schemas.get("CredentialLeaseView", {}).get("properties", {}):
        problems.append("Review lease view must not expose global provider-check registration")
    expected = copy.deepcopy(schemas.get("CredentialLeaseView", {}))
    expected.setdefault("properties", {})["provider_check"] = {"$ref": "#/components/schemas/ProviderCheckAvailability"}
    expected.setdefault("required", []).append("provider_check")
    actual = schemas.get("AdminCredentialLeaseView", {})
    if any(actual.get(k) != expected.get(k) for k in ("type", "properties", "required", "additionalProperties")):
        problems.append("Admin lease evidence must add only typed provider availability")
    operation = spec.get("paths", {}).get("/admin-api/credential-leases/{id}/check-provider", {}).get("post", {})
    if operation.get("requestBody", {}).get("content", {}).get("application/json", {}).get("schema") != {"$ref": "#/components/schemas/ProviderCheckRequest"}:
        problems.append("Provider check must use its fixed typed request")
    for status in ("200", "409", "429", "503"):
        if operation.get("responses", {}).get(status, {}).get("content", {}).get("application/json", {}).get("schema") != {"$ref": "#/components/schemas/ProviderCheckResponse"}:
            problems.append("Provider check success and failure must preserve typed receipt evidence")
    return problems


def _check_operation_investigation_contract(spec: dict) -> list[str]:
    """Keep combined evidence bounded, typed, redacted and non-authorizing."""
    schemas = spec.get("components", {}).get("schemas", {})
    source = (REPO_ROOT / "internal/investigation/types.go").read_text()
    build_source = (REPO_ROOT / "internal/investigation/build.go").read_text()
    evidence_source = (REPO_ROOT / "internal/investigation/evidence.go").read_text()
    ui_source = (REPO_ROOT / "admin-ui/src/lib/operationInvestigation.ts").read_text()
    problems = []
    mapping = {name: "OperationInvestigation" + ("" if name == "Summary" else name) for name in (
        "Subject", "Operation", "Applicability", "Approval", "OriginalRun", "NextStep", "Attempt", "Coverage", "Summary")}
    for model, name in mapping.items():
        match = re.search(r"^type " + model + r" struct \{\n(.*?)^\}", source, re.M | re.S)
        fields = re.findall(r'^\s*\w+\s+(\S+)\s+`json:"([^"`]+)"', match.group(1), re.M) if match else []
        expected = {tag.split(",")[0] for _, tag in fields}
        required = {tag.split(",")[0] for _, tag in fields if "omitempty" not in tag}
        actual, actual_required = _schema_shape(spec, schemas.get(name, {}))
        if not expected or actual != expected or actual_required != required:
            problems.append(f"{name} fields or required fields differ from Go investigation projection")
        shape = schemas.get(name, {})
        if shape.get("type") != "object" or shape.get("additionalProperties") is not False:
            problems.append(f"{name} must exclude undeclared investigation payloads")
        for go_type, tag in fields:
            field = tag.split(",")[0]
            prop = shape.get("properties", {}).get(field, {})
            nullable = prop.get("anyOf", [])
            if go_type.startswith("*") and (len(nullable) != 2 or nullable[1] != {"type": "null"}):
                problems.append(f"{name}.{field} must remain required nullable evidence")
            scalar = nullable[0] if go_type.startswith("*") and len(nullable) == 2 else prop
            base_type = go_type.removeprefix("*")
            expected_type = {"string": "string", "int": "integer", "bool": "boolean", "time.Time": "string"}.get(base_type)
            if expected_type and scalar.get("type") != expected_type:
                problems.append(f"{name}.{field} must retain its Go scalar evidence type")
            if base_type == "time.Time" and scalar.get("format") != "date-time":
                problems.append(f"{name}.{field} must retain timestamp evidence")
        forbidden = {"args", "arguments", "reason", "requester", "requester_identity", "principal_id", "metadata", "events", "response_body", "conversation", "messages", "leases", "credentials", "url", "token"}
        if actual & forbidden:
            problems.append(f"{name} contains forbidden investigation data")

    def props(name):
        return schemas.get("OperationInvestigation" + name, {}).get("properties", {})

    def enum(name, field):
        return set(props(name).get(field, {}).get("enum", []))

    expected_refs = {
        ("", "subject"): "Subject", ("", "operation"): "Operation", ("", "original_run"): "OriginalRun",
        ("", "next_step"): "NextStep", ("", "coverage"): "Coverage",
        ("Approval", "applicability"): "Applicability", ("Attempt", "original_run"): "OriginalRun",
        ("Attempt", "next_step"): "NextStep",
    }
    for (name, field), target in expected_refs.items():
        if props(name).get(field) != {"$ref": "#/components/schemas/OperationInvestigation" + target}:
            problems.append(f"OperationInvestigation{name}.{field} must retain its typed evidence projection")
    if props("").get("approval") != {"anyOf": [{"$ref": "#/components/schemas/OperationInvestigationApproval"}, {"type": "null"}]}:
        problems.append("OperationInvestigation approval must remain required nullable typed evidence")
    if props("").get("schema_version") != {"type": "integer", "const": 1}:
        problems.append("investigation must retain supported schema version 1")
    expected_attempts = {"type": "array", "maxItems": 20, "items": {"$ref": "#/components/schemas/OperationInvestigationAttempt"}}
    if props("").get("attempts") != expected_attempts:
        problems.append("investigation must retain bounded non-null typed attempts")

    # Shared literal enum vocabulary catches drift between Go, UI and schema.
    for ui_name, fields in (
        ("sourceStates", [("Coverage", name) for name in ("approval", "attempts", "original_run", "current_policy", "current_target")]),
        ("pendingStates", [("Approval", "recorded_status")]),
        ("actionStates", [("Attempt", "recorded_state")]),
        ("attemptStates", [("Attempt", "evidence_state")]),
        ("owners", [("NextStep", "owner")]),
    ):
        match = re.search(r"const " + ui_name + r" = \[([^\]]+)\]", ui_source)
        values = set(re.findall(r'"([^"]+)"', match.group(1))) if match else set()
        for name, field in fields:
            if not values or enum(name, field) != values:
                problems.append(f"OperationInvestigation{name}.{field} enum differs from shared UI vocabulary")
    expected_codes = set(re.findall(r'Code:\s*"([^"]+)"', evidence_source))
    if not expected_codes or enum("NextStep", "code") != expected_codes:
        problems.append("investigation next-step codes differ from fixed Go guidance")
    expected_reasons = set(re.findall(r'reason\("[^"]+",\s*"([^"]+)"\)', build_source))
    actual_reasons = set(props("Applicability").get("reason_codes", {}).get("items", {}).get("enum", []))
    if not expected_reasons or actual_reasons != expected_reasons:
        problems.append("investigation applicability reason codes differ from fixed Go observations")
    for name, field, values in (
        ("Subject", "kind", "pending-actions connector-actions"),
        ("", "ownership", "managed app_owned unsupported"),
        ("Approval", "effective_status", "pending approved consumed denied unsupported expired"),
        ("Approval", "expiry", "not_applicable within_window elapsed"),
        ("Applicability", "state", "recorded_bindings_match stale unavailable unsupported"),
        ("OriginalRun", "state", "matched missing replaced unavailable unsupported not_applicable not_checked"),
        ("OriginalRun", "attempt_state", "current superseded unknown"),
        ("OriginalRun", "recovery", "absent required unknown"),
    ):
        if enum(name, field) != set(values.split()):
            problems.append(f"OperationInvestigation{name}.{field} must preserve distinct evidence states")
    limits = props("").get("limitations", {})
    expected_limits = {"read_only_no_execution_authority", "nontransactional_snapshot", "bounded_recorded_evidence", "response_not_business_effect", "tool_schema_not_checked", "external_effects_not_verified"}
    declared = re.search(r"Limitations:\s*\[\]string\{([^}]+)\}", build_source)
    observed = set(re.findall(r'"([^"]+)"', declared.group(1))) if declared else set()
    if observed != expected_limits:
        problems.append("investigation limitation vocabulary differs from Go projection")
    if limits.get("type") != "array" or limits.get("minItems") != 6 or limits.get("maxItems") != 6 or limits.get("uniqueItems") is not True or set(limits.get("items", {}).get("enum", [])) != expected_limits:
        problems.append("investigation must declare bounded nontransactional non-authorizing limits")
    for field, constant in (("candidate_limit", 100), ("attempt_limit", 20)):
        if props("Coverage").get(field) != {"type": "integer", "const": constant}:
            problems.append("investigation coverage must retain fixed scan/attempt bounds")
    for field, maximum in (("candidates_observed", 100), ("attempts_returned", 20)):
        if props("Coverage").get(field) != {"type": "integer", "minimum": 0, "maximum": maximum}:
            problems.append("investigation coverage counts must retain bounded integers")
    if props("Coverage").get("current_tool") != {"type": "string", "const": "not_checked"}:
        problems.append("investigation must not claim a live current tool-schema check")
    if props("Attempt").get("http_status") != {"anyOf": [{"type": "integer", "minimum": 100, "maximum": 599}, {"type": "null"}]}:
        problems.append("investigation response status must remain nullable bounded protocol metadata")

    def exact_decimal(shape, positive=False, signed=False):
        maximum = "9223372036854775807"
        valid = ["1", "9", "10", "9007199254740993", maximum]
        invalid = ["", "+1", "01", "-0", "1.0", "1e3", " 1", "1 ", "١", "9223372036854775808", "99999999999999999999"]
        (invalid if positive else valid).append("0")
        (valid if signed else invalid).extend(["-1", "-9007199254740993", "-1000000000000000000", "-9223372036854775807", "-9223372036854775808"])
        invalid.append("-9223372036854775809")
        pattern = shape.get("pattern", "")
        try:
            matches = pattern.startswith("^") and pattern.endswith("$") and all(re.fullmatch(pattern, x) for x in valid) and all(not re.fullmatch(pattern, x) for x in invalid)
        except (re.error, TypeError):
            return False
        return shape.get("type") == "string" and shape.get("minLength") == 1 and shape.get("maxLength") == (20 if signed else 19) and matches

    for name, field, positive, signed, nullable in (
        ("Operation", "generation", False, False, False), ("Attempt", "generation", False, False, False),
        ("Attempt", "version", True, False, False), ("OriginalRun", "current_generation", False, False, True),
        ("Attempt", "rpc_error_code", False, True, True),
    ):
        shape = props(name).get(field, {})
        if nullable:
            variants = shape.get("anyOf", [])
            shape = variants[0] if len(variants) == 2 and variants[1] == {"type": "null"} else {}
        if not exact_decimal(shape, positive=positive, signed=signed):
            problems.append(f"OperationInvestigation{name}.{field} must retain exact decimal int64 evidence")

    paths = spec.get("paths", {})
    expected_paths = {f"/{surface}-api/operation-investigations/{kind}/{{id}}" for surface in ("admin", "review") for kind in ("pending-actions", "connector-actions")}
    if {p for p in paths if "/operation-investigations/" in p and not p.endswith("/export")} != expected_paths:
        problems.append("investigation must expose only four Admin/Review anchored GET routes")
    for path in sorted(expected_paths):
        item = paths.get(path, {})
        if set(item) != {"get"}:
            problems.append(f"{path} must remain read-only GET with implicit HEAD")
        operation = item.get("get", {})
        review = path.startswith("/review-api/")
        required_access = {"verified_identity": True, **({"governance_read": True, "tenant_scoped": True} if review else {"explicit_admin": True})}
        if operation.get("x-runkite-access") != required_access:
            problems.append(f"{path} must retain verified explicit scoped authority independent of legacy mode")
        allowed_auth = {"ReviewBearerAuth", "ReviewApiKeyAuth", "ReviewSessionAuth"} if review else {"BearerAuth", "ApiKeyAuth", "AdminSessionAuth"}
        security = operation.get("security", [])
        if not security or any(len(alternative) != 1 or not set(alternative) <= allowed_auth for alternative in security):
            problems.append(f"{path} must retain its own authenticated workspace")
        if operation.get("x-runkite-read-deadline-seconds") != 5 or operation.get("x-runkite-allowed-methods") != ["GET", "HEAD"] or operation.get("x-runkite-query-keys") != ["tenant_id"] or "requestBody" in operation:
            problems.append(f"{path} must retain five-second bounded reads without body or query overrides")
        params = {(p.get("in"), p.get("name")): p for p in operation.get("parameters", [])}
        if set(params) != {("path", "id"), ("query", "tenant_id")} or params.get(("query", "tenant_id"), {}).get("required") is not (not review):
            problems.append(f"{path} must retain mandatory Admin or optional matching Review tenant selection")
        identifier = params.get(("path", "id"), {}).get("schema", {})
        if identifier.get("format") == "uuid" or identifier.get("type") != "string" or identifier.get("minLength") != 1 or identifier.get("maxLength") != 256 or identifier.get("x-runkite-max-utf8-bytes") != 256 or identifier.get("not") != {"enum": [".", ".."]} or identifier.get("pattern") != r"^[^/\\\u0000-\u001f\u007f-\u009f]+$":
            problems.append(f"{path} must retain opaque bounded non-UUID anchor IDs")
        response = operation.get("responses", {}).get("200", {})
        if response.get("content", {}).get("application/json", {}).get("schema") != {"$ref": "#/components/schemas/OperationInvestigation"}:
            problems.append(f"{path} must return the shared typed metadata projection")
        for status in ("200", "400", "401", "403", "404", "405", "501", "503"):
            if operation.get("responses", {}).get(status, {}).get("headers", {}).get("Cache-Control", {}).get("schema", {}).get("const") != "no-store":
                problems.append(f"{path} {status} must retain uncached generic evidence handling")
    return problems


def _check_evidence_export_contract(spec: dict) -> list[str]:
    """Reject broad exports or ambiguous, unbounded offline completeness."""
    schemas = spec.get("components", {}).get("schemas", {})
    source = (REPO_ROOT / "internal/evidenceexport/types.go").read_text()
    builder_source = (REPO_ROOT / "internal/evidenceexport/build.go").read_text()
    ui_source = (REPO_ROOT / "admin-ui/src/lib/evidenceExport.ts").read_text()
    problems = []
    mapping = {"Limits": "EvidenceExportLimits", "Manifest": "EvidenceExportManifest",
               "InvestigationRecord": "EvidenceExportInvestigation", "SourceRecord": "EvidenceExportSource",
               "Event": "EvidenceExportEvent", "EventRecord": "EvidenceExportEventRecord",
               "Terminal": "EvidenceExportCompleteness"}
    for model, name in mapping.items():
        match = re.search(r"^type " + model + r" struct \{\n(.*?)^\}", source, re.M | re.S)
        fields = re.findall(r'^\s*\w+\s+(\S+)\s+`json:"([^"`]+)"', match.group(1), re.M) if match else []
        expected = {tag.split(",")[0] for _, tag in fields}
        required = {tag.split(",")[0] for _, tag in fields if "omitempty" not in tag}
        actual, actual_required = _schema_shape(spec, schemas.get(name, {}))
        shape = schemas.get(name, {})
        if not expected or actual != expected or actual_required != required:
            problems.append(f"{name} fields or required fields differ from Go export projection")
        if shape.get("type") != "object" or shape.get("additionalProperties") is not False:
            problems.append(f"{name} must exclude undeclared offline payloads")
        for go_type, tag in fields:
            field = tag.split(",")[0]
            prop = shape.get("properties", {}).get(field, {})
            if model == "Manifest" and field == "window_start":
                if prop != {"type": "null"}:
                    problems.append("export first-slice lower window must remain null")
                continue
            if model == "InvestigationRecord" and field == "summary":
                if prop != {"$ref": "#/components/schemas/OperationInvestigation"}:
                    problems.append("export summary must remain required non-null typed investigation")
                continue
            variants = prop.get("anyOf", [])
            if go_type.startswith("*") and (len(variants) != 2 or variants[1] != {"type": "null"}):
                problems.append(f"{name}.{field} must retain required nullable metadata")
            scalar = variants[0] if go_type.startswith("*") and len(variants) == 2 else prop
            base = go_type.removeprefix("*")
            expected_type = {"string": "string", "int": "integer", "bool": "boolean", "time.Time": "string", "[]string": "array"}.get(base)
            if expected_type and scalar.get("type") != expected_type:
                problems.append(f"{name}.{field} must retain Go scalar metadata type")
            if base == "time.Time" and scalar.get("format") != "date-time":
                problems.append(f"{name}.{field} must retain timestamp metadata")
        forbidden = {"args", "arguments", "result", "response_body", "reason", "requester", "requester_identity", "reviewer_identity", "principal", "metadata", "messages", "conversation", "credentials", "credential_ref", "lease", "url", "token", "claim_token", "cleanup_handle", "observer", "mutation_id"}
        if actual & forbidden:
            problems.append(f"{name} contains forbidden offline metadata")

    def props(name):
        return schemas.get("EvidenceExport" + name, {}).get("properties", {})

    def exact(name, field, expected, message):
        if props(name).get(field) != expected:
            problems.append(message)

    for name, field, target in (("Manifest", "subject", "OperationInvestigationSubject"), ("Manifest", "limits", "EvidenceExportLimits"), ("EventRecord", "event", "EvidenceExportEvent"), ("Completeness", "subject", "OperationInvestigationSubject")):
        exact(name, field, {"$ref": "#/components/schemas/" + target}, "export nested records must remain strict typed projections")
    for name, kind in (("Manifest", "manifest"), ("Investigation", "investigation"), ("Source", "source"), ("EventRecord", "event"), ("Completeness", "completeness")):
        exact(name, "type", {"type": "string", "const": kind}, "export must retain distinct fixed record discriminators")
    for name in ("Manifest", "Completeness"):
        exact(name, "schema_version", {"type": "integer", "const": 1}, "export must retain schema version 1")
    exact("Manifest", "ordering", {"type": "string", "const": "investigation_attempt_order_then_sequence_asc"}, "export must preserve per-action sequence without global timeline claims")
    exact("Manifest", "cursor_supported", {"type": "boolean", "const": False}, "export first slice must not imply resumable cursors")
    exact("Completeness", "history_complete", {"type": "boolean", "const": False}, "export must never claim complete history")
    exact("Completeness", "collection_complete", {"type": "boolean"}, "export must retain distinct complete or partial collection state")
    for field, value in (("max_bytes", 1048576), ("max_events", 1000), ("per_action_events", 200), ("max_sources", 20), ("max_candidates", 100), ("deadline_seconds", 5)):
        exact("Limits", field, {"type": "integer", "const": value}, "export limits must remain fixed server-side bounds")
    for name, field, minimum, maximum in (
        ("Source", "rows_read", 0, 201), ("Source", "events_returned", 0, 200),
        ("Completeness", "sources_declared", 0, 20), ("Completeness", "sources_complete", 0, 20),
        ("Completeness", "events_returned", 0, 1000), ("Completeness", "records_before_terminal", 2, 1022),
        ("Completeness", "prefix_bytes", 1, 1048575),
    ):
        exact(name, field, {"type": "integer", "minimum": minimum, "maximum": maximum}, "export source and terminal counts must retain bounded integer metadata")
    expected_reasons = set("investigation_partial source_not_found source_unavailable source_changed source_unsupported source_not_collected source_invalid source_version_mismatch source_limit unexpected_source duplicate_source event_limit byte_limit event_gap event_invalid event_outside_window collection_deadline".split())
    go_reasons = set(re.findall(r'^\s*Reason\w+\s*=\s*"([^"]+)"', builder_source, re.M))
    ui_reason_match = re.search(r"export const evidenceReasonLabels:[^=]*= \{(.*?)^\};", ui_source, re.M | re.S)
    ui_reasons = set(re.findall(r'(?:^|,)\s*([a-z_]+):', ui_reason_match.group(1))) if ui_reason_match else set()
    if go_reasons != expected_reasons or ui_reasons != expected_reasons:
        problems.append("export reason vocabulary must agree across Go, UI and schema")
    for name in ("Source", "Completeness"):
        reasons = props(name).get("reason_codes", {})
        if reasons.get("type") != "array" or reasons.get("maxItems") != 17 or reasons.get("uniqueItems") is not True or set(reasons.get("items", {}).get("enum", [])) != expected_reasons:
            problems.append("export reasons must retain fixed bounded incompleteness vocabulary")
    omitted = ["general_audit", "credential_leases", "conversations", "provider_receipts", "push_delivery_state"]
    exact("Manifest", "omitted_sources", {"type": "array", "minItems": 5, "maxItems": 5, "const": omitted, "items": {"type": "string", "enum": omitted}}, "export omitted sources must be explicit and fixed")
    for name, field, values in (
        ("Source", "state", "complete partial not_found unavailable changed unsupported not_collected"),
        ("Event", "kind", "received decision dispatch_intent observation observation_missing"),
        ("Event", "state", "received blocked approval_required ready not_dispatched dispatch_intent response_observed outcome_unknown"),
    ):
        if set(props(name).get(field, {}).get("enum", [])) != set(values.split()):
            problems.append("export must retain distinct fixed source/event observation vocabulary")
    for ui_name, schema_name, field in (("sourceStates", "Source", "state"), ("eventStates", "Event", "state"), ("eventKinds", "Event", "kind")):
        match = re.search(r"const " + ui_name + r" = \[([^\]]+)\]", ui_source)
        values = set(re.findall(r'"([^"]+)"', match.group(1))) if match else set()
        if not values or values != set(props(schema_name).get(field, {}).get("enum", [])):
            problems.append("export source/event vocabulary must agree with consuming UI")
    for field, values in (("decision", "allow deny pending"), ("authorization_source", "policy approved_capability break_glass")):
        exact("Event", field, {"anyOf": [{"type": "string", "enum": values.split()}, {"type": "null"}]}, "export nullable decision authority must remain fixed metadata")
    for field in ("response_kind", "http_status", "rpc_error_code"):
        expected = schemas.get("OperationInvestigationAttempt", {}).get("properties", {}).get(field)
        if props("Event").get(field) != expected:
            problems.append("export response metadata must preserve investigation bounds and exact signed RPC strings")
    for name, field, nullable in (("Source", "captured_version", False), ("Source", "first_sequence", True), ("Source", "last_sequence", True), ("Event", "sequence", False)):
        shape = props(name).get(field, {})
        if nullable:
            variants = shape.get("anyOf", [])
            shape = variants[0] if len(variants) == 2 and variants[1] == {"type": "null"} else {}
        valid = ["1", "9007199254740993", "9223372036854775807"]
        invalid = ["0", "-1", "+1", "01", "1.0", "1e3", "9223372036854775808"]
        try:
            pattern = shape.get("pattern", "")
            matching = pattern.startswith("^") and pattern.endswith("$") and all(re.fullmatch(pattern, value) for value in valid) and all(not re.fullmatch(pattern, value) for value in invalid)
        except (TypeError, re.error):
            matching = False
        if shape.get("type") != "string" or shape.get("maxLength") != 19 or not matching:
            problems.append("export sequences and source versions must retain exact positive int64 strings")
    export_id = {"type": "string", "format": "uuid", "minLength": 36, "maxLength": 36, "pattern": "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$", "not": {"const": "00000000-0000-0000-0000-000000000000"}}
    for name in ("Manifest", "Investigation", "Source", "EventRecord", "Completeness"):
        exact(name, "export_id", export_id, "export records must correlate by canonical nonzero collection UUID")
    exact("Completeness", "prefix_sha256", {"type": "string", "minLength": 64, "maxLength": 64, "pattern": "^[0-9a-f]{64}$"}, "export must retain exact lowercase prefix SHA-256 bytes contract")
    record_names = ["EvidenceExportManifest", "EvidenceExportInvestigation", "EvidenceExportSource", "EvidenceExportEventRecord", "EvidenceExportCompleteness"]
    union = schemas.get("EvidenceExportRecord", {})
    if union.get("oneOf") != [{"$ref": "#/components/schemas/" + name} for name in record_names] or union.get("discriminator") != {"propertyName": "type"}:
        problems.append("export NDJSON must retain all typed record alternatives")
    expected_paths = {f"/admin-api/operation-investigations/{kind}/{{id}}/export" for kind in ("pending-actions", "connector-actions")}
    actual_paths = {path for path in spec.get("paths", {}) if "/operation-investigations/" in path and path.endswith("/export")}
    if actual_paths != expected_paths:
        problems.append("export must remain two Admin-only anchored routes without Review export")
    for path in sorted(expected_paths):
        item = spec.get("paths", {}).get(path, {})
        if set(item) != {"get"}:
            problems.append("export must remain GET with implicit HEAD and no mutation")
        operation = item.get("get", {})
        if operation.get("x-runkite-access") != {"verified_identity": True, "explicit_admin": True}:
            problems.append("export requires verified explicit Admin independent of legacy mode")
        security = operation.get("security", [])
        if not security or any(len(alt) != 1 or not set(alt) <= {"BearerAuth", "ApiKeyAuth", "AdminSessionAuth"} for alt in security):
            problems.append("export must not accept unauthenticated or Review authority")
        params = {(param.get("in"), param.get("name")): param for param in operation.get("parameters", [])}
        if set(params) != {("path", "id"), ("query", "tenant_id")} or params.get(("query", "tenant_id"), {}).get("required") is not True or operation.get("x-runkite-query-keys") != ["tenant_id"]:
            problems.append("export must require exactly one tenant selection without cursor/filter overrides")
        expected_id = schemas.get("OperationInvestigationSubject", {}).get("properties", {}).get("id")
        expected_tenant = schemas.get("OperationInvestigation", {}).get("properties", {}).get("tenant_id")
        if params.get(("path", "id"), {}).get("schema") != expected_id or params.get(("query", "tenant_id"), {}).get("schema") != expected_tenant:
            problems.append("export must retain opaque bounded identifiers and exact tenant scope")
        if operation.get("x-runkite-read-deadline-seconds") != 5 or operation.get("x-runkite-max-response-bytes") != 1048576 or operation.get("x-runkite-max-raw-query-bytes") != 1024 or operation.get("x-runkite-max-returned-source-event-rows") != 4020 or operation.get("x-runkite-allowed-methods") != ["GET", "HEAD"] or operation.get("x-runkite-request-body") != "rejected" or "requestBody" in operation:
            problems.append("export must retain one bounded read without request body")
        if operation.get("x-runkite-record-order") != ["manifest", "investigation", "(source,event*)*", "completeness"] or operation.get("x-runkite-terminal-required") is not True or operation.get("x-runkite-cursor-supported") is not False:
            problems.append("export must require final terminal ordering without resumable cursor")
        response = operation.get("responses", {}).get("200", {})
        content = response.get("content", {})
        wire = content.get("application/x-ndjson", {}).get("schema", {})
        if set(content) != {"application/x-ndjson"} or wire.get("type") != "string" or wire.get("maxLength") != 1048576 or wire.get("x-runkite-max-utf8-bytes") != 1048576 or wire.get("x-runkite-ndjson-record-schema") != {"$ref": "#/components/schemas/EvidenceExportRecord"}:
            problems.append("export wire must remain bounded typed NDJSON, not CSV or a bare JSON array")
        if response.get("headers", {}).get("Content-Disposition", {}).get("schema", {}).get("const") != 'attachment; filename="runkite-evidence.ndjson"':
            problems.append("export attachment filename must remain fixed and independent of user identifiers")
        if response.get("headers", {}).get("Content-Length", {}).get("schema") != {"type": "integer", "minimum": 1, "maximum": 1048576}:
            problems.append("export transfer length must retain the bounded byte contract")
        for status in ("200", "400", "401", "403", "404", "405", "501", "503"):
            headers = operation.get("responses", {}).get(status, {}).get("headers", {})
            if headers.get("Cache-Control", {}).get("schema", {}).get("const") != "no-store" or headers.get("X-Content-Type-Options", {}).get("schema", {}).get("const") != "nosniff":
                problems.append("export authorization/error/download responses must remain uncached and non-sniffable")
    return problems


def main() -> None:
    public = _load_spec("openapi.json")
    admin = _load_spec("openapi-admin.json")
    internal = _load_spec("openapi-internal.json")

    pub_routes = _spec_methods_paths(public)
    admin_routes = _spec_methods_paths(admin)
    internal_routes = _spec_methods_paths(internal)
    all_spec_routes = pub_routes | admin_routes | internal_routes

    go_routes = extract_routes()
    missing: list[str] = []

    for route in go_routes:
        parts = route.split(" ", 1)
        method, path = parts[0], parts[1]

        if method == "*":
            # Wildcard (Handle without method prefix): check that at least
            # one method for this path exists in any spec. The catch-all
            # "/" handler is the mux fallback, not a real route to document.
            if path == "/":
                continue
            found = any(
                r.endswith(f" {path}") for r in all_spec_routes
            )
            if not found:
                missing.append(route)
            continue

        key = f"{method} {path}"
        if key not in all_spec_routes:
            missing.append(route)

    integrity: list[str] = []
    for name, spec in (
        ("openapi.json", public),
        ("openapi-admin.json", admin),
        ("openapi-internal.json", internal),
    ):
        integrity.extend(_check_spec_integrity(name, spec))
    integrity.extend(_check_model_contract(public))
    integrity.extend(_check_run_manifest_contract(public))
    integrity.extend(_check_run_manifest_contract(admin, "AdminRunView"))
    integrity.extend(_check_connector_action_contract(admin))
    integrity.extend(_check_review_contract(admin))
    integrity.extend(_check_security_posture_contract(admin))
    integrity.extend(_check_overlay_authority_contract(admin))
    integrity.extend(_check_policy_preview_contract(admin))
    integrity.extend(_check_policy_history_contract(admin))
    integrity.extend(_check_policy_publication_contract(admin))
    for name, spec in (("public", public), ("internal", internal)):
        if any(path.endswith("/policy-preview") for path in spec.get("paths", {})):
            integrity.append(f"preview must not be exposed through the {name} API surface")
        if any(path.endswith("/policy-publication") for path in spec.get("paths", {})):
            integrity.append(f"publication must not be exposed through the {name} API surface")
    integrity.extend(_check_security_completion_contract(admin))
    integrity.extend(_check_credential_health_contract(admin))
    integrity.extend(_check_provider_verification_contract(admin))
    integrity.extend(_check_operation_investigation_contract(admin))
    integrity.extend(_check_evidence_export_contract(admin))
    for name, spec in (("public", public), ("internal", internal)):
        if any("/operation-investigations/" in path for path in spec.get("paths", {})):
            integrity.append(f"investigation must not be exposed through the {name} API surface")

    if missing or integrity:
        if missing:
            print(f"FAIL: {len(missing)} Go route(s) not found in any OpenAPI spec:\n", file=sys.stderr)
            for r in missing:
                print(f"  {r}", file=sys.stderr)
        if integrity:
            print(f"FAIL: {len(integrity)} OpenAPI integrity issue(s):\n", file=sys.stderr)
            for p in integrity:
                print(f"  {p}", file=sys.stderr)
        print(f"\nPublic spec ops : {len(pub_routes)}", file=sys.stderr)
        print(f"Admin spec ops  : {len(admin_routes)}", file=sys.stderr)
        print(f"Internal spec ops: {len(internal_routes)}", file=sys.stderr)
        sys.exit(1)
    else:
        print(f"OK: all {len(go_routes)} Go routes covered; specs integrity clean")
        print(f"  Public spec   : {len(pub_routes)} ops")
        print(f"  Admin spec    : {len(admin_routes)} ops")
        print(f"  Internal spec : {len(internal_routes)} ops")


if __name__ == "__main__":
    main()
