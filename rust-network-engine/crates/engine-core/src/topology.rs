use std::collections::{HashMap, HashSet};

use serde::{Deserialize, Serialize};

use crate::ipam::Cidr;

/// Severity of a topology validation finding.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "SCREAMING_SNAKE_CASE")]
pub enum ValidationSeverity {
    Info,
    Warning,
    Error,
}

/// One deterministic validation finding.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct ValidationIssue {
    pub severity: ValidationSeverity,
    pub code: String,
    pub message: String,
    pub resource: String,
}

/// A requested network (VPC analogue).
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct NetworkSpec {
    pub name: String,
    pub cidr: String,
}

/// A requested subnet within a network.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct SubnetSpec {
    pub name: String,
    pub network_name: String,
    pub cidr: String,
}

/// Validate a requested network/subnet layout without touching the host.
///
/// Checks cover: required names, duplicate names, CIDR syntax, unknown parent
/// networks, subnet containment and subnet-to-subnet overlap. Findings are
/// returned in a deterministic order so callers can diff results.
pub fn validate(networks: &[NetworkSpec], subnets: &[SubnetSpec]) -> Vec<ValidationIssue> {
    let mut issues = Vec::new();
    let mut parsed_networks: HashMap<&str, Cidr> = HashMap::new();
    let mut seen_networks = HashSet::new();

    for network in networks {
        let name = network.name.trim();
        if name.is_empty() {
            issues.push(error(
                "NETWORK_NAME_REQUIRED",
                "network name must not be empty",
                "<unnamed>",
            ));
            continue;
        }
        if !seen_networks.insert(name) {
            issues.push(error(
                "NETWORK_NAME_DUPLICATE",
                format!("network name {name:?} is used more than once"),
                name,
            ));
            continue;
        }
        match Cidr::parse(&network.cidr) {
            Ok(cidr) => {
                parsed_networks.insert(name, cidr);
            }
            Err(err) => issues.push(error(
                "NETWORK_CIDR_INVALID",
                format!("network {name:?} has an invalid CIDR: {err}"),
                name,
            )),
        }
    }

    let mut parsed_subnets: Vec<(&SubnetSpec, Cidr)> = Vec::new();
    let mut seen_subnets = HashSet::new();

    for subnet in subnets {
        let name = subnet.name.trim();
        if name.is_empty() {
            issues.push(error(
                "SUBNET_NAME_REQUIRED",
                "subnet name must not be empty",
                "<unnamed>",
            ));
            continue;
        }
        if !seen_subnets.insert(name) {
            issues.push(error(
                "SUBNET_NAME_DUPLICATE",
                format!("subnet name {name:?} is used more than once"),
                name,
            ));
            continue;
        }

        let Some(parent) = parsed_networks.get(subnet.network_name.trim()) else {
            issues.push(error(
                "SUBNET_PARENT_UNKNOWN",
                format!(
                    "subnet {name:?} references unknown network {:?}",
                    subnet.network_name
                ),
                name,
            ));
            continue;
        };

        match Cidr::parse(&subnet.cidr) {
            Ok(cidr) => {
                if !parent.contains_cidr(&cidr) {
                    issues.push(error(
                        "SUBNET_OUTSIDE_NETWORK",
                        format!(
                            "subnet {name:?} ({cidr}) is not contained in network {:?} ({parent})",
                            subnet.network_name
                        ),
                        name,
                    ));
                }
                parsed_subnets.push((subnet, cidr));
            }
            Err(err) => issues.push(error(
                "SUBNET_CIDR_INVALID",
                format!("subnet {name:?} has an invalid CIDR: {err}"),
                name,
            )),
        }
    }

    for (index, (left, left_cidr)) in parsed_subnets.iter().enumerate() {
        for (right, right_cidr) in parsed_subnets.iter().skip(index + 1) {
            if left.network_name != right.network_name {
                continue;
            }
            if left_cidr.overlaps(right_cidr) {
                issues.push(error(
                    "SUBNET_OVERLAP",
                    format!(
                        "subnets {:?} ({}) and {:?} ({}) overlap in network {:?}",
                        left.name, left_cidr, right.name, right_cidr, left.network_name
                    ),
                    left.name.clone(),
                ));
            }
        }
    }

    if networks.is_empty() && !subnets.is_empty() {
        issues.push(warning(
            "TOPOLOGY_EMPTY",
            "subnets were requested without any networks",
            "<topology>",
        ));
    }

    issues
}

fn error(code: &str, message: impl Into<String>, resource: impl Into<String>) -> ValidationIssue {
    ValidationIssue {
        severity: ValidationSeverity::Error,
        code: code.to_string(),
        message: message.into(),
        resource: resource.into(),
    }
}

fn warning(code: &str, message: impl Into<String>, resource: impl Into<String>) -> ValidationIssue {
    ValidationIssue {
        severity: ValidationSeverity::Warning,
        code: code.to_string(),
        message: message.into(),
        resource: resource.into(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn network(name: &str, cidr: &str) -> NetworkSpec {
        NetworkSpec {
            name: name.to_string(),
            cidr: cidr.to_string(),
        }
    }

    fn subnet(name: &str, parent: &str, cidr: &str) -> SubnetSpec {
        SubnetSpec {
            name: name.to_string(),
            network_name: parent.to_string(),
            cidr: cidr.to_string(),
        }
    }

    fn codes(issues: &[ValidationIssue]) -> Vec<&str> {
        issues.iter().map(|issue| issue.code.as_str()).collect()
    }

    #[test]
    fn accepts_valid_layout() {
        let issues = validate(
            &[network("vpc-main", "10.0.0.0/16")],
            &[
                subnet("public-a", "vpc-main", "10.0.1.0/24"),
                subnet("private-a", "vpc-main", "10.0.2.0/24"),
            ],
        );
        assert!(issues.is_empty(), "unexpected issues: {issues:?}");
    }

    #[test]
    fn rejects_duplicate_and_invalid_networks() {
        let issues = validate(
            &[
                network("vpc", "10.0.0.0/16"),
                network("vpc", "10.1.0.0/16"),
                network("broken", "10.0.0.0/99"),
                network("", "10.2.0.0/16"),
            ],
            &[],
        );
        assert_eq!(
            codes(&issues),
            vec![
                "NETWORK_NAME_DUPLICATE",
                "NETWORK_CIDR_INVALID",
                "NETWORK_NAME_REQUIRED"
            ]
        );
    }

    #[test]
    fn rejects_unknown_parent_and_outside_subnet() {
        let issues = validate(
            &[network("vpc", "10.0.0.0/16")],
            &[
                subnet("orphan", "other-vpc", "10.0.1.0/24"),
                subnet("escapee", "vpc", "10.9.0.0/24"),
            ],
        );
        assert_eq!(
            codes(&issues),
            vec!["SUBNET_PARENT_UNKNOWN", "SUBNET_OUTSIDE_NETWORK"]
        );
    }

    #[test]
    fn rejects_overlapping_subnets_in_same_network() {
        let issues = validate(
            &[network("vpc", "10.0.0.0/16")],
            &[
                subnet("a", "vpc", "10.0.1.0/24"),
                subnet("b", "vpc", "10.0.1.128/25"),
            ],
        );
        assert_eq!(codes(&issues), vec!["SUBNET_OVERLAP"]);
    }

    #[test]
    fn allows_identical_cidrs_in_different_networks() {
        let issues = validate(
            &[network("a", "10.0.0.0/16"), network("b", "10.0.0.0/16")],
            &[
                subnet("a-sub", "a", "10.0.1.0/24"),
                subnet("b-sub", "b", "10.0.1.0/24"),
            ],
        );
        assert!(issues.is_empty(), "unexpected issues: {issues:?}");
    }

    #[test]
    fn warns_when_subnets_have_no_networks() {
        let issues = validate(&[], &[subnet("lonely", "missing", "10.0.1.0/24")]);
        assert_eq!(
            codes(&issues),
            vec!["SUBNET_PARENT_UNKNOWN", "TOPOLOGY_EMPTY"]
        );
    }
}
