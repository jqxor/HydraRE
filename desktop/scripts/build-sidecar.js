#!/usr/bin/env node
'use strict'
const { execFileSync } = require('node:child_process')
const path = require('node:path')
const pkg = require('../package.json')
const root = path.resolve(__dirname, '..', '..')
const output = path.join(root, 'bin', process.platform === 'win32' ? 'hydrare.exe' : 'hydrare')
const ldflags = `-X hydrare/internal/platform.AppVersion=${pkg.version}`
execFileSync('go', ['build', '-trimpath', '-ldflags', ldflags, '-o', output, './cmd/hydrare'], {
  cwd: root,
  stdio: 'inherit',
})
