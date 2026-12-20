# Changelog

## [1.1.0](https://github.com/bleidertcs/fintech-wallet/compare/helm-chart-vv1.0.1...helm-chart-vv1.1.0) (2026-12-20)


### Features

* complete Go 1.26 microservices migration, frontend hardening, local Docker and K8s/Helm Go cutover ([46ac3ed](https://github.com/bleidertcs/fintech-wallet/commit/46ac3edcd0745a10a7bc2d7b018369fba6ca54e9))
* **k8s:** add Go distroless Helm overlay (values-go.yaml), gRPC 50051, HPA, PDB and CI dockerfile support ([7d758fa](https://github.com/bleidertcs/fintech-wallet/commit/7d758fa2ddc5361d1cd5e7dc45b4c1354e261848))
* **k8s:** align auth, notification, and worker Helm templates with Go distroless runtime ([a2e1241](https://github.com/bleidertcs/fintech-wallet/commit/a2e1241cace7b56c6d027065dfaf665308bfb146))


### Bug Fixes

* **k8s:** numeric runAsUser for non-root pods and Traefik 3301/1080 entrypoints ([dc6bdfe](https://github.com/bleidertcs/fintech-wallet/commit/dc6bdfeb93f11f8dcb4828005a455028e1a3629e))
* **k8s:** set numeric runAsUser and configure Traefik SigNoz/MailDev entrypoints ([5ebaeaa](https://github.com/bleidertcs/fintech-wallet/commit/5ebaeaae7b3b8b30b974636612b14be271876060))

## [1.0.1](https://github.com/bleidertcs/fintech-wallet/compare/helm-chart-vv1.0.0...helm-chart-vv1.0.1) (2026-12-11)


### CI/CD & Containers

* harden OCI containers, add Release Please SemVer and GitHub Actions CI/CD ([91a15bd](https://github.com/bleidertcs/fintech-wallet/commit/91a15bd9ba84db9392360480c7fd7185e3722ca7))
