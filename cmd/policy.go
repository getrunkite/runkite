package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/getrunkite/runkite/internal/config"
	"github.com/getrunkite/runkite/internal/hooks"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
)

// policyGrantLister is implemented by SQL stores that persist Admin overlays.
type policyGrantLister interface {
	ListPolicyGrants(ctx context.Context) ([]*models.PolicyGrant, error)
}

// mandatoryHITLLister is implemented by SQL stores that persist Admin
// mandatory_hitl overlays.
type mandatoryHITLLister interface {
	ListMandatoryHITLRules(ctx context.Context) ([]*models.MandatoryHITLRule, error)
}

// initPolicy loads langgraph.json's "policy" section (first file) and
// builds an Engine. Absent policy preserves V1 open behavior. Configuration
// errors and unsupported required-audit backends must stop startup.
// When policy.siem is set, registers an async WebhookSink on dispatcher
// for policy_decision events and attaches it as the Engine's Exporter.
// runEvents is true by default (tool_auth RunEvents on denials) unless
// policy.run_events is explicitly false.
func initPolicy(configPath string, store state.Store, dispatcher *hooks.Dispatcher) (eng *policy.Engine, runEvents bool, err error) {
	paths := config.FindLangGraphJSON(configPath)
	if len(paths) == 0 {
		return nil, false, nil
	}
	cfg, err := config.LoadLangGraphJSON(paths[0])
	if err != nil {
		return nil, false, fmt.Errorf("load policy configuration: %w", err)
	}
	if cfg.Policy == nil {
		return nil, false, nil
	}
	p := cfg.Policy
	if p.ActionEvidence {
		if !p.AuditRequired {
			return nil, false, fmt.Errorf("policy.action_evidence requires policy.audit_required")
		}
		if _, ok := store.(state.ProtectedActionStore); !ok {
			return nil, false, fmt.Errorf("policy.action_evidence requires durable SQL connector action storage")
		}
	}

	snapshot, err := loadInitialPolicyOverlaySnapshot(store)
	if err != nil {
		return nil, false, err
	}
	var overlays []policy.Grant
	for _, grant := range snapshot.Grants {
		if grant == nil {
			continue
		}
		row := policy.Grant{ID: grant.ID, TenantID: grant.TenantID, AgentID: grant.AgentID, Connector: grant.Connector}
		if grant.Tools != nil {
			row.Tools = &policy.ToolFilter{Allow: append([]string(nil), grant.Tools.Allow...), Deny: append([]string(nil), grant.Tools.Deny...)}
		}
		overlays = append(overlays, row)
	}
	var mhitlOverlays []policy.MandatoryHITLRule
	for _, rule := range snapshot.MandatoryHITLRules {
		if rule == nil {
			continue
		}
		mhitlOverlays = append(mhitlOverlays, policy.MandatoryHITLRule{
			ID: rule.ID, TenantID: rule.TenantID, AgentID: rule.AgentID, Connector: rule.Connector,
			Tools: append([]string(nil), rule.Tools...),
		})
	}

	hasWebhook := p.Webhook != nil && p.Webhook.URL != ""
	// Any non-nil "policy" section enables the engine — including
	// "policy": {} for Admin-API-only grants (fail-closed until overlays).

	var auditor policy.Auditor
	auditOn := true
	if p.Audit != nil {
		auditOn = *p.Audit
	}
	if auditOn {
		if aw, ok := store.(policy.AuditStore); ok {
			auditor = policy.NewStoreAuditor(aw)
		} else {
			if p.AuditRequired {
				return nil, false, fmt.Errorf("policy.audit_required requires a state backend with durable audit storage (Postgres, MySQL or SQLite)")
			}
			slog.Warn("policy: audit writes enabled but state backend has no durable audit store; decisions will not be persisted (Mongo; use Postgres/MySQL/SQLite for the trail)")
		}
	}

	pcfg := policy.Config{
		DefaultEffect:         p.DefaultEffect,
		FailClosed:            p.FailClosed,
		Auditor:               auditor,
		AuditRequired:         p.AuditRequired,
		ActionEvidence:        p.ActionEvidence,
		Overlays:              overlays,
		MandatoryHITLOverlays: mhitlOverlays,
		ForceEnable:           true,
	}
	if p.Approvals != nil {
		count := p.Approvals.RequiredApprovals
		if count == 0 {
			count = 1
		}
		if count < 1 || count > 5 {
			return nil, false, fmt.Errorf("policy.approvals.required_approvals must be between 1 and 5")
		}
		pcfg.ApprovalRequirements = policy.ApprovalRequirements{RequiredApprovals: count, ExcludeRequester: p.Approvals.ExcludeRequester}
	}
	if p.CacheTTLMS > 0 {
		pcfg.CacheTTL = time.Duration(p.CacheTTLMS) * time.Millisecond
	}
	for _, g := range p.Grants {
		grant := policy.Grant{
			ID:        g.ID,
			TenantID:  g.TenantID,
			AgentID:   g.AgentID,
			Connector: g.Connector,
		}
		if g.Tools != nil {
			grant.Tools = &policy.ToolFilter{Allow: g.Tools.Allow, Deny: g.Tools.Deny}
		}
		pcfg.Grants = append(pcfg.Grants, grant)
	}
	for _, r := range p.MandatoryHITL {
		pcfg.MandatoryHITL = append(pcfg.MandatoryHITL, policy.MandatoryHITLRule{
			ID:        r.ID,
			TenantID:  r.TenantID,
			AgentID:   r.AgentID,
			Connector: r.Connector,
			Tools:     append([]string(nil), r.Tools...),
		})
	}
	for _, r := range p.Predicates {
		pr := policy.Predicate{
			ID:         r.ID,
			TenantID:   r.TenantID,
			AgentID:    r.AgentID,
			Connector:  r.Connector,
			Tool:       r.Tool,
			Effect:     r.Effect,
			Reason:     r.Reason,
			ReasonCode: r.ReasonCode,
		}
		if r.When != nil {
			pr.Path = r.When.Path
			pr.Op = r.When.Op
			pr.Value = r.When.Value
		}
		pcfg.Predicates = append(pcfg.Predicates, pr)
	}
	if hasWebhook {
		wc := &policy.WebhookConfig{
			URL:      p.Webhook.URL,
			Revision: p.Webhook.Revision,
			Secret:   p.Webhook.Secret,
		}
		if p.Webhook.TimeoutMS > 0 {
			wc.Timeout = time.Duration(p.Webhook.TimeoutMS) * time.Millisecond
		}
		pcfg.Webhook = wc
	}

	eng = policy.New(pcfg)
	if eng == nil {
		return nil, false, nil
	}

	runEvents = true
	if p.RunEvents != nil {
		runEvents = *p.RunEvents
	}

	siemOn := false
	if p.SIEM != nil && p.SIEM.URL != "" && dispatcher != nil {
		sink := hooks.NewWebhookSink(hooks.WebhookConfig{
			URL:    p.SIEM.URL,
			Secret: p.SIEM.Secret,
		}, store)
		dispatcher.Register(sink, hooks.PolicyDecision)
		eng.SetExporter(&siemExporter{d: dispatcher})
		siemOn = true
		slog.Info("policy: SIEM webhook registered", "url", p.SIEM.URL)
	}

	slog.Info("policy: enabled",
		"grants", len(pcfg.Grants),
		"overlays", len(overlays),
		"mandatory_hitl", len(pcfg.MandatoryHITL),
		"mandatory_hitl_overlays", len(mhitlOverlays),
		"predicates", len(pcfg.Predicates),
		"webhook", pcfg.Webhook != nil,
		"default_effect", pcfg.DefaultEffect,
		"audit", auditor != nil,
		"audit_required", p.AuditRequired,
		"action_evidence", p.ActionEvidence,
		"siem", siemOn,
		"run_events", runEvents,
	)
	return eng, runEvents, nil
}

// A backend that advertises durable overlay rows must provide a coherent paired
// snapshot. Falling back to separate legacy reads could publish an unsafe mix.
func loadInitialPolicyOverlaySnapshot(store state.Store) (*models.PolicyOverlaySnapshot, error) {
	if loader, ok := store.(state.PolicyOverlayStore); ok {
		snapshot, err := loader.LoadPolicyOverlaySnapshot(tenant.SystemContext(context.Background()))
		if err != nil {
			return nil, fmt.Errorf("load policy overlay snapshot: %w", err)
		}
		if snapshot == nil {
			return nil, fmt.Errorf("policy overlay store returned a nil snapshot")
		}
		return snapshot, nil
	}
	_, hasGrants := store.(policyGrantLister)
	_, hasMandatory := store.(mandatoryHITLLister)
	if hasGrants || hasMandatory {
		return nil, fmt.Errorf("durable policy overlays require coherent policy snapshot support")
	}
	return &models.PolicyOverlaySnapshot{}, nil
}

// siemExporter fans Decide results onto the shared hooks.Dispatcher
// without blocking the connector/MCP path.
type siemExporter struct {
	d *hooks.Dispatcher
}

func (s *siemExporter) ExportPolicyDecision(_ context.Context, in policy.PolicyInput, dec policy.PolicyDecision) {
	if s == nil || s.d == nil {
		return
	}
	data := map[string]interface{}{
		"stage":       in.Stage,
		"effect":      dec.Effect,
		"reason":      dec.Reason,
		"reason_code": dec.ReasonCode,
		"rule_id":     dec.RuleID,
		"latency_ms":  dec.LatencyMs,
		"connector":   in.Connector,
		"tool":        in.Tool,
		"generation":  in.Generation,
		"principal":   in.Principal,
	}
	if in.ArgsDigest != "" {
		data["args_digest"] = in.ArgsDigest
	}
	if in.ConnectorActionID != "" {
		data["connector_action_id"] = in.ConnectorActionID
	}
	if dec.AuditFailed {
		data["audit_failed"] = true
	}
	s.d.Dispatch(hooks.Event{
		Type:      hooks.PolicyDecision,
		RunID:     in.RunID,
		AgentID:   in.AgentID,
		TenantID:  in.TenantID,
		Data:      data,
		Timestamp: time.Now().UTC(),
	})
}
