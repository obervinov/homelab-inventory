# Changelog

## v0.4.1 - 2026-12-30
### What's Changed
#### 🐛 Bug Fixes
* The Kubernetes collector reads the version from an OCI chart reference (`oci://…/app:1.2.3@sha256:…`) when `spec.version` is empty. Such a chart used to be reported with the tag and digest in its name and no version, so it matched no mapping and showed up as `unmapped`.

## v0.4.0 - 2026-11-26
### What's Changed
#### 🚀 Features
* Release bundle for the host agent: `inventory-agent_<version>_linux_<arch>.tar.gz` holds the binary, the systemd service and timer, `install.sh` and an example config. A host installs the agent from one download checked against one line of `SHA256SUMS`, instead of copying the units into its own configuration. Built with GNU tar, the archive is reproducible: the same binary and commit give the same checksum.
* `deploy/agent/install.sh`: installs or upgrades the agent from the bundle, sets the modes the agent insists on (`0700` directory, `0600` config) and enables the timer. `--config FILE` installs a config, `--no-enable` leaves the timer alone. It never writes the token; an existing config or token file gets its owner and mode put right.
#### 🔒 Security
* The release job that builds the bundle pins `actions/checkout` to a commit and verifies the released binaries against `SHA256SUMS` before packing them.

## v0.3.0 - 2026-11-25
### What's Changed
#### 🚀 Features
* `inventory-agent`: the host agent is now a Go binary, attached to every release for `linux/amd64` and `linux/arm64` with `SHA256SUMS`. It reads the OS release, the kernel, running container images, chosen packages (installed version and apt candidate) and chosen binaries (version parsed from their own output), and reports its own version too. A source that cannot be read is skipped with a warning; the rest is still sent.
* `deploy/agent/`: example config, systemd service and timer.
* The agent reads its config and token file only when the file is not a symlink and no other user can change it or any directory above it: the config lists commands to execute. It refuses a plain `http://` report URL outside loopback and does not follow redirects.
#### 💥 Breaking Changes
* `agent/inventory-agent.sh` is removed. The binary replaces it; its settings move from environment variables to a JSON config.

## v0.2.0 - 2026-11-24
### What's Changed
#### 🚀 Features
* The Kubernetes collector reports node versions: `kubelet` (named `k3s`, `rke2` or `kubernetes` after the build suffix) and `kernel`, one item per distinct version. Nodes are optional — a ClusterRole without access to them still yields charts and images, and the skip is logged.
* `deploy/kubernetes.yaml`: ServiceAccount, ClusterRole, ClusterRoleBinding, ConfigMap, Deployment and Service in one file, so the service starts with a single `kubectl apply`. A test keeps its image tag and its ClusterRole in step with the release.
#### ⚠️ Upgrade note
* Add `nodes` (`get`, `list`) to the ClusterRole to get node versions. Without it nothing breaks; the items are simply absent.

## v0.1.0 - 2026-11-24
### What's Changed
#### 🚀 Features
* First release. Hosts push their versions to `POST /v1/report`, the Kubernetes collector reads k3s `HelmChart` resources and the images of live pods, and `GET /v1/inventory` returns everything with each item mapped to its upstream repository.
* Two listeners: the public one accepts reports only, the internal one serves the inventory. A per-source bearer token identifies the reporter; the config stores only token hashes.
* Drift is part of the answer: items without a mapping come back as `unmapped`, and a configured source that stopped reporting comes back as `stale`.
* `agent/inventory-agent.sh`: a host agent that needs only `sh` and `curl`.
