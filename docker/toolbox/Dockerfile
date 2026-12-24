# syntax=docker/dockerfile:1
# 复用 rekiller 运行时镜像中的安全工具层，只替换入口，不把工具装到宿主机。
ARG REKILLER_IMAGE=mianhuatang11/rekiller:latest
FROM ${REKILLER_IMAGE}

USER root
RUN apt-get update -o Acquire::Retries=5 \
 && apt-get install -y -o Acquire::Retries=5 --no-install-recommends \
      adb tcpdump file binutils yara sqlmap apktool unzip \
 && rm -rf /var/lib/apt/lists/*
ARG ANDROID_BUILD_TOOLS_URL=https://dl.google.com/android/repository/build-tools_r36_linux.zip
ARG ANDROID_CMDLINE_TOOLS_URL=https://dl.google.com/android/repository/commandlinetools-linux-13114758_latest.zip
ARG ANDROID_PLATFORM_TOOLS_URL=https://dl.google.com/android/repository/platform-tools-latest-linux.zip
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
    apkanalyzer --version 2>&1 | head -1; adb version | head -1
ENV IDA_HOME=/opt/ida-pro-9.4 \
    IDAUSR=/opt/ida-pro-9.4/.idapro
RUN set -eux; \
    if [ -x "$IDA_HOME/idat" ]; then \
      ln -sf "$IDA_HOME/idat" /usr/local/bin/idat; \
      ln -sf "$IDA_HOME/idat" /usr/local/bin/ida64; \
      chmod +x "$IDA_HOME/idat"; \
      (cd "$IDA_HOME" && ./idapyswitch -a) || true; \
      python -c "import idapro; print('idalib ready')"; \
    fi
RUN pip install --no-cache-dir -i https://mirrors.aliyun.com/pypi/simple/ \
      lief yara-python pefile capstone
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
