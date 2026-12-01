## 1.4.0 (unreleased)

> First release of the `mfacenet/porkbun` fork of `marcfrederick/porkbun`. See the README for how to migrate state.

BREAKING CHANGES:

- Provider address is now `registry.terraform.io/mfacenet/porkbun` (Go module `github.com/mfacenet/terraform-provider-porkbun`).
- resource/porkbun_dnssec_record: `ds_data` is now required.

FEATURES:

- resource/porkbun_dns_record: Support `SSHFP` records.
- resource/porkbun_dnssec_record: Support DNSSEC algorithm 7 (RSASHA1-NSEC3-SHA1).
- resource/porkbun_url_forward: Support the `masked` forward type.

ENHANCEMENTS:

- provider: Send an `Idempotency-Key` with every write request, so retries after timeouts or server errors can no
  longer apply a change twice.
- provider: API requests now time out after 30 seconds instead of waiting indefinitely on a stalled response.
- resource/porkbun_dns_record: `subdomain` is now optional and defaults to `""` (the root domain).
- resource/porkbun_dns_record: Creating a record that already exists now fails with the existing record's import ID.
- data-source/porkbun_domain: Look the domain up directly instead of listing every domain in the account.
- Upgrade porkbun-go to v1.1.0 and the minimum Go version to 1.26.

NOTES:

- resource/porkbun_dns_record: Changing a non-zero `prio` back to `0` now replaces the record. The Porkbun edit endpoint
  keeps the current value of any field that is omitted, and a zero priority cannot be sent explicitly.

BUG FIXES:

- resource/porkbun_dns_record: Fix `cannot unmarshal object into ... CreateRecordResponse.id` when creating records (#35).
- resource/porkbun_dns_record: Fix permanent `subdomain` drift for domains under multi-label suffixes such as `.co.uk`.
- resource/porkbun_dnssec_record: `ds_data` is now required, as it is by the Porkbun API. A record configured with only
  `key_data` could not be created and crashed the provider on refresh; `key_data` remains available alongside
  `ds_data`.
- resource/porkbun_dnssec_record: Stop sending `maxSigLife: 0` when `max_sig_life` is not set.
- resource/porkbun_nameservers: Fix `terraform destroy`, which always failed; destroying now restores Porkbun's default
  nameservers.
- resource/porkbun_nameservers: Changing `domain` now forces replacement instead of leaving the old domain configured.
- resource/porkbun_nameservers: Do not report a change when the registry returns the same nameservers in a different
  order.
- resource/porkbun_url_forward: Fix import, which always imported the root-domain forward regardless of the ID given.
- resource/porkbun_url_forward: Fix replacement on every apply when `subdomain` is omitted.
- resource/porkbun_url_forward: Fix the documented import ID format (`<domain>:<forward_id>`).
- data-source/porkbun_domains: Honour `include_labels = false`.
- provider: Report unexpected provider configuration errors instead of silently continuing with no API client.

## 1.3.3 (2026-04-26)

No user-facing changes (release workflow only).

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
