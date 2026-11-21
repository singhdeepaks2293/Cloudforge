use std::collections::{BTreeMap, BTreeSet};
use std::fmt;
use std::net::Ipv4Addr;
use std::str::FromStr;

use thiserror::Error;

/// Errors returned by CIDR parsing and IP address management.
#[derive(Debug, Error, PartialEq, Eq)]
pub enum IpamError {
    #[error("invalid CIDR {input:?}: {reason}")]
    InvalidCidr { input: String, reason: String },
    #[error("CIDR {candidate} overlaps existing allocation {existing}")]
    Overlap { candidate: String, existing: String },
    #[error("address {0} is outside the subnet")]
    AddressOutOfRange(Ipv4Addr),
    #[error("subnet has no free addresses")]
    Exhausted,
    #[error("address {0} is already allocated or reserved")]
    DuplicateAllocation(Ipv4Addr),
    #[error("subnet {0:?} does not exist")]
    UnknownSubnet(String),
    #[error("address {0} is not usable in this subnet")]
    UnusableAddress(Ipv4Addr),
}

/// An IPv4 CIDR block in canonical form (network address + prefix length).
#[derive(Debug, Clone, Copy, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub struct Cidr {
    network: Ipv4Addr,
    prefix: u8,
}

impl Cidr {
    pub fn new(address: Ipv4Addr, prefix: u8) -> Result<Self, IpamError> {
        if prefix > 32 {
            return Err(IpamError::InvalidCidr {
                input: format!("{address}/{prefix}"),
                reason: "prefix length must be between 0 and 32".to_string(),
            });
        }
        let mask = Self::mask(prefix);
        let network = Ipv4Addr::from(u32::from(address) & mask);
        Ok(Self { network, prefix })
    }

    pub fn parse(input: &str) -> Result<Self, IpamError> {
        let (addr, prefix) = input
            .split_once('/')
            .ok_or_else(|| IpamError::InvalidCidr {
                input: input.to_string(),
                reason: "expected <address>/<prefix>".to_string(),
            })?;
        let address = Ipv4Addr::from_str(addr.trim()).map_err(|err| IpamError::InvalidCidr {
            input: input.to_string(),
            reason: err.to_string(),
        })?;
        let prefix: u8 = prefix.trim().parse().map_err(|_| IpamError::InvalidCidr {
            input: input.to_string(),
            reason: "prefix length is not an integer".to_string(),
        })?;
        Self::new(address, prefix)
    }

    pub fn network(&self) -> Ipv4Addr {
        self.network
    }

    pub fn prefix(&self) -> u8 {
        self.prefix
    }

    pub fn broadcast(&self) -> Ipv4Addr {
        Ipv4Addr::from(u32::from(self.network) | !Self::mask(self.prefix))
    }

    pub fn contains(&self, address: Ipv4Addr) -> bool {
        let value = u32::from(address);
        value >= u32::from(self.network) && value <= u32::from(self.broadcast())
    }

    pub fn contains_cidr(&self, other: &Cidr) -> bool {
        other.prefix >= self.prefix
            && self.contains(other.network)
            && self.contains(other.broadcast())
    }

    pub fn overlaps(&self, other: &Cidr) -> bool {
        self.contains(other.network) || other.contains(self.network)
    }

    /// Number of usable host addresses.
    ///
    /// `/31` and `/32` follow RFC 3021 / host-route semantics: 2 and 1 usable
    /// addresses respectively. All other prefixes exclude network and
    /// broadcast addresses. These are local teaching semantics and do not
    /// model the five addresses AWS reserves in every subnet.
    pub fn usable_hosts(&self) -> u64 {
        match self.prefix {
            32 => 1,
            31 => 2,
            _ => (1u64 << (32 - self.prefix)) - 2,
        }
    }

    /// First and last usable addresses of the block.
    pub fn usable_range(&self) -> (Ipv4Addr, Ipv4Addr) {
        let network = u32::from(self.network);
        let broadcast = u32::from(self.broadcast());
        match self.prefix {
            32 => (self.network, self.network),
            31 => (Ipv4Addr::from(network), Ipv4Addr::from(broadcast)),
            _ => (Ipv4Addr::from(network + 1), Ipv4Addr::from(broadcast - 1)),
        }
    }

    fn mask(prefix: u8) -> u32 {
        if prefix == 0 {
            0
        } else {
            u32::MAX << (32 - prefix)
        }
    }
}

impl fmt::Display for Cidr {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "{}/{}", self.network, self.prefix)
    }
}

impl FromStr for Cidr {
    type Err = IpamError;

    fn from_str(s: &str) -> Result<Self, Self::Err> {
        Self::parse(s)
    }
}

/// Subnet utilisation snapshot.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct Utilization {
    pub usable: u64,
    pub allocated: u64,
    pub reserved: u64,
}

impl Utilization {
    pub fn free(&self) -> u64 {
        self.usable.saturating_sub(self.allocated + self.reserved)
    }

    /// Utilisation percentage in the range 0..=100.
    pub fn percent(&self) -> u8 {
        if self.usable == 0 {
            return 100;
        }
        let used = (self.allocated + self.reserved).min(self.usable);
        ((used * 100) / self.usable) as u8
    }
}

/// A single subnet address pool.
#[derive(Debug, Clone)]
pub struct SubnetPool {
    cidr: Cidr,
    reserved: BTreeSet<Ipv4Addr>,
    allocated: BTreeMap<Ipv4Addr, String>,
    cursor: Option<Ipv4Addr>,
}

impl SubnetPool {
    pub fn new(cidr: Cidr) -> Self {
        Self {
            cidr,
            reserved: BTreeSet::new(),
            allocated: BTreeMap::new(),
            cursor: None,
        }
    }

    pub fn cidr(&self) -> Cidr {
        self.cidr
    }

    pub fn utilization(&self) -> Utilization {
        Utilization {
            usable: self.cidr.usable_hosts(),
            allocated: self.allocated.len() as u64,
            reserved: self.reserved.len() as u64,
        }
    }

    pub fn allocations(&self) -> impl Iterator<Item = (Ipv4Addr, &str)> {
        self.allocated
            .iter()
            .map(|(ip, owner)| (*ip, owner.as_str()))
    }

    pub fn is_allocated(&self, address: Ipv4Addr) -> bool {
        self.allocated.contains_key(&address)
    }

    /// Mark an address as unavailable (gateway, load balancer VIP, ...).
    pub fn reserve(&mut self, address: Ipv4Addr) -> Result<(), IpamError> {
        if !self.cidr.contains(address) {
            return Err(IpamError::AddressOutOfRange(address));
        }
        if self.allocated.contains_key(&address) || !self.reserved.insert(address) {
            return Err(IpamError::DuplicateAllocation(address));
        }
        Ok(())
    }

    /// Allocate the next free address for `owner`.
    pub fn allocate(&mut self, owner: impl Into<String>) -> Result<Ipv4Addr, IpamError> {
        self.allocate_inner(owner.into(), None)
    }

    /// Allocate a specific address for `owner`.
    pub fn allocate_specific(
        &mut self,
        address: Ipv4Addr,
        owner: impl Into<String>,
    ) -> Result<Ipv4Addr, IpamError> {
        self.allocate_inner(owner.into(), Some(address))
    }

    /// Release an allocated address. Reserved addresses cannot be released.
    pub fn release(&mut self, address: Ipv4Addr) -> Result<(), IpamError> {
        if self.allocated.remove(&address).is_none() {
            return Err(IpamError::DuplicateAllocation(address));
        }
        Ok(())
    }

    fn allocate_inner(
        &mut self,
        owner: String,
        requested: Option<Ipv4Addr>,
    ) -> Result<Ipv4Addr, IpamError> {
        if let Some(address) = requested {
            if !self.cidr.contains(address) {
                return Err(IpamError::AddressOutOfRange(address));
            }
            let (first, last) = self.cidr.usable_range();
            if address < first || address > last {
                return Err(IpamError::UnusableAddress(address));
            }
            if self.reserved.contains(&address) || self.allocated.contains_key(&address) {
                return Err(IpamError::DuplicateAllocation(address));
            }
            self.allocated.insert(address, owner);
            return Ok(address);
        }

        let (first, last) = self.cidr.usable_range();
        let start = self.cursor.unwrap_or(first);
        let mut candidate = start;

        loop {
            if !self.reserved.contains(&candidate) && !self.allocated.contains_key(&candidate) {
                self.allocated.insert(candidate, owner);
                self.cursor = Some(if candidate == last {
                    first
                } else {
                    next(candidate)
                });
                return Ok(candidate);
            }

            candidate = if candidate == last {
                first
            } else {
                next(candidate)
            };
            if candidate == start {
                return Err(IpamError::Exhausted);
            }
        }
    }
}

fn next(address: Ipv4Addr) -> Ipv4Addr {
    Ipv4Addr::from(u32::from(address).wrapping_add(1))
}

/// A named collection of non-overlapping subnet pools.
#[derive(Debug, Clone, Default)]
pub struct AddressPlan {
    pools: BTreeMap<String, SubnetPool>,
}

impl AddressPlan {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn add_subnet(&mut self, name: impl Into<String>, cidr: Cidr) -> Result<(), IpamError> {
        let name = name.into();
        for (existing_name, pool) in &self.pools {
            if pool.cidr().overlaps(&cidr) {
                return Err(IpamError::Overlap {
                    candidate: cidr.to_string(),
                    existing: format!("{existing_name} ({})", pool.cidr()),
                });
            }
        }
        self.pools.insert(name, SubnetPool::new(cidr));
        Ok(())
    }

    pub fn subnet(&self, name: &str) -> Result<&SubnetPool, IpamError> {
        self.pools
            .get(name)
            .ok_or_else(|| IpamError::UnknownSubnet(name.to_string()))
    }

    pub fn subnet_mut(&mut self, name: &str) -> Result<&mut SubnetPool, IpamError> {
        self.pools
            .get_mut(name)
            .ok_or_else(|| IpamError::UnknownSubnet(name.to_string()))
    }

    pub fn allocate(
        &mut self,
        subnet: &str,
        owner: impl Into<String>,
    ) -> Result<Ipv4Addr, IpamError> {
        self.subnet_mut(subnet)?.allocate(owner)
    }

    pub fn subnets(&self) -> impl Iterator<Item = (&str, &SubnetPool)> {
        self.pools.iter().map(|(name, pool)| (name.as_str(), pool))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn cidr(input: &str) -> Cidr {
        Cidr::parse(input).expect("valid cidr")
    }

    #[test]
    fn parses_and_canonicalises_cidr() {
        let parsed = cidr("10.0.1.17/24");
        assert_eq!(parsed.network(), Ipv4Addr::new(10, 0, 1, 0));
        assert_eq!(parsed.broadcast(), Ipv4Addr::new(10, 0, 1, 255));
        assert_eq!(parsed.to_string(), "10.0.1.0/24");
        assert_eq!(parsed.usable_hosts(), 254);
        assert_eq!(parsed.usable_range().0, Ipv4Addr::new(10, 0, 1, 1));
        assert_eq!(parsed.usable_range().1, Ipv4Addr::new(10, 0, 1, 254));
    }

    #[test]
    fn rejects_invalid_cidrs() {
        assert!(Cidr::parse("10.0.0.0").is_err());
        assert!(Cidr::parse("10.0.0.0/33").is_err());
        assert!(Cidr::parse("not-an-ip/24").is_err());
        assert!(Cidr::parse("10.0.0.0/abc").is_err());
    }

    #[test]
    fn handles_point_to_point_and_host_prefixes() {
        let p2p = cidr("10.0.0.0/31");
        assert_eq!(p2p.usable_hosts(), 2);
        assert_eq!(
            p2p.usable_range(),
            (Ipv4Addr::new(10, 0, 0, 0), Ipv4Addr::new(10, 0, 0, 1))
        );

        let host = cidr("10.0.0.7/32");
        assert_eq!(host.usable_hosts(), 1);
        assert_eq!(
            host.usable_range(),
            (Ipv4Addr::new(10, 0, 0, 7), Ipv4Addr::new(10, 0, 0, 7))
        );
    }

    #[test]
    fn detects_overlap_and_containment() {
        let outer = cidr("10.0.0.0/16");
        let inner = cidr("10.0.4.0/24");
        let disjoint = cidr("10.1.0.0/16");

        assert!(outer.contains_cidr(&inner));
        assert!(!inner.contains_cidr(&outer));
        assert!(outer.overlaps(&inner));
        assert!(!outer.overlaps(&disjoint));
    }

    #[test]
    fn allocates_unique_addresses_and_tracks_utilization() {
        let mut pool = SubnetPool::new(cidr("192.168.10.0/29"));
        assert_eq!(pool.utilization().usable, 6);

        let first = pool.allocate("vm-a").unwrap();
        let second = pool.allocate("vm-b").unwrap();
        assert_eq!(first, Ipv4Addr::new(192, 168, 10, 1));
        assert_eq!(second, Ipv4Addr::new(192, 168, 10, 2));
        assert_ne!(first, second);

        let utilisation = pool.utilization();
        assert_eq!(utilisation.allocated, 2);
        assert_eq!(utilisation.free(), 4);
        assert_eq!(utilisation.percent(), 33);
    }

    #[test]
    fn respects_reserved_addresses() {
        let mut pool = SubnetPool::new(cidr("10.10.0.0/29"));
        pool.reserve(Ipv4Addr::new(10, 10, 0, 1)).unwrap();
        let allocated = pool.allocate("gateway-consumer").unwrap();
        assert_eq!(allocated, Ipv4Addr::new(10, 10, 0, 2));

        assert_eq!(
            pool.reserve(Ipv4Addr::new(10, 10, 0, 1)),
            Err(IpamError::DuplicateAllocation(Ipv4Addr::new(10, 10, 0, 1)))
        );
    }

    #[test]
    fn supports_specific_allocation_and_release() {
        let mut pool = SubnetPool::new(cidr("172.16.5.0/24"));
        let ip = Ipv4Addr::new(172, 16, 5, 42);

        assert_eq!(pool.allocate_specific(ip, "db").unwrap(), ip);
        assert!(pool.is_allocated(ip));
        assert_eq!(
            pool.allocate_specific(ip, "other"),
            Err(IpamError::DuplicateAllocation(ip))
        );

        pool.release(ip).unwrap();
        assert!(!pool.is_allocated(ip));
        assert!(pool.release(ip).is_err());
    }

    #[test]
    fn rejects_out_of_range_and_unusable_addresses() {
        let mut pool = SubnetPool::new(cidr("10.20.30.0/24"));
        assert_eq!(
            pool.allocate_specific(Ipv4Addr::new(10, 20, 31, 5), "x"),
            Err(IpamError::AddressOutOfRange(Ipv4Addr::new(10, 20, 31, 5)))
        );
        assert_eq!(
            pool.allocate_specific(Ipv4Addr::new(10, 20, 30, 0), "x"),
            Err(IpamError::UnusableAddress(Ipv4Addr::new(10, 20, 30, 0)))
        );
        assert_eq!(
            pool.allocate_specific(Ipv4Addr::new(10, 20, 30, 255), "x"),
            Err(IpamError::UnusableAddress(Ipv4Addr::new(10, 20, 30, 255)))
        );
    }

    #[test]
    fn detects_exhaustion() {
        let mut pool = SubnetPool::new(cidr("10.0.0.0/30"));
        assert!(pool.allocate("a").is_ok());
        assert!(pool.allocate("b").is_ok());
        assert_eq!(pool.allocate("c"), Err(IpamError::Exhausted));
    }

    #[test]
    fn plan_rejects_overlapping_subnets() {
        let mut plan = AddressPlan::new();
        plan.add_subnet("public", cidr("10.0.0.0/24")).unwrap();
        plan.add_subnet("private", cidr("10.0.1.0/24")).unwrap();

        let error = plan
            .add_subnet("duplicate", cidr("10.0.0.128/25"))
            .unwrap_err();
        assert!(matches!(error, IpamError::Overlap { .. }));
    }

    #[test]
    fn plan_allocates_per_subnet() {
        let mut plan = AddressPlan::new();
        plan.add_subnet("a", cidr("10.0.0.0/24")).unwrap();
        plan.add_subnet("b", cidr("10.0.1.0/24")).unwrap();

        let a = plan.allocate("a", "instance-1").unwrap();
        let b = plan.allocate("b", "instance-2").unwrap();
        assert_eq!(a, Ipv4Addr::new(10, 0, 0, 1));
        assert_eq!(b, Ipv4Addr::new(10, 0, 1, 1));

        assert!(matches!(
            plan.allocate("missing", "x"),
            Err(IpamError::UnknownSubnet(_))
        ));
    }
}
