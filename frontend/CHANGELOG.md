# Changelog

## [1.2.0](https://github.com/bleidertcs/fintech-wallet/compare/frontend-vv1.1.0...frontend-vv1.2.0) (2026-12-17)


### Features

* **feat-004:** transactional resilience, dynamic QR & PDF receipts ([eff4351](https://github.com/bleidertcs/fintech-wallet/commit/eff4351b3389073341e9c2c2c14de7199bb4938c))
* **transactions,worker,frontend:** add outbox skip-locked, durable idempotency, dynamic QR intents, and PDF receipts ([2e2d6c2](https://github.com/bleidertcs/fintech-wallet/commit/2e2d6c20c9295d6b6eebd34c62764d3405520654))

## [1.1.0](https://github.com/bleidertcs/fintech-wallet/compare/frontend-vv1.0.1...frontend-vv1.1.0) (2026-12-15)


### Features

* **frontend:** add refresh token interceptor and active sessions management in Profile ([444b512](https://github.com/bleidertcs/fintech-wallet/commit/444b512aca2b52affb63143e5b8ab0d9d4fae87d))


### Performance Improvements

* **frontend:** lazy-load route pages with React.lazy and Suspense ([6d2e135](https://github.com/bleidertcs/fintech-wallet/commit/6d2e135e5ea363a343ef97233bfeee0b3fc98437))

## [1.0.1](https://github.com/bleidertcs/fintech-wallet/compare/frontend-vv1.0.0...frontend-vv1.0.1) (2026-12-11)


### Bug Fixes

* **deps:** update pnpm-lockfiles for critical CVEs, upgrade pnpm 12.28.0 and GH Actions ([cedb3bf](https://github.com/bleidertcs/fintech-wallet/commit/cedb3bfca6f442cdb31114152dadea7e31e614d3))
* **frontend:** resolve eslint unused variables and react-hooks errors ([a683fac](https://github.com/bleidertcs/fintech-wallet/commit/a683fac7ff4bf31f1fce1101eab5357ee49f8d7c))


### CI/CD & Containers

* harden OCI containers, add Release Please SemVer and GitHub Actions CI/CD ([91a15bd](https://github.com/bleidertcs/fintech-wallet/commit/91a15bd9ba84db9392360480c7fd7185e3722ca7))
