---
page_title: "impulsemail_webhook Resource - ImpulseMail"
description: |-
  Manages an HMAC-SHA256 signed ImpulseMail HTTPS webhook endpoint.
---

# impulsemail_webhook (Resource)

Manages a signed HTTPS webhook endpoint in your ImpulseMail workspace.

## Example Usage

```hcl
resource "impulsemail_webhook" "delivery" {
  url    = "https://api.yourdomain.com/webhooks/impulsemail"
  events = ["delivered", "bounced", "complained"]
}

output "webhook_signing_secret" {
  value     = impulsemail_webhook.delivery.signing_secret
  sensitive = true
}
```

## Argument Reference

- `url` (String, Required) — Public HTTPS endpoint URL.
- `events` (List of String, Required) — Subscribed events (`accepted`, `delivered`, `bounced`, `deferred`, `complained`, `opened`, `clicked`, `suppressed`, `unsubscribed`, `rejected`, or `*`).

## Attribute Reference

- `id` (String) — Numeric webhook ID.
- `status` (String) — Endpoint status (`active` or `disabled`).
- `signing_secret` (String, Sensitive) — HMAC-SHA256 signing secret returned once on creation.

## Import

```bash
terraform import impulsemail_webhook.delivery 12
```
