//! gRPC surface for the CloudForge infrastructure engine.
//!
//! Milestone 1 exposes engine identity, topology validation and idempotent
//! cleanup. Mutating host operations return `UNIMPLEMENTED` with structured
//! metadata; they never report success.

pub mod pb {
    tonic::include_proto!("cloudforge.v1");
}

pub mod service;

pub use service::EngineService;
