# syntax=docker/dockerfile:1
# Self-contained HydraRe toolbox. The image is built from Debian packages,
# pinned public releases, and the repository's vendor/mcp directories; it does
# not depend on the host's tool directory or a pre-built rekiller image.
FROM debian:bookworm-slim

ARG DEBIAN_FRONTEND=noninteractive
ARG JADX_VERSION=1.5.7
ARG NUCLEI_VERSION=3.11.1
ARG FFUF_VERSION=2.3.0
ARG NODE_VERSION=24.24.0
ARG REA_VERSION=7.2.0
ARG APT_MIRROR=deb.debian.org
ARG ANDROID_BUILD_TOOLS_URL=https://dl.google.com/android/repository/build-tools_r36_linux.zip
ARG ANDROID_CMDLINE_TOOLS_URL=https://dl.google.com/android/repository/commandlinetools-linux-13114758_latest.zip
ARG ANDROID_PLATFORM_TOOLS_URL=https://dl.google.com/android/repository/platform-tools-latest-linux.zip

USER root
RUN if [ "$APT_MIRROR" != "deb.debian.org" ] && [ -f /etc/apt/sources.list.d/debian.sources ]; then \
      sed -i "s|https://deb.debian.org|http://$APT_MIRROR|g; s|http://deb.debian.org|http://$APT_MIRROR|g" /etc/apt/sources.list.d/debian.sources; \
    fi \
 && apt-get update -o Acquire::Retries=5 \
 && apt-get install -y -o Acquire::Retries=5 --no-install-recommends \
      ca-certificates curl wget unzip xz-utils git jq less ripgrep \
      python3 python3-pip \
      default-jdk-headless \
      file binutils yara sqlmap apktool binwalk \
      nmap gcc g++ make cmake clang gdb qemu-user \
      netcat-openbsd socat openssl steghide libimage-exiftool-perl zbar-tools \
      tshark foremost p7zip-full xxd \
 && rm -rf /var/lib/apt/lists/*

ARG GITHUB_MIRROR=https://github.com
RUN set -eux; \
    curl -fsSL --retry 5 -o /tmp/jadx.zip \
      "${GITHUB_MIRROR}/skylot/jadx/releases/download/v${JADX_VERSION}/jadx-${JADX_VERSION}.zip"; \
    unzip -q /tmp/jadx.zip -d /opt/jadx; \
    rm -f /tmp/jadx.zip; \
    ln -sf /opt/jadx/bin/jadx /usr/local/bin/jadx; \
    chmod +x /opt/jadx/bin/jadx

RUN set -eux; \
    curl -fsSL --retry 5 -o /tmp/nuclei.zip \
      "${GITHUB_MIRROR}/projectdiscovery/nuclei/releases/download/v${NUCLEI_VERSION}/nuclei_${NUCLEI_VERSION}_linux_amd64.zip"; \
    unzip -q /tmp/nuclei.zip -d /usr/local/bin; \
    rm -f /tmp/nuclei.zip; \
    chmod +x /usr/local/bin/nuclei

RUN set -eux; \
    curl -fsSL --retry 5 -o /tmp/ffuf.tar.gz \
      "${GITHUB_MIRROR}/ffuf/ffuf/releases/download/v${FFUF_VERSION}/ffuf_${FFUF_VERSION}_linux_amd64.tar.gz"; \
    tar -xzf /tmp/ffuf.tar.gz -C /usr/local/bin ffuf; \
    rm -f /tmp/ffuf.tar.gz; \
    chmod +x /usr/local/bin/ffuf

# Slow or reset connections on large downloads resume from the partial file
# instead of restarting the whole layer.
RUN printf '%s\n' \
      '#!/bin/sh' \
      'set -eu' \
      'url=$1; out=$2; max=${3:-12}; i=1' \
      'while [ "$i" -le "$max" ]; do' \
      '  if curl -fL --connect-timeout 30 --speed-time 60 --speed-limit 1024 -C - -o "$out" "$url"; then exit 0; fi' \
      '  i=$((i+1)); sleep 3' \
      'done' \
      'exit 1' > /usr/local/bin/download-resume \
 && chmod +x /usr/local/bin/download-resume

RUN set -eux; \
    /usr/local/bin/download-resume "$ANDROID_BUILD_TOOLS_URL" /tmp/build-tools.zip; \
    mkdir -p /opt/android-sdk/build-tools; \
    unzip -q /tmp/build-tools.zip -d /opt/android-sdk/build-tools; \
    mv /opt/android-sdk/build-tools/android-16 /opt/android-sdk/build-tools/36.0.0; \
    rm -f /tmp/build-tools.zip; \
    for tool in aapt aapt2 apksigner dexdump; do \
      ln -sf "/opt/android-sdk/build-tools/36.0.0/$tool" "/usr/local/bin/$tool"; \
    done; \
    aapt version; aapt2 version; apksigner version; dexdump -version 2>&1 | head -1

RUN set -eux; \
    /usr/local/bin/download-resume "$ANDROID_CMDLINE_TOOLS_URL" /tmp/cmdline-tools.zip; \
    mkdir -p /opt/android-sdk/cmdline-tools; \
    unzip -q /tmp/cmdline-tools.zip -d /opt/android-sdk/cmdline-tools; \
    mv /opt/android-sdk/cmdline-tools/cmdline-tools /opt/android-sdk/cmdline-tools/latest; \
    rm -f /tmp/cmdline-tools.zip; \
    if [ -x /opt/android-sdk/cmdline-tools/latest/bin/apkanalyzer ]; then \
      ln -sf /opt/android-sdk/cmdline-tools/latest/bin/apkanalyzer /usr/local/bin/apkanalyzer; \
    fi

RUN set -eux; \
    /usr/local/bin/download-resume "$ANDROID_PLATFORM_TOOLS_URL" /tmp/platform-tools.zip; \
    unzip -q /tmp/platform-tools.zip -d /opt/android-sdk; \
    rm -f /tmp/platform-tools.zip; \
    ln -sf /opt/android-sdk/platform-tools/adb /usr/local/bin/adb; \
    adb version | head -1

ARG PIP_INDEX_URL=https://pypi.org/simple
RUN pip install --no-cache-dir --break-system-packages --prefer-binary --progress-bar off \
      --index-url "${PIP_INDEX_URL}" --retries 10 --timeout 300 \
      lief yara-python pefile capstone \
      pwntools pycryptodome gmpy2 z3-solver requests unicorn \
      "frida==17.27.5" frida-tools

# r2 provides the decompilation path; the deb is vendored so the build does not
# depend on a host installation or a prebuilt rekiller image.
COPY vendor/radare2_6.2.6_amd64.deb /tmp/radare2.deb
RUN set -eux; \
    apt-get update -o Acquire::Retries=5; \
    apt-get install -y -o Acquire::Retries=5 --no-install-recommends /tmp/radare2.deb; \
    rm -f /tmp/radare2.deb; \
    rm -rf /var/lib/apt/lists/*; \
    r2 -v | head -1

# MCP servers extracted from rekiller are vendored with this repository so the
# toolbox has the same tool surface without pulling that image at build time.
COPY mcp/ /opt/hydrare-mcp/
RUN set -eux; \
    chmod +x /opt/hydrare-mcp/pentest-mcp /opt/hydrare-mcp/rust_ASC /opt/hydrare-mcp/ctf-mcp; \
    ln -sf /opt/hydrare-mcp/pentest-mcp /usr/local/bin/pentest-mcp; \
    ln -sf /opt/hydrare-mcp/rust_ASC /usr/local/bin/rust_ASC; \
    ln -sf /opt/hydrare-mcp/ctf-mcp /usr/local/bin/ctf-mcp; \
    cp /opt/hydrare-mcp/jadx-mcp /usr/local/bin/jadx-mcp; \
    chmod +x /usr/local/bin/jadx-mcp

# REA (Reverse Engineer Anything) CLI + MCP server and its bundled
# reverse-engineer-anything skill. Pinned to an exact npm release so the
# toolbox stays reproducible; the skill files are also copied to a stable path
# for task agents that need the reference guides inside the container.
ARG NODE_MIRROR=https://nodejs.org/dist
RUN set -eux; \
    /usr/local/bin/download-resume \
      "${NODE_MIRROR}/v${NODE_VERSION}/node-v${NODE_VERSION}-linux-x64.tar.xz" /tmp/node.tar.xz; \
    tar -xJf /tmp/node.tar.xz -C /usr/local --strip-components=1; \
    rm -f /tmp/node.tar.xz; \
    node --version; npm --version; \
    npm install -g --no-audit --no-fund \
      --fetch-retries=5 --fetch-retry-mintimeout=5000 --fetch-retry-maxtimeout=120000 --fetch-timeout=900000 \
      "rea-agents@${REA_VERSION}"; \
    npm cache clean --force; \
    rea --version; \
    mkdir -p /opt/hydrare-skills; \
    cp -R /usr/local/lib/node_modules/rea-agents/skills/* /opt/hydrare-skills/; \
    test -f /opt/hydrare-skills/reverse-engineer-anything/SKILL.md

RUN mkdir -p /work /tool-cache/home /tool-cache/pip /tool-cache/npm /tool-cache/cargo
ENV HOME=/tool-cache/home \
    XDG_CACHE_HOME=/tool-cache \
    PIP_CACHE_DIR=/tool-cache/pip \
    NPM_CONFIG_CACHE=/tool-cache/npm \
    CARGO_HOME=/tool-cache/cargo \
    TOOL_CACHE=/tool-cache \
    JAVA_HOME=/usr/lib/jvm/java-17-openjdk-amd64 \
    REA_JADX_MCP_JAR=/opt/hydrare-mcp/jadx-headless-mcp.jar \
    ANDROID_HOME=/opt/android-sdk \
    ANDROID_SDK_ROOT=/opt/android-sdk
WORKDIR /work
ENTRYPOINT ["/bin/bash", "-lc"]
