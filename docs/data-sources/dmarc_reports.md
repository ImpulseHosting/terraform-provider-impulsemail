---
page_title: "impulsemail_dmarc_reports Data Source - ImpulseMail"
description: |-
  Reads parsed DMARC aggregate alignment report statistics for the workspace or a specific domain.
---

# impulsemail_dmarc_reports (Data Source)

Queries parsed DMARC aggregate (`rua`) pass rates and reported message counts.

## Example Usage

```hcl
data "impulsemail_dmarc_reports" "primary" {
  domain = "yourdomain.com"
  limit  = 30
}

output "dmarc_pass_rate" {
  value = data.impulsemail_dmarc_reports.primary.pass_rate
}
```
