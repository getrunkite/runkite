# Why the control plane uses a distroless runtime

December 19, 2026 | Decision for the v0.12.0 candidate

## What failed

The [December 18 arm64 build](release-candidate-v0120.md#linux-arm64-image-recheck)
ran the echo example, but its Alpine runtime installed a BusyBox revision
below the scanner's fixed versions. The package index differed by
architecture. Retrying the same upgrade gave the same result. An amd64
pass could not clear the arm64 findings.

## What we changed

The plane is a static Go binary with a pure Go SQLite driver. Its runtime
needs the registration examples, CA roots, time zone data, notices and
writable state. Shell utilities served only the container probe and build
cleanup. We moved example lockfile removal into the builder. The release
image now starts the binary directly as UID and GID 65532 on
[distroless static Debian 13](https://github.com/GoogleContainerTools/distroless).
The Dockerfile pins the multi-platform index. Refresh that digest deliberately
and repeat both scans on every refresh. The Go build stage still uses Alpine.
The Python and TypeScript runners keep their language runtimes.

A bare scratch image would require maintaining the CA and time zone files
ourselves. Keeping BusyBox for diagnostics would reintroduce the same
dependency. Operators can use host-side logs, HTTP probes and the CLI.
A smaller runtime still needs vulnerability scanning.

## What readiness proves

Use the [Compose exec probe](../deployment.md#moving-a-custom-compose-service-to-the-v0120-control-plane).
The command calls the existing HTTP readiness handler on IPv4 loopback.
It accepts only 200, ignores proxy settings, refuses redirects and omits
response bodies. Its two-second deadline fits the three-second Compose
timeout. An explicit port wins over `HTTP_PORT` and then the default 2026.
The TypeScript profile uses 2027. Helm calls HTTP directly.

A successful probe says nothing about whether a separate runner loaded
the graph. Test an echo and a held action under the original tenant too.
If rolling back, restore the old image, entrypoint and probe together.
Keep generated starters paired with the public image they actually use.

## How to repeat the image checks

Use a Docker builder with both target platforms and native or emulated
execution. Run from the checked-out release commit. Keep the results for
each image ID separately and record the scanner database time.

```sh
set -eu
for arch in arm64 amd64; do
  image="runkite-plane:local-$arch"
  docker buildx build --platform "linux/$arch" --no-cache --pull --load \
    --build-arg VERSION="$(cat VERSION)" --build-arg GIT_COMMIT="$(git rev-parse HEAD)" \
    -t "$image" .
  python3 scripts/qualify-plane-image.py --image "$image"
  trivy image --image-src docker --platform "linux/$arch" --scanners vuln \
    --severity HIGH,CRITICAL --ignore-unfixed --exit-code 1 "$image"
done
```

The image test checks the running binary, default identity and command,
ELF architecture, example, notices, CA bundle and time zone data. It checks
readiness on both ports and failure on a closed port. One run uses ordinary
container storage and one uses a read-only root with a writable temporary
mount. Neither publishes ports. Confirm that the scanner identified Debian
and the Go binary. Reject a missing inventory, an unsupported OS or a
failed scan. CI covers the host architecture. Repeat both architectures
and both runners for [release qualification](release-candidate-v0120.md#gates-to-repeat-on-the-final-commit).
Published images need separate checks against their registry digests.
