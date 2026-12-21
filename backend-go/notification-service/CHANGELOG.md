# Changelog

## [1.4.0](https://github.com/bleidertcs/fintech-wallet/compare/notification-service-vv1.3.1...notification-service-vv1.4.0) (2026-12-21)


### Features

* **otel:** emit kafka.consumer.fetch_latency_avg from franz-go consumers ([35dd99b](https://github.com/bleidertcs/fintech-wallet/commit/35dd99b810fdb69ea4e9c69608c0e2e3ca67f232))
* **otel:** emit kafka.consumer.fetch_latency_avg from franz-go consumers ([9849fed](https://github.com/bleidertcs/fintech-wallet/commit/9849fed5f163b702b3a882beba2cb35f88ac8048))

## [1.3.1](https://github.com/bleidertcs/fintech-wallet/compare/notification-service-vv1.3.0...notification-service-vv1.3.1) (2026-12-21)


### Bug Fixes

* **otel:** add Kafka producer/consumer spans, service.instance.id, and allow otel-collector NetworkPolicy access ([1a91bce](https://github.com/bleidertcs/fintech-wallet/commit/1a91bce527a77a79b8c0410196b7673b59b9728e))
* **otel:** Kafka producer/consumer spans, service.instance.id & NetworkPolicy ([aaa6ae0](https://github.com/bleidertcs/fintech-wallet/commit/aaa6ae0e8cfad40ca3faa984abfb913ba83f6e09))

## [1.3.0](https://github.com/bleidertcs/fintech-wallet/compare/notification-service-vv1.2.1...notification-service-vv1.3.0) (2026-12-21)


### Features

* **feat-006:** add OTel business metrics, k8s.* env alignment, gRPC correlation propagation, SigNoz dashboard/alerts, and config tests ([57b04a5](https://github.com/bleidertcs/fintech-wallet/commit/57b04a56091be8f350806c6e1c2aa0377c4b791e))
* **feat-006:** OTel business metrics, gRPC correlation propagation, SigNoz dashboard/alerts, and config tests ([3e3b2d2](https://github.com/bleidertcs/fintech-wallet/commit/3e3b2d213a788f6fcb3e241df2f3515f4210f6ec))

## [1.2.1](https://github.com/bleidertcs/fintech-wallet/compare/notification-service-vv1.2.0...notification-service-vv1.2.1) (2026-12-21)


### Bug Fixes

* **go:** fix jsonb simple-protocol insert, disable stale balance cache, and add Swagger UI to all 5 services ([56c0f7e](https://github.com/bleidertcs/fintech-wallet/commit/56c0f7ee7edcea5d0feb23f754b7f7cd9c5b8649))
* smoke-test K8s fixes, transaction jsonb 22P02, user balance cache, and Swagger UI for all 5 Go services ([a281534](https://github.com/bleidertcs/fintech-wallet/commit/a2815345a23969ea80046039005bb3513d5e8f08))

## [1.2.0](https://github.com/bleidertcs/fintech-wallet/compare/notification-service-vv1.1.1...notification-service-vv1.2.0) (2026-12-20)


### Features

* complete Go 1.26 microservices migration, frontend hardening, local Docker and K8s/Helm Go cutover ([46ac3ed](https://github.com/bleidertcs/fintech-wallet/commit/46ac3edcd0745a10a7bc2d7b018369fba6ca54e9))
* **go-004:** migrate notification-service to Go with Hexagonal, GORM, franz-go Kafka and SMTP ([a1b74a9](https://github.com/bleidertcs/fintech-wallet/commit/a1b74a91405eb078fe7c5bbd521ffbaf9b1f3355))


### Bug Fixes

* **security:** patch GO-2026-7052, GO-2026-6888, GO-2025-3603 and add grpcclient/redis/txclient/config tests ([dd93ed5](https://github.com/bleidertcs/fintech-wallet/commit/dd93ed54fa7ece50b22aa4d9542e176b5d20d382))
