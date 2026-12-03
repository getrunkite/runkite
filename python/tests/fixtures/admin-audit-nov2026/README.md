# Historical Admin audit inputs

These files preserve the exact Admin manifest and lockfile bytes bound to the
November 18, 2026 audit exception. They are test data, not the current Admin
dependency declaration. Their `.json.fixture` filenames are not npm project
inputs. Do not install their dependencies or use them to build Admin.

The snapshots were copied without modification from Runkite commit
[`c60f41b29daf37b22b62dbec4175fc055780200d`](https://github.com/getrunkite/runkite/tree/c60f41b29daf37b22b62dbec4175fc055780200d/admin-ui).
That revision retains the original approved inputs. Their SHA-256 values match
the historical record in `scripts/admin-audit-exception.json`:

- `package.json.fixture`: `589b51689b7fd8d0b7be89dfa6775cdf3eba53ee9f23fad771c49fd336951e84`
- `package-lock.json.fixture`: `d07e1958b224e724ec30dd498e2c02468976bb4949e1268e3bc64d84b65b3788`

Upstream package metadata, license identifiers and any notices present in the
original files remain unchanged. This directory contains no dependency source
or installed packages. Its presence does not grant a current exception or
certify dependency licensing.

The policy tests copy these bytes into temporary repositories to exercise the
historical approval and its rejection boundaries. A separate regression copies
the current Admin inputs and verifies that they cannot inherit that approval.
A clean current audit must pass without using the exception. Production policy
constants, the recorded qualification, its expiry and all admission checks stay
unchanged.
