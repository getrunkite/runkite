// Public synthetic test vector from admin-ui/tests/generateApprovalEvidence.mjs.
export const approvalExample = {
  "trust": {
    "reviewer": "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEop6RE6Ch2uu-K5BEcvM-Clch4PsrQaxaF6nRA5XbXc4MDF5fRtWSqBCghmLxRphXsZt-fvJm2g2ii2-rr66bDQ",
    "witness": "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEyhpw8QSiFmFJcYFk-y8f7vcAcanxJIpFHOzg04uTwyrv4_1eJ0niWh_YroZtCKN5KzW_VLHWijN9BzK7sPVcQw",
    "latest": "5fc3aa8c7683529de0d26521a2914a5de8123b210a5e34099203f8547df1836f"
  },
  "evidence": {
    "vote": {
      "purpose": "runkite.playground.vote.v1",
      "tenant": "demo",
      "pending_id": "pending-v2-af2bdbe1aa9b6ec1e2ade1d694f41fc71a831d0268e9891562113d8a62add1bf",
      "agent": "editor",
      "run_id": "draft",
      "run_incarnation_id": "draft-1",
      "generation": "9007199254740993",
      "connector": "documents",
      "tool": "publish",
      "args_digest": "625800ac397a76227b21f1572e26856a7db2125682abad24ada2f864dbacd6a3",
      "target_revision": "target-v1-006f54fbce1f332a8e99c40e0c4960dde373013dff4be9812203c174af6c184e",
      "policy_revision": "policy-v1-ad3ad0f382109bdc11d2b284a48be315f4bca0db73d0ddd9fc5f39c511f515e4",
      "tool_revision": "",
      "requester": "sample-author",
      "reviewer": "sample-reviewer",
      "required_approvals": 2,
      "exclude_requester": true,
      "decision": "approve",
      "credential_id": "IzV0tsg1ipBQir2oXVCZVP3ljiyYFQdbw-soAw9TkPY",
      "nonce": "X-eZWOsoKWqa2NoiAN4W2zOT7PRgYBV2spoMsPE48Ok",
      "expires_at": "2026-12-18T00:02:00Z"
    },
    "assertion": {
      "auth": "SZYN5YgOjGh0NBcPZHZgW4_krrmihjLHmVzzuoMdl2MFAAAAAg",
      "client": "eyJ0eXBlIjoid2ViYXV0aG4uZ2V0IiwiY2hhbGxlbmdlIjoiRjRLdzYzbkQ4dlVZWkJ4bUsxRE1BeklDU05wQzJwNXcwUnpETmNrVmNDayIsIm9yaWdpbiI6Imh0dHA6Ly9sb2NhbGhvc3Q6ODEyNyIsImNyb3NzT3JpZ2luIjpmYWxzZX0",
      "signature": "HdCfb2HFXx0WiPHxH2cf0GG7eNeApzmAqZyJg3d4ppgEJMM6h6IUK-_UaDF8aNl-5QmLUT8LiNEqC6OXyVoPdQ"
    },
    "collection_complete": false,
    "history_complete": false
  },
  "first": {
    "checkpoint": {
      "purpose": "runkite.playground.checkpoint.v1",
      "tenant": "demo",
      "pending_id": "pending-v2-af2bdbe1aa9b6ec1e2ade1d694f41fc71a831d0268e9891562113d8a62add1bf",
      "sequence": 1,
      "previous": "",
      "evidence_sha256": "db6d3b49e5ad5d768af9e5732a9aaf81f88670b1a9c912b07fd9e770d810d140"
    },
    "signature": "IioSYazGRIf3tliYryHg98O4zF7br7f8rKXXHeDGVkZMm44jpj2u40xeGJyuNBTOggVOSoeDpHC9FHntXau4CA"
  },
  "latest": {
    "checkpoint": {
      "purpose": "runkite.playground.checkpoint.v1",
      "tenant": "demo",
      "pending_id": "pending-v2-af2bdbe1aa9b6ec1e2ade1d694f41fc71a831d0268e9891562113d8a62add1bf",
      "sequence": 2,
      "previous": "23bf7e1ea02bc25dcaf5a417d7c0577d573213f3a92e4cdac505564fd0d8181c",
      "evidence_sha256": "db6d3b49e5ad5d768af9e5732a9aaf81f88670b1a9c912b07fd9e770d810d140"
    },
    "signature": "ZP1Mpfo4I_JDo73y0P8KACbx2pENftunL2gpobsZi27Jj-4I-mBi1NMI9umc8by0-5-ApFRuLRCBbeRGfpYjEw"
  }
};
