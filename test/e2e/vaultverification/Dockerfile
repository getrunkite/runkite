FROM hashicorp/vault:2.2.2@sha256:dfa48c2fa2b0099ccb47681ec5c4804bf5aec9d6879ecfee07ad4b92a5427ad6 AS vault
FROM golang:1.26.11@sha256:957952ae74dc010608717144399a59a2c6e82ea03d63be1c7ff6577c5a135f93

# Qualification only. The test starts a normal TLS Vault child process, then
# initializes/unseals it through an owned bootstrap client. No dev root token,
# production credential, Docker socket or host Vault configuration is included.
COPY --from=vault /bin/vault /usr/local/bin/vault
WORKDIR /src
