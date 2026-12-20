# Terraform Provider for ImpulseMail

Official HashiCorp Terraform Provider (`ImpulseHosting/impulsemail`) for managing ImpulseMail sending domains, signed HTTPS webhooks, email templates, suppressions, and workspace tracking settings as code.

## Quick Start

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

resource "impulsemail_template" "welcome" {
  slug    = "welcome-email"
  name    = "Welcome Email"
  subject = "Welcome to {{app_name}}, {{first_name}}!"
  html    = "<h1>Welcome, {{first_name}}</h1>"
  text    = "Welcome, {{first_name}}"
}
```

## Documentation & Related Resources

- **Full Provider Docs:** [docs.impulsemail.io/developers/terraform-mcp](https://docs.impulsemail.io/developers/terraform-mcp)
- **Terraform Registry:** `ImpulseHosting/impulsemail` (Protocol v6, GPG-signed binaries across 6 OS/arch targets)
- **Companion AI Agent MCP Server:** [`npx -y @impulsemail/mcp`](https://impulsemail.io/features/ai-agents-mcp) (30 live tools)
- **Dedicated IP & Infrastructure Features:** [impulsemail.io/features/dedicated-ip](https://impulsemail.io/features/dedicated-ip) · [Compare vs. 7 ESPs](https://impulsemail.io/compare)
- **Free Deliverability Tools:** [DNS Grader](https://impulsemail.io/tools/dns-check) · [BIMI SVG Converter](https://impulsemail.io/tools/bimi-converter) · [Email Cost Calculator](https://impulsemail.io/tools/pricing-calculator)
