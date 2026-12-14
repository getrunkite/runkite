FROM hashicorp/vault:2.2.2@sha256:dfa48c2fa2b0099ccb47681ec5c4804bf5aec9d6879ecfee07ad4b92a5427ad6 AS vault
FROM golang:1.26.12@sha256:5f240956f965ebed294243ca174e775f8357e25d3a7bce8923d69c0909b08f7f

# Qualification only. The test starts a normal TLS Vault child process, then
# initializes/unseals it through an owned bootstrap client. No dev root token,
# production credential, Docker socket or host Vault configuration is included.
COPY --from=vault /bin/vault /usr/local/bin/vault
WORKDIR /src
