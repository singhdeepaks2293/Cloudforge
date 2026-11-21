use std::net::SocketAddr;

use cloudforge_grpc_server::pb::network_engine_server::NetworkEngineServer;
use cloudforge_grpc_server::EngineService;
use tonic::transport::Server;
use tracing_subscriber::EnvFilter;

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    init_tracing();

    let bind = std::env::var("CF_ENGINE_BIND").unwrap_or_else(|_| "0.0.0.0:50051".to_string());
    let addr: SocketAddr = bind.parse()?;

    let (health_reporter, health_service) = tonic_health::server::health_reporter();
    health_reporter
        .set_serving::<NetworkEngineServer<EngineService>>()
        .await;

    tracing::info!(
        address = %addr,
        version = env!("CARGO_PKG_VERSION"),
        "cloudforge network engine listening"
    );

    let service = EngineService::new();

    Server::builder()
        .add_service(health_service)
        .add_service(NetworkEngineServer::new(service))
        .serve_with_shutdown(addr, shutdown_signal())
        .await?;

    tracing::info!("network engine stopped");
    Ok(())
}

fn init_tracing() {
    let filter = EnvFilter::try_from_env("CF_LOG").unwrap_or_else(|_| EnvFilter::new("info"));
    let json = std::env::var("CF_LOG_FORMAT")
        .map(|value| value == "json")
        .unwrap_or(false);
    let builder = tracing_subscriber::fmt().with_env_filter(filter);
    if json {
        builder.json().init();
    } else {
        builder.init();
    }
}

async fn shutdown_signal() {
    let ctrl_c = async {
        if tokio::signal::ctrl_c().await.is_err() {
            std::future::pending::<()>().await;
        }
    };

    #[cfg(unix)]
    let terminate = async {
        match tokio::signal::unix::signal(tokio::signal::unix::SignalKind::terminate()) {
            Ok(mut signal) => {
                signal.recv().await;
            }
            Err(_) => std::future::pending::<()>().await,
        }
    };

    #[cfg(not(unix))]
    let terminate = std::future::pending::<()>();

    tokio::select! {
        _ = ctrl_c => {},
        _ = terminate => {},
    }

    tracing::info!("shutdown signal received");
}
