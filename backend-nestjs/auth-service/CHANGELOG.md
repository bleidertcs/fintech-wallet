# Changelog

## [1.2.0](https://github.com/bleidertcs/fintech-wallet/compare/auth-service-vv1.1.0...auth-service-vv1.2.0) (2026-12-15)


### Features

* **auth-service:** add refresh token rotation, RBAC, brute-force lockout, sessions, and helmet ([09c6c53](https://github.com/bleidertcs/fintech-wallet/commit/09c6c531a4a5f5c8821b8579942e049da97f8703))


### Bug Fixes

* **backend:** resolve ESLint errors and configure user-service lint ([76c752d](https://github.com/bleidertcs/fintech-wallet/commit/76c752d4abcc3014021c72868fc13932948c08e7))
* **security:** harden runtime containers and patch high-severity backend deps ([a8430f1](https://github.com/bleidertcs/fintech-wallet/commit/a8430f1e54972a6e0c51d959525c814faff21bb2))

## [1.1.0](https://github.com/bleidertcs/fintech-wallet/compare/auth-service-vv1.0.0...auth-service-vv1.1.0) (2026-12-11)


### Features

* expose dynamic service version in microservice health endpoints ([a9f0ba4](https://github.com/bleidertcs/fintech-wallet/commit/a9f0ba47d3fced067b9e97dd4be1660ab8e08c5e))


### Bug Fixes

* **deps:** update pnpm-lockfiles for critical CVEs, upgrade pnpm 12.28.0 and GH Actions ([cedb3bf](https://github.com/bleidertcs/fintech-wallet/commit/cedb3bfca6f442cdb31114152dadea7e31e614d3))


### CI/CD & Containers

* harden OCI containers, add Release Please SemVer and GitHub Actions CI/CD ([91a15bd](https://github.com/bleidertcs/fintech-wallet/commit/91a15bd9ba84db9392360480c7fd7185e3722ca7))
