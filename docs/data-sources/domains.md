---
page_title: "impulsemail_domains Data Source - ImpulseMail"
description: |-
  Lists all sending domains configured in the ImpulseMail workspace.
---

# impulsemail_domains (Data Source)

Reads all configured sending domains and their verification states.

## Example Usage

```hcl
data "impulsemail_domains" "all" {}

output "verified_domains" {
  value = [for d in data.impulsemail_domains.all.domains : d.domain if d.verified]
}
```
