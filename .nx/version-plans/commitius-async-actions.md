---
commitius-contract: patch
---

Publish the CommittedMe asynchronous action wire types: the six gated HTTP action names, the `confirming` / `confirmed` / `failed` envelope with its type guard, and the `async_action_status` and `personal_subscription_setup` requests and responses.

The setup response is generic, so a host binds its own subscription and card checkout DTOs. This additive release changes no existing export and enables no host route or client workflow.
