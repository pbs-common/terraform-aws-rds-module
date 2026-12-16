locals {
  name       = var.name != null ? var.name : var.product
  proxy_name = var.proxy_name != null ? var.proxy_name : local.name

  # SQL Server has no Aurora flavour, so it runs as a single DB instance instead of a cluster.
  is_sqlserver = startswith(var.engine, "sqlserver-")
  is_aurora    = !local.is_sqlserver

  cluster_identifier        = var.use_prefix ? null : local.name
  cluster_identifier_prefix = var.use_prefix ? "${local.name}-" : null

  vpc_id              = var.vpc_id != null ? var.vpc_id : data.aws_vpc.vpc[0].id
  private_subnets     = var.private_subnets != null ? var.private_subnets : data.aws_subnets.private_subnets[0].ids
  private_hosted_zone = var.create_dns ? data.aws_route53_zone.private_hosted_zone[0].zone_id : null
  # Passed through as-is. Leaving this null keeps the zones unmanaged, which is what an existing
  # cluster needs: the attribute forces replacement, so computing a zone set here would replace any
  # cluster that happens to sit elsewhere.
  availability_zones = var.availability_zones

  # Serverless v2 scaling belongs to the cluster, but whether it is wanted normally follows the
  # class of the instances the module creates. Callers whose instances are managed elsewhere have
  # to say so directly.
  serverless_scaling_enabled = var.serverless_scaling_enabled != null ? var.serverless_scaling_enabled : var.instance_class == "db.serverless"

  # RDS rejects a retention period or KMS key when Performance Insights is off, so these only
  # travel with an explicit enable.
  performance_insights_kms_key_id       = var.performance_insights_enabled == true ? var.performance_insights_kms_key_id : null
  performance_insights_retention_period = var.performance_insights_enabled == true ? var.performance_insights_retention_period : null

  cluster_performance_insights_kms_key_id       = var.cluster_performance_insights_enabled == true ? var.performance_insights_kms_key_id : null
  cluster_performance_insights_retention_period = var.cluster_performance_insights_enabled == true ? var.performance_insights_retention_period : null

  db_admin_password = var.db_admin_password != null ? var.db_admin_password : random_password.password.result

  proxy_username = var.proxy_username != null ? var.proxy_username : var.db_admin_username
  proxy_password = var.proxy_password != null ? var.proxy_password : local.db_admin_password

  engine_version = var.engine_version != null ? var.engine_version : data.aws_rds_engine_version.engine_version[0].version

  engine_major_minor = (
    var.engine == "aurora-mysql" ?
    regex("^([0-9]+\\.[0-9]+)", var.engine_version)[0] :
    regex("^([0-9]+)", var.engine_version)[0]
  )

  parameter_group_family = (
    var.engine == "aurora-mysql" ? "aurora-mysql${local.engine_major_minor}" :
    var.engine == "aurora-postgresql" ? "aurora-postgresql${local.engine_major_minor}" :
    var.engine == "aurora" ? "aurora5.6" :
    local.is_sqlserver ? "${var.engine}-${local.engine_major_minor}.0" : null
  )

  parameter_group_name_suffix = replace(local.parameter_group_family, ".", "-")
  proxy_engine_family         = var.engine == "aurora-postgresql" ? "POSTGRESQL" : "MYSQL"

  sg_id = var.use_proxy ? aws_security_group.proxy_sg[0].id : aws_security_group.sg.id

  create_reader_sg = var.use_proxy && var.create_reader_sg
  reader_sg_id     = local.create_reader_sg ? aws_security_group.proxy_reader_sg[0].id : local.sg_id

  db_identifier = local.is_sqlserver ? aws_db_instance.db[0].identifier : aws_rds_cluster.db[0].id
  # A DB instance's endpoint carries the port, so the CNAME has to target its address.
  db_endpoint = local.is_sqlserver ? aws_db_instance.db[0].address : aws_rds_cluster.db[0].endpoint

  dns_target = var.use_proxy ? aws_db_proxy.proxy[0].endpoint : local.db_endpoint
  reader_dns_target = (
    var.use_proxy ? aws_db_proxy_endpoint.reader[0].endpoint :
    local.is_aurora ? aws_rds_cluster.db[0].reader_endpoint : null
  )

  db_cluster_dns        = var.create_dns ? aws_route53_record.primary[0].fqdn : local.dns_target
  db_cluster_reader_dns = var.create_dns && local.is_aurora ? aws_route53_record.reader[0].fqdn : local.reader_dns_target

  # With neither a name nor a module-created group, fall back to the RDS default group by name.
  # Null would leave an existing cluster on its current group, as these attributes are computed.
  db_cluster_parameter_group_name = (
    local.is_sqlserver ? null :
    var.db_cluster_parameter_group_name != null ? var.db_cluster_parameter_group_name :
    var.create_db_cluster_parameter_group ? aws_rds_cluster_parameter_group.this[0].name :
    "default.${local.parameter_group_family}"
  )
  db_instance_parameter_group_name = (
    var.db_instance_parameter_group_name != null ? var.db_instance_parameter_group_name :
    var.create_db_instance_parameter_group ? aws_db_parameter_group.this[0].name :
    "default.${local.parameter_group_family}"
  )

  creator = "terraform"

  defaulted_tags = merge(
    var.tags,
    {
      Name                                      = local.name
      "${var.organization}:billing:product"     = var.product
      "${var.organization}:billing:owner"       = var.owner
      "${var.organization}:billing:environment" = var.environment
      creator                                   = local.creator
      repo                                      = var.repo
    }
  )

  tags = merge({ for k, v in local.defaulted_tags : k => v if lookup(data.aws_default_tags.common_tags.tags, k, "") != v })
}

data "aws_default_tags" "common_tags" {}
