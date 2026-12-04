package models

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func policyContentFixture() PolicyOverlayContent {
	return PolicyOverlayContent{
		Grants:        []PolicyGrantContent{{ID: "grant", TenantID: "Tenant", AgentID: " agent ", Connector: "files", Tools: &PolicyToolFilter{Allow: []string{"Read"}, Deny: []string{"Delete"}}}},
		MandatoryHITL: []PolicyHITLContent{{ID: "review", TenantID: "Tenant", Connector: "files", Tools: []string{"Write"}}},
	}
}

func TestPolicyContentCanonicalCopyKeepsExactIdentityAndTimestampFreeDigest(t *testing.T) {
	input := policyContentFixture()
	copy := CanonicalPolicyOverlayContent(input)
	copy.Grants[0].Tools.Allow[0] = "changed"
	copy.MandatoryHITL[0].Tools[0] = "changed"
	if input.Grants[0].Tools.Allow[0] != "Read" || input.MandatoryHITL[0].Tools[0] != "Write" {
		t.Fatal("canonical content aliases caller-owned tool arrays")
	}
	digest, err := PolicyOverlayContentDigest(input)
	if err != nil || !ValidPolicyContentDigest(digest) {
		t.Fatalf("invalid content digest: %q %v", digest, err)
	}
	for _, change := range []func(*PolicyOverlayContent){
		func(c *PolicyOverlayContent) { c.Grants[0].AgentID = "agent" },
		func(c *PolicyOverlayContent) { c.Grants[0].TenantID = "tenant" },
		func(c *PolicyOverlayContent) { c.Grants[0].Tools.Allow[0] = "read" },
	} {
		changed := CanonicalPolicyOverlayContent(input)
		change(&changed)
		got, err := PolicyOverlayContentDigest(changed)
		if err != nil || got == digest {
			t.Fatal("exact identity bytes were normalized out of content digest")
		}
	}
	stamp := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	snapshot := &PolicyOverlaySnapshot{Grants: []*PolicyGrant{{ID: "grant", TenantID: "Tenant", AgentID: " agent ", Connector: "files", Tools: input.Grants[0].Tools, CreatedAt: stamp, UpdatedAt: stamp}}, MandatoryHITLRules: []*MandatoryHITLRule{{ID: "review", TenantID: "Tenant", Connector: "files", Tools: []string{"Write"}, CreatedAt: stamp, UpdatedAt: stamp}}}
	before, err := PolicyOverlayArchiveFromSnapshot(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Grants[0].UpdatedAt = stamp.Add(time.Second)
	snapshot.MandatoryHITLRules[0].UpdatedAt = stamp.Add(time.Second)
	snapshot.Head = &PolicyPublicationHead{PublicationID: "metadata-only"}
	after, err := PolicyOverlayArchiveFromSnapshot(snapshot)
	if err != nil || before.ContentDigest != after.ContentDigest || before.RowsFingerprint == after.RowsFingerprint {
		t.Fatalf("timestamp-free content and timestamp-bound row identity were conflated: %v", err)
	}
}

func TestPolicyContentCanonicalOrderingAndEmptyFilters(t *testing.T) {
	a := PolicyOverlayContent{Grants: []PolicyGrantContent{{ID: "b", TenantID: "z", Tools: &PolicyToolFilter{}}, {ID: "a", TenantID: "A"}}, MandatoryHITL: []PolicyHITLContent{}}
	b := PolicyOverlayContent{Grants: []PolicyGrantContent{{ID: "a", TenantID: "A"}, {ID: "b", TenantID: "z"}}, MandatoryHITL: []PolicyHITLContent{}}
	ad, _ := PolicyOverlayContentDigest(a)
	bd, _ := PolicyOverlayContentDigest(b)
	if ad != bd || !reflect.DeepEqual(CanonicalPolicyOverlayContent(a), CanonicalPolicyOverlayContent(b)) {
		t.Fatal("equivalent row order and empty filter forms changed canonical content")
	}
	if empty := CanonicalPolicyOverlayContent(PolicyOverlayContent{}); empty.Grants == nil || empty.MandatoryHITL == nil {
		t.Fatal("canonical required arrays became null")
	}
}

func TestPolicyContentCommitValidationIsBoundedAndPreservesScopeSemantics(t *testing.T) {
	if err := ValidatePolicyOverlayContent(policyContentFixture()); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*PolicyOverlayContent){
		"missing grants": func(c *PolicyOverlayContent) { c.Grants = nil },
		"missing hitl":   func(c *PolicyOverlayContent) { c.MandatoryHITL = nil },
		"blank id":       func(c *PolicyOverlayContent) { c.Grants[0].ID = "" },
		"padded id":      func(c *PolicyOverlayContent) { c.Grants[0].ID = " grant " },
		"long scope":     func(c *PolicyOverlayContent) { c.Grants[0].TenantID = strings.Repeat("t", 257) },
		"control":        func(c *PolicyOverlayContent) { c.Grants[0].AgentID = "agent\x00" },
		"duplicate tool": func(c *PolicyOverlayContent) { c.Grants[0].Tools.Allow = []string{"Read", "Read"} },
		"tool count":     func(c *PolicyOverlayContent) { c.Grants[0].Tools.Allow = make([]string, 129) },
		"duplicate grant id": func(c *PolicyOverlayContent) {
			row := c.Grants[0]
			row.AgentID = "other"
			c.Grants = append(c.Grants, row)
		},
		"duplicate grant scope": func(c *PolicyOverlayContent) { row := c.Grants[0]; row.ID = "other"; c.Grants = append(c.Grants, row) },
		"trimmed hitl scope": func(c *PolicyOverlayContent) {
			row := c.MandatoryHITL[0]
			row.ID = "other"
			row.TenantID = " Tenant "
			c.MandatoryHITL = append(c.MandatoryHITL, row)
		},
		"row count": func(c *PolicyOverlayContent) { c.Grants = make([]PolicyGrantContent, MaxPolicyCommitRows+1) },
	} {
		t.Run(name, func(t *testing.T) {
			content := policyContentFixture()
			change(&content)
			if ValidatePolicyOverlayContent(content) == nil {
				t.Fatal("invalid full-set candidate accepted")
			}
		})
	}
	content := policyContentFixture()
	other := content.Grants[0]
	other.ID, other.AgentID = "different-exact-scope", "agent"
	content.Grants = append(content.Grants, other)
	if err := ValidatePolicyOverlayContent(content); err != nil {
		t.Fatal("exact grant scope bytes were collapsed", err)
	}
}

func TestPolicyArchiveOversizeLegacyContentIsMetadataOnlyWithoutTruncation(t *testing.T) {
	tool := strings.Repeat("x", MaxPolicyArchiveBytes+1)
	rows := &PolicyOverlaySnapshot{Grants: []*PolicyGrant{{TenantID: "legacy", Tools: &PolicyToolFilter{Allow: []string{tool}}}}}
	archive, err := PolicyOverlayArchiveFromSnapshot(rows)
	if err != nil || !archive.MetadataOnly || archive.Content != nil || archive.ByteLength <= MaxPolicyArchiveBytes || archive.GrantCount != 1 || !ValidPolicyContentDigest(archive.ContentDigest) || !ValidPolicyRowsFingerprint(archive.RowsFingerprint) {
		t.Fatalf("oversize archive was not explicitly omitted: %+v %v", archive, err)
	}
	if rows.Grants[0].Tools.Allow[0] != tool {
		t.Fatal("archival limits truncated active legacy content")
	}
}

func TestPolicyContentSQLIdentityPortableByteBounds(t *testing.T) {
	for name, set := range map[string]func(*PolicyOverlayContent, string){
		"grant id":        func(c *PolicyOverlayContent, v string) { c.Grants[0].ID = v },
		"grant tenant":    func(c *PolicyOverlayContent, v string) { c.Grants[0].TenantID = v },
		"grant agent":     func(c *PolicyOverlayContent, v string) { c.Grants[0].AgentID = v },
		"grant connector": func(c *PolicyOverlayContent, v string) { c.Grants[0].Connector = v },
		"hitl id":         func(c *PolicyOverlayContent, v string) { c.MandatoryHITL[0].ID = v },
		"hitl tenant":     func(c *PolicyOverlayContent, v string) { c.MandatoryHITL[0].TenantID = v },
		"hitl agent":      func(c *PolicyOverlayContent, v string) { c.MandatoryHITL[0].AgentID = v },
		"hitl connector":  func(c *PolicyOverlayContent, v string) { c.MandatoryHITL[0].Connector = v },
	} {
		t.Run(name, func(t *testing.T) {
			content := policyContentFixture()
			set(&content, strings.Repeat("x", 255))
			if err := ValidatePolicyOverlayContent(content); err != nil {
				t.Fatal("portable 255-byte identity rejected", err)
			}
			set(&content, strings.Repeat("x", 256))
			if ValidatePolicyOverlayContent(content) == nil {
				t.Fatal("256-byte SQL identity accepted")
			}
			set(&content, strings.Repeat("é", 128))
			if ValidatePolicyOverlayContent(content) == nil {
				t.Fatal("SQL identity bound counted runes instead of bytes")
			}
		})
	}
	content := policyContentFixture()
	content.Grants[0].Tools.Allow = []string{strings.Repeat("x", 256)}
	if err := ValidatePolicyOverlayContent(content); err != nil {
		t.Fatal("SQL identity limit incorrectly narrowed JSON tool-name limit", err)
	}
}
