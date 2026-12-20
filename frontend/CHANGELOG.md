# Changelog

## [1.2.0](https://github.com/bleidertcs/fintech-wallet/compare/frontend-vv1.1.0...frontend-vv1.2.0) (2026-12-20)


### Features

* complete Go 1.26 microservices migration, frontend hardening, local Docker and K8s/Helm Go cutover ([46ac3ed](https://github.com/bleidertcs/fintech-wallet/commit/46ac3edcd0745a10a7bc2d7b018369fba6ca54e9))
* **feat-004:** transactional resilience, dynamic QR & PDF receipts ([eff4351](https://github.com/bleidertcs/fintech-wallet/commit/eff4351b3389073341e9c2c2c14de7199bb4938c))
* **feat-007:** add ErrorBoundary, route guards, AuthContext hardening, X-Correlation-Id, and Vite proxy/chunks ([295259e](https://github.com/bleidertcs/fintech-wallet/commit/295259e3ee1dbc649d0abb4aa82820882d2fcb85))
* **transactions,worker,frontend:** add outbox skip-locked, durable idempotency, dynamic QR intents, and PDF receipts ([2e2d6c2](https://github.com/bleidertcs/fintech-wallet/commit/2e2d6c20c9295d6b6eebd34c62764d3405520654))


### Bug Fixes

* **feat-007:** convert manualChunks to function for Vite 8 Rolldown compatibility ([767c427](https://github.com/bleidertcs/fintech-wallet/commit/767c427bdef8393c4ceb0c82fa4410768e4027ee))
* **frontend:** prevent blank screen redirect loop after register when no token is returned ([a4c509a](https://github.com/bleidertcs/fintech-wallet/commit/a4c509a3576041650a2f15356f13bec83bc7ae34))
* **frontend:** prevent double verify-email call under React StrictMode and honor status query param ([95bc001](https://github.com/bleidertcs/fintech-wallet/commit/95bc00104abf329362aedc8c35c2e780fe255245))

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
