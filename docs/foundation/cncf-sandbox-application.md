# CNCF Sandbox application preparation

Prepared on **3 December 2026** against Runkite source `c60f41b2` and the
[current CNCF application form][application]. **Not submitted.** These answers
are prepared for review, not completed policy attestations or a contribution
agreement. Runkite is not a CNCF project.

The [AAIF Sandbox application][aaif] remains active. Its
[2 December intake follow-up][aaif-followup] does not withdraw that application.
Disclose the pending AAIF proposal in any CNCF discussion and resolve the
intended foundation destination before making incompatible commitments or
executing any asset-transfer agreement.

**Submission is blocked today.** The public [GitHub repository metadata][repo-api],
checked on 2 December, records creation at `2026-07-27T11:38:09Z`. Under the
current six-month rule, the age condition would be met on **27 January 2027**.
That date alone does not establish eligibility. The complete dependency and
artifact review, trademark review, current evidence and signatory decisions in
[CNCF readiness](https://github.com/getrunkite/runkite/blob/main/docs/foundation/cncf-readiness.md) must also be resolved before submitting.

The following headings map to the form. Recheck the live form, all URLs and
time-sensitive answers immediately before copying them into a public issue.

## Basic project information

### Project summary

Self-hosted operational control plane for agents whose native frameworks retain
their model loops.

### Project description

Runkite is an Apache-2.0, self-hosted control plane for operating AI agents across
Python and TypeScript frameworks. A Go binary provides authenticated admission,
dispatch, durable Threads and Runs, connector access, human approval, usage
accounting, audit and an embedded operations UI. Separate runners execute agents
through their frameworks' native APIs; model requests stay in those workers.

Clients use Agent Protocol HTTP, SSE or WebSocket interfaces. Runners use
Runkite's gRPC Runner Protocol. An MCP client can invoke a configured managed
agent as a tool. Applications that keep their own model loop can instead submit
individual tool decisions without creating managed runs.

The project addresses operational behavior that otherwise gets rebuilt inside
each SDK application: what survives a worker restart, which tool authority belongs
to an attempt, and which action needs review. Postgres and Redis are the supported
HA backend pair; SQLite and an in-process transport provide a local entry point.

Current governance is solo-maintainer led. Sandbox consideration would support
building independent maintenance and operator participation around these
boundaries. No independently verified production-adopter organizations are
claimed. Native tools that bypass the gates remain outside their enforcement,
and cancellation is cooperative.

### Project rather than reference architecture

Runkite is a reusable implementation, distributed as a control-plane binary,
runner and governance packages, and container images. Its APIs, storage and
transport interfaces are intended for independent deployments. Examples show
specific integrations, but are not the project itself. It is not an employer's
internal platform or a diagram showing how to assemble other products.

The form's reusable-project acknowledgment is for the submitter to confirm
after reviewing the then-current wording.

## Project details

### Organization repository URL

N/A for an organization-wide submission. Proposed scope is the repositories
listed below, not every present or future repository under `getrunkite`.

### Primary repository

<https://github.com/getrunkite/runkite>

### Additional repositories in proposed scope

<https://github.com/getrunkite/runner-protocol> is a public mirror of the Runner
Protocol material maintained in the primary repository. Changes land in the
monorepo and are published to the mirror. Include this related repository in the
asset inventory and confirm its treatment with CNCF before submission. It is not
an independently governed standards body.

Runkite is not separating from a parent project. No parent-project separation
vote is claimed or proposed as a substitute for any applicable requirement.

### Website

<https://getrunkite.com/>

### Roadmap

<https://github.com/getrunkite/runkite/blob/main/ROADMAP.md>

### Roadmap context

The community priorities are repeatable setup, accurate integration contracts,
independent operator evidence, sustainable maintenance and a complete
release-artifact inventory. Existing milestones tied to AAIF admission are
conditional AAIF targets, not CNCF graduation criteria or completed outcomes.
If a CNCF path is selected, discuss and publish any lifecycle-specific roadmap
changes under project governance rather than silently reusing AAIF milestones.

### Contributing guide

<https://github.com/getrunkite/runkite/blob/main/CONTRIBUTING.md>

### Code of Conduct

<https://github.com/getrunkite/runkite/blob/main/CODE_OF_CONDUCT.md>

This is the project's own conduct and reporting policy. It does not establish
CNCF affiliation or access to a foundation conduct committee. Confirm the file
has landed on the application branch's target before submitting this URL.

### Adopters

No independently verified production-adopter organizations are recorded for this
application. The published [vLLM Semantic Router walkthrough][sr-blog] and
[public reproduction materials][sr-reproduction] are integration-demonstration
evidence, not proof of production use, organizational sponsorship or endorsement.
Do not list outreach recipients, stars, downloads or the author's own environment
as independent production adopters.

### Maintainers

<https://github.com/getrunkite/runkite/blob/main/MAINTAINERS.md>

Sharan Harsoor, `@sharanharsoor`, is the sole listed maintainer and participates
in a personal capacity. The maintainer table must remain consistent with actual
responsibility. Neither the `getrunkite` organization nor an employer is evidence
of an additional independent maintainer organization.

### Security policy

<https://github.com/getrunkite/runkite/blob/main/SECURITY.md>

The policy provides private vulnerability reporting. Maintainer qualification,
CI scanning and published regression tests do not constitute an independent
security assessment or a response SLA.

### Standard or specification

The project implements an Agent Protocol client-facing API and MCP interfaces.
Its own [Runner Protocol](https://github.com/getrunkite/runkite/blob/main/runner-protocol/PROTOCOL.md) is a versioned
worker contract maintained in this repository, not an industry standard. The
published mirror supports public discussion. Runkite's internally named `a2a`
API is agent delegation; it is not an implementation of the separate Agent2Agent
interoperability specification.

### Separation from a business product or service

Runkite is maintained by an individual in a personal capacity. This submission
does not represent an employer or a corporate sponsor. Runkite is self-hosted;
there is no required vendor-operated control-plane service. Current scope and
decision authority are documented in [GOVERNANCE.md](https://github.com/getrunkite/runkite/blob/main/GOVERNANCE.md).
Any future commercial offering must preserve a clearly documented boundary with
the proposed foundation-hosted project.

### Paid infrastructure and subscriptions

Running Runkite does not require a paid Runkite service or paid community
subscription. Operators select their own infrastructure and model providers.
The repository contains local examples and does not require an AWS account.
The public site is static; its retained public Admin link currently leads to an
availability page, not a running control-plane demo.

Project accounts, domain renewal and build infrastructure still need a current
cost and ownership inventory from the maintainer. No verified monthly operating
cost is recorded here. Complete that disclosure before submission; do not answer
that the entire project has zero recurring costs merely because its runtime is
self-hosted. See [site hosting](https://github.com/getrunkite/runkite/blob/main/docs/site-hosting.md) and
[readiness](https://github.com/getrunkite/runkite/blob/main/docs/foundation/cncf-readiness.md).

## Cloud native context

### Why CNCF

The proposed contribution is operational infrastructure for agent workloads,
with separable execution, explicit authority, durable recovery and standard
observability interfaces. CNCF is a plausible home for discussing these
contracts with platform, runtime and security communities. The goal is broader
technical stewardship and independent operation, not a badge or an assurance of
foundation marketing. AAIF remains an active application while this alternative
is evaluated; neither application establishes admission.

### Benefit to the landscape

Runkite operates native-framework agents through one managed run lifecycle
instead of requiring each application to implement dispatch, attempt identity,
reclaim, connector grants and human review independently. A framework can change
without moving its model loop into the Go plane. An app can also use the smaller
decision-only boundary when it does not want managed execution.

The distinction must be evaluated against actual overlap. Runkite is not
claiming that these concerns are absent from every existing CNCF or agent
project. Its proposed contribution is the concrete implementation and recovery
contracts linked below, with their present limitations.

### Cloud native fit

The [architecture](https://github.com/getrunkite/runkite/blob/main/docs/architecture.md) separates clients, an HTTP/gRPC service
fleet, shared state/transport services and independent worker
processes. Durable authority remains in state and transport backends rather
than a particular worker's memory. The project includes
[Helm packaging](https://github.com/getrunkite/runkite/tree/main/deploy/helm/runkite), container builds, readiness,
tenant-scoped access, Prometheus metrics and optional OTLP trace export.

This aligns with CNCF's [cloud native definition][cloud-native-definition] of
interoperating, manageable and observable systems. It does not imply that every
backend is equally qualified or that Helm installation proves cloud HA.
Postgres/Redis is the supported backend profile; Kubernetes packaging and
recorded recovery checks retain the limits in the deployment documentation.

### CNCF integrations and dependencies

- **gRPC and Protocol Buffers:** the worker contract is defined in
  [`proto/runner.proto`](https://github.com/getrunkite/runkite/blob/main/proto/runner.proto) and implemented by the
  [bridge](https://github.com/getrunkite/runkite/blob/main/internal/bridge/server.go). Independent Python and TypeScript
  workers consume assignments and report events through that interface.
- **OpenTelemetry:** [`internal/tracing`](https://github.com/getrunkite/runkite/tree/main/internal/tracing) configures
  OTLP export to an operator-selected receiver. This is operational trace
  export, not automatic capture of every native model generation or a second
  observability UI.
- **Prometheus:** the plane exposes a metrics surface for an external scraper.
  The product does not embed a Prometheus server.
- **Kubernetes and Helm:** the chart packages the plane and optional runner
  workloads. NetworkPolicy requires an enforcing CNI; a rendered policy is not
  proof of actual isolation. See [deployment](https://github.com/getrunkite/runkite/blob/main/docs/deployment.md).
- **OpenShell:** an [experimental external workload bridge](https://github.com/getrunkite/runkite/blob/main/docs/internal/constrained-execution.md)
  uses the separate runtime through a bounded JSONL contract. The recorded
  qualification is pinned to OpenShell 0.1.8 and its documented cases. Existing
  native SDK workers are not automatically sandboxed, and no compatibility
  result for a later OpenShell release is claimed.

### Cloud native overlap

[kagent][kagent] is Kubernetes-native infrastructure for building and operating
agents. Runkite overlaps on managed agent operation, tools and observability.
Runkite's emphasis is a separate Go control plane around existing Python and
TypeScript framework code, with managed lifecycle and run-bound connector
authority, usable outside Kubernetes as well. No tested kagent/Runkite
interoperability is claimed.

[OpenShell][openshell] supplies policy-enforced sandboxed execution. Runkite's
ordinary workers do not provide that kernel/process boundary. Its experimental
bridge delegates isolation to the external runtime while retaining managed-run
and business-tool authority. The runtime and plane have distinct enforcement
responsibilities; neither side's configuration proves the other side works.

### Similar projects outside CNCF

[agentgateway](https://agentgateway.dev/) and Agent Router address traffic and
gateway concerns and are relevant overlap. They should not be described as CNCF
projects merely because they are relevant comparisons. Runkite permits a
runner's model client to retain an external gateway. Native framework runtimes
and durable workflow engines also overlap with parts of its lifecycle surface.
The application should demonstrate a useful boundary, not claim a unique or
universal security position.

### Cloud Native Landscape and LFX Insights

No Runkite listing or LFX project entry is claimed in this preparation. Recheck
the [Landscape](https://landscape.cncf.io/) and
[LFX Insights](https://insights.linuxfoundation.org/) before answering the live
form, and attach an exact project URL if one exists. A foundation application or
another project's Insights entry is not Runkite listing evidence.

## CNCF policies

### Prospective acknowledgments

The live form includes trademark/accounts, IP-policy and naming acknowledgments.
**None is selected or executed by this document.** The authorized individual
signatory must review the current wording, related agreements, dependency
evidence and pending AAIF commitments at submission time. No trademark search
or completed naming clearance is asserted here. The name does not use `kube`
or `k8s`; that observation is not a general trademark clearance.

### First-party license exception

No first-party license exception is proposed for current Apache-2.0 source.
Previously published BUSL artifacts keep their original terms. Preserve that
boundary in the proposed asset and historical-release scope; see the
[transition record](https://github.com/getrunkite/runkite/blob/main/docs/internal/apache-2.0-transition.md).

### Dependency exceptions

**Not yet cleared for a final answer.** The [dependency scope](https://github.com/getrunkite/runkite/blob/main/docs/foundation/dependency-scope.md)
identifies reciprocal-license and attribution items, including MySQL and
HashiCorp Go modules, Python Psycopg and bundled fonts. Compare exact versions,
use and redistribution against the [allowed-license policy][allowed-licenses]
and [exception database][exceptions]. Existing exceptions can be conditional and
component-specific; a matching license name is insufficient. Do not enter
`N/A` for all dependencies until the full graph and actual release artifacts
have been reviewed and any required exception has been resolved.

### Domain technical review

No CNCF TAG presentation, completed Day 0 review or endorsement is claimed.
Potential technical discussion areas are workload operation, distributed
recovery, connector authority and the separation of trusted workers from
sandboxed code. Record actual meeting notes or questionnaire results only
after those activities occur.

## Contact information

Application contact: **Sharan Harsoor**, personal capacity,
<sharanharsoor@gmail.com>, [@sharanharsoor](https://github.com/sharanharsoor).

Proposed individual signatory details for review:

| Name | Country | Email address |
| --- | --- | --- |
| Sharan Harsoor | India | sharanharsoor@gmail.com |

This identifies the proposed contact. It does not sign an agreement, make an
employer a party, authorize credential sharing or transfer an asset.

## Additional information

### CNCF contacts

No CNCF leadership contact has agreed to sponsor, review or endorse this
application. Add a person only with their consent and describe their actual
involvement.

### Implementation and qualification evidence

- [`createRunCtx` and run creation](https://github.com/getrunkite/runkite/blob/main/internal/api/runs.go),
  [dispatch/worker bridge](https://github.com/getrunkite/runkite/blob/main/internal/bridge/server.go), and the
  [runtime recovery design record](https://github.com/getrunkite/runkite/blob/main/docs/internal/runtime-hardening.md).
- [`newMCPServer` and `mcpToolHandler`](https://github.com/getrunkite/runkite/blob/main/internal/api/mcpserver.go) expose
  configured agents through the existing managed-run path. The
  [MCP contract](https://github.com/getrunkite/runkite/blob/main/docs/mcp-server.md) documents transport and authorization limits.
- [Connector session resolution](https://github.com/getrunkite/runkite/blob/main/internal/connector/registry.go) and
  [connector policy](https://github.com/getrunkite/runkite/blob/main/docs/connectors.md) document secret references, grants and
  where requests cross the enforcement boundary.
- [v0.10.0 publication verification](https://github.com/getrunkite/runkite/blob/main/docs/internal/release-verification-v0100.md)
  records the source, packages and images actually checked on 18 November 2026.
  It is historical evidence, not a new qualification of this documentation
  branch or a later release. Refresh the release reference before submission.
- [Limitations](https://github.com/getrunkite/runkite/blob/main/docs/limitations.md), [security assessment](https://github.com/getrunkite/runkite/blob/main/docs/security-assessment.md)
  and [support tiers](https://github.com/getrunkite/runkite/blob/main/docs/architecture.md#backend-support-tiers) remain part of
  the evidence, including untested behavior and unsupported deployment choices.

### Submission decision

Keep the AAIF proposal active while preparing this alternative. Once age,
documentation, dependency/IP, cost, naming and current-evidence gates are met,
confirm the chosen foundation path and the then-current requirements. Submit
through the official form only after the signatory has reviewed its actual
commitments. Do not announce donation, membership, acceptance or a completed
transfer based on this prepared application.

[application]: https://github.com/cncf/sandbox/blob/main/.github/ISSUE_TEMPLATE/application.yml
[aaif]: https://github.com/aaif/project-proposals/issues/69
[aaif-followup]: https://github.com/aaif/project-proposals/issues/69#issuecomment-7352344350
[repo-api]: https://api.github.com/repos/getrunkite/runkite
[sr-blog]: https://vllm-sr.ai/blog/runkite-ai-sdk-semantic-router/
[sr-reproduction]: https://gist.github.com/sharanharsoor/84f4dbd4913106d06f8b8156fa8f47a9
[cloud-native-definition]: https://github.com/cncf/toc/blob/main/DEFINITION.md
[kagent]: https://www.cncf.io/projects/kagent/
[openshell]: https://www.cncf.io/projects/openshell/
[allowed-licenses]: https://github.com/cncf/foundation/blob/main/policies-guidance/allowed-third-party-license-policy.md
[exceptions]: https://exceptions.cncf.io/exceptions.json
