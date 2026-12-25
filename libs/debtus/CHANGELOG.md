## 0.2.5 (2026-12-25)

### 🩹 Fixes

- Transfer currencies must be three letters, the source and transfer contracts share ([1590b95](https://github.com/sneat-co/sneat-ext-contracts/commit/1590b95))
  one set of due-date rules, and a general bill item without a period is refused
  instead of causing a panic.

## 0.2.4 (2026-09-07)

### 🚀 Features

- Add server-authored financial agreement, enrollment, and linked-task-source ([5d015f7](https://github.com/sneat-co/sneat-ext-contracts/commit/5d015f7))
  contracts across Calendarius, Listus, Debtus, and Splitus: selected agreement
  charges and coverage, linked date-task navigation/reader seams, source-managed
  todo and due-task contracts, owned transfer lifecycle and repayment, and
  resolved/captured source attribution — all backward-compatible additions.

### ❤️ Thank You

- Alexander Trakhimenok
- Claude Fable 5.1

## 0.2.3 (2026-09-06)

### 🩹 Fixes

- Add the versioned source-obligation repayment browser and Go provider ([af6e63d](https://github.com/sneat-co/sneat-ext-contracts/commit/af6e63d))
  contracts with exact-string minor amounts, trusted-actor separation,
  server-authoritative capability state, and strict request/result validation.

### ❤️ Thank You

- Alexander Trakhimenok

## 0.2.2 (2026-09-05)

### 🩹 Fixes

- Add the Debtus Go source-obligation reconciliation contract. ([2697c5d](https://github.com/sneat-co/sneat-ext-contracts/commit/2697c5d))

### ❤️ Thank You

- Alexander Trakhimenok

## 0.2.1 (2026-08-26)

### 🩹 Fixes

- feat(debtus-contract): migrate debtus contract into sneat-ext-contracts (provenance sneat-co/ext-debtus@efa06916807c9cc1db007b007053d47cdc2b1689) ([c290feb](https://github.com/sneat-co/sneat-ext-contracts/commit/c290feb))

### ❤️ Thank You

- Alexander Trakhimenok
- Claude Fable 5