# PBS TF RDS Module

## Installation

### Using the Repo Source

Use this URL for the source of the module. See the usage examples below for more details.

```hcl
github.com/pbs/terraform-aws-rds-module?ref=x.y.z
```

### Alternative Installation Methods

More information can be found on these install methods and more in [the documentation here](./docs/general/install).

## Usage

This module provisions a basic Aurora RDS cluster, or a single RDS for SQL Server DB instance (see [SQL Server](#sql-server)).

When the RDS cluster is created, a sensitive output variable `db_admin_password` is present that can be used to connect to the database as the user specified by `db_admin_user` (it's `admin` by default). It is highly recommended that this password be rotated out as quickly as possible after provisioning the database, and that the value is not stored or used afterwards. Use this admin user to create a new database user with restricted permissions to a single database for application connectivity.

This module also assumes that connections are established through a private DNS record stored in the output variable `db_cluster_dns`. This makes it so that adjustments to the database can be made in a fashion that is transparent to application configurations. If you would like to disable this functionality, pass in `false` to the `create_dns` variable.

Using the `use_proxy` variable will also provision an RDS proxy that can be used to proxy connections to the database. This is useful for applications that might spawn many short lived connections to the database. The proxy will pool those connections, protecting the cluster.

Integrate this module like so:

```hcl
module "rds" {
  source = "github.com/pbs/terraform-aws-rds-module?ref=x.y.z"

  # Required Parameters
  private_hosted_zone = "example.local"

  # Tagging Parameters
  organization = var.organization
  environment  = var.environment
  product      = var.product
  repo         = var.repo

  # Optional Parameters
}
```

### SQL Server

SQL Server has no Aurora flavour, so setting `engine` to `sqlserver-ee`, `sqlserver-se`, `sqlserver-ex` or `sqlserver-web` makes the module create one `aws_db_instance` instead of a cluster. The subnet group, security group, parameter group, DNS record and admin password work as they do for Aurora.

```hcl
module "rds" {
  source = "github.com/pbs/terraform-aws-rds-module?ref=x.y.z"

  private_hosted_zone = "example.local"

  engine         = "sqlserver-se"
  engine_version = "16.00" # SQL Server 2022, latest minor
  instance_class = "db.m6i.large"
  multi_az       = true

  # Tagging Parameters
  # ...
}
```

- `engine_version` and `instance_class` must be set: the PostgreSQL version and `db.serverless` defaults don't apply to SQL Server. A major version such as `16.00` lets RDS pick the minor version.
- Storage is set with `allocated_storage` (default 20 GiB), `max_allocated_storage` for storage autoscaling, `storage_type` (default `gp3`), `iops` and `storage_throughput`.
- `multi_az` adds a synchronous standby (SE and EE only). There are no readers, so `db_cluster_reader_dns` and `cluster_parameter_group_name` are null.
- `license_model`, `option_group_name` (e.g. for `SQLSERVER_BACKUP_RESTORE`), `character_set_name` (server collation) and `timezone` are SQL Server only.
- `enabled_cloudwatch_logs_exports` accepts `agent` and `error`.
- The Aurora-only inputs `reader_count`, `create_writer`, `engine_mode`, `availability_zones`, the serverless scaling inputs, `cluster_performance_insights_enabled` and the cluster parameter group inputs are ignored. `use_proxy` and `autoscaling_enabled` are rejected.

> :warning: `character_set_name` and `timezone` can only be set when the instance is created. Changing either one replaces the instance.

See [the SQL Server example](/examples/sqlserver).

### Instances

By default the module creates one writer and one reader. `reader_count` controls the readers; `create_writer = false` drops the writer, for a cluster whose instances are managed elsewhere or a Serverless v2 cluster that has none of its own.

Serverless v2 scaling normally follows `instance_class == "db.serverless"`, which is correct whenever the module creates the instances. When it does not — `create_writer = false` with `reader_count = 0` — say so directly with `serverless_scaling_enabled`. See [the no-instances example](/examples/no-instances).

Performance Insights is off unless asked for: set `performance_insights_enabled`, optionally with `performance_insights_kms_key_id` and `performance_insights_retention_period` (7, 731, or a multiple of 31). Leaving `performance_insights_enabled` null leaves the setting unmanaged, so existing instances keep what they have.

`performance_insights_enabled` only reaches the instances the module creates. Readers added by Aurora auto scaling (`autoscaling_enabled` or an external `aws_appautoscaling_target`) are created outside Terraform and never get it. To cover them, set `cluster_performance_insights_enabled = true` (with `database_insights_mode = "standard"` or `"advanced"`) so every instance inherits the cluster setting. The same KMS key and retention inputs apply. Advanced mode needs a retention of at least 465 days.

> :warning: `cluster_performance_insights_enabled` is not computed, so leaving it null turns cluster-level Performance Insights off on a cluster that already has it.

### Encryption

`storage_encrypted` is on by default using the AWS managed `aws/rds` key. Pass `kms_key_id` to use a customer managed key.

> :warning: `kms_key_id` forces replacement. A cluster already encrypted with a customer managed key must be given that key's ARN for Terraform to manage the setting — omitting it leaves the key in place but unmanaged, and any cluster created fresh without it silently falls back to `aws/rds`.

### Logging

`enabled_cloudwatch_logs_exports` selects the log types sent to CloudWatch Logs — `audit`, `error`, `general`, `slowquery` for `aurora-mysql`, `postgresql` for `aurora-postgresql`.

> :warning: This attribute is not computed, so leaving it null **removes** exports from a cluster that already has them. A cluster already exporting logs must list them here, or its log exports will be switched off.

### Master password

The master password is set once, when the cluster is created — from `db_admin_password`, or a generated password when that is null — and exposed as the `db_admin_password` output. Changes to it are ignored afterwards, so neither changing `db_admin_password` nor importing an existing cluster rotates the live password.

> :warning: For an imported cluster, and for any cluster whose password was rotated outside Terraform, the `db_admin_password` output is not the live password. Rotate the master password with the AWS console or CLI.

### Adopting an existing cluster

An existing cluster often has settings the module would otherwise replace:

- `db_instance_parameter_group_name` attaches an existing instance parameter group (e.g. `default.aurora-postgresql16`) instead of the module's own. The module still creates its group, unattached, unless `create_db_instance_parameter_group` is false. `db_cluster_parameter_group_name` and `create_db_cluster_parameter_group` do the same for the cluster parameter group. With a creation flag off and no name given, the RDS default group, `default.<family>`, is attached.
- `extra_security_group_ids` attaches more security groups alongside the module's. A cluster that already has other groups must list them here, or they are detached.

> :warning: Turning off `create_db_cluster_parameter_group` or `create_db_instance_parameter_group` on an existing cluster deletes the module's group in the same apply that moves the cluster or instances off it. RDS rejects the deletion while the group is still attached, and with `apply_immediately` false the move can wait for the maintenance window. Set `apply_immediately` to true for that apply, or move to the new group first by setting the name in one apply and turning off creation in the next.

### Availability zones

`availability_zones` is null by default, which leaves the zones unmanaged: AWS places a new cluster itself, and an existing cluster keeps the zones it already has.

> :warning: The attribute forces replacement. Only set it when creating a cluster whose zones you need to pin, and never to a set that differs from a live cluster's.

## Adding This Version of the Module

If this repo is added as a subtree, then the version of the module should be close to the version shown here:

`x.y.z`

Note, however that subtrees can be altered as desired within repositories.

Further documentation on usage can be found [here](./docs).

Below is automatically generated documentation on this Terraform module using [terraform-docs][terraform-docs]

---

[terraform-docs]: https://github.com/terraform-docs/terraform-docs

## Requirements

| Name | Version |
|------|---------|
| <a name="requirement_terraform"></a> [terraform](#requirement\_terraform) | >= 1.13.0 |
| <a name="requirement_aws"></a> [aws](#requirement\_aws) | >= 6.0.0 |
| <a name="requirement_random"></a> [random](#requirement\_random) | >= 3.1.0 |

## Providers

| Name | Version |
|------|---------|
| <a name="provider_aws"></a> [aws](#provider\_aws) | 6.75.0 |
| <a name="provider_random"></a> [random](#provider\_random) | 3.9.1 |

## Modules

No modules.

## Resources

| Name | Type |
|------|------|
| [aws_appautoscaling_policy.replicas](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/appautoscaling_policy) | resource |
| [aws_appautoscaling_target.replicas](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/appautoscaling_target) | resource |
| [aws_db_instance.db](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_instance) | resource |
| [aws_db_parameter_group.this](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_parameter_group) | resource |
| [aws_db_proxy.proxy](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_proxy) | resource |
| [aws_db_proxy_default_target_group.default_target_group](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_proxy_default_target_group) | resource |
| [aws_db_proxy_endpoint.reader](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_proxy_endpoint) | resource |
| [aws_db_proxy_target.target](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_proxy_target) | resource |
| [aws_db_subnet_group.subnet_group](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/db_subnet_group) | resource |
| [aws_iam_role.proxy_role](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/iam_role) | resource |
| [aws_iam_role_policy.proxy_policy](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/iam_role_policy) | resource |
| [aws_rds_cluster.db](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/rds_cluster) | resource |
| [aws_rds_cluster_instance.reader](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/rds_cluster_instance) | resource |
| [aws_rds_cluster_instance.writer](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/rds_cluster_instance) | resource |
| [aws_rds_cluster_parameter_group.this](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/rds_cluster_parameter_group) | resource |
| [aws_route53_record.primary](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/route53_record) | resource |
| [aws_route53_record.reader](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/route53_record) | resource |
| [aws_secretsmanager_secret.proxy_secret](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/secretsmanager_secret) | resource |
| [aws_secretsmanager_secret_version.proxy_secret_version](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/secretsmanager_secret_version) | resource |
| [aws_security_group.proxy_reader_sg](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group) | resource |
| [aws_security_group.proxy_sg](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group) | resource |
| [aws_security_group.sg](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group) | resource |
| [aws_security_group_rule.egress](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group_rule) | resource |
| [aws_security_group_rule.ingress](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group_rule) | resource |
| [aws_security_group_rule.proxy_egress](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group_rule) | resource |
| [aws_security_group_rule.proxy_reader_egress](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group_rule) | resource |
| [aws_security_group_rule.proxy_reader_to_db](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group_rule) | resource |
| [aws_security_group_rule.proxy_to_db](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group_rule) | resource |
| [random_password.password](https://registry.terraform.io/providers/hashicorp/random/latest/docs/resources/password) | resource |
| [aws_default_tags.common_tags](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/default_tags) | data source |
| [aws_iam_policy_document.proxy_policy](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/iam_policy_document) | data source |
| [aws_kms_key.proxy_kms_key](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/kms_key) | data source |
| [aws_rds_engine_version.engine_version](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/rds_engine_version) | data source |
| [aws_region.current](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/region) | data source |
| [aws_route53_zone.private_hosted_zone](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/route53_zone) | data source |
| [aws_subnets.private_subnets](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/subnets) | data source |
| [aws_vpc.vpc](https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/vpc) | data source |

## Inputs

| Name | Description | Type | Default | Required |
|------|-------------|------|---------|:--------:|
| <a name="input_environment"></a> [environment](#input\_environment) | Environment (sharedtools, dev, staging, qa, prod) | `string` | n/a | yes |
| <a name="input_organization"></a> [organization](#input\_organization) | Organization using this module. Used to prefix tags so that they are easily identified as being from your organization | `string` | n/a | yes |
| <a name="input_owner"></a> [owner](#input\_owner) | Tag used to group resources according to product | `string` | n/a | yes |
| <a name="input_product"></a> [product](#input\_product) | Tag used to group resources according to product | `string` | n/a | yes |
| <a name="input_repo"></a> [repo](#input\_repo) | Tag used to point to the repo using this module | `string` | n/a | yes |
| <a name="input_allocated_storage"></a> [allocated\_storage](#input\_allocated\_storage) | (optional) Storage in GiB allocated to a SQL Server DB instance. Ignored for Aurora, whose storage grows automatically. | `number` | `20` | no |
| <a name="input_apply_immediately"></a> [apply\_immediately](#input\_apply\_immediately) | Apply changes immediately. If false, will apply updates during the next maintenance window. | `bool` | `false` | no |
| <a name="input_auto_minor_version_upgrade"></a> [auto\_minor\_version\_upgrade](#input\_auto\_minor\_version\_upgrade) | Whether to enable auto minor version upgrade for DB instances. | `bool` | `true` | no |
| <a name="input_autoscaling_enabled"></a> [autoscaling\_enabled](#input\_autoscaling\_enabled) | Whether to enable Application Auto Scaling for RDS reader replicas. Aurora only. | `bool` | `false` | no |
| <a name="input_autoscaling_max_capacity"></a> [autoscaling\_max\_capacity](#input\_autoscaling\_max\_capacity) | Maximum number of reader replicas for autoscaling. | `number` | `2` | no |
| <a name="input_autoscaling_metric_type"></a> [autoscaling\_metric\_type](#input\_autoscaling\_metric\_type) | Predefined metric to scale on. Valid values: "cpu" (RDSReaderAverageCPUUtilization) or "connections" (RDSReaderAverageDatabaseConnectionsUtilization). | `string` | `"cpu"` | no |
| <a name="input_autoscaling_min_capacity"></a> [autoscaling\_min\_capacity](#input\_autoscaling\_min\_capacity) | Minimum number of reader replicas for autoscaling. | `number` | `1` | no |
| <a name="input_autoscaling_scale_in_cooldown"></a> [autoscaling\_scale\_in\_cooldown](#input\_autoscaling\_scale\_in\_cooldown) | Cooldown period in seconds before allowing a scale-in activity. | `number` | `600` | no |
| <a name="input_autoscaling_scale_out_cooldown"></a> [autoscaling\_scale\_out\_cooldown](#input\_autoscaling\_scale\_out\_cooldown) | Cooldown period in seconds before allowing a scale-out activity. | `number` | `60` | no |
| <a name="input_autoscaling_target_value"></a> [autoscaling\_target\_value](#input\_autoscaling\_target\_value) | Target value for the autoscaling metric. For "cpu", this is a percentage (e.g. 50). For "connections", this is a percentage of max connections (e.g. 70). | `number` | `50` | no |
| <a name="input_availability_zones"></a> [availability\_zones](#input\_availability\_zones) | Availability zones to be used by this RDS cluster. When null the zones are left unmanaged: AWS places a new cluster itself, and an existing cluster keeps the zones it already has. Setting this on a cluster that already exists in different zones replaces it, so leave it null unless you are creating a cluster and need to pin its zones. | `list(string)` | `null` | no |
| <a name="input_backup_retention_period"></a> [backup\_retention\_period](#input\_backup\_retention\_period) | Backup retention period | `number` | `7` | no |
| <a name="input_character_set_name"></a> [character\_set\_name](#input\_character\_set\_name) | (optional) Server collation for a SQL Server DB instance, e.g. `SQL_Latin1_General_CP1_CI_AS`. Can only be set at creation: changing it replaces the instance. Ignored for Aurora. | `string` | `null` | no |
| <a name="input_cluster_performance_insights_enabled"></a> [cluster\_performance\_insights\_enabled](#input\_cluster\_performance\_insights\_enabled) | (optional) Enable Performance Insights at the cluster level. Every instance inherits it, including readers that Aurora auto scaling adds outside Terraform. Uses `performance_insights_kms_key_id` and `performance_insights_retention_period`. Unlike the instance setting this attribute is not computed, so null turns cluster-level Performance Insights off on a cluster that has it. | `bool` | `null` | no |
| <a name="input_copy_tags_to_snapshot"></a> [copy\_tags\_to\_snapshot](#input\_copy\_tags\_to\_snapshot) | Whether to copy tags to snapshots | `bool` | `true` | no |
| <a name="input_create_db_cluster_parameter_group"></a> [create\_db\_cluster\_parameter\_group](#input\_create\_db\_cluster\_parameter\_group) | (optional) Create the module's cluster parameter group. Set to false when `db_cluster_parameter_group_name` names a group managed elsewhere, so the module doesn't create one that goes unattached. When false and no name is given, the cluster is attached to the RDS default group, `default.<family>`. RDS rejects deleting the module's group while it is still attached, so on an existing cluster set `apply_immediately` to true for this change, or move to the new group in an earlier apply. See the README. | `bool` | `true` | no |
| <a name="input_create_db_instance_parameter_group"></a> [create\_db\_instance\_parameter\_group](#input\_create\_db\_instance\_parameter\_group) | (optional) Create the module's instance parameter group. Set to false when `db_instance_parameter_group_name` names a group managed elsewhere, or when the module creates no instances. When false and no name is given, the instances are attached to the RDS default group, `default.<family>`. RDS rejects deleting the module's group while it is still attached, so on an existing cluster set `apply_immediately` to true for this change, or move to the new group in an earlier apply. See the README. | `bool` | `true` | no |
| <a name="input_create_dns"></a> [create\_dns](#input\_create\_dns) | Whether to create a DNS record | `bool` | `true` | no |
| <a name="input_create_reader_sg"></a> [create\_reader\_sg](#input\_create\_reader\_sg) | Create a separate security group for the RDS proxy reader endpoint, returned as `reader_sg_id`. Requires `use_proxy`. If false, the reader endpoint shares the proxy security group and `reader_sg_id` equals `sg_id`. Enabling this on an existing proxy moves the reader endpoint to the new group, so clients must be granted access to it. | `bool` | `false` | no |
| <a name="input_create_writer"></a> [create\_writer](#input\_create\_writer) | (optional) Create a writer instance in the cluster. Set to false to manage a cluster whose instances are managed elsewhere, or an Aurora Serverless v2 cluster that has no instances of its own. A cluster with no writer and `reader_count = 0` has no instances and cannot serve traffic. | `bool` | `true` | no |
| <a name="input_database_insights_mode"></a> [database\_insights\_mode](#input\_database\_insights\_mode) | (optional) Database Insights mode for the cluster: `standard` or `advanced`. `advanced` requires `cluster_performance_insights_enabled = true` and a `performance_insights_retention_period` of at least 465. When null the mode is left unmanaged. | `string` | `null` | no |
| <a name="input_db_admin_password"></a> [db\_admin\_password](#input\_db\_admin\_password) | Admin password for the DB. Only used when the cluster is created: later changes to it are ignored, so it cannot rotate the password of an existing or imported cluster. | `string` | `null` | no |
| <a name="input_db_admin_username"></a> [db\_admin\_username](#input\_db\_admin\_username) | Admin username for the DB | `string` | `"root"` | no |
| <a name="input_db_cluster_parameter_group_description"></a> [db\_cluster\_parameter\_group\_description](#input\_db\_cluster\_parameter\_group\_description) | Description for the RDS cluster parameter group. Defaults to a generated value. | `string` | `null` | no |
| <a name="input_db_cluster_parameter_group_name"></a> [db\_cluster\_parameter\_group\_name](#input\_db\_cluster\_parameter\_group\_name) | DB cluster parameter group name | `string` | `null` | no |
| <a name="input_db_cluster_parameter_group_resource_name"></a> [db\_cluster\_parameter\_group\_resource\_name](#input\_db\_cluster\_parameter\_group\_resource\_name) | Name of the aws\_rds\_cluster\_parameter\_group resource. Defaults to a generated value. | `string` | `null` | no |
| <a name="input_db_cluster_parameters"></a> [db\_cluster\_parameters](#input\_db\_cluster\_parameters) | Optional key-value map of parameters to override for the cluster parameter group | `map(any)` | `{}` | no |
| <a name="input_db_instance_parameter_group_description"></a> [db\_instance\_parameter\_group\_description](#input\_db\_instance\_parameter\_group\_description) | Description for the RDS instance parameter group. Defaults to a generated value. | `string` | `null` | no |
| <a name="input_db_instance_parameter_group_name"></a> [db\_instance\_parameter\_group\_name](#input\_db\_instance\_parameter\_group\_name) | (optional) Name of an existing DB parameter group to attach to the instances instead of the one the module creates, e.g. `default.aurora-postgresql16`. The module's own group is still created, but left unattached, unless `create_db_instance_parameter_group` is false. | `string` | `null` | no |
| <a name="input_db_instance_parameter_group_resource_name"></a> [db\_instance\_parameter\_group\_resource\_name](#input\_db\_instance\_parameter\_group\_resource\_name) | Name of the aws\_db\_parameter\_group resource. Defaults to a generated value. | `string` | `null` | no |
| <a name="input_db_instance_parameters"></a> [db\_instance\_parameters](#input\_db\_instance\_parameters) | Optional key-value map of parameters to override for the instance parameter group | `map(any)` | `{}` | no |
| <a name="input_deletion_protection"></a> [deletion\_protection](#input\_deletion\_protection) | Deletion protection | `bool` | `true` | no |
| <a name="input_dns_ttl"></a> [dns\_ttl](#input\_dns\_ttl) | TTL for DNS record | `number` | `300` | no |
| <a name="input_egress_cidr_blocks"></a> [egress\_cidr\_blocks](#input\_egress\_cidr\_blocks) | List of CIDR blocks to assign to the egress rule of the security group. If null, `egress_security_group_ids` must be used. | `list(string)` | <pre>[<br/>  "10.0.0.0/8"<br/>]</pre> | no |
| <a name="input_egress_source_sg_id"></a> [egress\_source\_sg\_id](#input\_egress\_source\_sg\_id) | List of security group ID to assign to the egress rule of the security group. If null, `egress_cidr_blocks` must be used. | `string` | `null` | no |
| <a name="input_enabled_cloudwatch_logs_exports"></a> [enabled\_cloudwatch\_logs\_exports](#input\_enabled\_cloudwatch\_logs\_exports) | (optional) Log types to export to CloudWatch Logs. For `aurora-mysql`: audit, error, general, slowquery. For `aurora-postgresql`: postgresql. For SQL Server: agent, error. When null no exports are configured — note that this removes any exports an existing cluster has, so a cluster already exporting logs must list them here. | `list(string)` | `null` | no |
| <a name="input_engine"></a> [engine](#input\_engine) | Engine to use for the DB. Aurora engines create a cluster; `sqlserver-ee`, `sqlserver-se`, `sqlserver-ex` and `sqlserver-web` create a single RDS DB instance, since SQL Server has no Aurora flavour. | `string` | `"aurora-postgresql"` | no |
| <a name="input_engine_mode"></a> [engine\_mode](#input\_engine\_mode) | Engine mode of the RDS cluster | `string` | `"provisioned"` | no |
| <a name="input_engine_preferred_versions"></a> [engine\_preferred\_versions](#input\_engine\_preferred\_versions) | Engine preferred versions of the RDS cluster | `list(string)` | <pre>[<br/>  "17.5"<br/>]</pre> | no |
| <a name="input_engine_version"></a> [engine\_version](#input\_engine\_version) | Engine version of the RDS cluster | `string` | `"17.5"` | no |
| <a name="input_extra_security_group_ids"></a> [extra\_security\_group\_ids](#input\_extra\_security\_group\_ids) | (optional) Additional security group IDs to attach to the cluster alongside the one the module creates. A cluster that already has other groups attached must list them here, or they are detached. | `list(string)` | `[]` | no |
| <a name="input_final_snapshot_identifier"></a> [final\_snapshot\_identifier](#input\_final\_snapshot\_identifier) | Final snapshot identifier | `string` | `null` | no |
| <a name="input_ingress_rules"></a> [ingress\_rules](#input\_ingress\_rules) | List of ingress rules to create on the DB security group. Each rule supports: description, from\_port, to\_port, protocol, cidr\_blocks (list), source\_security\_group\_id. | <pre>list(object({<br/>    description              = optional(string, "")<br/>    from_port                = number<br/>    to_port                  = number<br/>    protocol                 = optional(string, "tcp")<br/>    cidr_blocks              = optional(list(string), [])<br/>    source_security_group_id = optional(string, null)<br/>  }))</pre> | `[]` | no |
| <a name="input_instance_class"></a> [instance\_class](#input\_instance\_class) | Instance class. SQL Server has no serverless option, so it needs a provisioned class such as `db.m6i.large`. | `string` | `"db.serverless"` | no |
| <a name="input_instance_copy_tags_to_snapshot"></a> [instance\_copy\_tags\_to\_snapshot](#input\_instance\_copy\_tags\_to\_snapshot) | Whether to copy tags to snapshots for DB instances. | `bool` | `true` | no |
| <a name="input_iops"></a> [iops](#input\_iops) | (optional) Provisioned IOPS for a SQL Server DB instance. Required for io1 and io2; for gp3 it can only be set from 400 GiB of storage. Ignored for Aurora. | `number` | `null` | no |
| <a name="input_kms_key_id"></a> [kms\_key\_id](#input\_kms\_key\_id) | (optional) ARN of the KMS key used to encrypt the cluster's storage. When null the cluster uses the AWS managed `aws/rds` key. Changing this on an existing cluster replaces it, so a cluster already encrypted with a customer managed key must be given that key's ARN here for Terraform to manage the setting rather than leave it unmanaged. | `string` | `null` | no |
| <a name="input_license_model"></a> [license\_model](#input\_license\_model) | (optional) License model for a SQL Server DB instance, e.g. `license-included`. When null RDS picks the engine's default. Ignored for Aurora. | `string` | `null` | no |
| <a name="input_max_allocated_storage"></a> [max\_allocated\_storage](#input\_max\_allocated\_storage) | (optional) Upper limit in GiB for storage autoscaling on a SQL Server DB instance. When null storage autoscaling is off. Ignored for Aurora. | `number` | `null` | no |
| <a name="input_max_capacity"></a> [max\_capacity](#input\_max\_capacity) | Maximum capacity for the cluster | `number` | `8` | no |
| <a name="input_min_capacity"></a> [min\_capacity](#input\_min\_capacity) | Minimum capacity for the cluster | `number` | `0.5` | no |
| <a name="input_multi_az"></a> [multi\_az](#input\_multi\_az) | (optional) Run a SQL Server DB instance as Multi-AZ, with a synchronous standby in another zone. Supported for `sqlserver-ee` and `sqlserver-se` only. Aurora clusters get high availability from reader instances instead. | `bool` | `false` | no |
| <a name="input_name"></a> [name](#input\_name) | Name of the RDS Module. If null, will default to product. | `string` | `null` | no |
| <a name="input_option_group_name"></a> [option\_group\_name](#input\_option\_group\_name) | (optional) Name of an option group to attach to a SQL Server DB instance, e.g. one with SQLSERVER\_BACKUP\_RESTORE for native backups. When null the engine's default option group is used. Ignored for Aurora. | `string` | `null` | no |
| <a name="input_performance_insights_enabled"></a> [performance\_insights\_enabled](#input\_performance\_insights\_enabled) | (optional) Enable Performance Insights on the cluster's instances. When null the setting is left unmanaged, so instances keep whatever they already have and new ones take the AWS default. | `bool` | `null` | no |
| <a name="input_performance_insights_kms_key_id"></a> [performance\_insights\_kms\_key\_id](#input\_performance\_insights\_kms\_key\_id) | (optional) ARN of the KMS key used to encrypt Performance Insights data. Only used when `performance_insights_enabled` is true. | `string` | `null` | no |
| <a name="input_performance_insights_retention_period"></a> [performance\_insights\_retention\_period](#input\_performance\_insights\_retention\_period) | (optional) Days to retain Performance Insights data. Valid values are 7, 731, or any multiple of 31 up to 731. Only used when `performance_insights_enabled` is true. | `number` | `null` | no |
| <a name="input_port"></a> [port](#input\_port) | Port for the DB | `number` | `null` | no |
| <a name="input_preferred_backup_window"></a> [preferred\_backup\_window](#input\_preferred\_backup\_window) | Preferred backup window | `string` | `"04:00-04:30"` | no |
| <a name="input_preferred_maintenance_window"></a> [preferred\_maintenance\_window](#input\_preferred\_maintenance\_window) | Preferred maintenance window | `string` | `"sun:05:00-sun:06:00"` | no |
| <a name="input_private_hosted_zone"></a> [private\_hosted\_zone](#input\_private\_hosted\_zone) | Private hosted zone for account | `string` | `null` | no |
| <a name="input_private_subnets"></a> [private\_subnets](#input\_private\_subnets) | Private subnets | `list(string)` | `null` | no |
| <a name="input_proxy_debug_logging"></a> [proxy\_debug\_logging](#input\_proxy\_debug\_logging) | Enable debug logging for RDS proxy | `bool` | `false` | no |
| <a name="input_proxy_iam_auth"></a> [proxy\_iam\_auth](#input\_proxy\_iam\_auth) | Enable IAM authentication for RDS proxy | `string` | `"DISABLED"` | no |
| <a name="input_proxy_idle_client_timeout"></a> [proxy\_idle\_client\_timeout](#input\_proxy\_idle\_client\_timeout) | Idle client timeout for RDS proxy | `number` | `1800` | no |
| <a name="input_proxy_kms_key_id"></a> [proxy\_kms\_key\_id](#input\_proxy\_kms\_key\_id) | KMS key ID for RDS proxy. By default, uses the alias for the account's default KMS key for Secrets Manager. | `string` | `"alias/aws/secretsmanager"` | no |
| <a name="input_proxy_name"></a> [proxy\_name](#input\_proxy\_name) | Name of the RDS proxy. If null, will default to `local.name`. | `string` | `null` | no |
| <a name="input_proxy_password"></a> [proxy\_password](#input\_proxy\_password) | Password for RDS proxy | `string` | `null` | no |
| <a name="input_proxy_require_tls"></a> [proxy\_require\_tls](#input\_proxy\_require\_tls) | Require TLS for RDS proxy | `bool` | `false` | no |
| <a name="input_proxy_username"></a> [proxy\_username](#input\_proxy\_username) | Username for RDS proxy | `string` | `null` | no |
| <a name="input_reader_count"></a> [reader\_count](#input\_reader\_count) | Number of reader instances to provision. Aurora only: ignored for SQL Server. | `number` | `1` | no |
| <a name="input_reader_identifier"></a> [reader\_identifier](#input\_reader\_identifier) | Exact identifier for the reader instance. Overrides reader\_identifier\_prefix. Use to pin an existing AWS resource name. | `string` | `null` | no |
| <a name="input_reader_identifier_prefix"></a> [reader\_identifier\_prefix](#input\_reader\_identifier\_prefix) | Prefix for reader instance identifiers. Reader names become prefix+(index+1). If null, defaults to a generated pattern. | `string` | `null` | no |
| <a name="input_seconds_until_auto_pause"></a> [seconds\_until\_auto\_pause](#input\_seconds\_until\_auto\_pause) | (Optional) Time, in seconds, before an Aurora DB cluster in provisioned DB engine mode is paused. Valid values are 300 through 86400 | `number` | `300` | no |
| <a name="input_serverless_scaling_enabled"></a> [serverless\_scaling\_enabled](#input\_serverless\_scaling\_enabled) | (optional) Configure Serverless v2 scaling on the cluster. When null this follows `instance_class == "db.serverless"`, which is the right answer whenever the module creates the cluster's instances. Set it explicitly when it is not — a cluster with `create_writer = false` still needs a scaling configuration if its instances are serverless. | `bool` | `null` | no |
| <a name="input_sg_description"></a> [sg\_description](#input\_sg\_description) | Description for the DB security group. Defaults to a generated value. | `string` | `null` | no |
| <a name="input_sg_name"></a> [sg\_name](#input\_sg\_name) | Explicit name for the DB security group. If set, overrides name\_prefix. | `string` | `null` | no |
| <a name="input_skip_final_snapshot"></a> [skip\_final\_snapshot](#input\_skip\_final\_snapshot) | Skip final snapshot | `bool` | `false` | no |
| <a name="input_snapshot_identifier"></a> [snapshot\_identifier](#input\_snapshot\_identifier) | Snapshot identifier | `string` | `null` | no |
| <a name="input_storage_encrypted"></a> [storage\_encrypted](#input\_storage\_encrypted) | Whether to enable storage encryption for the RDS cluster | `bool` | `true` | no |
| <a name="input_storage_throughput"></a> [storage\_throughput](#input\_storage\_throughput) | (optional) Storage throughput in MiBps for a gp3 SQL Server DB instance. Like `iops`, it can only be set from 400 GiB of storage. Ignored for Aurora. | `number` | `null` | no |
| <a name="input_storage_type"></a> [storage\_type](#input\_storage\_type) | (optional) Storage type for a SQL Server DB instance: gp2, gp3, io1 or io2. Ignored for Aurora. | `string` | `"gp3"` | no |
| <a name="input_subnet_group_name"></a> [subnet\_group\_name](#input\_subnet\_group\_name) | Explicit name for the DB subnet group. If set, overrides name\_prefix. | `string` | `null` | no |
| <a name="input_tags"></a> [tags](#input\_tags) | Extra tags | `map(string)` | `{}` | no |
| <a name="input_timezone"></a> [timezone](#input\_timezone) | (optional) Time zone of a SQL Server DB instance, e.g. `Eastern Standard Time`. Can only be set at creation: changing it replaces the instance. When null the instance runs in UTC. Ignored for Aurora. | `string` | `null` | no |
| <a name="input_use_prefix"></a> [use\_prefix](#input\_use\_prefix) | Create bucket with prefix instead of explicit name | `bool` | `true` | no |
| <a name="input_use_proxy"></a> [use\_proxy](#input\_use\_proxy) | Use RDS proxy. Aurora only. | `bool` | `false` | no |
| <a name="input_vpc_id"></a> [vpc\_id](#input\_vpc\_id) | VPC ID | `string` | `null` | no |
| <a name="input_writer_identifier"></a> [writer\_identifier](#input\_writer\_identifier) | Explicit identifier for the writer instance. If null, defaults to a generated value. | `string` | `null` | no |

## Outputs

| Name | Description |
|------|-------------|
| <a name="output_admin_sg_id"></a> [admin\_sg\_id](#output\_admin\_sg\_id) | The security group id for performing administrative tasks on the database. If use\_proxy is false, this is the same as sg\_id |
| <a name="output_cluster_parameter_group_name"></a> [cluster\_parameter\_group\_name](#output\_cluster\_parameter\_group\_name) | The name of the cluster parameter group attached to the cluster. Null for SQL Server |
| <a name="output_db_admin_dns"></a> [db\_admin\_dns](#output\_db\_admin\_dns) | DNS endpoint for performing administrative tasks on the database, i.e. the non-proxy writer endpoint for the cluster, or the DB instance address for SQL Server |
| <a name="output_db_admin_password"></a> [db\_admin\_password](#output\_db\_admin\_password) | Admin password the module set when it created the DB. Changes to the master password are ignored after creation, so for an imported cluster this is not the live password. |
| <a name="output_db_admin_username"></a> [db\_admin\_username](#output\_db\_admin\_username) | Admin username for DB |
| <a name="output_db_cluster_dns"></a> [db\_cluster\_dns](#output\_db\_cluster\_dns) | Private DNS record for the DB Cluster endpoint (if create\_dns is true, otherwise the endpoint itself) |
| <a name="output_db_cluster_reader_dns"></a> [db\_cluster\_reader\_dns](#output\_db\_cluster\_reader\_dns) | Private DNS record for the DB Cluster reader endpoint (if create\_dns is true, otherwise the endpoint itself). Null for SQL Server, which has no reader endpoint |
| <a name="output_instance_parameter_group_name"></a> [instance\_parameter\_group\_name](#output\_instance\_parameter\_group\_name) | The name of the instance parameter group attached to the instances |
| <a name="output_name"></a> [name](#output\_name) | Name of the DB: the cluster identifier, or the DB instance identifier for SQL Server |
| <a name="output_parameter_group_family"></a> [parameter\_group\_family](#output\_parameter\_group\_family) | The family type of the parameter groups |
| <a name="output_reader_sg_id"></a> [reader\_sg\_id](#output\_reader\_sg\_id) | Security group ID for read-only access to the DB. If create\_reader\_sg is true, this is the proxy reader endpoint's own SG, otherwise it's the same as sg\_id |
| <a name="output_sg_id"></a> [sg\_id](#output\_sg\_id) | Security group ID for DB. If use\_proxy is true, this is the proxy SG, otherwise it's the cluster's security group |
