# Python downloads and the Cloudflare edge

Recorded December 17, 2026. **Status: production download compatibility verified.**
The maintainer reported deploying the supplied Configuration Rule. Subsequent
actual default-Python delivery passed on both production hosts. Configuration
read-back and surrounding-setting preservation were not independently inspected.

## Observation and coverage gap

Default Python 3.14 `urllib` GET requests to the apex and `www` download catalog,
v0.11.1 manifest, checksums and original Darwin arm64 archive returned HTTP 403
with Cloudflare error 1010. The archive's HEAD request also returned 403.
The same independent Pages paths returned 200, including the complete
16,147,585-byte archive with its original SHA256. Curl and the descriptive
`Runkite-Cloudflare-acceptance/1.0` client reached production successfully.

The prior v0.11.1 reports passed 197 checks using the descriptive client. Their
content/hash evidence remains valid for that identity, but did not establish
default Python compatibility. The release mirror retains its legitimate
descriptive identity. A failed default request must remain failed without
retrying under another identity.

[Cloudflare documents error 1010](https://developers.cloudflare.com/support/troubleshooting/http-status-codes/cloudflare-1xxx-errors/error-1010/)
as a browser-signature block. Browser Integrity Check can reject a request
before Worker execution; Worker JavaScript and asset response headers cannot
repair that rejection.

## Scoped configuration

The [rule object](../../deployment/cloudflare-public-downloads-rule.json)
belongs in the zone-level `http_config_settings` phase. It changes only `bic`
to false for apex/`www` GET and HEAD requests to exact `/downloads` or paths
under `/downloads/`. The slash boundary excludes `/downloads-other`.
Other hosts, methods, support pages and Admin/backend paths do not match.
Keep global BIC, other security products, rate controls and release bytes intact.

Confirm the active owned-zone routes target `runkite-website`. Managed
`workers.dev` previews enforce separate BIC that an owned-zone rule cannot
change. Their explicit `--preview-content-only` checker mode qualifies content
with the named client and leaves default Python compatibility unverified.
Normal production and Pages checks use actual default urllib for downloads.

## Access, application and rollback

[Cloudflare requires Zone > Config Rules > Edit](https://developers.cloudflare.com/rules/configuration-rules/create-api/).
The inspected personal Wrangler session has `user:read`, `account:read`,
`workers_scripts:write` and `offline_access`, without Config Rules editing.
Its zone-list request returned 200 with an empty list, which established no
target zone or rule authority. Browser controls were unavailable in the session.

Before applying, retain the global BIC value, configuration ruleset ID/version
and existing rule bodies, IDs and order. Inspect the stable rule `ref` to avoid
duplicates. For an existing phase ruleset, append only this rule using
`POST /zones/{zone_id}/rulesets/{ruleset_id}/rules`. Do not replace the complete
ruleset with this single rule. Put this specific exception after overlapping
rules that set `bic`, because the last matching value wins. If the phase does
not exist, create a zone ruleset for `http_config_settings` with this rule.

Equivalent dashboard fields are Configuration Rule, the supplied expression,
Browser Integrity Check **Off**, enabled. Read back the generated rule ID and
verify surrounding rules retain their fields and order. The
[settings reference](https://developers.cloudflare.com/rules/configuration-rules/settings/#browser-integrity-check)
defines `bic`. For rollback, disable only this recorded rule. Before deleting
it, verify its ID, ref and contents against the application receipt.

## Acceptance procedure

Use actual default urllib, normal TLS, no cookies/authentication and no explicit
User-Agent override. Keep that client across permitted redirects. Require all
three manifests, twenty-four original files and twelve complete archive
responses to match original hashes, sizes, gzip format and host-specific
headers. Check `/downloads`, `/downloads/`, missing files and representative
HEAD responses on both hosts. HEAD success does not establish Range support.

Retain curl/descriptive-client controls. Check unrelated paths/methods without
assuming that a nonmatching rule must produce a security rejection. Record
rule ID/version/order and surrounding settings when Config Rules read access
is available. HTTP success alone does not establish those configuration facts.

## December 17 live observations

At 05:00 UTC, Python 3.14.8 with its actual `Python-urllib/3.14` identity,
normal TLS, no cookies/authentication and no User-Agent override passed 198
HTTP checks on each production host. Each report includes 36 default-Python
download checks, all three manifests, twenty-four original files and twelve
complete original archives across v0.10.0, v0.11.0 and v0.11.1. Hashes, sizes,
gzip signatures, attachment and cache headers matched their expected contracts.

Both hosts returned HEAD 200 with no body and the expected gzip MIME,
attachment filename and immutable cache policy. Content-Length was absent;
that is not a failed HEAD contract. A missing download and `/downloads-other/`
returned 404, a support page returned 200, and POST to a manifest returned 405.
These are application observations. No before-baseline exists for unrelated
paths, so they do not prove rule boundaries or that global BIC stayed enabled.
The reviewed template is scoped; the deployed configuration is user reported.

Independent Pages passed all 36 default-Python download checks and twelve
complete archives. Its initial whole-site report retained one unrelated
stylesheet 503. A separate same-client retry at 05:04 UTC returned 200 and
matched the expected 7,666 bytes and SHA256. The original failed report remains
retained rather than being relabeled green.

Evidence is under the private task output `runkite-python-downloads-20261217`:
`default-python-before.json`, `apex-default-python-after-rule.json`,
`www-default-python-after-rule.json`, `pages-default-python.json`,
`pages-css-retry.json` and `method-path-observations-evaluated.json`.
The initial method/path report also remains retained: its assumptions of
mandatory Content-Length and unrelated-path 403 were too strict. The separate
evaluation explains the corrected HTTP contract without changing observations.

Offline regressions exercise actual loopback urllib requests, default identity
through redirects, complete gzip/hash verification and a real 403/1010 that
stays failed without identity fallback. Nineteen focused acceptance tests pass;
104 relevant Pages, mirror, acceptance and link tests pass in total. A broader
205-test run initially included one adapter fixture requiring the new client
evidence, subsequently repaired, and three unrelated isolated-HA wrapper
failures caused by this local sandbox's unwritable `/tmp`. That broad local
run is not recorded as green. No fresh interactive browser test was available
for this follow-up, and HEAD checks do not qualify Range requests.
