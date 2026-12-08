# Terraform Provider for ImpulseMail

Official HashiCorp Terraform Provider (`ImpulseHosting/impulsemail`) for managing ImpulseMail sending domains, signed HTTPS webhooks, email templates, and suppressions as code.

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
  base_url = "https://api.impulsemail.io"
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

## Documentation

Full provider docs: [https://docs.impulsemail.io/developers/terraform-mcp](https://docs.impulsemail.io/developers/terraform-mcp)
