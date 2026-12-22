'use strict'

// The Codex/DSH environment may export ELECTRON_RUN_AS_NODE=1. That makes the
// electron binary behave like plain Node, so the shell must launch it with a
// clean environment.
const { spawn } = require('node:child_process')
const path = require('node:path')
const electron = require('electron')

const env = { ...process.env }
delete env.ELECTRON_RUN_AS_NODE
const child = spawn(electron, ['.'], {
  cwd: path.resolve(__dirname, '..'),
  stdio: 'inherit',
  env,
  windowsHide: false,
})
child.on('exit', (code, signal) => {
  if (signal) process.kill(process.pid, signal)
  else process.exit(code ?? 0)
})
