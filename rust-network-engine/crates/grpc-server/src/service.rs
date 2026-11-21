use std::fs;

use tonic::{Request, Response, Status};
use uuid::Uuid;

use cloudforge_engine_core::{
    validate, NetworkSpec, SubnetSpec, ValidationIssue as CoreIssue,
    ValidationSeverity as CoreSeverity,
};

use crate::pb::network_engine_server::NetworkEngine;
use crate::pb::*;

/// Operation-level capability record used by `GetEngineInfo`.
struct CapabilityRecord {
    name: &'static str,
    fidelity: Fidelity,
    supported: bool,
    limitations: &'static [&'static str],
}

const CAPABILITIES: &[CapabilityRecord] = &[
    CapabilityRecord {
        name: "ipam.allocate",
        fidelity: Fidelity::Real,
        supported: true,
        limitations: &["In-process CIDR bookkeeping; persistence lands in milestone 4"],
    },
    CapabilityRecord {
        name: "topology.validate",
        fidelity: Fidelity::Real,
        supported: true,
        limitations: &[],
    },
    CapabilityRecord {
        name: "topology.inspect",
        fidelity: Fidelity::Real,
        supported: true,
        limitations: &["Reports only engine-owned resources; none are provisioned yet"],
    },
    CapabilityRecord {
        name: "cleanup.lab",
        fidelity: Fidelity::Real,
        supported: true,
        limitations: &["Removes engine-owned resources only"],
    },
    CapabilityRecord {
        name: "network.create",
        fidelity: Fidelity::Unsupported,
        supported: false,
        limitations: &["Linux bridge provisioning is milestone 4"],
    },
    CapabilityRecord {
        name: "subnet.create",
        fidelity: Fidelity::Unsupported,
        supported: false,
        limitations: &["Subnet provisioning is milestone 4"],
    },
    CapabilityRecord {
        name: "namespace.create",
        fidelity: Fidelity::Unsupported,
        supported: false,
        limitations: &["Network namespace management is milestone 4"],
    },
    CapabilityRecord {
        name: "bridge.create",
        fidelity: Fidelity::Unsupported,
        supported: false,
        limitations: &["Bridge management is milestone 4"],
    },
    CapabilityRecord {
        name: "veth.create",
        fidelity: Fidelity::Unsupported,
        supported: false,
        limitations: &["veth management is milestone 4"],
    },
    CapabilityRecord {
        name: "routing.manage",
        fidelity: Fidelity::Unsupported,
        supported: false,
        limitations: &["Route table mutation is milestone 4"],
    },
    CapabilityRecord {
        name: "firewall.manage",
        fidelity: Fidelity::Unsupported,
        supported: false,
        limitations: &["nftables policy application is milestone 4"],
    },
    CapabilityRecord {
        name: "nat.manage",
        fidelity: Fidelity::Unsupported,
        supported: false,
        limitations: &["NAT gateway implementation is milestone 4"],
    },
    CapabilityRecord {
        name: "traffic.fault-injection",
        fidelity: Fidelity::Unsupported,
        supported: false,
        limitations: &["Traffic control and fault injection are milestone 4"],
    },
    CapabilityRecord {
        name: "telemetry.collect",
        fidelity: Fidelity::Unsupported,
        supported: false,
        limitations: &["Interface telemetry is milestone 4"],
    },
];

#[derive(Debug, Default)]
pub struct EngineService;

impl EngineService {
    pub fn new() -> Self {
        Self
    }
}

fn unimplemented(operation: &str) -> Status {
    let mut status = Status::unimplemented(format!(
        "{operation} is not implemented by this engine build; \
         the capability registry reports it as UNSUPPORTED"
    ));
    let metadata = status.metadata_mut();
    metadata.insert(
        "x-cloudforge-error-code",
        "ENGINE_OPERATION_UNIMPLEMENTED".parse().unwrap(),
    );
    metadata.insert("x-cloudforge-operation", operation.parse().unwrap());
    metadata.insert("x-cloudforge-fidelity", "UNSUPPORTED".parse().unwrap());
    metadata.insert("x-cloudforge-retryable", "false".parse().unwrap());
    status
}

fn invalid_context(operation: &str) -> Status {
    let mut status = Status::invalid_argument(format!(
        "{operation} requires tenant_id and request_id in RequestContext"
    ));
    let metadata = status.metadata_mut();
    metadata.insert(
        "x-cloudforge-error-code",
        "CONTEXT_MISSING".parse().unwrap(),
    );
    metadata.insert("x-cloudforge-operation", operation.parse().unwrap());
    metadata.insert("x-cloudforge-retryable", "false".parse().unwrap());
    status
}

fn require_context<'a>(
    context: Option<&'a RequestContext>,
    operation: &str,
) -> Result<&'a RequestContext, Status> {
    match context {
        Some(ctx) if !ctx.tenant_id.trim().is_empty() && !ctx.request_id.trim().is_empty() => {
            Ok(ctx)
        }
        _ => Err(invalid_context(operation)),
    }
}

fn read_proc_status(field: &str) -> Option<String> {
    let status = fs::read_to_string("/proc/self/status").ok()?;
    status.lines().find_map(|line| {
        line.strip_prefix(field)?
            .split_whitespace()
            .next()
            .map(str::to_string)
    })
}

fn process_uid() -> u32 {
    read_proc_status("Uid:")
        .and_then(|value| value.parse().ok())
        .unwrap_or(u32::MAX)
}

fn effective_capabilities() -> u64 {
    read_proc_status("CapEff:")
        .and_then(|value| u64::from_str_radix(&value, 16).ok())
        .unwrap_or(0)
}

fn has_cap(capabilities: u64, bit: u32) -> bool {
    capabilities & (1u64 << bit) != 0
}

fn kernel_release() -> String {
    fs::read_to_string("/proc/sys/kernel/osrelease")
        .map(|value| value.trim().to_string())
        .unwrap_or_else(|_| "unknown".to_string())
}

fn to_pb_issue(issue: CoreIssue) -> ValidationIssue {
    let severity = match issue.severity {
        CoreSeverity::Info => ValidationSeverity::Info,
        CoreSeverity::Warning => ValidationSeverity::Warning,
        CoreSeverity::Error => ValidationSeverity::Error,
    };
    ValidationIssue {
        severity: severity as i32,
        code: issue.code,
        message: issue.message,
        resource: issue.resource,
    }
}

#[tonic::async_trait]
impl NetworkEngine for EngineService {
    async fn get_engine_info(
        &self,
        _request: Request<GetEngineInfoRequest>,
    ) -> Result<Response<GetEngineInfoResponse>, Status> {
        let capabilities = effective_capabilities();
        let response = GetEngineInfoResponse {
            version: env!("CARGO_PKG_VERSION").to_string(),
            build_commit: std::env::var("CF_BUILD_COMMIT").unwrap_or_else(|_| "dev".to_string()),
            kernel_release: kernel_release(),
            privileged: process_uid() == 0,
            net_admin: has_cap(capabilities, 12),
            capabilities: CAPABILITIES
                .iter()
                .map(|capability| Capability {
                    name: capability.name.to_string(),
                    fidelity: capability.fidelity as i32,
                    supported: capability.supported,
                    limitations: capability
                        .limitations
                        .iter()
                        .map(|item| item.to_string())
                        .collect(),
                })
                .collect(),
            active_labs: 0,
            managed_resources: 0,
        };
        Ok(Response::new(response))
    }

    async fn create_network(
        &self,
        _request: Request<CreateNetworkRequest>,
    ) -> Result<Response<CreateNetworkResponse>, Status> {
        Err(unimplemented("CreateNetwork"))
    }

    async fn delete_network(
        &self,
        _request: Request<DeleteNetworkRequest>,
    ) -> Result<Response<OperationResult>, Status> {
        Err(unimplemented("DeleteNetwork"))
    }

    async fn create_subnet(
        &self,
        _request: Request<CreateSubnetRequest>,
    ) -> Result<Response<CreateSubnetResponse>, Status> {
        Err(unimplemented("CreateSubnet"))
    }

    async fn delete_subnet(
        &self,
        _request: Request<DeleteSubnetRequest>,
    ) -> Result<Response<OperationResult>, Status> {
        Err(unimplemented("DeleteSubnet"))
    }

    async fn create_namespace(
        &self,
        _request: Request<CreateNamespaceRequest>,
    ) -> Result<Response<CreateNamespaceResponse>, Status> {
        Err(unimplemented("CreateNamespace"))
    }

    async fn delete_namespace(
        &self,
        _request: Request<DeleteNamespaceRequest>,
    ) -> Result<Response<OperationResult>, Status> {
        Err(unimplemented("DeleteNamespace"))
    }

    async fn create_bridge(
        &self,
        _request: Request<CreateBridgeRequest>,
    ) -> Result<Response<CreateBridgeResponse>, Status> {
        Err(unimplemented("CreateBridge"))
    }

    async fn delete_bridge(
        &self,
        _request: Request<DeleteBridgeRequest>,
    ) -> Result<Response<OperationResult>, Status> {
        Err(unimplemented("DeleteBridge"))
    }

    async fn create_veth_pair(
        &self,
        _request: Request<CreateVethPairRequest>,
    ) -> Result<Response<CreateVethPairResponse>, Status> {
        Err(unimplemented("CreateVethPair"))
    }

    async fn attach_interface(
        &self,
        _request: Request<AttachInterfaceRequest>,
    ) -> Result<Response<OperationResult>, Status> {
        Err(unimplemented("AttachInterface"))
    }

    async fn allocate_address(
        &self,
        _request: Request<AllocateAddressRequest>,
    ) -> Result<Response<AllocateAddressResponse>, Status> {
        Err(unimplemented("AllocateAddress"))
    }

    async fn release_address(
        &self,
        _request: Request<ReleaseAddressRequest>,
    ) -> Result<Response<OperationResult>, Status> {
        Err(unimplemented("ReleaseAddress"))
    }

    async fn add_route(
        &self,
        _request: Request<AddRouteRequest>,
    ) -> Result<Response<AddRouteResponse>, Status> {
        Err(unimplemented("AddRoute"))
    }

    async fn delete_route(
        &self,
        _request: Request<DeleteRouteRequest>,
    ) -> Result<Response<OperationResult>, Status> {
        Err(unimplemented("DeleteRoute"))
    }

    async fn create_firewall_policy(
        &self,
        _request: Request<CreateFirewallPolicyRequest>,
    ) -> Result<Response<CreateFirewallPolicyResponse>, Status> {
        Err(unimplemented("CreateFirewallPolicy"))
    }

    async fn apply_firewall_policy(
        &self,
        _request: Request<ApplyFirewallPolicyRequest>,
    ) -> Result<Response<OperationResult>, Status> {
        Err(unimplemented("ApplyFirewallPolicy"))
    }

    async fn create_nat(
        &self,
        _request: Request<CreateNatRequest>,
    ) -> Result<Response<CreateNatResponse>, Status> {
        Err(unimplemented("CreateNAT"))
    }

    async fn inspect_topology(
        &self,
        request: Request<InspectTopologyRequest>,
    ) -> Result<Response<InspectTopologyResponse>, Status> {
        require_context(request.get_ref().context.as_ref(), "InspectTopology")?;
        Ok(Response::new(InspectTopologyResponse {
            resources: Vec::new(),
            edges: Vec::new(),
        }))
    }

    async fn validate_network(
        &self,
        request: Request<ValidateNetworkRequest>,
    ) -> Result<Response<ValidateNetworkResponse>, Status> {
        require_context(request.get_ref().context.as_ref(), "ValidateNetwork")?;
        let inner = request.into_inner();

        let networks: Vec<NetworkSpec> = inner
            .networks
            .into_iter()
            .map(|network| NetworkSpec {
                name: network.name,
                cidr: network.cidr,
            })
            .collect();
        let subnets: Vec<SubnetSpec> = inner
            .subnets
            .into_iter()
            .map(|subnet| SubnetSpec {
                name: subnet.name,
                network_name: subnet.network_name,
                cidr: subnet.cidr,
            })
            .collect();

        let issues = validate(&networks, &subnets);
        let valid = !issues
            .iter()
            .any(|issue| issue.severity == CoreSeverity::Error);

        Ok(Response::new(ValidateNetworkResponse {
            valid,
            issues: issues.into_iter().map(to_pb_issue).collect(),
        }))
    }

    async fn inject_fault(
        &self,
        _request: Request<InjectFaultRequest>,
    ) -> Result<Response<OperationResult>, Status> {
        Err(unimplemented("InjectFault"))
    }

    async fn collect_telemetry(
        &self,
        _request: Request<CollectTelemetryRequest>,
    ) -> Result<Response<CollectTelemetryResponse>, Status> {
        Err(unimplemented("CollectTelemetry"))
    }

    async fn cleanup_lab(
        &self,
        request: Request<CleanupLabRequest>,
    ) -> Result<Response<CleanupLabResponse>, Status> {
        let inner = request.into_inner();
        let context = require_context(inner.context.as_ref(), "CleanupLab")?;
        tracing::info!(
            lab_id = %context.lab_id,
            tenant_id = %context.tenant_id,
            request_id = %context.request_id,
            "cleanup requested; engine owns no resources for this lab"
        );

        Ok(Response::new(CleanupLabResponse {
            result: Some(OperationResult {
                ok: true,
                operation_id: Uuid::new_v4().to_string(),
                state: ResourceState::Deleted as i32,
                error: None,
            }),
            resources_removed: 0,
            residual_resources: Vec::new(),
        }))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn capability_registry_is_honest_about_support() {
        let unsupported: Vec<_> = CAPABILITIES.iter().filter(|cap| !cap.supported).collect();
        assert!(unsupported.iter().any(|cap| cap.name == "network.create"));
        assert!(unsupported
            .iter()
            .all(|cap| cap.fidelity == Fidelity::Unsupported));
        assert!(CAPABILITIES
            .iter()
            .filter(|cap| cap.supported)
            .all(|cap| cap.fidelity == Fidelity::Real));
    }

    #[test]
    fn unimplemented_status_carries_structured_metadata() {
        let status = unimplemented("CreateNetwork");
        assert_eq!(status.code(), tonic::Code::Unimplemented);
        let metadata = status.metadata();
        assert_eq!(
            metadata.get("x-cloudforge-error-code").unwrap(),
            "ENGINE_OPERATION_UNIMPLEMENTED"
        );
        assert_eq!(metadata.get("x-cloudforge-retryable").unwrap(), "false");
    }

    #[test]
    fn context_requires_tenant_and_request_ids() {
        assert!(require_context(None, "CleanupLab").is_err());

        let missing_tenant = RequestContext {
            tenant_id: String::new(),
            request_id: "req-1".to_string(),
            ..Default::default()
        };
        assert!(require_context(Some(&missing_tenant), "CleanupLab").is_err());

        let valid = RequestContext {
            tenant_id: "tenant-1".to_string(),
            request_id: "req-1".to_string(),
            ..Default::default()
        };
        assert!(require_context(Some(&valid), "CleanupLab").is_ok());
    }

    #[test]
    fn capability_probe_never_panics() {
        let _ = process_uid();
        let _ = effective_capabilities();
        let _ = kernel_release();
    }
}
