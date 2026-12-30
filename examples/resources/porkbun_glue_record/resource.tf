variable "nameserver_ips" {
  description = "Public IPv4 or IPv6 addresses of ns1.example.com"
  type        = set(string)
}

resource "porkbun_glue_record" "example" {
  domain    = "example.com"
  subdomain = "ns1"
  ips       = var.nameserver_ips
}
