# shellcheck shell=bash
# Which network an address is in (the firewall and ssh modules).

# in_net ADDR CIDR: whether ADDR is inside CIDR. IPv4 and IPv6 are each
# matched against networks of their own kind; a mixed pair never matches
# (an IPv4-mapped IPv6 address, ::ffff:a.b.c.d, counts as IPv4).
in_net() {
	local a=${1%%\%*} net=${2%/*} bits=${2#*/}
	a=${a#::ffff:}
	if [[ $a == *:* || $net == *:* ]]; then
		[[ $a == *:* && $net == *:* ]] || return 1
		[ "$bits" = "$2" ] && bits=128
		local ah nh
		ah=$(ip6hex "$a") && nh=$(ip6hex "$net") || return 1
		in_hex "$ah" "$nh" "$bits"
		return
	fi
	[ "$bits" = "$2" ] && bits=32
	local ai ni mask
	ai=$(ip4int "$a")
	ni=$(ip4int "$net")
	mask=$(((0xffffffff << (32 - bits)) & 0xffffffff))
	[ $((ai & mask)) -eq $((ni & mask)) ]
}

# ip6hex ADDR prints the 32 hex digits of an IPv6 address ("::" expanded);
# it fails on anything it can't read (including a dotted tail).
ip6hex() {
	local a=${1,,} head tail h out="" n
	[[ $a =~ ^[0-9a-f:]+$ && $a != *:::* ]] || return 1
	if [[ $a == *::* ]]; then
		[[ ${a#*::} != *::* ]] || return 1
		head=${a%%::*}
		tail=${a#*::}
	else
		head=$a
		tail=""
	fi
	local hs=() ts=() IFS=:
	# shellcheck disable=SC2206 # split on ":"
	hs=($head)
	# shellcheck disable=SC2206
	ts=($tail)
	n=$((${#hs[@]} + ${#ts[@]}))
	if [[ $a == *::* ]]; then
		[ "$n" -le 7 ] || return 1
	else
		[ "$n" -eq 8 ] || return 1
	fi
	for h in "${hs[@]}"; do [ ${#h} -le 4 ] || return 1; out+=$(printf '%04x' "0x$h"); done
	if [[ $a == *::* ]]; then
		for ((h = n; h < 8; h++)); do out+="0000"; done
	fi
	for h in "${ts[@]}"; do [ ${#h} -le 4 ] || return 1; out+=$(printf '%04x' "0x$h"); done
	echo "$out"
}

# in_hex A B BITS: whether the first BITS bits of two 32-digit hex strings agree.
in_hex() {
	local a=$1 b=$2 bits=$3 i
	[ "$bits" -le 128 ] 2>/dev/null || return 1
	for ((i = 0; i + 4 <= bits; i += 4)); do
		[ "${a:i/4:1}" = "${b:i/4:1}" ] || return 1
	done
	if [ $((bits % 4)) -ne 0 ]; then
		local m=$(((0xf << (4 - bits % 4)) & 0xf))
		[ $((0x${a:bits/4:1} & m)) -eq $((0x${b:bits/4:1} & m)) ] || return 1
	fi
}

ip4int() {
	local IFS=.
	# shellcheck disable=SC2086 # split the dotted quad
	set -- $1
	echo $((($1 << 24) + ($2 << 16) + ($3 << 8) + $4))
}
