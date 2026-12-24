resource "anthropic_external_storage" "archive" {
  cloud        = "aws"
  bucket_name  = "example-claude-data"
  region       = "us-east-1"
  account_id   = "123456789012"
  display_name = "Claude data archive"

  # Activation needs the bucket access set up first. Set false to register
  # now and activate in a later apply.
  activate = true
}
