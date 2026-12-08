---
page_title: "impulsemail_template Resource - ImpulseMail"
description: |-
  Manages a reusable ImpulseMail Template Studio email template.
---

# impulsemail_template (Resource)

Manages a reusable email template with `{{variable}}` placeholders in ImpulseMail Template Studio.

## Example Usage

```hcl
resource "impulsemail_template" "welcome" {
  slug    = "welcome-email"
  name    = "Welcome Email"
  subject = "Welcome to {{app_name}}, {{first_name}}!"
  html    = "<h1>Welcome, {{first_name}}</h1>"
  text    = "Welcome, {{first_name}}"
}
```

## Argument Reference

- `slug` (String, Required, ForceNew) — Lowercase template slug (`a-z`, `0-9`, `-`, `_`).
- `name` (String, Optional) — Human-readable template name (defaults to `slug`).
- `subject` (String, Required) — Subject line (supports `{{variable}}` placeholders).
- `html` (String, Optional) — HTML body.
- `text` (String, Optional) — Plain-text body.

## Import

```bash
terraform import impulsemail_template.welcome welcome-email
```
