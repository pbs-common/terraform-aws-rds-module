resource "aws_db_instance" "db" {
  count = local.is_sqlserver ? 1 : 0

  identifier        = local.cluster_identifier
  identifier_prefix = local.cluster_identifier_prefix
  engine            = var.engine
  engine_version    = local.engine_version
  license_model     = var.license_model
  instance_class    = var.instance_class
  multi_az          = var.multi_az

  username = var.db_admin_username
  password = local.db_admin_password
  port     = var.port

  character_set_name = var.character_set_name
  timezone           = var.timezone

  allocated_storage     = var.allocated_storage
  max_allocated_storage = var.max_allocated_storage
  storage_type          = var.storage_type
  iops                  = var.iops
  storage_throughput    = var.storage_throughput
  storage_encrypted     = var.storage_encrypted
  kms_key_id            = var.kms_key_id

  db_subnet_group_name   = aws_db_subnet_group.subnet_group.id
  vpc_security_group_ids = concat([aws_security_group.sg.id], var.extra_security_group_ids)
  parameter_group_name   = local.db_instance_parameter_group_name
  option_group_name      = var.option_group_name

  apply_immediately          = var.apply_immediately
  auto_minor_version_upgrade = var.auto_minor_version_upgrade
  backup_retention_period    = var.backup_retention_period
  backup_window              = var.preferred_backup_window
  maintenance_window         = var.preferred_maintenance_window
  copy_tags_to_snapshot      = var.copy_tags_to_snapshot
  snapshot_identifier        = var.snapshot_identifier
  final_snapshot_identifier  = var.final_snapshot_identifier
  skip_final_snapshot        = var.skip_final_snapshot
  deletion_protection        = var.deletion_protection

  enabled_cloudwatch_logs_exports = var.enabled_cloudwatch_logs_exports

  database_insights_mode                = var.database_insights_mode
  performance_insights_enabled          = var.performance_insights_enabled
  performance_insights_kms_key_id       = local.performance_insights_kms_key_id
  performance_insights_retention_period = local.performance_insights_retention_period

  # As with the cluster, the password is only set at creation so an import doesn't rotate it.
  lifecycle {
    ignore_changes = [
      snapshot_identifier,
      password,
    ]

    precondition {
      condition     = var.database_insights_mode != "advanced" || (var.performance_insights_enabled == true && coalesce(var.performance_insights_retention_period, 0) >= 465)
      error_message = "database_insights_mode = \"advanced\" requires performance_insights_enabled = true and performance_insights_retention_period of at least 465."
    }
  }

  tags = local.tags
}
