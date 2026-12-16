module "rds" {
  source = "../.."

  private_hosted_zone = var.private_hosted_zone

  # Express is the cheapest edition to test with. Use sqlserver-se or sqlserver-ee with multi_az for production.
  engine            = "sqlserver-ex"
  engine_version    = "16.00"
  instance_class    = "db.t3.small"
  db_admin_username = "admin"

  # Just to make testing easier
  deletion_protection = false
  skip_final_snapshot = true

  organization = var.organization
  environment  = var.environment
  product      = var.product
  repo         = var.repo
  owner        = var.owner
}
