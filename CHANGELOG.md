## 1.4.0 (unreleased)

> As of this release, destroying `porkbun_nameservers` leaves the domain's nameservers unchanged.

FEATURES:

- provider: Add Porkbun API error codes and suggested actions to error messages when available.
- data-source/porkbun_domain: Fetch the requested domain directly instead of listing all domains in the account.

BUG FIXES:

- provider: Preserve the HTTP status and request details when Porkbun returns no API error code.
- resource/porkbun_dns_record: Fix an issue where `prio` could not be reset to zero for MX and SRV records.
- resource/porkbun_dnssec_record: Fix validation to require `ds_data` even when `key_data` is set. Porkbun requires
  the DS fields to create a record.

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
