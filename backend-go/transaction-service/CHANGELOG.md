# Changelog

## [1.3.1](https://github.com/bleidertcs/fintech-wallet/compare/transaction-service-vv1.3.0...transaction-service-vv1.3.1) (2026-12-21)


### Bug Fixes

* **otel:** add Kafka producer/consumer spans, service.instance.id, and allow otel-collector NetworkPolicy access ([1a91bce](https://github.com/bleidertcs/fintech-wallet/commit/1a91bce527a77a79b8c0410196b7673b59b9728e))
* **otel:** Kafka producer/consumer spans, service.instance.id & NetworkPolicy ([aaa6ae0](https://github.com/bleidertcs/fintech-wallet/commit/aaa6ae0e8cfad40ca3faa984abfb913ba83f6e09))

## [1.3.0](https://github.com/bleidertcs/fintech-wallet/compare/transaction-service-vv1.2.1...transaction-service-vv1.3.0) (2026-12-21)


### Features

* **feat-006:** add OTel business metrics, k8s.* env alignment, gRPC correlation propagation, SigNoz dashboard/alerts, and config tests ([57b04a5](https://github.com/bleidertcs/fintech-wallet/commit/57b04a56091be8f350806c6e1c2aa0377c4b791e))
* **feat-006:** OTel business metrics, gRPC correlation propagation, SigNoz dashboard/alerts, and config tests ([3e3b2d2](https://github.com/bleidertcs/fintech-wallet/commit/3e3b2d213a788f6fcb3e241df2f3515f4210f6ec))

## [1.2.1](https://github.com/bleidertcs/fintech-wallet/compare/transaction-service-vv1.2.0...transaction-service-vv1.2.1) (2026-12-21)


### Bug Fixes

* **go:** fix jsonb simple-protocol insert, disable stale balance cache, and add Swagger UI to all 5 services ([56c0f7e](https://github.com/bleidertcs/fintech-wallet/commit/56c0f7ee7edcea5d0feb23f754b7f7cd9c5b8649))
* smoke-test K8s fixes, transaction jsonb 22P02, user balance cache, and Swagger UI for all 5 Go services ([a281534](https://github.com/bleidertcs/fintech-wallet/commit/a2815345a23969ea80046039005bb3513d5e8f08))

## [1.2.0](https://github.com/bleidertcs/fintech-wallet/compare/transaction-service-vv1.1.1...transaction-service-vv1.2.0) (2026-12-20)


### Features

* complete Go 1.26 microservices migration, frontend hardening, local Docker and K8s/Helm Go cutover ([46ac3ed](https://github.com/bleidertcs/fintech-wallet/commit/46ac3edcd0745a10a7bc2d7b018369fba6ca54e9))
* **go-006:** migrate transaction-service to Go with strict 1:1 SDD parity ([0284d68](https://github.com/bleidertcs/fintech-wallet/commit/0284d686a5a3bbb76ea3a986bae1c435749879f1))


### Bug Fixes

* **go:** harden outbox SKIP LOCKED, bound worker PDF pool, unify pkg/httpx, and add SAGA alerts ([54d9b1f](https://github.com/bleidertcs/fintech-wallet/commit/54d9b1fc45d067f06b24d239ea14724b6b4e423d))
* **security:** patch GO-2026-7052, GO-2026-6888, GO-2025-3603 and add grpcclient/redis/txclient/config tests ([dd93ed5](https://github.com/bleidertcs/fintech-wallet/commit/dd93ed54fa7ece50b22aa4d9542e176b5d20d382))
