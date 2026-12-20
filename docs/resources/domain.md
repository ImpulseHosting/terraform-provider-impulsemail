---
page_title: "impulsemail_domain Resource - ImpulseMail"
description: |-
  Manages an ImpulseMail sending domain and exposes its copy-ready DNS records.
---

# impulsemail_domain (Resource)

Manages a sending domain in your ImpulseMail workspace and outputs its required DNS records (`dns_records_json`) so you can wire DNS automation (Route 53, Cloudflare, etc.) directly in Terraform.

## Example Usage

```hcl
resource "impulsemail_domain" "primary" {
  domain          = "yourdomain.com"
  list_unsub_mode = "oneclick"
}

output "dns_records" {
  value = jsondecode(impulsemail_domain.primary.dns_records_json)
}
```

## Argument Reference

- `domain` (String, Required, ForceNew) — Sending domain name (e.g. `yourdomain.com`).
- `list_unsub_mode` (String, Optional) — RFC 8058 List-Unsubscribe header mode: `off` (default), `mailto`, or `oneclick`.
- `is_default` (Boolean, Optional) — Mark this verified domain as the default sender (default `false`). A domain must pass DNS verification before setting `is_default = true`.

## Attribute Reference

- `id` (String) — Domain name.
- `domain_uid` (String) — Stable domain UID used in DKIM CNAME targets.
- `status` (String) — Lifecycle status (`pending_dns`, `verified`, `halted`).
- `verified` (Boolean) — `true` once Verification TXT, DKIM CNAME, and Return-Path CNAME pass DNS verification.
- `dkim_selector` (String) — Active DKIM selector (`im`).
- `dns_records_json` (String) — JSON-encoded object map of required DNS records keyed by record purpose (`dkim`, `return_path`, `dmarc`, `ownership`). Defaults to `"{}"` when empty.

## Import

```bash
terraform import impulsemail_domain.primary yourdomain.com
```
