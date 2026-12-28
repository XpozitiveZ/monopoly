#!/bin/bash
set -e

if [ ! -c /dev/net/tun ]; then
  mkdir -p /dev/net
  mknod /dev/net/tun c 10 200
  chmod 600 /dev/net/tun
fi

CONF=/etc/amnezia/amneziawg/awg0.conf
[ -f "$CONF" ] || { echo "ERROR: $CONF not found" >&2; exit 1; }

trap 'awg-quick down "$CONF" 2>/dev/null || true; exit 0' SIGTERM SIGINT

awg-quick up "$CONF"

iptables -t mangle -C POSTROUTING -o awg0 -p tcp --tcp-flags SYN,RST SYN -j TCPMSS --set-mss 1200 2>/dev/null \
  || iptables -t mangle -A POSTROUTING -o awg0 -p tcp --tcp-flags SYN,RST SYN -j TCPMSS --set-mss 1200

tinyproxy -d -c /etc/tinyproxy.conf &
wait $!
