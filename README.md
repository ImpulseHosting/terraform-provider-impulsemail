# Terraform Provider for ImpulseMail (`v1.1.0`)

Official HashiCorp Terraform provider (`ImpulseHosting/impulsemail`) to manage ImpulseMail infrastructure as code — covering **10 resources** and **2 data sources**:

## Resources

- `impulsemail_domain` — Sending & monitor-only domains (`list_unsub_mode`, `is_default`)
- `impulsemail_mtasts` — Domain Shield Hosted MTA-STS (RFC 8461) policies with automatic Edge DV HTTPS
- `impulsemail_credential` — Domain- and IP/CIDR-scoped API keys and SMTP relay credentials
- `impulsemail_webhook` — HMAC-SHA256 signed HTTPS webhooks
- `impulsemail_template` — Reusable Mustache email templates
- `impulsemail_layout` — Reusable Master Layouts (`{{{@content}}}`)
- `impulsemail_topic` — Preference Center subscription topics
- `impulsemail_inbound_route` — Inbound MX email-to-webhook parsing routes
- `impulsemail_suppression` — Account suppression entries
- `impulsemail_tracking_settings` — Workspace open/click tracking & custom tracking domain settings

## Data Sources

- `impulsemail_domains` — Inspect live domains & DNS verification state
- `impulsemail_dmarc_reports` — Query DMARC aggregate (RUA) pass rates and reports

## Example

```hcl
terraform {
  required_providers {
    impulsemail = {
      source  = "ImpulseHosting/impulsemail"
      version = "~> 1.1"
    }
  }
}

provider "impulsemail" {
  # Or export IMPULSEMAIL_API_KEY="imk_..."
}

resource "impulsemail_domain" "primary" {
  domain          = "yourdomain.com"
  list_unsub_mode = "oneclick"
  is_default      = true
}

resource "impulsemail_mtasts" "primary" {
  domain      = impulsemail_domain.primary.domain
  mode        = "enforce"
  mx_patterns = ["aspmx.l.google.com", "*.aspmx.l.google.com"]
  max_age     = 604800
}

resource "impulsemail_credential" "ci" {
  label           = "GitHub Actions Sender"
  kind            = "api"
  scope           = "send"
  allowed_domains = [impulsemail_domain.primary.domain]
}
```

## Documentation

- https://docs.impulsemail.io/developers/terraform-mcp
- License: MIT
