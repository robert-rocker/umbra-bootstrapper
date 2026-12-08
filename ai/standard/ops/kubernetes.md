# Kubernetes (k3d, Helm)

- Scope: `charts/**`, `k8s/**`, `**/*.yaml` with `apiVersion:` and `kind:`, `Chart.yaml`, `values*.yaml`.
- Sources: Kubernetes v1.37.2 (https://api.github.com/repos/kubernetes/kubernetes/releases/latest, fetched 2026-11-03); Helm v4.3.1 (https://api.github.com/repos/helm/helm/releases/latest, fetched 2026-11-03); k3d v5.9.0 (https://api.github.com/repos/k3d-io/k3d/releases/latest, fetched 2026-11-03).

## Reject the PR

- **OPS-K8S-01** (k8s-health) Every workload has readiness and liveness probes, and resource requests and limits.
- **OPS-K8S-02** (k8s-security) Pods run as non-root with a read-only root filesystem where possible; no `privileged`; RBAC grants no wildcards; service accounts are per workload.
- **OPS-K8S-03** (k8s-rollback) Every deploy is reversible: the chart version changes, the rollback (`helm rollback`) is stated in the PR, and risky changes ship behind a flag.
- **OPS-K8S-04** (k8s-observability) A new critical path ships with structured logs, metrics, traces and an alert or SLO.

## Verify

- `helm lint` and `helm template | kubeconform` pass; the change is applied to a local `k3d` cluster in CI or by hand.
