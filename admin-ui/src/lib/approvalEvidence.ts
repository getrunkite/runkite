import { approvalExample } from "../test-fixtures/approvalEvidence.ts";

// Only for replaying the bundled public fixture. No credential enrollment,
// live assertion inputs, policy decisions or export validation belong here.
const { trust, evidence: original, first, latest } = approvalExample;
type Evidence = typeof original;
type Receipt = typeof latest;
const text = new TextEncoder();
const bytes = (value: object) => text.encode(JSON.stringify(value));
const decode = (s: string) => Uint8Array.from(atob(s.replaceAll("-", "+").replaceAll("_", "/")), c => c.charCodeAt(0));
const sha = async (b: Uint8Array<ArrayBuffer>) => new Uint8Array(await crypto.subtle.digest("SHA-256", b));
const hex = (b: Uint8Array) => Array.from(b, n => n.toString(16).padStart(2, "0")).join("");

async function verify(key: string, signature: string, data: Uint8Array<ArrayBuffer>) {
  const publicKey = await crypto.subtle.importKey("spki", decode(key),
    { name: "ECDSA", namedCurve: "P-256" }, false, ["verify"]);
  return crypto.subtle.verify({ name: "ECDSA", hash: "SHA-256" }, publicKey, decode(signature), data);
}

async function voteMatches({ vote, assertion }: Evidence) {
  const auth = decode(assertion.auth);
  const client = decode(assertion.client);
  const fields = JSON.parse(new TextDecoder().decode(client));
  // This virtual authenticator produced 37 bytes with only UP and UV set.
  if (auth.length !== 37 || auth[32] !== 5 || fields.type !== "webauthn.get"
    || fields.origin !== "http://localhost:8127" || fields.crossOrigin !== false
    || vote.credential_id !== original.vote.credential_id
    || hex(auth.slice(0, 32)) !== hex(await sha(text.encode("localhost")))
    || hex(decode(fields.challenge)) !== hex(await sha(bytes(vote)))) return false;

  const signed = new Uint8Array([...auth, ...await sha(client)]);
  return verify(trust.reviewer, assertion.signature, signed);
}

async function compareReceipt(evidence: Evidence, digest: string, receipt: Receipt | null) {
  if (!receipt) return "Missing";
  const { checkpoint, signature } = receipt;
  if (!await verify(trust.witness, signature, bytes(checkpoint))) return "Invalid signature";
  if (checkpoint.tenant !== evidence.vote.tenant || checkpoint.pending_id !== evidence.vote.pending_id
    || checkpoint.evidence_sha256 !== digest) return "Evidence differs";
  if (hex(await sha(bytes(receipt))) !== trust.latest) return "Not latest";
  if (checkpoint.sequence !== first.checkpoint.sequence + 1 || checkpoint.previous !== hex(await sha(bytes(first)))
    || !await verify(trust.witness, first.signature, bytes(first.checkpoint))) return "Broken link";
  return "Matches";
}

// The fixed clock describes a historical exercise. Real freshness, authenticated
// reviewer rights and atomic challenge consumption require server state.
const session = { now: "2026-12-18T00:01:00Z", revoked: false, used: false };
export async function inspectExample(evidence: Evidence, receipt: Receipt | null, state = session) {
  const digest = hex(await sha(bytes(evidence)));
  const bound = await voteMatches(evidence);
  const checkpoint = await compareReceipt(evidence, digest, receipt);
  const current = !bound ? "Not evaluated" : state.revoked ? "Key revoked" : state.used ? "Already used"
    : !(Date.parse(state.now) < Date.parse(evidence.vote.expires_at)) ? "Expired" : "Fresh in example";
  return { digest, bound, checkpoint, current };
}

export const examples = [
  { id: "original", label: "Original", explanation: "The recorded challenge matches a vote to approve. A second reviewer would still be required. The checkpoint covers a partial collection." },
  { id: "decision", label: "Changed vote", explanation: "The decision changed from approve to deny. The recorded challenge still binds the original choice." },
  { id: "coverage", label: "Changed evidence", explanation: "Only the later collection flag changed. The vote still matches, but the checkpoint detects the edit." },
  { id: "revoked", label: "Revoked key", explanation: "Revoking the key blocks new use. A historical signature can still match the original bytes." },
  { id: "replay", label: "Reused challenge", explanation: "The example marks this challenge as spent. A copy of the signed vote cannot count as another reviewer." },
  { id: "expired", label: "Expired challenge", explanation: "The example clock reached the deadline. The old signature still matches, but the window for accepting this vote has closed." },
  { id: "older", label: "Older checkpoint", explanation: "Both receipts cover identical bytes. The first has a valid signature. The saved reference identifies the second receipt as the latest." },
  { id: "missing", label: "Missing checkpoint", explanation: "There is no receipt to compare. A checksum calculated here cannot establish what the witness recorded." },
] as const;

export async function runExample(id: typeof examples[number]["id"]) {
  const evidence = structuredClone(original);
  const state = { ...session };
  let receipt: Receipt | null = latest;
  switch (id) {
    case "original": break;
    case "decision": evidence.vote.decision = "deny"; break;
    case "coverage": evidence.collection_complete = true; break;
    case "revoked": state.revoked = true; break;
    case "replay": state.used = true; break;
    case "expired": state.now = evidence.vote.expires_at; break;
    case "older": receipt = first; break;
    case "missing": receipt = null; break;
    default: throw new Error("Unknown example");
  }
  return { ...await inspectExample(evidence, receipt, state), vote: evidence.vote,
    complete: evidence.collection_complete, sequence: receipt?.checkpoint.sequence,
    recorded: receipt?.checkpoint.evidence_sha256 };
}
