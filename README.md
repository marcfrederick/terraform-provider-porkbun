# Terraform Provider Porkbun

[![License](https://img.shields.io/github/license/mfacenet/terraform-provider-porkbun)](https://github.com/mfacenet/terraform-provider-porkbun/blob/main/LICENSE)
[![Tests](https://github.com/mfacenet/terraform-provider-porkbun/actions/workflows/test.yml/badge.svg)](https://github.com/mfacenet/terraform-provider-porkbun/actions/workflows/test.yml)
[![Latest Release](https://img.shields.io/github/v/release/mfacenet/terraform-provider-porkbun?include_prereleases)](https://github.com/mfacenet/terraform-provider-porkbun/releases)

This Terraform provider lets you automate the management of Porkbun domains, DNS records, and other related resources.

## About this fork

This is a fork of [marcfrederick/terraform-provider-porkbun](https://github.com/marcfrederick/terraform-provider-porkbun)
by Marc Frederick, published as `mfacenet/porkbun`. It exists to ship fixes and dependency updates while the upstream
project is not merging changes, including the fix for upstream issue
[#35](https://github.com/marcfrederick/terraform-provider-porkbun/issues/35) (DNS record creation failing with
`cannot unmarshal object into ... CreateRecordResponse.id`). See [CHANGELOG.md](CHANGELOG.md) for everything that changed
since upstream v1.3.3. The fixes were also offered upstream in
[marcfrederick/terraform-provider-porkbun#54](https://github.com/marcfrederick/terraform-provider-porkbun/pull/54).

The original work is © its authors and, like this fork, is licensed under the
[Mozilla Public License 2.0](LICENSE). This fork is not affiliated with or endorsed by the upstream author or by
Porkbun.

Fixes in this fork were developed with the assistance of an AI coding assistant (Claude Code).

### Migrating from `marcfrederick/porkbun`

The resource and data source schemas are compatible, so existing state can be moved to this provider:

1. Change the provider `source` to `mfacenet/porkbun` in `required_providers`.
2. Run `terraform state replace-provider registry.terraform.io/marcfrederick/porkbun registry.terraform.io/mfacenet/porkbun`.
3. Run `terraform init -upgrade`, then `terraform plan` and check that it shows no unexpected changes.

`porkbun_dnssec_record` now requires `ds_data`; see [CHANGELOG.md](CHANGELOG.md) for the other behaviour changes.

## Contributing

Contributions are welcome! If you have suggestions or improvements, please open an issue or a pull request.

### Requirements

- [Terraform](https://developer.hashicorp.com/terraform/downloads) >= 1.0
- [Go](https://golang.org/doc/install) >= 1.26

### Building the Provider

1. Clone the repository.
2. Navigate into the repository directory.
3. Build the provider using the Go `install` command:

```shell
go install
```

### Acceptance Testing

To run acceptance tests, you need:

- A valid Porkbun API key and secret
- A registered domain for testing

Set the required environment variables:

```bash
export PORKBUN_API_KEY="your_api_key"
export PORKBUN_SECRET_API_KEY="your_secret_api_key"
export PORKBUN_ACCTEST_DOMAIN="example.com"
```

Run the tests with:

```bash
make testacc
```

> ⚠️ During testing, the provider will create and destroy resources in the domain specified by `PORKBUN_ACCTEST_DOMAIN`.
> Use a test domain or a domain you can safely modify.

## Using the Provider Locally

To test the provider locally, configure Terraform to use your local build by adding the following to your
`~/.terraformrc` file.
Replace `<GOBIN>` with the actual path, which you can find by running `go env GOBIN`:

```hcl
provider_installation {
  dev_overrides {
    "registry.terraform.io/mfacenet/porkbun" = "<GOBIN>"
  }
  direct {}
}
```

Then, create a new Terraform configuration file (e.g., `main.tf`) with the following:

```hcl
terraform {
  required_providers {
    porkbun = {
      source  = "mfacenet/porkbun"
      version = ">= 1.4.0"
    }
  }
}

provider "porkbun" {}
```

## Related Projects

Other existing Terraform providers for Porkbun support different subsets of the API.
Here are some of them:

- [cullenmcdermott/porkbun](https://registry.terraform.io/providers/cullenmcdermott/porkbun)
  - `porkbun_dns_record` (Resource)
- [kyswtn/porkbun](https://registry.terraform.io/providers/kyswtn/porkbun)
  - `porkbun_dns_record` (Resource)
  - `porkbun_nameservers` (Resource)
  - `porkbun_nameservers` (Data Source)
- [developing-today-forks/porkbun](https://registry.terraform.io/providers/developing-today-forks/porkbun)
  - `porkbun_dns_record` (Resource)
- [jianyuan/porkbun](https://registry.terraform.io/providers/jianyuan/porkbun)
  - `porkbun_dns_record` (Resource)
  - `porkbun_domain_nameservers` (Resource)
  - `porkbun_dns_record` (Data Source)
  - `porkbun_dns_records` (Data Source)
  - `porkbun_domain_nameservers` (Data Source)
  - `porkbun_domains` (Data Source)
- [flooopro/porkbun](https://registry.terraform.io/providers/flooopro/porkbun)
  - `porkbun_dns_record` (Resource)
  - `porkbun_dnssec_record` (Resource)
  - `porkbun_domain_nameservers` (Resource)
  - `porkbun_glue_record` (Resource)
  - `porkbun_dns_records` (Data Source)
  - `porkbun_domains` (Data Source)

## Acknowledgements

- [tuzzmaniandevil](https://github.com/tuzzmaniandevil) for the [Porkbun API client](https://github.com/tuzzmaniandevil/porkbun-go).
- [HashiCorp](https://www.hashicorp.com) for
  the [Terraform Plugin Framework](https://github.com/hashicorp/terraform-plugin-framework)
  and [Terraform Provider Development Guide](https://developer.hashicorp.com/terraform/tutorials/providers-plugin-framework/providers-plugin-framework-provider).
