ARG AWG_GO_TAG=v3.1.20260812
ARG AWG_TOOLS_TAG=v3.1.20260812

FROM golang:1-bookworm AS awggo
ARG AWG_GO_TAG
RUN git clone --depth 1 --branch ${AWG_GO_TAG} https://github.com/amnezia-vpn/amneziawg-go.git /src/awg-go
WORKDIR /src/awg-go
ENV CGO_ENABLED=0
RUN make && mkdir -p /out && cp amneziawg-go /out/amneziawg-go

FROM debian:bookworm-slim AS toolsbuild
ARG AWG_TOOLS_TAG
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates git build-essential pkg-config libmnl-dev make \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
RUN git clone --depth 1 --branch ${AWG_TOOLS_TAG} https://github.com/amnezia-vpn/amneziawg-tools.git awg-tools
ENV WITH_WGQUICK=yes WITH_SYSTEMDUNITS=no WITH_BASHCOMPLETION=no
RUN cd awg-tools/src && make && make DESTDIR=/out install

FROM ubuntu:24.04
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    iproute2 iptables bash ca-certificates procps \
    iputils-ping tcpdump curl libmnl0 tinyproxy \
    && rm -rf /var/lib/apt/lists/*

COPY --from=awggo /out/amneziawg-go /usr/bin/amneziawg-go
COPY --from=toolsbuild /out/usr/bin/awg /usr/bin/awg
COPY --from=toolsbuild /out/usr/bin/awg-quick /usr/bin/awg-quick
RUN chmod +x /usr/bin/amneziawg-go /usr/bin/awg /usr/bin/awg-quick \
    && mkdir -p /etc/amnezia/amneziawg

ENV WG_QUICK_USERSPACE_IMPLEMENTATION=amneziawg-go
COPY entrypoint.sh /entrypoint.sh
COPY tinyproxy.conf /etc/tinyproxy.conf
COPY tinyproxy.filter /etc/tinyproxy.filter
RUN sed -i 's/\r$//' /entrypoint.sh /etc/tinyproxy.conf /etc/tinyproxy.filter \
    && chmod +x /entrypoint.sh
EXPOSE 8888/tcp
ENTRYPOINT ["/entrypoint.sh"]
