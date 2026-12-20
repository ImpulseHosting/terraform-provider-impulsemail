---
page_title: "ImpulseMail Provider"
description: |-
  Manage ImpulseMail sending domains, signed HTTPS webhooks, email templates, suppressions, and DMARC reports as code.
---

# ImpulseMail Provider

The official **ImpulseMail** Terraform Provider (`ImpulseHosting/impulsemail`) lets you declaratively provision and manage sending domains, signed HTTPS webhooks, Template Studio templates, suppressions, and workspace tracking settings via Terraform.

## Example Usage

```hcl
terraform {
  required_providers {
    impulsemail = {
      source  = "ImpulseHosting/impulsemail"
      version = "~> 1.0"
    }
  }
}

provider "impulsemail" {
  # Reads IMPULSEMAIL_API_KEY and IMPULSEMAIL_BASE_URL from environment by default
  # base_url = "https://mail.yourdomain.com" # Optional: override for self-hosted ImpulseMail
}

resource "impulsemail_domain" "primary" {
  domain          = "yourdomain.com"
  list_unsub_mode = "oneclick"
}

resource "impulsemail_webhook" "delivery" {
  url    = "https://api.yourdomain.com/webhooks/impulsemail"
  events = ["delivered", "bounced", "complained"]
}
```

## Schema

### Optional

- `api_key` (String, Sensitive) — ImpulseMail Full-scope API key (`imk_...`). Defaults to `IMPULSEMAIL_API_KEY`.
- `base_url` (String) — ImpulseMail API base URL. Defaults to `IMPULSEMAIL_BASE_URL` or `https://api.impulsemail.io`.
