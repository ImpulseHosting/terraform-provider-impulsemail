---
page_title: "impulsemail_suppression Resource - ImpulseMail"
description: |-
  Manages a suppressed recipient email address in your ImpulseMail workspace.
---

# impulsemail_suppression (Resource)

Manages a suppressed recipient email address so future sends to that address are automatically blocked.

## Example Usage

```hcl
resource "impulsemail_suppression" "optout" {
  email  = "do-not-email@example.com"
  reason = "manual"
}
```

## Argument Reference

- `email` (String, Required, ForceNew) — Recipient email address to suppress.
- `reason` (String, Optional, ForceNew) — Suppression reason (default `manual`).

## Import

```bash
terraform import impulsemail_suppression.optout do-not-email@example.com
```
