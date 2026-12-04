package policy

// decisionSnapshot contains immutable authority for one complete evaluation.
// Holding the engine lock across a webhook would block policy revocation;
// separately reading each layer permits mixed authority across an ABA change.
type decisionSnapshot struct {
	static               *Static
	webhook              *Webhook
	defaultEffect        string
	failClosed           bool
	predicates           []Predicate
	mandatoryHITL        []MandatoryHITLRule
	approvalRequirements ApprovalRequirements
	revision             string
}

func (e *Engine) snapshotForDecision() decisionSnapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return decisionSnapshot{
		static:               e.static,
		webhook:              e.webhook,
		defaultEffect:        e.defaultEffect,
		failClosed:           e.failClosed,
		predicates:           e.predicates,
		mandatoryHITL:        e.mandatoryHITL,
		approvalRequirements: e.approvalRequirements,
		revision:             e.revisionLocked(),
	}
}

func clonePolicyStrings(values []string) []string {
	if values == nil {
		return nil
	}
	out := make([]string, len(values))
	copy(out, values)
	return out
}

func cloneGrants(grants []Grant) []Grant {
	if grants == nil {
		return nil
	}
	out := make([]Grant, len(grants))
	copy(out, grants)
	for i := range out {
		if grants[i].Tools != nil {
			out[i].Tools = &ToolFilter{
				Allow: clonePolicyStrings(grants[i].Tools.Allow),
				Deny:  clonePolicyStrings(grants[i].Tools.Deny),
			}
		}
	}
	return out
}

func cloneMandatoryHITLRules(rules []MandatoryHITLRule) []MandatoryHITLRule {
	if rules == nil {
		return nil
	}
	out := make([]MandatoryHITLRule, len(rules))
	copy(out, rules)
	for i := range out {
		out[i].Tools = clonePolicyStrings(rules[i].Tools)
	}
	return out
}
