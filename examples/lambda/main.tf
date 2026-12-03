locals {
  # Default port for the module's default engine (aurora-postgresql).
  db_port = 5432
}

module "lambda" {
  source = "github.com/pbs/terraform-aws-lambda-module?ref=2.0.0"

  handler  = "bootstrap"
  filename = "./artifacts/handler.zip"
  runtime  = "provided.al2023"

  architectures = ["arm64"]

  # The test handler uses none of the default extension layers (Lambda Insights,
  # Parameters and Secrets, AppConfig), so skip them all.
  layers = []

  add_vpc_config = true

  environment_vars = {
    "DB_HOST"          = module.rds.db_cluster_dns
    "DB_READONLY_HOST" = module.rds.db_cluster_reader_dns
    "DB_PORT"          = tostring(local.db_port)

    # These have to be non-sensitive because the Lambda module utilizes a for_each this variable.
    "DB_USER"     = nonsensitive(module.rds.db_admin_username)
    "DB_PASSWORD" = nonsensitive(module.rds.db_admin_password)
  }

  organization = var.organization
  environment  = var.environment
  product      = var.product
  repo         = var.repo
  owner        = var.owner
}

module "rds" {
  source = "../.."

  private_hosted_zone = var.private_hosted_zone

  use_proxy = true

  # Just to make testing easier
  deletion_protection = false
  skip_final_snapshot = true

  organization = var.organization
  environment  = var.environment
  product      = var.product
  repo         = var.repo
  owner        = var.owner
}

resource "aws_security_group_rule" "db_ingress_rule" {
  type                     = "ingress"
  from_port                = local.db_port
  to_port                  = local.db_port
  protocol                 = "tcp"
  source_security_group_id = module.lambda.sg
  security_group_id        = module.rds.sg_id
}
