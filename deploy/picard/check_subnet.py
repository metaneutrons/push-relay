#!/usr/bin/env python3
"""Guard for the pinned network of the push-relay project on picard.

  check_subnet.py compose.yaml                 static: the subnet is a /24 inside 10.200.0.0/16
  check_subnet.py compose.yaml networks.json   live: and no other Docker network on picard overlaps it

networks.json is the output of `ugos-cli docker network-ls -o json` (list of {name, subnet, ...}).
10.200.0.0/16 is the range reserved for pinned project networks. It does not overlap any network of the
CCR2004 (the VLANs are in 192.168.0.0/16, ZeroTier in 172.16.0.0/12 and 10.144.0.0/16, and so on), so a subnet
outside of it is refused here and the router is not consulted at deploy time.
"""
import ipaddress
import json
import re
import sys

POOL = ipaddress.ip_network("10.200.0.0/16")
OWN_NETWORK = "push-relay_default"


def pinned_subnets(compose_path):
    with open(compose_path, encoding="utf-8") as handle:
        text = handle.read()
    found = re.findall(r"^\s*-?\s*subnet:\s*([0-9./]+)\s*$", text, flags=re.MULTILINE)
    if not found:
        sys.exit("No pinned subnet in %s: an unpinned network takes 192.168.16.0/20 and cuts off VLAN 16." % compose_path)
    return [ipaddress.ip_network(value) for value in found]


def main(argv):
    if len(argv) not in (2, 3):
        sys.exit(__doc__)
    subnets = pinned_subnets(argv[1])
    for net in subnets:
        if net.version != 4 or not net.subnet_of(POOL) or net.prefixlen != 24:
            sys.exit("%s is not a /24 inside %s" % (net, POOL))
    if len(argv) == 3:
        with open(argv[2], encoding="utf-8") as handle:
            networks = json.load(handle)
        for entry in networks:
            name, value = entry.get("name", ""), entry.get("subnet") or ""
            if not value or name == OWN_NETWORK:
                continue
            other = ipaddress.ip_network(value, strict=False)
            for net in subnets:
                if other.version == net.version and net.overlaps(other):
                    sys.exit("%s overlaps the Docker network %s (%s) on picard" % (net, name, other))
    print("Subnet ok: " + ", ".join(str(net) for net in subnets))


main(sys.argv)
