fn main() -> Result<(), Box<dyn std::error::Error>> {
    let proto_root = std::path::Path::new("../../../proto");
    let protos = [
        proto_root.join("cloudforge/v1/common.proto"),
        proto_root.join("cloudforge/v1/network_engine.proto"),
    ];

    for proto in &protos {
        println!("cargo:rerun-if-changed={}", proto.display());
    }

    tonic_prost_build::configure()
        .build_server(true)
        .build_client(true)
        .compile_protos(&protos, &[proto_root.to_path_buf()])?;

    Ok(())
}
