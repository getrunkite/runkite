# December documentation reconciliation

December 15, 2026. The maintainer requested an engineer's explanation of what
was built, why it was chosen, which alternatives and limits matter, and an
accurate path from the README into current operator and in-product help.
The [maintenance tracker](maintenance-tracker.md) owns ordering and closure.

## Reviewed boundary

The baseline was PR #157's tree `d506ab635111449b44939ab3b2da95e5c649cded`,
merged as `1d965266`. The current runtime remains immutable v0.11.0 at
`836f9b51a55a4858e38728fa5fc6388eeec073a8`. Later documentation source does not
change those published binaries, their embedded Admin assets or registry bytes.

Review covered the root README and onboarding, handbook and API/configuration
contracts, the engineering notebook and focused CPH records, public support
HTML and feature catalog, literal Admin help references, release evidence,
website hosting, and the accepted scope of issues #48, #52, #53, #153 and #158.
It combined source and evidence inspection with mechanical link checks.
It was not a new execution of every documented command or an independent
security assessment. A working link alone does not establish correct content.

## Findings and corrections

- **Entry points and availability:** keep the root README short. Add the
  verified GitHub Pages address and the static-host boundary. The public
  availability guide distinguishes the two websites, separate registry/GitHub
  resources, automatic qualified Pages publication and manual Cloudflare
  promotion. Reconcile completed #155 using actual delivery evidence.
  Deployment and Helm entry points now lead with the current v0.11.0 upgrade
  requirements while retaining the earlier v0.10.0 boundary's migration guidance.
- **Current guidance versus history:** lead task guides with shipped v0.11.0
  behavior. Preserve dated candidate results, failed attempts and old anchors.
  Add a connected notebook path through the final release and website recovery
  rather than erasing the design history with a bulk wording replacement.
- **Policy authority:** remove the handbook's contradiction that transactional
  publication and restoration are still future work. Preview, legacy CRUD,
  conditional SQL publication, local application and fleet acknowledgement are
  different contracts. Explain the availability cost of retaining a last-good
  evaluator and why polling cannot guarantee emergency revocation.
- **Credential evidence:** ordinary reads do not probe. The separate explicit
  Vault management-token check ships, but it does not test issued database
  access. Connect the lifecycle and provider guides without widening that
  claim. The isolated qualifier uses owned disposable fixtures and requires no
  organizational provider access.
- **Human authority:** configuration guidance must include appropriately
  authorized tenant Review approval, not describe all approval as Admin-only.
  Tenant capabilities, stored action bindings and applicable policy still apply.
- **Help and discoverability:** retain the shipped Admin's
  `policy.html#conditional-publication` link through a compatibility anchor.
  Fix the missing stable policy synchronization runbook anchor. Put newer
  Platform, provider and investigation workflows into the feature map and
  engineering index. Released self-hosted Admin still opens the custom domain;
  the alternate documentation address is a manual fallback for that binary.
- **Assessment readiness:** refresh #52's handoff to the actual release, add
  CPH adversarial cases and reviewer deliverables, and separate its old fixture
  history from closed #47 acceptance. Actual external assessment remains open.

## Two engineering lessons

### Validate help at the consuming boundary

The website checker could pass while an embedded Admin help link pointed to a
missing fragment, because compiled application references were outside its
input. The checker now validates literal `supportPage()` destinations against
the website being prepared. A compatibility alias repairs existing binaries
without rebuilding or replacing immutable v0.11.0 artifacts. This static check
does not execute dynamic help expressions or establish external-host availability.

### Incomplete metadata is never readiness

The first automatic Pages attempt after #157 failed before deployment because
the reported artifact count and returned list differed. No raw response was
retained, so its mismatch direction and remote cause remain unknown. An
unchanged rerun delivered successfully; that was not a code repair.

The #158 correction polls a zero/one count/list disagreement within the existing
60-second deadline. Any returned record must already have the exact upload ID,
attempt-specific name, explicit non-expiry and a valid size. Readiness requires
one consistent record with positive size. Multiple records, wrong identities,
invalid schemas and authorization errors remain immediate failures. Persistent
inconsistency times out. This reduces a bounded metadata visibility failure;
it neither retries deployment creation nor guarantees the downstream artifact
service will be ready. No response body or token is logged.

## Verification and operational follow-through

The initial offline inventory checked 79 HTML pages and 4,552 local references,
with no broken site links. A separate 60-literal Admin help audit found the
missing policy fragment. The focused notebook Markdown inspection checked 61
files and 1,059 parsed local links, identifying three references to one missing
runbook anchor. These are baseline inventory counts, not an exhaustive semantic
proof of every Markdown file or user workflow.

The integrated `make test-site` run passed 154 Python/Node cases, including
nine new help-checker cases and 24 Pages metadata cases. The prepared website
passed 4,574 local reference checks and all 60 literal Admin help targets. Its
16 cached original release files matched the pinned mirror inputs. A separate
heuristic inventory of 178 Markdown files and 1,895 local references passed;
its 746 external references were not re-fetched by that inventory. Markdown
heading inference has limits, so the AI SDK deployment heading now has an
explicit stable alias rather than relying on punctuation-dependent slugs.
The local in-app browser confirmed the shipped policy-help fragment lands at
the publication section. That page and the credential guide had no horizontal
page overflow at width 1280. The availability and credential guides rendered
their corrected scope and crosslinks.
This pass did not retest mobile, providers, installed binaries or file downloads.
Retain the exact final source and results in the PR. Hosted PR/main checks,
actual guarded Pages deployment and separate immutable-preview Cloudflare
promotion remain distinct steps. Do not mark a prepared source tree as live.

No runtime behavior, release version, provider credentials, DNS or database
records are changed by these documentation and Pages-readiness repairs.
The ordered tracker keeps actual outside-review and next-release OIDC gates
open, and closes an issue only after its own acceptance evidence is recorded.

### Completed publication, December 16 in India

[PR #159](https://github.com/getrunkite/runkite/pull/159) merged as `e1a3f394`
after all 13 PR checks passed. Its own main CI and Review HA passed, followed
by actual guarded Pages source/deploy run `49619043619`. Pages and the matching
Cloudflare preview, apex and `www` each passed 186 HTTP checks with all eight
complete archives. Personal Sharan Chrome saved actual archives from preview,
Pages and production, each matching the original release size and SHA256.

Cloudflare exact version `60240ca7-d688-4da8-ab96-0d25128008f9` was promoted
to 100%, deployment `c5ede983-00ff-4c2e-beed-7341f28a246e`, after current-main,
preview and actual Pages gates passed. The old version remains the rollback
reference. [Issue #158's completion evidence](https://github.com/getrunkite/runkite/issues/158#issuecomment-7746233711)
links hosted results and states the scope; its closed state was verified.
This follow-through adds actual publication and file-save evidence to the
earlier local pass. It adds no runtime upgrade or provider-access assurance.
