# Changelog

## [1.2.1](https://github.com/bleidertcs/fintech-wallet/compare/helm-chart-vv1.2.0...helm-chart-vv1.2.1) (2026-12-21)


### Bug Fixes

* **otel:** add Kafka producer/consumer spans, service.instance.id, and allow otel-collector NetworkPolicy access ([1a91bce](https://github.com/bleidertcs/fintech-wallet/commit/1a91bce527a77a79b8c0410196b7673b59b9728e))
* **otel:** Kafka producer/consumer spans, service.instance.id & NetworkPolicy ([aaa6ae0](https://github.com/bleidertcs/fintech-wallet/commit/aaa6ae0e8cfad40ca3faa984abfb913ba83f6e09))

## [1.2.0](https://github.com/bleidertcs/fintech-wallet/compare/helm-chart-vv1.1.1...helm-chart-vv1.2.0) (2026-12-21)


### Features

* **feat-006:** OTel business metrics, gRPC correlation propagation, SigNoz dashboard/alerts, and config tests ([3e3b2d2](https://github.com/bleidertcs/fintech-wallet/commit/3e3b2d213a788f6fcb3e241df2f3515f4210f6ec))
* **otel:** upsert k8s.cluster.name resource attribute across all SigNoz pipelines ([2045ba4](https://github.com/bleidertcs/fintech-wallet/commit/2045ba4d705d15497717622df01273000741efb1))


### Bug Fixes

* **otel:** add resourcedetection processor and host.name/os.type attributes for SigNoz Hosts view ([0f53d5e](https://github.com/bleidertcs/fintech-wallet/commit/0f53d5e3ece21cf875965ccfe0226f484fd9965d))
* **otel:** enable signozspanmetrics processor in traces pipeline to populate service Rate/Latency metrics ([035d66f](https://github.com/bleidertcs/fintech-wallet/commit/035d66f1b7ef031fe5148ae2857feca96a06c8d2))

## [1.1.1](https://github.com/bleidertcs/fintech-wallet/compare/helm-chart-vv1.1.0...helm-chart-vv1.1.1) (2026-12-21)


### Bug Fixes

* **helm:** use tcpSocket probes for MailDev 3.0.0 compatibility ([c3396a1](https://github.com/bleidertcs/fintech-wallet/commit/c3396a1d3f53c4995891b7ec7246cec18f7dbaf7))
* **helm:** use tcpSocket probes for MailDev 3.0.0 compatibility ([60ccbd6](https://github.com/bleidertcs/fintech-wallet/commit/60ccbd695c4e6607daaec2b1eb53af66e4f9923e))
* **k8s:** speed up otel-collector init, fix MailDev UI (2.2.1 + strip prefix), and point smoke-test to SigNoz NodePort 30301 ([da84823](https://github.com/bleidertcs/fintech-wallet/commit/da848230f8c7893c65d2e8b989f3e100e6044607))
* smoke-test K8s fixes, transaction jsonb 22P02, user balance cache, and Swagger UI for all 5 Go services ([a281534](https://github.com/bleidertcs/fintech-wallet/commit/a2815345a23969ea80046039005bb3513d5e8f08))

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
