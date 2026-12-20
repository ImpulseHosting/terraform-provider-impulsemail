---
page_title: "impulsemail_tracking_settings Resource - ImpulseMail"
description: |-
  Manages workspace-level open tracking, click tracking, and custom CNAME tracking domain settings.
---

# impulsemail_tracking_settings (Resource)

Manages workspace-level open tracking, click tracking, and optional custom CNAME tracking domain settings (`GET`/`PUT /v1/settings/tracking`).

## Example Usage

```hcl
resource "impulsemail_tracking_settings" "default" {
  track_opens     = true
  track_clicks    = true
  tracking_domain = "track.yourdomain.com"
}

output "tracking_cname_target" {
  value = impulsemail_tracking_settings.default.cname_target
}
```

## Argument Reference

- `track_opens` (Boolean, Optional) — Enable open-tracking pixel injection across outbound HTML emails (default `false`).
- `track_clicks` (Boolean, Optional) — Enable click-tracking link rewriting across outbound HTML emails (default `false`).
- `tracking_domain` (String, Optional) — Custom CNAME tracking hostname belonging to a verified sending domain (e.g. `track.yourdomain.com`). Set to `""` (default) to use the default tracking hostname.

## Attribute Reference

- `id` (String) — Singleton workspace identifier (`tracking`).
- `custom_tracking_allowed` (Boolean) — Whether the workspace plan permits a custom tracking domain.
- `cname_target` (String) — Target hostname for your custom tracking CNAME DNS record.
- `hostname_status` (String) — Live custom hostname verification status.
- `ssl_status` (String) — Live TLS certificate provisioning status for the custom tracking domain.

## Import

```bash
terraform import impulsemail_tracking_settings.default tracking
```
