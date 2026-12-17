# Changelog

## [1.2.0](https://github.com/bleidertcs/fintech-wallet/compare/transaction-service-vv1.1.1...transaction-service-vv1.2.0) (2026-12-17)


### Features

* **feat-004:** transactional resilience, dynamic QR & PDF receipts ([eff4351](https://github.com/bleidertcs/fintech-wallet/commit/eff4351b3389073341e9c2c2c14de7199bb4938c))
* **transactions,worker,frontend:** add outbox skip-locked, durable idempotency, dynamic QR intents, and PDF receipts ([2e2d6c2](https://github.com/bleidertcs/fintech-wallet/commit/2e2d6c20c9295d6b6eebd34c62764d3405520654))

## [1.1.1](https://github.com/bleidertcs/fintech-wallet/compare/transaction-service-vv1.1.0...transaction-service-vv1.1.1) (2026-12-15)


### Bug Fixes

* **backend:** resolve ESLint errors and configure user-service lint ([76c752d](https://github.com/bleidertcs/fintech-wallet/commit/76c752d4abcc3014021c72868fc13932948c08e7))
* **security:** harden runtime containers and patch high-severity backend deps ([a8430f1](https://github.com/bleidertcs/fintech-wallet/commit/a8430f1e54972a6e0c51d959525c814faff21bb2))

## [1.1.0](https://github.com/bleidertcs/fintech-wallet/compare/transaction-service-vv1.0.0...transaction-service-vv1.1.0) (2026-12-11)


### Features

* expose dynamic service version in microservice health endpoints ([a9f0ba4](https://github.com/bleidertcs/fintech-wallet/commit/a9f0ba47d3fced067b9e97dd4be1660ab8e08c5e))


### Bug Fixes

* **deps:** add missing eslint devDependencies in transaction and notification services ([59fc313](https://github.com/bleidertcs/fintech-wallet/commit/59fc313c52e04baf44a418ef1d10df6c976abdf0))
* **deps:** update pnpm-lockfiles for critical CVEs, upgrade pnpm 12.28.0 and GH Actions ([cedb3bf](https://github.com/bleidertcs/fintech-wallet/commit/cedb3bfca6f442cdb31114152dadea7e31e614d3))


### CI/CD & Containers

* harden OCI containers, add Release Please SemVer and GitHub Actions CI/CD ([91a15bd](https://github.com/bleidertcs/fintech-wallet/commit/91a15bd9ba84db9392360480c7fd7185e3722ca7))
