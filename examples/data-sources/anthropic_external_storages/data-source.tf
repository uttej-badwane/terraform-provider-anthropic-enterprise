data "anthropic_external_storages" "all" {}

output "unhealthy" {
  value = [for s in data.anthropic_external_storages.all.storages : s.bucket_name if s.healthy == false]
}
