output "name" {
  description = "Name of the DB: the cluster identifier, or the DB instance identifier for SQL Server"
  value       = local.db_identifier
}

output "db_admin_username" {
  description = "Admin username for DB"
  value       = var.db_admin_username
  sensitive   = true
}

output "db_admin_password" {
  description = "Admin password the module set when it created the DB. Changes to the master password are ignored after creation, so for an imported cluster this is not the live password."
  value       = local.db_admin_password
  sensitive   = true
}

output "db_cluster_dns" {
  description = "Private DNS record for the DB Cluster endpoint (if create_dns is true, otherwise the endpoint itself)"
  value       = local.db_cluster_dns
}

output "db_cluster_reader_dns" {
  description = "Private DNS record for the DB Cluster reader endpoint (if create_dns is true, otherwise the endpoint itself). Null for SQL Server, which has no reader endpoint"
  value       = local.db_cluster_reader_dns
}

output "db_admin_dns" {
  description = "DNS endpoint for performing administrative tasks on the database, i.e. the non-proxy writer endpoint for the cluster, or the DB instance address for SQL Server"
  value       = local.db_endpoint
}

output "sg_id" {
  description = "Security group ID for DB. If use_proxy is true, this is the proxy SG, otherwise it's the cluster's security group"
  value       = local.sg_id
}

output "reader_sg_id" {
  description = "Security group ID for read-only access to the DB. If create_reader_sg is true, this is the proxy reader endpoint's own SG, otherwise it's the same as sg_id"
  value       = local.reader_sg_id
}

output "admin_sg_id" {
  description = "The security group id for performing administrative tasks on the database. If use_proxy is false, this is the same as sg_id"
  value       = aws_security_group.sg.id
}

output "cluster_parameter_group_name" {
  value       = local.db_cluster_parameter_group_name
  description = "The name of the cluster parameter group attached to the cluster. Null for SQL Server"
}

output "instance_parameter_group_name" {
  value       = local.db_instance_parameter_group_name
  description = "The name of the instance parameter group attached to the instances"
}

output "parameter_group_family" {
  value       = local.parameter_group_family
  description = "The family type of the parameter groups"
}
