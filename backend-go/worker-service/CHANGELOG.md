# Changelog

## [1.2.0](https://github.com/bleidertcs/fintech-wallet/compare/worker-service-vv1.1.1...worker-service-vv1.2.0) (2026-12-20)


### Features

* complete Go 1.26 microservices migration, frontend hardening, local Docker and K8s/Helm Go cutover ([46ac3ed](https://github.com/bleidertcs/fintech-wallet/commit/46ac3edcd0745a10a7bc2d7b018369fba6ca54e9))
* **go-005:** migrate worker-service to Go with Hexagonal, GORM, fpdf, franz-go Kafka and DLQ ([9d2c119](https://github.com/bleidertcs/fintech-wallet/commit/9d2c119356111ba1286546cbfe513076fb2e5d40))


### Bug Fixes

* **go:** harden outbox SKIP LOCKED, bound worker PDF pool, unify pkg/httpx, and add SAGA alerts ([54d9b1f](https://github.com/bleidertcs/fintech-wallet/commit/54d9b1fc45d067f06b24d239ea14724b6b4e423d))
* **security:** patch GO-2026-7052, GO-2026-6888, GO-2025-3603 and add grpcclient/redis/txclient/config tests ([dd93ed5](https://github.com/bleidertcs/fintech-wallet/commit/dd93ed54fa7ece50b22aa4d9542e176b5d20d382))
