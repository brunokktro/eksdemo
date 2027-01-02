package subnet

import (
	"encoding/binary"
	"fmt"
	"net/netip"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

// Docs: https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/ec2-prefix-eni.html
//       https://docs.aws.amazon.com/vpc/latest/userguide/subnet-sizing.html

// prefixBits is the size of the blocks that Amazon EC2 assigns to a network interface as an IPv4 prefix, which
// is what the Amazon VPC CNI asks for with prefix delegation.
const prefixBits = 28

// PrefixCount is what a subnet has of /28 blocks.
type PrefixCount struct {
	// Free is the number of /28 blocks with no address in use: the prefixes that can still be assigned.
	Free int
	// Assigned is the number of /28 prefixes that network interfaces of the subnet have.
	Assigned int
}

// countPrefixes counts the /28 blocks of a subnet. A block is free when none of its 16 addresses is in use.
// In use are the five addresses that AWS keeps in every subnet (the first four and the last), each private
// address of a network interface, and each prefix that a network interface has.
//
// A subnet can have free addresses and no free block: addresses given out one by one land anywhere in the
// subnet, and one address is enough to take a block. That is the case this count is for.
func countPrefixes(cidr string, enis []types.NetworkInterface) (PrefixCount, error) {
	subnet, err := netip.ParsePrefix(cidr)
	if err != nil {
		return PrefixCount{}, fmt.Errorf("the subnet has a CIDR that cannot be read, %q: %w", cidr, err)
	}
	subnet = subnet.Masked()
	if !subnet.Addr().Is4() {
		return PrefixCount{}, fmt.Errorf("%s is not an IPv4 CIDR", cidr)
	}
	if subnet.Bits() > prefixBits {
		// Smaller than one block. AWS has no subnet smaller than a /28, so this is not reached with real data.
		return PrefixCount{}, nil
	}

	base := toUint(subnet.Addr())
	size := uint32(1) << (32 - subnet.Bits())
	blocks := int(size >> (32 - prefixBits))

	taken := map[uint32]bool{}
	take := func(addr netip.Addr) {
		if addr.Is4() && subnet.Contains(addr) {
			taken[(toUint(addr)-base)>>(32-prefixBits)] = true
		}
	}

	for i := uint32(0); i < 4; i++ {
		take(fromUint(base + i))
	}
	take(fromUint(base + size - 1))

	count := PrefixCount{}
	for _, eni := range enis {
		for _, ip := range eni.PrivateIpAddresses {
			if addr, err := netip.ParseAddr(awssdk.ToString(ip.PrivateIpAddress)); err == nil {
				take(addr)
			}
		}
		for _, p := range eni.Ipv4Prefixes {
			prefix, err := netip.ParsePrefix(awssdk.ToString(p.Ipv4Prefix))
			if err != nil || !subnet.Contains(prefix.Addr()) {
				continue
			}
			count.Assigned++
			take(prefix.Masked().Addr())
		}
	}

	count.Free = blocks - len(taken)

	return count, nil
}

func toUint(addr netip.Addr) uint32 {
	b := addr.As4()
	return binary.BigEndian.Uint32(b[:])
}

func fromUint(v uint32) netip.Addr {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)

	return netip.AddrFrom4(b)
}
