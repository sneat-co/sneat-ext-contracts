## 0.2.4 (2026-12-25)

### 🩹 Fixes

- Transfer currencies must be three letters, the source and transfer contracts share ([1590b95](https://github.com/sneat-co/sneat-ext-contracts/commit/1590b95))
  one set of due-date rules, and a general bill item without a period is refused
  instead of causing a panic.

## 0.2.3 (2026-09-07)

### 🚀 Features

- Add server-authored financial agreement, enrollment, and linked-task-source ([5d015f7](https://github.com/sneat-co/sneat-ext-contracts/commit/5d015f7))
  contracts across Calendarius, Listus, Debtus, and Splitus: selected agreement
  charges and coverage, linked date-task navigation/reader seams, source-managed
  todo and due-task contracts, owned transfer lifecycle and repayment, and
  resolved/captured source attribution — all backward-compatible additions.

### ❤️ Thank You

- Alexander Trakhimenok
- Claude Fable 5.1

## 0.2.2 (2026-09-05)

### 🩹 Fixes

- Add the stable Splitus bill browser and Go host contracts with exact decimal ([daf8ce3](https://github.com/sneat-co/sneat-ext-contracts/commit/daf8ce3))
  amounts, explicit paid and owed allocations, recurring utility context, and
  Debtus-derived posting and settlement projections.

### ❤️ Thank You

- Alexander Trakhimenok

## 0.2.1 (2026-08-26)

### 🩹 Fixes

- feat(splitus-contract): migrate splitus contract from sneat-co/debtus ([6252bb6](https://github.com/sneat-co/sneat-ext-contracts/commit/6252bb6))

  Migrate @sneat/extension-splitus-contract into sneat-ext-contracts monorepo. Provenance: sneat-co/debtus (debtus/splitus share repo), npm continuity from @sneat/extension-splitus-contract@0.2.0.

### ❤️ Thank You

- Alexander Trakhimenok
- Claude Fable 5