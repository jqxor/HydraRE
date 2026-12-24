# syntax=docker/dockerfile:1
# Self-contained HydraRe toolbox. The image is built from Debian packages,
# pinned public releases, and the repository's vendor/mcp directories; it does
# not depend on the host's tool directory or a pre-built rekiller image.
FROM debian:bookworm-slim

ARG DEBIAN_FRONTEND=noninteractive
ARG JADX_VERSION=1.5.7
ARG NUCLEI_VERSION=3.11.1
ARG FFUF_VERSION=2.3.0
ARG ANDROID_BUILD_TOOLS_URL=https://dl.google.com/android/repository/build-tools_r36_linux.zip
ARG ANDROID_CMDLINE_TOOLS_URL=https://dl.google.com/android/repository/commandlinetools-linux-13114758_latest.zip
ARG ANDROID_PLATFORM_TOOLS_URL=https://dl.google.com/android/repository/platform-tools-latest-linux.zip

USER root
RUN apt-get update -o Acquire::Retries=5 \
 && apt-get install -y -o Acquire::Retries=5 --no-install-recommends \
      ca-certificates curl unzip xz-utils git jq less ripgrep \
      python3 python3-pip \
      default-jre-headless \
      file binutils yara sqlmap apktool binwalk \
      nmap gcc g++ make cmake clang gdb qemu-user \
 && rm -rf /var/lib/apt/lists/*

RUN set -eux; \
    curl -fsSL --retry 5 -o /tmp/jadx.zip \
      "https://github.com/skylot/jadx/releases/download/v${JADX_VERSION}/jadx-${JADX_VERSION}.zip"; \
    unzip -q /tmp/jadx.zip -d /opt/jadx; \
    rm -f /tmp/jadx.zip; \
    ln -sf /opt/jadx/bin/jadx /usr/local/bin/jadx; \
    chmod +x /opt/jadx/bin/jadx

RUN set -eux; \
    curl -fsSL --retry 5 -o /tmp/nuclei.zip \
      "https://github.com/projectdiscovery/nuclei/releases/download/v${NUCLEI_VERSION}/nuclei_${NUCLEI_VERSION}_linux_amd64.zip"; \
    unzip -q /tmp/nuclei.zip -d /usr/local/bin; \
    rm -f /tmp/nuclei.zip; \
    chmod +x /usr/local/bin/nuclei

RUN set -eux; \
    curl -fsSL --retry 5 -o /tmp/ffuf.tar.gz \
      "https://github.com/ffuf/ffuf/releases/download/v${FFUF_VERSION}/ffuf_${FFUF_VERSION}_linux_amd64.tar.gz"; \
    tar -xzf /tmp/ffuf.tar.gz -C /usr/local/bin ffuf; \
    rm -f /tmp/ffuf.tar.gz; \
    chmod +x /usr/local/bin/ffuf

RUN set -eux; \
    curl -fsSL --retry 5 -o /tmp/build-tools.zip "$ANDROID_BUILD_TOOLS_URL"; \
    mkdir -p /opt/android-sdk/build-tools; \
    unzip -q /tmp/build-tools.zip -d /opt/android-sdk/build-tools; \
    mv /opt/android-sdk/build-tools/android-16 /opt/android-sdk/build-tools/36.0.0; \
    rm -f /tmp/build-tools.zip; \
    for tool in aapt aapt2 apksigner dexdump; do \
      ln -sf "/opt/android-sdk/build-tools/36.0.0/$tool" "/usr/local/bin/$tool"; \
    done; \
    curl -fsSL --retry 5 -o /tmp/cmdline-tools.zip "$ANDROID_CMDLINE_TOOLS_URL"; \
    mkdir -p /opt/android-sdk/cmdline-tools; \
    unzip -q /tmp/cmdline-tools.zip -d /opt/android-sdk/cmdline-tools; \
    mv /opt/android-sdk/cmdline-tools/cmdline-tools /opt/android-sdk/cmdline-tools/latest; \
    rm -f /tmp/cmdline-tools.zip; \
    if [ -x /opt/android-sdk/cmdline-tools/latest/bin/apkanalyzer ]; then \
      ln -sf /opt/android-sdk/cmdline-tools/latest/bin/apkanalyzer /usr/local/bin/apkanalyzer; \
    fi; \
    curl -fsSL --retry 5 -o /tmp/platform-tools.zip "$ANDROID_PLATFORM_TOOLS_URL"; \
    unzip -q /tmp/platform-tools.zip -d /opt/android-sdk; \
    rm -f /tmp/platform-tools.zip; \
    ln -sf /opt/android-sdk/platform-tools/adb /usr/local/bin/adb; \
    aapt version; aapt2 version; apksigner version; dexdump -version 2>&1 | head -1; \
    adb version | head -1

RUN pip install --no-cache-dir --break-system-packages \
      lief yara-python pefile capstone \
      "frida==17.27.5" frida-tools

# r2 replaces IDA for decompilation; the deb is vendored so the build does not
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
    chmod +x /opt/hydrare-mcp/pentest-mcp /opt/hydrare-mcp/rust_ASC; \
    ln -sf /opt/hydrare-mcp/pentest-mcp /usr/local/bin/pentest-mcp; \
    ln -sf /opt/hydrare-mcp/rust_ASC /usr/local/bin/rust_ASC; \
    printf '%s\n' '#!/bin/sh' 'exec java -jar /opt/hydrare-mcp/jadx-headless-mcp.jar "$@"' > /usr/local/bin/jadx-mcp; \
    chmod +x /usr/local/bin/jadx-mcp

RUN mkdir -p /work /tool-cache/home /tool-cache/pip /tool-cache/npm /tool-cache/cargo
ENV HOME=/tool-cache/home \
    XDG_CACHE_HOME=/tool-cache \
    PIP_CACHE_DIR=/tool-cache/pip \
    NPM_CONFIG_CACHE=/tool-cache/npm \
    CARGO_HOME=/tool-cache/cargo \
    TOOL_CACHE=/tool-cache \
    ANDROID_HOME=/opt/android-sdk \
    ANDROID_SDK_ROOT=/opt/android-sdk
WORKDIR /work
ENTRYPOINT ["/bin/bash", "-lc"]
