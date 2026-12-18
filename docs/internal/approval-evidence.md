# Who signed, and what evidence survived?

December 18, 2026 | Admin source after v0.11.1

## Decision

Offer an [offline exercise in Admin](../admin.md#approval-evidence).
Defer live signing and external publication. A reviewer wants to know
which operation a credential was used for. An investigator wants to
know whether the evidence available today matches an earlier observation.
Those questions have different trust requirements.

Take the example vote to publish a document. Someone changes the later
collection flag from partial to complete. All signed vote fields still
match. A separately retained checkpoint over the collection would expose
the discrepancy. An older signed checkpoint can also match the bytes.
Detecting that rollback requires knowing which checkpoint to expect.

| Observation | What it permits us to conclude | What remains open |
| --- | --- | --- |
| Assertion matches | The test credential signed a challenge bound to the sample vote | Human intent, hardware identity, current authority and quorum |
| Checkpoint matches | The synthetic evidence agrees with the pinned test reference | Custody outside the bundle, completeness of source data and service effects |
| Key now revoked or challenge spent | Historical bytes still verify in the example | Valid authority at decision time requires the historical key and policy record |
| Missing receipt | No checkpoint comparison is available | Whether any witness ever saw the data |

### Existing contracts

- [Managed approvals](approval-authority-and-quorum.md) bind the exact
  operation and count distinct reviewer identities. A second device for
  the same identity would add no vote. Approving does not dispatch a tool.
- [Export validation](scoped-evidence-export.md) checks the decoded NDJSON
  prefix against a digest in its unsigned terminal. It excludes that
  terminal from the digest. An editor able to replace both can recompute
  it. The file remains a bounded collection with `history_complete=false`.
- [Delivery acknowledgements](action-delivery-outbox.md) describe
  transport. Even a signed delivery request and an HTTP success do not
  demonstrate durable retention by an independently controlled witness.

No handler, database migration, permission, credential or export format
changes in this exercise. Do not use the example to validate a user file.

## How to inspect the experiment

The [generator](../../admin-ui/tests/generateApprovalEvidence.mjs) uses
a disposable Chromium virtual authenticator with user verification
simulated and a separate in-memory P-256 witness key in Node. It exports
only [public test data](../../admin-ui/src/test-fixtures/approvalEvidence.ts).
The application requests no credential. Both trust references and the
expected latest digest ship together. Anyone replacing the bundle could
replace all three. This tests the comparisons, not independent custody.

1. The vote includes an explicit purpose and version, tenant, pending
   action, agent, original run and incarnation, exact decimal generation,
   connector, tool, argument digest, target, policy and tool revisions.
   It includes requester, reviewer, quorum, exclusion rule, approve or
   deny, credential ID, a random 32-byte nonce and a challenge expiry.
   The empty tool revision is an exact value. All identifiers and
   revision digests are examples. No raw arguments are needed.
2. The WebAuthn challenge is SHA-256 over the vote. For this **fixed
   vector only**, object bytes mean UTF-8 compact JSON in generator field
   order. The [browser check](../../admin-ui/src/lib/approvalEvidence.ts)
   reconstructs the challenge and checks the recorded localhost origin,
   ceremony type, cross-origin flag, credential ID, relying-party hash,
   presence and verification flags. It verifies the ES256 assertion over
   authenticator data followed by the client data hash. The generator
   checks the original DER signature and the converted fixed-width form.
   This narrow replay accepts only the example layout. It is unsuitable
   as a general relying-party implementation.
3. A checkpoint covers purpose, tenant, subject, sequence, previous
   receipt digest and SHA-256 of the entire synthetic evidence object.
   This includes the vote, assertion and both completeness flags.
   Two signatures cover the same evidence at different positions. The
   second links to the whole first receipt. Comparing a signed receipt
   against the separately specified latest digest catches the older one.
4. The fixture clock starts at 00:01 UTC on December 18, 2026. At
   00:02 the challenge expires. Replay and revocation flags are simulated.
   The exercise runs those comparisons separately from verification of
   the historical bytes. It never changes a reviewer record.

## Conditions for a real pilot

Start with a named verifier, a reason to require extra proof and an
independent owner for any witness. If the need is only to inspect an
operation, use the existing timeline and export. Do not introduce an
authentication dependency or publish tenant data for that use case.

### Reviewer and device lifecycle

- Enroll after verified sign-in and step-up. Associate a public key and
  credential ID with the exact reviewer, tenant and relying party. Record
  enrollment, authenticator policy and changes. Decide whether synced
  credentials are acceptable. The [WebAuthn specification](https://www.w3.org/TR/webauthn-3/)
  covers multi-device credentials, registration, assertion verification
  and attestation limits. A successful assertion alone does not identify
  a particular physical device or prove the person saw accurate terms.
- A server must construct a versioned, unambiguous decision from the
  durable pending record, show the exact operation for review, issue a
  short-lived random challenge and bind it to that operation, decision,
  reviewer and session. Use a maintained server verifier with explicit
  origin and relying-party settings. Recheck the current principal,
  tenant, role, requester exclusion, original run, revisions and quorum.
  Atomically consume the challenge with the vote. Test expiry, concurrent
  replay, policy changes, duplicate reviewers and server restarts.
- On loss or suspected compromise, suspend use, invalidate outstanding
  challenges and require verified recovery with an independent approver.
  Rotate by enrolling a new key under a new ID. Preserve historical public
  keys, effective times, compromise windows and revocation records for
  retained evidence. If historical status is unknown, say so. Never
  silently downgrade an enforced flow to a session-only decision.

### Evidence outside the primary store

- For an actual export, commit to the exact decoded bytes including the
  terminal, format version, scope, coverage and position. Define framing
  and test cross-language vectors before signing. Preserve the original
  redaction and incomplete-history labels. A witness cannot recover
  omitted events or establish that a recorded claim was true.
- Pin the witness key and latest known checkpoint outside the writer's
  control. Require an authorized destination, separate administration,
  scoped read access and a verifier able to work after primary-store loss.
  Minimize metadata sent outside the tenant. Approve retention, deletion,
  key rotation, recovery and cost before sending even a digest.
- Distinguish queued, witnessed, unavailable, stale and conflicting receipts.
  Test a restored older database, stale or split witness views, missing
  links, duplicates, outages, rotation and independent retrieval. Bound
  retry work. Never report success from a queued write. Decide explicitly
  whether an outage should block dispatch or leave evidence pending.
  [RFC 9162 section 2.1.4](https://www.rfc-editor.org/rfc/rfc9162.html#section-2.1.4)
  illustrates consistency proofs for append-only logs. The two-receipt
  exercise implements no transparency log.

## Reproduction and limits

From `admin-ui` with the locked dependencies, run `npm run lint`, `npm test`
and `npm run build`. Rebuild the Go binary to pick up the embedded assets.
The [tests](../../admin-ui/src/lib/approvalEvidence.test.ts) exercise every
vote field, both signatures, altered coverage, key status, expiry, replay
and checkpoint freshness. To generate a separate vector for comparison,
use a disposable environment with matching Chromium and Playwright Core.
Run `node tests/generateApprovalEvidence.mjs` with an optional absolute
path to that package. Output goes to stdout. Different keys, nonces and
signatures are expected. No regeneration is needed to use the exercise.

Open the [walkthrough](../../site/support/admin-guide.html#approval-evidence)
on HTTPS or localhost. After the Admin shell loads, watch requests and Web
Storage while switching scenarios. Verify the calculated digest changes
only for altered content. Reset, repeat, then check the unavailable state
without Web Crypto. Confirm tenant Review has no link to the exercise.

Local Chromium on Linux arm64 checked all eight scenarios from 320 to
1440 pixels, reset, keyboard activation and unavailable Web Crypto. No
additional requests, credential calls or Web Storage writes were observed
during the exercise. A separate Go check verified two generated vectors
and rejected swapped public keys. No hardware key, real identity, live
signing service, external archive or production recovery was tested.
