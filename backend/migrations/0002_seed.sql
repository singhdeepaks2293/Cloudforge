-- Reference data: roles, quotas, achievements and the honest capability registry.
-- Capability rows describe what this build actually supports today.

INSERT INTO roles (name, description) VALUES
    ('admin', 'Full platform administration'),
    ('instructor', 'Creates courses and reviews lab submissions'),
    ('student', 'Learns, runs labs and submits challenges')
ON CONFLICT (name) DO NOTHING;

INSERT INTO achievements (code, name, description, xp) VALUES
    ('first_lab', 'First Contact', 'Complete your first lab session', 50),
    ('network_architect', 'Network Architect', 'Build a VPC with public and private subnets', 100),
    ('break_and_fix', 'Break and Fix', 'Repair a deliberately broken environment', 150),
    ('terraform_apprentice', 'Terraform Apprentice', 'Apply infrastructure with Terraform', 120)
ON CONFLICT (code) DO NOTHING;

INSERT INTO resource_quotas
    (scope, scope_id, tier, max_vcpus, max_memory_mb, max_storage_gb, max_lab_minutes, max_concurrent_labs)
VALUES
    ('global', 'default', 'beginner', 1, 1024, 5, 30, 1),
    ('global', 'default', 'intermediate', 2, 2048, 10, 60, 2),
    ('global', 'default', 'advanced', 4, 8192, 30, 120, 3)
ON CONFLICT (scope, scope_id, tier) DO NOTHING;

INSERT INTO provider_capabilities
    (service, operation, implementation, fidelity, supported, limitations, configuration_requirements, health)
VALUES
    ('vpc', 'ValidateNetwork', 'network-engine', 'REAL', true, '{}',
     ARRAY['CF_ENGINE_ADDR reachable'], 'healthy'),
    ('vpc', 'InspectTopology', 'network-engine', 'REAL', true,
     ARRAY['Reports engine-owned resources only'],
     ARRAY['CF_ENGINE_ADDR reachable'], 'healthy'),
    ('vpc', 'CreateVpc', 'network-engine', 'UNSUPPORTED', false,
     ARRAY['Linux bridge provisioning lands in milestone 4'],
     ARRAY['CAP_NET_ADMIN on the engine container'], 'unknown'),
    ('subnet', 'CreateSubnet', 'network-engine', 'UNSUPPORTED', false,
     ARRAY['Subnet provisioning lands in milestone 4'],
     ARRAY['CAP_NET_ADMIN on the engine container'], 'unknown'),
    ('namespace', 'CreateNamespace', 'network-engine', 'UNSUPPORTED', false,
     ARRAY['Network namespace management lands in milestone 4'],
     ARRAY['CAP_SYS_ADMIN on the engine container'], 'unknown'),
    ('routing', 'AddRoute', 'network-engine', 'UNSUPPORTED', false,
     ARRAY['Route table mutation lands in milestone 4'],
     ARRAY['CAP_NET_ADMIN on the engine container'], 'unknown'),
    ('firewall', 'ApplyFirewallPolicy', 'network-engine', 'UNSUPPORTED', false,
     ARRAY['nftables policy application lands in milestone 4'],
     ARRAY['CAP_NET_ADMIN on the engine container'], 'unknown'),
    ('nat', 'CreateNAT', 'network-engine', 'UNSUPPORTED', false,
     ARRAY['NAT gateway implementation lands in milestone 4'],
     ARRAY['CAP_NET_ADMIN on the engine container'], 'unknown'),
    ('ec2', 'RunInstances', 'docker', 'PARTIAL', false,
     ARRAY['Requires the Go host agent (milestone 3)',
           'Container-backed compute, not hardware-virtualized instances'],
     ARRAY['Docker Engine reachable by the host agent'], 'unknown'),
    ('ec2', 'RunInstances', 'libvirt', 'UNSUPPORTED', false,
     ARRAY['No /dev/kvm detected on this host',
           'KVM requires a virtualization-capable host'],
     ARRAY['qemu-kvm', 'libvirt-daemon-system', '/dev/kvm'], 'unhealthy'),
    ('s3', 'PutObject', 'aws-emulator', 'UNSUPPORTED', false,
     ARRAY['AWS emulator integration lands in milestone 5'],
     ARRAY['AWS emulator endpoint'], 'unknown')
ON CONFLICT (service, operation, implementation) DO NOTHING;
