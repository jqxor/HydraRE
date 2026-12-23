# syntax=docker/dockerfile:1
# 复用 rekiller 运行时镜像中的安全工具层，只替换入口，不把工具装到宿主机。
ARG REKILLER_IMAGE=mianhuatang11/rekiller:latest
FROM ${REKILLER_IMAGE}

USER root
RUN apt-get update -o Acquire::Retries=5 \
 && apt-get install -y -o Acquire::Retries=5 --no-install-recommends \
      adb tcpdump file binutils yara \
 && rm -rf /var/lib/apt/lists/*
RUN pip install --no-cache-dir -i https://mirrors.aliyun.com/pypi/simple/ \
      lief yara-python pefile capstone
RUN mkdir -p /work /tool-cache/home /tool-cache/pip /tool-cache/npm /tool-cache/cargo
ENV HOME=/tool-cache/home \
    XDG_CACHE_HOME=/tool-cache \
    PIP_CACHE_DIR=/tool-cache/pip \
    NPM_CONFIG_CACHE=/tool-cache/npm \
    CARGO_HOME=/tool-cache/cargo \
    TOOL_CACHE=/tool-cache
WORKDIR /work
ENTRYPOINT ["/bin/bash", "-lc"]
