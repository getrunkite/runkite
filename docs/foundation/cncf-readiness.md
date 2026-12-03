# CNCF Sandbox readiness

Prepared on 3 December 2026 against Runkite main
[`c60f41b2`](https://github.com/getrunkite/runkite/commit/c60f41b29daf37b22b62dbec4175fc055780200d)
and the documentation changes accompanying this record.

**Status: preparation only. No CNCF application has been submitted.** The
[AAIF application](https://github.com/aaif/project-proposals/issues/69) remains
active. Its [2 December intake follow-up](https://github.com/aaif/project-proposals/issues/69#issuecomment-7352344350)
asks what is needed to progress it. Runkite is not claiming admission to either
foundation. No project assets have been transferred through this preparation.

The [prepared application](cncf-sandbox-application.md) maps the current CNCF
form to source evidence. It must be refreshed before submission. Do not treat
the presence of that document as permission to accept legal commitments.

## The repository-age gate

The public [GitHub repository API](https://api.github.com/repos/getrunkite/runkite)
was inspected in the browser on 2 December 2026. It reported:

```json
{
  "created_at": "2026-07-27T11:38:09Z",
  "pushed_at": "2026-11-21T15:21:41Z",
  "license": { "spdx_id": "Apache-2.0" }
}
```

The [current application](https://github.com/cncf/sandbox/blob/main/.github/ISSUE_TEMPLATE/application.yml)
requires an actively developed repository at least six months old and says
younger applications will be closed. The age condition reaches six calendar
months on **27 January 2027**. This is the earliest date supported by that
specific condition, assuming the requirement remains the same. It is not a
submission promise, a conclusion that every other condition is met, or an
approval estimate. Commit author dates do not substitute for repository age.

## Evidence already available

- [Apache-2.0 LICENSE](../../LICENSE) for current first-party source. Historical
  BUSL release artifacts retain their shipped terms; see the
  [transition record](../internal/apache-2.0-transition.md).
- [Maintainer table](../../MAINTAINERS.md) with Name, GitHub ID and
  Company/Organization columns. The sole maintainer participates in a personal
  capacity. The table does not imply employer representation or diversity.
- [Code of Conduct](../../CODE_OF_CONDUCT.md), [contributing guide](../../CONTRIBUTING.md),
  [governance](../../GOVERNANCE.md), [security reporting](../../SECURITY.md) and
  [public roadmap](../../ROADMAP.md). The conduct policy identifies the current
  moderator and the lack of an independent appeals panel.
- [Architecture](../architecture.md), [supported deployment profiles](../deployment.md),
  [limitations](../limitations.md) and [integration contracts](../integrations.md).
  These explain a reusable project, rather than a company-specific reference
  deployment. Source and release qualification are distinct.
- [Published v0.10.0 artifacts](https://github.com/getrunkite/runkite/releases/tag/v0.10.0)
  and the [publication record](../internal/release-verification-v0100.md).
  These establish shipped software, not independent production adoption.
- [Published Semantic Router walkthrough](https://vllm-sr.ai/blog/runkite-ai-sdk-semantic-router/)
  and its [upstream PR](https://github.com/vllm-project/semantic-router/pull/5883).
  This is integration evidence, not an adopter endorsement or production report.

Do not create an empty or speculative adopters list. List an organization only
with permission and evidence of the actual use being described. CNCF recommends
production adopters and diverse maintainers; the inspected Sandbox form does
not specify a minimum count for either.

## Dependency review and exception evidence

The [dependency scope record](dependency-scope.md) remains a selected inventory,
not a complete IP-policy clearance. The current
[allowlist policy](https://github.com/cncf/foundation/blob/main/policies-guidance/allowed-third-party-license-policy.md)
and [published exceptions](https://exceptions.cncf.io/exceptions.json) were
checked on 3 December. The retrieved exception data reports its own last update
as 7 September 2026; inspect the then-current data again before submission.

- MySQL driver MPL-2.0 exception `exc-2019-03-11-020` applies to all CNCF
  projects under its stated separation or upstream-fetch conditions. Match the
  actual `go-sql-driver/mysql` version and distribution to those conditions.
- HashiCorp LRU MPL-2.0 exception `exc-2019-03-11-027` names
  `github.com/hashicorp/golang-lru`. Runkite uses the `/v2` module. Confirm that
  scope with CNCF rather than silently extending an exception to a new path.
- No Psycopg, Inter or JetBrains Mono entry was found in the retrieved exception
  data. That observation is not a rejection decision. Record the resolved
  Psycopg and native-wheel versions, font use and redistribution paths, then
  ask whether an applicable exception exists or a request is needed. An OFL
  exception for another font does not establish permission under CNCF policy
  for these fonts.
- Retain the MCP Go SDK's upstream license-transition notices. Review actual
  distributed files and their use instead of treating one package SPDX label
  as proof of every file's license.

Do not relabel third-party code, remove notices, or delete a working backend
merely to make an application checkbox pass. First-party licensing and
foundation dependency policy answer different questions.

## Submission checklist

The current maintainer owns this checklist. A later contributor should record
the date, exact revision, artifacts and evidence for each completed check.

1. **Refresh eligibility.** Reopen the CNCF form, process, lifecycle and naming
   rules on or after the age date. Confirm ongoing development and direct links
   to all required files on the published branch. Merge documentation before
   using main-branch URLs in a submitted application.
2. **Resolve foundation destination.** Check the live AAIF issue and any private
   correspondence the owner has received. Keep it active while assessing fit.
   Disclose the existing application to CNCF. No explicit parallel-application
   prohibition was found in the inspected CNCF form/process; that is not
   affirmative permission from both foundations. Resolve the intended home
   with staff before accepting competing contribution obligations.
3. **Review naming and asset authority.** Check the current naming/trademark
   requirements and the owner's authority over the project name, domains,
   repositories, package namespaces and official accounts. Repository names
   alone are not trademark clearance. Identify project assets separately from
   the maintainer's personal accounts. Do not transfer personal accounts or
   publish credentials as application evidence.
4. **Complete the distribution inventory.** Identify the exact source revision
   and checksums/digests being proposed. Inventory Go direct/indirect modules,
   bundled Admin JavaScript and fonts, npm runner/governance tarballs, Python
   runner/governance wheels and their resolved extras/native dependencies,
   checkout examples/build tools, and each distributed OCI image variant and
   base layer. Cover all supported platforms. Record versions, licenses,
   notices, redistribution obligations and exception IDs/conditions. A
   vulnerability scan or manifest-only list is not this inventory.
5. **Resolve policy questions.** Match each distribution to the allowlist and
   approved exceptions. Seek a scoped exception or staff clarification where
   necessary. Preserve the findings and staff decision links. Do not enter
   `N/A` in the dependency question until supported by that evidence.
6. **Refresh the technical case.** Recheck overlaps with kagent, OpenShell,
   agentgateway and other current projects. Distinguish tested integrations,
   configuration opportunities and unsupported pairings. Update adopter and
   contributor evidence only with consent. Confirm any Landscape or LFX listing
   directly; a link to the service is not proof of a listing.
7. **Review commitments with the owner.** The form contains prospective asset
   and IP-policy acknowledgments and names a contribution-agreement signatory.
   Preparation does not check or accept them. Sharan Harsoor, participating in
   a personal capacity from India, must review the then-current agreement and
   authorize submission and any later binding execution separately.
8. **Submit once the checks pass.** Use the official Sandbox issue form through
   the personal `sharanharsoor` account. Record the submitted issue URL, source
   revision and remaining reviewer questions here. Keep product pages free of
   CNCF membership or hosted-project claims until the admission conditions
   actually hold.

## Why these checks remain separate

The source tree can demonstrate that a runner reports events or that the plane
checks an approval. It cannot demonstrate another team's production adoption,
an external trademark right, a foundation vote or a signed asset transfer.
That is why this packet links implementation evidence, records remaining
external decisions and preserves AAIF's live record separately.

Preparing CNCF is useful before the age gate opens: clearer stewardship and
contribution rules help contributors today. A foundation badge is not a
replacement for independent operation, tested recovery or maintained software.
The foundation documentation itself changes no runtime contract or release
version. CI on this branch also prompted a separate
[dependency security refresh](../internal/dependency-security-refresh-dec2026.md).
Its source fixes require newly qualified artifacts and do not alter published
v0.10.0 downloads.

## Official references

- [Sandbox application and checklist](https://github.com/cncf/sandbox/blob/main/.github/ISSUE_TEMPLATE/application.yml)
- [Sandbox process](https://github.com/cncf/sandbox/blob/main/README.md)
- [Project lifecycle](https://contribute.cncf.io/projects/lifecycle/)
- [CNCF IP policy](https://github.com/cncf/foundation/blob/main/charter.md#11-ip-policy)
- [Allowlist policy](https://github.com/cncf/foundation/blob/main/policies-guidance/allowed-third-party-license-policy.md)
- [Exception records and guidance](https://github.com/cncf/foundation/tree/main/license-exceptions)
- [CNCF Code of Conduct](https://github.com/cncf/foundation/blob/main/code-of-conduct.md)
- [TOC FAQ, including membership and pay-to-play](https://github.com/cncf/toc/blob/main/FAQ.md)
