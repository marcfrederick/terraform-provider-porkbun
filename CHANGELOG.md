## 1.5.0 (unreleased)

> Provider binaries for macOS now require macOS 13 Ventura or later.

FEATURES:

- provider: Support importing all managed resources by identity in Terraform 1.12 and later. Existing import IDs remain supported.
- resource/porkbun_glue_record: Manage and import nameserver glue records with IPv4 and IPv6 addresses.

BUG FIXES:

- provider: Reject HTTP redirects to keep Porkbun credentials on the original API endpoint.
- provider: Preserve Porkbun error details when HTTP retries are exhausted or disabled.
- resource/porkbun_dns_record: Reject mismatched record IDs on refresh and allow deletion of an already missing record.
- resource/porkbun_url_forward: Match qualified subdomains and trailing dots on creation and preserve their configured spelling on refresh.
- provider: Reject negative `max_retries` values during configuration validation.
- resource/porkbun_dns_record: Require a positive integer record ID when importing a DNS record.
- resource/porkbun_dnssec_record: Reject blank `ds_data.key_tag` values during configuration validation.
- resource/porkbun_nameservers: Reject empty lists and null, blank or duplicate nameservers.
  Duplicate checks ignore case and trailing dots.

## 1.4.0 (2026-12-29)

> As of this release, destroying `porkbun_nameservers` leaves the domain's nameservers unchanged.

FEATURES:

- provider: Add Porkbun API error codes and suggested actions to error messages when available.
- data-source/porkbun_domain: Fetch the requested domain directly instead of listing all domains in the account.
- resource/porkbun_dns_record: Support `SSHFP` records and allow omitting `subdomain` for root records.
- resource/porkbun_dnssec_record: Support DNSSEC algorithm 7 (RSASHA1-NSEC3-SHA1).
- resource/porkbun_url_forward: Support masked forwards.

BUG FIXES:

- provider: Report configuration errors and retry writes with the same idempotency key. Limit each request to 30 seconds.
- provider: Preserve the HTTP status and request details when Porkbun returns no API error code.
- data-source/porkbun_domains: Honor `include_labels = false`. Labels remain enabled by default.
- resource/porkbun_dns_record: Fix subdomain detection for domains such as `example.co.uk`.
- resource/porkbun_dns_record: Handle externally deleted records and suggest import IDs for duplicate records.
- resource/porkbun_dns_record: Reject missing or invalid record IDs before writing state after creation (#35).
- resource/porkbun_dns_record: Fix an issue where `prio` could not be reset to zero for MX and SRV records.
- resource/porkbun_dnssec_record: Fix validation to require `ds_data` even when `key_data` is set. Porkbun requires
  the DS fields to create a record.
- resource/porkbun_dnssec_record: Report missing key tags in older state instead of crashing on refresh or destroy.
- resource/porkbun_dnssec_record: Omit unset `max_sig_life` and preserve configured `key_data` on refresh.
- resource/porkbun_nameservers: Ignore nameserver ordering, case and trailing dots on refresh.
- resource/porkbun_nameservers: Replace the resource when the domain changes and handle deleted domains.
- resource/porkbun_url_forward: Identify newly created forwards by ID and fix imports of subdomain forwards.
- resource/porkbun_url_forward: Prevent repeated replacements when `subdomain` is omitted.

## 1.3.2 (2026-04-26)

BUG FIXES:

- resource/porkbun_dns_record: Fix handling of records with `prio=null`.
- resource/porkbun_dnssec_record: Fix algorithm assignment in DNSSEC key data model.

## 1.3.1 (2025-08-03)

BUG FIXES:

- resource/porkbun_dnssec_record: Fix handling of deleted records when reading state.
- resource/porkbun_url_forward: Fix handling of deleted records when reading state.

## 1.3.0 (2025-08-02)

FEATURES:

- **New Resource:** `porkbun_dnssec_record`

BUG FIXES:

- resource/porkbun_dns_record: Fix handling of deleted records when reading state.

## 1.2.0 (2025-05-02)

> As of this release, the provider is
> now [available on the OpenTofu registry](https://search.opentofu.org/provider/marcfrederick/porkbun).

FEATURES:

- **New Data Source:** `porkbun_domains`
- **New Ephemeral Resource:** `porkbun_ssl`

## 1.1.1 (2025-04-29)

BUG FIXES:

- resource/porkbun_dns_record: Fix an issue where the `subdomain` field was sometimes set incorrectly when reading
  records.

## 1.1.0 (2025-04-28)

FEATURES:

- provider: Add `max_retries` config option for retrying requests. This should help with rate limiting issues.

## 1.0.1 (2025-04-27)

BUG FIXES:

- resource/porkbun_dns_record: Fix an issue where DNS records could not be imported.

## 1.0.0 (2025-04-26)

FEATURES:

- **New Data Source:** `porkbun_domain`
- **New Data Source:** `porkbun_nameservers`
- **New Data Source:** `porkbun_ssl`
- **New Resource:** `porkbun_dns_record`
- **New Resource:** `porkbun_nameservers`
- **New Resource:** `porkbun_url_forward`
