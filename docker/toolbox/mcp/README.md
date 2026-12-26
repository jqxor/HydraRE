# MCP servers

The vendored binaries let a fresh clone build without pulling the rekiller image at build time. `rea mcp` is installed from the pinned `rea-agents` npm release during the image build.

```text
pentest-mcp        stdio
rust_ASC mcp       stdio
jadx-mcp           stdio (wraps jadx-headless-mcp.jar)
rea mcp            stdio (rea-agents 7.2.0, installed by image build)
ctf-mcp            stdio (CTF codec/hash/flag-scan/http helpers, Python stdlib)
```

`servers.json` contains ready-to-copy HydraRe MCP definitions. Review the upstream license/provenance before redistributing this directory.
