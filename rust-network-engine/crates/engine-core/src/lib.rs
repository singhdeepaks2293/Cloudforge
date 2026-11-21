//! Pure networking model for the CloudForge infrastructure engine.
//!
//! This crate deliberately contains no privileged operations: CIDR arithmetic,
//! IP address management and topology validation are deterministic and unit
//! testable. Host mutation (netlink, nftables, namespaces) lives in separate
//! crates so that the privileged surface stays small and auditable.

pub mod ipam;
pub mod topology;

pub use ipam::{AddressPlan, Cidr, IpamError, SubnetPool, Utilization};
pub use topology::{validate, NetworkSpec, SubnetSpec, ValidationIssue, ValidationSeverity};
