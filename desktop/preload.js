'use strict'

const { contextBridge, ipcRenderer } = require('electron')

contextBridge.exposeInMainWorld('hydrareDesktop', {
  platform: process.platform,
  info: () => ipcRenderer.invoke('desktop:info'),
  openDataDir: () => ipcRenderer.invoke('desktop:open-data'),
  openLogs: () => ipcRenderer.invoke('desktop:open-logs'),
  openMirrorWindow: (serial, width, height) => ipcRenderer.invoke('desktop:open-mirror', serial, width, height),
})
