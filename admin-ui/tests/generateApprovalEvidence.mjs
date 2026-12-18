// Optional fixture generator. Run only in a disposable Chromium with Playwright.
// No real device, login, Runkite server or external witness is contacted.
import { createHash, createPublicKey, generateKeyPairSync, randomBytes, sign, verify } from "node:crypto";
import { createRequire } from "node:module";
import assert from "node:assert/strict";

const { chromium } = createRequire(import.meta.url)(process.argv[2] || "playwright-core");
const encode = value => Buffer.from(value).toString("base64url");
const bytes = object => Buffer.from(JSON.stringify(object));
const digest = input => createHash("sha256").update(input).digest();
const hex = input => digest(input).toString("hex");
const browser = await chromium.launch({ headless: true });
const origin = "http://localhost:8127";
const rpId = "localhost";
const page = await browser.newPage();

try {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("WebAuthn.enable");
  await cdp.send("WebAuthn.addVirtualAuthenticator", {
    options: { protocol: "ctap2", transport: "usb", hasUserVerification: true,
      isUserVerified: true, automaticPresenceSimulation: true },
  });
  await page.route("**/*", r => r.request().url() === origin + "/"
    ? r.fulfill({ contentType: "text/html", body: "<title>Disposable fixture</title>" })
    : r.abort());
  await page.goto(origin);
  const registration = await page.evaluate(async ({ rpId, challenge }) => {
    const credential = await navigator.credentials.create({ publicKey: {
      rp: { name: "Runkite example", id: rpId },
      user: { name: "sample-reviewer", displayName: "Sample reviewer", id: new Uint8Array([1]) },
      challenge: new Uint8Array(challenge), pubKeyCredParams: [{ type: "public-key", alg: -7 }],
      authenticatorSelection: { userVerification: "required" }, timeout: 15000,
    } });
    return { id: credential.id, key: Array.from(new Uint8Array(credential.response.getPublicKey())) };
  }, { rpId, challenge: [...randomBytes(32)] });

  const vote = {
    purpose: "runkite.playground.vote.v1", tenant: "demo", pending_id: "pending-v2-" + hex("sample"),
    agent: "editor", run_id: "draft", run_incarnation_id: "draft-1", generation: "9007199254740993",
    connector: "documents", tool: "publish", args_digest: hex("sample arguments"),
    target_revision: "target-v1-" + hex("sample destination"),
    policy_revision: "policy-v1-" + hex("sample policy"), tool_revision: "",
    requester: "sample-author", reviewer: "sample-reviewer", required_approvals: 2,
    exclude_requester: true, decision: "approve", credential_id: registration.id,
    nonce: encode(randomBytes(32)), expires_at: "2026-12-18T00:02:00Z",
  };
  const assertion = await page.evaluate(async ({ rpId, challenge, id }) => {
    const result = await navigator.credentials.get({ publicKey: {
      rpId, challenge: new Uint8Array(challenge), userVerification: "required", timeout: 15000,
      allowCredentials: [{ type: "public-key", id: new Uint8Array(id) }],
    } });
    const { authenticatorData, clientDataJSON, signature } = result.response;
    return { id: result.id, auth: [...new Uint8Array(authenticatorData)],
      client: [...new Uint8Array(clientDataJSON)], der: [...new Uint8Array(signature)] };
  }, { rpId, challenge: [...digest(bytes(vote))], id: [...Buffer.from(registration.id, "base64url")] });
  assert.equal(assertion.id, registration.id);
  const signer = createPublicKey({ key: Buffer.from(registration.key), type: "spki", format: "der" });
  const signed = Buffer.concat([Buffer.from(assertion.auth), digest(Buffer.from(assertion.client))]);
  const der = Buffer.from(assertion.der);
  assert.ok(verify("sha256", signed, signer, der));
  // Convert this verified P-256 fixture to the fixed-width Web Crypto representation.
  const startS = 4 + der[3];
  const scalar = b => Buffer.from(b.toString("hex").padStart(64, "0").slice(-64), "hex");
  const signature = Buffer.concat([scalar(der.subarray(4, startS)), scalar(der.subarray(startS + 2))]);
  assert.ok(verify("sha256", signed, { key: signer, dsaEncoding: "ieee-p1363" }, signature));

  const evidence = {
    vote, assertion: { auth: encode(assertion.auth), client: encode(assertion.client), signature: encode(signature) },
    collection_complete: false, history_complete: false,
  };
  const witness = generateKeyPairSync("ec", { namedCurve: "prime256v1" });
  function receipt(sequence, previous) {
    const checkpoint = {
      purpose: "runkite.playground.checkpoint.v1", tenant: vote.tenant, pending_id: vote.pending_id,
      sequence, previous, evidence_sha256: hex(bytes(evidence)),
    };
    const proof = sign("sha256", bytes(checkpoint), { key: witness.privateKey, dsaEncoding: "ieee-p1363" });
    return { checkpoint, signature: encode(proof) };
  }
  const first = receipt(1, "");
  const latest = receipt(2, hex(bytes(first)));
  const trust = {
    reviewer: encode(registration.key), witness: encode(witness.publicKey.export({ type: "spki", format: "der" })),
    latest: hex(bytes(latest)),
  };
  console.log("// Public synthetic test vector from admin-ui/tests/generateApprovalEvidence.mjs.");
  console.log("export const approvalExample = " + JSON.stringify({ trust, evidence, first, latest }, null, 2) + ";");
} finally {
  await browser.close();
}
